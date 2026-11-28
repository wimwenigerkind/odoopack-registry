package repository

import (
	"errors"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GroupRepository struct {
	db *gorm.DB
}

func NewGroupRepository(db *gorm.DB) *GroupRepository {
	return &GroupRepository{db: db}
}

func (r *GroupRepository) Create(group *models.Group) error {
	return r.db.Create(group).Error
}

func (r *GroupRepository) GetByID(id uuid.UUID) (*models.Group, error) {
	var g models.Group
	err := r.db.Where("id = ?", id).First(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *GroupRepository) GetByName(name string) (*models.Group, error) {
	var g models.Group
	err := r.db.Where("name = ?", name).First(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *GroupRepository) List() ([]models.Group, error) {
	var groups []models.Group
	err := r.db.Order("name").Find(&groups).Error
	return groups, err
}

func (r *GroupRepository) Delete(id uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("group_id = ?", id).Delete(&models.GroupMembership{}).Error; err != nil {
			return err
		}
		if err := tx.Where("group_id = ?", id).Delete(&models.GroupAddonAccess{}).Error; err != nil {
			return err
		}
		// The service accounts stay; they only lose what this group allowed.
		if err := tx.Where("group_id = ?", id).Delete(&models.GroupServiceAccount{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Group{}, "id = ?", id).Error
	})
}

// GroupsByUser returns the groups of every user who is in one, in one query.
func (r *GroupRepository) GroupsByUser() (map[uuid.UUID][]models.Group, error) {
	var rows []struct {
		UserID uuid.UUID
		models.Group
	}
	err := r.db.Table("group_memberships AS gm").
		Select("gm.user_id, groups.*").
		Joins("JOIN groups ON groups.id = gm.group_id").
		Order("groups.name").
		Scan(&rows).Error
	byUser := make(map[uuid.UUID][]models.Group)
	for _, row := range rows {
		byUser[row.UserID] = append(byUser[row.UserID], row.Group)
	}
	return byUser, err
}

func (r *GroupRepository) EnsureMember(groupID, userID uuid.UUID) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.GroupMembership{GroupID: groupID, UserID: userID}).Error
}

func (r *GroupRepository) RemoveMember(groupID, userID uuid.UUID) error {
	return r.db.Where("group_id = ? AND user_id = ?", groupID, userID).
		Delete(&models.GroupMembership{}).Error
}

func (r *GroupRepository) EnsureServiceAccount(groupID, serviceAccountID uuid.UUID) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.GroupServiceAccount{GroupID: groupID, ServiceAccountID: serviceAccountID}).Error
}

func (r *GroupRepository) RemoveServiceAccount(groupID, serviceAccountID uuid.UUID) error {
	return r.db.Where("group_id = ? AND service_account_id = ?", groupID, serviceAccountID).
		Delete(&models.GroupServiceAccount{}).Error
}

func (r *GroupRepository) ListMembers(groupID uuid.UUID) ([]models.GroupMembership, error) {
	var members []models.GroupMembership
	err := r.db.Where("group_id = ?", groupID).Find(&members).Error
	return members, err
}

// GrantAddonAccess sets the role of a group on an addon, replacing the one it had.
func (r *GroupRepository) GrantAddonAccess(groupID, addonID uuid.UUID, role models.AddonRole) error {
	access := models.GroupAddonAccess{GroupID: groupID, AddonID: addonID, Role: role}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "group_id"}, {Name: "addon_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"role"}),
	}).Create(&access).Error
}

func (r *GroupRepository) RevokeAddonAccess(groupID, addonID uuid.UUID) error {
	return r.db.Where("group_id = ? AND addon_id = ?", groupID, addonID).
		Delete(&models.GroupAddonAccess{}).Error
}

// AddonGrant is a grant as the group page lists it.
type AddonGrant struct {
	models.GroupAddonAccess
	AddonName  string            `json:"addon_name"`
	Visibility models.Visibility `json:"visibility"`
}

func (r *GroupRepository) ListAddonAccess(groupID uuid.UUID) ([]AddonGrant, error) {
	grants := []AddonGrant{}
	err := r.db.Table("group_addon_accesses").
		Select("group_addon_accesses.*, addons.name AS addon_name, addons.visibility").
		Joins("JOIN addons ON addons.id = group_addon_accesses.addon_id").
		Where("group_addon_accesses.group_id = ?", groupID).
		Order("addons.name").
		Scan(&grants).Error
	return grants, err
}

func (r *GroupRepository) UserCanReadAddon(userID, addonID uuid.UUID) (bool, error) {
	return granted(r.userGrants(userID), addonID, models.AddonRoleRead)
}

func (r *GroupRepository) UserCanWriteAddon(userID, addonID uuid.UUID) (bool, error) {
	return granted(r.userGrants(userID), addonID, models.AddonRoleWrite)
}

func (r *GroupRepository) ServiceAccountCanReadAddon(serviceAccountID, addonID uuid.UUID) (bool, error) {
	return granted(r.serviceAccountGrants(serviceAccountID), addonID, models.AddonRoleRead)
}

func (r *GroupRepository) ServiceAccountCanWriteAddon(serviceAccountID, addonID uuid.UUID) (bool, error) {
	return granted(r.serviceAccountGrants(serviceAccountID), addonID, models.AddonRoleWrite)
}

// granted reports whether grants hold role on the addon; write includes read.
func granted(grants *gorm.DB, addonID uuid.UUID, role models.AddonRole) (bool, error) {
	q := grants.Where("group_addon_accesses.addon_id = ?", addonID)
	if role == models.AddonRoleWrite {
		q = q.Where("group_addon_accesses.role = ?", models.AddonRoleWrite)
	}
	var count int64
	err := q.Count(&count).Error
	return count > 0, err
}

// AddonsUserCanWrite returns which of addonIDs a group lets the user write.
func (r *GroupRepository) AddonsUserCanWrite(userID uuid.UUID, addonIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	writable := make(map[uuid.UUID]bool)
	if len(addonIDs) == 0 {
		return writable, nil
	}
	var ids []uuid.UUID
	err := r.userGrants(userID).
		Where("group_addon_accesses.addon_id IN ? AND group_addon_accesses.role = ?", addonIDs, models.AddonRoleWrite).
		Distinct().
		Pluck("group_addon_accesses.addon_id", &ids).Error
	for _, id := range ids {
		writable[id] = true
	}
	return writable, err
}

func (r *GroupRepository) serviceAccountGrants(serviceAccountID uuid.UUID) *gorm.DB {
	return r.db.Model(&models.GroupAddonAccess{}).
		Joins("JOIN group_service_accounts gsa ON gsa.group_id = group_addon_accesses.group_id").
		Where("gsa.service_account_id = ?", serviceAccountID)
}

func (r *GroupRepository) userGrants(userID uuid.UUID) *gorm.DB {
	return r.db.Model(&models.GroupAddonAccess{}).
		Joins("JOIN group_memberships gm ON gm.group_id = group_addon_accesses.group_id").
		Where("gm.user_id = ?", userID)
}
