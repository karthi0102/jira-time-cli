package cmd

import (
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
)

var (
	worklogsDate string
	worklogsFrom string
	worklogsTo   string
)

var worklogsCmd = &cobra.Command{
	Use:   "worklogs",
	Short: "List my logged worklogs for a day or range (with IDs for edit/rm)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		now := time.Now()
		from, err := dates.Resolve(firstNonEmpty(worklogsFrom, worklogsDate), now)
		if err != nil {
			return err
		}
		to := from
		if worklogsTo != "" {
			if to, err = dates.Resolve(worklogsTo, now); err != nil {
				return err
			}
		}

		logs, _, err := myWorklogs(cmd.Context(), c, from, to)
		if err != nil {
			return err
		}
		sort.Slice(logs, func(i, j int) bool { return logs[i].StartedTime().Before(logs[j].StartedTime()) })

		if len(logs) == 0 {
			fmt.Println("No worklogs in range.")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "Date\tTime\tIssue\tSpent\tWorklog ID\tComment")
		total := 0
		for _, l := range logs {
			st := l.StartedTime().Local()
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
				dates.DayLabel(st), st.Format("15:04"), l.IssueKey,
				duration.Format(l.TimeSpentSeconds), l.ID, l.CommentText())
			total += l.TimeSpentSeconds
		}
		tw.Flush()
		fmt.Printf("\nTotal: %s\n", duration.Format(total))
		return nil
	},
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func init() {
	worklogsCmd.Flags().StringVar(&worklogsDate, "date", "", "today | yesterday | YYYY-MM-DD (default today)")
	worklogsCmd.Flags().StringVar(&worklogsFrom, "from", "", "range start YYYY-MM-DD")
	worklogsCmd.Flags().StringVar(&worklogsTo, "to", "", "range end YYYY-MM-DD")
	rootCmd.AddCommand(worklogsCmd)
}
