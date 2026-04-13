package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// ClientRoleRepository implements domain.ClientRoleRepository with PostgreSQL.
type ClientRoleRepository struct {
	pool *pgxpool.Pool
}

// NewClientRoleRepository creates a new ClientRoleRepository backed by the given pool.
func NewClientRoleRepository(pool *pgxpool.Pool) *ClientRoleRepository {
	return &ClientRoleRepository{pool: pool}
}

// Assign creates a client–role association, idempotently ignoring duplicates.
func (r *ClientRoleRepository) Assign(ctx context.Context, assignment *domain.ClientRoleAssignment) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO client_roles (client_id, role_id, assigned_by)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (client_id, role_id) DO NOTHING`,
		assignment.ClientID, assignment.RoleID, assignment.AssignedBy,
	)
	if err != nil {
		return fmt.Errorf("assign role: %w", err)
	}
	return nil
}

// Revoke removes a client–role association, returning ErrNotFound when absent.
func (r *ClientRoleRepository) Revoke(ctx context.Context, clientID, roleID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM client_roles WHERE client_id = $1 AND role_id = $2`,
		clientID, roleID,
	)
	if err != nil {
		return fmt.Errorf("revoke role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ListByClient returns all roles assigned to the given client, ordered by name.
func (r *ClientRoleRepository) ListByClient(ctx context.Context, clientID uuid.UUID) ([]domain.Role, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT r.id, r.name, r.created_at
		 FROM roles r
		 JOIN client_roles cr ON cr.role_id = r.id
		 WHERE cr.client_id = $1
		 ORDER BY r.name`, clientID,
	)
	if err != nil {
		return nil, fmt.Errorf("list client roles: %w", err)
	}
	defer rows.Close()

	var roles []domain.Role
	for rows.Next() {
		var role domain.Role
		if err := rows.Scan(&role.ID, &role.Name, &role.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}
