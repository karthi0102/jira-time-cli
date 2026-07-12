package dates

import (
	"testing"
	"time"
)

func TestResolve(t *testing.T) {
	now := time.Date(2026, 7, 12, 19, 3, 0, 0, time.Local) // Sunday, non-midnight

	got, err := Resolve("", now)
	if err != nil {
		t.Fatalf("Resolve(\"\"): %v", err)
	}
	if !got.Equal(time.Date(2026, 7, 12, 0, 0, 0, 0, time.Local)) {
		t.Errorf("Resolve(\"\") = %v, want midnight today", got)
	}

	got, err = Resolve("today", now)
	if err != nil {
		t.Fatalf("Resolve(\"today\"): %v", err)
	}
	if got.Hour() != 0 || got.Minute() != 0 {
		t.Errorf("Resolve(\"today\") not truncated to midnight: %v", got)
	}

	got, err = Resolve("yesterday", now)
	if err != nil {
		t.Fatalf("Resolve(\"yesterday\"): %v", err)
	}
	if !got.Equal(time.Date(2026, 7, 11, 0, 0, 0, 0, time.Local)) {
		t.Errorf("Resolve(\"yesterday\") = %v, want Jul 11 midnight", got)
	}

	got, err = Resolve("2026-07-10", now)
	if err != nil {
		t.Fatalf("Resolve(\"2026-07-10\"): %v", err)
	}
	if !got.Equal(time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local)) {
		t.Errorf("Resolve(\"2026-07-10\") = %v, want Jul 10 midnight", got)
	}

	if _, err := Resolve("friday", now); err == nil {
		t.Error("Resolve(\"friday\") expected error (unsupported word), got nil")
	}
}

func TestWithTime(t *testing.T) {
	day := time.Date(2026, 7, 10, 0, 0, 0, 0, time.Local)
	got, err := WithTime(day, "14:30")
	if err != nil {
		t.Fatalf("WithTime: %v", err)
	}
	want := time.Date(2026, 7, 10, 14, 30, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Errorf("WithTime(day, \"14:30\") = %v, want %v", got, want)
	}
	if _, err := WithTime(day, "25:99"); err == nil {
		t.Error("WithTime with invalid time expected error, got nil")
	}
}

func TestWeekBounds(t *testing.T) {
	cases := []struct {
		day       time.Time
		wantMon   time.Time
		wantSun   time.Time
	}{
		{
			time.Date(2026, 7, 12, 15, 0, 0, 0, time.Local), // Sunday
			time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local),
			time.Date(2026, 7, 12, 0, 0, 0, 0, time.Local),
		},
		{
			time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local), // Monday
			time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local),
			time.Date(2026, 7, 12, 0, 0, 0, 0, time.Local),
		},
		{
			time.Date(2026, 7, 10, 9, 0, 0, 0, time.Local), // Friday
			time.Date(2026, 7, 6, 0, 0, 0, 0, time.Local),
			time.Date(2026, 7, 12, 0, 0, 0, 0, time.Local),
		},
	}
	for _, c := range cases {
		mon, sun := WeekBounds(c.day)
		if !mon.Equal(c.wantMon) || !sun.Equal(c.wantSun) {
			t.Errorf("WeekBounds(%v) = (%v, %v), want (%v, %v)", c.day, mon, sun, c.wantMon, c.wantSun)
		}
	}
}

func TestDayLabel(t *testing.T) {
	d := time.Date(2026, 7, 11, 0, 0, 0, 0, time.Local)
	if got, want := DayLabel(d), "Sat 2026-07-11"; got != want {
		t.Errorf("DayLabel = %q, want %q", got, want)
	}
}
