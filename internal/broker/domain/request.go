// Package domain defines types, interfaces, and errors for the secret-broker service.
package domain

import (
	"errors"
	"time"
)

// AccessRequest is a normalized, transport-independent request for a secret.
type AccessRequest struct {
	SessionToken  string
	SecretPath    string
	CorrelationID string
}

// Validate checks that all required fields are present.
func (r AccessRequest) Validate() error {
	if r.SessionToken == "" {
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
