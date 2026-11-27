package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
)

type DownloadHandler struct {
	addons   *repository.AddonRepository
	versions *repository.AddonVersionRepository
	groups   *repository.GroupRepository
	users    *repository.UserRepository
	storage  storage.Storage
	mode     string
}

func NewDownloadHandler(addons *repository.AddonRepository, versions *repository.AddonVersionRepository, groups *repository.GroupRepository, users *repository.UserRepository, store storage.Storage, mode string) *DownloadHandler {
	return &DownloadHandler{addons: addons, versions: versions, groups: groups, users: users, storage: store, mode: mode}
}

func (h *DownloadHandler) Zipball(c *gin.Context) {
	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !canReadAddon(c, addon, h.groups, h.users, h.mode) {
		c.Error(errAddonNotFound)
		return
	}

	version := c.Param("version")
	av, err := h.versions.Get(addon.ID, version)
	if err := lookup(err, "version not found"); err != nil {
		c.Error(err)
		return
	}
	if av.Status != models.StatusReady {
		c.Error(problem.New(problem.Conflict, fmt.Sprintf("version not ready: %s", av.Status)))
		return
	}

	rc, err := h.storage.Get(context.Background(), av.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		c.Error(problem.New(problem.NotFound, "zipball missing from storage"))
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	defer func() { _ = rc.Close() }()

	filename := strings.ReplaceAll(addon.Name, "/", "_") + "-" + strings.ReplaceAll(version, "/", "_") + ".zip"
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = io.Copy(c.Writer, rc)
}
