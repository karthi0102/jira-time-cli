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
