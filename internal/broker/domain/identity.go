package domain

import (
	"time"

	"github.com/bivas/agentkeeper/pkg/secret"
)

// CallerIdentity holds the cached identity established at broker startup
// from API key resolution. It is immutable for the process lifetime.
type CallerIdentity struct {
	ClientID   string
	KeyID      string
	KeyPrefix  string
	ResolvedAt time.Time
}

// IdentitySource provides the caller's identity and current session context
// for MCP mode. The broker uses this to authenticate requests without
// per-call session token validation.
type IdentitySource interface {
	CurrentSession() (secret.SessionContext, error)
	CallerIdentity() CallerIdentity
	Close() error
}
