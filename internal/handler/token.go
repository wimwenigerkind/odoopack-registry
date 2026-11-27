package handler

import (
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type TokenHandler struct {
	tokens *repository.ApiTokenRepository
}

func NewTokenHandler(tokens *repository.ApiTokenRepository) *TokenHandler {
	return &TokenHandler{tokens: tokens}
}

// createTokenRequest takes a lifetime in whole days; absent means
// apitoken.DefaultLifetimeDays. A token always expires, so that a forgotten
// one does not stay valid for good.
type createTokenRequest struct {
	Name          string   `json:"name" binding:"required"`
	Scopes        []string `json:"scopes" binding:"required,min=1,dive,oneof=addons:read addons:sync"`
	ExpiresInDays int      `json:"expires_in_days" binding:"omitempty,min=1,max=365"`
}

// createTokenResponse is the only response that carries the plain token.
type createTokenResponse struct {
	models.ApiToken
	Token string `json:"token"`
}

func newApiToken(userID uuid.UUID, req createTokenRequest, plain string, now time.Time) models.ApiToken {
	prefix, lastFour := apitoken.DisplayParts(plain)
	days := req.ExpiresInDays
	if days == 0 {
		days = apitoken.DefaultLifetimeDays
	}
	expiresAt := now.AddDate(0, 0, days)
	scopes := slices.Clone(req.Scopes)
	slices.Sort(scopes)
	return models.ApiToken{
		UserID:    userID,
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
	var req createTokenRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}

	plain, err := apitoken.Generate(apitoken.PersonalPrefix)
	if err != nil {
		c.Error(internal(err))
		return
	}

	tok := newApiToken(userID, req, plain, time.Now())
	if err := h.tokens.Create(&tok); err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusCreated, createTokenResponse{ApiToken: tok, Token: plain})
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
	if err := lookup(h.tokens.Delete(id, userID), "token not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}
