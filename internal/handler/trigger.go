package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
)

type TriggerHandler struct {
	addons   *repository.AddonRepository
	groups   *repository.GroupRepository
	users    *repository.UserRepository
	triggers *repository.SyncTriggerRepository
	queue    *worker.Queue
	limiter  *userLimiter
	interval time.Duration
}

func NewTriggerHandler(addons *repository.AddonRepository, groups *repository.GroupRepository, users *repository.UserRepository, triggers *repository.SyncTriggerRepository, queue *worker.Queue, interval time.Duration) *TriggerHandler {
	return &TriggerHandler{
		addons:   addons,
		groups:   groups,
		users:    users,
		triggers: triggers,
		queue:    queue,
		limiter:  newUserLimiter(syncBurst, syncRefill, time.Now),
		interval: interval,
	}
}

func (h *TriggerHandler) Sync(c *gin.Context) {
	if userID, ok := middleware.CurrentUserID(c); ok {
		if wait, ok := h.limiter.allow(userID); !ok {
			c.Error(tooManyRequests(c, wait))
			return
		}
	}

	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !canWriteAddon(c, addon, h.groups, h.users) {
		c.Error(errAddonNotFound)
		return
	}

	if addon.Repo == nil {
		c.Error(internal(errors.New("addon has no repo")))
		return
	}
	if h.interval > 0 {
		wait, err := h.triggers.Claim(addon.ID, h.interval)
		if err != nil {
			c.Error(internal(err))
			return
		}
		if wait > 0 {
			c.Error(tooManyRequests(c, wait))
			return
		}
	}
	if err := h.queue.Enqueue(worker.SyncJob{
		AddonID:       addon.ID,
		Name:          addon.Name,
		GitURL:        addon.Repo.GitURL,
		DefaultBranch: addon.Repo.DefaultBranch,
		Subpath:       addon.Subpath,
		Trigger:       "manual",
		IntegrationID: addon.Repo.IntegrationID,
	}); err != nil {
		if h.interval > 0 {
			if err := h.triggers.Release(addon.ID); err != nil {
				slog.Error("release sync trigger", "addon_id", addon.ID, "error", err)
			}
		}
		c.Error(problem.Wrap(problem.InternalError, "could not queue sync", err))
		return
	}

	c.JSON(http.StatusAccepted, gin.H{"status": "queued"})
}
