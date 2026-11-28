package workload

import (
	"strings"
	"testing"
)

func TestValidSubject(t *testing.T) {
	for _, tc := range []struct {
		subject string
		ok      bool
	}{
		{"repo:acme/addons:ref:refs/heads/main", true},
		{"repo:acme/addons:*", true},
		{"repo:acme/*", true},
		{"acme/addons", true},
		{"", false},
		{"*", false},
		{":*", false},
		{"/*", false},
		{"repo:acme/app*", false},
		{"repo:*:ref:refs/heads/main", false},
		{"repo:acme/*:*", false},
		{"repo:acme/addons:**", false},
		{"repo:acme/addons:*x", false},
		{"repo:acme/addons :*", false},
		{"repo:acme/addons\n", false},
		{"repo:" + strings.Repeat("a", 512), false},
	} {
		if got := ValidSubject(tc.subject); got != tc.ok {
			t.Errorf("ValidSubject(%q) = %v, want %v", tc.subject, got, tc.ok)
		}
	}
}

func TestMatchSubject(t *testing.T) {
	for _, tc := range []struct {
		subject, sub string
		ok           bool
	}{
		{"repo:acme/addons:ref:refs/heads/main", "repo:acme/addons:ref:refs/heads/main", true},
		{"repo:acme/addons:ref:refs/heads/main", "repo:acme/addons:ref:refs/heads/main2", false},
		{"repo:acme/addons:ref:refs/heads/main", "repo:acme/addons:ref:refs/heads/mai", false},
		{"repo:acme/addons:*", "repo:acme/addons:ref:refs/heads/main", true},
		{"repo:acme/addons:*", "repo:acme/addons:pull_request", true},
		{"repo:acme/addons:*", "repo:acme/addons:", false},
		{"repo:acme/addons:*", "repo:acme/addons-evil:ref:refs/heads/main", false},
		{"repo:acme/addons:*", "repo:acme/addons", false},
		{"repo:acme/*", "repo:acme/addons:ref:refs/heads/main", true},
		{"repo:acme/*", "repo:acmeevil/addons:ref:refs/heads/main", false},
		{"repo:acme/addons:*", "repo:acme/addons:*", true},
		{"repo:acme/addons", "repo:acme/addons:*", false},
	} {
		if got := MatchSubject(tc.subject, tc.sub); got != tc.ok {
			t.Errorf("MatchSubject(%q, %q) = %v, want %v", tc.subject, tc.sub, got, tc.ok)
		}
	}
}
