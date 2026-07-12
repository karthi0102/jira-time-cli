package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var boardCmd = &cobra.Command{
	Use:   "board",
	Short: "Show or switch the active board",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, cfg, err := client()
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Current board: %s (id %d)\n", cfg.BoardName, cfg.BoardID)
		return pickBoard(cmd.Context(), c, cfg)
	},
}

func init() {
	rootCmd.AddCommand(boardCmd)
}
