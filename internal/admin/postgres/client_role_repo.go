package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// ClientRoleRepository implements domain.ClientRoleRepository with PostgreSQL.
type ClientRoleRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewClientRoleRepository creates a new ClientRoleRepository backed by the given pool.
func NewClientRoleRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*ClientRoleRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &ClientRoleRepository{pool: pool, inst: inst}, nil
}

// Assign creates a client–role association, idempotently ignoring duplicates.
func (r *ClientRoleRepository) Assign(ctx context.Context, assignment *domain.ClientRoleAssignment) error {
	return r.inst.observe(ctx, "INSERT", "client_roles", func(ctx context.Context) error {
		_, err := r.pool.Exec(ctx,
			`INSERT INTO client_roles (client_id, role_id, assigned_by)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (client_id, role_id) DO NOTHING`,
			assignment.ClientID, assignment.RoleID, assignment.AssignedBy,
		)
		if err != nil {
			if isForeignKeyViolation(err) {
				return fmt.Errorf("%w: referenced client or role does not exist", domain.ErrNotFound)
			}
			return fmt.Errorf("assign role: %w", err)
		}
		return nil
	})
}

// Revoke removes a client–role association, returning ErrNotFound when absent.
func (r *ClientRoleRepository) Revoke(ctx context.Context, clientID, roleID uuid.UUID) error {
	return r.inst.observe(ctx, "DELETE", "client_roles", func(ctx context.Context) error {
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
	})
}

// ListByClient returns all roles assigned to the given client, ordered by name.
func (r *ClientRoleRepository) ListByClient(ctx context.Context, clientID uuid.UUID) ([]domain.Role, error) {
	var roles []domain.Role
	err := r.inst.observe(ctx, "SELECT", "client_roles", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT r.id, r.name, r.created_at
			 FROM roles r
			 JOIN client_roles cr ON cr.role_id = r.id
			 WHERE cr.client_id = $1
			 ORDER BY r.name`, clientID,
		)
		if err != nil {
			return fmt.Errorf("list client roles: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var role domain.Role
			if err := rows.Scan(&role.ID, &role.Name, &role.CreatedAt); err != nil {
				return fmt.Errorf("scan role: %w", err)
			}
			roles = append(roles, role)
		}
		return rows.Err()
	})
	return roles, err
}
