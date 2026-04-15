package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// APIKeyService defines business operations for API key lifecycle management.
type APIKeyService interface {
	Create(ctx context.Context, clientID uuid.UUID, expiresAt *time.Time) (*APIKey, string, error)
	List(ctx context.Context, clientID uuid.UUID) ([]APIKey, error)
	Revoke(ctx context.Context, keyID uuid.UUID) error
	Resolve(ctx context.Context, rawKey string) (*ResolvedIdentity, error)
}

// APIKeyRepository defines persistence operations for APIKey entities.
type APIKeyRepository interface {
	Create(ctx context.Context, key *APIKey) error
	CreateWithLimit(ctx context.Context, key *APIKey, maxActive int) error
	GetByKeyHash(ctx context.Context, keyHash string) (*APIKey, error)
	ListByClientID(ctx context.Context, clientID uuid.UUID) ([]APIKey, error)
	Revoke(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) (*APIKey, error)
	CountActiveByClientID(ctx context.Context, clientID uuid.UUID) (int, error)
	UpdateLastValidated(ctx context.Context, keyID uuid.UUID, at time.Time) error
}
