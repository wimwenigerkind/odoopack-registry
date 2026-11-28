package handler

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
)

type TokenHandler struct {
	tokens *repository.APITokenRepository
	issuer *tokenissuer.Issuer
}

func NewTokenHandler(tokens *repository.APITokenRepository) *TokenHandler {
	return &TokenHandler{tokens: tokens, issuer: tokenissuer.New(tokens, time.Now)}
}

// createTokenRequest leaves the lifetime rules to tokenissuer.Request.
type createTokenRequest struct {
	Name          string   `json:"name" binding:"required"`
	Scopes        []string `json:"scopes" binding:"required,min=1"`
	ExpiresInDays int      `json:"expires_in_days" binding:"omitempty,min=1"`
}

// createTokenResponse is the only response that carries the plain token.
type createTokenResponse struct {
	models.APIToken
	Token string `json:"token"`
}

func (h *TokenHandler) Create(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	issueToken(c, h.issuer, tokenissuer.User(userID))
}

// issueToken answers with the plain token, the only time it is shown.
func issueToken(c *gin.Context, issuer *tokenissuer.Issuer, owner tokenissuer.Owner) {
	var req createTokenRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	plain, tok, err := issuer.Issue(tokenissuer.Request{Owner: owner, Name: req.Name, Scopes: req.Scopes, Lifetime: tokenissuer.Days(req.ExpiresInDays)})
	var invalid *tokenissuer.InvalidError
	if errors.As(err, &invalid) {
		c.Error(invalidTokenRequest(invalid))
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusCreated, createTokenResponse{APIToken: tok, Token: plain})
}

func invalidTokenRequest(invalid *tokenissuer.InvalidError) error {
	var fields []problem.FieldError
	for _, i := range invalid.Scopes {
		fields = append(fields, problem.FieldError{Field: fmt.Sprintf("scopes[%d]", i), Code: problem.FieldNotAllowed, Message: "is not an allowed value"})
	}
	if invalid.LifetimeTooLong {
		fields = append(fields, problem.FieldError{Field: "expires_in_days", Code: problem.FieldTooLarge, Message: fmt.Sprintf("must be at most %d", apitoken.MaxLifetimeDays)})
	}
	return &problem.Error{Code: problem.ValidationFailed, Detail: "the request has invalid fields", Errors: fields}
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
