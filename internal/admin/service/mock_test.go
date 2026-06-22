package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type mockClientRepository struct {
	createFn              func(ctx context.Context, client *domain.Client) error
	getByIDFn             func(ctx context.Context, id uuid.UUID) (*domain.Client, error)
	getProfileFn          func(ctx context.Context, id uuid.UUID) (*domain.ClientProfile, error)
	listFn                func(ctx context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error)
	deleteFn              func(ctx context.Context, id uuid.UUID) error
	isDisplayNameUniqueFn func(ctx context.Context, displayName string) (bool, error)
}

func (m *mockClientRepository) Create(ctx context.Context, client *domain.Client) error {
	if m.createFn != nil {
		return m.createFn(ctx, client)
	}
	return nil
}

func (m *mockClientRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Client, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}

func (m *mockClientRepository) GetProfile(ctx context.Context, id uuid.UUID) (*domain.ClientProfile, error) {
	if m.getProfileFn != nil {
		return m.getProfileFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}

func (m *mockClientRepository) List(ctx context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
	if m.listFn != nil {
		return m.listFn(ctx, q)
	}
	return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
}

func (m *mockClientRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockClientRepository) IsDisplayNameUnique(ctx context.Context, displayName string) (bool, error) {
	if m.isDisplayNameUniqueFn != nil {
		return m.isDisplayNameUniqueFn(ctx, displayName)
	}
	return true, nil
}

type mockRoleRepository struct {
	createFn           func(ctx context.Context, role *domain.Role) error
	getByIDFn          func(ctx context.Context, id uuid.UUID) (*domain.Role, error)
	listFn             func(ctx context.Context) ([]domain.Role, error)
	deleteFn           func(ctx context.Context, id uuid.UUID) error
	countAssignmentsFn func(ctx context.Context, roleID uuid.UUID) (int, error)
}

func (m *mockRoleRepository) Create(ctx context.Context, role *domain.Role) error {
	if m.createFn != nil {
		return m.createFn(ctx, role)
	}
	return nil
}

func (m *mockRoleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}

func (m *mockRoleRepository) List(ctx context.Context) ([]domain.Role, error) {
	if m.listFn != nil {
		return m.listFn(ctx)
	}
	return nil, nil
}

func (m *mockRoleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockRoleRepository) CountAssignments(ctx context.Context, roleID uuid.UUID) (int, error) {
	if m.countAssignmentsFn != nil {
		return m.countAssignmentsFn(ctx, roleID)
	}
	return 0, nil
}

type mockPathRuleRepository struct {
	grantFn        func(ctx context.Context, rule *domain.PathRule) error
	revokeFn       func(ctx context.Context, id uuid.UUID) error
	listByClientFn func(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error)
	getByIDFn      func(ctx context.Context, id uuid.UUID) (*domain.PathRule, error)
}

func (m *mockPathRuleRepository) Grant(ctx context.Context, rule *domain.PathRule) error {
	if m.grantFn != nil {
		return m.grantFn(ctx, rule)
	}
	return nil
}

func (m *mockPathRuleRepository) Revoke(ctx context.Context, id uuid.UUID) error {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, id)
	}
	return nil
}

func (m *mockPathRuleRepository) ListByClient(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error) {
	if m.listByClientFn != nil {
		return m.listByClientFn(ctx, clientID)
	}
	return nil, nil
}

func (m *mockPathRuleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.PathRule, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}

type mockClientRoleRepository struct {
	assignFn       func(ctx context.Context, assignment *domain.ClientRoleAssignment) error
	revokeFn       func(ctx context.Context, clientID, roleID uuid.UUID) error
	listByClientFn func(ctx context.Context, clientID uuid.UUID) ([]domain.Role, error)
}

func (m *mockClientRoleRepository) Assign(ctx context.Context, assignment *domain.ClientRoleAssignment) error {
	if m.assignFn != nil {
		return m.assignFn(ctx, assignment)
	}
	return nil
}

func (m *mockClientRoleRepository) Revoke(ctx context.Context, clientID, roleID uuid.UUID) error {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, clientID, roleID)
	}
	return nil
}

func (m *mockClientRoleRepository) ListByClient(ctx context.Context, clientID uuid.UUID) ([]domain.Role, error) {
	if m.listByClientFn != nil {
		return m.listByClientFn(ctx, clientID)
	}
	return nil, nil
}

type mockAuditEmitter struct {
	emitFn func(ctx context.Context, event domain.AuditEvent)
	events []domain.AuditEvent
}

func (m *mockAuditEmitter) Emit(ctx context.Context, event domain.AuditEvent) {
	m.events = append(m.events, event)
	if m.emitFn != nil {
		m.emitFn(ctx, event)
	}
}
