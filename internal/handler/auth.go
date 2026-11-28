package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

const (
	stateCookieName   = "oauth_state"
	loginTTL          = 10 * time.Minute
	sessionCookiePath = "/"
	sessionTTL        = 30 * 24 * time.Hour
)

var (
	errRegistrationDisabled = errors.New("registration disabled")
	errEmailNotVerified     = errors.New("email not verified")
	errUserDisabled         = errors.New("user disabled")
)

type AuthHandler struct {
	registry     *auth.Registry
	stateStore   auth.StateStore
	sessions     auth.SessionStore
	users        *repository.UserRepository
	groups       *repository.GroupRepository
	integrations *repository.IntegrationRepository
	cookieSecure bool
}

func NewAuthHandler(reg *auth.Registry, store auth.StateStore, sessions auth.SessionStore, users *repository.UserRepository, groups *repository.GroupRepository, integrations *repository.IntegrationRepository, cookieSecure bool) *AuthHandler {
	return &AuthHandler{
		registry:     reg,
		stateStore:   store,
		sessions:     sessions,
		users:        users,
		groups:       groups,
		integrations: integrations,
		cookieSecure: cookieSecure,
	}
}

func statePathFor(provider string) string {
	return "/auth/" + provider
}

func (h *AuthHandler) writeCookie(c *gin.Context, name, value, path string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, value, maxAge, path, "", h.cookieSecure, true)
}

// storeError is 503 when the session or state store cannot be reached; the
// store has already logged the outage, so it is not logged per request.
func storeError(op string, err error) error {
	if errors.Is(err, auth.ErrStoreUnavailable) {
		return problem.New(problem.Unavailable, "session store unavailable")
	}
	return internal(fmt.Errorf("%s: %w", op, err))
}

func (h *AuthHandler) Link(c *gin.Context) {
	returnTo := sanitizeReturnTo(c.Query("return_to"))
	problem.SetRedirect(c, linkReturnTo(auth.FlowState{ReturnTo: returnTo}))
	userID, err := currentUser(c)
	if err != nil {
		problem.SetRedirect(c, loginPage(returnTo))
		c.Error(err)
		return
	}
	providerName := c.Param("provider")
	provider, err := h.registry.GetLogin(providerName)
	if err != nil {
		c.Error(problem.New(problem.NotFound, "unknown provider"))
		return
	}

	state := auth.NewState()
	nonce := auth.NewState()
	verifier := auth.NewVerifier()

	if err := h.stateStore.Save(state, auth.FlowState{
		Provider: provider.Name(),
		Kind:     auth.FlowLink,
		Nonce:    nonce,
		Verifier: verifier,
		ReturnTo: returnTo,
		UserID:   userID.String(),
	}, loginTTL); err != nil {
		c.Error(storeError("save state", err))
		return
	}

	h.writeCookie(c, stateCookieName, state, statePathFor(provider.Name()), int(loginTTL.Seconds()))
	c.Redirect(http.StatusFound, provider.LoginAuthURL(state, nonce, verifier))
}

func (h *AuthHandler) Login(c *gin.Context) {
	returnTo := sanitizeReturnTo(c.Query("return_to"))
	problem.SetRedirect(c, loginPage(returnTo))
	providerName := c.Param("provider")
	provider, err := h.registry.GetLogin(providerName)
	if err != nil {
		c.Error(problem.New(problem.NotFound, "unknown provider"))
		return
	}

	state := auth.NewState()
	nonce := auth.NewState()
	verifier := auth.NewVerifier()

	if err := h.stateStore.Save(state, auth.FlowState{
		Provider: provider.Name(),
		Nonce:    nonce,
		Verifier: verifier,
		ReturnTo: returnTo,
	}, loginTTL); err != nil {
		c.Error(storeError("save state", err))
		return
	}

	h.writeCookie(c, stateCookieName, state, statePathFor(provider.Name()), int(loginTTL.Seconds()))
	c.Redirect(http.StatusFound, provider.LoginAuthURL(state, nonce, verifier))
}

func (h *AuthHandler) Callback(c *gin.Context) {
	providerName := c.Param("provider")
	statePath := statePathFor(providerName)

	cookieState, err := c.Cookie(stateCookieName)
	if err != nil || cookieState == "" {
		c.Error(problem.New(problem.MalformedRequest, "missing state cookie"))
		return
	}
	urlState := c.Query("state")
	if urlState == "" || cookieState != urlState {
		c.Error(problem.New(problem.MalformedRequest, "state mismatch"))
		return
	}
	h.writeCookie(c, stateCookieName, "", statePath, -1)

	if errParam := c.Query("error"); errParam != "" {
		slog.Warn("auth callback: provider error", "provider", providerName, "error", errParam, "description", c.Query("error_description"))
		c.Error(problem.New(problem.Unauthorized, "authentication failed at provider"))
		return
	}

	code := c.Query("code")
	if code == "" {
		c.Error(problem.New(problem.MalformedRequest, "missing code"))
		return
	}

	fs, err := h.stateStore.Take(urlState)
	if errors.Is(err, auth.ErrStoreUnavailable) {
		c.Error(storeError("take state", err))
		return
	}
	if err != nil {
		c.Error(problem.New(problem.MalformedRequest, "invalid or expired state"))
		return
	}
	switch fs.Kind {
	case auth.FlowLink:
		problem.SetRedirect(c, linkReturnTo(fs))
	case auth.FlowIntegration:
		problem.SetRedirect(c, integrationReturnTo(fs))
	default:
		problem.SetRedirect(c, loginPage(fs.ReturnTo))
	}
	if fs.Provider != providerName {
		c.Error(problem.New(problem.MalformedRequest, "provider mismatch"))
		return
	}

	if fs.Kind == auth.FlowIntegration {
		h.completeIntegration(c, providerName, code, fs)
		return
	}
	if fs.Kind == auth.FlowLink {
		h.completeLink(c, providerName, code, fs)
		return
	}

	provider, err := h.registry.GetLogin(providerName)
	if err != nil {
		c.Error(problem.New(problem.NotFound, "unknown provider"))
		return
	}

	result, err := provider.ExchangeLogin(c.Request.Context(), code, fs.Verifier, fs.Nonce)
	if err != nil {
		slog.Warn("auth callback: exchange failed", "provider", providerName, "err", err)
		c.Error(problem.New(problem.Unauthorized, "authentication failed"))
		return
	}

	user, err := h.findOrCreateUser(provider, result.Subject, result.Email, result.EmailVerified)
	if err != nil {
		switch {
		case errors.Is(err, errRegistrationDisabled):
			c.Error(problem.New(problem.Forbidden, "registration via this provider is disabled"))
		case errors.Is(err, errEmailNotVerified):
			c.Error(problem.New(problem.Forbidden, "email not verified by provider"))
		case errors.Is(err, errUserDisabled):
			slog.Info("auth callback: disabled user refused", "provider", providerName, "user", user.ID)
			c.Error(problem.New(problem.Forbidden, "this account is disabled"))
		default:
			c.Error(internal(fmt.Errorf("find or create user: %w", err)))
		}
		return
	}

	h.syncGroups(provider, user, result.Groups)

	if oldCookie, err := c.Cookie(auth.SessionCookieName); err == nil && oldCookie != "" {
		_ = h.sessions.Delete(oldCookie)
	}

	sess, err := h.sessions.Create(user.ID, sessionTTL, c.GetHeader("User-Agent"), c.ClientIP())
	if err != nil {
		c.Error(storeError("create session", err))
		return
	}
	h.writeCookie(c, auth.SessionCookieName, sess.ID, sessionCookiePath, int(sessionTTL.Seconds()))

	returnTo := fs.ReturnTo
	if returnTo == "" {
		returnTo = "/"
	}
	c.Redirect(http.StatusFound, returnTo)
}

// FIXME: username already exists
func deriveUsername(email string) string {
	at := strings.Index(email, "@")
	if at <= 0 {
		return ""
	}
	return email[:at]
}

func sanitizeReturnTo(p string) string {
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	if strings.HasPrefix(p, "//") {
		return ""
	}
	if strings.Contains(p, "\\") || strings.Contains(p, "\n") || strings.Contains(p, "\r") {
		return ""
	}
	return p
}

func (h *AuthHandler) findOrCreateUser(provider auth.LoginProvider, subject, email string, emailVerified bool) (*models.User, error) {
	user, err := h.users.GetByIdentity(provider.Name(), subject)
	if err == nil && user.DisabledAt != nil {
		return user, errUserDisabled
	}
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	if !provider.AllowRegister() {
		return nil, errRegistrationDisabled
	}
	if email == "" || !emailVerified {
		return nil, errEmailNotVerified
	}

	newUser := &models.User{
		Email:    email,
		Username: deriveUsername(email),
	}
	newIdentity := &models.Identity{
		Subject:  subject,
		Provider: provider.Name(),
	}
	if err := h.users.CreateWithIdentity(newUser, newIdentity); err != nil {
		if u, lookupErr := h.users.GetByIdentity(provider.Name(), subject); lookupErr == nil {
			return u, nil
		}
		return nil, err
	}
	return newUser, nil
}

func (h *AuthHandler) syncGroups(provider auth.LoginProvider, user *models.User, claimGroups []string) {
	mapper, ok := provider.(auth.GroupMapper)
	if !ok {
		return
	}
	teamMap := mapper.GroupTeamMap()
	adminGroup := mapper.AdminGroup()
	removal := mapper.GroupTeamMapRemoval()
	if len(teamMap) == 0 && adminGroup == "" {
		return
	}

	claimed := make(map[string]bool, len(claimGroups))
	for _, g := range claimGroups {
		claimed[g] = true
	}

	if adminGroup != "" {
		wantAdmin := claimed[adminGroup]
		if (wantAdmin && !user.IsAdmin) || (removal && !wantAdmin && user.IsAdmin) {
			if err := h.users.SetAdmin(user.ID, wantAdmin); err != nil {
				slog.Warn("group sync: set admin failed", "user", user.ID, "err", err)
			}
		}
	}

	desired := map[string]bool{}
	for claim, names := range teamMap {
		if !claimed[claim] {
			continue
		}
		for _, name := range names {
			desired[name] = true
		}
	}

	for name := range desired {
		g, err := h.groups.GetByName(name)
		if err != nil {
			slog.Warn("group sync: target group not found", "group", name, "provider", provider.Name())
			continue
		}
		if err := h.groups.EnsureMember(g.ID, user.ID); err != nil {
			slog.Warn("group sync: add member failed", "group", name, "user", user.ID, "err", err)
		}
	}

	if !removal {
		return
	}
	managed := map[string]bool{}
	for _, names := range teamMap {
		for _, name := range names {
			managed[name] = true
		}
	}
	for name := range managed {
		if desired[name] {
			continue
		}
		g, err := h.groups.GetByName(name)
		if err != nil {
			continue
		}
		if err := h.groups.RemoveMember(g.ID, user.ID); err != nil {
			slog.Warn("group sync: remove member failed", "group", name, "user", user.ID, "err", err)
		}
	}
}

func (h *AuthHandler) completeLink(c *gin.Context, providerName, code string, fs auth.FlowState) {
	provider, err := h.registry.GetLogin(providerName)
	if err != nil {
		c.Error(problem.New(problem.NotFound, "unknown provider"))
		return
	}
	userID, err := uuid.Parse(fs.UserID)
	if err != nil || userID == uuid.Nil {
		c.Error(problem.New(problem.Unauthorized, "missing user in state"))
		return
	}

	standing, err := h.users.Standing(userID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		c.Error(internal(fmt.Errorf("lookup user: %w", err)))
		return
	}
	if err != nil || standing.Disabled {
		c.Error(problem.New(problem.Unauthorized, "not authenticated"))
		return
	}

	result, err := provider.ExchangeLogin(c.Request.Context(), code, fs.Verifier, fs.Nonce)
	if err != nil {
		slog.Warn("link callback: exchange failed", "provider", providerName, "err", err)
		c.Error(problem.New(problem.Unauthorized, "authentication failed"))
		return
	}
	subject := result.Subject

	existing, err := h.users.GetByIdentity(providerName, subject)
	if err == nil && existing != nil {
		if existing.ID == userID {
			c.Redirect(http.StatusFound, linkReturnTo(fs))
			return
		}
		c.Error(problem.New(problem.Conflict, "account already linked to another user"))
		return
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		c.Error(internal(fmt.Errorf("lookup identity: %w", err)))
		return
	}

	identity := &models.Identity{Provider: providerName, Subject: subject}
	if err := h.users.AttachIdentity(userID, identity); err != nil {
		c.Error(internal(fmt.Errorf("attach identity: %w", err)))
		return
	}

	c.Redirect(http.StatusFound, linkReturnTo(fs))
}

// loginPage is the frontend's sign in page, keeping where the visitor wanted to
// go.
func loginPage(returnTo string) string {
	if returnTo == "" {
		return "/login"
	}
	return "/login?return_to=" + url.QueryEscape(returnTo)
}

func integrationReturnTo(fs auth.FlowState) string {
	if fs.ReturnTo == "" {
		return "/profile"
	}
	return fs.ReturnTo
}

func linkReturnTo(fs auth.FlowState) string {
	if fs.ReturnTo == "" {
		return "/profile"
	}
	return fs.ReturnTo
}

func (h *AuthHandler) UnlinkIdentity(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	err = h.users.DeleteIdentity(id, userID)
	if errors.Is(err, repository.ErrLastIdentity) {
		c.Error(problem.New(problem.Conflict, "cannot remove last identity"))
		return
	}
	if err := lookup(err, "identity not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) completeIntegration(c *gin.Context, providerName, code string, fs auth.FlowState) {
	provider, err := h.registry.GetIntegration(providerName)
	if err != nil {
		c.Error(problem.New(problem.NotFound, "unknown integration provider"))
		return
	}
	userID, err := uuid.Parse(fs.UserID)
	if err != nil || userID == uuid.Nil {
		c.Error(problem.New(problem.Unauthorized, "missing user in state"))
		return
	}

	accessToken, refreshToken, expiresAt, err := provider.ExchangeIntegration(c.Request.Context(), code)
	if err != nil {
		slog.Warn("integration callback: exchange failed", "provider", providerName, "err", err)
		c.Error(problem.New(problem.Unauthorized, "integration authorization failed"))
		return
	}

	accountName, accountErr := provider.FetchAccountName(c.Request.Context(), accessToken)
	if accountErr != nil {
		slog.Warn("integration callback: fetch account name", "provider", providerName, "err", accountErr)
	}

	if accountName != "" {
		existing, err := h.integrations.GetByOwnerProviderAccount(userID, providerName, accountName)
		switch {
		case err == nil:
			existing.AccessToken = accessToken
			existing.RefreshToken = refreshToken
			existing.ExpiresAt = expiresAt
			if err := h.integrations.UpdateTokens(existing); err != nil {
				c.Error(internal(fmt.Errorf("update integration: %w", err)))
				return
			}
			c.Redirect(http.StatusFound, integrationReturnTo(fs))
			return
		case errors.Is(err, repository.ErrNotFound):
		default:
			c.Error(internal(fmt.Errorf("lookup integration: %w", err)))
			return
		}
	}

	it := &models.OAuthIntegration{
		Provider:     providerName,
		OwnerID:      userID,
		AccountName:  accountName,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	}
	if err := h.integrations.Create(it); err != nil {
		c.Error(internal(fmt.Errorf("save integration: %w", err)))
		return
	}

	c.Redirect(http.StatusFound, integrationReturnTo(fs))
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	user, err := h.users.GetByID(userID)
	// A session of a deleted user is no login.
	if errors.Is(err, repository.ErrNotFound) {
		c.Error(problem.New(problem.Unauthorized, "not authenticated"))
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	user.GravatarHash = hashEmailForGravatar(user.Email)
	c.JSON(http.StatusOK, user)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	if cookie, err := c.Cookie(auth.SessionCookieName); err == nil && cookie != "" {
		_ = h.sessions.Delete(cookie)
	}
	h.writeCookie(c, auth.SessionCookieName, "", sessionCookiePath, -1)
	c.JSON(http.StatusOK, gin.H{"status": "logged out"})
}

type providerSummary struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func (h *AuthHandler) ListProviders(c *gin.Context) {
	providers := h.registry.EnabledForLogin()
	out := make([]providerSummary, 0, len(providers))
	for _, p := range providers {
		out = append(out, providerSummary{
			Name: p.Name(),
			Type: string(p.Type()),
		})
	}
	c.JSON(http.StatusOK, gin.H{"providers": out})
}
