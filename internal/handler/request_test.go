package handler

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
)

func TestBindJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		body string
		want problem.Code
	}{
		{`{"id":"acme"}`, problem.MalformedRequest},
		{`{"id":`, problem.MalformedRequest},
		{`{}`, problem.ValidationFailed},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		var req struct {
			ID uuid.UUID `json:"id" binding:"required"`
		}
		got := problem.Resolve(c, slog.New(slog.DiscardHandler), bindJSON(c, &req))
		if got.Code != tc.want {
			t.Errorf("%s: code = %s, want %s", tc.body, got.Code, tc.want)
		}
	}
}

func TestRoutesNeedAUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens, integrations := NewTokenHandler(nil, nil), NewIntegrationHandler(nil, nil, nil, false)
	authH := NewAuthHandler(nil, nil, nil, nil, nil, nil, false)
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	r.POST("/me/tokens", tokens.Create)
	r.GET("/me/tokens", tokens.List)
	r.DELETE("/me/tokens/:id", tokens.Delete)
	r.GET("/me/integrations", integrations.List)
	r.DELETE("/me/integrations/:id", integrations.Delete)
	r.GET("/me", authH.Me)
	r.DELETE("/me/identities/:id", authH.UnlinkIdentity)
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/me/tokens", strings.NewReader(`{}`)),
		httptest.NewRequest(http.MethodGet, "/me/tokens", nil),
		httptest.NewRequest(http.MethodDelete, "/me/tokens/"+uuid.NewString(), nil),
		httptest.NewRequest(http.MethodGet, "/me/integrations", nil),
		httptest.NewRequest(http.MethodDelete, "/me/integrations/"+uuid.NewString(), nil),
		httptest.NewRequest(http.MethodGet, "/me", nil),
		httptest.NewRequest(http.MethodDelete, "/me/identities/"+uuid.NewString(), nil),
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), `"code":"unauthorized"`) {
			t.Errorf("%s %s: %d %s", req.Method, req.URL, w.Code, w.Body)
		}
	}
}

func TestCallbackChecksState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewAuthHandler(nil, nil, nil, nil, nil, nil, false)
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	r.GET("/auth/:provider/callback", h.Callback)
	for _, tc := range []struct {
		name, query, cookie string
		code                problem.Code
		detail              string
	}{
		{"no cookie", "?state=acme", "", problem.MalformedRequest, "missing state cookie"},
		{"other state", "?state=acme", "other", problem.MalformedRequest, "state mismatch"},
		{"provider error", "?state=acme&error=access_denied", "acme", problem.Unauthorized, "authentication failed at provider"},
		{"no code", "?state=acme", "acme", problem.MalformedRequest, "missing code"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/auth/acme/callback"+tc.query, nil)
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: stateCookieName, Value: tc.cookie})
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.code.Status() || w.Header().Get("Content-Type") != "application/problem+json" ||
			!strings.Contains(w.Body.String(), `"detail":"`+tc.detail+`"`) {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
}
