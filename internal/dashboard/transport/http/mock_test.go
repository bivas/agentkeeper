package http

import (
	"context"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
)

// mockUsersService is a test double for UsersService.
type mockUsersService struct {
	listClientsFn       func(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error)
	getClientDetailFn   func(ctx context.Context, clientID string) (domain.ClientDetail, error)
	createClientFn      func(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error)
	deleteClientFn      func(ctx context.Context, clientID string) error
	assignRoleFn        func(ctx context.Context, clientID, roleID string) (domain.RoleAssignment, error)
	revokeRoleFn        func(ctx context.Context, clientID, roleID string) error
	grantPathRuleFn     func(ctx context.Context, clientID, pattern string) (domain.PathRuleCreated, error)
	revokePathRuleFn    func(ctx context.Context, clientID, ruleID string) error
	createAPIKeyFn      func(ctx context.Context, clientID string, expiresAt *string) (domain.ApiKeyCreated, error)
	revokeAPIKeyFn      func(ctx context.Context, keyID string) error
	createCredentialFn  func(ctx context.Context, clientID string) (domain.CredentialCreated, error)
	revokeAllSessionsFn func(ctx context.Context, clientID string) (domain.SessionsRevoked, error)
}

func (m *mockUsersService) ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
	if m.listClientsFn != nil {
		return m.listClientsFn(ctx, q)
	}
	return domain.ClientListPage{}, nil
}

func (m *mockUsersService) GetClientDetail(ctx context.Context, clientID string) (domain.ClientDetail, error) {
	if m.getClientDetailFn != nil {
		return m.getClientDetailFn(ctx, clientID)
	}
	return domain.ClientDetail{}, nil
}

func (m *mockUsersService) CreateClient(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error) {
	if m.createClientFn != nil {
		return m.createClientFn(ctx, displayName, metadata)
	}
	return domain.ClientCreated{}, nil
}

func (m *mockUsersService) DeleteClient(ctx context.Context, clientID string) error {
	if m.deleteClientFn != nil {
		return m.deleteClientFn(ctx, clientID)
	}
	return nil
}

func (m *mockUsersService) AssignRole(ctx context.Context, clientID, roleID string) (domain.RoleAssignment, error) {
	if m.assignRoleFn != nil {
		return m.assignRoleFn(ctx, clientID, roleID)
	}
	return domain.RoleAssignment{}, nil
}

func (m *mockUsersService) RevokeRole(ctx context.Context, clientID, roleID string) error {
	if m.revokeRoleFn != nil {
		return m.revokeRoleFn(ctx, clientID, roleID)
	}
	return nil
}

func (m *mockUsersService) GrantPathRule(ctx context.Context, clientID, pattern string) (domain.PathRuleCreated, error) {
	if m.grantPathRuleFn != nil {
		return m.grantPathRuleFn(ctx, clientID, pattern)
	}
	return domain.PathRuleCreated{}, nil
}

func (m *mockUsersService) RevokePathRule(ctx context.Context, clientID, ruleID string) error {
	if m.revokePathRuleFn != nil {
		return m.revokePathRuleFn(ctx, clientID, ruleID)
	}
	return nil
}

func (m *mockUsersService) CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (domain.ApiKeyCreated, error) {
	if m.createAPIKeyFn != nil {
		return m.createAPIKeyFn(ctx, clientID, expiresAt)
	}
	return domain.ApiKeyCreated{}, nil
}

func (m *mockUsersService) RevokeAPIKey(ctx context.Context, keyID string) error {
	if m.revokeAPIKeyFn != nil {
		return m.revokeAPIKeyFn(ctx, keyID)
	}
	return nil
}

func (m *mockUsersService) CreateCredential(ctx context.Context, clientID string) (domain.CredentialCreated, error) {
	if m.createCredentialFn != nil {
		return m.createCredentialFn(ctx, clientID)
	}
	return domain.CredentialCreated{}, nil
}

func (m *mockUsersService) RevokeAllSessions(ctx context.Context, clientID string) (domain.SessionsRevoked, error) {
	if m.revokeAllSessionsFn != nil {
		return m.revokeAllSessionsFn(ctx, clientID)
	}
	return domain.SessionsRevoked{}, nil
}
