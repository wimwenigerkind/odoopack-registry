package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type fakeTokens struct {
	byHash  map[string]models.APIToken
	touched []uuid.UUID
	err     error
}

func (f *fakeTokens) GetActiveByHash(hash string) (*models.APIToken, error) {
	if f.err != nil {
		return nil, f.err
	}
	tok, ok := f.byHash[hash]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return &tok, nil
}

func (f *fakeTokens) TouchLastUsed(id uuid.UUID, _ time.Time) error {
	f.touched = append(f.touched, id)
	return nil
}

// testMaxLifetime is the default of tokens.max_lifetime_days.
const testMaxLifetime = apitoken.DefaultMaxLifetimeDays * 24 * time.Hour

// expiring is a token of userID that lives an hour from now on.
func expiring(userID uuid.UUID, scopes ...string) models.APIToken {
	now := time.Now()
	expiresAt := now.Add(time.Hour)
	return models.APIToken{Base: models.Base{ID: uuid.New(), CreatedAt: now}, UserID: &userID, Scopes: scopes, ExpiresAt: &expiresAt}
}

func TestBearerToken(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	created := now.Add(-24 * time.Hour)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	tooFar := created.Add(testMaxLifetime + time.Second)
	userID := uuid.New()
	const (
		valid    = "odp_valid"
		expired  = "odp_expired"
		forever  = "odp_forever"
		tooLong  = "odp_too_long"
		atTheMax = "odp_at_the_max"
	)
	atMax := created.Add(testMaxLifetime)
	store := &fakeTokens{byHash: map[string]models.APIToken{
		apitoken.Hash(valid):    {Base: models.Base{ID: uuid.New(), CreatedAt: created}, UserID: &userID, ExpiresAt: &future},
		apitoken.Hash(expired):  {Base: models.Base{ID: uuid.New(), CreatedAt: created}, UserID: &userID, ExpiresAt: &past},
		apitoken.Hash(forever):  {Base: models.Base{ID: uuid.New(), CreatedAt: created}, UserID: &userID},
		apitoken.Hash(tooLong):  {Base: models.Base{ID: uuid.New(), CreatedAt: created}, UserID: &userID, ExpiresAt: &tooFar},
		apitoken.Hash(atTheMax): {Base: models.Base{ID: uuid.New(), CreatedAt: created}, UserID: &userID, ExpiresAt: &atMax},
	}}

	tests := []struct {
		name   string
		header string
		ok     bool
	}{
		{"valid token", "Bearer " + valid, true},
		{"token that lives the maximum", "Bearer " + atTheMax, true},
		{"expired token", "Bearer " + expired, false},
		{"token without expiry", "Bearer " + forever, false},
		{"token that outlives the maximum", "Bearer " + tooLong, false},
		{"unknown token", "Bearer odp_unknown", false},
		{"stored hash sent as token", "Bearer " + apitoken.Hash(valid), false},
		{"no bearer scheme", valid, false},
		{"empty token", "Bearer  ", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store.touched = nil
			got, err := bearerToken(tt.header, store, testMaxLifetime, now)
			if ok := err == nil; ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if tt.ok && got.ID != userID {
				t.Errorf("user = %s, want %s", got.ID, userID)
			}
			wantTouched := 0
			if tt.ok {
				wantTouched = 1
			}
			if len(store.touched) != wantTouched {
				t.Errorf("last used touched %d times, want %d", len(store.touched), wantTouched)
			}
		})
	}
}

func TestRegistryAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	past := time.Now().Add(-time.Hour)
	store := &fakeTokens{byHash: map[string]models.APIToken{
		apitoken.Hash("odp_valid"):   expiring(userID, apitoken.ScopeAddonsRead),
		apitoken.Hash("odp_expired"): {Base: models.Base{ID: uuid.New()}, UserID: &userID, Scopes: []string{apitoken.ScopeAddonsRead}, ExpiresAt: &past},
		apitoken.Hash("odp_sync"):    expiring(userID, apitoken.ScopeAddonsSync),
	}}
	down := &fakeTokens{err: errors.New("connection refused")}
	const realm = "https://registry.example.com"

	tests := []struct {
		name      string
		tokens    *fakeTokens
		mode      config.Mode
		header    string
		status    int
		body      string
		challenge string
	}{
		{"public without token", store, "public", "", http.StatusOK, "anonymous", ""},
		{"public with valid token", store, "public", "Bearer odp_valid", http.StatusOK, userID.String(), ""},
		{"private with valid token", store, "private", "Bearer odp_valid", http.StatusOK, userID.String(), ""},
		{"private without token", store, "private", "", http.StatusUnauthorized, "", `Bearer realm="` + realm + `"`},
		{"unknown token", store, "public", "Bearer odp_unknown", http.StatusUnauthorized, "", `Bearer realm="` + realm + `", error="invalid_token"`},
		{"expired token", store, "public", "Bearer odp_expired", http.StatusUnauthorized, "", `Bearer realm="` + realm + `", error="invalid_token"`},
		{"other scheme", store, "public", "Basic dXNlcjpwYXNz", http.StatusUnauthorized, "", `Bearer realm="` + realm + `", error="invalid_token"`},
		{"token without the read scope", store, "public", "Bearer odp_sync", http.StatusForbidden, "", `Bearer realm="` + realm + `", error="insufficient_scope", scope="addons:read"`},
		{"lookup fails", down, "public", "Bearer odp_valid", http.StatusServiceUnavailable, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.GET("/registry/v1/addons/*name", RegistryAuth(tc.tokens, testMaxLifetime, tc.mode, realm, time.Now), whoami)
			req := httptest.NewRequest(http.MethodGet, "/registry/v1/addons/acme/x", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			w := serve(r, req)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body)
			}
			if tc.body != "" && w.Body.String() != tc.body {
				t.Errorf("body = %q, want %q", w.Body.String(), tc.body)
			}
			if got := w.Header().Get("WWW-Authenticate"); got != tc.challenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, tc.challenge)
			}
			if tc.status >= 400 && w.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", w.Header().Get("Content-Type"))
			}
		})
	}
}

func TestRegistryAuthPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	tok := expiring(userID, apitoken.ScopeAddonsRead)
	tokenID := tok.ID
	store := &fakeTokens{byHash: map[string]models.APIToken{apitoken.Hash("odp_valid"): tok}}
	var got Principal
	r := gin.New()
	r.GET("/registry/v1/addons/*name", RegistryAuth(store, testMaxLifetime, "private", "https://registry.example.com", time.Now), func(c *gin.Context) {
		got, _ = CurrentPrincipal(c)
	})
	req := httptest.NewRequest(http.MethodGet, "/registry/v1/addons/acme/x", nil)
	req.Header.Set("Authorization", "Bearer odp_valid")
	serve(r, req)

	want := Principal{Kind: PrincipalUser, ID: userID, TokenID: tokenID, Scopes: []string{apitoken.ScopeAddonsRead}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("principal = %+v, want %+v", got, want)
	}
}

func TestPrincipalAllows(t *testing.T) {
	read := apitoken.ScopeAddonsRead
	tests := []struct {
		name string
		p    Principal
		want bool
	}{
		{"session", Principal{Session: true}, true},
		{"token with the scope", Principal{TokenID: uuid.New(), Scopes: []string{read}}, true},
		{"token without the scope", Principal{TokenID: uuid.New(), Scopes: []string{apitoken.ScopeAddonsSync}}, false},
		{"token without scopes", Principal{TokenID: uuid.New()}, false},
		{"zero value", Principal{}, false},
	}
	for _, tt := range tests {
		if got := tt.p.Allows(read); got != tt.want {
			t.Errorf("%s: Allows = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestBearerTokenOfServiceAccount(t *testing.T) {
	for _, prefix := range []string{apitoken.ServiceAccountPrefix, apitoken.WorkloadPrefix} {
		accountID := uuid.New()
		tok := expiring(uuid.Nil, apitoken.ScopeAddonsRead)
		tok.UserID, tok.ServiceAccountID = nil, &accountID
		tokenID := tok.ID
		store := &fakeTokens{byHash: map[string]models.APIToken{apitoken.Hash(prefix + "ci"): tok}}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

		got, err := bearerToken("Bearer "+prefix+"ci", store, testMaxLifetime, time.Now())
		if err != nil || got.Kind != PrincipalServiceAccount || got.ID != accountID || got.TokenID != tokenID {
			t.Fatalf("%s: principal = %+v, %v", prefix, got, err)
		}
		setPrincipal(c, got)
		if _, ok := CurrentUserID(c); ok {
			t.Errorf("%s: a service account passes as a user", prefix)
		}
	}
}
