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

func newClientRoleRepo(t *testing.T, pool *pgxpool.Pool) *adminpg.ClientRoleRepository {
	t.Helper()
	repo, err := adminpg.NewClientRoleRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func TestClientRoleRepository_Assign(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "assign-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	readerRole := roles[0]

	err = crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     readerRole.ID,
		AssignedBy: "tester",
	})
	require.NoError(t, err)

	assigned, err := crRepo.ListByClient(ctx, client.ID)
	require.NoError(t, err)
	assert.Len(t, assigned, 1)
	assert.Equal(t, readerRole.Name, assigned[0].Name)
}

func TestClientRoleRepository_Assign_Idempotent(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "idempotent-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	role := roles[0]

	assignment := &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     role.ID,
		AssignedBy: "tester",
	}
	require.NoError(t, crRepo.Assign(ctx, assignment))
	err = crRepo.Assign(ctx, assignment)
	assert.NoError(t, err, "re-assigning the same role should be idempotent")

	assigned, err := crRepo.ListByClient(ctx, client.ID)
	require.NoError(t, err)
	assert.Len(t, assigned, 1)
}

func TestClientRoleRepository_Revoke(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "revoke-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	role := roles[0]

	require.NoError(t, crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     role.ID,
		AssignedBy: "tester",
	}))

	err = crRepo.Revoke(ctx, client.ID, role.ID)
	require.NoError(t, err)

	assigned, err := crRepo.ListByClient(ctx, client.ID)
	require.NoError(t, err)
	assert.Empty(t, assigned)
}

func TestClientRoleRepository_Revoke_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	err := crRepo.Revoke(ctx, uuid.New(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

// T199: Assign returns ErrClientNotActive when client is deleted.
func TestClientRoleRepository_Assign_DeletedClient_ReturnsNotActive(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "deleted-assign-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))
	require.NoError(t, clientRepo.Delete(ctx, client.ID))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	role := roles[0]

	err = crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     role.ID,
		AssignedBy: "tester",
	})
	assert.ErrorIs(t, err, domain.ErrClientNotActive)
}

// T199: Revoke returns ErrNotFound when client is deleted, because
// Delete cascade-purges associated client_roles.
func TestClientRoleRepository_Revoke_DeletedClient_ReturnsNotFound(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "deleted-revoke-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	role := roles[0]

	require.NoError(t, crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     role.ID,
		AssignedBy: "tester",
	}))

	require.NoError(t, clientRepo.Delete(ctx, client.ID))

	err = crRepo.Revoke(ctx, client.ID, role.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestClientRoleRepository_ListByClient_Empty(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "empty-roles-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	assigned, err := crRepo.ListByClient(ctx, client.ID)
	require.NoError(t, err)
	assert.Empty(t, assigned)
}
