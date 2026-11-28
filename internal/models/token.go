package models

import (
	"time"

	"github.com/google/uuid"
)

// APIToken keeps only the sha256 of the token; Prefix and LastFour are stored
// at creation because the hash cannot give them back. It belongs to either a
// user or a service account.
type APIToken struct {
	Base
	UserID           *uuid.UUID `gorm:"type:uuid;index;check:api_tokens_one_owner,(user_id IS NULL) <> (service_account_id IS NULL)" json:"user_id,omitempty"`
	ServiceAccountID *uuid.UUID `gorm:"type:uuid;index" json:"service_account_id,omitempty"`
	Name             string     `gorm:"not null" json:"name"`
	TokenHash        string     `gorm:"not null;uniqueIndex" json:"-"`
	Prefix           string     `gorm:"not null" json:"prefix"`
	LastFour         string     `gorm:"not null" json:"last_four"`
	// Tokens from before scopes get none and must be created again.
	Scopes     []string   `gorm:"serializer:json;not null;default:'[]'" json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}
