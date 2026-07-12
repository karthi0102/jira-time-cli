package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

var lsCmd = &cobra.Command{
	Use:   "ls",
	Short: "My tickets in the current sprint (mine or unassigned)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, cfg, err := client()
		if err != nil {
			return err
		}
		issues, header, err := mySprintIssues(cmd.Context(), c, cfg)
		if err != nil {
			return err
		}
		fmt.Println(header)
		if len(issues) == 0 {
			fmt.Println("No tickets found.")
			return nil
		}
		fmt.Println()
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		for _, is := range issues {
			fmt.Fprintf(tw, "%s\t%s\n", is.Key, is.Fields.Summary)
		}
		return tw.Flush()
	},
}

func init() {
	rootCmd.AddCommand(lsCmd)
}
