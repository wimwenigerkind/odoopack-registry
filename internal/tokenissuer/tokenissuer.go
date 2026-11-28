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
// MaxLifetimeDays is the limit a lifetime that is too long broke.
type InvalidError struct {
	Scopes          []int
	LifetimeTooLong bool
	MaxLifetimeDays int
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

// Request takes a lifetime of zero as apitoken.DefaultLifetimeDays, or the
// maximum when that is shorter. A token always expires, so that a forgotten
// one does not stay valid for good.
type Request struct {
	Owner    Owner
	Name     string
	Scopes   []string
	Lifetime time.Duration
}

// dayCeiling keeps Days far below the 292 years a Duration holds.
const dayCeiling = 100 * 366

// Days is a lifetime of whole days that does not overflow.
func Days(n int) time.Duration {
	return time.Duration(min(n, dayCeiling)) * 24 * time.Hour
}

func (r Request) check(maxDays int) error {
	var invalid InvalidError
	for i, scope := range r.Scopes {
		if !slices.Contains(apitoken.Scopes, scope) {
			invalid.Scopes = append(invalid.Scopes, i)
		}
	}
	invalid.LifetimeTooLong = r.Lifetime > Days(maxDays)
	if invalid.LifetimeTooLong {
		invalid.MaxLifetimeDays = maxDays
	}
	if len(invalid.Scopes) > 0 || invalid.LifetimeTooLong {
		return &invalid
	}
	return nil
}

type Issuer struct {
	store   Store
	now     func() time.Time
	maxDays int
}

// New caps every lifetime at maxDays, tokens.max_lifetime_days.
func New(store Store, now func() time.Time, maxDays int) *Issuer {
	return &Issuer{store: store, now: now, maxDays: maxDays}
}

// Issue returns the plain token, the only time it is available.
func (i *Issuer) Issue(req Request) (string, models.APIToken, error) {
	if req.Owner.prefix == "" {
		return "", models.APIToken{}, ErrNoOwner
	}
	if err := req.check(i.maxDays); err != nil {
		return "", models.APIToken{}, err
	}
	plain, err := apitoken.Generate(req.Owner.prefix)
	if err != nil {
		return "", models.APIToken{}, err
	}
	if req.Lifetime == 0 {
		req.Lifetime = min(Days(apitoken.DefaultLifetimeDays), Days(i.maxDays))
	}
	tok := newAPIToken(req, plain, i.now())
	if err := i.store.Create(&tok); err != nil {
		return "", models.APIToken{}, err
	}
	return plain, tok, nil
}

func newAPIToken(req Request, plain string, now time.Time) models.APIToken {
	prefix, lastFour := apitoken.DisplayParts(plain)
	expiresAt := now.Add(req.Lifetime)
	scopes := slices.Clone(req.Scopes)
	slices.Sort(scopes)
	return models.APIToken{
		// The lifetime check compares expiry and creation, so both use one clock.
		Base:             models.Base{CreatedAt: now},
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
