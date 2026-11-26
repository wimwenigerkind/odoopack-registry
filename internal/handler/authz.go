package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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

func isCurrentUserAdmin(c *gin.Context, users *repository.UserRepository) bool {
	admin, _ := currentUserIsAdmin(c, users)
	return admin
}

func currentUserIsAdmin(c *gin.Context, users *repository.UserRepository) (bool, error) {
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false, nil
	}
	u, err := users.GetByID(uid)
	if errors.Is(err, repository.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return u.IsAdmin, nil
}

func canReadAddon(c *gin.Context, addon *models.Addon, groups *repository.GroupRepository, users *repository.UserRepository, mode string) bool {
	can, _ := readsAddon(c, addon, groups, users, mode)
	return can
}

// readsAddon reports a failed lookup as an error, so that the registry does
// not answer 404 for it: the CLI would move on to the next index.
func readsAddon(c *gin.Context, addon *models.Addon, groups *repository.GroupRepository, users *repository.UserRepository, mode string) (bool, error) {
	if addon.Visibility == models.VisibilityPublic && mode != "private" {
		return true, nil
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
func canWriteAddon(c *gin.Context, addon *models.Addon, groups *repository.GroupRepository, users *repository.UserRepository) bool {
	if ownsAddon(c, addon, users) {
		return true
	}
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false
	}
	can, err := groups.UserCanWriteAddon(uid, addon.ID)
	return err == nil && can
}

func ownsAddon(c *gin.Context, addon *models.Addon, users *repository.UserRepository) bool {
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false
	}
	if addon.Repo != nil && addon.Repo.OwnerID == uid {
		return true
	}
	return isCurrentUserAdmin(c, users)
}

func canReadRepo(c *gin.Context, repo *models.Repo, addons []models.Addon, groups *repository.GroupRepository, users *repository.UserRepository, mode string) bool {
	uid, ok := middleware.CurrentUserID(c)
	if ok && repo.OwnerID == uid {
		return true
	}
	if isCurrentUserAdmin(c, users) {
		return true
	}
	for i := range addons {
		addon := addons[i]
		addon.Repo = repo
		if canReadAddon(c, &addon, groups, users, mode) {
			return true
		}
	}
	return false
}

func canWriteRepo(c *gin.Context, repo *models.Repo, users *repository.UserRepository) bool {
	uid, ok := middleware.CurrentUserID(c)
	if !ok {
		return false
	}
	if repo.OwnerID == uid {
		return true
	}
	return isCurrentUserAdmin(c, users)
}
