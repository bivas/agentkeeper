package domain

import (
	"context"

	"github.com/google/uuid"
)

// CreateClientRequest carries validated input for client registration.
type CreateClientRequest struct {
	DisplayName string
	Metadata    map[string]string
}

// CreateRoleRequest carries validated input for role creation.
type CreateRoleRequest struct {
	Name string
}

// GrantPathRuleRequest carries validated input for granting a path rule.
type GrantPathRuleRequest struct {
	ClientID  uuid.UUID
	Pattern   string
	CreatedBy string
}

// AuthorizationResult is the outcome of an authorization check.
type AuthorizationResult struct {
	Allowed      bool
	MatchedRule  *PathRule
	DenialReason string
}

// ClientService defines business operations for client lifecycle management.
type ClientService interface {
	Create(ctx context.Context, req CreateClientRequest) (*Client, error)
	Get(ctx context.Context, id uuid.UUID) (*ClientProfile, error)
	List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)
	Delete(ctx context.Context, id uuid.UUID) error
	AssignRole(ctx context.Context, clientID, roleID uuid.UUID, assignedBy string) error
	RevokeRole(ctx context.Context, clientID, roleID uuid.UUID) error
	GrantPathRule(ctx context.Context, req GrantPathRuleRequest) (*PathRule, error)
	RevokePathRule(ctx context.Context, clientID, ruleID uuid.UUID) error
}

// RoleService defines business operations for role management.
type RoleService interface {
	Create(ctx context.Context, req CreateRoleRequest) (*Role, error)
	List(ctx context.Context) ([]Role, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// AuthorizationService defines the authorization check contract.
type AuthorizationService interface {
	CheckAuthorization(ctx context.Context, clientID uuid.UUID, path string) (*AuthorizationResult, error)
}

// AuditEmitter defines best-effort audit event emission.
// Emit is fire-and-forget: errors are handled internally via logging and
// metrics (FR-016, Board Q-5). Callers must not rely on error feedback.
type AuditEmitter interface {
	Emit(ctx context.Context, event AuditEvent)
}

// AuditEvent carries the data for a single audit event to be emitted.
type AuditEvent struct {
	Action     string
	ActorID    string
	ActorType  string
	ActorName  string
	TargetID   string
	TargetType string
	Result     string
	Metadata   map[string]string
}
