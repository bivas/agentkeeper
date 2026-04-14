package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func newTestRoleService(opts ...func(*roleServiceDeps)) *roleService {
	deps := &roleServiceDeps{
		roleRepo: &mockRoleRepository{},
		logger:   zap.NewNop(),
	}
	for _, o := range opts {
		o(deps)
	}
	return &roleService{
		roleRepo: deps.roleRepo,
		logger:   deps.logger,
	}
}

type roleServiceDeps struct {
	roleRepo domain.RoleRepository
	logger   *zap.Logger
}

func TestRoleService_Create_Success(t *testing.T) {
	svc := newTestRoleService()

	role, err := svc.Create(context.Background(), domain.CreateRoleRequest{
		Name: "deployer",
	})

	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, role.ID)
	assert.Equal(t, "deployer", role.Name)
}

func TestRoleService_Create_ValidationError(t *testing.T) {
	svc := newTestRoleService()

	_, err := svc.Create(context.Background(), domain.CreateRoleRequest{
		Name: "",
	})

	require.Error(t, err)
	assert.True(t, domain.IsValidationError(err))
}

func TestRoleService_Create_DuplicateName(t *testing.T) {
	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			createFn: func(_ context.Context, _ *domain.Role) error {
				return fmt.Errorf("%w: role name already exists", domain.ErrConflict)
			},
		}
	})

	_, err := svc.Create(context.Background(), domain.CreateRoleRequest{
		Name: "reader",
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrConflict))
}

func TestRoleService_Create_UppercaseRejected(t *testing.T) {
	svc := newTestRoleService()

	_, err := svc.Create(context.Background(), domain.CreateRoleRequest{
		Name: "Admin",
	})

	require.Error(t, err)
	assert.True(t, domain.IsValidationError(err))
}

func TestRoleService_List_Success(t *testing.T) {
	expected := []domain.Role{
		{ID: uuid.New(), Name: "admin"},
		{ID: uuid.New(), Name: "reader"},
		{ID: uuid.New(), Name: "writer"},
	}

	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			listFn: func(_ context.Context) ([]domain.Role, error) {
				return expected, nil
			},
		}
	})

	roles, err := svc.List(context.Background())
	require.NoError(t, err)
	assert.Equal(t, expected, roles)
}

func TestRoleService_List_Empty(t *testing.T) {
	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			listFn: func(_ context.Context) ([]domain.Role, error) {
				return nil, nil
			},
		}
	})

	roles, err := svc.List(context.Background())
	require.NoError(t, err)
	assert.Nil(t, roles)
}

func TestRoleService_Delete_Success(t *testing.T) {
	roleID := uuid.New()
	deleteCalled := false

	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			countAssignmentsFn: func(_ context.Context, _ uuid.UUID) (int, error) {
				return 0, nil
			},
			deleteFn: func(_ context.Context, id uuid.UUID) error {
				deleteCalled = true
				assert.Equal(t, roleID, id)
				return nil
			},
		}
	})

	err := svc.Delete(context.Background(), roleID)
	require.NoError(t, err)
	assert.True(t, deleteCalled)
}

func TestRoleService_Delete_HasAssignments(t *testing.T) {
	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			countAssignmentsFn: func(_ context.Context, _ uuid.UUID) (int, error) {
				return 3, nil
			},
		}
	})

	err := svc.Delete(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrConflict))
}

// --- T171: Bare error return wrapping ---

func TestRoleService_Create_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("connection refused")
	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			createFn: func(_ context.Context, _ *domain.Role) error {
				return repoErr
			},
		}
	})

	_, err := svc.Create(context.Background(), domain.CreateRoleRequest{Name: "deployer"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "create role")
}

func TestRoleService_Delete_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("disk full")
	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			countAssignmentsFn: func(_ context.Context, _ uuid.UUID) (int, error) {
				return 0, nil
			},
			deleteFn: func(_ context.Context, _ uuid.UUID) error {
				return repoErr
			},
		}
	})

	err := svc.Delete(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "delete role")
}

func TestRoleService_Delete_NotFound(t *testing.T) {
	svc := newTestRoleService(func(d *roleServiceDeps) {
		d.roleRepo = &mockRoleRepository{
			countAssignmentsFn: func(_ context.Context, _ uuid.UUID) (int, error) {
				return 0, nil
			},
			deleteFn: func(_ context.Context, _ uuid.UUID) error {
				return domain.ErrNotFound
			},
		}
	})

	err := svc.Delete(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrNotFound))
}
