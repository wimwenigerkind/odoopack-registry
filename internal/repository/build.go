package repository

import (
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BuildRepository struct {
	db *gorm.DB
}

func NewBuildRepository(db *gorm.DB) *BuildRepository {
	return &BuildRepository{db: db}
}

// Record keeps the first row of a digest: a second build with the same
// content, such as a resync after a delete, adds nothing.
func (r *BuildRepository) Record(b *models.Build) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "addon_id"}, {Name: "digest"}},
		DoNothing: true,
	}).Create(b).Error
}

func (r *BuildRepository) ListByDigest(addonID uuid.UUID, digest string) ([]models.Build, error) {
	var out []models.Build
	err := r.db.Where("addon_id = ? AND digest = ?", addonID, digest).Find(&out).Error
	return out, err
}

// ListByCommit returns the newest build first.
func (r *BuildRepository) ListByCommit(addonID uuid.UUID, sha string) ([]models.Build, error) {
	var out []models.Build
	err := r.db.Where("addon_id = ? AND commit_sha = ?", addonID, sha).Order("created_at DESC").Find(&out).Error
	return out, err
}
