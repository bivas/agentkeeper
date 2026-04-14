package domain

import (
	"time"

	"github.com/google/uuid"
)

// CredentialStatus represents the lifecycle state of a client credential.
type CredentialStatus string

// Credential status values.
const (
	CredentialStatusActive  CredentialStatus = "active"
	CredentialStatusRevoked CredentialStatus = "revoked"
)

var validCredentialStatuses = map[CredentialStatus]bool{
	CredentialStatusActive:  true,
	CredentialStatusRevoked: true,
}

// IsValidCredentialStatus reports whether s is a known credential status.
func IsValidCredentialStatus(s CredentialStatus) bool {
	return validCredentialStatuses[s]
}

// ClientCredential represents a stored authentication credential for a client.
// The secret is stored as a bcrypt hash; the plaintext is never persisted.
type ClientCredential struct {
	ID         uuid.UUID
	ClientID   uuid.UUID
	SecretHash string
	Status     CredentialStatus
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// Validate checks all ClientCredential business rules and returns a
// *ValidationError containing every detected violation (or nil).
func (c *ClientCredential) Validate() error {
	var fields []FieldError

	if c.ClientID == uuid.Nil {
		fields = append(fields, FieldError{Field: "clientId", Message: "must be a valid non-zero UUID"})
	}

	if c.SecretHash == "" {
		fields = append(fields, FieldError{Field: "secretHash", Message: "must not be empty"})
	}

	if !IsValidCredentialStatus(c.Status) {
		fields = append(fields, FieldError{Field: "status", Message: "must be one of: active, revoked"})
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}
