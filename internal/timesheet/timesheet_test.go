package timesheet

import (
	"testing"
	"time"

	"github.com/karthi/jira-time-cli/internal/jira"
)

// wl builds a Worklog whose Started string round-trips through the same
// layout jira.Worklog.StartedTime() parses, in the local zone (day-bucketing
// in Build is done on local time, so fixtures must be local too).
func wl(key string, day time.Time, secs int) jira.Worklog {
	started := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, time.Local)
	w := jira.Worklog{IssueKey: key, TimeSpentSeconds: secs}
	w.Started = started.Format("2006-01-02T15:04:05.000-0700")
	return w
}

func TestBuildBucketsByWeekday(t *testing.T) {
	mon := time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local)
	logs := []jira.Worklog{
		wl("FLAS-1", mon, 3600),                    // Monday
		wl("FLAS-1", mon.AddDate(0, 0, 4), 3600),    // Friday
		wl("FLAS-2", mon.AddDate(0, 0, 2), 7200),    // Wednesday
	}
	summaries := map[string]string{"FLAS-1": "Task one", "FLAS-2": "Task two"}

	g := Build(mon, logs, summaries)

	if got, want := g.WeekTotal, 4.0; got != want {
		t.Errorf("WeekTotal = %v, want %v", got, want)
	}
	if got, want := g.DayTotals[0], 1.0; got != want { // Monday
		t.Errorf("DayTotals[Mon] = %v, want %v", got, want)
	}
	if got, want := g.DayTotals[2], 2.0; got != want { // Wednesday
		t.Errorf("DayTotals[Wed] = %v, want %v", got, want)
	}
	if got, want := g.DayTotals[4], 1.0; got != want { // Friday
		t.Errorf("DayTotals[Fri] = %v, want %v", got, want)
	}
	if len(g.Rows) != 2 {
		t.Fatalf("len(Rows) = %d, want 2", len(g.Rows))
	}
	// Rows sorted by issue key.
	if g.Rows[0].IssueKey != "FLAS-1" || g.Rows[1].IssueKey != "FLAS-2" {
		t.Errorf("Rows not sorted by key: %+v", g.Rows)
	}
	if g.Rows[0].Total != 2.0 {
		t.Errorf("FLAS-1 total = %v, want 2.0", g.Rows[0].Total)
	}
}

func TestBuildDropsLogsOutsideWeek(t *testing.T) {
	mon := time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local)
	logs := []jira.Worklog{
		wl("FLAS-1", mon.AddDate(0, 0, -1), 3600), // Sunday before this week
		wl("FLAS-1", mon.AddDate(0, 0, 7), 3600),  // Monday after this week
	}
	g := Build(mon, logs, nil)
	if g.WeekTotal != 0 {
		t.Errorf("WeekTotal = %v, want 0 (both logs outside week)", g.WeekTotal)
	}
	if len(g.Rows) != 0 {
		t.Errorf("Rows = %+v, want none", g.Rows)
	}
}
