//go:build system

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
)

func newCredentialRepo(t *testing.T, pool *pgxpool.Pool) *sessionpg.CredentialRepository {
	t.Helper()
	repo, err := sessionpg.NewCredentialRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func makeCredential(clientID uuid.UUID) *domain.ClientCredential {
	return &domain.ClientCredential{
		ID:         uuid.New(),
		ClientID:   clientID,
		SecretHash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
		Status:     domain.CredentialStatusActive,
	}
}

func TestCredentialRepository_Create(t *testing.T) {
	pool := setupTestDB(t)
	repo := newCredentialRepo(t, pool)
	ctx := context.Background()

	cred := makeCredential(uuid.New())
	err := repo.Create(ctx, cred)
	require.NoError(t, err)
	assert.False(t, cred.CreatedAt.IsZero())
}

func TestCredentialRepository_GetActiveByClientID(t *testing.T) {
	pool := setupTestDB(t)
	repo := newCredentialRepo(t, pool)
	ctx := context.Background()

	clientID := uuid.New()

	active := makeCredential(clientID)
	require.NoError(t, repo.Create(ctx, active))

	revoked := makeCredential(clientID)
	revoked.Status = domain.CredentialStatusRevoked
	require.NoError(t, repo.Create(ctx, revoked))

	otherClient := makeCredential(uuid.New())
	require.NoError(t, repo.Create(ctx, otherClient))

	creds, err := repo.GetActiveByClientID(ctx, clientID)
	require.NoError(t, err)
	assert.Len(t, creds, 1)
	assert.Equal(t, active.ID, creds[0].ID)
	assert.Equal(t, domain.CredentialStatusActive, creds[0].Status)
}

func TestCredentialRepository_GetActiveByClientID_None(t *testing.T) {
	pool := setupTestDB(t)
	repo := newCredentialRepo(t, pool)
	ctx := context.Background()

	creds, err := repo.GetActiveByClientID(ctx, uuid.New())
	require.NoError(t, err)
	assert.Empty(t, creds)
}

func TestCredentialRepository_UpdateLastUsed(t *testing.T) {
	pool := setupTestDB(t)
	repo := newCredentialRepo(t, pool)
	ctx := context.Background()

	cred := makeCredential(uuid.New())
	require.NoError(t, repo.Create(ctx, cred))

	usedAt := time.Now().UTC().Truncate(time.Microsecond)
	err := repo.UpdateLastUsed(ctx, cred.ID, usedAt)
	require.NoError(t, err)

	creds, err := repo.GetActiveByClientID(ctx, cred.ClientID)
	require.NoError(t, err)
	require.Len(t, creds, 1)
	require.NotNil(t, creds[0].LastUsedAt)
	assert.WithinDuration(t, usedAt, *creds[0].LastUsedAt, time.Second)
}
