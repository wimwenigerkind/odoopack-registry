package workload

import (
	"strings"
	"unicode"
)

const maxSubjectLength = 512

// ValidSubject accepts an exact subject or a prefix that ends in ':' or '/'
// followed by one trailing '*', such as repo:acme/addons:*. A bare separator
// is no prefix, so ":*" and "/*" are refused like "*".
func ValidSubject(s string) bool {
	if s == "" || len(s) > maxSubjectLength || strings.ContainsFunc(s, unicode.IsSpace) {
		return false
	}
	prefix, wildcard := strings.CutSuffix(s, "*")
	if strings.Contains(prefix, "*") {
		return false
	}
	if !wildcard {
		return true
	}
	return len(prefix) > 1 && (strings.HasSuffix(prefix, ":") || strings.HasSuffix(prefix, "/"))
}

// MatchSubject reports whether sub, a token's verified sub claim, matches a
// subject that ValidSubject accepted. A prefix needs at least one more
// character after it.
func MatchSubject(subject, sub string) bool {
	if prefix, wildcard := strings.CutSuffix(subject, "*"); wildcard {
		return len(sub) > len(prefix) && strings.HasPrefix(sub, prefix)
	}
	return sub == subject
}
