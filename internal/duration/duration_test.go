package duration

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"2h", 7200},
		{"1h30m", 5400},
		{"90m", 5400},
		{"0.5h", 1800},
		{"45m", 2700},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{"", "abc", "-1h", "0h", "0m", "2d"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) expected error, got nil", in)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		secs int
		want string
	}{
		{7200, "2h"},
		{5400, "1h 30m"},
		{2700, "45m"},
		{0, "0m"},
	}
	for _, c := range cases {
		if got := Format(c.secs); got != c.want {
			t.Errorf("Format(%d) = %q, want %q", c.secs, got, c.want)
		}
	}
}

func TestParseFormatRoundTrip(t *testing.T) {
	secs, err := Parse("2h30m")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := Format(secs), "2h 30m"; got != want {
		t.Errorf("Format(Parse(\"2h30m\")) = %q, want %q", got, want)
	}
}
