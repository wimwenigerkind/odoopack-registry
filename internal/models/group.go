package models

import (
	"time"

	"github.com/google/uuid"
)

type Group struct {
	Base
	Name string `gorm:"uniqueIndex;not null" json:"name"`
}

type GroupMembership struct {
	GroupID   uuid.UUID `gorm:"primaryKey;type:uuid" json:"group_id"`
	UserID    uuid.UUID `gorm:"primaryKey;type:uuid" json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

// GroupServiceAccount puts a service account in a group, the way
// GroupMembership does for a user.
type GroupServiceAccount struct {
	GroupID          uuid.UUID `gorm:"primaryKey;type:uuid" json:"group_id"`
	ServiceAccountID uuid.UUID `gorm:"primaryKey;type:uuid" json:"service_account_id"`
	CreatedAt        time.Time `json:"created_at"`
}

// AddonRole is what a group may do with an addon. read downloads it; write
// also syncs it, builds a pinned reference on demand and sees build errors.
// Settings, visibility and deletion stay with the repository owner.
type AddonRole string

const (
	AddonRoleRead  AddonRole = "read"
	AddonRoleWrite AddonRole = "write"
)

type GroupAddonAccess struct {
	GroupID uuid.UUID `gorm:"primaryKey;type:uuid" json:"group_id"`
	AddonID uuid.UUID `gorm:"primaryKey;type:uuid" json:"addon_id"`
	// Grants from before roles could only read.
	Role      AddonRole `gorm:"not null;default:'read'" json:"role"`
	CreatedAt time.Time `json:"created_at"`
}
