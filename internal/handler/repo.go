package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/validate"
)

type RepoHandler struct {
	access
	repos        *repository.RepoRepository
	integrations *repository.IntegrationRepository
	secrets      *repository.WebhookSecretRepository
}

func NewRepoHandler(repos *repository.RepoRepository, addons *repository.AddonRepository, groups *repository.GroupRepository, users *repository.UserRepository, integrations *repository.IntegrationRepository, secrets *repository.WebhookSecretRepository, mode config.Mode) *RepoHandler {
	return &RepoHandler{access: access{addons: addons, groups: groups, users: users, mode: mode}, repos: repos, integrations: integrations, secrets: secrets}
}

func (h *RepoHandler) Get(c *gin.Context) {
	repo, err := h.repo(c, h.repos, readRight)
	if err != nil {
		c.Error(err)
		return
	}
	h.respond(c, repo)
}

// respond answers with the repo as the caller may see it.
func (h *RepoHandler) respond(c *gin.Context, repo *models.Repo) {
	readable := make([]models.Addon, 0, len(repo.Addons))
	for i := range repo.Addons {
		addon := repo.Addons[i]
		addon.Repo = repo
		can, err := canReadAddon(c, &addon, h.groups, h.users, h.mode)
		if err != nil {
			c.Error(internal(err))
			return
		}
		if can {
			readable = append(readable, repo.Addons[i])
		}
	}
	repo.Addons = readable

	manager, err := canWriteRepo(c, repo, h.users)
	if err != nil {
		c.Error(internal(err))
		return
	}
	resp := repoResponse{Repo: repo, CanManage: manager}
	if manager {
		resp.WebhookSecretSet = new(repo.WebhookSecret != "")
	} else {
		repo.IntegrationID = nil
		repo.Integration = nil
	}
	sanitizeOwner(repo.Owner)

	c.JSON(http.StatusOK, resp)
}

// repoResponse tells the frontend whether to offer the settings and deletion
// of the repository, the same as addonResponse does for an addon, and to a
// manager whether the webhook has to be signed.
type repoResponse struct {
	*models.Repo
	CanManage        bool  `json:"can_manage"`
	WebhookSecretSet *bool `json:"webhook_secret_set,omitempty"`
}

func (h *RepoHandler) ListMine(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	repos, err := h.repos.ListByOwner(userID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, repos)
}

// updateRepoRequest changes only the fields it carries.
type updateRepoRequest struct {
	GitURL        *string         `json:"git_url"`
	DefaultBranch *string         `json:"default_branch"`
	IntegrationID json.RawMessage `json:"integration_id"`
}

func (h *RepoHandler) Update(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}
	repo, err := h.repo(c, h.repos, manageRight)
	if err != nil {
		c.Error(err)
		return
	}

	var req updateRepoRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if req.GitURL == nil && req.DefaultBranch == nil && len(req.IntegrationID) == 0 {
		c.Error(problem.New(problem.ValidationFailed, "the request changes nothing"))
		return
	}

	if req.GitURL != nil {
		gitURL := strings.TrimSpace(*req.GitURL)
		if err := validate.GitURL(c.Request.Context(), gitURL); err != nil {
			c.Error(problem.New(problem.ValidationFailed, err.Error()))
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
			c.Error(problem.New(problem.ValidationFailed, "default_branch cannot be empty"))
			return
		}
		repo.DefaultBranch = branch
	}

	if len(req.IntegrationID) > 0 {
		if bytes.Equal(bytes.TrimSpace(req.IntegrationID), []byte("null")) {
			repo.IntegrationID = nil
		} else {
			var integrationID uuid.UUID
			if err := json.Unmarshal(req.IntegrationID, &integrationID); err != nil {
				c.Error(problem.New(problem.MalformedRequest, "invalid integration_id"))
				return
			}
			// Keeping the current integration needs no ownership of it.
			if repo.IntegrationID == nil || *repo.IntegrationID != integrationID {
				it, err := h.integrations.GetByID(integrationID)
				if err := lookup(err, "integration not found"); err != nil {
					c.Error(err)
					return
				}
				// Someone else's integration looks absent, like a repo one cannot read.
				if it.OwnerID != userID {
					c.Error(problem.New(problem.NotFound, "integration not found"))
					return
				}
				repo.IntegrationID = &integrationID
			}
		}
	}

	if err := h.repos.Update(repo); err != nil {
		c.Error(internal(err))
		return
	}
	// The preloads still show the integration before the update.
	repo, err = h.repos.GetByID(repo.ID)
	if err := lookup(err, "repo not found"); err != nil {
		c.Error(err)
		return
	}
	h.respond(c, repo)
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
	if _, err := currentUser(c); err != nil {
		c.Error(err)
		return
	}
	repo, err := h.repo(c, h.repos, manageRight)
	if err != nil {
		c.Error(err)
		return
	}

	count, err := h.repos.CountAddons(repo.ID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	if count > 0 {
		c.Error(problem.New(problem.Conflict, "repo still has addons; delete them first"))
		return
	}
	if err := lookup(h.repos.Delete(repo.ID), "repo not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RotateWebhookSecret answers with the new secret, the only time it is shown.
// The old one stops working at once.
func (h *RepoHandler) RotateWebhookSecret(c *gin.Context) {
	if _, err := currentUser(c); err != nil {
		c.Error(err)
		return
	}
	repo, err := h.repo(c, h.repos, manageRight)
	if err != nil {
		c.Error(err)
		return
	}
	secret, err := apitoken.Generate(apitoken.WebhookSecretPrefix)
	if err != nil {
		c.Error(internal(err))
		return
	}
	err = h.secrets.Set(repo.ID, secret)
	if errors.Is(err, repository.ErrNoCipher) {
		c.Error(problem.New(problem.Conflict, "webhook secrets need integrations.encryption_key to be configured"))
		return
	}
	if err := lookup(err, "repo not found"); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, webhookSecretResponse{Secret: secret})
}

type webhookSecretResponse struct {
	Secret string `json:"secret"`
}

// DeleteWebhookSecret lets the webhook take a token again.
func (h *RepoHandler) DeleteWebhookSecret(c *gin.Context) {
	if _, err := currentUser(c); err != nil {
		c.Error(err)
		return
	}
	repo, err := h.repo(c, h.repos, manageRight)
	if err != nil {
		c.Error(err)
		return
	}
	if err := lookup(h.secrets.Clear(repo.ID), "repo not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}
