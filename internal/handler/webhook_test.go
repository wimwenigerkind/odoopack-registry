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
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
)

type fakeTokens map[string]models.APIToken

func (f fakeTokens) GetActiveByHash(hash string) (*models.APIToken, error) {
	tok, ok := f[hash]
	if !ok {
		return nil, nil
	}
	return &tok, nil
}

func (fakeTokens) TouchLastUsed(uuid.UUID, time.Time) error { return nil }

func TestWebhookErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const readOnly = "odp_pat_fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	created, expires := time.Now(), time.Now().Add(time.Hour)
	tokens := fakeTokens{
		apitoken.Hash(plainToken): {Base: models.Base{CreatedAt: created}, UserID: new(uuid.New()), Scopes: []string{apitoken.ScopeAddonsSync}, ExpiresAt: &expires},
		apitoken.Hash(readOnly):   {Base: models.Base{CreatedAt: created}, UserID: new(uuid.New()), Scopes: []string{apitoken.ScopeAddonsRead}, ExpiresAt: &expires},
	}
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	r.POST("/webhooks/forgejo", middleware.RequireToken(tokens, tokenissuer.Days(apitoken.DefaultMaxLifetimeDays), "https://registry.example.com", apitoken.ScopeAddonsSync, time.Now), NewWebhookHandler(nil, nil).Forgejo)

	for _, tc := range []struct {
		name, token, body string
		status            int
	}{
		{"no token", "", `{}`, http.StatusUnauthorized},
		{"unknown token", "odp_pat_acme", `{}`, http.StatusUnauthorized},
		{"token without sync", readOnly, `{}`, http.StatusForbidden},
		{"oversized body", plainToken, `{"repository":{"full_name":"acme/addons"},"pad":"` + strings.Repeat("x", maxWebhookBytes) + `"}`, http.StatusRequestEntityTooLarge},
		{"broken json", plainToken, `{"repository":`, http.StatusBadRequest},
		{"no repository", plainToken, `{}`, http.StatusUnprocessableEntity},
	} {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/forgejo", strings.NewReader(tc.body))
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		req.Header.Set("X-Forgejo-Event", "push")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
}
