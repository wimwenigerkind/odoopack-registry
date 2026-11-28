package models

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	Base
	Username     string     `json:"username"`
	Email        string     `gorm:"index" json:"email,omitempty"`
	IsAdmin      bool       `gorm:"not null;default:false" json:"is_admin"`
	DisabledAt   *time.Time `json:"disabled_at,omitempty"`
	Identities   []Identity `json:"identities,omitempty"`
	GravatarHash string     `gorm:"-" json:"gravatar_hash,omitempty"`
}

type Identity struct {
	Base
	Subject  string    `gorm:"not null;uniqueIndex:idx_provider_subject" json:"-"`
	Provider string    `gorm:"not null;uniqueIndex:idx_provider_subject" json:"provider"`
	UserID   uuid.UUID `gorm:"not null;index" json:"user_id"`
	User     User      `json:"-"`
}
