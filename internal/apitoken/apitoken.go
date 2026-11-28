package apitoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// The prefix names the kind of principal, so that a leaked token is
// recognisable to secret scanners and to whoever finds it.
const (
	PersonalPrefix       = "odp_pat_"
	ServiceAccountPrefix = "odp_sat_"
	// WorkloadPrefix marks the short-lived service account tokens that a CI
	// job gets by workload identity.
	WorkloadPrefix = "odp_wlt_"
	// WebhookSecretPrefix marks the secret a forge signs webhooks with.
	WebhookSecretPrefix = "odp_whs_" //nolint:gosec // a prefix, no credential
)

const (
	ScopeAddonsRead = "addons:read"
	ScopeAddonsSync = "addons:sync"
)

var Scopes = []string{ScopeAddonsRead, ScopeAddonsSync}

const (
	DefaultLifetimeDays = 90
	// DefaultMaxLifetimeDays is tokens.max_lifetime_days when unset.
	DefaultMaxLifetimeDays = 365
)

// shownRandom is how many random characters after the prefix stay visible,
// enough to tell tokens apart in a list.
const shownRandom = 4

const lastFourLen = 4

func Generate(prefix string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

// Hash needs no salt or slow KDF: the token carries 256 random bits, so the hash
// cannot be brute forced, and a plain digest can be looked up by an index.
func Hash(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func DisplayParts(plain string) (prefix, lastFour string) {
	prefix = plain[:min(strings.LastIndexByte(plain, '_')+1+shownRandom, len(plain))]
	lastFour = plain[len(plain)-min(lastFourLen, len(plain)):]
	return prefix, lastFour
}

func Expired(expiresAt *time.Time, now time.Time) bool {
	return expiresAt != nil && !now.Before(*expiresAt)
}
