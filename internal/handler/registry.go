package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-spec/digest"
	"github.com/wimwenigerkind/odoopack-spec/registryapi"
)

type RegistryHandler struct {
	addons       *repository.AddonRepository
	builds       *repository.BuildRepository
	groups       *repository.GroupRepository
	users        *repository.UserRepository
	integrations *repository.IntegrationRepository
	authRegistry *auth.Registry
	storage      storage.Storage
	mode         config.Mode
	baseURL      string
	sizeLimits   git.SizeLimits
}

func NewRegistryHandler(addons *repository.AddonRepository, builds *repository.BuildRepository, groups *repository.GroupRepository, users *repository.UserRepository, integrations *repository.IntegrationRepository, authRegistry *auth.Registry, store storage.Storage, mode config.Mode, baseURL string, sizeLimits git.SizeLimits) *RegistryHandler {
	return &RegistryHandler{
		addons:       addons,
		builds:       builds,
		groups:       groups,
		users:        users,
		integrations: integrations,
		authRegistry: authRegistry,
		storage:      store,
		mode:         mode,
		baseURL:      strings.TrimRight(baseURL, "/"),
		sizeLimits:   sizeLimits,
	}
}

var referenceRe = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)

func (h *RegistryHandler) Get(c *gin.Context) {
	name := strings.TrimPrefix(c.Param("name"), "/")
	addon, err := h.addons.GetByName(name)
	if errors.Is(err, repository.ErrNotFound) {
		c.Error(problem.New(problem.NotFound, "addon not found"))
		return
	}
	if err != nil {
		c.Error(problem.Wrap(problem.InternalError, "internal error", err))
		return
	}
	if err := h.readable(c, addon); err != nil {
		c.Error(err)
		return
	}

	viewer, err := currentViewer(c, h.users)
	if err != nil {
		c.Error(internal(err))
		return
	}
	resolveVersionDepends(h.addons, addon.Versions, viewer, h.mode)

	c.JSON(http.StatusOK, registryResponse(addon, h.baseURL))
}

// readable is a 404 for an addon the caller may not read.
func (h *RegistryHandler) readable(c *gin.Context, addon *models.Addon) error {
	can, err := canReadAddon(c, addon, h.groups, h.users, h.mode)
	if err != nil {
		return problem.Wrap(problem.InternalError, "internal error", fmt.Errorf("permission lookup for %s: %w", addon.Name, err))
	}
	if !can {
		return problem.New(problem.NotFound, "addon not found")
	}
	return nil
}

// registryResponse lists only the ready versions, with the depends that
// resolveDepends filled in; it touches no database so the contract test can
// check its output against docs/openapi.yaml. Rows published before the
// worker enforced canonical versions are still in the database; they are
// left out instead of breaking the contract.
func registryResponse(addon *models.Addon, baseURL string) registryapi.Addon {
	versions := make([]registryapi.Version, 0, len(addon.Versions))
	for _, v := range addon.Versions {
		if v.Status != models.StatusReady {
			continue
		}
		sum, err := digest.Parse(v.ContentHash)
		if err != nil {
			slog.Warn("skipping version with invalid content hash", "addon", addon.Name, "version", v.Version, "err", err)
			continue
		}
		deps := make([]registryapi.Dep, 0, len(v.DependsResolved))
		for _, rd := range v.DependsResolved {
			deps = append(deps, registryapi.Dep{Module: rd.Module, Package: rd.Name, Access: rd.Access})
		}
		rv := registryapi.Version{
			Version:   v.Version,
			Type:      registryapi.TypeZip,
			URL:       fmt.Sprintf("%s/registry/v1/zipball/%s/%s", baseURL, addon.ID, sum.Hex()),
			Digest:    sum.String(),
			Reference: v.RefValue,
			Depends:   deps,
		}
		if err := rv.Validate(); err != nil {
			slog.Warn("skipping version outside the registry contract", "addon", addon.Name, "version", v.Version, "err", err)
			continue
		}
		versions = append(versions, rv)
	}
	return registryapi.Addon{Name: addon.Name, Versions: versions}
}

func (h *RegistryHandler) Zipball(c *gin.Context) {
	id, err := uuid.Parse(c.Param("addon_id"))
	if err != nil {
		c.Error(problem.New(problem.MalformedRequest, "invalid addon id"))
		return
	}
	reference := strings.ToLower(c.Param("reference"))
	if !referenceRe.MatchString(reference) {
		c.Error(problem.New(problem.MalformedRequest, "invalid reference"))
		return
	}
	addon, err := h.addons.GetByID(id)
	if errors.Is(err, repository.ErrNotFound) {
		c.Error(problem.New(problem.NotFound, "addon not found"))
		return
	}
	if err != nil {
		c.Error(problem.Wrap(problem.InternalError, "internal error", err))
		return
	}
	if err := h.readable(c, addon); err != nil {
		c.Error(err)
		return
	}

	// Only a full sha256 hex is a content hash; a shorter reference is a commit.
	if want, err := digest.Parse("sha256:" + reference); err == nil {
		candidates, err := h.digestCandidates(addon, want)
		if err != nil {
			c.Error(internal(err))
			return
		}
		if len(candidates) > 0 {
			for _, b := range candidates {
				rc, err := h.get(c, b.StorageKey)
				if err != nil {
					c.Error(err)
					return
				}
				if rc != nil {
					streamZip(c, rc, addon.Name, b.Version, b.CommitSHA)
					return
				}
			}
			c.Error(problem.New(problem.NotFound, "artifact unavailable"))
			return
		}
	}

	for i := range addon.Versions {
		if addon.Versions[i].RefValue == reference {
			av := &addon.Versions[i]
			if av.Status != models.StatusReady {
				c.Error(problem.New(problem.Conflict, fmt.Sprintf("version not ready: %s", av.Status)))
				return
			}
			rc, err := h.get(c, av.StorageKey)
			if err != nil {
				c.Error(err)
				return
			}
			if rc != nil {
				streamZip(c, rc, addon.Name, av.Version, reference)
				return
			}
		}
	}

	builds, err := h.builds.ListByCommit(addon.ID, reference)
	if err != nil {
		c.Error(internal(err))
		return
	}
	for _, b := range builds {
		rc, err := h.get(c, b.StorageKey)
		if err != nil {
			c.Error(err)
			return
		}
		if rc != nil {
			streamZip(c, rc, addon.Name, b.Version, reference)
			return
		}
	}

	// Builds from before the builds table live only in storage, keyed by
	// <version>-<sha>.zip, so every known version name of this addon is
	// probed in case one of them was built at this SHA at some point.
	for _, v := range addon.Versions {
		rc, err := h.get(c, packageStorageKey(addon.ID, v.Version, reference))
		if err != nil {
			c.Error(err)
			return
		}
		if rc != nil {
			streamZip(c, rc, addon.Name, v.Version, reference)
			return
		}
	}

	pinnedKey := pinnedStorageKey(addon.ID, reference)
	rc, err := h.get(c, pinnedKey)
	if err != nil {
		c.Error(err)
		return
	}
	if rc != nil {
		streamZip(c, rc, addon.Name, "pinned", reference)
		return
	}

	writer, err := canWriteAddon(c, addon, h.groups, h.users)
	if err != nil {
		c.Error(internal(fmt.Errorf("permission lookup for %s: %w", addon.Name, err)))
		return
	}
	if !writer {
		c.Error(problem.New(problem.NotFound, "reference not found"))
		return
	}
	if addon.Repo == nil {
		c.Error(problem.New(problem.NotFound, "reference not found"))
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()

	remote, err := auth.ResolveGitRemote(ctx, h.authRegistry, h.integrations, addon.Repo.GitURL, addon.Repo.IntegrationID)
	if err != nil {
		slog.Warn("on-demand rebuild: resolve git remote", "sha", reference, "err", err)
		c.Error(problem.New(problem.NotFound, "reference not found"))
		return
	}

	rootDir := rootDirFor(addon.Name, addon.Subpath)
	archive, err := git.CloneAndZipAtSHA(ctx, remote.URL, remote.Credentials, reference, rootDir, addon.Subpath, h.sizeLimits)
	if err != nil {
		slog.Warn("on-demand rebuild failed", "sha", reference, "err", auth.RedactURLCredentials(err.Error()))
		c.Error(problem.New(problem.NotFound, "reference not found in git"))
		return
	}
	defer func() { _ = os.Remove(archive.ZipPath) }()

	gotHash := "sha256:" + archive.ContentHash
	if expected := expectedContentHash(addon.Versions, reference); expected != "" && !sameDigest(expected, gotHash) {
		slog.Warn("on-demand rebuild hash mismatch, refusing to serve",
			"sha", reference, "expected", expected, "got", gotHash)
		c.Error(problem.New(problem.Conflict, "artifact unavailable: rebuilt content does not match the published checksum"))
		return
	}

	if f, err := os.Open(archive.ZipPath); err == nil {
		_ = h.storage.Put(ctx, pinnedKey, f, storage.PutOptions{ContentType: "application/zip"})
		_ = f.Close()
	}

	f, err := os.Open(archive.ZipPath)
	if err != nil {
		c.Error(problem.Wrap(problem.InternalError, "internal error", err))
		return
	}
	streamZip(c, f, addon.Name, "pinned", reference)
}

// digestCandidates are the builds of addon with content want: the rows of the
// builds table, then the current version rows, which cover a version that was
// built before the table existed.
func (h *RegistryHandler) digestCandidates(addon *models.Addon, want digest.Digest) ([]models.Build, error) {
	candidates, err := h.builds.ListByDigest(addon.ID, want.String())
	if err != nil {
		return nil, err
	}
	for _, av := range addon.Versions {
		if av.Status != models.StatusReady {
			continue
		}
		if got, err := digest.Parse(av.ContentHash); err != nil || got != want {
			continue
		}
		candidates = append(candidates, models.Build{Version: av.Version, CommitSHA: av.RefValue, StorageKey: av.StorageKey})
	}
	return candidates, nil
}

// storageRetryAfter is the Retry-After in seconds of a 503 for a storage
// failure; an outage of object storage is usually over within seconds.
const storageRetryAfter = "5"

// get opens key, with a nil reader for a missing object. Any other failure is
// a 503, since the object may well exist and a 404 would make the client give
// up on it.
func (h *RegistryHandler) get(c *gin.Context, key string) (io.ReadCloser, error) {
	rc, err := h.storage.Get(c.Request.Context(), key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		c.Header("Retry-After", storageRetryAfter)
		return nil, problem.Wrap(problem.Unavailable, "storage unavailable", fmt.Errorf("get %s: %w", key, err))
	}
	return rc, nil
}

func expectedContentHash(versions []models.AddonVersion, reference string) string {
	for i := range versions {
		v := &versions[i]
		if v.RefValue == reference {
			return v.ContentHash
		}
	}
	return ""
}

// sameDigest treats a value that does not parse as a mismatch, so a corrupt
// stored hash refuses the rebuild instead of serving unverified content.
func sameDigest(a, b string) bool {
	da, errA := digest.Parse(a)
	db, errB := digest.Parse(b)
	return errA == nil && errB == nil && da == db
}

func packageStorageKey(addonID uuid.UUID, version, sha string) string {
	key := strings.ReplaceAll(version+"-"+sha, "/", "-")
	return fmt.Sprintf("packages/%s/%s.zip", addonID, key)
}

func pinnedStorageKey(addonID uuid.UUID, sha string) string {
	return fmt.Sprintf("packages/%s/pinned-%s.zip", addonID, sha)
}

func rootDirFor(name, subpath string) string {
	if cleaned := strings.Trim(subpath, "/"); cleaned != "" {
		return path.Base(cleaned)
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func streamZip(c *gin.Context, rc io.ReadCloser, name, version, reference string) {
	defer func() { _ = rc.Close() }()
	short := reference
	if len(short) > 12 {
		short = short[:12]
	}
	filename := fmt.Sprintf("%s-%s-%s.zip",
		strings.ReplaceAll(name, "/", "_"),
		strings.ReplaceAll(version, "/", "-"),
		short,
	)
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = io.Copy(c.Writer, rc)
}
