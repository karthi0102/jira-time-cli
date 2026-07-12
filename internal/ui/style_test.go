package ui

import "testing"

func TestTypeTag(t *testing.T) {
	cases := []struct {
		in   string
		want string // substring that must appear, category signal
	}{
		{"Task", "TASK"},
		{"Sub-task", "SUB-TASK"},
		{"Story", "STORY"},
		{"Bug", "BUG"},
		{"Time Off", "TIME OFF"},
		{"Vacation", "VACATION"},
		{"Maintenance", "MAINTENANCE"},
		{"", ""},
	}
	for _, c := range cases {
		got := TypeTag(c.in)
		if c.want == "" {
			if got != "" {
				t.Errorf("TypeTag(%q) = %q, want empty", c.in, got)
			}
			continue
		}
		if !contains(got, c.want) {
			t.Errorf("TypeTag(%q) = %q, want it to contain %q", c.in, got, c.want)
		}
	}
}

func TestLoggedChipPicksBucketByExpectedHours(t *testing.T) {
	met := LoggedChip("8h", 8*3600, 8)
	short := LoggedChip("2h", 2*3600, 8)
	if met == short {
		t.Error("LoggedChip: met-target and short-of-target render identically, want different styling")
	}
	// A day exactly at the target should use the "met" styling, not "short".
	exact := LoggedChip("8h", 8*3600, 8)
	if exact != met {
		t.Error("LoggedChip: exactly-at-target should match the met-target style")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
