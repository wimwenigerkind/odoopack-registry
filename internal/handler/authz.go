package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

func hashEmailForGravatar(email string) string {
	n := strings.ToLower(strings.TrimSpace(email))
	if n == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(n))
	return hex.EncodeToString(sum[:])
}

func sanitizeOwner(u *models.User) {
	if u == nil {
		return
	}
	u.GravatarHash = hashEmailForGravatar(u.Email)
	u.Email = ""
}

// hideFromNonWriters drops what only the addon's writers may see: a build
// error carries git output, the integration names the owner's linked account.
func hideFromNonWriters(addon *models.Addon, writer bool) {
	if writer {
		return
	}
	for i := range addon.Versions {
		addon.Versions[i].BuildError = ""
	}
	if addon.Repo != nil {
		addon.Repo.IntegrationID = nil
		addon.Repo.Integration = nil
	}
}

func currentUserIDPtr(c *gin.Context) *uuid.UUID {
	if id, ok := middleware.CurrentUserID(c); ok {
		return &id
	}
	return nil
}

func currentViewer(c *gin.Context, users *repository.UserRepository) (repository.Viewer, error) {
	p, ok := middleware.CurrentPrincipal(c)
	if ok && p.Kind == middleware.PrincipalServiceAccount {
		return repository.Viewer{ServiceAccountID: &p.ID}, nil
	}
	admin, err := currentUserIsAdmin(c, users)
	return repository.Viewer{UserID: currentUserIDPtr(c), Admin: admin}, err
}

const contextKeyAdmin = "handler.admin"

// currentUserIsAdmin looks the role up once per request; a page of addons
// asks for every row.
func currentUserIsAdmin(c *gin.Context, users *repository.UserRepository) (bool, error) {
	if admin, ok := c.Get(contextKeyAdmin); ok {
		return admin.(bool), nil
	}
	if p, ok := middleware.CurrentPrincipal(c); ok && p.Kind == middleware.PrincipalUser && p.Session {
		if admin, ok := middleware.KnownAdmin(c); ok {
			return admin, nil
		}
	}
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false, nil
	}
	admin, err := users.IsAdmin(uid)
	if errors.Is(err, repository.ErrNotFound) {
		admin, err = false, nil
	}
	if err != nil {
		return false, err
	}
	c.Set(contextKeyAdmin, admin)
	return admin, nil
}

// The checks return an error only for a failed lookup, so that it is no 404:
// the CLI would move on to the next index.

func canReadAddon(c *gin.Context, addon *models.Addon, groups *repository.GroupRepository, users *repository.UserRepository, mode config.Mode) (bool, error) {
	if addon.Visibility == models.VisibilityPublic && mode != config.ModePrivate {
		return true, nil
	}
	if p, ok := middleware.CurrentPrincipal(c); ok && p.Kind == middleware.PrincipalServiceAccount {
		if addon.Visibility == models.VisibilityPublic {
			return true, nil
		}
		return groups.ServiceAccountCanReadAddon(p.ID, addon.ID)
	}
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false, nil
	}
	if addon.Visibility == models.VisibilityPublic {
		return true, nil
	}
	admin, err := currentUserIsAdmin(c, users)
	if err != nil || admin {
		return admin, err
	}
	if addon.Repo != nil && addon.Repo.OwnerID == uid {
		return true, nil
	}
	return groups.UserCanReadAddon(uid, addon.ID)
}

// canWriteAddon covers syncing and building an addon, which a group with the
// write role may do; ownsAddon covers its settings and deletion.
func canWriteAddon(c *gin.Context, addon *models.Addon, groups *repository.GroupRepository, users *repository.UserRepository) (bool, error) {
	if owns, err := ownsAddon(c, addon, users); err != nil || owns {
		return owns, err
	}
	if p, ok := middleware.CurrentPrincipal(c); ok && p.Kind == middleware.PrincipalServiceAccount {
		return groups.ServiceAccountCanWriteAddon(p.ID, addon.ID)
	}
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false, nil
	}
	return groups.UserCanWriteAddon(uid, addon.ID)
}

func ownsAddon(c *gin.Context, addon *models.Addon, users *repository.UserRepository) (bool, error) {
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false, nil
	}
	if addon.Repo != nil && addon.Repo.OwnerID == uid {
		return true, nil
	}
	return currentUserIsAdmin(c, users)
}

func canReadRepo(c *gin.Context, repo *models.Repo, addons []models.Addon, groups *repository.GroupRepository, users *repository.UserRepository, mode config.Mode) (bool, error) {
	if can, err := canWriteRepo(c, repo, users); err != nil || can {
		return can, err
	}
	for i := range addons {
		addon := addons[i]
		addon.Repo = repo
		if can, err := canReadAddon(c, &addon, groups, users, mode); err != nil || can {
			return can, err
		}
	}
	return false, nil
}

func canWriteRepo(c *gin.Context, repo *models.Repo, users *repository.UserRepository) (bool, error) {
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false, nil
	}
	if repo.OwnerID == uid {
		return true, nil
	}
	return currentUserIsAdmin(c, users)
}
