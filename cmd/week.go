package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/timesheet"
)

var weekLast bool

var weekCmd = &cobra.Command{
	Use:   "week",
	Short: "Timesheet: where did my week go (days × issues)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, cfg, err := client()
		if err != nil {
			return err
		}
		ref := time.Now()
		if weekLast {
			ref = ref.AddDate(0, 0, -7)
		}
		mon, sun := dates.WeekBounds(ref)

		logs, summaries, err := myWorklogs(cmd.Context(), c, mon, sun)
		if err != nil {
			return err
		}

		g := timesheet.Build(mon, logs, summaries)
		fmt.Fprintf(os.Stdout, "Week %s – %s\n\n", dates.DayLabel(mon), dates.DayLabel(sun))
		timesheet.Render(os.Stdout, g, cfg.ExpectedHours)
		return nil
	},
}

// myWorklogs finds issues I logged on in [mon, sun], fetches their worklogs,
// and filters to my entries within the range. Shared with `jt ls`.
func myWorklogs(ctx context.Context, c *jira.Client, from, to time.Time) ([]jira.Worklog, map[string]string, error) {
	me, err := c.Myself(ctx)
	if err != nil {
		return nil, nil, err
	}
	jql := fmt.Sprintf(
		"worklogAuthor = currentUser() AND worklogDate >= %q AND worklogDate <= %q",
		from.Format("2006-01-02"), to.Format("2006-01-02"),
	)
	issues, err := c.SearchJQL(ctx, jql)
	if err != nil {
		return nil, nil, err
	}

	end := to.AddDate(0, 0, 1)
	summaries := map[string]string{}
	var mine []jira.Worklog
	for _, is := range issues {
		summaries[is.Key] = is.Fields.Summary
		logs, err := c.ListWorklogs(ctx, is.Key)
		if err != nil {
			return nil, nil, err
		}
		for _, l := range logs {
			st := l.StartedTime().Local()
			if l.Author.AccountID == me.AccountID && !st.Before(from) && st.Before(end) {
				mine = append(mine, l)
			}
		}
	}
	return mine, summaries, nil
}

func init() {
	weekCmd.Flags().BoolVar(&weekLast, "last", false, "show previous week")
	rootCmd.AddCommand(weekCmd)
}
