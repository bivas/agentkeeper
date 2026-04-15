// Package domain defines types, interfaces, and errors for the secret-broker service.
package domain

import (
	"errors"
	"time"
)

// AccessRequest is a normalized, transport-independent request for a secret.
// In HTTP mode, SessionToken is required. In MCP identity mode, IdentityMode
// is true and SessionToken is empty — the caller identity is provided via context.
type AccessRequest struct {
	SessionToken  string
	SecretPath    string
	CorrelationID string
	IdentityMode  bool
}

// Validate checks that all required fields are present.
// In identity mode, SessionToken is not required.
func (r AccessRequest) Validate() error {
	if !r.IdentityMode && r.SessionToken == "" {
		return errors.New("session token must not be empty")
	}
	if r.SecretPath == "" {
		return errors.New("secret path must not be empty")
	}
	return nil
}

// AccessResponse is the result of a successful secret access attempt.
type AccessResponse struct {
	Value         []byte
	CorrelationID string
	AccessedAt    time.Time
}
