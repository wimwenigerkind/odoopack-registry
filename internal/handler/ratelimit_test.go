package handler

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
)

func TestTakeSpendsTheBurstAndRefills(t *testing.T) {
	start := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	var b bucket
	var ok bool
	for i := range 3 {
		if b, _, ok = take(b, start, 3, 30*time.Second); !ok {
			t.Fatalf("request %d of the burst was refused", i+1)
		}
	}

	b, wait, ok := take(b, start.Add(10*time.Second), 3, 30*time.Second)
	if ok || wait != 20*time.Second {
		t.Fatalf("after the burst: ok = %v, wait = %s, want refused with 20s", ok, wait)
	}
	if b, _, ok = take(b, start.Add(30*time.Second), 3, 30*time.Second); !ok {
		t.Fatal("refused after one refill interval")
	}
	if _, _, ok = take(b, start.Add(31*time.Second), 3, 30*time.Second); ok {
		t.Fatal("allowed a second request on one refilled token")
	}

	// A long pause refills to the burst and no further.
	b, _, _ = take(b, start.Add(time.Hour), 3, 30*time.Second)
	if b.tokens != 2 {
		t.Errorf("tokens after a long pause and one request = %v, want 2", b.tokens)
	}
}

func TestLimiterKeepsKeysApart(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	l := newLimiter[uuid.UUID](1, time.Minute, func() time.Time { return now })
	alice, bob := uuid.New(), uuid.New()

	if _, ok := l.allow(alice); !ok {
		t.Fatal("first request refused")
	}
	if wait, ok := l.allow(alice); ok || wait != time.Minute {
		t.Fatalf("second request: ok = %v, wait = %s, want refused with 1m", ok, wait)
	}
	if _, ok := l.allow(bob); !ok {
		t.Fatal("another user was limited by the first one")
	}
	now = now.Add(time.Minute)
	if _, ok := l.allow(alice); !ok {
		t.Fatal("refused after the refill")
	}
}

func TestTooManyRequestsSetsRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	r.POST("/sync", func(c *gin.Context) { c.Error(tooManyRequests(c, 1500*time.Millisecond)) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/sync", nil))
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), `"detail":"too many sync requests, retry later"`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if got := w.Header().Get("Retry-After"); got != "2" {
		t.Errorf("Retry-After = %q, want 2", got)
	}
}
