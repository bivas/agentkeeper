package domain

import (
	"context"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// ClientAdminPort fans out to client-admin for Users slice operations.
type ClientAdminPort interface {
	ListClients(ctx context.Context, q ListClientsQuery) (ClientListPage, error)
	GetClientProfile(ctx context.Context, clientID string) (ClientProfile, error)
	CreateClient(ctx context.Context, displayName string, metadata map[string]string) (ClientCreated, error)
	DeleteClient(ctx context.Context, clientID string) error
	AssignRole(ctx context.Context, clientID, roleID, assignedBy string) (RoleAssignment, error)
	RevokeRole(ctx context.Context, clientID, roleID string) error
	GrantPathRule(ctx context.Context, clientID, pattern, createdBy string) (PathRuleCreated, error)
	RevokePathRule(ctx context.Context, clientID, ruleID string) error
}

// SessionManagerPort fans out to session-manager for Users slice operations.
type SessionManagerPort interface {
	ListAPIKeys(ctx context.Context, clientID string) ([]ApiKeySummary, error)
	CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (ApiKeyCreated, error)
	RevokeAPIKey(ctx context.Context, keyID string) error
	CreateCredential(ctx context.Context, clientID string) (CredentialCreated, error)
	CountActiveSessions(ctx context.Context, clientID string) (count int, capped bool, err error)
	RevokeClientSessions(ctx context.Context, clientID string) (SessionsRevoked, error)
}

// AuditEmitter emits operator-intent audit events on a best-effort basis.
type AuditEmitter interface {
	Emit(ctx context.Context, event audit.Event)
}
