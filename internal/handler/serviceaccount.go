package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
	"gorm.io/gorm"
)

type ServiceAccountHandler struct {
	accounts *repository.ServiceAccountRepository
	groups   *repository.GroupRepository
	tokens   *repository.APITokenRepository
	issuer   *tokenissuer.Issuer
}

func NewServiceAccountHandler(accounts *repository.ServiceAccountRepository, groups *repository.GroupRepository, tokens *repository.APITokenRepository, issuer *tokenissuer.Issuer) *ServiceAccountHandler {
	return &ServiceAccountHandler{accounts: accounts, groups: groups, tokens: tokens, issuer: issuer}
}

type createServiceAccountRequest struct {
	Name string `json:"name" binding:"required"`
}

func (h *ServiceAccountHandler) Create(c *gin.Context) {
	var req createServiceAccountRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	account := &models.ServiceAccount{Name: req.Name}
	if err := h.accounts.Create(account); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			c.Error(problem.New(problem.Conflict, "a service account of this name exists"))
			return
		}
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusCreated, account)
}

func (h *ServiceAccountHandler) ListAll(c *gin.Context) {
	summaries, err := h.accounts.ListSummaries()
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, summaries)
}

func (h *ServiceAccountHandler) Get(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	summary, err := h.accounts.GetSummary(id)
	if err := lookup(err, "service account not found"); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (h *ServiceAccountHandler) ListOfGroup(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	accounts, err := h.accounts.ListByGroup(groupID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, accounts)
}

type addServiceAccountRequest struct {
	ServiceAccountID uuid.UUID `json:"service_account_id" binding:"required"`
}

func (h *ServiceAccountHandler) AddToGroup(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	var req addServiceAccountRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if _, err := h.accounts.GetByID(req.ServiceAccountID); err != nil {
		c.Error(lookup(err, "service account not found"))
		return
	}
	if err := h.groups.EnsureServiceAccount(groupID, req.ServiceAccountID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ServiceAccountHandler) RemoveFromGroup(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	accountID, err := pathID(c, "service_account_id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := h.groups.RemoveServiceAccount(groupID, accountID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ServiceAccountHandler) Delete(c *gin.Context) {
	id, err := h.account(c)
	if err != nil {
		c.Error(err)
		return
	}
	if err := h.accounts.Delete(id); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

// Suspend refuses every token of the account at once, including the workload
// identity tokens of running CI jobs, and the exchange for new ones.
func (h *ServiceAccountHandler) Suspend(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := lookup(h.accounts.Suspend(id, time.Now()), "service account not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ServiceAccountHandler) Resume(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := lookup(h.accounts.Resume(id), "service account not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ServiceAccountHandler) CreateToken(c *gin.Context) {
	id, err := h.account(c)
	if err != nil {
		c.Error(err)
		return
	}
	issueToken(c, h.issuer, tokenissuer.ServiceAccount(id))
}

func (h *ServiceAccountHandler) ListTokens(c *gin.Context) {
	id, err := h.account(c)
	if err != nil {
		c.Error(err)
		return
	}
	tokens, err := h.tokens.ListByServiceAccount(id)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, tokens)
}

func (h *ServiceAccountHandler) DeleteToken(c *gin.Context) {
	id, err := h.account(c)
	if err != nil {
		c.Error(err)
		return
	}
	tokenID, err := pathID(c, "token_id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := lookup(h.tokens.DeleteOfServiceAccount(tokenID, id), "token not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *ServiceAccountHandler) account(c *gin.Context) (uuid.UUID, error) {
	return pathServiceAccount(c, h.accounts)
}

// pathServiceAccount returns the id of the path once it names a service
// account.
func pathServiceAccount(c *gin.Context, accounts *repository.ServiceAccountRepository) (uuid.UUID, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return uuid.Nil, err
	}
	_, err = accounts.GetByID(id)
	return id, lookup(err, "service account not found")
}
