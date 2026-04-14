package domain

import "context"

// SessionInfo is the validated session identity returned by the session-manager.
type SessionInfo struct {
	Valid    bool
	ClientID string
	Reason   string
}

// SessionValidator abstracts the session-manager's validate endpoint.
type SessionValidator interface {
	Validate(ctx context.Context, token string) (*SessionInfo, error)
}
