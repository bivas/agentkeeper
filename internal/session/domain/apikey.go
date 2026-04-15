package domain

import (
	"time"

	"github.com/google/uuid"
)

// APIKeyStatus represents the lifecycle state of an API key.
type APIKeyStatus string

// API key status values.
const (
	APIKeyStatusActive  APIKeyStatus = "active"
	APIKeyStatusRevoked APIKeyStatus = "revoked"
)

var validAPIKeyStatuses = map[APIKeyStatus]bool{
	APIKeyStatusActive:  true,
	APIKeyStatusRevoked: true,
}

// IsValidAPIKeyStatus reports whether s is a known API key status.
func IsValidAPIKeyStatus(s APIKeyStatus) bool {
	return validAPIKeyStatuses[s]
}

// APIKey represents an opaque credential binding a pre-authenticated identity
// to an MCP server process. The key material is stored as a SHA-256 hash;
// the plaintext is returned once at creation and never persisted.
type APIKey struct {
	ID              uuid.UUID
	ClientID        uuid.UUID
	KeyHash         string
	KeyPrefix       string
	Status          APIKeyStatus
	CreatedAt       time.Time
	ExpiresAt       *time.Time
	RevokedAt       *time.Time
	LastValidatedAt *time.Time
}

// Validate checks all APIKey business rules and returns a *ValidationError
// containing every detected violation (or nil).
func (k *APIKey) Validate() error {
	var fields []FieldError

	if k.ClientID == uuid.Nil {
		fields = append(fields, FieldError{Field: "clientId", Message: "must be a valid non-zero UUID"})
	}

	if !hexPattern.MatchString(k.KeyHash) {
		fields = append(fields, FieldError{Field: "keyHash", Message: "must be exactly 64 hex characters"})
	}

	if len(k.KeyPrefix) != 8 {
		fields = append(fields, FieldError{Field: "keyPrefix", Message: "must be exactly 8 characters"})
	}

	if !IsValidAPIKeyStatus(k.Status) {
		fields = append(fields, FieldError{Field: "status", Message: "must be one of: active, revoked"})
	}

	if k.ExpiresAt != nil && !k.CreatedAt.IsZero() && !k.ExpiresAt.After(k.CreatedAt) {
		fields = append(fields, FieldError{Field: "expiresAt", Message: "must be after createdAt"})
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}

// ResolvedIdentity is the result of resolving an API key to a client identity.
type ResolvedIdentity struct {
	ClientID     uuid.UUID
	ClientStatus string
	KeyID        uuid.UUID
	KeyPrefix    string
}
