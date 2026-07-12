package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/jira"
)

// mineOrUnassigned restricts sprint/board issue listings to tickets that are
// actionable by me: mine, or free for anyone to pick up.
const mineOrUnassigned = "(assignee = currentUser() OR assignee is EMPTY)"

// mySprintIssues returns the active sprint's issues (mine or unassigned) for the
// configured board, with a display header. Falls back to my open issues when the
// board has no active sprint (kanban board, or a scrum board between sprints).
// Shared by `jt log` (interactive) and `jt ls`.
func mySprintIssues(ctx context.Context, c *jira.Client, cfg *config.Config) ([]jira.Issue, string, error) {
	sprint, err := c.ActiveSprint(ctx, cfg.BoardID)
	if err == nil && sprint != nil {
		issues, err := c.SprintIssues(ctx, sprint.ID, mineOrUnassigned)
		if err != nil {
			return nil, "", err
		}
		if len(issues) > 0 {
			header := fmt.Sprintf("Sprint: %s (%s – %s) · board %s",
				sprint.Name, sprint.StartDate.Local().Format("Jan 2"), sprint.EndDate.Local().Format("Jan 2"), cfg.BoardName)
			return issues, header, nil
		}
	}
	fmt.Fprintln(os.Stderr, "No active sprint tickets on board — showing your open issues instead.")
	issues, err := c.SearchJQL(ctx, mineOrUnassigned+" AND statusCategory != Done ORDER BY updated DESC")
	if err != nil {
		return nil, "", err
	}
	return issues, fmt.Sprintf("My open issues · board %s", cfg.BoardName), nil
}
