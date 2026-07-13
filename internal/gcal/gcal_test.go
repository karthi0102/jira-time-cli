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
