// Package cache is a tiny file-backed TTL cache for slow-to-fetch Jira data
// (sprint issue lists). Each entry is a JSON file under the config cache dir.
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/karthi/jira-time-cli/internal/config"
)

func path(name string) (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cache", name+".json"), nil
}

type entry[T any] struct {
	FetchedAt time.Time `json:"fetched_at"`
	Data      T         `json:"data"`
}

// Load returns the cached value for name if present and younger than ttl.
func Load[T any](name string, ttl time.Duration) (T, bool) {
	var zero T
	p, err := path(name)
	if err != nil {
		return zero, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return zero, false
	}
	var e entry[T]
	if err := json.Unmarshal(data, &e); err != nil {
		return zero, false
	}
	if time.Since(e.FetchedAt) > ttl {
		return zero, false
	}
	return e.Data, true
}

// Save writes v to the named cache entry, timestamped now. Best-effort —
// callers ignore the error since a failed cache write shouldn't fail the command.
func Save[T any](name string, v T) error {
	p, err := path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entry[T]{FetchedAt: time.Now(), Data: v}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
