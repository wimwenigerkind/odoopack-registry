package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type IntegrationHandler struct {
	registry     *auth.Registry
	stateStore   auth.StateStore
	integrations *repository.IntegrationRepository
	cookieSecure bool
}

func NewIntegrationHandler(reg *auth.Registry, stateStore auth.StateStore, integrations *repository.IntegrationRepository, cookieSecure bool) *IntegrationHandler {
	return &IntegrationHandler{
		registry:     reg,
		stateStore:   stateStore,
		integrations: integrations,
		cookieSecure: cookieSecure,
	}
}

type integrationProviderSummary struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func (h *IntegrationHandler) ListProviders(c *gin.Context) {
	providers := h.registry.EnabledForIntegration()
	out := make([]integrationProviderSummary, 0, len(providers))
	for _, p := range providers {
		out = append(out, integrationProviderSummary{Name: p.Name(), Type: string(p.Type())})
	}
	c.JSON(http.StatusOK, gin.H{"providers": out})
}

func (h *IntegrationHandler) Connect(c *gin.Context) {
	returnTo := sanitizeReturnTo(c.Query("return_to"))
	problem.SetRedirect(c, integrationReturnTo(auth.FlowState{ReturnTo: returnTo}))
	userID, err := currentUser(c)
	if err != nil {
		problem.SetRedirect(c, loginPage(returnTo))
		c.Error(err)
		return
	}
	providerName := c.Param("provider")
	provider, err := h.registry.GetIntegration(providerName)
	if err != nil {
		c.Error(problem.New(problem.NotFound, "unknown integration provider"))
		return
	}

	state := auth.NewState()
	if err := h.stateStore.Save(state, auth.FlowState{
		Provider: provider.Name(),
		Kind:     auth.FlowIntegration,
		UserID:   userID.String(),
		ReturnTo: returnTo,
	}, loginTTL); err != nil {
		c.Error(storeError("save state", err))
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(stateCookieName, state, int(loginTTL.Seconds()), statePathFor(provider.Name()), "", h.cookieSecure, true)
	c.Redirect(http.StatusFound, provider.IntegrationAuthURL(state))
}

type integrationDetail struct {
	ID          uuid.UUID  `json:"id"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Provider    string     `json:"provider"`
	OwnerID     uuid.UUID  `json:"owner_id"`
	AccountName string     `json:"account_name"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Scope       string     `json:"scope,omitempty"`
}

func (h *IntegrationHandler) List(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	items, err := h.integrations.ListByOwner(userID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	out := make([]integrationDetail, len(items))
	for i := range items {
		out[i] = integrationDetail{
			ID:          items[i].ID,
			CreatedAt:   items[i].CreatedAt,
			UpdatedAt:   items[i].UpdatedAt,
			Provider:    items[i].Provider,
			OwnerID:     items[i].OwnerID,
			AccountName: items[i].AccountName,
			ExpiresAt:   items[i].ExpiresAt,
			Scope:       items[i].Scope,
		}
	}
	c.JSON(http.StatusOK, out)
}

func (h *IntegrationHandler) Delete(c *gin.Context) {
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
	err = h.integrations.Delete(id, userID)
	var inUse *repository.IntegrationInUseError
	if errors.As(err, &inUse) {
		urls := make([]string, len(inUse.GitURLs))
		for i, u := range inUse.GitURLs {
			urls[i] = auth.RedactURLCredentials(u)
		}
		c.Error(problem.New(problem.Conflict, "the integration is used by "+strings.Join(urls, ", ")))
		return
	}
	if err := lookup(err, "integration not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}
