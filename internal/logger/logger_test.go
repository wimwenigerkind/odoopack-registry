package logger

import "testing"

func TestSetup(t *testing.T) {
	for _, tc := range []struct {
		level string
		ok    bool
	}{
		{"info", true},
		{"DEBUG", true},
		{"warn", true},
		{"verbose", false},
		{"", false},
	} {
		if err := Setup(tc.level); (err == nil) != tc.ok {
			t.Errorf("Setup(%q) = %v", tc.level, err)
		}
	}
}
