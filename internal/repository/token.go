package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

type APITokenRepository struct {
	db *gorm.DB
}

func NewAPITokenRepository(db *gorm.DB) *APITokenRepository {
	return &APITokenRepository{db: db}
}

func (r *APITokenRepository) Create(token *models.APIToken) error {
	return r.db.Create(token).Error
}

func (r *APITokenRepository) ListByUser(userID uuid.UUID) ([]models.APIToken, error) {
	var tokens []models.APIToken
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&tokens).Error
	return tokens, err
}

func (r *APITokenRepository) GetByHash(hash string) (*models.APIToken, error) {
	var token models.APIToken
	err := r.db.Where("token_hash = ?", hash).First(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &token, nil
}

// GetActiveByHash is GetByHash without the tokens of disabled users and
// suspended service accounts.
func (r *APITokenRepository) GetActiveByHash(hash string) (*models.APIToken, error) {
	var token models.APIToken
	err := r.db.Where("token_hash = ?", hash).
		Where("NOT EXISTS (SELECT 1 FROM users u WHERE u.id = api_tokens.user_id AND u.disabled_at IS NOT NULL)").
		Where("NOT EXISTS (SELECT 1 FROM service_accounts sa WHERE sa.id = api_tokens.service_account_id AND sa.suspended_at IS NOT NULL)").
		First(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &token, nil
}

// ListByServiceAccount leaves out the workload identity tokens: nobody manages
// them by hand, and a busy CI would bury the others.
func (r *APITokenRepository) ListByServiceAccount(serviceAccountID uuid.UUID) ([]models.APIToken, error) {
	var tokens []models.APIToken
	err := r.db.Where("service_account_id = ? AND NOT starts_with(prefix, ?)", serviceAccountID, apitoken.WorkloadPrefix).Order("created_at DESC").Find(&tokens).Error
	return tokens, err
}

// DeleteExpiredWorkload drops the workload identity tokens that expired
// before cutoff; a CI job gets a new one for every run.
func (r *APITokenRepository) DeleteExpiredWorkload(cutoff time.Time) error {
	return r.db.Where("starts_with(prefix, ?) AND expires_at < ?", apitoken.WorkloadPrefix, cutoff).Delete(&models.APIToken{}).Error
}

func (r *APITokenRepository) DeleteOfUser(id, userID uuid.UUID) error {
	return r.deleteWhere("id = ? AND user_id = ?", id, userID)
}

func (r *APITokenRepository) DeleteOfServiceAccount(id, serviceAccountID uuid.UUID) error {
	return r.deleteWhere("id = ? AND service_account_id = ?", id, serviceAccountID)
}

func (r *APITokenRepository) deleteWhere(query string, args ...any) error {
	res := r.db.Where(query, args...).Delete(&models.APIToken{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *APITokenRepository) TouchLastUsed(id uuid.UUID, now time.Time) error {
	cutoff := now.Add(-1 * time.Minute)
	return r.db.Model(&models.APIToken{}).
		Where("id = ? AND (last_used_at IS NULL OR last_used_at < ?)", id, cutoff).
		Update("last_used_at", now).Error
}
