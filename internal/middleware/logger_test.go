package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestLoggerDropsQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	r := gin.New()
	r.Use(RequestID(), RequestLogger(slog.New(slog.NewTextHandler(&buf, nil))))
	r.GET("/auth/:provider/callback", func(c *gin.Context) { c.Status(http.StatusFound) })

	req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=secret-code&state=secret-state", nil)
	req.RemoteAddr = "192.0.2.10:51234"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	line := buf.String()
	id := w.Header().Get("X-Request-ID")
	for _, want := range []string{"request_id=" + id, "method=GET", "path=/auth/github/callback ", "route=/auth/:provider/callback", "status=302", "latency=", "client_ip=192.0.2.10"} {
		if !strings.Contains(line, want) {
			t.Errorf("log line %q misses %q", line, want)
		}
	}
	for _, leak := range []string{"secret-code", "secret-state", "?"} {
		if strings.Contains(line, leak) {
			t.Errorf("log line %q leaks %q", line, leak)
		}
	}
}

func TestRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })
	for _, tc := range []struct {
		name, sent string
		kept       bool
	}{
		{"none", "", false},
		{"from the proxy", "acme-7f3a.1", true},
		{"with spaces", "acme 7f3a", false},
		{"too long", strings.Repeat("a", 65), false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.sent != "" {
			req.Header.Set("X-Request-ID", tc.sent)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		got := w.Header().Get("X-Request-ID")
		if got == "" || (got == tc.sent) != tc.kept {
			t.Errorf("%s: request id = %q", tc.name, got)
		}
	}
}
