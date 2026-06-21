package http

import (
	"context"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type mockClientService struct {
	createFn     func(ctx context.Context, req domain.CreateClientRequest) (*domain.Client, error)
	getFn        func(ctx context.Context, id uuid.UUID) (*domain.ClientProfile, error)
	ListFunc     func(ctx context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error)
	deleteFn     func(ctx context.Context, id uuid.UUID) error
	assignRoleFn func(ctx context.Context, clientID, roleID uuid.UUID, assignedBy string) error
	revokeRoleFn func(ctx context.Context, clientID, roleID uuid.UUID) error
	grantPathFn  func(ctx context.Context, req domain.GrantPathRuleRequest) (*domain.PathRule, error)
	revokePathFn func(ctx context.Context, clientID, ruleID uuid.UUID) error
}

func (m *mockClientService) Create(ctx context.Context, req domain.CreateClientRequest) (*domain.Client, error) {
	if m.createFn != nil {
		return m.createFn(ctx, req)
	}
	return nil, nil
}

func (m *mockClientService) Get(ctx context.Context, id uuid.UUID) (*domain.ClientProfile, error) {
	if m.getFn != nil {
		return m.getFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}

func (m *mockClientService) List(ctx context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, q)
	}
	return nil, nil
}

func (m *mockClientService) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockClientService) AssignRole(ctx context.Context, clientID, roleID uuid.UUID, assignedBy string) error {
	if m.assignRoleFn != nil {
		return m.assignRoleFn(ctx, clientID, roleID, assignedBy)
	}
	return nil
}

func (m *mockClientService) RevokeRole(ctx context.Context, clientID, roleID uuid.UUID) error {
	if m.revokeRoleFn != nil {
		return m.revokeRoleFn(ctx, clientID, roleID)
	}
	return nil
}

func (m *mockClientService) GrantPathRule(ctx context.Context, req domain.GrantPathRuleRequest) (*domain.PathRule, error) {
	if m.grantPathFn != nil {
		return m.grantPathFn(ctx, req)
	}
	return nil, nil
}

func (m *mockClientService) RevokePathRule(ctx context.Context, clientID, ruleID uuid.UUID) error {
	if m.revokePathFn != nil {
		return m.revokePathFn(ctx, clientID, ruleID)
	}
	return nil
}

type mockRoleService struct {
	createFn func(ctx context.Context, req domain.CreateRoleRequest) (*domain.Role, error)
	listFn   func(ctx context.Context) ([]domain.Role, error)
	deleteFn func(ctx context.Context, id uuid.UUID) error
}

func (m *mockRoleService) Create(ctx context.Context, req domain.CreateRoleRequest) (*domain.Role, error) {
	if m.createFn != nil {
		return m.createFn(ctx, req)
	}
	return nil, nil
}

func (m *mockRoleService) List(ctx context.Context) ([]domain.Role, error) {
	if m.listFn != nil {
		return m.listFn(ctx)
	}
	return nil, nil
}

func (m *mockRoleService) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

type mockAuthorizationService struct {
	checkFn func(ctx context.Context, clientID uuid.UUID, path string) (*domain.AuthorizationResult, error)
}

func (m *mockAuthorizationService) CheckAuthorization(ctx context.Context, clientID uuid.UUID, path string) (*domain.AuthorizationResult, error) {
	if m.checkFn != nil {
		return m.checkFn(ctx, clientID, path)
	}
	return &domain.AuthorizationResult{Allowed: false, DenialReason: "no matching rule"}, nil
}
