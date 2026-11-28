package models

import "time"

// ServiceAccount is a principal for a machine, such as a CI job. It stands on
// its own and may do what the groups it is in allow, so that it outlives the
// people who set it up. A suspended account keeps its tokens, but none of them
// works until it is resumed.
type ServiceAccount struct {
	Base
	Name        string     `gorm:"uniqueIndex;not null" json:"name"`
	SuspendedAt *time.Time `json:"suspended_at,omitempty"`
}
