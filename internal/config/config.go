// Package config persists jt settings at ~/.config/jt/config.json (never the token — see internal/secret).
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Site          string  `json:"site"` // https://yoursite.atlassian.net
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
