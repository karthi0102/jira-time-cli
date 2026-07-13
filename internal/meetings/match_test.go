package meetings

import (
	"testing"

	"github.com/karthi/jira-time-cli/internal/jira"
)

func mustConfig(t *testing.T, rules []Rule) *Config {
	t.Helper()
	isolateHome(t)
	c := &Config{Rules: rules}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func TestMatchTicketFirstRuleWinsCaseInsensitive(t *testing.T) {
	c := mustConfig(t, []Rule{
		{Match: "standup|retro", Ticket: "Sprint Ceremonies"},
		{Match: ".*", Ticket: "Meetings"},
	})
	if p, ok := c.MatchTicket("Daily STANDUP"); !ok || p != "Sprint Ceremonies" {
		t.Fatalf("want Sprint Ceremonies, got %q ok=%v", p, ok)
	}
	if p, ok := c.MatchTicket("Design sync"); !ok || p != "Meetings" {
		t.Fatalf("catch-all: want Meetings, got %q ok=%v", p, ok)
	}
}

func TestMatchTicketNoRuleMatches(t *testing.T) {
	c := mustConfig(t, []Rule{{Match: "standup", Ticket: "Sprint Ceremonies"}})
	if _, ok := c.MatchTicket("Design sync"); ok {
		t.Fatal("want no match")
	}
}

func issue(key, summary string) jira.Issue {
	var is jira.Issue
	is.Key = key
	is.Fields.Summary = summary
	return is
}

func TestResolveTicket(t *testing.T) {
	issues := []jira.Issue{
		issue("AB-1", "Implement login flow"),
		issue("AB-2", "Sprint 42 Meetings and Ceremonies"),
		issue("AB-3", "Meetings"),
	}
	// zero matches
	if got, n := ResolveTicket("Nonexistent", issues); n != 0 || got != nil {
		t.Fatalf("want 0 matches, got %d %v", n, got)
	}
	// one match, case-insensitive substring
	if got, n := ResolveTicket("login", issues); n != 1 || got.Key != "AB-1" {
		t.Fatalf("want AB-1, got %v (n=%d)", got, n)
	}
	// many matches → shortest summary wins
	if got, n := ResolveTicket("meetings", issues); n != 2 || got.Key != "AB-3" {
		t.Fatalf("want AB-3 of 2, got %v (n=%d)", got, n)
	}
}

func TestRoundUpSeconds(t *testing.T) {
	cases := []struct{ secs, roundMin, want int }{
		{25 * 60, 15, 30 * 60}, // 25m → 30m
		{30 * 60, 15, 30 * 60}, // exact stays
		{1, 15, 15 * 60},       // tiny rounds up
		{50 * 60, 0, 50 * 60},  // rounding disabled
	}
	for _, tc := range cases {
		if got := RoundUpSeconds(tc.secs, tc.roundMin); got != tc.want {
			t.Errorf("RoundUpSeconds(%d,%d) = %d, want %d", tc.secs, tc.roundMin, got, tc.want)
		}
	}
}

func TestIsLogged(t *testing.T) {
	logs := []jira.Worklog{
		{IssueKey: "AB-2", Comment: nil},
	}
	logs[0].ID = "1"
	if IsLogged(logs, "AB-2", "Daily Standup") {
		t.Fatal("nil comment must not match a titled meeting")
	}
	if !IsLogged(logs, "AB-2", "") {
		t.Fatal("empty title matches empty comment on same issue")
	}
	if IsLogged(logs, "AB-9", "") {
		t.Fatal("different issue must not match")
	}
}
