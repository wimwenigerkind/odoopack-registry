package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

type DeviceAuthorizationRepository struct {
	db *gorm.DB
}

func NewDeviceAuthorizationRepository(db *gorm.DB) *DeviceAuthorizationRepository {
	return &DeviceAuthorizationRepository{db: db}
}

func (r *DeviceAuthorizationRepository) Create(a *models.DeviceAuthorization) error {
	err := r.db.Create(a).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrConflict
	}
	return err
}

// DeleteExpired drops what expired before cutoff, so that the table stays as
// small as the logins of the last day.
func (r *DeviceAuthorizationRepository) DeleteExpired(cutoff time.Time) error {
	return r.db.Where("expires_at < ?", cutoff).Delete(&models.DeviceAuthorization{}).Error
}

func (r *DeviceAuthorizationRepository) GetByDeviceCodeHash(hash string) (*models.DeviceAuthorization, error) {
	return r.getWhere("device_code_hash = ?", hash)
}

func (r *DeviceAuthorizationRepository) GetByUserCode(code string) (*models.DeviceAuthorization, error) {
	return r.getWhere("user_code = ?", code)
}

func (r *DeviceAuthorizationRepository) getWhere(query string, args ...any) (*models.DeviceAuthorization, error) {
	var a models.DeviceAuthorization
	err := r.db.Where(query, args...).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// Poll records a poll and reports whether it came sooner than the interval
// after the last one; then the interval grows by step. The condition sits in
// the update, so of two polls at once only one counts as in time.
func (r *DeviceAuthorizationRepository) Poll(id uuid.UUID, now time.Time, step time.Duration) (slowDown bool, err error) {
	res := r.db.Model(&models.DeviceAuthorization{}).
		Where("id = ? AND (last_polled_at IS NULL OR last_polled_at + make_interval(secs => interval_seconds) <= ?)", id, now).
		Update("last_polled_at", now)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected > 0 {
		return false, nil
	}
	err = r.db.Model(&models.DeviceAuthorization{}).Where("id = ?", id).Updates(map[string]any{
		"last_polled_at":   now,
		"interval_seconds": gorm.Expr("interval_seconds + ?", int(step.Seconds())),
	}).Error
	return true, err
}

// Decide approves for userID or denies; ErrConflict means it is no longer
// pending.
func (r *DeviceAuthorizationRepository) Decide(id uuid.UUID, approve bool, userID uuid.UUID, now time.Time) error {
	updates := map[string]any{"state": models.DeviceDenied}
	if approve {
		updates = map[string]any{"state": models.DeviceApproved, "user_id": userID}
	}
	return r.transition(id, models.DevicePending, updates, now)
}

// Redeem lets an approved authorization through once; ErrConflict means
// another poll redeemed it first.
func (r *DeviceAuthorizationRepository) Redeem(id uuid.UUID, now time.Time) error {
	return r.transition(id, models.DeviceApproved, map[string]any{"state": models.DeviceRedeemed}, now)
}

func (r *DeviceAuthorizationRepository) transition(id uuid.UUID, from models.DeviceState, updates map[string]any, now time.Time) error {
	res := r.db.Model(&models.DeviceAuthorization{}).
		Where("id = ? AND state = ? AND expires_at > ?", id, from, now).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}
