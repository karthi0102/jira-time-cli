# Jira Time CLI (`jt`) MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Worklog-first Jira CLI: `week` timesheet view is the product, `log` (interactive, sprint-aware) is the verb.

**Architecture:** Single Go binary (`jt`). Cobra commands are thin shells; all logic lives in `internal/` packages with unit tests. Jira Cloud REST v3 + Agile 1.0 over plain `net/http` (no SDK). No local DB — Jira is source of truth. Interactive pieces (issue picker, date stepper) are small bubbletea models, isolated in `internal/ui` so everything else stays testable.

**Tech Stack:** Go 1.26, spf13/cobra, zalando/go-keyring, charmbracelet/bubbletea + lipgloss, stdlib `text/tabwriter`, `net/http/httptest` for API tests.

**Spec deviations (approved rationale):**
- `edit`/`rm` take `<ISSUE-KEY> <WORKLOG-ID>` (spec said worklog-id only) — Jira's API requires the issue for worklog mutations. `ls` prints both so copy-paste works.
- `--at` default: current time if logging today, `09:00` for backdated days.

---

## Project Structure

```
jira-time-cli/
├── go.mod                          # module github.com/karthi/jira-time-cli (adjust to real GitHub user before publish)
├── main.go                         # entry → cmd.Execute()
├── cmd/                            # cobra commands (thin: parse flags, call internal, print)
│   ├── root.go                     # root cmd "jt", shared client/config helpers
│   ├── auth.go                     # auth: prompt site/email/token, verify, board picker
│   ├── board.go                    # board: list boards, switch active
│   ├── log.go                      # log: args fast-path + no-args interactive
│   ├── week.go                     # week: timesheet table, --last
│   ├── ls.go                       # ls: worklogs for day/range with IDs
│   ├── edit.go                     # edit ISSUE-KEY WORKLOG-ID [flags]
│   ├── rm.go                       # rm ISSUE-KEY WORKLOG-ID
│   └── issues.go                   # issues: my open issues
├── internal/
│   ├── duration/
│   │   ├── duration.go             # Parse("1h30m") → seconds; Format(seconds) → "1h 30m"
│   │   └── duration_test.go
│   ├── dates/
│   │   ├── dates.go                # Resolve("yesterday"), WithTime("14:00"), DayLabel, WeekBounds
│   │   └── dates_test.go
│   ├── config/
│   │   ├── config.go               # ~/.config/jt/config.json: site, email, boardID, boardName, expectedHours
│   │   └── config_test.go
│   ├── secret/
│   │   └── secret.go               # keyring set/get; 0600-file fallback + warning
│   ├── jira/
│   │   ├── client.go               # Client, do(): basic auth, 429/5xx retry, error wrap
│   │   ├── client_test.go
│   │   ├── myself.go               # GET /rest/api/3/myself → accountId
│   │   ├── search.go               # GET /rest/api/3/search/jql (paginated)
│   │   ├── worklog.go              # add/list/update/delete worklogs, ADF comment, JiraTime
│   │   ├── worklog_test.go
│   │   ├── agile.go                # boards, active sprint, sprint issues
│   │   └── agile_test.go
│   ├── timesheet/
│   │   ├── timesheet.go            # Build(): worklogs → days × issues Grid
│   │   ├── timesheet_test.go
│   │   └── render.go               # Render(): tabwriter table, gap highlight
│   └── ui/
│       ├── issuepicker.go          # bubbletea list: "❯ KEY  summary"
│       ├── datestepper.go          # bubbletea: ◀ Sat 2026-07-11 ▶, ←/→, weekends incl.
│       └── prompt.go               # stdin prompts: duration (validated), comment
├── .goreleaser.yaml
├── .gitignore
└── README.md
```

Dependency direction: `cmd → internal/{jira,timesheet,ui,config,secret}` and `{timesheet,ui} → {jira types, dates, duration}`. Nothing imports `cmd`.

---

### Task 1: Project scaffold

**Files:**
- Create: `go.mod`, `main.go`, `cmd/root.go`, `.gitignore`

- [ ] **Step 1: Init repo and module**

```bash
cd /Users/karthi/Development/ideas/jira-time-cli
git init
go mod init github.com/karthi/jira-time-cli
printf 'jt\ndist/\n' > .gitignore
```

- [ ] **Step 2: Write entrypoint and root command**

`main.go`:
```go
package main

import (
	"fmt"
	"os"

	"github.com/karthi/jira-time-cli/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
```

`cmd/root.go`:
```go
package cmd

import (
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "jt",
	Short:         "Worklog-first Jira time tracking: see where your week went",
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	return rootCmd.Execute()
}
```

- [ ] **Step 3: Fetch deps, build, run**

```bash
go get github.com/spf13/cobra@latest
go build -o jt . && ./jt --help
```
Expected: help text with "Worklog-first Jira time tracking".

- [ ] **Step 4: Commit**

```bash
git add -A && git commit -m "feat: scaffold jt CLI with cobra root"
```

---

### Task 2: Duration parser

**Files:**
- Create: `internal/duration/duration.go`
- Test: `internal/duration/duration_test.go`

- [ ] **Step 1: Write failing tests**

`internal/duration/duration_test.go`:
```go
package duration

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want int
		err  bool
	}{
		{"2h", 7200, false},
		{"1h30m", 5400, false},
		{"90m", 5400, false},
		{"0.5h", 1800, false},
		{"45m", 2700, false},
		{"", 0, true},
		{"abc", 0, true},
		{"0h", 0, true},
		{"-1h", 0, true},
		{"2h30", 0, true},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if c.err != (err != nil) {
			t.Errorf("Parse(%q) err = %v, want err=%v", c.in, err, c.err)
			continue
		}
		if !c.err && got != c.want {
			t.Errorf("Parse(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{7200, "2h"},
		{5400, "1h 30m"},
		{2700, "45m"},
		{0, "0m"},
	}
	for _, c := range cases {
		if got := Format(c.in); got != c.want {
			t.Errorf("Format(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/duration/`
Expected: FAIL — `undefined: Parse`

- [ ] **Step 3: Implement**

`internal/duration/duration.go`:
```go
// Package duration parses human worklog durations (2h, 1h30m, 90m, 0.5h) into seconds.
package duration

import (
	"fmt"
	"regexp"
	"strconv"
)

var re = regexp.MustCompile(`^(?:(\d+(?:\.\d+)?)h)?(?:(\d+)m)?$`)

// Parse converts "2h", "1h30m", "90m", "0.5h" into seconds.
func Parse(s string) (int, error) {
	m := re.FindStringSubmatch(s)
	if m == nil || (m[1] == "" && m[2] == "") {
		return 0, fmt.Errorf("invalid duration %q (examples: 2h, 1h30m, 90m, 0.5h)", s)
	}
	var secs float64
	if m[1] != "" {
		h, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return 0, fmt.Errorf("invalid hours in %q", s)
		}
		secs += h * 3600
	}
	if m[2] != "" {
		min, err := strconv.Atoi(m[2])
		if err != nil {
			return 0, fmt.Errorf("invalid minutes in %q", s)
		}
		secs += float64(min) * 60
	}
	if secs <= 0 {
		return 0, fmt.Errorf("duration must be positive, got %q", s)
	}
	return int(secs + 0.5), nil
}

// Format renders seconds as "2h", "1h 30m", or "45m".
func Format(secs int) string {
	h, m := secs/3600, (secs%3600)/60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dm", m)
	}
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/duration/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/duration && git commit -m "feat: duration parser (2h, 1h30m, 90m, 0.5h)"
```

---

### Task 3: Date helpers

**Files:**
- Create: `internal/dates/dates.go`
- Test: `internal/dates/dates_test.go`

- [ ] **Step 1: Write failing tests**

`internal/dates/dates_test.go`:
```go
package dates

import (
	"testing"
	"time"
)

var now = time.Date(2026, 7, 12, 15, 30, 0, 0, time.Local) // Sunday

func TestResolve(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
		err  bool
	}{
		{"", time.Date(2026, 7, 12, 0, 0, 0, 0, time.Local), false},
		{"today", time.Date(2026, 7, 12, 0, 0, 0, 0, time.Local), false},
		{"yesterday", time.Date(2026, 7, 11, 0, 0, 0, 0, time.Local), false},
		{"2026-07-10", time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local), false},
		{"garbage", time.Time{}, true},
	}
	for _, c := range cases {
		got, err := Resolve(c.in, now)
		if c.err != (err != nil) {
			t.Fatalf("Resolve(%q) err = %v, want err=%v", c.in, err, c.err)
		}
		if !c.err && !got.Equal(c.want) {
			t.Errorf("Resolve(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestWithTime(t *testing.T) {
	day := time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local)
	got, err := WithTime(day, "14:00")
	if err != nil || got.Hour() != 14 || got.Minute() != 0 {
		t.Fatalf("WithTime = %v, err %v; want 14:00", got, err)
	}
	if _, err := WithTime(day, "25:99"); err == nil {
		t.Error("WithTime(25:99) should error")
	}
}

func TestDayLabel(t *testing.T) {
	if got := DayLabel(time.Date(2026, 7, 11, 0, 0, 0, 0, time.Local)); got != "Sat 2026-07-11" {
		t.Errorf("DayLabel = %q, want %q", got, "Sat 2026-07-11")
	}
}

func TestWeekBounds(t *testing.T) {
	mon, sun := WeekBounds(now) // Sunday 2026-07-12
	if mon.Format("2006-01-02") != "2026-07-06" || sun.Format("2006-01-02") != "2026-07-12" {
		t.Errorf("WeekBounds = %v..%v, want 2026-07-06..2026-07-12", mon, sun)
	}
	mon2, _ := WeekBounds(time.Date(2026, 7, 6, 10, 0, 0, 0, time.Local)) // a Monday
	if mon2.Format("2006-01-02") != "2026-07-06" {
		t.Errorf("WeekBounds(Monday) mon = %v, want 2026-07-06", mon2)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/dates/`
Expected: FAIL — `undefined: Resolve`

- [ ] **Step 3: Implement**

`internal/dates/dates.go`:
```go
// Package dates resolves human date words and computes week boundaries.
// Weeks run Monday–Sunday; weekends are first-class (never skipped).
package dates

import (
	"fmt"
	"time"
)

// Resolve turns "", "today", "yesterday", or "YYYY-MM-DD" into a local midnight time.
func Resolve(s string, now time.Time) (time.Time, error) {
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	}
	switch s {
	case "", "today":
		return day(now), nil
	case "yesterday":
		return day(now.AddDate(0, 0, -1)), nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q (want today, yesterday, or YYYY-MM-DD)", s)
	}
	return t, nil
}

// WithTime sets clock time "HH:MM" on a date.
func WithTime(d time.Time, at string) (time.Time, error) {
	t, err := time.ParseInLocation("15:04", at, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time %q (want HH:MM, e.g. 14:00)", at)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, time.Local), nil
}

// DayLabel renders "Sat 2026-07-11".
func DayLabel(t time.Time) string {
	return t.Format("Mon 2006-01-02")
}

// WeekBounds returns Monday and Sunday (midnight) of t's week.
func WeekBounds(t time.Time) (mon, sun time.Time) {
	wd := int(t.Weekday()) // Sunday=0
	if wd == 0 {
		wd = 7
	}
	mon = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -(wd - 1))
	return mon, mon.AddDate(0, 0, 6)
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/dates/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/dates && git commit -m "feat: date helpers (resolve, week bounds, day labels)"
```

---

### Task 4: Config

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write failing tests**

`internal/config/config_test.go`:
```go
package config

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundtrip(t *testing.T) {
	dir := t.TempDir()
	pathFn = func() (string, error) { return filepath.Join(dir, "config.json"), nil }
	defer func() { pathFn = defaultPath }()

	c := &Config{Site: "https://acme.atlassian.net", Email: "me@acme.com", BoardID: 42, BoardName: "PAY board", ExpectedHours: 8}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Site != c.Site || got.BoardID != 42 || got.ExpectedHours != 8 {
		t.Errorf("Load = %+v, want %+v", got, c)
	}
}

func TestLoadMissingIsError(t *testing.T) {
	dir := t.TempDir()
	pathFn = func() (string, error) { return filepath.Join(dir, "config.json"), nil }
	defer func() { pathFn = defaultPath }()

	if _, err := Load(); err == nil {
		t.Error("Load with no file should error (tell user to run jt auth)")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/config/`
Expected: FAIL — `undefined: pathFn`

- [ ] **Step 3: Implement**

`internal/config/config.go`:
```go
// Package config persists jt settings at ~/.config/jt/config.json (never the token — see internal/secret).
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Site          string  `json:"site"`  // https://yoursite.atlassian.net
	Email         string  `json:"email"`
	BoardID       int     `json:"board_id"`
	BoardName     string  `json:"board_name"`
	ExpectedHours float64 `json:"expected_hours"` // per-day target for gap highlighting
}

var pathFn = defaultPath

func defaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "jt", "config.json"), nil
}

// Dir returns the jt config directory (also used by secret's file fallback).
func Dir() (string, error) {
	p, err := pathFn()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}

func Load() (*Config, error) {
	p, err := pathFn()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("no config found — run `jt auth` first (%w)", err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("corrupt config %s: %w", p, err)
	}
	if c.ExpectedHours == 0 {
		c.ExpectedHours = 8
	}
	return &c, nil
}

func (c *Config) Save() error {
	p, err := pathFn()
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

- [ ] **Step 4: Run tests**

Run: `go test ./internal/config/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config && git commit -m "feat: config persistence in ~/.config/jt"
```

---

### Task 5: Secret storage (keyring + file fallback)

**Files:**
- Create: `internal/secret/secret.go`

No unit test (keyring is OS-level; file fallback exercised manually in Task 6's auth verification). Keep it thin.

- [ ] **Step 1: Add dependency**

```bash
go get github.com/zalando/go-keyring@latest
```

- [ ] **Step 2: Implement**

`internal/secret/secret.go`:
```go
// Package secret stores the Jira API token in the OS keychain, falling back
// to a 0600 file in the config dir on headless systems (with a loud warning).
package secret

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/karthi/jira-time-cli/internal/config"
)

const service = "jt-jira-time-cli"

func key(site, email string) string { return site + "|" + email }

func fallbackPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "token"), nil
}

// SetToken stores the API token, preferring the OS keychain.
func SetToken(site, email, token string) error {
	if err := keyring.Set(service, key(site, email), token); err == nil {
		return nil
	}
	p, err := fallbackPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(token), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "warning: OS keychain unavailable; token stored in %s (0600). Protect this file.\n", p)
	return nil
}

// GetToken reads from keychain, then file fallback.
func GetToken(site, email string) (string, error) {
	if tok, err := keyring.Get(service, key(site, email)); err == nil {
		return tok, nil
	}
	p, err := fallbackPath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("no stored token — run `jt auth`")
	}
	return strings.TrimSpace(string(data)), nil
}
```

- [ ] **Step 3: Build**

Run: `go build ./...`
Expected: success.

- [ ] **Step 4: Commit**

```bash
git add internal/secret go.mod go.sum && git commit -m "feat: token storage via keychain with 0600 file fallback"
```

---

### Task 6: Jira HTTP client core

**Files:**
- Create: `internal/jira/client.go`
- Test: `internal/jira/client_test.go`

- [ ] **Step 1: Write failing tests**

`internal/jira/client_test.go`:
```go
package jira

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoSetsBasicAuthAndDecodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "me@acme.com" || pass != "tok123" {
			t.Errorf("basic auth = %q/%q ok=%v", user, pass, ok)
		}
		w.Write([]byte(`{"accountId":"abc-123"}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "me@acme.com", "tok123")
	var out struct {
		AccountID string `json:"accountId"`
	}
	if err := c.do(context.Background(), "GET", "/rest/api/3/myself", nil, nil, &out); err != nil {
		t.Fatal(err)
	}
	if out.AccountID != "abc-123" {
		t.Errorf("accountId = %q", out.AccountID)
	}
}

func TestDoRetriesOn429(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "e", "t")
	if err := c.do(context.Background(), "GET", "/x", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestDoErrorIncludesStatusAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		w.Write([]byte(`{"errorMessages":["Issue does not exist"]}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "e", "t")
	err := c.do(context.Background(), "GET", "/x", nil, nil, nil)
	if err == nil {
		t.Fatal("want error")
	}
	if got := err.Error(); !contains(got, "400") || !contains(got, "Issue does not exist") {
		t.Errorf("error = %q, want status + body", got)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/jira/`
Expected: FAIL — `undefined: New`

- [ ] **Step 3: Implement**

`internal/jira/client.go`:
```go
// Package jira is a minimal Jira Cloud REST v3 + Agile 1.0 client.
// Only documented fields are mapped (Atlassian churns undocumented ones).
package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	email   string
	token   string
	http    *http.Client
}

func New(site, email, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(site, "/"),
		email:   email,
		token:   token,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

const maxRetries = 3

// do performs one API call with basic auth, JSON body/response, and 429/5xx retry.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.SetBasicAuth(c.email, c.token)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			return err
		}

		switch {
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			if out != nil && len(data) > 0 {
				return json.Unmarshal(data, out)
			}
			return nil
		case (resp.StatusCode == 429 || resp.StatusCode >= 500) && attempt < maxRetries:
			wait := time.Duration(1<<attempt) * time.Second
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(ra); err == nil {
					wait = time.Duration(secs) * time.Second
				}
			}
			select {
			case <-time.After(wait):
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		case resp.StatusCode == 401:
			return fmt.Errorf("jira %s %s: 401 unauthorized — token expired or wrong email? re-run `jt auth`", method, path)
		default:
			return fmt.Errorf("jira %s %s: %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
		}
	}
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/jira/`
Expected: PASS (3 tests)

- [ ] **Step 5: Commit**

```bash
git add internal/jira && git commit -m "feat: jira http client with basic auth and 429 retry"
```

---

### Task 7: Myself + JQL search

**Files:**
- Create: `internal/jira/myself.go`, `internal/jira/search.go`
- Modify: `internal/jira/client_test.go` (append tests)

- [ ] **Step 1: Write failing tests (append to `internal/jira/client_test.go`)**

```go
func TestSearchJQLPaginates(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/rest/api/3/search/jql" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if calls == 1 {
			w.Write([]byte(`{"issues":[{"id":"1","key":"PAY-1","fields":{"summary":"first"}}],"nextPageToken":"tok2"}`))
			return
		}
		if got := r.URL.Query().Get("nextPageToken"); got != "tok2" {
			t.Errorf("nextPageToken = %q", got)
		}
		w.Write([]byte(`{"issues":[{"id":"2","key":"PAY-2","fields":{"summary":"second"}}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "e", "t")
	issues, err := c.SearchJQL(context.Background(), "worklogAuthor = currentUser()")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || issues[1].Key != "PAY-2" || issues[0].Fields.Summary != "first" {
		t.Errorf("issues = %+v", issues)
	}
}

func TestMyself(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"accountId":"acc-9","displayName":"Karthi"}`))
	}))
	defer srv.Close()

	me, err := New(srv.URL, "e", "t").Myself(context.Background())
	if err != nil || me.AccountID != "acc-9" {
		t.Fatalf("me = %+v, err %v", me, err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/jira/`
Expected: FAIL — `undefined: c.SearchJQL`

- [ ] **Step 3: Implement**

`internal/jira/myself.go`:
```go
package jira

import "context"

type Myself struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

func (c *Client) Myself(ctx context.Context) (*Myself, error) {
	var me Myself
	if err := c.do(ctx, "GET", "/rest/api/3/myself", nil, nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}
```

`internal/jira/search.go`:
```go
package jira

import (
	"context"
	"net/url"
)

type Issue struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
	} `json:"fields"`
}

// SearchJQL runs an enhanced-search JQL query, following nextPageToken pagination.
func (c *Client) SearchJQL(ctx context.Context, jql string) ([]Issue, error) {
	var all []Issue
	token := ""
	for {
		q := url.Values{"jql": {jql}, "fields": {"summary"}, "maxResults": {"100"}}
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
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/jira/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/jira && git commit -m "feat: myself endpoint and paginated JQL search"
```

---

### Task 8: Worklog API (add / list / update / delete, ADF comments)

**Files:**
- Create: `internal/jira/worklog.go`
- Test: `internal/jira/worklog_test.go`

- [ ] **Step 1: Write failing tests**

`internal/jira/worklog_test.go`:
```go
package jira

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAddWorklogSendsJiraFormat(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/rest/api/3/issue/PAY-1/worklog" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &got)
		w.WriteHeader(201)
		w.Write([]byte(`{"id":"10001","timeSpentSeconds":7200,"started":"2026-07-11T14:00:00.000+0530"}`))
	}))
	defer srv.Close()

	started := time.Date(2026, 7, 11, 14, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	wl, err := New(srv.URL, "e", "t").AddWorklog(context.Background(), "PAY-1", started, 7200, "fixed retries")
	if err != nil {
		t.Fatal(err)
	}
	if wl.ID != "10001" {
		t.Errorf("id = %q", wl.ID)
	}
	if got["timeSpentSeconds"].(float64) != 7200 {
		t.Errorf("timeSpentSeconds = %v", got["timeSpentSeconds"])
	}
	if got["started"] != "2026-07-11T14:00:00.000+0530" {
		t.Errorf("started = %v", got["started"])
	}
	if got["comment"] == nil {
		t.Error("comment ADF missing")
	}
}

func TestListWorklogsPaginatesAndParsesComment(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Write([]byte(`{"startAt":0,"maxResults":1,"total":2,"worklogs":[
				{"id":"1","timeSpentSeconds":3600,"started":"2026-07-10T09:00:00.000+0000",
				 "author":{"accountId":"acc-9"},
				 "comment":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"standup"}]}]}}]}`))
			return
		}
		w.Write([]byte(`{"startAt":1,"maxResults":1,"total":2,"worklogs":[
			{"id":"2","timeSpentSeconds":1800,"started":"2026-07-10T11:00:00.000+0000","author":{"accountId":"other"}}]}`))
	}))
	defer srv.Close()

	logs, err := New(srv.URL, "e", "t").ListWorklogs(context.Background(), "PAY-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 {
		t.Fatalf("len = %d, want 2", len(logs))
	}
	if logs[0].CommentText() != "standup" {
		t.Errorf("comment = %q", logs[0].CommentText())
	}
	if logs[0].Author.AccountID != "acc-9" || logs[0].StartedTime().Hour() != 9 {
		t.Errorf("log[0] = %+v", logs[0])
	}
	if logs[0].IssueKey != "PAY-1" {
		t.Errorf("issueKey = %q", logs[0].IssueKey)
	}
}

func TestDeleteWorklog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" || r.URL.Path != "/rest/api/3/issue/PAY-1/worklog/10001" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()

	if err := New(srv.URL, "e", "t").DeleteWorklog(context.Background(), "PAY-1", "10001"); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/jira/`
Expected: FAIL — `undefined: AddWorklog`

- [ ] **Step 3: Implement**

`internal/jira/worklog.go`:
```go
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
	Type    string    `json:"type"`
	Version int       `json:"version,omitempty"`
	Content []adf     `json:"content,omitempty"`
	Text    string    `json:"text,omitempty"`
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
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/jira/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/jira && git commit -m "feat: worklog CRUD with ADF comments and jira timestamps"
```

---

### Task 9: Agile API (boards, active sprint, sprint issues)

**Files:**
- Create: `internal/jira/agile.go`
- Test: `internal/jira/agile_test.go`

- [ ] **Step 1: Write failing tests**

`internal/jira/agile_test.go`:
```go
package jira

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBoardsPaginates(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/rest/agile/1.0/board" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if calls == 1 {
			w.Write([]byte(`{"isLast":false,"values":[{"id":1,"name":"PAY board","type":"scrum"}]}`))
			return
		}
		if r.URL.Query().Get("startAt") != "1" {
			t.Errorf("startAt = %s", r.URL.Query().Get("startAt"))
		}
		w.Write([]byte(`{"isLast":true,"values":[{"id":2,"name":"OPS board","type":"kanban"}]}`))
	}))
	defer srv.Close()

	boards, err := New(srv.URL, "e", "t").Boards(context.Background())
	if err != nil || len(boards) != 2 || boards[1].Name != "OPS board" {
		t.Fatalf("boards = %+v, err %v", boards, err)
	}
}

func TestActiveSprint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/agile/1.0/board/42/sprint" || r.URL.Query().Get("state") != "active" {
			t.Errorf("%s ? %s", r.URL.Path, r.URL.RawQuery)
		}
		w.Write([]byte(`{"values":[{"id":7,"name":"Sprint 42 — Payments","startDate":"2026-07-07T04:00:00.000Z","endDate":"2026-07-18T04:00:00.000Z"}]}`))
	}))
	defer srv.Close()

	s, err := New(srv.URL, "e", "t").ActiveSprint(context.Background(), 42)
	if err != nil || s == nil || s.Name != "Sprint 42 — Payments" || s.ID != 7 {
		t.Fatalf("sprint = %+v, err %v", s, err)
	}
}

func TestActiveSprintNoneReturnsNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"values":[]}`))
	}))
	defer srv.Close()

	s, err := New(srv.URL, "e", "t").ActiveSprint(context.Background(), 42)
	if err != nil || s != nil {
		t.Fatalf("want nil,nil; got %+v, %v", s, err)
	}
}

func TestSprintIssues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/agile/1.0/sprint/7/issue" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Write([]byte(`{"startAt":0,"maxResults":50,"total":1,"issues":[{"id":"1","key":"PAY-101","fields":{"summary":"Fix webhook retry"}}]}`))
	}))
	defer srv.Close()

	issues, err := New(srv.URL, "e", "t").SprintIssues(context.Background(), 7)
	if err != nil || len(issues) != 1 || issues[0].Key != "PAY-101" {
		t.Fatalf("issues = %+v, err %v", issues, err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/jira/`
Expected: FAIL — `undefined: Boards`

- [ ] **Step 3: Implement**

`internal/jira/agile.go`:
```go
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
func (c *Client) SprintIssues(ctx context.Context, sprintID int) ([]Issue, error) {
	var all []Issue
	startAt := 0
	for {
		q := url.Values{
			"startAt":    {strconv.Itoa(startAt)},
			"maxResults": {"50"},
			"fields":     {"summary"},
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
```

Note: kanban boards have no sprints — the Agile API returns 400 on `/sprint` for them. `ActiveSprint` callers treat any error as "fall back to assigned issues" (see Task 15).

- [ ] **Step 4: Run tests**

Run: `go test ./internal/jira/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/jira && git commit -m "feat: agile API - boards, active sprint, sprint issues"
```

---

### Task 10: `auth` command with board picker

**Files:**
- Create: `cmd/auth.go`
- Modify: `cmd/root.go` (add shared helpers)

Command logic is I/O glue over tested packages — verified manually against real Jira Cloud.

- [ ] **Step 1: Add shared helpers to `cmd/root.go`**

Append to `cmd/root.go` (merge into the existing import block):
```go
import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/secret"
)

// client loads config + token and returns a ready Jira client.
func client() (*jira.Client, *config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	token, err := secret.GetToken(cfg.Site, cfg.Email)
	if err != nil {
		return nil, nil, err
	}
	return jira.New(cfg.Site, cfg.Email, token), cfg, nil
}

// ask prompts on stderr and reads one trimmed line from stdin.
func ask(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	r := bufio.NewReader(os.Stdin)
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
```

- [ ] **Step 2: Implement `cmd/auth.go`**

```go
package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/config"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/secret"
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Connect to Jira Cloud and pick your board",
	RunE: func(cmd *cobra.Command, args []string) error {
		site, err := ask("Jira site URL (https://yoursite.atlassian.net): ")
		if err != nil {
			return err
		}
		email, err := ask("Email: ")
		if err != nil {
			return err
		}
		token, err := ask("API token (create at https://id.atlassian.com/manage-profile/security/api-tokens): ")
		if err != nil {
			return err
		}

		c := jira.New(site, email, token)
		me, err := c.Myself(cmd.Context())
		if err != nil {
			return fmt.Errorf("credential check failed: %w", err)
		}
		fmt.Fprintf(os.Stderr, "✓ Authenticated as %s\n", me.DisplayName)

		if err := secret.SetToken(site, email, token); err != nil {
			return err
		}
		cfg := &config.Config{Site: site, Email: email, ExpectedHours: 8}
		if err := cfg.Save(); err != nil {
			return err
		}

		return pickBoard(cmd.Context(), c, cfg)
	},
}

// pickBoard lists boards, reads a number, saves the choice. Shared with `jt board`.
func pickBoard(ctx context.Context, c *jira.Client, cfg *config.Config) error {
	boards, err := c.Boards(ctx)
	if err != nil {
		return fmt.Errorf("listing boards: %w", err)
	}
	if len(boards) == 0 {
		return fmt.Errorf("no boards visible to this account")
	}
	fmt.Fprintln(os.Stderr, "\nBoards:")
	for i, b := range boards {
		fmt.Fprintf(os.Stderr, "  %d) %s (%s)\n", i+1, b.Name, b.Type)
	}
	choice, err := ask(fmt.Sprintf("Pick board [1-%d]: ", len(boards)))
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(choice)
	if err != nil || n < 1 || n > len(boards) {
		return fmt.Errorf("invalid choice %q", choice)
	}
	cfg.BoardID = boards[n-1].ID
	cfg.BoardName = boards[n-1].Name
	if err := cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "✓ Board set: %s\n", cfg.BoardName)
	return nil
}

func init() {
	rootCmd.AddCommand(authCmd)
}
```

- [ ] **Step 3: Build + manual verification against real Jira**

```bash
go build -o jt . && ./jt auth
```
Expected: prompts → `✓ Authenticated as <your name>` → numbered board list → `✓ Board set: ...`. Verify `cat ~/.config/jt/config.json` has site/email/board and NO token. Verify token in Keychain Access (service `jt-jira-time-cli`).

- [ ] **Step 4: Commit**

```bash
git add cmd && git commit -m "feat: auth command with credential check and board picker"
```

---

### Task 11: `board` command

**Files:**
- Create: `cmd/board.go`

- [ ] **Step 1: Implement**

`cmd/board.go`:
```go
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var boardCmd = &cobra.Command{
	Use:   "board",
	Short: "Show or switch the active board",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, cfg, err := client()
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Current board: %s (id %d)\n", cfg.BoardName, cfg.BoardID)
		return pickBoard(cmd.Context(), c, cfg)
	},
}

func init() {
	rootCmd.AddCommand(boardCmd)
}
```

- [ ] **Step 2: Build + verify**

```bash
go build -o jt . && ./jt board
```
Expected: shows current board, re-lists, switch persists in config.json.

- [ ] **Step 3: Commit**

```bash
git add cmd/board.go && git commit -m "feat: board command to switch active board"
```

---

### Task 12: Timesheet grid builder

**Files:**
- Create: `internal/timesheet/timesheet.go`
- Test: `internal/timesheet/timesheet_test.go`

- [ ] **Step 1: Write failing tests**

`internal/timesheet/timesheet_test.go`:
```go
package timesheet

import (
	"testing"
	"time"

	"github.com/karthi/jira-time-cli/internal/jira"
)

func wl(key, started string, secs int) jira.Worklog {
	w := jira.Worklog{IssueKey: key, TimeSpentSeconds: secs, Started: started}
	return w
}

func TestBuildAggregatesByDayAndIssue(t *testing.T) {
	mon := time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local)
	logs := []jira.Worklog{
		wl("PAY-1", "2026-07-06T09:00:00.000+0000", 3600),  // Mon 1h
		wl("PAY-1", "2026-07-06T14:00:00.000+0000", 1800),  // Mon +0.5h same issue
		wl("PAY-2", "2026-07-08T10:00:00.000+0000", 7200),  // Wed 2h
		wl("PAY-1", "2026-07-11T10:00:00.000+0000", 3600),  // Sat 1h — weekends count
	}
	g := Build(mon, logs, map[string]string{"PAY-1": "webhook", "PAY-2": "refunds"})

	if len(g.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(g.Rows))
	}
	if g.Rows[0].IssueKey != "PAY-1" { // sorted by key
		t.Errorf("row0 = %s", g.Rows[0].IssueKey)
	}
	if g.Rows[0].Hours[0] != 1.5 {
		t.Errorf("PAY-1 Monday = %v, want 1.5", g.Rows[0].Hours[0])
	}
	if g.Rows[0].Hours[5] != 1.0 {
		t.Errorf("PAY-1 Saturday = %v, want 1.0", g.Rows[0].Hours[5])
	}
	if g.DayTotals[2] != 2.0 {
		t.Errorf("Wednesday total = %v, want 2.0", g.DayTotals[2])
	}
	if g.Rows[0].Total != 2.5 {
		t.Errorf("PAY-1 total = %v, want 2.5", g.Rows[0].Total)
	}
	if g.WeekTotal != 4.5 {
		t.Errorf("week total = %v, want 4.5", g.WeekTotal)
	}
}

func TestBuildIgnoresOutOfRange(t *testing.T) {
	mon := time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local)
	logs := []jira.Worklog{
		wl("PAY-1", "2026-07-05T09:00:00.000+0000", 3600), // previous Sunday
		wl("PAY-1", "2026-07-13T09:00:00.000+0000", 3600), // next Monday
	}
	g := Build(mon, logs, nil)
	if len(g.Rows) != 0 {
		t.Errorf("rows = %d, want 0", len(g.Rows))
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/timesheet/`
Expected: FAIL — `undefined: Build`

- [ ] **Step 3: Implement**

`internal/timesheet/timesheet.go`:
```go
// Package timesheet aggregates worklogs into a days × issues grid for the week view.
package timesheet

import (
	"sort"
	"time"

	"github.com/karthi/jira-time-cli/internal/jira"
)

type Row struct {
	IssueKey string
	Summary  string
	Hours    [7]float64 // Mon..Sun
	Total    float64
}

type Grid struct {
	Monday    time.Time
	Rows      []Row
	DayTotals [7]float64
	WeekTotal float64
}

// Build places each worklog into its Mon..Sun day bucket (local time).
// Logs outside the week are dropped. Rows sorted by issue key.
func Build(monday time.Time, logs []jira.Worklog, summaries map[string]string) *Grid {
	end := monday.AddDate(0, 0, 7)
	byKey := map[string]*Row{}
	g := &Grid{Monday: monday}

	for _, l := range logs {
		st := l.StartedTime().Local()
		if st.Before(monday) || !st.Before(end) {
			continue
		}
		day := int(st.Sub(monday).Hours() / 24)
		if day < 0 || day > 6 {
			continue
		}
		r, ok := byKey[l.IssueKey]
		if !ok {
			r = &Row{IssueKey: l.IssueKey, Summary: summaries[l.IssueKey]}
			byKey[l.IssueKey] = r
		}
		h := float64(l.TimeSpentSeconds) / 3600
		r.Hours[day] += h
		r.Total += h
		g.DayTotals[day] += h
		g.WeekTotal += h
	}

	for _, r := range byKey {
		g.Rows = append(g.Rows, *r)
	}
	sort.Slice(g.Rows, func(i, j int) bool { return g.Rows[i].IssueKey < g.Rows[j].IssueKey })
	return g
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/timesheet/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/timesheet && git commit -m "feat: timesheet grid aggregation"
```

---

### Task 13: Timesheet renderer with gap highlighting

**Files:**
- Create: `internal/timesheet/render.go`
- Test: append to `internal/timesheet/timesheet_test.go`

- [ ] **Step 1: Write failing test (append)**

```go
import (
	"strings"
	// ... existing imports
)

func TestRenderShowsGapsAndTotals(t *testing.T) {
	mon := time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local)
	logs := []jira.Worklog{
		wl("PAY-1", "2026-07-06T09:00:00.000+0000", 8*3600), // Mon full 8h
		wl("PAY-2", "2026-07-07T09:00:00.000+0000", 2*3600), // Tue only 2h → gap
	}
	g := Build(mon, logs, map[string]string{"PAY-1": "webhook"})
	var sb strings.Builder
	Render(&sb, g, 8)
	out := sb.String()

	for _, want := range []string{"PAY-1", "Mon", "Sat", "Sun", "8.0", "2.0", "!", "Total"} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q in:\n%s", want, out)
		}
	}
	// Monday hit target: its total must NOT carry the gap marker.
	if strings.Contains(out, "8.0!") {
		t.Errorf("full day marked as gap:\n%s", out)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/timesheet/`
Expected: FAIL — `undefined: Render`

- [ ] **Step 3: Implement**

`internal/timesheet/render.go`:
```go
package timesheet

import (
	"fmt"
	"io"
	"text/tabwriter"
)

// Render prints the grid as a table. Weekday totals under expectedHours get a "!"
// gap marker (weekends never do — logging Sat/Sun is possible but not expected).
func Render(w io.Writer, g *Grid, expectedHours float64) {
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', 0)

	fmt.Fprint(tw, "Issue")
	for i := 0; i < 7; i++ {
		fmt.Fprintf(tw, "\t%s %s", g.Monday.AddDate(0, 0, i).Format("Mon"), g.Monday.AddDate(0, 0, i).Format("01-02"))
	}
	fmt.Fprint(tw, "\tTotal\n")

	cell := func(h float64) string {
		if h == 0 {
			return "·"
		}
		return fmt.Sprintf("%.1f", h)
	}

	for _, r := range g.Rows {
		label := r.IssueKey
		if r.Summary != "" {
			s := r.Summary
			if len(s) > 30 {
				s = s[:27] + "..."
			}
			label = fmt.Sprintf("%s %s", r.IssueKey, s)
		}
		fmt.Fprint(tw, label)
		for i := 0; i < 7; i++ {
			fmt.Fprintf(tw, "\t%s", cell(r.Hours[i]))
		}
		fmt.Fprintf(tw, "\t%.1f\n", r.Total)
	}

	fmt.Fprint(tw, "Total")
	for i := 0; i < 7; i++ {
		mark := ""
		if i < 5 && g.DayTotals[i] < expectedHours { // Mon–Fri only
			mark = " !"
		}
		fmt.Fprintf(tw, "\t%s%s", cell(g.DayTotals[i]), mark)
	}
	fmt.Fprintf(tw, "\t%.1f\n", g.WeekTotal)
	tw.Flush()
	fmt.Fprintf(w, "\n! = weekday under %.0fh target\n", expectedHours)
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/timesheet/`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/timesheet && git commit -m "feat: timesheet table renderer with gap markers"
```

---

### Task 14: `week` command — THE differentiator

**Files:**
- Create: `cmd/week.go`

- [ ] **Step 1: Implement**

`cmd/week.go`:
```go
package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/timesheet"
)

var weekLast bool

var weekCmd = &cobra.Command{
	Use:   "week",
	Short: "Timesheet: where did my week go (days × issues)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, cfg, err := client()
		if err != nil {
			return err
		}
		ref := time.Now()
		if weekLast {
			ref = ref.AddDate(0, 0, -7)
		}
		mon, sun := dates.WeekBounds(ref)

		logs, summaries, err := myWorklogs(cmd.Context(), c, mon, sun)
		if err != nil {
			return err
		}

		g := timesheet.Build(mon, logs, summaries)
		fmt.Fprintf(os.Stdout, "Week %s – %s\n\n", dates.DayLabel(mon), dates.DayLabel(sun))
		timesheet.Render(os.Stdout, g, cfg.ExpectedHours)
		return nil
	},
}

// myWorklogs finds issues I logged on in [mon, sun], fetches their worklogs,
// and filters to my entries within the range. Shared with `jt ls`.
func myWorklogs(ctx context.Context, c *jira.Client, from, to time.Time) ([]jira.Worklog, map[string]string, error) {
	me, err := c.Myself(ctx)
	if err != nil {
		return nil, nil, err
	}
	jql := fmt.Sprintf(
		"worklogAuthor = currentUser() AND worklogDate >= %q AND worklogDate <= %q",
		from.Format("2006-01-02"), to.Format("2006-01-02"),
	)
	issues, err := c.SearchJQL(ctx, jql)
	if err != nil {
		return nil, nil, err
	}

	end := to.AddDate(0, 0, 1)
	summaries := map[string]string{}
	var mine []jira.Worklog
	for _, is := range issues {
		summaries[is.Key] = is.Fields.Summary
		logs, err := c.ListWorklogs(ctx, is.Key)
		if err != nil {
			return nil, nil, err
		}
		for _, l := range logs {
			st := l.StartedTime().Local()
			if l.Author.AccountID == me.AccountID && !st.Before(from) && st.Before(end) {
				mine = append(mine, l)
			}
		}
	}
	return mine, summaries, nil
}

func init() {
	weekCmd.Flags().BoolVar(&weekLast, "last", false, "show previous week")
	rootCmd.AddCommand(weekCmd)
}
```

- [ ] **Step 2: Build + verify against real Jira**

```bash
go build -o jt . && ./jt week && ./jt week --last
```
Expected: table like
```
Week Mon 2026-07-06 – Sun 2026-07-12

Issue                     Mon 07-06  Tue 07-07  Wed 07-08  Thu 07-09  Fri 07-10  Sat 07-11  Sun 07-12  Total
PAY-101 Fix webhook retry 2.0        ·          1.5        ·          ·          ·          ·          3.5
Total                     2.0        6.0 !      1.5 !      0 !        0 !        ·          ·          9.5
```
**DECISION GATE (spec slice 1):** if this view is not clearly better than Jira's UI, stop and reassess before building more.

- [ ] **Step 3: Commit**

```bash
git add cmd/week.go && git commit -m "feat: week timesheet command with gap highlighting"
```

---

### Task 15: `log` command — non-interactive fast path

**Files:**
- Create: `cmd/log.go`

- [ ] **Step 1: Implement**

`cmd/log.go`:
```go
package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
)

var (
	logDate string
	logAt   string
)

var logCmd = &cobra.Command{
	Use:   "log [ISSUE-KEY DURATION [COMMENT]]",
	Short: "Log time (no args = interactive sprint picker)",
	Args:  cobra.MaximumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return logInteractive(cmd)
		}
		if len(args) < 2 {
			return fmt.Errorf("usage: jt log ISSUE-KEY DURATION [COMMENT] — or just `jt log` for interactive")
		}
		key := args[0]
		secs, err := duration.Parse(args[1])
		if err != nil {
			return err
		}
		comment := ""
		if len(args) == 3 {
			comment = args[2]
		}
		started, err := resolveStarted(logDate, logAt)
		if err != nil {
			return err
		}

		c, _, err := client()
		if err != nil {
			return err
		}
		wl, err := c.AddWorklog(cmd.Context(), key, started, secs, comment)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "✓ Logged %s on %s (%s) [worklog %s]\n",
			duration.Format(secs), key, dates.DayLabel(started), wl.ID)
		return nil
	},
}

// resolveStarted combines --date and --at. Defaults: today + now; backdated day + 09:00.
func resolveStarted(dateStr, atStr string) (time.Time, error) {
	now := time.Now()
	day, err := dates.Resolve(dateStr, now)
	if err != nil {
		return time.Time{}, err
	}
	if atStr != "" {
		return dates.WithTime(day, atStr)
	}
	if day.Year() == now.Year() && day.YearDay() == now.YearDay() {
		return now, nil
	}
	return dates.WithTime(day, "09:00")
}

func init() {
	logCmd.Flags().StringVar(&logDate, "date", "", "today | yesterday | YYYY-MM-DD")
	logCmd.Flags().StringVar(&logAt, "at", "", "start time HH:MM")
	rootCmd.AddCommand(logCmd)
}
```

Add a stub so it compiles (replaced in Task 17):
```go
func logInteractive(cmd *cobra.Command) error {
	return fmt.Errorf("interactive mode lands in Task 17 — for now: jt log ISSUE-KEY 2h")
}
```

- [ ] **Step 2: Build + verify backdating against real Jira**

```bash
go build -o jt . && ./jt log <REAL-ISSUE> 15m "jt backfill test" --date yesterday --at 14:00
```
Expected: `✓ Logged 15m on <ISSUE> (Sat 2026-07-11) [worklog <id>]`. Open the issue in Jira UI — worklog must show yesterday 14:00. Then delete it via UI (or keep for `rm` testing in Task 18).

- [ ] **Step 3: Commit**

```bash
git add cmd/log.go && git commit -m "feat: log command with --date/--at backfill"
```

---

### Task 16: UI — date stepper + issue picker (bubbletea)

**Files:**
- Create: `internal/ui/datestepper.go`, `internal/ui/issuepicker.go`, `internal/ui/prompt.go`

Bubbletea models are exercised via the interactive flow (Task 17 verification); Update logic kept trivial enough to not need unit tests.

- [ ] **Step 1: Add dependencies**

```bash
go get github.com/charmbracelet/bubbletea@latest github.com/charmbracelet/lipgloss@latest
```

- [ ] **Step 2: Implement date stepper**

`internal/ui/datestepper.go`:
```go
// Package ui contains the small interactive pieces of `jt log`.
package ui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/karthi/jira-time-cli/internal/dates"
)

var accent = lipgloss.NewStyle().Bold(true)

// ErrAborted is returned when the user cancels (esc / ctrl+c / q).
var ErrAborted = fmt.Errorf("aborted")

type stepperModel struct {
	date    time.Time
	done    bool
	aborted bool
}

func (m stepperModel) Init() tea.Cmd { return nil }

func (m stepperModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "left", "h":
			m.date = m.date.AddDate(0, 0, -1) // every day steps, weekends included
		case "right", "l":
			m.date = m.date.AddDate(0, 0, 1)
		case "enter":
			m.done = true
			return m, tea.Quit
		case "esc", "ctrl+c", "q":
			m.aborted = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m stepperModel) View() string {
	if m.done || m.aborted {
		return ""
	}
	return fmt.Sprintf("Date: ◀ %s ▶   (←/→ change day, enter confirm, esc cancel)\n",
		accent.Render(dates.DayLabel(m.date)))
}

// PickDate runs the stepper starting at `start` (usually today).
func PickDate(start time.Time) (time.Time, error) {
	final, err := tea.NewProgram(stepperModel{date: start}).Run()
	if err != nil {
		return time.Time{}, err
	}
	m := final.(stepperModel)
	if m.aborted {
		return time.Time{}, ErrAborted
	}
	fmt.Printf("Date: %s\n", dates.DayLabel(m.date))
	return m.date, nil
}
```

- [ ] **Step 3: Implement issue picker**

`internal/ui/issuepicker.go`:
```go
package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/karthi/jira-time-cli/internal/jira"
)

type pickerModel struct {
	header  string
	issues  []jira.Issue
	cursor  int
	done    bool
	aborted bool
}

func (m pickerModel) Init() tea.Cmd { return nil }

func (m pickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.issues)-1 {
				m.cursor++
			}
		case "enter":
			m.done = true
			return m, tea.Quit
		case "esc", "ctrl+c", "q":
			m.aborted = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m pickerModel) View() string {
	if m.done || m.aborted {
		return ""
	}
	s := m.header + "\n\n"
	for i, is := range m.issues {
		cursor := "  "
		if i == m.cursor {
			cursor = "❯ "
		}
		line := fmt.Sprintf("%s%-12s %s", cursor, is.Key, is.Fields.Summary)
		if i == m.cursor {
			line = accent.Render(line)
		}
		s += line + "\n"
	}
	return s + "\n(↑/↓ move, enter select, esc cancel)\n"
}

// PickIssue shows a header (sprint name + dates) and a selectable issue list.
func PickIssue(header string, issues []jira.Issue) (jira.Issue, error) {
	if len(issues) == 0 {
		return jira.Issue{}, fmt.Errorf("no issues to pick from")
	}
	final, err := tea.NewProgram(pickerModel{header: header, issues: issues}).Run()
	if err != nil {
		return jira.Issue{}, err
	}
	m := final.(pickerModel)
	if m.aborted {
		return jira.Issue{}, ErrAborted
	}
	sel := m.issues[m.cursor]
	fmt.Printf("Issue: %s %s\n", sel.Key, sel.Fields.Summary)
	return sel, nil
}
```

- [ ] **Step 4: Implement validated prompts**

`internal/ui/prompt.go`:
```go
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
```

- [ ] **Step 5: Build + commit**

```bash
go build ./... && git add internal/ui go.mod go.sum && git commit -m "feat: bubbletea date stepper, issue picker, validated prompts"
```

---

### Task 17: Interactive `log` (sprint-aware)

**Files:**
- Modify: `cmd/log.go` (replace `logInteractive` stub)

- [ ] **Step 1: Replace the stub in `cmd/log.go`**

```go
import (
	// add to existing imports:
	"github.com/karthi/jira-time-cli/internal/jira"
	"github.com/karthi/jira-time-cli/internal/ui"
)

// logInteractive: active sprint → issue picker → date stepper → duration/comment.
func logInteractive(cmd *cobra.Command) error {
	c, cfg, err := client()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	var issues []jira.Issue
	header := ""
	sprint, err := c.ActiveSprint(ctx, cfg.BoardID)
	if err == nil && sprint != nil {
		header = fmt.Sprintf("Sprint: %s (%s – %s) · board %s",
			sprint.Name, sprint.StartDate.Local().Format("Jan 2"), sprint.EndDate.Local().Format("Jan 2"), cfg.BoardName)
		issues, err = c.SprintIssues(ctx, sprint.ID)
		if err != nil {
			return err
		}
	}
	if len(issues) == 0 { // no active sprint, kanban board, or empty sprint → assigned fallback
		fmt.Fprintln(os.Stderr, "No active sprint on board — showing your open issues instead.")
		header = fmt.Sprintf("My open issues · board %s", cfg.BoardName)
		issues, err = c.SearchJQL(ctx, "assignee = currentUser() AND statusCategory != Done ORDER BY updated DESC")
		if err != nil {
			return err
		}
	}

	issue, err := ui.PickIssue(header, issues)
	if err != nil {
		return err
	}
	day, err := ui.PickDate(time.Now())
	if err != nil {
		return err
	}
	secs, err := ui.AskDuration()
	if err != nil {
		return err
	}
	comment, err := ui.AskComment()
	if err != nil {
		return err
	}

	started, err := resolveStarted(day.Format("2006-01-02"), logAt)
	if err != nil {
		return err
	}
	wl, err := c.AddWorklog(ctx, issue.Key, started, secs, comment)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "✓ Logged %s on %s (%s) [worklog %s]\n",
		duration.Format(secs), issue.Key, dates.DayLabel(started), wl.ID)
	return nil
}
```

- [ ] **Step 2: Build + verify full interactive flow against real Jira**

```bash
go build -o jt . && ./jt log
```
Expected walk-through:
1. `Sprint: <name> (Jul 7 – Jul 18) · board <name>` header + issue list with `❯` cursor.
2. ↑/↓ moves, enter selects, prints `Issue: KEY summary`.
3. Date stepper shows `◀ Sun 2026-07-12 ▶`; ← twice reaches `Fri 2026-07-10`; ← again reaches `Thu`; step forward to `Sat 2026-07-11` — Saturday reachable, day names shown.
4. Duration `bad` → error + re-prompt; `1h` accepted.
5. Comment optional; worklog appears in Jira UI on the picked date.
6. esc at any picker → `error: aborted`, nothing logged.

- [ ] **Step 3: Commit**

```bash
git add cmd/log.go && git commit -m "feat: interactive sprint-aware log flow"
```

---

### Task 18: `ls`, `edit`, `rm`

**Files:**
- Create: `cmd/ls.go`, `cmd/edit.go`, `cmd/rm.go`

- [ ] **Step 1: Implement `cmd/ls.go`**

```go
package cmd

import (
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
)

var (
	lsDate string
	lsFrom string
	lsTo   string
)

var lsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List my worklogs for a day or range (with IDs for edit/rm)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		now := time.Now()
		from, err := dates.Resolve(firstNonEmpty(lsFrom, lsDate), now)
		if err != nil {
			return err
		}
		to := from
		if lsTo != "" {
			if to, err = dates.Resolve(lsTo, now); err != nil {
				return err
			}
		}

		logs, _, err := myWorklogs(cmd.Context(), c, from, to)
		if err != nil {
			return err
		}
		sort.Slice(logs, func(i, j int) bool { return logs[i].StartedTime().Before(logs[j].StartedTime()) })

		if len(logs) == 0 {
			fmt.Println("No worklogs in range.")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "Date\tTime\tIssue\tSpent\tWorklog ID\tComment")
		total := 0
		for _, l := range logs {
			st := l.StartedTime().Local()
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
				dates.DayLabel(st), st.Format("15:04"), l.IssueKey,
				duration.Format(l.TimeSpentSeconds), l.ID, l.CommentText())
			total += l.TimeSpentSeconds
		}
		tw.Flush()
		fmt.Printf("\nTotal: %s\n", duration.Format(total))
		return nil
	},
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func init() {
	lsCmd.Flags().StringVar(&lsDate, "date", "", "today | yesterday | YYYY-MM-DD (default today)")
	lsCmd.Flags().StringVar(&lsFrom, "from", "", "range start YYYY-MM-DD")
	lsCmd.Flags().StringVar(&lsTo, "to", "", "range end YYYY-MM-DD")
	rootCmd.AddCommand(lsCmd)
}
```

- [ ] **Step 2: Implement `cmd/edit.go`**

```go
package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/karthi/jira-time-cli/internal/dates"
	"github.com/karthi/jira-time-cli/internal/duration"
)

var (
	editTime    string
	editComment string
	editDate    string
	editAt      string
)

var editCmd = &cobra.Command{
	Use:   "edit ISSUE-KEY WORKLOG-ID",
	Short: "Edit one of your worklogs (get IDs from jt ls)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		var secs *int
		if editTime != "" {
			s, err := duration.Parse(editTime)
			if err != nil {
				return err
			}
			secs = &s
		}
		var started *time.Time
		if editDate != "" || editAt != "" {
			st, err := resolveStarted(editDate, editAt)
			if err != nil {
				return err
			}
			started = &st
		}
		var comment *string
		if cmd.Flags().Changed("comment") {
			comment = &editComment
		}
		if err := c.UpdateWorklog(cmd.Context(), args[0], args[1], started, secs, comment); err != nil {
			return err
		}
		fmt.Printf("✓ Updated worklog %s on %s\n", args[1], args[0])
		return nil
	},
}

func init() {
	editCmd.Flags().StringVar(&editTime, "time", "", "new duration (2h, 90m)")
	editCmd.Flags().StringVar(&editComment, "comment", "", "new comment")
	editCmd.Flags().StringVar(&editDate, "date", "", "new date")
	editCmd.Flags().StringVar(&editAt, "at", "", "new start time HH:MM")
	rootCmd.AddCommand(editCmd)
}
```

- [ ] **Step 3: Implement `cmd/rm.go`**

```go
package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

var rmYes bool

var rmCmd = &cobra.Command{
	Use:   "rm ISSUE-KEY WORKLOG-ID",
	Short: "Delete one of your worklogs",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		if !rmYes {
			ans, err := ask(fmt.Sprintf("Delete worklog %s on %s? [y/N]: ", args[1], args[0]))
			if err != nil {
				return err
			}
			if !strings.EqualFold(ans, "y") {
				fmt.Println("Cancelled.")
				return nil
			}
		}
		if err := c.DeleteWorklog(cmd.Context(), args[0], args[1]); err != nil {
			return err
		}
		fmt.Printf("✓ Deleted worklog %s on %s\n", args[1], args[0])
		return nil
	},
}

func init() {
	rmCmd.Flags().BoolVarP(&rmYes, "yes", "y", false, "skip confirmation")
	rootCmd.AddCommand(rmCmd)
}
```

- [ ] **Step 4: Build + verify the fix-mistakes loop end-to-end**

```bash
go build -o jt .
./jt log <REAL-ISSUE> 30m "loop test" --date yesterday
./jt ls --date yesterday          # shows entry + worklog ID
./jt edit <REAL-ISSUE> <ID> --time 1h
./jt ls --date yesterday          # now 1h
./jt rm <REAL-ISSUE> <ID>         # confirm y
./jt ls --date yesterday          # entry gone
```

- [ ] **Step 5: Commit**

```bash
git add cmd && git commit -m "feat: ls, edit, rm - the fix-mistakes loop"
```

---

### Task 19: `issues` command

**Files:**
- Create: `cmd/issues.go`

- [ ] **Step 1: Implement**

`cmd/issues.go`:
```go
package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

var issuesCmd = &cobra.Command{
	Use:   "issues",
	Short: "My open issues (for copy-pasting keys)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := client()
		if err != nil {
			return err
		}
		issues, err := c.SearchJQL(cmd.Context(),
			"assignee = currentUser() AND statusCategory != Done ORDER BY updated DESC")
		if err != nil {
			return err
		}
		if len(issues) == 0 {
			fmt.Println("No open issues assigned to you.")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
		for _, is := range issues {
			fmt.Fprintf(tw, "%s\t%s\n", is.Key, is.Fields.Summary)
		}
		return tw.Flush()
	},
}

func init() {
	rootCmd.AddCommand(issuesCmd)
}
```

- [ ] **Step 2: Build + verify**

```bash
go build -o jt . && ./jt issues
```
Expected: `KEY  summary` lines, most recently updated first.

- [ ] **Step 3: Full test suite + commit**

```bash
go vet ./... && go test ./...
git add cmd/issues.go && git commit -m "feat: issues command for key lookup"
```

---

### Task 20: Package & publish

**Files:**
- Create: `.goreleaser.yaml`, `README.md`

- [ ] **Step 1: Write `.goreleaser.yaml`**

```yaml
version: 2
project_name: jt
builds:
  - main: .
    binary: jt
    env: [CGO_ENABLED=0]
    goos: [darwin, linux, windows]
    goarch: [amd64, arm64]
archives:
  - formats: [tar.gz]
    format_overrides:
      - goos: windows
        formats: [zip]
brews:
  - repository:
      owner: karthi        # adjust to real GitHub username
      name: homebrew-tap
    homepage: https://github.com/karthi/jira-time-cli
    description: "Worklog-first Jira time CLI - see where your week went"
checksum:
  name_template: checksums.txt
```

- [ ] **Step 2: Write `README.md`**

Must contain, in order (60-second-setup constraint from spec):
1. One-line pitch: "See where your week went. Worklog-first Jira CLI."
2. The `jt week` table screenshot/example block (the differentiator sells itself).
3. Install: `brew install karthi/tap/jt` + release-binary download.
4. Setup: `jt auth` (link to Atlassian API token page), pick board — done.
5. Usage: `jt log` (interactive), `jt log PAY-1 2h --date yesterday`, `jt week`, `jt ls`, `jt edit`, `jt rm`, `jt issues`, `jt board`.
6. Scope note: Jira Cloud only, API token only.

- [ ] **Step 3: Verify release build locally**

```bash
goreleaser release --snapshot --clean   # brew install goreleaser first if missing
ls dist/                                 # expect darwin/linux/windows archives
```

- [ ] **Step 4: Create GitHub repo, tag, release**

```bash
gh repo create jira-time-cli --public --source . --push
git tag v0.1.0 && git push --tags
# GITHUB_TOKEN with repo scope, then:
goreleaser release --clean
```

- [ ] **Step 5: Commit + start the adoption clock**

```bash
git add .goreleaser.yaml README.md && git commit -m "chore: goreleaser + README" && git push
```
Post to r/jira + Show HN. Record date — 4-week signal window starts now (≥25 installs + ≥3 unsolicited feedback → promote; else shelve, per MVP-SPEC.md).

---

## Execution order & gates

```
Task 1 ─ 2 ─ 3 ─ 4 ─ 5 ─ 6 ─ 7 ─ 8 ─ 9 ─ 10 ─ 11 ─ 12 ─ 13 ─ 14 ★GATE★ ─ 15 ─ 16 ─ 17 ─ 18 ─ 19 ─ 20
```
- Tasks 2–4 are independent of each other (parallelizable), all need Task 1.
- ★GATE★ after Task 14 (= spec slice 1): `week` must beat the Jira UI or the project stops.
- Tasks 10, 14, 15, 17, 18 end with manual verification against a real Jira Cloud site — unit tests cover logic, but backdated `started`, sprint fetch, and board list must be proven against production Atlassian behavior (spec calls this out explicitly).
