package handler

import (
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
)

// Manual syncs: a user may start syncBurst at once and then one every
// syncRefill, across all addons; each addon syncs manually at most once per
// limits.sync_interval, whoever asks.
const (
	syncBurst  = 10
	syncRefill = 30 * time.Second
)

// Webhooks: a repository, or a token, may deliver webhookBurst at once and
// then one every webhookRefill. The unique index on active sync jobs already
// folds pushes into one pending job per addon; the limit bounds the lookups
// and the work behind a token that sends a flood. Client IPs are no key: the
// server trusts no proxy, so behind an ingress every request has its address.
const (
	webhookBurst  = 30
	webhookRefill = 2 * time.Second
)

type bucket struct {
	tokens float64
	at     time.Time
}

// take refills b for the time since it was last used and takes one token. If
// none is left it returns b unchanged and the wait until the next token.
func take(b bucket, now time.Time, burst int, refill time.Duration) (bucket, time.Duration, bool) {
	if b.at.IsZero() {
		b = bucket{tokens: float64(burst), at: now}
	}
	if elapsed := now.Sub(b.at); elapsed > 0 {
		b.tokens = math.Min(float64(burst), b.tokens+float64(elapsed)/float64(refill))
		b.at = now
	}
	if b.tokens < 1 {
		return b, time.Duration((1 - b.tokens) * float64(refill)), false
	}
	b.tokens--
	return b, 0, true
}

// limiter keeps one token bucket per key in this process. The keys are
// users or webhook senders, so the map is bounded by the number of accounts,
// tokens and repositories. With several web replicas a key gets the burst
// once per replica; the database interval per addon is the limit that holds
// across all of them.
type limiter[K comparable] struct {
	mu      sync.Mutex
	buckets map[K]bucket
	now     func() time.Time
	burst   int
	refill  time.Duration
}

func newLimiter[K comparable](burst int, refill time.Duration, now func() time.Time) *limiter[K] {
	return &limiter[K]{buckets: map[K]bucket{}, now: now, burst: burst, refill: refill}
}

func (l *limiter[K]) allow(key K) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, wait, ok := take(l.buckets[key], l.now(), l.burst, l.refill)
	l.buckets[key] = b
	return wait, ok
}

func tooManyRequests(c *gin.Context, wait time.Duration) error {
	c.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	return problem.New(problem.TooManyRequests, "too many sync requests, retry later")
}
