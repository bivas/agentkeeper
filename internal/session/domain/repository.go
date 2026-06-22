package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SessionRepository defines persistence operations for Session entities.
type SessionRepository interface {
	Create(ctx context.Context, session *Session) error
	GetByID(ctx context.Context, id uuid.UUID) (*Session, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (*Session, error)
	UpdateLastActivity(ctx context.Context, id uuid.UUID, at time.Time) error
	RefreshExpiry(ctx context.Context, id uuid.UUID, newExpiresAt time.Time) error
	RevokeByClient(ctx context.Context, clientID uuid.UUID) ([]uuid.UUID, error)
	RevokeByID(ctx context.Context, id uuid.UUID) (*Session, bool, error)
	SweepExpired(ctx context.Context) ([]uuid.UUID, error)
	List(ctx context.Context, filter SessionFilter) (*SessionPage, error)
}

// CredentialRepository defines persistence operations for ClientCredential entities.
type CredentialRepository interface {
	Create(ctx context.Context, credential *ClientCredential) error
	GetActiveByClientID(ctx context.Context, clientID uuid.UUID) ([]ClientCredential, error)
	UpdateLastUsed(ctx context.Context, id uuid.UUID, at time.Time) error
}
