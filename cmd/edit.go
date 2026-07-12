package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/duration"
)

var (
	editTime    string
	editComment string
	editDate    string
	editAt      string
)

var editCmd = &cobra.Command{
	Use:   "edit ISSUE-KEY WORKLOG-ID",
	Short: "Edit one of your worklogs (get IDs from jt worklogs)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		var secs *int
		if editTime != "" {
			s, err := duration.Parse(editTime)
			if err != nil {
				return err
			}
			secs = &s
		}
		var started *time.Time
		if editDate != "" || editAt != "" {
			st, err := resolveStarted(editDate, editAt)
			if err != nil {
				return err
			}
			started = &st
		}
		var comment *string
		if cmd.Flags().Changed("comment") {
			comment = &editComment
		}
		if err := c.UpdateWorklog(cmd.Context(), args[0], args[1], started, secs, comment); err != nil {
			return err
		}
		fmt.Printf("✓ Updated worklog %s on %s\n", args[1], args[0])
		return nil
	},
}

func init() {
	editCmd.Flags().StringVar(&editTime, "time", "", "new duration (2h, 90m)")
	editCmd.Flags().StringVar(&editComment, "comment", "", "new comment")
	editCmd.Flags().StringVar(&editDate, "date", "", "new date")
	editCmd.Flags().StringVar(&editAt, "at", "", "new start time HH:MM")
	rootCmd.AddCommand(editCmd)
}
