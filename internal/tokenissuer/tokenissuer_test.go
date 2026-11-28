package tokenissuer

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

type memoryStore struct {
	created []models.APIToken
	err     error
}

func (s *memoryStore) Create(token *models.APIToken) error {
	if s.err != nil {
		return s.err
	}
	s.created = append(s.created, *token)
	return nil
}

var now = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

func fixedNow() time.Time { return now }

func TestIssueForUser(t *testing.T) {
	store := &memoryStore{}
	userID := uuid.New()

	plain, tok, err := New(store, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(Request{Owner: User(userID), Name: "ci", Scopes: []string{"addons:sync", "addons:read", "addons:sync"}, Lifetime: Days(30)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plain, apitoken.PersonalPrefix) {
		t.Errorf("token %q lacks the personal prefix", plain)
	}
	if prefix, lastFour := apitoken.DisplayParts(plain); tok.Prefix != prefix || tok.LastFour != lastFour {
		t.Errorf("display parts = %q, %q, want %q, %q", tok.Prefix, tok.LastFour, prefix, lastFour)
	}
	if tok.TokenHash != apitoken.Hash(plain) {
		t.Errorf("TokenHash = %s, want the sha256 of the token", tok.TokenHash)
	}
	if tok.UserID == nil || *tok.UserID != userID || tok.ServiceAccountID != nil {
		t.Errorf("owner = %v, %v, want user %s", tok.UserID, tok.ServiceAccountID, userID)
	}
	if tok.Name != "ci" {
		t.Errorf("Name = %q", tok.Name)
	}
	if !slices.Equal(tok.Scopes, []string{"addons:read", "addons:sync"}) {
		t.Errorf("Scopes = %v, want them sorted and once each", tok.Scopes)
	}
	if want := now.AddDate(0, 0, 30); tok.ExpiresAt == nil || !tok.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", tok.ExpiresAt, want)
	}
	if len(store.created) != 1 || store.created[0].TokenHash != tok.TokenHash {
		t.Errorf("stored %+v, want the returned token", store.created)
	}
}

func TestIssueForServiceAccount(t *testing.T) {
	accountID := uuid.New()

	plain, tok, err := New(&memoryStore{}, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(Request{Owner: ServiceAccount(accountID), Name: "ci", Scopes: []string{"addons:read"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plain, apitoken.ServiceAccountPrefix) || !strings.HasPrefix(tok.Prefix, apitoken.ServiceAccountPrefix) {
		t.Errorf("token %q, prefix %q lack the service account prefix", plain, tok.Prefix)
	}
	if tok.ServiceAccountID == nil || *tok.ServiceAccountID != accountID || tok.UserID != nil {
		t.Errorf("owner = %v, %v, want service account %s", tok.UserID, tok.ServiceAccountID, accountID)
	}
	if want := now.AddDate(0, 0, apitoken.DefaultLifetimeDays); tok.ExpiresAt == nil || !tok.ExpiresAt.Equal(want) {
		t.Errorf("token without a lifetime expires at %v, want %v", tok.ExpiresAt, want)
	}
}

func TestIssueRejects(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		want InvalidError
	}{
		{"unknown scopes", Request{Scopes: []string{"addons:read", "addons:write", "admin"}}, InvalidError{Scopes: []int{1, 2}}},
		{"lifetime too long", Request{Scopes: []string{"addons:read"}, Lifetime: Days(apitoken.DefaultMaxLifetimeDays) + time.Second}, InvalidError{LifetimeTooLong: true, MaxLifetimeDays: apitoken.DefaultMaxLifetimeDays}},
		{"both", Request{Scopes: []string{"addons:write"}, Lifetime: Days(apitoken.DefaultMaxLifetimeDays) + time.Second}, InvalidError{Scopes: []int{0}, LifetimeTooLong: true, MaxLifetimeDays: apitoken.DefaultMaxLifetimeDays}},
	}
	for _, tt := range tests {
		store := &memoryStore{}
		tt.req.Owner, tt.req.Name = User(uuid.New()), "ci"
		_, _, err := New(store, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(tt.req)
		var invalid *InvalidError
		if !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want an InvalidError", tt.name, err)
			continue
		}
		if !slices.Equal(invalid.Scopes, tt.want.Scopes) || invalid.LifetimeTooLong != tt.want.LifetimeTooLong || invalid.MaxLifetimeDays != tt.want.MaxLifetimeDays {
			t.Errorf("%s: err = %+v, want %+v", tt.name, *invalid, tt.want)
		}
		if len(store.created) != 0 {
			t.Errorf("%s: stored a rejected token", tt.name)
		}
	}

	_, _, err := New(&memoryStore{}, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(Request{Name: "ci", Scopes: []string{"addons:read"}})
	if !errors.Is(err, ErrNoOwner) {
		t.Errorf("token without owner: err = %v, want ErrNoOwner", err)
	}
}

func TestIssueStoreFails(t *testing.T) {
	failed := errors.New("database down")
	plain, _, err := New(&memoryStore{err: failed}, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(Request{Owner: User(uuid.New()), Name: "ci", Scopes: []string{"addons:read"}})
	if !errors.Is(err, failed) || plain != "" {
		t.Errorf("plain = %q, err = %v, want no token and the store error", plain, err)
	}
}

func TestIssueShortLifetime(t *testing.T) {
	_, tok, err := New(&memoryStore{}, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(Request{Owner: ServiceAccount(uuid.New()), Name: "ci", Scopes: []string{"addons:read"}, Lifetime: 15 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(15 * time.Minute); tok.ExpiresAt == nil || !tok.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", tok.ExpiresAt, want)
	}
}

func TestDaysDoesNotOverflow(t *testing.T) {
	if got := Days(1 << 62); got <= Days(apitoken.DefaultMaxLifetimeDays) {
		t.Errorf("Days(1<<62) = %v, want more than the maximum", got)
	}
	if got := Days(2); got != 48*time.Hour {
		t.Errorf("Days(2) = %v", got)
	}
}

func TestIssueCapsTheDefaultLifetime(t *testing.T) {
	issuer := New(&memoryStore{}, fixedNow, 30)
	_, tok, err := issuer.Issue(Request{Owner: User(uuid.New()), Name: "ci", Scopes: []string{"addons:read"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := now.AddDate(0, 0, 30); tok.ExpiresAt == nil || !tok.ExpiresAt.Equal(want) || !tok.CreatedAt.Equal(now) {
		t.Errorf("ExpiresAt = %v, CreatedAt = %v, want %v and %v", tok.ExpiresAt, tok.CreatedAt, want, now)
	}
	_, _, err = issuer.Issue(Request{Owner: User(uuid.New()), Name: "ci", Scopes: []string{"addons:read"}, Lifetime: Days(31)})
	var invalid *InvalidError
	if !errors.As(err, &invalid) || invalid.MaxLifetimeDays != 30 {
		t.Errorf("31 days under a maximum of 30: err = %v", err)
	}
}

func TestIssueForWorkload(t *testing.T) {
	accountID := uuid.New()
	plain, tok, err := New(&memoryStore{}, fixedNow, apitoken.DefaultMaxLifetimeDays).Issue(Request{Owner: Workload(accountID), Name: "ci", Scopes: []string{"addons:read"}, Lifetime: 15 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plain, apitoken.WorkloadPrefix) || !strings.HasPrefix(tok.Prefix, apitoken.WorkloadPrefix) {
		t.Errorf("token %q, prefix %q lack the workload prefix", plain, tok.Prefix)
	}
	if tok.ServiceAccountID == nil || *tok.ServiceAccountID != accountID || tok.UserID != nil {
		t.Errorf("owner = %v, %v, want service account %s", tok.UserID, tok.ServiceAccountID, accountID)
	}
}
