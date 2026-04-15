//go:build system

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	adminpg "github.com/bivas/agentkeeper/internal/admin/postgres"
)

func newPathRuleRepo(t *testing.T, pool *pgxpool.Pool) *adminpg.PathRuleRepository {
	t.Helper()
	repo, err := adminpg.NewPathRuleRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func newTestClient(t *testing.T, repo domain.ClientRepository) *domain.Client {
	t.Helper()
	c := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "pr-client-" + uuid.New().String()[:8],
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(context.Background(), c))
	return c
}

func TestPathRuleRepository_Grant(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "payments/db-password",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "operator-1",
	}

	err := prRepo.Grant(ctx, rule)
	require.NoError(t, err)

	got, err := prRepo.GetByID(ctx, rule.ID)
	require.NoError(t, err)
	assert.Equal(t, rule.ID, got.ID)
	assert.Equal(t, client.ID, got.ClientID)
	assert.Equal(t, "payments/db-password", got.Pattern)
	assert.Equal(t, domain.PatternTypeExact, got.PatternType)
	assert.Equal(t, "allow", got.Effect)
	assert.Equal(t, "operator-1", got.CreatedBy)
	assert.False(t, got.CreatedAt.IsZero())
}

func TestPathRuleRepository_Grant_Wildcard(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "payments/*",
		PatternType: domain.PatternTypePrefixWildcard,
		Effect:      "allow",
		CreatedBy:   "operator-1",
	}

	require.NoError(t, prRepo.Grant(ctx, rule))

	got, err := prRepo.GetByID(ctx, rule.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.PatternTypePrefixWildcard, got.PatternType)
}

func TestPathRuleRepository_Revoke(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "secrets/api-key",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "operator-1",
	}
	require.NoError(t, prRepo.Grant(ctx, rule))

	err := prRepo.Revoke(ctx, rule.ID)
	require.NoError(t, err)

	_, err = prRepo.GetByID(ctx, rule.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestPathRuleRepository_Revoke_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	err := prRepo.Revoke(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestPathRuleRepository_ListByClient(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)

	rules := []domain.PathRule{
		{ID: uuid.New(), ClientID: client.ID, Pattern: "a/secret", PatternType: domain.PatternTypeExact, Effect: "allow", CreatedBy: "op"},
		{ID: uuid.New(), ClientID: client.ID, Pattern: "b/*", PatternType: domain.PatternTypePrefixWildcard, Effect: "allow", CreatedBy: "op"},
	}
	for i := range rules {
		require.NoError(t, prRepo.Grant(ctx, &rules[i]))
	}

	got, err := prRepo.ListByClient(ctx, client.ID)
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestPathRuleRepository_DuplicateConstraint(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "shared/secret",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "op",
	}
	require.NoError(t, prRepo.Grant(ctx, rule))

	dup := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "shared/secret",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "op",
	}
	err := prRepo.Grant(ctx, dup)
	assert.ErrorIs(t, err, domain.ErrConflict)
}

// T199: Grant returns ErrClientNotActive when client is deleted.
func TestPathRuleRepository_Grant_DeletedClient_ReturnsNotActive(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)
	require.NoError(t, clientRepo.Delete(ctx, client.ID))

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "deleted/secret",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "operator-1",
	}

	err := prRepo.Grant(ctx, rule)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)
}

// T199: Revoke returns ErrNotFound when client is deleted, because
// Delete cascade-purges associated path_rules.
func TestPathRuleRepository_Revoke_DeletedClient_ReturnsNotFound(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := newTestClient(t, clientRepo)

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "revoke-deleted/secret",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "operator-1",
	}
	require.NoError(t, prRepo.Grant(ctx, rule))

	require.NoError(t, clientRepo.Delete(ctx, client.ID))

	err := prRepo.Revoke(ctx, rule.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestPathRuleRepository_GetByID_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	_, err := prRepo.GetByID(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}
