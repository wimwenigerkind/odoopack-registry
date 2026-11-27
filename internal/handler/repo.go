package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/validate"
)

type RepoHandler struct {
	repos        *repository.RepoRepository
	addons       *repository.AddonRepository
	groups       *repository.GroupRepository
	users        *repository.UserRepository
	integrations *repository.IntegrationRepository
	mode         string
}

func NewRepoHandler(repos *repository.RepoRepository, addons *repository.AddonRepository, groups *repository.GroupRepository, users *repository.UserRepository, integrations *repository.IntegrationRepository, mode string) *RepoHandler {
	return &RepoHandler{repos: repos, addons: addons, groups: groups, users: users, integrations: integrations, mode: mode}
}

func (h *RepoHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	repo, err := h.repos.GetByID(id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if !canReadRepo(c, repo, repo.Addons, h.groups, h.users, h.mode) {
		c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
		return
	}

	readable := make([]models.Addon, 0, len(repo.Addons))
	for i := range repo.Addons {
		addon := repo.Addons[i]
		addon.Repo = repo
		if canReadAddon(c, &addon, h.groups, h.users, h.mode) {
			readable = append(readable, repo.Addons[i])
		}
	}
	repo.Addons = readable

	manager := canWriteRepo(c, repo, h.users)
	if !manager {
		repo.IntegrationID = nil
		repo.Integration = nil
	}
	sanitizeOwner(repo.Owner)

	c.JSON(http.StatusOK, repoResponse{Repo: repo, CanManage: manager})
}

// repoResponse tells the frontend whether to offer the settings and deletion
// of the repository, the same as addonResponse does for an addon.
type repoResponse struct {
	*models.Repo
	CanManage bool `json:"can_manage"`
}

func (h *RepoHandler) ListMine(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}
	repos, err := h.repos.ListByOwner(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, repos)
}

type updateRepoRequest struct {
	GitURL        *string         `json:"git_url"`
	DefaultBranch *string         `json:"default_branch"`
	IntegrationID json.RawMessage `json:"integration_id"`
}

func (h *RepoHandler) Update(c *gin.Context) {
	userID, ok := middleware.CurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	repo, err := h.repos.GetByID(id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if !canWriteRepo(c, repo, h.users) {
		c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
		return
	}

	var req updateRepoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.GitURL != nil {
		gitURL := strings.TrimSpace(*req.GitURL)
		if err := validate.GitURL(c.Request.Context(), gitURL); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if id := integrationForGitURL(repo.IntegrationID, repo.GitURL, gitURL); id != repo.IntegrationID {
			repo.IntegrationID = id
			repo.Integration = nil
		}
		repo.GitURL = gitURL
	}

	if req.DefaultBranch != nil {
		branch := *req.DefaultBranch
		if branch == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "default_branch cannot be empty"})
			return
		}
		repo.DefaultBranch = branch
	}

	if len(req.IntegrationID) > 0 {
		if bytes.Equal(bytes.TrimSpace(req.IntegrationID), []byte("null")) {
			repo.IntegrationID = nil
		} else {
			var idStr string
			if err := json.Unmarshal(req.IntegrationID, &idStr); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid integration_id"})
				return
			}
			integrationID, err := uuid.Parse(idStr)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid integration_id"})
				return
			}
			// Keeping the current integration needs no ownership of it.
			if repo.IntegrationID == nil || *repo.IntegrationID != integrationID {
				it, err := h.integrations.GetByID(integrationID)
				if err != nil || it == nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "integration not found"})
					return
				}
				if it.OwnerID != userID {
					c.JSON(http.StatusForbidden, gin.H{"error": "integration not owned by user"})
					return
				}
				repo.IntegrationID = &integrationID
			}
		}
	}

	if err := h.repos.Update(repo); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	sanitizeOwner(repo.Owner)
	c.JSON(http.StatusOK, repo)
}

// integrationForGitURL drops the integration when the git URL moves to
// another host. The integration was picked for the old host, so its token
// belongs to that host's provider. The handler has no provider registry, so
// it compares with the old URL; the provider's own host check still guards
// every clone.
func integrationForGitURL(integrationID *uuid.UUID, oldURL, newURL string) *uuid.UUID {
	if integrationID == nil || auth.SameGitHost(oldURL, newURL) {
		return integrationID
	}
	return nil
}

func (h *RepoHandler) Delete(c *gin.Context) {
	if _, ok := middleware.CurrentUserID(c); !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	repo, err := h.repos.GetByID(id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if !canWriteRepo(c, repo, h.users) {
		c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
		return
	}

	count, err := h.repos.CountAddons(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "repo still has addons; delete them first"})
		return
	}
	if err := h.repos.Delete(id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "repo not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}
