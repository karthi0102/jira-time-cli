package meetings

import (
	"strings"

	"github.com/karthi/jira-time-cli/internal/jira"
)

// MatchTicket returns the ticket pattern of the first rule whose regex matches
// the meeting title. ok=false when no rule matches (meeting is skipped, visibly).
func (c *Config) MatchTicket(title string) (pattern string, ok bool) {
	for i := range c.Rules {
		if c.Rules[i].re.MatchString(title) {
			return c.Rules[i].Ticket, true
		}
	}
	return "", false
}

// ResolveTicket finds sprint issues whose summary contains pattern
// (case-insensitive). Returns the winner and the total match count: with
// several matches the shortest summary wins — the sprint's generic "Meetings"
// ticket beats "Sprint 42 Meetings and Ceremonies" (caller warns when n > 1).
func ResolveTicket(pattern string, issues []jira.Issue) (*jira.Issue, int) {
	needle := strings.ToLower(pattern)
	var best *jira.Issue
	n := 0
	for i := range issues {
		if strings.Contains(strings.ToLower(issues[i].Fields.Summary), needle) {
			n++
			if best == nil || len(issues[i].Fields.Summary) < len(best.Fields.Summary) {
				best = &issues[i]
			}
		}
	}
	return best, n
}

// RoundUpSeconds rounds secs up to the next multiple of roundMin minutes.
// roundMin <= 0 disables rounding.
func RoundUpSeconds(secs, roundMin int) int {
	if roundMin <= 0 {
		return secs
	}
	step := roundMin * 60
	return (secs + step - 1) / step * step
}

// IsLogged reports whether a worklog for this meeting already exists: same
// issue, comment text equal to the meeting title. Caller passes worklogs
// already scoped to the target day, so no date check happens here.
func IsLogged(logs []jira.Worklog, issueKey, title string) bool {
	for i := range logs {
		if logs[i].IssueKey == issueKey && logs[i].CommentText() == title {
			return true
		}
	}
	return false
}
