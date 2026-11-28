package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
)

type WebhookHandler struct {
	addons *repository.AddonRepository
	queue  *worker.Queue
}

// maxWebhookBytes bounds the push payload. Only repository.full_name is read,
// and a push event with its commit list stays far below 1 MiB.
const maxWebhookBytes = 1 << 20

func NewWebhookHandler(addons *repository.AddonRepository, queue *worker.Queue) *WebhookHandler {
	return &WebhookHandler{addons: addons, queue: queue}
}

type forgejoPushPayload struct {
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func (h *WebhookHandler) Forgejo(c *gin.Context) {
	// RequireToken with the addons:sync scope runs first.
	principal, _ := middleware.CurrentPrincipal(c)

	event := c.GetHeader("X-Forgejo-Event")
	if event == "" {
		event = c.GetHeader("X-Gitea-Event")
	}
	if event != "push" {
		c.JSON(http.StatusAccepted, gin.H{"status": "ignored", "event": event})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBytes)
	var payload forgejoPushPayload
	if err := json.NewDecoder(c.Request.Body).Decode(&payload); err != nil {
		c.Error(err)
		return
	}

	repoPath := payload.Repository.FullName
	if repoPath == "" {
		c.Error(&problem.Error{Code: problem.ValidationFailed, Detail: "the request has invalid fields", Errors: []problem.FieldError{
			{Field: "repository.full_name", Code: problem.FieldRequired, Message: "is required"},
		}})
		return
	}

	var (
		addons []models.Addon
		err    error
	)
	if principal.Kind == middleware.PrincipalServiceAccount {
		addons, err = h.addons.ListByServiceAccountAndRepoPath(principal.ID, repoPath)
	} else {
		addons, err = h.addons.ListByOwnerAndRepoPath(principal.ID, repoPath)
	}
	if err != nil {
		c.Error(internal(err))
		return
	}

	queued := h.enqueueSyncs(addons)
	slog.Info("forgejo webhook", "principal", principal.Kind, "id", principal.ID, "repo", repoPath, "queued", queued)
	c.JSON(http.StatusOK, gin.H{"queued": queued})
}

func (h *WebhookHandler) enqueueSyncs(addons []models.Addon) int {
	queued := 0
	for _, addon := range addons {
		if addon.Repo == nil {
			continue
		}
		if err := h.queue.Enqueue(worker.SyncJob{
			AddonID:       addon.ID,
			Name:          addon.Name,
			GitURL:        addon.Repo.GitURL,
			DefaultBranch: addon.Repo.DefaultBranch,
			Subpath:       addon.Subpath,
			Trigger:       "webhook",
			IntegrationID: addon.Repo.IntegrationID,
		}); err != nil {
			slog.Error("enqueue webhook sync", "addon", addon.ID, "err", err)
			continue
		}
		queued++
	}
	return queued
}
