package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var rmYes bool

var rmCmd = &cobra.Command{
	Use:   "rm ISSUE-KEY WORKLOG-ID",
	Short: "Delete one of your worklogs",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		if !rmYes {
			ans, err := ask(fmt.Sprintf("Delete worklog %s on %s? [y/N]: ", args[1], args[0]))
			if err != nil {
				return err
			}
			if !strings.EqualFold(ans, "y") {
				fmt.Println("Cancelled.")
				return nil
			}
		}
		if err := c.DeleteWorklog(cmd.Context(), args[0], args[1]); err != nil {
			return err
		}
		fmt.Printf("✓ Deleted worklog %s on %s\n", args[1], args[0])
		return nil
	},
}

func init() {
	rmCmd.Flags().BoolVarP(&rmYes, "yes", "y", false, "skip confirmation")
	rootCmd.AddCommand(rmCmd)
}
