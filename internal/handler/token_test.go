package handler

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
)

const plainToken = "odp_pat_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type discardStore struct{}

func (discardStore) Create(*models.APIToken) error { return nil }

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
	issuer := tokenissuer.New(discardStore{}, time.Now, apitoken.DefaultMaxLifetimeDays)
	for _, tt := range tests {
		var req createTokenRequest
		if err := json.Unmarshal([]byte(tt.body), &req); err != nil {
			t.Fatal(err)
		}
		err := binding.Validator.ValidateStruct(&req)
		if err == nil {
			_, _, err = issuer.Issue(tokenissuer.Request{Owner: tokenissuer.User(uuid.New()), Name: req.Name, Scopes: req.Scopes, Lifetime: tokenissuer.Days(req.ExpiresInDays)})
		}
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v, want ok = %v", tt.body, err, tt.ok)
		}
	}
}

func TestTokenResponses(t *testing.T) {
	prefix, lastFour := apitoken.DisplayParts(plainToken)
	tok := models.APIToken{Name: "ci", TokenHash: apitoken.Hash(plainToken), Prefix: prefix, LastFour: lastFour}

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

func TestInvalidTokenRequest(t *testing.T) {
	err := invalidTokenRequest(&tokenissuer.InvalidError{Scopes: []int{1}, LifetimeTooLong: true, MaxLifetimeDays: 365})
	var p *problem.Error
	if !errors.As(err, &p) || p.Code != problem.ValidationFailed {
		t.Fatalf("err = %v, want a %s problem", err, problem.ValidationFailed)
	}
	want := []problem.FieldError{
		{Field: "scopes[1]", Code: problem.FieldNotAllowed, Message: "is not an allowed value"},
		{Field: "expires_in_days", Code: problem.FieldTooLarge, Message: "must be at most 365"},
	}
	if !slices.Equal(p.Errors, want) {
		t.Errorf("Errors = %+v, want %+v", p.Errors, want)
	}
}
