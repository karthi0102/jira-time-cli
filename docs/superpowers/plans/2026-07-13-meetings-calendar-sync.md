# jt meetings — Calendar Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `jt meetings [date]` pulls the day's Google Calendar events via the `gws` CLI, maps each meeting to a current-sprint ticket by title-pattern rules, and logs worklogs in one confirmed batch.

**Architecture:** Two new internal packages — `internal/meetings` (rule config, matching, ticket resolution, dedup, rounding — all pure logic) and `internal/gcal` (subprocess wrapper around `gws calendar events list` with an exec seam for tests). One new command file `cmd/meetings.go` wires them to the existing `client()`, `mySprintIssues()`, `myWorklogs()`, and `AddWorklog()` paths. No Google auth inside jt.

**Tech Stack:** Go, cobra, existing internal packages (`config`, `cache`, `dates`, `duration`, `jira`, `ui`), `gws` CLI as runtime dependency.

**Spec:** `docs/superpowers/specs/2026-07-13-meetings-calendar-sync-design.md`

**Conventions used throughout (match existing code):**
- Module path `github.com/karthi/jira-time-cli`
- Tests use `t.Setenv("HOME", t.TempDir())` for config-dir isolation (see `internal/cache/cache_test.go`)
- Run tests with `go test ./internal/<pkg>/`; full suite `go test ./...`
- Commit after every green task

---

### Task 1: `internal/meetings` — config load/save with defaults

**Files:**
- Create: `internal/meetings/config.go`
- Test: `internal/meetings/config_test.go`

- [ ] **Step 1: Write the failing tests**

```go
package meetings

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return home
}

func TestLoadMissingFileErrors(t *testing.T) {
	isolateHome(t)
	if _, err := Load(); err == nil {
		t.Fatal("want error for missing meetings.json, got nil")
	}
}

func TestSaveLoadRoundTripWithDefaults(t *testing.T) {
	isolateHome(t)
	in := &Config{Rules: []Rule{{Match: "standup", Ticket: "Sprint Ceremonies"}}}
	if err := in.Save(); err != nil {
		t.Fatal(err)
	}
	out, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || out.Rules[0].Ticket != "Sprint Ceremonies" {
		t.Fatalf("rules not round-tripped: %+v", out.Rules)
	}
	// absent fields get defaults
	if out.RoundToMinutes != 15 {
		t.Fatalf("RoundToMinutes default: want 15, got %d", out.RoundToMinutes)
	}
	if !out.SkipDeclined {
		t.Fatal("SkipDeclined default: want true")
	}
}

func TestLoadExplicitValuesOverrideDefaults(t *testing.T) {
	isolateHome(t)
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"rules":[{"match":".*","ticket":"Meetings"}],"round_to_minutes":5,"skip_declined":false}`
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.RoundToMinutes != 5 || c.SkipDeclined {
		t.Fatalf("explicit values lost: %+v", c)
	}
}

func TestLoadRejectsBadRegexNamingRule(t *testing.T) {
	isolateHome(t)
	in := &Config{Rules: []Rule{{Match: "([bad", Ticket: "X"}}}
	if err := in.Save(); err != nil {
		t.Fatal(err)
	}
	_, err := Load()
	if err == nil {
		t.Fatal("want error for invalid regex")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/meetings/`
Expected: FAIL — package doesn't exist / undefined: Load, Config, Rule, Path

- [ ] **Step 3: Write the implementation**

```go
// Package meetings maps a day's calendar meetings onto current-sprint tickets:
// title-pattern rules live in ~/.config/jt/meetings.json, ticket patterns are
// resolved against sprint issues at runtime so per-sprint ticket IDs never
// appear in config.
package meetings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/karthi/jira-time-cli/internal/config"
)

// Rule maps meeting titles (case-insensitive regex) to a sprint ticket
// (case-insensitive substring of the ticket summary). First matching rule wins.
type Rule struct {
	Match  string `json:"match"`
	Ticket string `json:"ticket"`

	re *regexp.Regexp // compiled by Load
}

type Config struct {
	Rules          []Rule `json:"rules"`
	RoundToMinutes int    `json:"round_to_minutes"`
	SkipDeclined   bool   `json:"skip_declined"`
}

// Path returns ~/.config/jt/meetings.json (same dir as the main config).
func Path() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "meetings.json"), nil
}

// Load reads meetings.json and compiles every rule regex. Fields absent from
// the file keep their defaults (round_to_minutes 15, skip_declined true) —
// unmarshalling into a pre-populated struct leaves untouched fields alone.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("no meetings config — run `jt meetings init` first (%w)", err)
	}
	c := &Config{RoundToMinutes: 15, SkipDeclined: true}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("corrupt meetings config %s: %w", p, err)
	}
	for i := range c.Rules {
		re, err := regexp.Compile("(?i)" + c.Rules[i].Match)
		if err != nil {
			return nil, fmt.Errorf("rule %d: invalid match regex %q: %v", i+1, c.Rules[i].Match, err)
		}
		c.Rules[i].re = re
	}
	return c, nil
}

func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/meetings/`
Expected: PASS (4 tests)

- [ ] **Step 5: Commit**

```bash
git add internal/meetings/
git commit -m "feat(meetings): rule config load/save with defaults and regex validation"
```

---

### Task 2: `internal/meetings` — matching, ticket resolution, rounding, dedup

**Files:**
- Create: `internal/meetings/match.go`
- Test: `internal/meetings/match_test.go`

- [ ] **Step 1: Write the failing tests**

```go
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
	// build a worklog whose comment is "Daily Standup" via the jira package's
	// public surface: AddWorklog isn't callable here, so compare against
	// CommentText() of a hand-built ADF — simplest is a worklog with nil
	// comment (CommentText "") plus one real case using JSON.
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/meetings/`
Expected: FAIL — undefined: MatchTicket, ResolveTicket, RoundUpSeconds, IsLogged

- [ ] **Step 3: Write the implementation**

```go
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
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/meetings/`
Expected: PASS (all Task 1 + Task 2 tests)

- [ ] **Step 5: Commit**

```bash
git add internal/meetings/
git commit -m "feat(meetings): title matching, sprint ticket resolution, rounding, worklog dedup"
```

---

### Task 3: `internal/gcal` — day's events via gws subprocess

**Files:**
- Create: `internal/gcal/gcal.go`
- Test: `internal/gcal/gcal_test.go`

- [ ] **Step 1: Write the failing tests**

```go
package gcal

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fixture mirrors the Calendar API events.list response gws prints as JSON.
const fixture = `{
  "kind": "calendar#events",
  "items": [
    {
      "id": "ev1", "status": "confirmed", "summary": "Daily Standup",
      "start": {"dateTime": "2026-07-13T09:30:00+05:30"},
      "end":   {"dateTime": "2026-07-13T09:45:00+05:30"},
      "attendees": [{"self": true, "responseStatus": "accepted"}]
    },
    {
      "id": "ev2", "status": "confirmed", "summary": "Declined thing",
      "start": {"dateTime": "2026-07-13T10:00:00+05:30"},
      "end":   {"dateTime": "2026-07-13T11:00:00+05:30"},
      "attendees": [{"self": true, "responseStatus": "declined"}]
    },
    {
      "id": "ev3", "status": "confirmed", "summary": "Company Holiday",
      "start": {"date": "2026-07-13"},
      "end":   {"date": "2026-07-14"}
    },
    {
      "id": "ev4", "status": "cancelled", "summary": "Cancelled sync",
      "start": {"dateTime": "2026-07-13T12:00:00+05:30"},
      "end":   {"dateTime": "2026-07-13T12:30:00+05:30"}
    },
    {
      "id": "ev5", "status": "confirmed", "summary": "Zero length",
      "start": {"dateTime": "2026-07-13T13:00:00+05:30"},
      "end":   {"dateTime": "2026-07-13T13:00:00+05:30"}
    },
    {
      "id": "ev6", "status": "confirmed", "summary": "Design Review",
      "start": {"dateTime": "2026-07-13T15:00:00+05:30"},
      "end":   {"dateTime": "2026-07-13T16:00:00+05:30"}
    }
  ]
}`

func stubGws(t *testing.T, out []byte, err error) {
	t.Helper()
	orig := runGws
	runGws = func(ctx context.Context, args ...string) ([]byte, error) { return out, err }
	t.Cleanup(func() { runGws = orig })
}

func TestDayEventsFiltersAndParses(t *testing.T) {
	stubGws(t, []byte(fixture), nil)
	day := time.Date(2026, 7, 13, 0, 0, 0, 0, time.Local)

	evs, err := DayEvents(context.Background(), day, true)
	if err != nil {
		t.Fatal(err)
	}
	// declined, all-day, cancelled, zero-length all dropped
	if len(evs) != 2 {
		t.Fatalf("want 2 events, got %d: %+v", len(evs), evs)
	}
	if evs[0].Title != "Daily Standup" || evs[1].Title != "Design Review" {
		t.Fatalf("wrong events: %+v", evs)
	}
	if got := evs[0].End.Sub(evs[0].Start); got != 15*time.Minute {
		t.Fatalf("standup duration: want 15m, got %v", got)
	}
}

func TestDayEventsKeepsDeclinedWhenConfigured(t *testing.T) {
	stubGws(t, []byte(fixture), nil)
	day := time.Date(2026, 7, 13, 0, 0, 0, 0, time.Local)
	evs, err := DayEvents(context.Background(), day, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 {
		t.Fatalf("want 3 events with declined kept, got %d", len(evs))
	}
}

func TestDayEventsPropagatesGwsError(t *testing.T) {
	stubGws(t, nil, errors.New("gws exploded"))
	_, err := DayEvents(context.Background(), time.Now(), true)
	if err == nil {
		t.Fatal("want error from gws failure")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/gcal/`
Expected: FAIL — package doesn't exist / undefined: DayEvents, runGws

- [ ] **Step 3: Write the implementation**

```go
// Package gcal fetches a day's Google Calendar events by shelling out to the
// gws CLI. jt holds no Google credentials — auth lives entirely in gws.
package gcal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Event is one attendable calendar meeting (filters already applied).
type Event struct {
	ID    string
	Title string
	Start time.Time
	End   time.Time
}

// runGws executes the gws binary; a var so tests substitute canned output.
var runGws = func(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gws", args...)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		var execErr *exec.Error
		if errors.As(err, &execErr) && errors.Is(execErr.Err, exec.ErrNotFound) {
			return nil, fmt.Errorf("gws CLI not found — install and authenticate gws first (see README)")
		}
		return nil, fmt.Errorf("gws failed: %v — %s", err, strings.TrimSpace(stderr.String()))
	}
	return out.Bytes(), nil
}

type apiEvent struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
	Start   struct {
		DateTime string `json:"dateTime"`
		Date     string `json:"date"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
		Date     string `json:"date"`
	} `json:"end"`
	Attendees []struct {
		Self           bool   `json:"self"`
		ResponseStatus string `json:"responseStatus"`
	} `json:"attendees"`
}

// DayEvents lists the primary calendar's events for the given local day and
// filters out everything that isn't attendable meeting time: cancelled events,
// all-day events (date, no dateTime), zero-duration events, and — when
// skipDeclined — events the user declined.
func DayEvents(ctx context.Context, day time.Time, skipDeclined bool) ([]Event, error) {
	timeMin := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
	params, err := json.Marshal(map[string]any{
		"calendarId":   "primary",
		"timeMin":      timeMin.Format(time.RFC3339),
		"timeMax":      timeMin.AddDate(0, 0, 1).Format(time.RFC3339),
		"singleEvents": true,
		"orderBy":      "startTime",
		"maxResults":   250,
	})
	if err != nil {
		return nil, err
	}
	out, err := runGws(ctx, "calendar", "events", "list", "--params", string(params))
	if err != nil {
		return nil, err
	}

	var resp struct {
		Items []apiEvent `json:"items"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("unexpected gws output: %w", err)
	}

	var evs []Event
	for _, it := range resp.Items {
		if it.Status == "cancelled" || it.Start.DateTime == "" || it.End.DateTime == "" {
			continue // cancelled or all-day
		}
		if skipDeclined && declinedBySelf(it) {
			continue
		}
		start, err := time.Parse(time.RFC3339, it.Start.DateTime)
		if err != nil {
			continue
		}
		end, err := time.Parse(time.RFC3339, it.End.DateTime)
		if err != nil || !end.After(start) {
			continue // unparseable or zero-duration
		}
		evs = append(evs, Event{ID: it.ID, Title: it.Summary, Start: start.Local(), End: end.Local()})
	}
	return evs, nil
}

func declinedBySelf(it apiEvent) bool {
	for _, a := range it.Attendees {
		if a.Self {
			return a.ResponseStatus == "declined"
		}
	}
	return false
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/gcal/`
Expected: PASS (3 tests)

- [ ] **Step 5: Commit**

```bash
git add internal/gcal/
git commit -m "feat(gcal): fetch day's calendar events via gws subprocess with attendability filters"
```

---

### Task 4: `cmd/meetings.go` — review table + batch log flow

**Files:**
- Create: `cmd/meetings.go`

No unit tests at the cmd layer (repo convention — cmd files are thin wiring over tested internals). Verification: build + vet + manual smoke.

- [ ] **Step 1: Write the command**

```go
package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
	"github.com/karthi/jira-time-cli/internal/gcal"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/meetings"
	"github.com/karthi/jira-time-cli/internal/ui"
)

var meetingsRefresh bool

// meetingRow is one calendar event annotated with its logging fate.
type meetingRow struct {
	ev     gcal.Event
	issue  *jira.Issue
	secs   int
	status string // "ok" | "unmatched" | "already logged"
}

var meetingsCmd = &cobra.Command{
	Use:   "meetings [today|yesterday|YYYY-MM-DD]",
	Short: "Log meeting time from Google Calendar (via gws)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dateArg := ""
		if len(args) == 1 {
			dateArg = args[0]
		}
		day, err := dates.Resolve(dateArg, time.Now())
		if err != nil {
			return err
		}

		mcfg, err := meetings.Load()
		if err != nil {
			return err
		}
		c, cfg, err := client()
		if err != nil {
			return err
		}
		ctx := cmd.Context()

		events, err := gcal.DayEvents(ctx, day, mcfg.SkipDeclined)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			fmt.Printf("No meetings on %s.\n", dates.DayLabel(day))
			return nil
		}

		issues, sprintLabel, err := mySprintIssues(ctx, c, cfg, meetingsRefresh)
		if err != nil {
			return err
		}
		existing, _, err := myWorklogs(ctx, c, day, day)
		if err != nil {
			return err
		}
		baseline := 0
		for _, l := range existing {
			baseline += l.TimeSpentSeconds
		}

		rows := make([]meetingRow, 0, len(events))
		toLog := 0
		toLogSecs := 0
		for _, ev := range events {
			row := meetingRow{ev: ev, secs: meetings.RoundUpSeconds(int(ev.End.Sub(ev.Start).Seconds()), mcfg.RoundToMinutes)}
			pattern, ok := mcfg.MatchTicket(ev.Title)
			if !ok {
				row.status = "unmatched"
				rows = append(rows, row)
				continue
			}
			issue, n := meetings.ResolveTicket(pattern, issues)
			if n == 0 {
				row.status = "unmatched"
				rows = append(rows, row)
				continue
			}
			if n > 1 {
				fmt.Fprintf(os.Stderr, "warning: %q matches %d sprint tickets — using %s\n", pattern, n, issue.Key)
			}
			row.issue = issue
			if meetings.IsLogged(existing, issue.Key, ev.Title) {
				row.status = "already logged"
			} else {
				row.status = "ok"
				toLog++
				toLogSecs += row.secs
			}
			rows = append(rows, row)
		}

		fmt.Printf("Board: %s", ui.BoardStyle.Render(cfg.BoardName))
		if sprintLabel != "" {
			fmt.Printf(" · Sprint: %s", ui.BoardStyle.Render(sprintLabel))
		}
		fmt.Printf("\nMeetings on %s:\n\n", dates.DayLabel(day))
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "Time\tMeeting\tTicket\tDur\tStatus")
		for _, r := range rows {
			ticket := "—"
			if r.issue != nil {
				ticket = r.issue.Key
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
				r.ev.Start.Format("15:04"), r.ev.Title, ticket, duration.Format(r.secs), r.status)
		}
		tw.Flush()
		fmt.Println()

		if toLog == 0 {
			fmt.Println("Nothing to log.")
			return nil
		}
		yes, err := ui.AskYesNo(fmt.Sprintf("Log %d entr%s totalling %s?", toLog, plural(toLog, "y", "ies"), duration.Format(toLogSecs)), true)
		if err != nil {
			return err
		}
		if !yes {
			fmt.Println("Aborted — nothing logged.")
			return nil
		}

		logged := 0
		failed := 0
		for _, r := range rows {
			if r.status != "ok" {
				continue
			}
			if _, err := c.AddWorklog(ctx, r.issue.Key, r.ev.Start, r.secs, r.ev.Title); err != nil {
				failed++
				fmt.Fprintf(os.Stderr, "✗ %s → %s: %v\n", r.ev.Title, r.issue.Key, err)
				continue
			}
			logged++
			baseline += r.secs
			fmt.Printf("✓ Logged %s on %s — %s\n", duration.Format(r.secs), r.issue.Key, r.ev.Title)
		}
		fmt.Printf("\nTotal logged on %s: %s\n", dates.DayLabel(day),
			ui.LoggedChip(duration.Format(baseline), baseline, cfg.ExpectedHours))
		if failed > 0 {
			return fmt.Errorf("%d of %d entries failed — re-run is safe, logged meetings are deduped", failed, logged+failed)
		}
		return nil
	},
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func init() {
	meetingsCmd.Flags().BoolVarP(&meetingsRefresh, "refresh", "r", false, "bypass sprint ticket cache and pull fresh from Jira")
	rootCmd.AddCommand(meetingsCmd)
}
```

- [ ] **Step 2: Build and vet**

Run: `go build ./... && go vet ./...`
Expected: clean

- [ ] **Step 3: Manual smoke test (read-only path)**

Run: `go run . meetings 2026-07-12` (a day with meetings), answer `n` at the confirm.
Expected: table renders with correct matching/dedup statuses; `n` aborts with nothing logged. (Requires a real meetings.json — create one by hand or after Task 5 use `jt meetings init`.)

- [ ] **Step 4: Commit**

```bash
git add cmd/meetings.go
git commit -m "feat: jt meetings — calendar review table + one-confirm batch worklog"
```

---

### Task 5: `jt meetings init` subcommand

**Files:**
- Modify: `cmd/meetings.go` (append subcommand + registration in `init()`)

- [ ] **Step 1: Write the subcommand**

Append to `cmd/meetings.go`:

```go
var meetingsInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Write a starter meetings.json and show today's meetings + sprint tickets",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := meetings.Path()
		if err != nil {
			return err
		}
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s already exists — edit it directly", p)
		}
		starter := &meetings.Config{
			Rules: []meetings.Rule{
				{Match: "standup|retro|planning|refinement", Ticket: "Sprint Ceremonies"},
				{Match: ".*", Ticket: "Meetings"},
			},
			RoundToMinutes: 15,
			SkipDeclined:   true,
		}
		if err := starter.Save(); err != nil {
			return err
		}
		fmt.Printf("Wrote starter config: %s\nEdit rules to match your meeting titles and sprint ticket summaries.\n\n", p)

		// Best-effort context to help author rules — failures here don't fail init.
		ctx := cmd.Context()
		if c, cfg, err := client(); err == nil {
			if issues, _, err := mySprintIssues(ctx, c, cfg, false); err == nil {
				fmt.Println("Current sprint tickets:")
				for _, is := range issues {
					fmt.Printf("  %s  %s\n", is.Key, is.Fields.Summary)
				}
				fmt.Println()
			}
		}
		if day, err := dates.Resolve("", time.Now()); err == nil {
			if evs, err := gcal.DayEvents(ctx, day, true); err == nil {
				fmt.Println("Today's meetings:")
				for _, ev := range evs {
					fmt.Printf("  %s  %s\n", ev.Start.Format("15:04"), ev.Title)
				}
			} else {
				fmt.Fprintf(os.Stderr, "note: could not list today's meetings: %v\n", err)
			}
		}
		return nil
	},
}
```

And in the existing `init()` function add, before `rootCmd.AddCommand(meetingsCmd)`:

```go
	meetingsCmd.AddCommand(meetingsInitCmd)
```

- [ ] **Step 2: Build and smoke test**

Run: `go build ./... && go run . meetings init`
Expected: writes `~/.config/jt/meetings.json`, prints sprint tickets and today's meetings. Second run refuses with "already exists".

- [ ] **Step 3: Commit**

```bash
git add cmd/meetings.go
git commit -m "feat: jt meetings init — starter config plus rule-authoring context"
```

---

### Task 6: full suite, README, final verification

**Files:**
- Modify: `README.md` (add `jt meetings` section)

- [ ] **Step 1: Run the full test suite**

Run: `go test ./...`
Expected: PASS — all packages including the two new ones

- [ ] **Step 2: End-to-end smoke test (writes to Jira)**

Run: `go run . meetings` on a day with at least one matched meeting, confirm `y`.
Expected: worklogs appear (`go run . worklogs`), comments equal meeting titles. Re-run `go run . meetings` — same meetings now show "already logged", "Nothing to log."

- [ ] **Step 3: Update README**

Add a `### jt meetings` section under Commands covering: requires `gws` CLI installed + authenticated; `jt meetings init` to create `~/.config/jt/meetings.json`; rule format (first-match-wins regex → ticket summary substring resolved per sprint); review table + single confirm; dedup semantics (same ticket + same day + comment == meeting title → skipped); `--refresh` flag. Follow the existing README section style.

- [ ] **Step 4: Commit**

```bash
git add README.md
git commit -m "docs: README section for jt meetings calendar sync"
```
