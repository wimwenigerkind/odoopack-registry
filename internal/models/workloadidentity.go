package models

import (
	"time"

	"github.com/google/uuid"
)

// WorkloadIdentityBinding lets a CI job act as the service account when its
// token comes from Provider, a provider name in the config, and its sub
// matches Subject.
type WorkloadIdentityBinding struct {
	Base
	ServiceAccountID uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_workload_identity_bindings_subject,priority:1" json:"service_account_id"`
	Provider         string     `gorm:"not null;uniqueIndex:idx_workload_identity_bindings_subject,priority:2" json:"provider"`
	Subject          string     `gorm:"not null;uniqueIndex:idx_workload_identity_bindings_subject,priority:3" json:"subject"`
	LastUsedAt       *time.Time `json:"last_used_at,omitempty"`
}
