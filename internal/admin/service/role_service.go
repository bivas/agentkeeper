package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type roleService struct {
	roleRepo domain.RoleRepository
	logger   *zap.Logger
}

// NewRoleService creates a RoleService with the given dependencies.
func NewRoleService(
	roleRepo domain.RoleRepository,
	logger *zap.Logger,
) domain.RoleService {
	return &roleService{
		roleRepo: roleRepo,
		logger:   logger,
	}
}

func (s *roleService) Create(ctx context.Context, req domain.CreateRoleRequest) (*domain.Role, error) {
	role := &domain.Role{
		ID:   uuid.New(),
		Name: req.Name,
	}

	if err := role.Validate(); err != nil {
		return nil, err
	}

	if err := s.roleRepo.Create(ctx, role); err != nil {
		return nil, fmt.Errorf("create role: %w", err)
	}

	s.logger.Info("admin.role.created",
		zap.String("role_id", role.ID.String()),
		zap.String("name", role.Name),
	)

	return role, nil
}

func (s *roleService) List(ctx context.Context) ([]domain.Role, error) {
	return s.roleRepo.List(ctx)
}

func (s *roleService) Delete(ctx context.Context, id uuid.UUID) error {
	count, err := s.roleRepo.CountAssignments(ctx, id)
	if err != nil {
		return fmt.Errorf("count assignments: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("%w: role is assigned to %d client(s)", domain.ErrConflict, count)
	}

	if err := s.roleRepo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete role: %w", err)
	}

	s.logger.Info("admin.role.deleted",
		zap.String("role_id", id.String()),
	)

	return nil
}
