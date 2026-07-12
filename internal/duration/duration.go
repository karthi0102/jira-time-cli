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
