package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/ui"
)

var (
	logDate    string
	logAt      string
	logRefresh bool
)

var logCmd = &cobra.Command{
	Use:   "log [ISSUE-KEY DURATION [COMMENT]]",
	Short: "Log time (no args = interactive sprint picker)",
	Args:  cobra.MaximumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return logInteractive(cmd)
		}
		if len(args) < 2 {
			return fmt.Errorf("usage: jt log ISSUE-KEY DURATION [COMMENT] — or just `jt log` for interactive")
		}
		key := args[0]
		secs, err := duration.Parse(args[1])
		if err != nil {
			return err
		}
		comment := ""
		if len(args) == 3 {
			comment = args[2]
		}
		started, err := resolveStarted(logDate, logAt)
		if err != nil {
			return err
		}

		c, cfg, err := client()
		if err != nil {
			return err
		}
		wl, err := c.AddWorklog(cmd.Context(), key, started, secs, comment)
		if err != nil {
			return err
		}
		printLoggedConfirmation(cmd.Context(), c, cfg, key, started, secs, wl.ID, nil)
		return nil
	},
}

// logInteractive: date stepper first (most entries are backfilled for a prior
// day, so the date is picked before anything else) → active sprint issue picker
// → duration/comment → post, then loops back to the issue picker for the same
// day so a full day can be logged across several tickets in one sitting,
// instead of exiting after a single entry.
func logInteractive(cmd *cobra.Command) error {
	c, cfg, err := client()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	fmt.Printf("Board: %s\n\n", ui.BoardStyle.Render(cfg.BoardName))

	today, err := dates.Resolve("", time.Now())
	if err != nil {
		return err
	}
	day, err := ui.PickDate(today)
	if err != nil {
		return err
	}

	// Fetched once and carried forward locally as each entry posts (see
	// "baseline +=" below) instead of re-querying Jira for the same day's
	// total on every loop — the API is the slow part of this flow.
	baseline, baseErr := loggedOn(ctx, c, day)
	haveBaseline := baseErr == nil
	if haveBaseline {
		fmt.Printf("Logged on %s so far: %s\n\n", dates.DayLabel(day), ui.LoggedChip(duration.Format(baseline), baseline, cfg.ExpectedHours))
	}

	// Fetched once and reused across every loop iteration — the sprint ticket
	// list doesn't change mid-session, so there's no need to refetch (or hit
	// the cache) per entry.
	issues, sprintLabel, err := mySprintIssues(ctx, c, cfg, logRefresh)
	if err != nil {
		return err
	}
	pickerHeader := fmt.Sprintf("Board: %s", ui.BoardStyle.Render(cfg.BoardName))
	if sprintLabel != "" {
		pickerHeader += " · Sprint: " + ui.BoardStyle.Render(sprintLabel)
	} else {
		pickerHeader += " · Sprint: none active"
	}

	started, err := resolveStarted(day.Format("2006-01-02"), logAt)
	if err != nil {
		return err
	}

	for {
		issue, err := ui.PickIssue(pickerHeader, issues)
		if err != nil {
			return err
		}
		secs, err := ui.AskDuration()
		if err != nil {
			return err
		}
		comment, err := ui.AskComment()
		if err != nil {
			return err
		}

		wl, err := c.AddWorklog(ctx, issue.Key, started, secs, comment)
		if err != nil {
			return err
		}

		var basePtr *int
		if haveBaseline {
			basePtr = &baseline
		}
		printLoggedConfirmation(ctx, c, cfg, issue.Key, started, secs, wl.ID, basePtr)
		if haveBaseline {
			baseline += secs
		}

		again, err := ui.AskYesNo(fmt.Sprintf("Log another entry for %s?", dates.DayLabel(day)), false)
		if err != nil {
			return err
		}
		if !again {
			return nil
		}
		fmt.Println()
	}
}

// printLoggedConfirmation prints the standard "✓ Logged ..." line plus the
// updated running total for that day, so you can see at a glance whether the
// day is fully accounted for. If baseline is non-nil (the day's prior total,
// already fetched earlier in the flow), the new total is computed locally as
// baseline+secs instead of re-querying Jira for the same day.
func printLoggedConfirmation(ctx context.Context, c *jira.Client, cfg *config.Config, key string, started time.Time, secs int, worklogID string, baseline *int) {
	fmt.Fprintf(os.Stdout, "✓ Logged %s on %s (%s) [worklog %s]\n",
		duration.Format(secs), key, dates.DayLabel(started), worklogID)

	var total int
	var ok bool
	if baseline != nil {
		total, ok = *baseline+secs, true
	} else if t, err := loggedOn(ctx, c, started); err == nil {
		total, ok = t, true
	}
	if ok {
		fmt.Printf("Total logged on %s: %s\n", dates.DayLabel(started), ui.LoggedChip(duration.Format(total), total, cfg.ExpectedHours))
	}
}

// resolveStarted combines --date and --at. Defaults: today + now; backdated day + 09:00.
func resolveStarted(dateStr, atStr string) (time.Time, error) {
	now := time.Now()
	day, err := dates.Resolve(dateStr, now)
	if err != nil {
		return time.Time{}, err
	}
	if atStr != "" {
		return dates.WithTime(day, atStr)
	}
	if day.Year() == now.Year() && day.YearDay() == now.YearDay() {
		return now, nil
	}
	return dates.WithTime(day, "09:00")
}

func init() {
	logCmd.Flags().StringVar(&logDate, "date", "", "today | yesterday | YYYY-MM-DD")
	logCmd.Flags().StringVar(&logAt, "at", "", "start time HH:MM")
	logCmd.Flags().BoolVarP(&logRefresh, "refresh", "r", false, "bypass sprint ticket cache and pull fresh from Jira (interactive mode)")
	rootCmd.AddCommand(logCmd)
}
