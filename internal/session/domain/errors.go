package domain

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrNotFound indicates the requested entity does not exist.
	ErrNotFound = errors.New("not found")

	// ErrConflict indicates a uniqueness or state constraint violation.
	ErrConflict = errors.New("conflict")

	// ErrSessionExpired indicates the session has passed its expiry time.
	ErrSessionExpired = errors.New("session expired")

	// ErrSessionRevoked indicates the session was explicitly revoked.
	ErrSessionRevoked = errors.New("session revoked")

	// ErrUnauthorized indicates invalid credentials.
	ErrUnauthorized = errors.New("unauthorized")

	// ErrClientNotActive indicates the client is suspended or deleted in the
	// client registry and cannot create sessions.
	ErrClientNotActive = errors.New("client is not active")

	// ErrInfrastructure signals a database or external-system failure that is
	// NOT a domain constraint violation. Transport callers should return 503.
	ErrInfrastructure = errors.New("infrastructure error")

	// ErrKeyLimitReached indicates the per-client API key limit has been reached.
	ErrKeyLimitReached = errors.New("api key limit reached")

	// ErrKeyNotFound indicates the requested API key does not exist.
	ErrKeyNotFound = errors.New("api key not found")

	// ErrKeyRevoked indicates the API key has been revoked.
	ErrKeyRevoked = errors.New("api key revoked")
)

// FieldError describes a validation failure on a single field.
type FieldError struct {
	Field   string
	Message string
}

func (fe FieldError) Error() string {
	return fmt.Sprintf("%s: %s", fe.Field, fe.Message)
}

// ValidationError is a structured error containing one or more per-field failures.
type ValidationError struct {
	Fields []FieldError
}

func (ve *ValidationError) Error() string {
	msgs := make([]string, len(ve.Fields))
	for i, f := range ve.Fields {
		msgs[i] = f.Error()
	}
	return fmt.Sprintf("validation failed: %s", strings.Join(msgs, "; "))
}

// IsValidationError reports whether err (or any error in its chain) is a *ValidationError.
func IsValidationError(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve)
}

// NewValidationError creates a ValidationError from one or more FieldErrors.
func NewValidationError(fields ...FieldError) *ValidationError {
	return &ValidationError{Fields: fields}
}
