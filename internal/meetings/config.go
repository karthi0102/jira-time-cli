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

// Save writes c to disk. A zero RoundToMinutes or SkipDeclined is filled to
// its default (15, true) first — callers that only care about Rules (the
// common case) don't need to know about these defaults. To persist rounding
// disabled or declined-events included, edit meetings.json directly
// (round_to_minutes: 0, skip_declined: false).
func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	toWrite := *c
	if toWrite.RoundToMinutes == 0 {
		toWrite.RoundToMinutes = 15
	}
	if !toWrite.SkipDeclined {
		toWrite.SkipDeclined = true
	}
	data, err := json.MarshalIndent(toWrite, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
