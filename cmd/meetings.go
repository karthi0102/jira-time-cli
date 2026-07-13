package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
	"github.com/karthi/jira-time-cli/internal/gcal"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/meetings"
	"github.com/karthi/jira-time-cli/internal/ui"
)

var meetingsRefresh bool

// meetingRow is one calendar event annotated with its logging fate.
type meetingRow struct {
	ev     gcal.Event
	issue  *jira.Issue
	secs   int
	status string // "ok" | "unmatched" | "already logged"
}

var meetingsCmd = &cobra.Command{
	Use:   "meetings [today|yesterday|YYYY-MM-DD]",
	Short: "Log meeting time from Google Calendar (via gws)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dateArg := ""
		if len(args) == 1 {
			dateArg = args[0]
		}
		day, err := dates.Resolve(dateArg, time.Now())
		if err != nil {
			return err
		}

		mcfg, err := meetings.Load()
		if err != nil {
			return err
		}
		c, cfg, err := client()
		if err != nil {
			return err
		}
		ctx := cmd.Context()

		events, err := gcal.DayEvents(ctx, day, mcfg.SkipDeclined)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			fmt.Printf("No meetings on %s.\n", dates.DayLabel(day))
			return nil
		}

		issues, sprintLabel, err := mySprintIssues(ctx, c, cfg, meetingsRefresh)
		if err != nil {
			return err
		}
		existing, _, err := myWorklogs(ctx, c, day, day)
		if err != nil {
			return err
		}
		baseline := 0
		for _, l := range existing {
			baseline += l.TimeSpentSeconds
		}

		rows := make([]meetingRow, 0, len(events))
		toLog := 0
		toLogSecs := 0
		for _, ev := range events {
			row := meetingRow{ev: ev, secs: meetings.RoundUpSeconds(int(ev.End.Sub(ev.Start).Seconds()), mcfg.RoundToMinutes)}
			pattern, ok := mcfg.MatchTicket(ev.Title)
			if !ok {
				row.status = "unmatched"
				rows = append(rows, row)
				continue
			}
			issue, n := meetings.ResolveTicket(pattern, issues)
			if n == 0 {
				row.status = "unmatched"
				rows = append(rows, row)
				continue
			}
			if n > 1 {
				fmt.Fprintf(os.Stderr, "warning: %q matches %d sprint tickets — using %s\n", pattern, n, issue.Key)
			}
			row.issue = issue
			if meetings.IsLogged(existing, issue.Key, ev.Title) {
				row.status = "already logged"
			} else {
				row.status = "ok"
				toLog++
				toLogSecs += row.secs
			}
			rows = append(rows, row)
		}

		fmt.Printf("Board: %s", ui.BoardStyle.Render(cfg.BoardName))
		if sprintLabel != "" {
			fmt.Printf(" · Sprint: %s", ui.BoardStyle.Render(sprintLabel))
		}
		fmt.Printf("\nMeetings on %s:\n\n", dates.DayLabel(day))
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "Time\tMeeting\tTicket\tDur\tStatus")
		for _, r := range rows {
			ticket := "—"
			if r.issue != nil {
				ticket = r.issue.Key
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
				r.ev.Start.Format("15:04"), r.ev.Title, ticket, duration.Format(r.secs), r.status)
		}
		tw.Flush()
		fmt.Println()

		if toLog == 0 {
			fmt.Println("Nothing to log.")
			return nil
		}
		yes, err := ui.AskYesNo(fmt.Sprintf("Log %d entr%s totalling %s?", toLog, plural(toLog, "y", "ies"), duration.Format(toLogSecs)), true)
		if err != nil {
			return err
		}
		if !yes {
			fmt.Println("Aborted — nothing logged.")
			return nil
		}

		logged := 0
		failed := 0
		for _, r := range rows {
			if r.status != "ok" {
				continue
			}
			if _, err := c.AddWorklog(ctx, r.issue.Key, r.ev.Start, r.secs, r.ev.Title); err != nil {
				failed++
				fmt.Fprintf(os.Stderr, "✗ %s → %s: %v\n", r.ev.Title, r.issue.Key, err)
				continue
			}
			logged++
			baseline += r.secs
			fmt.Printf("✓ Logged %s on %s — %s\n", duration.Format(r.secs), r.issue.Key, r.ev.Title)
		}
		fmt.Printf("\nTotal logged on %s: %s\n", dates.DayLabel(day),
			ui.LoggedChip(duration.Format(baseline), baseline, cfg.ExpectedHours))
		if failed > 0 {
			return fmt.Errorf("%d of %d entries failed — re-run is safe, logged meetings are deduped", failed, logged+failed)
		}
		return nil
	},
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

var meetingsInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Write a starter meetings.json and show today's meetings + sprint tickets",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := meetings.Path()
		if err != nil {
			return err
		}
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s already exists — edit it directly", p)
		}
		starter := &meetings.Config{
			Rules: []meetings.Rule{
				{Match: "standup|retro|planning|refinement", Ticket: "Sprint Ceremonies"},
				{Match: ".*", Ticket: "Meetings"},
			},
			RoundToMinutes: 15,
			SkipDeclined:   true,
		}
		if err := starter.Save(); err != nil {
			return err
		}
		fmt.Printf("Wrote starter config: %s\nEdit rules to match your meeting titles and sprint ticket summaries.\n\n", p)

		// Best-effort context to help author rules — failures here don't fail init.
		ctx := cmd.Context()
		if c, cfg, err := client(); err == nil {
			if issues, _, err := mySprintIssues(ctx, c, cfg, false); err == nil {
				fmt.Println("Current sprint tickets:")
				for _, is := range issues {
					fmt.Printf("  %s  %s\n", is.Key, is.Fields.Summary)
				}
				fmt.Println()
			}
		}
		if day, err := dates.Resolve("", time.Now()); err == nil {
			if evs, err := gcal.DayEvents(ctx, day, true); err == nil {
				fmt.Println("Today's meetings:")
				for _, ev := range evs {
					fmt.Printf("  %s  %s\n", ev.Start.Format("15:04"), ev.Title)
				}
			} else {
				fmt.Fprintf(os.Stderr, "note: could not list today's meetings: %v\n", err)
			}
		}
		return nil
	},
}

func init() {
	meetingsCmd.Flags().BoolVarP(&meetingsRefresh, "refresh", "r", false, "bypass sprint ticket cache and pull fresh from Jira")
	meetingsCmd.AddCommand(meetingsInitCmd)
	rootCmd.AddCommand(meetingsCmd)
}
