package jira

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

type Board struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // scrum | kanban
}

type Sprint struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	StartDate time.Time `json:"startDate"`
	EndDate   time.Time `json:"endDate"`
}

// Boards lists all boards visible to the user, paginated via isLast.
func (c *Client) Boards(ctx context.Context) ([]Board, error) {
	var all []Board
	startAt := 0
	for {
		q := url.Values{"startAt": {strconv.Itoa(startAt)}, "maxResults": {"50"}}
		var page struct {
			IsLast bool    `json:"isLast"`
			Values []Board `json:"values"`
		}
		if err := c.do(ctx, "GET", "/rest/agile/1.0/board", q, nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Values...)
		startAt += len(page.Values)
		if page.IsLast || len(page.Values) == 0 {
			return all, nil
		}
	}
}

// ActiveSprint returns the board's active sprint, or nil if none.
// Kanban boards make the Agile API return 400 here; callers treat any
// error as "no sprint" and fall back to the assigned-issues list.
func (c *Client) ActiveSprint(ctx context.Context, boardID int) (*Sprint, error) {
	q := url.Values{"state": {"active"}}
	var page struct {
		Values []Sprint `json:"values"`
	}
	if err := c.do(ctx, "GET", "/rest/agile/1.0/board/"+strconv.Itoa(boardID)+"/sprint", q, nil, &page); err != nil {
		return nil, err
	}
	if len(page.Values) == 0 {
		return nil, nil
	}
	return &page.Values[0], nil
}

// SprintIssues lists issues in a sprint (key + summary), paginated via startAt/total.
// jql, if non-empty, further filters within the sprint (e.g. "assignee = currentUser()").
func (c *Client) SprintIssues(ctx context.Context, sprintID int, jql string) ([]Issue, error) {
	var all []Issue
	startAt := 0
	for {
		q := url.Values{
			"startAt":    {strconv.Itoa(startAt)},
			"maxResults": {"50"},
			"fields":     {"summary,issuetype"},
		}
		if jql != "" {
			q.Set("jql", jql)
		}
		var page struct {
			Total  int     `json:"total"`
			Issues []Issue `json:"issues"`
		}
		if err := c.do(ctx, "GET", "/rest/agile/1.0/sprint/"+strconv.Itoa(sprintID)+"/issue", q, nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Issues...)
		startAt += len(page.Issues)
		if startAt >= page.Total || len(page.Issues) == 0 {
			return all, nil
		}
	}
}
