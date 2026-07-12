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
