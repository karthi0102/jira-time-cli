package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/karthi/jira-time-cli/internal/duration"
)

// AskDuration loops until a parseable duration is entered.
func AskDuration() (int, error) {
	r := bufio.NewReader(os.Stdin)
	for {
		fmt.Fprint(os.Stderr, "Duration (2h, 1h30m, 90m): ")
		line, err := r.ReadString('\n')
		if err != nil {
			return 0, err
		}
		secs, err := duration.Parse(strings.TrimSpace(line))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		return secs, nil
	}
}

// AskComment reads an optional one-line comment ("" = none).
func AskComment() (string, error) {
	fmt.Fprint(os.Stderr, "Comment (optional): ")
	r := bufio.NewReader(os.Stdin)
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// AskYesNo prompts a y/n question, showing def as the capitalized default
// (used when the user just presses enter).
func AskYesNo(prompt string, def bool) (bool, error) {
	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}
	fmt.Fprintf(os.Stderr, "%s %s ", prompt, hint)
	r := bufio.NewReader(os.Stdin)
	line, err := r.ReadString('\n')
	if err != nil {
		return false, err
	}
	line = strings.ToLower(strings.TrimSpace(line))
	if line == "" {
		return def, nil
	}
	return line == "y" || line == "yes", nil
}
