package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/secret"
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Connect to Jira Cloud and pick your board",
	RunE: func(cmd *cobra.Command, args []string) error {
		site, err := ask("Jira site URL (https://yoursite.atlassian.net): ")
		if err != nil {
			return err
		}
		email, err := ask("Email: ")
		if err != nil {
			return err
		}
		token, err := ask("API token (create at https://id.atlassian.com/manage-profile/security/api-tokens): ")
		if err != nil {
			return err
		}

		c := jira.New(site, email, token)
		me, err := c.Myself(cmd.Context())
		if err != nil {
			return fmt.Errorf("credential check failed: %w", err)
		}
		fmt.Fprintf(os.Stderr, "✓ Authenticated as %s\n", me.DisplayName)

		if err := secret.SetToken(site, email, token); err != nil {
			return err
		}
		cfg := &config.Config{Site: site, Email: email, ExpectedHours: 8}
		if err := cfg.Save(); err != nil {
			return err
		}

		return pickBoard(cmd.Context(), c, cfg)
	},
}

// pickBoard lists boards, reads a number, saves the choice. Shared with `jt board`.
func pickBoard(ctx context.Context, c *jira.Client, cfg *config.Config) error {
	boards, err := c.Boards(ctx)
	if err != nil {
		return fmt.Errorf("listing boards: %w", err)
	}
	if len(boards) == 0 {
		return fmt.Errorf("no boards visible to this account")
	}
	fmt.Fprintln(os.Stderr, "\nBoards:")
	for i, b := range boards {
		fmt.Fprintf(os.Stderr, "  %d) %s (%s)\n", i+1, b.Name, b.Type)
	}
	choice, err := ask(fmt.Sprintf("Pick board [1-%d]: ", len(boards)))
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(choice)
	if err != nil || n < 1 || n > len(boards) {
		return fmt.Errorf("invalid choice %q", choice)
	}
	cfg.BoardID = boards[n-1].ID
	cfg.BoardName = boards[n-1].Name
	if err := cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "✓ Board set: %s\n", cfg.BoardName)
	return nil
}

func init() {
	rootCmd.AddCommand(authCmd)
}
