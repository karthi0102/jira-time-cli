package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/ui"
)

var lsRefresh bool

var lsCmd = &cobra.Command{
	Use:   "ls",
	Short: "My tickets in the current sprint (mine or unassigned)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, cfg, err := client()
		if err != nil {
			return err
		}
		issues, sprintLabel, err := mySprintIssues(cmd.Context(), c, cfg, lsRefresh)
		if err != nil {
			return err
		}
		printContextSummary(cmd.Context(), c, cfg, sprintLabel)
		if len(issues) == 0 {
			fmt.Println("No tickets found.")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		for _, is := range issues {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", is.Key, ui.TypeTag(is.Fields.IssueType.Name), is.Fields.Summary)
		}
		return tw.Flush()
	},
}

func init() {
	lsCmd.Flags().BoolVarP(&lsRefresh, "refresh", "r", false, "bypass sprint ticket cache and pull fresh from Jira")
	rootCmd.AddCommand(lsCmd)
}
