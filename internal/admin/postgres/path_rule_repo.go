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

// PathRuleRepository implements domain.PathRuleRepository with PostgreSQL.
type PathRuleRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewPathRuleRepository creates a new PathRuleRepository backed by the given pool.
func NewPathRuleRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*PathRuleRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &PathRuleRepository{pool: pool, inst: inst}, nil
}

// Grant persists a new PathRule and populates its CreatedAt field.
// A CTE with FOR UPDATE locks the client row before checking status,
// serializing with concurrent soft-deletes and eliminating the TOCTOU
// race between status check and mutation.
func (r *PathRuleRepository) Grant(ctx context.Context, rule *domain.PathRule) error {
	return r.inst.observe(ctx, "INSERT", "path_rules", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`WITH active_client AS (
				SELECT id FROM clients WHERE id = $2 AND status = 'active' FOR UPDATE
			)
			INSERT INTO path_rules (id, client_id, pattern, pattern_type, effect, created_by)
			SELECT $1, $2, $3, $4, $5, $6
			FROM active_client
			RETURNING created_at`,
			rule.ID, rule.ClientID, rule.Pattern, string(rule.PatternType),
			rule.Effect, rule.CreatedBy,
		).Scan(&rule.CreatedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: path rule %q already exists for client", domain.ErrConflict, rule.Pattern)
			}
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrClientNotActive
			}
			if isForeignKeyViolation(err) {
				return fmt.Errorf("%w: referenced client does not exist", domain.ErrNotFound)
			}
			return fmt.Errorf("insert path rule: %w", err)
		}
		return nil
	})
}

// Revoke deletes a PathRule by primary key. The DELETE uses a USING JOIN
// to atomically verify the owning client is active, preventing revocations
// on deleted clients.
func (r *PathRuleRepository) Revoke(ctx context.Context, id uuid.UUID) error {
	return r.inst.observe(ctx, "DELETE", "path_rules", func(ctx context.Context) error {
		tag, err := r.pool.Exec(ctx,
			`DELETE FROM path_rules pr
			 USING clients c
			 WHERE pr.id = $1
			   AND c.id = pr.client_id AND c.status = 'active'`,
			id,
		)
		if err != nil {
			return fmt.Errorf("delete path rule: %w", err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := r.pool.QueryRow(ctx,
				`SELECT EXISTS(SELECT 1 FROM path_rules WHERE id = $1)`,
				id,
			).Scan(&exists); err != nil {
				return fmt.Errorf("revoke path rule disambiguation: %w", err)
			}
			if exists {
				return domain.ErrClientNotActive
			}
			return domain.ErrNotFound
		}
		return nil
	})
}

// ListByClient returns all path rules for the given client, ordered by pattern.
func (r *PathRuleRepository) ListByClient(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error) {
	var rules []domain.PathRule
	err := r.inst.observe(ctx, "SELECT", "path_rules", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT id, client_id, pattern, pattern_type, effect, created_at, created_by
			 FROM path_rules WHERE client_id = $1 ORDER BY pattern`, clientID,
		)
		if err != nil {
			return fmt.Errorf("list path rules: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			rule, err := scanPathRule(rows)
			if err != nil {
				return err
			}
			rules = append(rules, *rule)
		}
		return rows.Err()
	})
	return rules, err
}

// GetByID retrieves a single PathRule by primary key.
func (r *PathRuleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.PathRule, error) {
	var pr domain.PathRule
	err := r.inst.observe(ctx, "SELECT", "path_rules", func(ctx context.Context) error {
		var pt string
		err := r.pool.QueryRow(ctx,
			`SELECT id, client_id, pattern, pattern_type, effect, created_at, created_by
			 FROM path_rules WHERE id = $1`, id,
		).Scan(&pr.ID, &pr.ClientID, &pr.Pattern, &pt, &pr.Effect, &pr.CreatedAt, &pr.CreatedBy)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrNotFound
			}
			return fmt.Errorf("get path rule: %w", err)
		}
		pr.PatternType = domain.PatternType(pt)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &pr, nil
}

func scanPathRule(rows pgx.Rows) (*domain.PathRule, error) {
	var pr domain.PathRule
	var pt string
	if err := rows.Scan(&pr.ID, &pr.ClientID, &pr.Pattern, &pt, &pr.Effect, &pr.CreatedAt, &pr.CreatedBy); err != nil {
		return nil, fmt.Errorf("scan path rule: %w", err)
	}
	pr.PatternType = domain.PatternType(pt)
	return &pr, nil
}
