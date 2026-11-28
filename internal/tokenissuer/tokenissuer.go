package tokenissuer

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

var ErrNoOwner = errors.New("token has no owner")

// InvalidError names rejected scopes by their index in Request.Scopes.
type InvalidError struct {
	Scopes          []int
	LifetimeTooLong bool
}

func (e *InvalidError) Error() string {
	return "invalid scopes or lifetime"
}

type Store interface {
	Create(token *models.APIToken) error
}

// Owner is either a user or a service account, never both.
type Owner struct {
	userID           *uuid.UUID
	serviceAccountID *uuid.UUID
	prefix           string
}

func User(id uuid.UUID) Owner {
	return Owner{userID: &id, prefix: apitoken.PersonalPrefix}
}

func ServiceAccount(id uuid.UUID) Owner {
	return Owner{serviceAccountID: &id, prefix: apitoken.ServiceAccountPrefix}
}

// Workload is a service account acting through a CI job's workload identity.
func Workload(serviceAccountID uuid.UUID) Owner {
	return Owner{serviceAccountID: &serviceAccountID, prefix: apitoken.WorkloadPrefix}
}

// Request takes a lifetime of zero as apitoken.DefaultLifetimeDays. A token
// always expires, so that a forgotten one does not stay valid for good.
type Request struct {
	Owner    Owner
	Name     string
	Scopes   []string
	Lifetime time.Duration
}

// Days is a lifetime of whole days that does not overflow: anything above
// apitoken.MaxLifetimeDays stays too long.
func Days(n int) time.Duration {
	return time.Duration(min(n, apitoken.MaxLifetimeDays+1)) * 24 * time.Hour
}

func (r Request) check() error {
	var invalid InvalidError
	for i, scope := range r.Scopes {
		if !slices.Contains(apitoken.Scopes, scope) {
			invalid.Scopes = append(invalid.Scopes, i)
		}
	}
	invalid.LifetimeTooLong = r.Lifetime > Days(apitoken.MaxLifetimeDays)
	if len(invalid.Scopes) > 0 || invalid.LifetimeTooLong {
		return &invalid
	}
	return nil
}

type Issuer struct {
	store Store
	now   func() time.Time
}

func New(store Store, now func() time.Time) *Issuer {
	return &Issuer{store: store, now: now}
}

// Issue returns the plain token, the only time it is available.
func (i *Issuer) Issue(req Request) (string, models.APIToken, error) {
	if req.Owner.prefix == "" {
		return "", models.APIToken{}, ErrNoOwner
	}
	if err := req.check(); err != nil {
		return "", models.APIToken{}, err
	}
	plain, err := apitoken.Generate(req.Owner.prefix)
	if err != nil {
		return "", models.APIToken{}, err
	}
	tok := newAPIToken(req, plain, i.now())
	if err := i.store.Create(&tok); err != nil {
		return "", models.APIToken{}, err
	}
	return plain, tok, nil
}

func newAPIToken(req Request, plain string, now time.Time) models.APIToken {
	prefix, lastFour := apitoken.DisplayParts(plain)
	lifetime := req.Lifetime
	if lifetime == 0 {
		lifetime = Days(apitoken.DefaultLifetimeDays)
	}
	expiresAt := now.Add(lifetime)
	scopes := slices.Clone(req.Scopes)
	slices.Sort(scopes)
	return models.APIToken{
		UserID:           req.Owner.userID,
		ServiceAccountID: req.Owner.serviceAccountID,
		Name:             req.Name,
		TokenHash:        apitoken.Hash(plain),
		Prefix:           prefix,
		LastFour:         lastFour,
		Scopes:           slices.Compact(scopes),
		ExpiresAt:        &expiresAt,
	}
}
