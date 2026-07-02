// Package domain defines the core entities, value objects, validation rules,
// and interfaces for the session-manager service.
package domain

import (
	"regexp"
	"time"

	"github.com/google/uuid"
)

// SessionStatus represents the lifecycle state of a session.
type SessionStatus string

// Session status values.
const (
	SessionStatusActive  SessionStatus = "active"
	SessionStatusExpired SessionStatus = "expired"
	SessionStatusRevoked SessionStatus = "revoked"
)

var validSessionStatuses = map[SessionStatus]bool{
	SessionStatusActive:  true,
	SessionStatusExpired: true,
	SessionStatusRevoked: true,
}

// IsValidSessionStatus reports whether s is a known session status.
func IsValidSessionStatus(s SessionStatus) bool {
	return validSessionStatuses[s]
}

var hexPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Session represents a time-bounded authenticated context linking a client
// identity to a bearer token. Only the SHA-256 hash of the token is persisted.
type Session struct {
	ID             uuid.UUID
	ClientID       uuid.UUID
	TokenHash      string
	Status         SessionStatus
	CreatedAt      time.Time
	ExpiresAt      time.Time
	LastActivityAt time.Time
	RevokedAt      *time.Time
	RotatedAt      *time.Time
}

// Validate checks all Session business rules and returns a *ValidationError
// containing every detected violation (or nil).
func (s *Session) Validate() error {
	var fields []FieldError

	if s.ClientID == uuid.Nil {
		fields = append(fields, FieldError{Field: "clientId", Message: "must be a valid non-zero UUID"})
	}

	if s.TokenHash == "" {
		fields = append(fields, FieldError{Field: "tokenHash", Message: "must not be empty"})
	} else if !hexPattern.MatchString(s.TokenHash) {
		fields = append(fields, FieldError{Field: "tokenHash", Message: "must be exactly 64 hex characters"})
	}

	if !IsValidSessionStatus(s.Status) {
		fields = append(fields, FieldError{Field: "status", Message: "must be one of: active, expired, revoked"})
	}

	if !s.ExpiresAt.IsZero() && !s.CreatedAt.IsZero() && !s.ExpiresAt.After(s.CreatedAt) {
		fields = append(fields, FieldError{Field: "expiresAt", Message: "must be after createdAt"})
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}
