package repository

import (
	"errors"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

var ErrNotFound = errors.New("repository: record not found")
var ErrConflict = errors.New("repository: conflict")

type AddonRepository struct {
	db *gorm.DB
}

func NewAddonRepository(db *gorm.DB) *AddonRepository {
	return &AddonRepository{db: db}
}

func (r *AddonRepository) Create(addon *models.Addon) error {
	err := r.db.Create(addon).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrConflict
	}
	return err
}

func (r *AddonRepository) Update(addon *models.Addon) error {
	err := r.db.Model(addon).Select("name", "subpath", "visibility").Updates(map[string]any{
		"name":       addon.Name,
		"subpath":    addon.Subpath,
		"visibility": addon.Visibility,
	}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrConflict
	}
	return err
}

func (r *AddonRepository) GetByID(id uuid.UUID) (*models.Addon, error) {
	var addon models.Addon
	err := r.db.
		Preload("Versions").
		Preload("Repo").
		Preload("Repo.Owner").
		Preload("Repo.Integration", withoutTokens).
		Where("id = ?", id).First(&addon).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &addon, nil
}

func (r *AddonRepository) GetByName(name string) (*models.Addon, error) {
	var addon models.Addon
	err := r.db.
		Preload("Versions").
		Preload("Repo").
		Preload("Repo.Owner").
		Where("name = ?", name).First(&addon).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &addon, nil
}

func (r *AddonRepository) Delete(id uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("addon_id = ?", id).Delete(&models.GroupAddonAccess{}).Error; err != nil {
			return err
		}
		versionIDs := tx.Model(&models.AddonVersion{}).Select("id").Where("addon_id = ?", id)
		if err := tx.Where("addon_version_id IN (?)", versionIDs).Delete(&models.AddonVersionReadme{}).Error; err != nil {
			return err
		}
		if err := tx.Where("addon_id = ?", id).Delete(&models.AddonVersion{}).Error; err != nil {
			return err
		}
		res := tx.Where("id = ?", id).Delete(&models.Addon{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *AddonRepository) ListByRepo(repoID uuid.UUID) ([]models.Addon, error) {
	var addons []models.Addon
	err := r.db.Where("repo_id = ?", repoID).Order("name").Find(&addons).Error
	return addons, err
}

func (r *AddonRepository) ListByOwnerAndRepoPath(ownerID uuid.UUID, repoPath string) ([]models.Addon, error) {
	var addons []models.Addon
	pattern := "%" + repoPath + "%"
	err := r.db.
		Preload("Repo").
		Joins("Repo").
		Where(`"Repo".owner_id = ?`, ownerID).
		Where(`"Repo".git_url LIKE ?`, pattern).
		Find(&addons).Error
	return addons, err
}

// moduleNameSQL is name.ModuleName as SQL, so a module name from a manifest
// finds its addon without loading every name. Migrate indexes the same
// expression; the two have to change together.
const moduleNameSQL = "translate(addons.name, '/-', '__')"

// ListNamesByModule returns the names of all addons, visible or not, whose
// module name is one of modules.
func (r *AddonRepository) ListNamesByModule(modules []string) ([]string, error) {
	var names []string
	err := r.db.Model(&models.Addon{}).Where(moduleNameSQL+" IN ?", modules).Pluck("name", &names).Error
	return names, err
}

type AddonSearch struct {
	Query  string
	Series string
}

// VisibleQuery selects the addons the caller may read. mode is the instance
// mode: a private instance shows nothing to an anonymous caller, not even
// public addons, the same rule canReadAddon applies to a single addon.
func (r *AddonRepository) VisibleQuery(userID *uuid.UUID, isAdmin bool, mode config.Mode, s AddonSearch) *gorm.DB {
	db := r.db.Model(&models.Addon{}).Joins("Repo")

	switch {
	case isAdmin:
	case userID == nil && mode == config.ModePrivate:
		db = db.Where("FALSE")
	case userID == nil:
		db = db.Where("addons.visibility = ?", models.VisibilityPublic)
	default:
		groupGrant := r.db.
			Table("group_memberships AS gm").
			Select("1").
			Joins("JOIN group_addon_accesses gaa ON gaa.group_id = gm.group_id").
			Where("gm.user_id = ?", *userID).
			Where("gaa.addon_id = addons.id")

		db = db.Where(
			r.db.Where("addons.visibility = ?", models.VisibilityPublic).
				Or(`"Repo".owner_id = ?`, *userID).
				Or("EXISTS (?)", groupGrant),
		)
	}

	if s.Query != "" {
		like := "%" + s.Query + "%"
		versionMatch := r.db.
			Table("addon_versions AS av").
			Select("1").
			Where("av.addon_id = addons.id").
			Where("av.summary ILIKE ? OR av.category ILIKE ?", like, like)
		db = db.Where(
			r.db.Where("addons.name ILIKE ?", like).
				Or("EXISTS (?)", versionMatch),
		)
	}

	if s.Series != "" {
		seriesMatch := r.db.
			Table("addon_versions AS av").
			Select("1").
			Where("av.addon_id = addons.id").
			Where("av.status = ?", models.StatusReady).
			Where("av.version LIKE ?", s.Series+".%")
		db = db.Where("EXISTS (?)", seriesMatch)
	}

	return db
}

func (r *AddonRepository) VisibleReadyVersions(userID *uuid.UUID, isAdmin bool, mode config.Mode) ([]string, error) {
	// VisibleQuery joins Repo, and gorm selects the joined columns too, which an
	// IN subquery cannot take; reading only the id from it keeps one column.
	visibleIDs := r.db.Table("(?) AS visible", r.VisibleQuery(userID, isAdmin, mode, AddonSearch{})).Select("visible.id")
	var versions []string
	err := r.db.
		Table("addon_versions AS av").
		Where("av.status = ?", models.StatusReady).
		Where("av.addon_id IN (?)", visibleIDs).
		Distinct().
		Pluck("av.version", &versions).Error
	return versions, err
}

func (r *AddonRepository) ListVisibleByModule(userID *uuid.UUID, isAdmin bool, mode config.Mode, modules []string) ([]models.Addon, error) {
	var addons []models.Addon
	err := r.VisibleQuery(userID, isAdmin, mode, AddonSearch{}).
		Where(moduleNameSQL+" IN ?", modules).
		Find(&addons).Error
	return addons, err
}
