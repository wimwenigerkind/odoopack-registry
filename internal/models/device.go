package models

import (
	"time"

	"github.com/google/uuid"
)

type DeviceState string

const (
	DevicePending  DeviceState = "pending"
	DeviceApproved DeviceState = "approved"
	DeviceDenied   DeviceState = "denied"
	DeviceRedeemed DeviceState = "redeemed"
)

// DeviceAuthorization is one RFC 8628 sign in of the CLI. Like APIToken it
// keeps only the sha256 of the device code. IntervalSeconds grows with every
// slow_down, since the client has to keep the longer interval from then on.
type DeviceAuthorization struct {
	Base
	DeviceCodeHash  string      `gorm:"not null;uniqueIndex" json:"-"`
	UserCode        string      `gorm:"not null;uniqueIndex" json:"user_code"`
	Scopes          []string    `gorm:"serializer:json;not null" json:"scopes"`
	ExpiresAt       time.Time   `gorm:"not null;index" json:"expires_at"`
	LastPolledAt    *time.Time  `json:"-"`
	IntervalSeconds int         `gorm:"not null" json:"-"`
	State           DeviceState `gorm:"not null;default:pending" json:"state"`
	UserID          *uuid.UUID  `gorm:"type:uuid" json:"-"`
}
