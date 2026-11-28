package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

type WorkloadIdentityBindingRepository struct {
	db *gorm.DB
}

func NewWorkloadIdentityBindingRepository(db *gorm.DB) *WorkloadIdentityBindingRepository {
	return &WorkloadIdentityBindingRepository{db: db}
}

func (r *WorkloadIdentityBindingRepository) Create(b *models.WorkloadIdentityBinding) error {
	err := r.db.Create(b).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrConflict
	}
	return err
}

// ListByServiceAccount is oldest first, the order in which an exchange tries
// the bindings.
func (r *WorkloadIdentityBindingRepository) ListByServiceAccount(serviceAccountID uuid.UUID) ([]models.WorkloadIdentityBinding, error) {
	bindings := []models.WorkloadIdentityBinding{}
	err := r.db.Where("service_account_id = ?", serviceAccountID).Order("created_at, id").Find(&bindings).Error
	return bindings, err
}

func (r *WorkloadIdentityBindingRepository) ListByProvider(serviceAccountID uuid.UUID, provider string) ([]models.WorkloadIdentityBinding, error) {
	bindings := []models.WorkloadIdentityBinding{}
	err := r.db.Where("service_account_id = ? AND provider = ?", serviceAccountID, provider).Order("created_at, id").Find(&bindings).Error
	return bindings, err
}

func (r *WorkloadIdentityBindingRepository) DeleteOfServiceAccount(id, serviceAccountID uuid.UUID) error {
	res := r.db.Where("id = ? AND service_account_id = ?", id, serviceAccountID).Delete(&models.WorkloadIdentityBinding{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *WorkloadIdentityBindingRepository) TouchLastUsed(id uuid.UUID, now time.Time) error {
	return r.db.Model(&models.WorkloadIdentityBinding{}).Where("id = ?", id).Update("last_used_at", now).Error
}
