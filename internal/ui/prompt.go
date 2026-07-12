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
