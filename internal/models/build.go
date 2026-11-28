package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Build is one successful build of a version. A row is written once and never
// updated: a rebuild adds a row, so a digest that a lockfile pinned keeps
// resolving after the version moved on.
type Build struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey"`
	CreatedAt  time.Time
	AddonID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_builds_addon_digest,priority:1;index:idx_builds_addon_commit,priority:1"`
	Version    string    `gorm:"not null"`
	CommitSHA  string    `gorm:"not null;index:idx_builds_addon_commit,priority:2"`
	Digest     string    `gorm:"not null;uniqueIndex:idx_builds_addon_digest,priority:2"`
	StorageKey string    `gorm:"not null"`
	SizeBytes  int64     `gorm:"not null"`
}

func (b *Build) BeforeCreate(_ *gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return nil
}
