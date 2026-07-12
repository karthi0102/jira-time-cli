package cmd

import (
	"context"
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
		printLoggedConfirmation(cmd.Context(), c, key, started, secs, wl.ID)
		return nil
	},
}

// logInteractive: date stepper first (most entries are backfilled for a prior
// day, so the date is picked before anything else) → active sprint issue picker
// → duration/comment. Shows logged-so-far for the picked day before asking for
// duration, and the updated total for that day after posting.
func logInteractive(cmd *cobra.Command) error {
	c, cfg, err := client()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	fmt.Printf("Board: %s\n\n", cfg.BoardName)

	day, err := ui.PickDate(time.Now())
	if err != nil {
		return err
	}
	if secs, err := loggedOn(ctx, c, day); err == nil {
		fmt.Printf("Logged on %s so far: %s\n\n", dates.DayLabel(day), duration.Format(secs))
	}

	issues, sprintLabel, err := mySprintIssues(ctx, c, cfg)
	if err != nil {
		return err
	}
	pickerHeader := fmt.Sprintf("Board: %s", cfg.BoardName)
	if sprintLabel != "" {
		pickerHeader += " · Sprint: " + sprintLabel
	} else {
		pickerHeader += " · Sprint: none active"
	}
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

	started, err := resolveStarted(day.Format("2006-01-02"), logAt)
	if err != nil {
		return err
	}
	wl, err := c.AddWorklog(ctx, issue.Key, started, secs, comment)
	if err != nil {
		return err
	}
	printLoggedConfirmation(ctx, c, issue.Key, started, secs, wl.ID)
	return nil
}

// printLoggedConfirmation prints the standard "✓ Logged ..." line plus the
// updated running total for that day, so you can see at a glance whether the
// day is fully accounted for.
func printLoggedConfirmation(ctx context.Context, c *jira.Client, key string, started time.Time, secs int, worklogID string) {
	fmt.Fprintf(os.Stdout, "✓ Logged %s on %s (%s) [worklog %s]\n",
		duration.Format(secs), key, dates.DayLabel(started), worklogID)
	if total, err := loggedOn(ctx, c, started); err == nil {
		fmt.Printf("Total logged on %s: %s\n", dates.DayLabel(started), duration.Format(total))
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
	rootCmd.AddCommand(logCmd)
}
