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
