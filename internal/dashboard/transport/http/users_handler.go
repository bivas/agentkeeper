package http

import (
	"context"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
)

// UsersService is the application seam consumed by Users HTTP handlers.
type UsersService interface {
	ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error)
	GetClientDetail(ctx context.Context, clientID string) (domain.ClientDetail, error)
	CreateClient(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error)
	DeleteClient(ctx context.Context, clientID string) error
	AssignRole(ctx context.Context, clientID, roleID string) (domain.RoleAssignment, error)
	RevokeRole(ctx context.Context, clientID, roleID string) error
	GrantPathRule(ctx context.Context, clientID, pattern string) (domain.PathRuleCreated, error)
	RevokePathRule(ctx context.Context, clientID, ruleID string) error
	CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (domain.ApiKeyCreated, error)
	RevokeAPIKey(ctx context.Context, keyID string) error
	CreateCredential(ctx context.Context, clientID string) (domain.CredentialCreated, error)
	RevokeAllSessions(ctx context.Context, clientID string) (domain.SessionsRevoked, error)
}

// UsersHandler serves /api/users/* routes.
type UsersHandler struct {
	svc UsersService
}

// NewUsersHandler constructs a UsersHandler backed by the given service.
func NewUsersHandler(svc UsersService) *UsersHandler {
	return &UsersHandler{svc: svc}
}
