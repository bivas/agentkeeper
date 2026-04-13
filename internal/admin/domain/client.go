package domain

import (
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ClientStatus represents the lifecycle state of a client.
type ClientStatus string

// ClientStatus enum values.
const (
	ClientStatusActive    ClientStatus = "active"
	ClientStatusSuspended ClientStatus = "suspended"
	ClientStatusDeleted   ClientStatus = "deleted"
)

// validClientStatuses enumerates allowed ClientStatus values.
var validClientStatuses = map[ClientStatus]bool{
	ClientStatusActive:    true,
	ClientStatusSuspended: true,
	ClientStatusDeleted:   true,
}

// IsValidClientStatus reports whether s is a known client status.
func IsValidClientStatus(s ClientStatus) bool {
	return validClientStatuses[s]
}

const (
	maxDisplayNameLen = 256
	maxMetadataKeyLen = 64
	maxMetadataValLen = 1024
)

// Client represents a registered consumer of the secret management platform.
type Client struct {
	ID          uuid.UUID
	DisplayName string
	Status      ClientStatus
	Metadata    map[string]string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

// Validate checks all Client business rules and returns a *ValidationError
// containing every detected violation (or nil).
func (c *Client) Validate() error {
	var fields []FieldError

	if c.DisplayName == "" {
		fields = append(fields, FieldError{Field: "displayName", Message: "must not be empty"})
	} else if utf8.RuneCountInString(c.DisplayName) > maxDisplayNameLen {
		fields = append(fields, FieldError{Field: "displayName", Message: "must not exceed 256 characters"})
	}

	if !IsValidClientStatus(c.Status) {
		fields = append(fields, FieldError{Field: "status", Message: "must be one of: active, suspended, deleted"})
	}

	for k, v := range c.Metadata {
		if utf8.RuneCountInString(k) > maxMetadataKeyLen {
			fields = append(fields, FieldError{Field: "metadata.key", Message: "key must not exceed 64 characters"})
		}
		if utf8.RuneCountInString(v) > maxMetadataValLen {
			fields = append(fields, FieldError{Field: "metadata.value", Message: "value must not exceed 1024 characters"})
		}
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}
