package handler

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
)

const plainToken = "odp_pat_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestNewAPIToken(t *testing.T) {
	now := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	userID := uuid.New()

	tok := newAPIToken(userID, createTokenRequest{Name: "ci", Scopes: []string{"addons:sync", "addons:read", "addons:sync"}, ExpiresInDays: 30}, plainToken, now)
	if tok.UserID != userID || tok.Name != "ci" {
		t.Errorf("owner or name not taken over: %+v", tok)
	}
	if tok.TokenHash != apitoken.Hash(plainToken) {
		t.Errorf("TokenHash = %s, want the sha256 of the token", tok.TokenHash)
	}
	if !slices.Equal(tok.Scopes, []string{"addons:read", "addons:sync"}) {
		t.Errorf("Scopes = %v, want them sorted and once each", tok.Scopes)
	}
	if tok.Prefix != "odp_pat_0123" || tok.LastFour != "cdef" {
		t.Errorf("display parts = %q, %q", tok.Prefix, tok.LastFour)
	}
	if want := now.AddDate(0, 0, 30); tok.ExpiresAt == nil || !tok.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", tok.ExpiresAt, want)
	}

	tok = newAPIToken(userID, createTokenRequest{Name: "ci"}, plainToken, now)
	if want := now.AddDate(0, 0, apitoken.DefaultLifetimeDays); tok.ExpiresAt == nil || !tok.ExpiresAt.Equal(want) {
		t.Errorf("token without expires_in_days expires at %v, want %v", tok.ExpiresAt, want)
	}
}

func TestCreateTokenRequestValidation(t *testing.T) {
	tests := []struct {
		body string
		ok   bool
	}{
		{`{"name":"ci","scopes":["addons:read"]}`, true},
		{`{"name":"ci","scopes":["addons:read","addons:sync"],"expires_in_days":365}`, true},
		{`{"name":"ci","scopes":["addons:read"],"expires_in_days":0}`, true},
		{`{"name":"ci","scopes":["addons:read"],"expires_in_days":-1}`, false},
		{`{"name":"ci","scopes":["addons:read"],"expires_in_days":366}`, false},
		{`{"name":"ci"}`, false},
		{`{"name":"ci","scopes":[]}`, false},
		{`{"name":"ci","scopes":["addons:write"]}`, false},
		{`{"scopes":["addons:read"],"expires_in_days":30}`, false},
	}
	for _, tt := range tests {
		var req createTokenRequest
		if err := json.Unmarshal([]byte(tt.body), &req); err != nil {
			t.Fatal(err)
		}
		err := binding.Validator.ValidateStruct(&req)
		if err == nil {
			err = req.check()
		}
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v, want ok = %v", tt.body, err, tt.ok)
		}
	}
}

func TestTokenResponses(t *testing.T) {
	tok := newAPIToken(uuid.New(), createTokenRequest{Name: "ci"}, plainToken, time.Now())

	created, err := json.Marshal(createTokenResponse{APIToken: tok, Token: plainToken})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(created), `"token":"`+plainToken+`"`) {
		t.Errorf("create response lacks the token: %s", created)
	}

	listed, err := json.Marshal(tok)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{plainToken, tok.TokenHash, `"token`} {
		if strings.Contains(string(listed), secret) {
			t.Errorf("list entry contains %q: %s", secret, listed)
		}
	}
	for _, field := range []string{`"prefix":"odp_pat_0123"`, `"last_four":"cdef"`} {
		if !strings.Contains(string(listed), field) {
			t.Errorf("list entry lacks %s: %s", field, listed)
		}
	}
}
