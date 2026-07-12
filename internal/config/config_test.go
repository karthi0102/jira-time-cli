package config

import (
	"path/filepath"
	"testing"
)

func withTempConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	orig := pathFn
	pathFn = func() (string, error) { return filepath.Join(dir, "config.json"), nil }
	t.Cleanup(func() { pathFn = orig })
	return dir
}

func TestSaveLoadRoundTrip(t *testing.T) {
	withTempConfigDir(t)

	c := &Config{
		Site:          "https://example.atlassian.net",
		Email:         "me@example.com",
		BoardID:       42,
		BoardName:     "FLAS board",
		ExpectedHours: 6,
	}
	if err := c.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if *got != *c {
		t.Errorf("Load() = %+v, want %+v", got, c)
	}
}

func TestLoadDefaultsExpectedHours(t *testing.T) {
	withTempConfigDir(t)

	c := &Config{Site: "https://example.atlassian.net", Email: "me@example.com"}
	if err := c.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ExpectedHours != 8 {
		t.Errorf("ExpectedHours = %v, want default 8", got.ExpectedHours)
	}
}

func TestLoadMissingFile(t *testing.T) {
	withTempConfigDir(t)
	if _, err := Load(); err == nil {
		t.Error("Load() with no saved config expected error, got nil")
	}
}

func TestDir(t *testing.T) {
	dir := withTempConfigDir(t)
	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if got != dir {
		t.Errorf("Dir() = %q, want %q", got, dir)
	}
}
