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

func newClientRepo(t *testing.T, pool *pgxpool.Pool) *adminpg.ClientRepository {
	t.Helper()
	repo, err := adminpg.NewClientRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func TestClientRepository_Create(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "test-client",
		Status:      domain.ClientStatusActive,
		Metadata:    map[string]string{"env": "test"},
	}

	err := repo.Create(ctx, client)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, client.ID)
	require.NoError(t, err)
	assert.Equal(t, client.ID, got.ID)
	assert.Equal(t, "test-client", got.DisplayName)
	assert.Equal(t, domain.ClientStatusActive, got.Status)
	assert.Equal(t, "test", got.Metadata["env"])
	assert.False(t, got.CreatedAt.IsZero())
	assert.False(t, got.UpdatedAt.IsZero())
	assert.Nil(t, got.DeletedAt)
}

func TestClientRepository_GetByID_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	_, err := repo.GetByID(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestClientRepository_GetProfile(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "profile-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, roles)
	readerRole := roles[0]

	require.NoError(t, crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     readerRole.ID,
		AssignedBy: "test",
	}))

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "secrets/db-pass",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "test",
	}
	require.NoError(t, prRepo.Grant(ctx, rule))

	profile, err := clientRepo.GetProfile(ctx, client.ID)
	require.NoError(t, err)
	assert.Equal(t, client.ID, profile.Client.ID)
	assert.Len(t, profile.Roles, 1)
	assert.Equal(t, readerRole.Name, profile.Roles[0].Name)
	assert.Len(t, profile.PathRules, 1)
	assert.Equal(t, "secrets/db-pass", profile.PathRules[0].Pattern)
}

func TestClientRepository_Delete(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "delete-me",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))

	err := repo.Delete(ctx, client.ID)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, client.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ClientStatusDeleted, got.Status)
	assert.NotNil(t, got.DeletedAt)
}

func TestClientRepository_Delete_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	err := repo.Delete(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestClientRepository_IsDisplayNameUnique(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	unique, err := repo.IsDisplayNameUnique(ctx, "unique-name")
	require.NoError(t, err)
	assert.True(t, unique)

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "unique-name",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))

	unique, err = repo.IsDisplayNameUnique(ctx, "unique-name")
	require.NoError(t, err)
	assert.False(t, unique)
}

// T097: Delete propagates infrastructure error from exists() call.
func TestClientRepository_Delete_PropagatesExistsError(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "exists-error-test",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))
	require.NoError(t, repo.Delete(ctx, client.ID))

	// Second delete on already-deleted client: UPDATE returns 0 rows,
	// exists() finds the client → should return nil (not ErrNotFound).
	err := repo.Delete(ctx, client.ID)
	assert.NoError(t, err, "second delete of already-deleted client should succeed")

	// Cancelled context: any DB query fails with context.Canceled,
	// verifying the error propagates rather than being silently swallowed.
	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	err = repo.Delete(cancelledCtx, uuid.New())
	require.Error(t, err, "should propagate DB error")
	assert.NotErrorIs(t, err, domain.ErrNotFound, "infra error must not be masked as ErrNotFound")
}

func TestClientRepository_UniqueNameConstraint_AllowsDeletedDuplicate(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	c1 := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "reusable-name",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, c1))
	require.NoError(t, repo.Delete(ctx, c1.ID))

	c2 := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "reusable-name",
		Status:      domain.ClientStatusActive,
	}
	err := repo.Create(ctx, c2)
	assert.NoError(t, err, "should allow creating a client with same name as a deleted client")
}
