package cache

import (
	"testing"
	"time"
)

// withTempHome redirects os.UserConfigDir() (used by config.Dir(), which this
// package's path() calls) to a fresh temp directory, isolating cache files
// between tests regardless of platform (darwin uses $HOME, most others $XDG_CONFIG_HOME).
func withTempHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
}

type payload struct {
	Issues []string
	Label  string
}

func TestSaveLoadRoundTrip(t *testing.T) {
	withTempHome(t)

	want := payload{Issues: []string{"FLAS-1", "FLAS-2"}, Label: "Sprint 1"}
	if err := Save("sprint-issues-1", want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, ok := Load[payload]("sprint-issues-1", time.Hour)
	if !ok {
		t.Fatal("Load: expected cache hit, got miss")
	}
	if got.Label != want.Label || len(got.Issues) != len(want.Issues) {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadMissReturnsZeroValue(t *testing.T) {
	withTempHome(t)

	got, ok := Load[payload]("does-not-exist", 0)
	if ok {
		t.Fatal("Load: expected miss for nonexistent key, got hit")
	}
	if got.Label != "" || got.Issues != nil {
		t.Errorf("Load() on miss = %+v, want zero value", got)
	}
}

func TestLoadExpiredEntryIsMiss(t *testing.T) {
	withTempHome(t)

	if err := Save("stale", payload{Label: "old"}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// ttl=0 means "must be strictly younger than now" — any nonzero elapsed
	// time (unavoidable between Save and Load) already exceeds it.
	if _, ok := Load[payload]("stale", 0); ok {
		t.Error("Load with ttl=0 expected miss (entry always stale), got hit")
	}

	// A generous TTL should still find the same entry.
	if _, ok := Load[payload]("stale", 24*time.Hour); !ok {
		t.Error("Load with 1-day TTL expected hit shortly after Save, got miss")
	}
}
