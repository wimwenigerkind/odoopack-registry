package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
	"github.com/wimwenigerkind/odoopack-registry/internal/workload"
)

//nolint:gosec // OAuth URNs, no credentials
const (
	tokenExchangeGrantType = "urn:ietf:params:oauth:grant-type:token-exchange"
	jwtTokenType           = "urn:ietf:params:oauth:token-type:jwt"
	accessTokenType        = "urn:ietf:params:oauth:token-type:access_token"
)

const (
	workloadTokenLifetime  = 15 * time.Minute
	workloadTokenRetention = 24 * time.Hour
)

// WorkloadIdentityHandler lets a CI job exchange its OIDC token for a short
// lived token of a service account on /oauth, and admins manage the bindings
// that allow it on /api/v1.
type WorkloadIdentityHandler struct {
	accounts *repository.ServiceAccountRepository
	bindings *repository.WorkloadIdentityBindingRepository
	tokens   *repository.APITokenRepository
	verifier *workload.Verifier
	issuer   *tokenissuer.Issuer
	now      func() time.Time
}

// NewWorkloadIdentityHandler takes a nil verifier as workload identity off.
func NewWorkloadIdentityHandler(accounts *repository.ServiceAccountRepository, bindings *repository.WorkloadIdentityBindingRepository, tokens *repository.APITokenRepository, issuer *tokenissuer.Issuer, verifier *workload.Verifier, now func() time.Time) *WorkloadIdentityHandler {
	return &WorkloadIdentityHandler{accounts: accounts, bindings: bindings, tokens: tokens, verifier: verifier, issuer: issuer, now: now}
}

func (h *WorkloadIdentityHandler) ListProviders(c *gin.Context) {
	c.JSON(http.StatusOK, h.verifier.Providers())
}

func (h *WorkloadIdentityHandler) ListBindings(c *gin.Context) {
	id, err := pathServiceAccount(c, h.accounts)
	if err != nil {
		c.Error(err)
		return
	}
	bindings, err := h.bindings.ListByServiceAccount(id)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, bindings)
}

type createBindingRequest struct {
	Provider string `json:"provider" binding:"required"`
	Subject  string `json:"subject" binding:"required"`
}

func (h *WorkloadIdentityHandler) CreateBinding(c *gin.Context) {
	id, err := pathServiceAccount(c, h.accounts)
	if err != nil {
		c.Error(err)
		return
	}
	var req createBindingRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	var fields []problem.FieldError
	if !h.verifier.Has(req.Provider) {
		fields = append(fields, problem.FieldError{Field: "provider", Code: problem.FieldNotAllowed, Message: "is not a configured provider"})
	}
	if !workload.ValidSubject(req.Subject) {
		fields = append(fields, problem.FieldError{Field: "subject", Code: problem.FieldInvalidFormat, Message: "must be exact or a prefix ending in : or / followed by *"})
	}
	if len(fields) > 0 {
		c.Error(&problem.Error{Code: problem.ValidationFailed, Detail: "the request has invalid fields", Errors: fields})
		return
	}
	binding := &models.WorkloadIdentityBinding{ServiceAccountID: id, Provider: req.Provider, Subject: req.Subject}
	err = h.bindings.Create(binding)
	if errors.Is(err, repository.ErrConflict) {
		c.Error(problem.New(problem.Conflict, "the service account has this binding already"))
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusCreated, binding)
}

func (h *WorkloadIdentityHandler) DeleteBinding(c *gin.Context) {
	id, err := pathServiceAccount(c, h.accounts)
	if err != nil {
		c.Error(err)
		return
	}
	bindingID, err := pathID(c, "binding_id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := lookup(h.bindings.DeleteOfServiceAccount(bindingID, id), "binding not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

type tokenExchangeResponse struct {
	AccessToken     string `json:"access_token"`
	IssuedTokenType string `json:"issued_token_type"`
	TokenType       string `json:"token_type"`
	ExpiresIn       int    `json:"expires_in"`
	Scope           string `json:"scope"`
}

// exchange answers the token exchange grant of RFC 8693. Every refusal looks
// the same to the client, so that it learns nothing about which service
// accounts, providers or bindings exist; the log tells the admin why.
func (h *WorkloadIdentityHandler) exchange(c *gin.Context) {
	provider, account := c.PostForm("workload_identity_provider"), c.PostForm("service_account")
	refuse := func(reason string, args ...any) {
		slog.Info("token exchange refused", append([]any{"reason", reason, "provider", provider, "service_account", account}, args...)...)
		oauthError(c, "invalid_request", "the token exchange was refused")
	}
	if h.verifier == nil {
		refuse("workload identity is off")
		return
	}
	raw := c.PostForm("subject_token")
	if c.PostForm("subject_token_type") != jwtTokenType || raw == "" || provider == "" || account == "" {
		refuse("a parameter is missing or subject_token_type is not jwt")
		return
	}
	now := h.now()
	if err := h.tokens.DeleteExpiredWorkload(now.Add(-workloadTokenRetention)); err != nil {
		c.Error(internal(err))
		return
	}
	idToken, err := h.verifier.Verify(c.Request.Context(), provider, raw, now)
	if err != nil {
		refuse("the token did not verify", "error", err)
		return
	}
	sa, err := h.accounts.GetByName(account)
	if errors.Is(err, repository.ErrNotFound) {
		refuse("unknown service account")
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	if sa.SuspendedAt != nil {
		refuse("the service account is suspended")
		return
	}
	bindings, err := h.bindings.ListByProvider(sa.ID, provider)
	if err != nil {
		c.Error(internal(err))
		return
	}
	var matched *models.WorkloadIdentityBinding
	for i := range bindings {
		if workload.MatchSubject(bindings[i].Subject, idToken.Subject) {
			matched = &bindings[i]
			break
		}
	}
	if matched == nil {
		slog.Warn("token exchange refused", "reason", "no binding matches", "provider", provider, "service_account", account,
			"iss", idToken.Issuer, "sub", idToken.Subject, "aud", idToken.Audience)
		oauthError(c, "invalid_request", "the token exchange was refused")
		return
	}
	if err := h.bindings.TouchLastUsed(matched.ID, now); err != nil {
		c.Error(internal(err))
		return
	}
	plain, tok, err := h.issuer.Issue(tokenissuer.Request{
		Owner:    tokenissuer.Workload(sa.ID),
		Name:     "workload identity: " + provider,
		Scopes:   []string{apitoken.ScopeAddonsRead},
		Lifetime: workloadTokenLifetime,
	})
	if err != nil {
		c.Error(internal(err))
		return
	}
	slog.Info("token exchanged", "provider", provider, "service_account", account, "sub", idToken.Subject, "binding", matched.ID)
	c.JSON(http.StatusOK, tokenExchangeResponse{
		AccessToken:     plain,
		IssuedTokenType: accessTokenType,
		TokenType:       "Bearer",
		ExpiresIn:       int(tok.ExpiresAt.Sub(now).Seconds()),
		Scope:           strings.Join(tok.Scopes, " "),
	})
}
