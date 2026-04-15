//go:build system

package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
)

func newAPIKeyRepo(t *testing.T, pool *pgxpool.Pool) *sessionpg.APIKeyRepository {
	t.Helper()
	repo, err := sessionpg.NewAPIKeyRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func makeAPIKey(clientID uuid.UUID) *domain.APIKey {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.APIKey{
		ID:        uuid.New(),
		ClientID:  clientID,
		KeyHash:   strings.Repeat("ab", 32),
		KeyPrefix: "abcdef01",
		Status:    domain.APIKeyStatusActive,
		CreatedAt: now,
	}
}

func TestAPIKeyRepository_Create(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	key := makeAPIKey(uuid.New())
	err := repo.Create(ctx, key)
	require.NoError(t, err)
	assert.False(t, key.CreatedAt.IsZero())
}

func TestAPIKeyRepository_Create_WithExpiry(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	clientID := uuid.New()
	key := makeAPIKey(clientID)
	exp := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Microsecond)
	key.ExpiresAt = &exp

	err := repo.Create(ctx, key)
	require.NoError(t, err)
}

func TestAPIKeyRepository_GetByKeyHash_Existing(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	key := makeAPIKey(uuid.New())
	require.NoError(t, repo.Create(ctx, key))

	found, err := repo.GetByKeyHash(ctx, key.KeyHash)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, key.ID, found.ID)
	assert.Equal(t, key.ClientID, found.ClientID)
	assert.Equal(t, key.KeyHash, found.KeyHash)
	assert.Equal(t, key.KeyPrefix, found.KeyPrefix)
	assert.Equal(t, domain.APIKeyStatusActive, found.Status)
}

func TestAPIKeyRepository_GetByKeyHash_Missing(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	_, err := repo.GetByKeyHash(ctx, strings.Repeat("ff", 32))
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound)
}

func TestAPIKeyRepository_ListByClientID(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	clientID := uuid.New()
	k1 := makeAPIKey(clientID)
	k1.KeyHash = strings.Repeat("a1", 32)
	k2 := makeAPIKey(clientID)
	k2.KeyHash = strings.Repeat("a2", 32)
	require.NoError(t, repo.Create(ctx, k1))
	require.NoError(t, repo.Create(ctx, k2))

	other := makeAPIKey(uuid.New())
	other.KeyHash = strings.Repeat("b1", 32)
	require.NoError(t, repo.Create(ctx, other))

	keys, err := repo.ListByClientID(ctx, clientID)
	require.NoError(t, err)
	assert.Len(t, keys, 2)
}

func TestAPIKeyRepository_ListByClientID_Empty(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	keys, err := repo.ListByClientID(ctx, uuid.New())
	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestAPIKeyRepository_Revoke(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	key := makeAPIKey(uuid.New())
	require.NoError(t, repo.Create(ctx, key))

	revokedAt := time.Now().UTC().Truncate(time.Microsecond)
	revoked, err := repo.Revoke(ctx, key.ID, revokedAt)
	require.NoError(t, err)
	require.NotNil(t, revoked)
	assert.Equal(t, key.ID, revoked.ID)
	assert.Equal(t, key.ClientID, revoked.ClientID)
	assert.Equal(t, key.KeyPrefix, revoked.KeyPrefix)
	assert.Equal(t, domain.APIKeyStatusRevoked, revoked.Status)
	require.NotNil(t, revoked.RevokedAt)
	assert.WithinDuration(t, revokedAt, *revoked.RevokedAt, time.Second)
}

func TestAPIKeyRepository_Revoke_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	_, err := repo.Revoke(ctx, uuid.New(), time.Now().UTC())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound)
}

func TestAPIKeyRepository_CountActiveByClientID(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	clientID := uuid.New()

	k1 := makeAPIKey(clientID)
	k1.KeyHash = strings.Repeat("c1", 32)
	k2 := makeAPIKey(clientID)
	k2.KeyHash = strings.Repeat("c2", 32)
	require.NoError(t, repo.Create(ctx, k1))
	require.NoError(t, repo.Create(ctx, k2))

	revokedKey := makeAPIKey(clientID)
	revokedKey.KeyHash = strings.Repeat("c3", 32)
	require.NoError(t, repo.Create(ctx, revokedKey))
	_, err := repo.Revoke(ctx, revokedKey.ID, time.Now().UTC())
	require.NoError(t, err)

	count, err := repo.CountActiveByClientID(ctx, clientID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestAPIKeyRepository_CountActiveByClientID_Zero(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	count, err := repo.CountActiveByClientID(ctx, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestAPIKeyRepository_UpdateLastValidated(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	key := makeAPIKey(uuid.New())
	require.NoError(t, repo.Create(ctx, key))

	validatedAt := time.Now().UTC().Truncate(time.Microsecond)
	err := repo.UpdateLastValidated(ctx, key.ID, validatedAt)
	require.NoError(t, err)

	found, err := repo.GetByKeyHash(ctx, key.KeyHash)
	require.NoError(t, err)
	require.NotNil(t, found.LastValidatedAt)
	assert.WithinDuration(t, validatedAt, *found.LastValidatedAt, time.Second)
}

func TestAPIKeyRepository_ExpiredKeyReturned(t *testing.T) {
	pool := setupTestDB(t)
	repo := newAPIKeyRepo(t, pool)
	ctx := context.Background()

	key := makeAPIKey(uuid.New())
	past := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Microsecond)
	key.ExpiresAt = &past
	key.CreatedAt = time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	require.NoError(t, repo.Create(ctx, key))

	found, err := repo.GetByKeyHash(ctx, key.KeyHash)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, key.ID, found.ID)
	require.NotNil(t, found.ExpiresAt)
	assert.True(t, found.ExpiresAt.Before(time.Now()), "expired key should still be returned by repo; service checks expiry")
}
