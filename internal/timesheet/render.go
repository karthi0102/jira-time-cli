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
