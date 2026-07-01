package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ClientProfile is a read-side projection containing a client with its assigned
// roles and path rules.
type ClientProfile struct {
	Client    Client
	Roles     []Role
	PathRules []PathRule
}

// ListClientsQuery carries validated pagination and filter parameters for listing clients.
type ListClientsQuery struct {
	PageSize  int
	Cursor    *ClientCursor
	Offset    *int
	Statuses  []ClientStatus
	NameQuery string
	SortBy    string
	SortDir   string
}

// ClientCursor is an opaque ordering position for keyset pagination.
type ClientCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// ClientPage is a paginated result of client profiles.
type ClientPage struct {
	Clients    []ClientProfile
	NextCursor *ClientCursor
}

// ClientRepository defines persistence operations for Client entities.
type ClientRepository interface {
	Create(ctx context.Context, client *Client) error
	GetByID(ctx context.Context, id uuid.UUID) (*Client, error)
	GetProfile(ctx context.Context, id uuid.UUID) (*ClientProfile, error)
	List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)
	Delete(ctx context.Context, id uuid.UUID) error
	IsDisplayNameUnique(ctx context.Context, displayName string) (bool, error)
}

// RoleRepository defines persistence operations for Role entities.
type RoleRepository interface {
	Create(ctx context.Context, role *Role) error
	GetByID(ctx context.Context, id uuid.UUID) (*Role, error)
	List(ctx context.Context) ([]Role, error)
	Delete(ctx context.Context, id uuid.UUID) error
	CountAssignments(ctx context.Context, roleID uuid.UUID) (int, error)
}

// ClientRoleAssignment represents the assignment of a role to a client.
type ClientRoleAssignment struct {
	ClientID   uuid.UUID
	RoleID     uuid.UUID
	AssignedBy string
}

// PathRuleRepository defines persistence operations for PathRule entities.
type PathRuleRepository interface {
	Grant(ctx context.Context, rule *PathRule) error
	Revoke(ctx context.Context, id uuid.UUID) error
	ListByClient(ctx context.Context, clientID uuid.UUID) ([]PathRule, error)
	GetByID(ctx context.Context, id uuid.UUID) (*PathRule, error)
}

// ClientRoleRepository defines persistence operations for client-role assignments.
type ClientRoleRepository interface {
	Assign(ctx context.Context, assignment *ClientRoleAssignment) error
	Revoke(ctx context.Context, clientID, roleID uuid.UUID) error
	ListByClient(ctx context.Context, clientID uuid.UUID) ([]Role, error)
}
