package models

import (
	"time"

	"github.com/google/uuid"
)

// APIToken keeps only the sha256 of the token; Prefix and LastFour are stored
// at creation because the hash cannot give them back.
type APIToken struct {
	Base
	UserID    uuid.UUID `gorm:"not null;index" json:"user_id"`
	Name      string    `gorm:"not null" json:"name"`
	TokenHash string    `gorm:"not null;uniqueIndex" json:"-"`
	Prefix    string    `gorm:"not null" json:"prefix"`
	LastFour  string    `gorm:"not null" json:"last_four"`
	// Tokens from before scopes get none and must be created again.
	Scopes     []string   `gorm:"serializer:json;not null;default:'[]'" json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}
