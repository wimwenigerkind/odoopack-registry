package middleware

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

const (
	contextKeyPrincipal = "auth.principal"
	contextKeyAdmin     = "auth.admin"
)

type PrincipalKind string

const (
	PrincipalUser           PrincipalKind = "user"
	PrincipalServiceAccount PrincipalKind = "service_account"
)

// Principal is whoever a request acts for, through a browser session or
// through the token TokenID.
type Principal struct {
	Kind    PrincipalKind
	ID      uuid.UUID
	Session bool
	TokenID uuid.UUID
	Scopes  []string
}

// Allows reports whether the principal may use scope. Scopes limit tokens
// only; a browser session is limited by the user's rights alone.
func (p Principal) Allows(scope string) bool {
	return p.Session || slices.Contains(p.Scopes, scope)
}

func setPrincipal(c *gin.Context, p Principal) {
	c.Set(contextKeyPrincipal, p)
}

func CurrentPrincipal(c *gin.Context) (Principal, bool) {
	raw, ok := c.Get(contextKeyPrincipal)
	if !ok {
		return Principal{}, false
	}
	p, ok := raw.(Principal)
	return p, ok
}

// KnownAdmin is the admin role that session authentication read already; ok
// is false when the request has no session.
func KnownAdmin(c *gin.Context) (admin, ok bool) {
	raw, ok := c.Get(contextKeyAdmin)
	if !ok {
		return false, false
	}
	admin, ok = raw.(bool)
	return admin, ok
}

func RequireAdmin(sessions auth.SessionStore, users *repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		standing, ok := sessionUser(c, sessions, users)
		if ok && !standing.Admin {
			problem.Abort(c, problem.Forbidden, "admin required")
		}
	}
}

func RequireAuth(sessions auth.SessionStore, users *repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionUser(c, sessions, users)
	}
}

// sessionUser refuses the session of a deleted or disabled user. Disabling
// deletes the user's sessions, but a sign in that was under way may have
// created one since.
func sessionUser(c *gin.Context, sessions auth.SessionStore, users *repository.UserRepository) (repository.Standing, bool) {
	sess, ok, err := loadSession(c, sessions)
	if err != nil {
		abortStoreUnavailable(c)
		return repository.Standing{}, false
	}
	if !ok || sess.UserID == uuid.Nil {
		problem.Abort(c, problem.Unauthorized, "not authenticated")
		return repository.Standing{}, false
	}
	standing, err := users.Standing(sess.UserID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		slog.Error("user lookup failed", "error", err)
		problem.Abort(c, problem.InternalError, "internal error")
		return repository.Standing{}, false
	}
	if err != nil || standing.Disabled {
		problem.Abort(c, problem.Unauthorized, "not authenticated")
		return repository.Standing{}, false
	}
	setPrincipal(c, Principal{Kind: PrincipalUser, ID: sess.UserID, Session: true})
	c.Set(contextKeyAdmin, standing.Admin)
	return standing, true
}

func OptionalAuth(sessions auth.SessionStore, users *repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		sess, ok, err := loadSession(c, sessions)
		if err != nil {
			// The store logs the outage once; the caller continues as anonymous.
			slog.Debug("session store unavailable, continuing anonymously", "err", err)
		}
		if ok && sess.UserID != uuid.Nil {
			standing, err := users.Standing(sess.UserID)
			switch {
			case err == nil && !standing.Disabled:
				setPrincipal(c, Principal{Kind: PrincipalUser, ID: sess.UserID, Session: true})
				c.Set(contextKeyAdmin, standing.Admin)
			case err != nil && !errors.Is(err, repository.ErrNotFound):
				slog.Error("user lookup failed, continuing anonymously", "error", err)
			}
		}
		c.Next()
	}
}

// TokenStore is the part of the token repository that bearer authentication
// needs. GetActiveByHash leaves out the tokens of disabled users and suspended
// service accounts.
type TokenStore interface {
	GetActiveByHash(hash string) (*models.APIToken, error)
	TouchLastUsed(id uuid.UUID, now time.Time) error
}

// RegistryAuth authenticates the /registry/v1 routes. A token that is sent
// but not accepted answers 401, never 404: the CLI moves on to the next index
// on 404, so an expired token would resolve a private name from a public
// registry. For the same reason a private instance answers 401 to a request
// without a token.
func RegistryAuth(tokens TokenStore, maxLifetime time.Duration, mode config.Mode, realm string, now func() time.Time) gin.HandlerFunc {
	requireToken := RequireToken(tokens, maxLifetime, realm, apitoken.ScopeAddonsRead, now)
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" && mode != config.ModePrivate {
			return
		}
		requireToken(c)
	}
}

// OptionalToken is RequireToken for a route that also takes another proof:
// a request without an Authorization header goes on without a principal.
func OptionalToken(tokens TokenStore, maxLifetime time.Duration, realm, scope string, now func() time.Time) gin.HandlerFunc {
	requireToken := RequireToken(tokens, maxLifetime, realm, scope, now)
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			return
		}
		requireToken(c)
	}
}

// RequireToken accepts a request only with a bearer token that has scope and
// a lifetime of at most maxLifetime.
func RequireToken(tokens TokenStore, maxLifetime time.Duration, realm, scope string, now func() time.Time) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			AbortUnauthorized(c, realm, "", "this registry needs a token")
			return
		}
		principal, err := bearerToken(header, tokens, maxLifetime, now())
		switch {
		case errors.Is(err, errInvalidToken):
			AbortUnauthorized(c, realm, "invalid_token", "the token is unknown, expired or revoked")
		case err != nil:
			slog.Error("token lookup failed", "err", err)
			c.Header("Retry-After", "5")
			problem.Abort(c, problem.Unavailable, "the token cannot be checked right now")
		case !principal.Allows(scope):
			c.Header("WWW-Authenticate", fmt.Sprintf("Bearer realm=%q, error=%q, scope=%q", realm, problem.InsufficientScope, scope))
			problem.Abort(c, problem.InsufficientScope, "the token lacks the scope "+scope)
		default:
			setPrincipal(c, principal)
		}
	}
}

// AbortUnauthorized answers 401 with a bearer challenge for realm.
func AbortUnauthorized(c *gin.Context, realm, bearerError, detail string) {
	challenge := fmt.Sprintf("Bearer realm=%q", realm)
	if bearerError != "" {
		challenge += fmt.Sprintf(", error=%q", bearerError)
	}
	c.Header("WWW-Authenticate", challenge)
	problem.Abort(c, problem.Unauthorized, detail)
}

var errInvalidToken = errors.New("invalid token")

// bearerToken returns errInvalidToken for a header that carries no valid,
// unexpired token, and any other error when the lookup itself failed. A token
// that lives longer than maxLifetime, issued before the maximum was lowered or
// without any expiry, is not valid either.
func bearerToken(header string, tokens TokenStore, maxLifetime time.Duration, now time.Time) (Principal, error) {
	const prefix = "Bearer "
	if tokens == nil || !strings.HasPrefix(header, prefix) {
		return Principal{}, errInvalidToken
	}
	plain := strings.TrimSpace(header[len(prefix):])
	if plain == "" {
		return Principal{}, errInvalidToken
	}
	tok, err := tokens.GetActiveByHash(apitoken.Hash(plain))
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, errInvalidToken
	}
	if err != nil {
		return Principal{}, err
	}
	if tok == nil || tok.ExpiresAt == nil || apitoken.Expired(tok.ExpiresAt, now) || tok.ExpiresAt.Sub(tok.CreatedAt) > maxLifetime {
		return Principal{}, errInvalidToken
	}
	p := Principal{TokenID: tok.ID, Scopes: tok.Scopes}
	switch {
	case tok.UserID != nil:
		p.Kind, p.ID = PrincipalUser, *tok.UserID
	case tok.ServiceAccountID != nil:
		p.Kind, p.ID = PrincipalServiceAccount, *tok.ServiceAccountID
	default:
		return Principal{}, errInvalidToken
	}
	_ = tokens.TouchLastUsed(tok.ID, now)
	return p, nil
}

// CurrentUserID is ok only when the request acts for a user.
func CurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	p, ok := CurrentPrincipal(c)
	if !ok || p.Kind != PrincipalUser {
		return uuid.Nil, false
	}
	return p.ID, true
}

// loadSession returns an error only when the store cannot be reached; a
// missing, unknown or expired session is not ok and no error.
func loadSession(c *gin.Context, sessions auth.SessionStore) (auth.Session, bool, error) {
	cookie, err := c.Cookie(auth.SessionCookieName)
	if err != nil || cookie == "" {
		return auth.Session{}, false, nil
	}
	sess, err := sessions.Get(cookie)
	if errors.Is(err, auth.ErrStoreUnavailable) {
		return auth.Session{}, false, err
	}
	if err != nil {
		return auth.Session{}, false, nil
	}
	return sess, true, nil
}

// abortStoreUnavailable answers 503 so a client can tell a Redis outage from
// a logged out session and retry instead of sending the user to log in.
func abortStoreUnavailable(c *gin.Context) {
	problem.Abort(c, problem.Unavailable, "session store unavailable")
}
