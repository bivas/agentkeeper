package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// RoleRepository implements domain.RoleRepository with PostgreSQL.
type RoleRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewRoleRepository creates a new RoleRepository backed by the given pool.
func NewRoleRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*RoleRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &RoleRepository{pool: pool, inst: inst}, nil
}

// Create persists a new Role and populates its CreatedAt field.
func (r *RoleRepository) Create(ctx context.Context, role *domain.Role) error {
	return r.inst.observe(ctx, "INSERT", "roles", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`INSERT INTO roles (id, name) VALUES ($1, $2) RETURNING created_at`,
			role.ID, role.Name,
		).Scan(&role.CreatedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: role name %q already exists", domain.ErrConflict, role.Name)
			}
			return fmt.Errorf("insert role: %w", err)
		}
		return nil
	})
}

// GetByID retrieves a single Role by primary key.
func (r *RoleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	var role domain.Role
	err := r.inst.observe(ctx, "SELECT", "roles", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`SELECT id, name, created_at FROM roles WHERE id = $1`, id,
		).Scan(&role.ID, &role.Name, &role.CreatedAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("get role: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &role, nil
}

// List returns all roles ordered by name.
func (r *RoleRepository) List(ctx context.Context) ([]domain.Role, error) {
	var roles []domain.Role
	err := r.inst.observe(ctx, "SELECT", "roles", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT id, name, created_at FROM roles ORDER BY name`,
		)
		if err != nil {
			return fmt.Errorf("list roles: %w", err)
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

// Delete removes a Role by primary key, returning ErrNotFound when absent.
func (r *RoleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.inst.observe(ctx, "DELETE", "roles", func(ctx context.Context) error {
		tag, err := r.pool.Exec(ctx, `DELETE FROM roles WHERE id = $1`, id)
		if err != nil {
			return fmt.Errorf("delete role: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		return nil
	})
}

// CountAssignments returns how many clients currently hold the given role.
func (r *RoleRepository) CountAssignments(ctx context.Context, roleID uuid.UUID) (int, error) {
	var count int
	err := r.inst.observe(ctx, "SELECT", "client_roles", func(ctx context.Context) error {
		return r.pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM client_roles WHERE role_id = $1`, roleID,
		).Scan(&count)
	})
	if err != nil {
		return 0, fmt.Errorf("count role assignments: %w", err)
	}
	return count, nil
}
