package handler

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-registry/internal/validate"
	"github.com/wimwenigerkind/odoopack-spec/version"
	paginate "github.com/wimwenigerkind/paginate"
	ginx "github.com/wimwenigerkind/paginate/ginx"
)

type AddonHandler struct {
	addons       *repository.AddonRepository
	repos        *repository.RepoRepository
	versions     *repository.AddonVersionRepository
	groups       *repository.GroupRepository
	users        *repository.UserRepository
	integrations *repository.IntegrationRepository
	storage      storage.Storage
	mode         string
}

func NewAddonHandler(addons *repository.AddonRepository, repos *repository.RepoRepository, versions *repository.AddonVersionRepository, groups *repository.GroupRepository, users *repository.UserRepository, integrations *repository.IntegrationRepository, store storage.Storage, mode string) *AddonHandler {
	return &AddonHandler{addons: addons, repos: repos, versions: versions, groups: groups, users: users, integrations: integrations, storage: store, mode: mode}
}

type registerAddonRequest struct {
	Name          string            `json:"name" binding:"required"`
	GitURL        string            `json:"git_url" binding:"required"`
	DefaultBranch string            `json:"default_branch"`
	Subpath       string            `json:"subpath"`
	Visibility    models.Visibility `json:"visibility"`
	IntegrationID *uuid.UUID        `json:"integration_id,omitempty"`
}

func (h *AddonHandler) Get(c *gin.Context) {
	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !canReadAddon(c, addon, h.groups, h.users, h.mode) {
		c.Error(errAddonNotFound)
		return
	}
	if addon.Repo != nil {
		sanitizeOwner(addon.Repo.Owner)
	}
	writer := canWriteAddon(c, addon, h.groups, h.users)
	hideFromNonWriters(addon, writer)
	annotateVersions(addon.Versions)
	resolveVersionDepends(h.addons, addon.Versions, currentUserIDPtr(c), isCurrentUserAdmin(c, h.users), h.mode)
	c.JSON(http.StatusOK, addonResponse{Addon: addon, CanWrite: writer, CanManage: ownsAddon(c, addon, h.users)})
}

// addonResponse tells the frontend which actions to offer, so that it does
// not repeat the rules of canWriteAddon and ownsAddon.
type addonResponse struct {
	*models.Addon
	CanWrite  bool `json:"can_write"`
	CanManage bool `json:"can_manage"`
}

var addonPaginator = mustAddonPaginator()

func mustAddonPaginator() *paginate.Paginator {
	allowlist, err := paginate.NewAllowlist(paginate.AllowlistConfig{
		Fields: map[string][]paginate.Column{
			"name": {{Table: "addons", Name: "name"}},
		},
		Default:  "name",
		Tiebreak: paginate.Column{Table: "addons", Name: "id"},
	})
	if err != nil {
		panic(err)
	}
	p, err := paginate.New(paginate.Config{Allowlist: allowlist, DefaultLimit: 20, MaxLimit: 100})
	if err != nil {
		panic(err)
	}
	return p
}

func (h *AddonHandler) List(c *gin.Context) {
	uid, signedIn := middleware.CurrentUserID(c)
	isAdmin := isCurrentUserAdmin(c, h.users)
	q := h.addons.VisibleQuery(currentUserIDPtr(c), isAdmin, h.mode, repository.AddonSearch{
		Query:  strings.TrimSpace(c.Query("q")),
		Series: strings.TrimSpace(c.Query("series")),
	}).
		Preload("Versions").
		Preload("Repo").
		Preload("Repo.Owner")

	page, err := paginate.Keyset[models.Addon](q, addonPaginator, ginx.Bind(c))
	if err != nil {
		if !ginx.Abort(c, err) {
			c.Error(internal(err))
		}
		return
	}
	groupWritable := map[uuid.UUID]bool{}
	if signedIn && !isAdmin {
		ids := make([]uuid.UUID, len(page.Data))
		for i := range page.Data {
			ids[i] = page.Data[i].ID
		}
		if groupWritable, err = h.groups.AddonsUserCanWrite(uid, ids); err != nil {
			c.Error(internal(err))
			return
		}
	}
	for i := range page.Data {
		repo := page.Data[i].Repo
		if repo != nil {
			sanitizeOwner(repo.Owner)
		}
		// Same rule as canWriteAddon, with one lookup for the page instead of one per row.
		owner := signedIn && repo != nil && repo.OwnerID == uid
		hideFromNonWriters(&page.Data[i], isAdmin || owner || groupWritable[page.Data[i].ID])
		annotateVersions(page.Data[i].Versions)
	}
	c.JSON(http.StatusOK, page)
}

func (h *AddonHandler) ListSeries(c *gin.Context) {
	versions, err := h.addons.VisibleReadyVersions(currentUserIDPtr(c), isCurrentUserAdmin(c, h.users), h.mode)
	if err != nil {
		c.Error(internal(err))
		return
	}

	seen := make(map[string]struct{})
	for _, vs := range versions {
		v, err := version.Parse(vs)
		if err != nil {
			continue
		}
		// A dev version of a branch such as main has no series.
		if s := v.SeriesString(); s != "" {
			seen[s] = struct{}{}
		}
	}

	series := make([]string, 0, len(seen))
	for s := range seen {
		series = append(series, s)
	}
	sort.Slice(series, func(i, j int) bool {
		return compareSeries(series[i], series[j]) > 0
	})

	c.JSON(http.StatusOK, gin.H{"series": series})
}

func compareSeries(a, b string) int {
	am, an := splitSeries(a)
	bm, bn := splitSeries(b)
	if am != bm {
		return am - bm
	}
	return an - bn
}

func splitSeries(s string) (int, int) {
	parts := strings.SplitN(s, ".", 2)
	major, _ := strconv.Atoi(parts[0])
	minor := 0
	if len(parts) > 1 {
		minor, _ = strconv.Atoi(parts[1])
	}
	return major, minor
}

func (h *AddonHandler) Register(c *gin.Context) {
	userID, err := currentUser(c)
	if err != nil {
		c.Error(err)
		return
	}

	var req registerAddonRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if err := validate.GitURL(c.Request.Context(), req.GitURL); err != nil {
		c.Error(problem.New(problem.ValidationFailed, err.Error()))
		return
	}

	defaultBranch := req.DefaultBranch
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	visibility := req.Visibility
	if visibility == "" {
		visibility = models.VisibilityPublic
	}

	if req.IntegrationID != nil {
		it, err := h.integrations.GetByID(*req.IntegrationID)
		if err := lookup(err, "integration not found"); err != nil {
			c.Error(err)
			return
		}
		// Someone else's integration looks absent, as in RepoHandler.Update.
		if it.OwnerID != userID {
			c.Error(problem.New(problem.NotFound, "integration not found"))
			return
		}
	}

	repo := &models.Repo{
		GitURL:        req.GitURL,
		DefaultBranch: defaultBranch,
		OwnerID:       userID,
		IntegrationID: req.IntegrationID,
	}
	created, err := h.repos.FindOrCreate(repo)
	if err != nil {
		c.Error(internal(err))
		return
	}
	if !created && repo.OwnerID != userID && !isCurrentUserAdmin(c, h.users) {
		c.Error(problem.New(problem.Conflict, "addon could not be registered"))
		return
	}

	addon := &models.Addon{
		Name:       req.Name,
		RepoID:     repo.ID,
		Subpath:    req.Subpath,
		Visibility: visibility,
	}

	if err := h.addons.Create(addon); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			c.Error(problem.New(problem.Conflict, "addon name already taken"))
			return
		}
		c.Error(internal(err))
		return
	}

	addon.Repo = repo
	c.JSON(http.StatusCreated, addon)
}

func (h *AddonHandler) DeleteVersion(c *gin.Context) {
	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !ownsAddon(c, addon, h.users) {
		c.Error(errAddonNotFound)
		return
	}

	av, err := h.versions.Get(addon.ID, c.Param("version"))
	if err := lookup(err, "version not found"); err != nil {
		c.Error(err)
		return
	}

	if av.StorageKey != "" {
		if err := h.storage.Delete(context.Background(), av.StorageKey); err != nil && !errors.Is(err, storage.ErrNotFound) {
			c.Error(problem.Wrap(problem.InternalError, "could not remove zipball", err))
			return
		}
	}
	if err := h.versions.Delete(av.ID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AddonHandler) Delete(c *gin.Context) {
	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !ownsAddon(c, addon, h.users) {
		c.Error(errAddonNotFound)
		return
	}

	for _, v := range addon.Versions {
		if v.StorageKey == "" {
			continue
		}
		if err := h.storage.Delete(context.Background(), v.StorageKey); err != nil && !errors.Is(err, storage.ErrNotFound) {
			c.Error(problem.Wrap(problem.InternalError, "could not remove zipball", err))
			return
		}
	}

	if err := h.addons.Delete(addon.ID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

type updateAddonRequest struct {
	Name       string            `json:"name"`
	Subpath    string            `json:"subpath"`
	Visibility models.Visibility `json:"visibility"`
}

func (h *AddonHandler) Update(c *gin.Context) {
	if _, err := currentUser(c); err != nil {
		c.Error(err)
		return
	}
	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !ownsAddon(c, addon, h.users) {
		c.Error(errAddonNotFound)
		return
	}

	var req updateAddonRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.Error(problem.New(problem.ValidationFailed, "name is required"))
		return
	}
	addon.Name = name
	addon.Subpath = req.Subpath
	if req.Visibility != "" {
		addon.Visibility = req.Visibility
	}

	if err := h.addons.Update(addon); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			c.Error(problem.New(problem.Conflict, "addon name already taken"))
			return
		}
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, addon)
}

func (h *AddonHandler) Readme(c *gin.Context) {
	addon, err := pathAddon(c, h.addons)
	if err != nil {
		c.Error(err)
		return
	}
	if !canReadAddon(c, addon, h.groups, h.users, h.mode) {
		c.Error(errAddonNotFound)
		return
	}

	av, err := h.versions.Get(addon.ID, c.Param("version"))
	if err := lookup(err, "version not found"); err != nil {
		c.Error(err)
		return
	}

	readme, err := h.versions.GetReadme(av.ID)
	if errors.Is(err, repository.ErrNotFound) {
		c.Error(problem.New(problem.NotFound, "no readme for this version"))
		return
	}
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, readme)
}

func pathAddon(c *gin.Context, addons *repository.AddonRepository) (*models.Addon, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return nil, err
	}
	addon, err := addons.GetByID(id)
	return addon, lookup(err, "addon not found")
}

var errAddonNotFound = problem.New(problem.NotFound, "addon not found")
