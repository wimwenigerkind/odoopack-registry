package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) GetByID(id uuid.UUID) (*models.User, error) {
	var user models.User
	err := r.db.Preload("Identities").Where("id = ?", id).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) List() ([]models.User, error) {
	var users []models.User
	err := r.db.Order("email").Find(&users).Error
	return users, err
}

func (r *UserRepository) GetByIdentity(provider, subject string) (*models.User, error) {
	var identity models.Identity
	err := r.db.Where("provider = ? AND subject = ?", provider, subject).First(&identity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.GetByID(identity.UserID)
}

// IsAdmin reads the role alone, without the identities GetByID preloads.
func (r *UserRepository) IsAdmin(id uuid.UUID) (bool, error) {
	var admin []bool
	if err := r.db.Model(&models.User{}).Where("id = ?", id).Pluck("is_admin", &admin).Error; err != nil {
		return false, err
	}
	if len(admin) == 0 {
		return false, ErrNotFound
	}
	return admin[0], nil
}

// Standing is what every authenticated request needs to know of its user.
type Standing struct {
	Admin    bool
	Disabled bool
}

// Standing reads the role and the disabled flag alone, without the identities
// GetByID preloads.
func (r *UserRepository) Standing(id uuid.UUID) (Standing, error) {
	var rows []struct {
		IsAdmin    bool
		DisabledAt *time.Time
	}
	if err := r.db.Model(&models.User{}).Select("is_admin", "disabled_at").Where("id = ?", id).Find(&rows).Error; err != nil {
		return Standing{}, err
	}
	if len(rows) == 0 {
		return Standing{}, ErrNotFound
	}
	return Standing{Admin: rows[0].IsAdmin, Disabled: rows[0].DisabledAt != nil}, nil
}

// Disable keeps the user and their groups but revokes their tokens and the
// device sign ins they approved and have not redeemed yet. Disabling a
// disabled user keeps the first time.
func (r *UserRepository) Disable(id uuid.UUID, at time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Locking the active admins keeps two admins from disabling each other at once.
		var admins []uuid.UUID
		if err := tx.Model(&models.User{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("is_admin AND disabled_at IS NULL").Pluck("id", &admins).Error; err != nil {
			return err
		}
		if len(admins) == 1 && admins[0] == id {
			return ErrLastAdmin
		}
		res := tx.Model(&models.User{}).Where("id = ?", id).Update("disabled_at", gorm.Expr("COALESCE(disabled_at, ?)", at))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if err := tx.Where("user_id = ?", id).Delete(&models.APIToken{}).Error; err != nil {
			return err
		}
		return tx.Model(&models.DeviceAuthorization{}).
			Where("user_id = ? AND state = ?", id, models.DeviceApproved).
			Update("state", models.DeviceDenied).Error
	})
}

// Enable lets the user sign in again; the tokens Disable revoked stay gone.
func (r *UserRepository) Enable(id uuid.UUID) error {
	res := r.db.Model(&models.User{}).Where("id = ?", id).Update("disabled_at", nil)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UserRepository) SetAdmin(id uuid.UUID, isAdmin bool) error {
	res := r.db.Model(&models.User{}).Where("id = ?", id).Update("is_admin", isAdmin)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UserRepository) CreateWithIdentity(user *models.User, identity *models.Identity) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		identity.UserID = user.ID
		return tx.Create(identity).Error
	})
}

func (r *UserRepository) AttachIdentity(userID uuid.UUID, identity *models.Identity) error {
	identity.UserID = userID
	return r.db.Create(identity).Error
}

func (r *UserRepository) DeleteIdentity(id, userID uuid.UUID) error {
	var count int64
	if err := r.db.Model(&models.Identity{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count <= 1 {
		return ErrLastIdentity
	}
	res := r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&models.Identity{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

var (
	ErrLastIdentity = errors.New("repository: cannot remove last identity")
	ErrLastAdmin    = errors.New("repository: cannot disable the last admin")
)
