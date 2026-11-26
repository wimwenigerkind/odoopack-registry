package middleware

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

const (
	contextKeyPrincipal = "auth.principal"
	contextKeySession   = "auth.session"
)

type PrincipalKind string

const PrincipalUser PrincipalKind = "user"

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

func RequireAdmin(sessions auth.SessionStore, users *repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		sess, ok, err := loadSession(c, sessions)
		if err != nil {
			abortStoreUnavailable(c)
			return
		}
		if !ok || sess.UserID == uuid.Nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
			return
		}
		user, err := users.GetByID(sess.UserID)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			slog.Error("admin lookup failed", "error", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
		if user == nil || !user.IsAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "admin required"})
			return
		}
		setPrincipal(c, Principal{Kind: PrincipalUser, ID: sess.UserID, Session: true})
		c.Set(contextKeySession, sess)
		c.Next()
	}
}

func RequireAuth(sessions auth.SessionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		sess, ok, err := loadSession(c, sessions)
		if err != nil {
			abortStoreUnavailable(c)
			return
		}
		if !ok || sess.UserID == uuid.Nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
			return
		}
		setPrincipal(c, Principal{Kind: PrincipalUser, ID: sess.UserID, Session: true})
		c.Set(contextKeySession, sess)
		c.Next()
	}
}

func OptionalAuth(sessions auth.SessionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		sess, ok, err := loadSession(c, sessions)
		if err != nil {
			// The store logs the outage once; the caller continues as anonymous.
			slog.Debug("session store unavailable, continuing anonymously", "err", err)
		}
		if ok && sess.UserID != uuid.Nil {
			setPrincipal(c, Principal{Kind: PrincipalUser, ID: sess.UserID, Session: true})
			c.Set(contextKeySession, sess)
		}
		c.Next()
	}
}

// TokenStore is the part of the token repository that bearer authentication needs.
type TokenStore interface {
	GetByHash(hash string) (*models.ApiToken, error)
	TouchLastUsed(id uuid.UUID, now time.Time) error
}

// RegistryAuth authenticates the /registry/v1 routes. A token that is sent
// but not accepted answers 401, never 404: the CLI moves on to the next index
// on 404, so an expired token would resolve a private name from a public
// registry. For the same reason a private instance answers 401 to a request
// without a token.
func RegistryAuth(tokens TokenStore, mode, realm string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			if mode == "private" {
				abortUnauthorized(c, realm, "", "this registry needs a token")
				return
			}
			c.Next()
			return
		}
		principal, err := bearerToken(header, tokens, time.Now())
		switch {
		case errors.Is(err, errInvalidToken):
			abortUnauthorized(c, realm, "invalid_token", "the token is unknown, expired or revoked")
		case err != nil:
			slog.Error("token lookup failed", "err", err)
			c.Header("Retry-After", "5")
			problem.Abort(c, http.StatusServiceUnavailable, problem.Unavailable, "the token cannot be checked right now")
		case !principal.Allows(apitoken.ScopeAddonsRead):
			c.Header("WWW-Authenticate", fmt.Sprintf("Bearer realm=%q, error=%q, scope=%q", realm, problem.InsufficientScope, apitoken.ScopeAddonsRead))
			problem.Abort(c, http.StatusForbidden, problem.InsufficientScope, "the token lacks the scope "+apitoken.ScopeAddonsRead)
		default:
			setPrincipal(c, principal)
			c.Next()
		}
	}
}

func abortUnauthorized(c *gin.Context, realm, bearerError, detail string) {
	challenge := fmt.Sprintf("Bearer realm=%q", realm)
	if bearerError != "" {
		challenge += fmt.Sprintf(", error=%q", bearerError)
	}
	c.Header("WWW-Authenticate", challenge)
	problem.Abort(c, http.StatusUnauthorized, problem.Unauthorized, detail)
}

var errInvalidToken = errors.New("invalid token")

// bearerToken returns errInvalidToken for a header that carries no valid,
// unexpired token, and any other error when the lookup itself failed.
func bearerToken(header string, tokens TokenStore, now time.Time) (Principal, error) {
	const prefix = "Bearer "
	if tokens == nil || !strings.HasPrefix(header, prefix) {
		return Principal{}, errInvalidToken
	}
	plain := strings.TrimSpace(header[len(prefix):])
	if plain == "" {
		return Principal{}, errInvalidToken
	}
	tok, err := tokens.GetByHash(apitoken.Hash(plain))
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, errInvalidToken
	}
	if err != nil {
		return Principal{}, err
	}
	if tok == nil || apitoken.Expired(tok.ExpiresAt, now) {
		return Principal{}, errInvalidToken
	}
	_ = tokens.TouchLastUsed(tok.ID, now)
	return Principal{Kind: PrincipalUser, ID: tok.UserID, TokenID: tok.ID, Scopes: tok.Scopes}, nil
}

func BearerPrincipal(c *gin.Context, tokens TokenStore, now time.Time) (Principal, bool) {
	p, err := bearerToken(c.GetHeader("Authorization"), tokens, now)
	return p, err == nil
}

// CurrentUserID is ok only when the request acts for a user.
func CurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	p, ok := CurrentPrincipal(c)
	if !ok || p.Kind != PrincipalUser {
		return uuid.Nil, false
	}
	return p.ID, true
}

func CurrentSession(c *gin.Context) (auth.Session, bool) {
	raw, ok := c.Get(contextKeySession)
	if !ok {
		return auth.Session{}, false
	}
	sess, ok := raw.(auth.Session)
	return sess, ok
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
	c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "session store unavailable"})
}
