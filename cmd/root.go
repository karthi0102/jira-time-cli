package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/secret"
)

var rootCmd = &cobra.Command{
	Use:           "jt",
	Short:         "Worklog-first Jira time tracking: see where your week went",
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	return rootCmd.Execute()
}

// client loads config + token and returns a ready Jira client.
func client() (*jira.Client, *config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	token, err := secret.GetToken(cfg.Site, cfg.Email)
	if err != nil {
		return nil, nil, err
	}
	return jira.New(cfg.Site, cfg.Email, token), cfg, nil
}

// ask prompts on stderr and reads one trimmed line from stdin.
func ask(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	r := bufio.NewReader(os.Stdin)
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
