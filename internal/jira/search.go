package jira

import (
	"context"
	"net/url"
)

type Issue struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Summary   string `json:"summary"`
		IssueType struct {
			Name string `json:"name"`
		} `json:"issuetype"`
	} `json:"fields"`
}

// SearchJQL runs an enhanced-search JQL query, following nextPageToken pagination.
func (c *Client) SearchJQL(ctx context.Context, jql string) ([]Issue, error) {
	var all []Issue
	token := ""
	for {
		q := url.Values{"jql": {jql}, "fields": {"summary,issuetype"}, "maxResults": {"100"}}
		if token != "" {
			q.Set("nextPageToken", token)
		}
		var page struct {
			Issues        []Issue `json:"issues"`
			NextPageToken string  `json:"nextPageToken"`
		}
		if err := c.do(ctx, "GET", "/rest/api/3/search/jql", q, nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Issues...)
		if page.NextPageToken == "" {
			return all, nil
		}
		token = page.NextPageToken
	}
}
