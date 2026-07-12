package jira

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// jiraTimeFmt is Jira Cloud's required worklog timestamp layout.
const jiraTimeFmt = "2006-01-02T15:04:05.000-0700"

// adf is a minimal Atlassian Document Format doc: one paragraph of plain text.
type adf struct {
	Type    string `json:"type"`
	Version int    `json:"version,omitempty"`
	Content []adf  `json:"content,omitempty"`
	Text    string `json:"text,omitempty"`
}

func newADF(text string) *adf {
	return &adf{Type: "doc", Version: 1, Content: []adf{
		{Type: "paragraph", Content: []adf{{Type: "text", Text: text}}},
	}}
}

func (a *adf) plainText() string {
	if a == nil {
		return ""
	}
	if a.Type == "text" {
		return a.Text
	}
	out := ""
	for i := range a.Content {
		out += a.Content[i].plainText()
	}
	return out
}

type Worklog struct {
	ID               string `json:"id"`
	IssueKey         string `json:"-"` // filled by ListWorklogs
	TimeSpentSeconds int    `json:"timeSpentSeconds"`
	Started          string `json:"started"`
	Author           struct {
		AccountID string `json:"accountId"`
	} `json:"author"`
	Comment *adf `json:"comment,omitempty"`
}

func (w *Worklog) StartedTime() time.Time {
	t, _ := time.Parse(jiraTimeFmt, w.Started)
	return t
}

func (w *Worklog) CommentText() string { return w.Comment.plainText() }

type worklogWrite struct {
	Started          string `json:"started,omitempty"`
	TimeSpentSeconds int    `json:"timeSpentSeconds,omitempty"`
	Comment          *adf   `json:"comment,omitempty"`
}

func (c *Client) AddWorklog(ctx context.Context, issueKey string, started time.Time, seconds int, comment string) (*Worklog, error) {
	body := worklogWrite{Started: started.Format(jiraTimeFmt), TimeSpentSeconds: seconds}
	if comment != "" {
		body.Comment = newADF(comment)
	}
	var wl Worklog
	if err := c.do(ctx, "POST", "/rest/api/3/issue/"+issueKey+"/worklog", nil, body, &wl); err != nil {
		return nil, err
	}
	wl.IssueKey = issueKey
	return &wl, nil
}

// ListWorklogs fetches ALL worklogs on an issue (all authors), paginated.
func (c *Client) ListWorklogs(ctx context.Context, issueKey string) ([]Worklog, error) {
	var all []Worklog
	startAt := 0
	for {
		q := url.Values{"startAt": {strconv.Itoa(startAt)}, "maxResults": {"100"}}
		var page struct {
			StartAt    int       `json:"startAt"`
			MaxResults int       `json:"maxResults"`
			Total      int       `json:"total"`
			Worklogs   []Worklog `json:"worklogs"`
		}
		if err := c.do(ctx, "GET", "/rest/api/3/issue/"+issueKey+"/worklog", q, nil, &page); err != nil {
			return nil, err
		}
		for i := range page.Worklogs {
			page.Worklogs[i].IssueKey = issueKey
		}
		all = append(all, page.Worklogs...)
		startAt += len(page.Worklogs)
		if startAt >= page.Total || len(page.Worklogs) == 0 {
			return all, nil
		}
	}
}

// UpdateWorklog patches only the provided (non-nil) fields.
func (c *Client) UpdateWorklog(ctx context.Context, issueKey, id string, started *time.Time, seconds *int, comment *string) error {
	var body worklogWrite
	if started != nil {
		body.Started = started.Format(jiraTimeFmt)
	}
	if seconds != nil {
		body.TimeSpentSeconds = *seconds
	}
	if comment != nil {
		body.Comment = newADF(*comment)
	}
	if body.Started == "" && body.TimeSpentSeconds == 0 && body.Comment == nil {
		return fmt.Errorf("nothing to update — pass --time, --comment, --date, or --at")
	}
	return c.do(ctx, "PUT", "/rest/api/3/issue/"+issueKey+"/worklog/"+id, nil, body, nil)
}

func (c *Client) DeleteWorklog(ctx context.Context, issueKey, id string) error {
	return c.do(ctx, "DELETE", "/rest/api/3/issue/"+issueKey+"/worklog/"+id, nil, nil, nil)
}
