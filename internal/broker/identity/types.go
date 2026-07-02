// Package identity implements the caller identity source for MCP mode.
// It resolves an API key at startup, manages ephemeral sessions, and
// provides the current session context for each MCP request.
package identity

import (
	"context"
	"time"
)

// ResolvedKeyResult holds the response from the session-manager's
// POST /v1/api-keys/resolve endpoint.
type ResolvedKeyResult struct {
	ClientID     string
	ClientStatus string
	KeyID        string
	KeyPrefix    string
}

// SessionResult holds the response from the session-manager's
// POST /v1/sessions endpoint.
type SessionResult struct {
	SessionID string
	Token     string
	ExpiresAt time.Time
	ClientID  string
}

// SessionClient is the interface for the session-manager HTTP client methods
// required by the identity source: key resolution and session creation.
// A zero ttl in CreateSession means "use server default".
// An empty rotatesFromSessionID means this is an initial create, not a rotation successor.
type SessionClient interface {
	ResolveKey(ctx context.Context, rawKey string) (*ResolvedKeyResult, error)
	CreateSession(ctx context.Context, clientID, secret string, ttl time.Duration, rotatesFromSessionID string) (*SessionResult, error)
}

// Config holds configuration for the caller identity source.
type Config struct {
	RevalidationInterval time.Duration
	SessionTTL           time.Duration
	RotationThreshold    float64
}
