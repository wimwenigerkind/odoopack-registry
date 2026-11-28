package handler

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type TokenHandler struct {
	tokens *repository.APITokenRepository
}

func NewTokenHandler(tokens *repository.APITokenRepository) *TokenHandler {
	return &TokenHandler{tokens: tokens}
}

// createTokenRequest takes a lifetime in whole days; absent means
// apitoken.DefaultLifetimeDays. A token always expires, so that a forgotten
// one does not stay valid for good.
type createTokenRequest struct {
	Name          string   `json:"name" binding:"required"`
	Scopes        []string `json:"scopes" binding:"required,min=1"`
	ExpiresInDays int      `json:"expires_in_days" binding:"omitempty,min=1"`
}

// check covers what a binding tag cannot take from apitoken.
func (r createTokenRequest) check() error {
	var fields []problem.FieldError
	for i, scope := range r.Scopes {
		if !slices.Contains(apitoken.Scopes, scope) {
			fields = append(fields, problem.FieldError{Field: fmt.Sprintf("scopes[%d]", i), Code: problem.FieldNotAllowed, Message: "is not an allowed value"})
		}
	}
	if r.ExpiresInDays > apitoken.MaxLifetimeDays {
		fields = append(fields, problem.FieldError{Field: "expires_in_days", Code: problem.FieldTooLarge, Message: fmt.Sprintf("must be at most %d", apitoken.MaxLifetimeDays)})
	}
	if len(fields) > 0 {
		return &problem.Error{Code: problem.ValidationFailed, Detail: "the request has invalid fields", Errors: fields}
	}
	return nil
}

// createTokenResponse is the only response that carries the plain token.
type createTokenResponse struct {
	models.APIToken
	Token string `json:"token"`
}

// newAPIToken leaves the owner to the caller.
func newAPIToken(req createTokenRequest, plain string, now time.Time) models.APIToken {
	prefix, lastFour := apitoken.DisplayParts(plain)
	days := req.ExpiresInDays
	if days == 0 {
		days = apitoken.DefaultLifetimeDays
	}
	expiresAt := now.AddDate(0, 0, days)
	scopes := slices.Clone(req.Scopes)
	slices.Sort(scopes)
	return models.APIToken{
		Name:      req.Name,
		TokenHash: apitoken.Hash(plain),
		Prefix:    prefix,
		LastFour:  lastFour,
		Scopes:    slices.Compact(scopes),
		ExpiresAt: &expiresAt,
	}
}

func (h *TokenHandler) Create(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	issueToken(c, h.tokens, apitoken.PersonalPrefix, func(tok *models.APIToken) { tok.UserID = &userID })
}

// issueToken answers with the plain token, the only time it is shown.
func issueToken(c *gin.Context, tokens *repository.APITokenRepository, prefix string, setOwner func(*models.APIToken)) {
	var req createTokenRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if err := req.check(); err != nil {
		c.Error(err)
		return
	}
	plain, err := apitoken.Generate(prefix)
	if err != nil {
		c.Error(internal(err))
		return
	}
	tok := newAPIToken(req, plain, time.Now())
	setOwner(&tok)
	if err := tokens.Create(&tok); err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusCreated, createTokenResponse{APIToken: tok, Token: plain})
}

func (h *TokenHandler) List(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	tokens, err := h.tokens.ListByUser(userID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, tokens)
}

func (h *TokenHandler) Delete(c *gin.Context) {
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
	if err := lookup(h.tokens.DeleteOfUser(id, userID), "token not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}
