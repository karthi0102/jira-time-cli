package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

var issuesCmd = &cobra.Command{
	Use:   "issues",
	Short: "My open issues (for copy-pasting keys)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		issues, err := c.SearchJQL(cmd.Context(),
			"assignee = currentUser() AND statusCategory != Done ORDER BY updated DESC")
		if err != nil {
			return err
		}
		if len(issues) == 0 {
			fmt.Println("No open issues assigned to you.")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		for _, is := range issues {
			fmt.Fprintf(tw, "%s\t%s\n", is.Key, is.Fields.Summary)
		}
		return tw.Flush()
	},
}

func init() {
	rootCmd.AddCommand(issuesCmd)
}
