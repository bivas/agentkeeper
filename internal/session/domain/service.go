package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ValidationResult is the outcome of a session token validation.
type ValidationResult struct {
	Valid        bool
	SessionID    uuid.UUID
	ClientID     uuid.UUID
	Roles        []string
	Status       SessionStatus
	ExpiresAt    time.Time
	RemainingTTL time.Duration
	DenialReason string
}

// SessionService defines business operations for session lifecycle management.
type SessionService interface {
	Create(ctx context.Context, clientID uuid.UUID, secret string, ttl time.Duration, rotatesFrom uuid.UUID) (*Session, string, error)
	Validate(ctx context.Context, token string) (*ValidationResult, error)
	Refresh(ctx context.Context, sessionID uuid.UUID) (*Session, error)
	RevokeByClient(ctx context.Context, clientID uuid.UUID) (int, error)
	Revoke(ctx context.Context, sessionID uuid.UUID) (*Session, error)
	Get(ctx context.Context, sessionID uuid.UUID) (*Session, error)
	SweepExpired(ctx context.Context) (int, error)
	List(ctx context.Context, filter SessionFilter) (*SessionPage, error)
}

// Authenticator verifies client credentials against stored hashes.
type Authenticator interface {
	Authenticate(ctx context.Context, clientID uuid.UUID, secret string) error
}

// CredentialService encapsulates credential provisioning business logic.
type CredentialService interface {
	CreateCredential(ctx context.Context, clientID uuid.UUID) (*ClientCredential, string, error)
}

// RegistryClient represents the resolved client info from the client registry.
type RegistryClient struct {
	ID     uuid.UUID
	Status string
	Roles  []string
}

// ClientRegistryClient resolves client status and roles from the client
// registry service (client-admin).
type ClientRegistryClient interface {
	GetClient(ctx context.Context, clientID uuid.UUID) (*RegistryClient, error)
}

// CacheEntry holds denormalized session data for fast validation lookups.
type CacheEntry struct {
	TokenHash string
	SessionID uuid.UUID
	ClientID  uuid.UUID
	Roles     []string
	Status    SessionStatus
	ExpiresAt time.Time
	LoadedAt  time.Time
}

// SessionCache provides optional write-through caching for session validation.
type SessionCache interface {
	Get(tokenHash string) (*CacheEntry, bool)
	Store(entry *CacheEntry)
	InvalidateByClient(clientID uuid.UUID)
}

// AuditEmitter defines best-effort audit event emission.
type AuditEmitter interface {
	Emit(ctx context.Context, event AuditEvent)
}

// AuditEvent carries the data for a single audit event to be emitted.
type AuditEvent struct {
	Action     string
	ActorID    string
	ActorType  string
	ActorName  string
	TargetID   string
	TargetType string
	Result     string
	Metadata   map[string]string
}
