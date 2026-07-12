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
	lsDate string
	lsFrom string
	lsTo   string
)

var lsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List my worklogs for a day or range (with IDs for edit/rm)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		now := time.Now()
		from, err := dates.Resolve(firstNonEmpty(lsFrom, lsDate), now)
		if err != nil {
			return err
		}
		to := from
		if lsTo != "" {
			if to, err = dates.Resolve(lsTo, now); err != nil {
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
	lsCmd.Flags().StringVar(&lsDate, "date", "", "today | yesterday | YYYY-MM-DD (default today)")
	lsCmd.Flags().StringVar(&lsFrom, "from", "", "range start YYYY-MM-DD")
	lsCmd.Flags().StringVar(&lsTo, "to", "", "range end YYYY-MM-DD")
	rootCmd.AddCommand(lsCmd)
}
