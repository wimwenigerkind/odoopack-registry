package problem

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	UseJSONFieldNames()
	var logs bytes.Buffer
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Header(HeaderRequestID, "acme-1") }, Handler(slog.New(slog.NewTextHandler(&logs, nil))))
	r.GET("/missing", func(c *gin.Context) { c.Error(New(NotFound, "addon not found")) })
	r.GET("/typo", func(c *gin.Context) { c.Error(New("no_such_code", "oops")) })
	r.GET("/db", func(c *gin.Context) {
		c.Error(Wrap(InternalError, "internal error", errors.New("dial tcp 10.0.0.5:5432")))
	})
	r.GET("/unknown", func(c *gin.Context) { c.Error(errors.New("secret host db.acme.internal")) })
	r.POST("/bind", func(c *gin.Context) {
		var req struct {
			Name   string   `json:"name" binding:"required"`
			Scopes []string `json:"scopes" binding:"min=1"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.Error(err)
		}
	})
	r.GET("/written", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
		c.Writer.WriteHeaderNow()
		c.Error(New(Conflict, "too late"))
	})

	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		code                     Code
		detail                   string
	}{
		{"domain error", http.MethodGet, "/missing", "", 404, NotFound, "addon not found"},
		{"code outside the enum", http.MethodGet, "/typo", "", 500, InternalError, "oops"},
		{"5xx with a cause", http.MethodGet, "/db", "", 500, InternalError, "internal error"},
		{"plain error", http.MethodGet, "/unknown", "", 500, InternalError, "the server could not process the request"},
		{"invalid fields", http.MethodPost, "/bind", `{"scopes":[]}`, 422, ValidationFailed, "the request has invalid fields"},
		{"broken json", http.MethodPost, "/bind", `{"name":`, 400, MalformedRequest, "the request body is not valid JSON"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		var got details
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: %v: %s", tc.name, err, w.Body)
		}
		if w.Code != tc.status || got.Status != tc.status || got.Code != tc.code || got.Detail != tc.detail {
			t.Errorf("%s: %d %+v", tc.name, w.Code, got)
		}
		if got.Instance != "acme-1" || got.Title != http.StatusText(tc.status) || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: instance %q, title %q, content type %q", tc.name, got.Instance, got.Title, w.Header().Get("Content-Type"))
		}
		if tc.code == ValidationFailed {
			want := []FieldError{
				{Field: "name", Code: FieldRequired, Message: "is required"},
				{Field: "scopes", Code: FieldTooFewItems, Message: "must contain at least 1 items"},
			}
			if len(got.Errors) != len(want) || got.Errors[0] != want[0] || got.Errors[1] != want[1] {
				t.Errorf("field errors = %+v", got.Errors)
			}
		}
	}
	if !strings.Contains(logs.String(), "dial tcp 10.0.0.5:5432") || !strings.Contains(logs.String(), "secret host") {
		t.Errorf("causes of 5xx are not logged: %s", logs.String())
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/written", nil))
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Errorf("written response changed: %d %s", w.Code, w.Body)
	}
}

func TestFallbacks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.NoRoute(NoRoute)
	r.NoMethod(NoMethod)
	r.Use(Recovery(slog.New(slog.NewTextHandler(&logs, nil))))
	r.GET("/panic", func(*gin.Context) { panic("acme exploded") })
	r.GET("/abort", func(*gin.Context) { panic(http.ErrAbortHandler) })

	for _, tc := range []struct {
		name, method, path string
		code               Code
	}{
		{"panic", http.MethodGet, "/panic", InternalError},
		{"unknown route", http.MethodGet, "/nowhere", NotFound},
		{"unknown method", http.MethodDelete, "/panic", MethodNotAllowed},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		var got details
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: %v: %s", tc.name, err, w.Body)
		}
		if w.Code != tc.code.Status() || got.Code != tc.code {
			t.Errorf("%s: %d %+v", tc.name, w.Code, got)
		}
	}
	if !strings.Contains(logs.String(), "acme exploded") || !strings.Contains(logs.String(), "stack=") {
		t.Errorf("panic not logged with its stack: %s", logs.String())
	}

	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Errorf("recovered %v, want http.ErrAbortHandler passed on", rec)
		}
	}()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/abort", nil))
}

func TestLegacyHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	UseJSONFieldNames()
	r := gin.New()
	r.Use(LegacyHandler(slog.New(slog.DiscardHandler)))
	r.POST("/bind", func(c *gin.Context) {
		var req struct {
			Name string `json:"name" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.Error(err)
		}
	})
	r.GET("/missing", func(c *gin.Context) { c.Error(New(NotFound, "addon not found")) })

	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{http.MethodPost, "/bind", `{}`, 422, `{"error":"name is required"}`},
		{http.MethodGet, "/missing", "", 404, `{"error":"addon not found"}`},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.status || w.Body.String() != tc.want {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body)
		}
	}
}
