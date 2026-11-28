package handler

import (
	"strings"
	"testing"
)

func TestNewUserCode(t *testing.T) {
	for range 100 {
		code, err := newUserCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != userCodeLength || strings.Trim(code, userCodeAlphabet) != "" {
			t.Fatalf("code %q is not %d characters of %s", code, userCodeLength, userCodeAlphabet)
		}
		if got, ok := normalizeUserCode(formatUserCode(code)); !ok || got != code {
			t.Fatalf("formatted %q normalizes to %q, %v", formatUserCode(code), got, ok)
		}
	}
}

func TestFormatUserCode(t *testing.T) {
	if got := formatUserCode("BCDFGHJK"); got != "BCDF-GHJK" {
		t.Errorf("formatUserCode = %q, want BCDF-GHJK", got)
	}
}

func TestNormalizeUserCode(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"BCDF-GHJK", "BCDFGHJK", true},
		{"bcdf-ghjk", "BCDFGHJK", true},
		{"BCDFGHJK", "BCDFGHJK", true},
		{"bCdFgHjK", "BCDFGHJK", true},
		{"", "", false},
		{"BCDF-GHJ", "", false},
		{"BCDF-GHJKL", "", false},
		{"BCDF--GHJK", "", false},
		{"ABCD-GHJK", "", false},
		{"BCD0-GHJK", "", false},
		{"BCDF GHJK", "", false},
	} {
		got, ok := normalizeUserCode(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("normalizeUserCode(%q) = %q, %v, want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
