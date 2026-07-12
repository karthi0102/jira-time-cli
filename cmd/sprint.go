package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/karthi/jira-time-cli/internal/cache"
	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/ui"
)

// mineOrUnassigned restricts sprint/board issue listings to tickets that are
// actionable by me: mine, or free for anyone to pick up.
const mineOrUnassigned = "(assignee = currentUser() OR assignee is EMPTY)"

// sprintIssuesCacheTTL is effectively "forever" — the sprint ticket list only
// changes when the sprint itself changes, which is infrequent. `jt ls`/`jt log`
// always serve the cache once populated; pass --refresh to force a live pull.
const sprintIssuesCacheTTL = 10 * 365 * 24 * time.Hour

type sprintIssuesCached struct {
	Issues      []jira.Issue
	SprintLabel string
}

// mySprintIssues returns the active sprint's issues (mine or unassigned) for the
// configured board, plus a plain sprint label ("" when falling back). Falls back
// to my open issues when the board has no active sprint (kanban board, or a scrum
// board between sprints) — a fallback notice is printed to stderr in that case.
// Shared by `jt log` (interactive) and `jt ls`. Results are cached per board for
// sprintIssuesCacheTTL; pass refresh=true (jt ls/log --refresh) to force a live pull.
func mySprintIssues(ctx context.Context, c *jira.Client, cfg *config.Config, refresh bool) (issues []jira.Issue, sprintLabel string, err error) {
	cacheKey := fmt.Sprintf("sprint-issues-%d", cfg.BoardID)
	if !refresh {
		if cached, ok := cache.Load[sprintIssuesCached](cacheKey, sprintIssuesCacheTTL); ok {
			return cached.Issues, cached.SprintLabel, nil
		}
	}

	sprint, err := c.ActiveSprint(ctx, cfg.BoardID)
	if err == nil && sprint != nil {
		issues, err = c.SprintIssues(ctx, sprint.ID, mineOrUnassigned)
		if err != nil {
			return nil, "", err
		}
		if len(issues) > 0 {
			sprintLabel = fmt.Sprintf("%s (%s – %s)",
				sprint.Name, sprint.StartDate.Local().Format("Jan 2"), sprint.EndDate.Local().Format("Jan 2"))
			cache.Save(cacheKey, sprintIssuesCached{Issues: issues, SprintLabel: sprintLabel})
			return issues, sprintLabel, nil
		}
	}
	fmt.Fprintln(os.Stderr, "No active sprint tickets on board — showing your open issues instead.")
	issues, err = c.SearchJQL(ctx, mineOrUnassigned+" AND statusCategory != Done ORDER BY updated DESC")
	if err != nil {
		return nil, "", err
	}
	cache.Save(cacheKey, sprintIssuesCached{Issues: issues, SprintLabel: ""})
	return issues, "", nil
}

// loggedOn returns total seconds I've logged on the given day across all issues.
func loggedOn(ctx context.Context, c *jira.Client, day time.Time) (int, error) {
	logs, _, err := myWorklogs(ctx, c, day, day)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, l := range logs {
		total += l.TimeSpentSeconds
	}
	return total, nil
}

// loggedToday returns total seconds I've logged today across all issues.
func loggedToday(ctx context.Context, c *jira.Client) (int, error) {
	today, err := dates.Resolve("", time.Now())
	if err != nil {
		return 0, err
	}
	return loggedOn(ctx, c, today)
}

// printContextSummary prints board, sprint (if any), and today's logged time —
// shown before the issue picker in `jt log` and before the ticket list in `jt ls`.
func printContextSummary(ctx context.Context, c *jira.Client, cfg *config.Config, sprintLabel string) {
	fmt.Printf("Board: %s\n", ui.BoardStyle.Render(cfg.BoardName))
	if sprintLabel != "" {
		fmt.Printf("Sprint: %s\n", ui.BoardStyle.Render(sprintLabel))
	} else {
		fmt.Println("Sprint: none active")
	}
	if secs, err := loggedToday(ctx, c); err == nil {
		fmt.Printf("Logged today: %s\n", ui.LoggedChip(duration.Format(secs), secs, cfg.ExpectedHours))
	}
	fmt.Println()
}
