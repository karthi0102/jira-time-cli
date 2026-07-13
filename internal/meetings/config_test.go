package meetings

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return home
}

func TestLoadMissingFileErrors(t *testing.T) {
	isolateHome(t)
	if _, err := Load(); err == nil {
		t.Fatal("want error for missing meetings.json, got nil")
	}
}

func TestSaveLoadRoundTripWithDefaults(t *testing.T) {
	isolateHome(t)
	in := &Config{Rules: []Rule{{Match: "standup", Ticket: "Sprint Ceremonies"}}}
	if err := in.Save(); err != nil {
		t.Fatal(err)
	}
	out, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || out.Rules[0].Ticket != "Sprint Ceremonies" {
		t.Fatalf("rules not round-tripped: %+v", out.Rules)
	}
	// absent fields get defaults
	if out.RoundToMinutes != 15 {
		t.Fatalf("RoundToMinutes default: want 15, got %d", out.RoundToMinutes)
	}
	if !out.SkipDeclined {
		t.Fatal("SkipDeclined default: want true")
	}
}

func TestLoadExplicitValuesOverrideDefaults(t *testing.T) {
	isolateHome(t)
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"rules":[{"match":".*","ticket":"Meetings"}],"round_to_minutes":5,"skip_declined":false}`
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.RoundToMinutes != 5 || c.SkipDeclined {
		t.Fatalf("explicit values lost: %+v", c)
	}
}

func TestLoadRejectsBadRegexNamingRule(t *testing.T) {
	isolateHome(t)
	in := &Config{Rules: []Rule{{Match: "([bad", Ticket: "X"}}}
	if err := in.Save(); err != nil {
		t.Fatal(err)
	}
	_, err := Load()
	if err == nil {
		t.Fatal("want error for invalid regex")
	}
}
