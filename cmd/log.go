package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/ui"
)

var (
	logDate string
	logAt   string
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

		c, _, err := client()
		if err != nil {
			return err
		}
		wl, err := c.AddWorklog(cmd.Context(), key, started, secs, comment)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "✓ Logged %s on %s (%s) [worklog %s]\n",
			duration.Format(secs), key, dates.DayLabel(started), wl.ID)
		return nil
	},
}

// logInteractive: active sprint → issue picker → date stepper → duration/comment.
func logInteractive(cmd *cobra.Command) error {
	c, cfg, err := client()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	var issues []jira.Issue
	header := ""
	sprint, err := c.ActiveSprint(ctx, cfg.BoardID)
	if err == nil && sprint != nil {
		header = fmt.Sprintf("Sprint: %s (%s – %s) · board %s",
			sprint.Name, sprint.StartDate.Local().Format("Jan 2"), sprint.EndDate.Local().Format("Jan 2"), cfg.BoardName)
		issues, err = c.SprintIssues(ctx, sprint.ID)
		if err != nil {
			return err
		}
	}
	if len(issues) == 0 { // no active sprint, kanban board, or empty sprint → assigned fallback
		fmt.Fprintln(os.Stderr, "No active sprint on board — showing your open issues instead.")
		header = fmt.Sprintf("My open issues · board %s", cfg.BoardName)
		issues, err = c.SearchJQL(ctx, "assignee = currentUser() AND statusCategory != Done ORDER BY updated DESC")
		if err != nil {
			return err
		}
	}

	issue, err := ui.PickIssue(header, issues)
	if err != nil {
		return err
	}
	day, err := ui.PickDate(time.Now())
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

	started, err := resolveStarted(day.Format("2006-01-02"), logAt)
	if err != nil {
		return err
	}
	wl, err := c.AddWorklog(ctx, issue.Key, started, secs, comment)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "✓ Logged %s on %s (%s) [worklog %s]\n",
		duration.Format(secs), issue.Key, dates.DayLabel(started), wl.ID)
	return nil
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
	rootCmd.AddCommand(logCmd)
}
