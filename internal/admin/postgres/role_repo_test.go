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

func newRoleRepo(t *testing.T, pool *pgxpool.Pool) *adminpg.RoleRepository {
	t.Helper()
	repo, err := adminpg.NewRoleRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func TestRoleRepository_SeedRoles(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	roles, err := repo.List(ctx)
	require.NoError(t, err)
	require.Len(t, roles, 3)

	names := make(map[string]bool)
	for _, r := range roles {
		names[r.Name] = true
	}
	assert.True(t, names["reader"])
	assert.True(t, names["writer"])
	assert.True(t, names["admin"])
}

func TestRoleRepository_Create(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	role := &domain.Role{
		ID:   uuid.New(),
		Name: "deployer",
	}
	err := repo.Create(ctx, role)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, role.ID)
	require.NoError(t, err)
	assert.Equal(t, "deployer", got.Name)
	assert.False(t, got.CreatedAt.IsZero())
}

func TestRoleRepository_Create_DuplicateName(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	role := &domain.Role{
		ID:   uuid.New(),
		Name: "reader",
	}
	err := repo.Create(ctx, role)
	assert.ErrorIs(t, err, domain.ErrConflict)
}

func TestRoleRepository_GetByID_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	_, err := repo.GetByID(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRoleRepository_Delete(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	role := &domain.Role{
		ID:   uuid.New(),
		Name: "ephemeral",
	}
	require.NoError(t, repo.Create(ctx, role))

	err := repo.Delete(ctx, role.ID)
	require.NoError(t, err)

	_, err = repo.GetByID(ctx, role.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRoleRepository_Delete_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	err := repo.Delete(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRoleRepository_CountAssignments(t *testing.T) {
	pool := setupTestDB(t)
	roleRepo := newRoleRepo(t, pool)
	clientRepo := newClientRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	role := &domain.Role{ID: uuid.New(), Name: "countable"}
	require.NoError(t, roleRepo.Create(ctx, role))

	count, err := roleRepo.CountAssignments(ctx, role.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "counter-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	require.NoError(t, crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     role.ID,
		AssignedBy: "test",
	}))

	count, err = roleRepo.CountAssignments(ctx, role.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestRoleRepository_List(t *testing.T) {
	pool := setupTestDB(t)
	repo := newRoleRepo(t, pool)
	ctx := context.Background()

	custom := &domain.Role{ID: uuid.New(), Name: "custom"}
	require.NoError(t, repo.Create(ctx, custom))

	roles, err := repo.List(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(roles), 4) // 3 seed + 1 custom
}
