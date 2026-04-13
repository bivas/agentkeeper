package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// PathRuleRepository implements domain.PathRuleRepository with PostgreSQL.
type PathRuleRepository struct {
	pool *pgxpool.Pool
}

// NewPathRuleRepository creates a new PathRuleRepository backed by the given pool.
func NewPathRuleRepository(pool *pgxpool.Pool) *PathRuleRepository {
	return &PathRuleRepository{pool: pool}
}

// Grant persists a new PathRule and populates its CreatedAt field.
func (r *PathRuleRepository) Grant(ctx context.Context, rule *domain.PathRule) error {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO path_rules (id, client_id, pattern, pattern_type, effect, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING created_at`,
		rule.ID, rule.ClientID, rule.Pattern, string(rule.PatternType),
		rule.Effect, rule.CreatedBy,
	).Scan(&rule.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: path rule %q already exists for client", domain.ErrConflict, rule.Pattern)
		}
		return fmt.Errorf("insert path rule: %w", err)
	}
	return nil
}

// Revoke deletes a PathRule by primary key, returning ErrNotFound when absent.
func (r *PathRuleRepository) Revoke(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM path_rules WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete path rule: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ListByClient returns all path rules for the given client, ordered by pattern.
func (r *PathRuleRepository) ListByClient(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, client_id, pattern, pattern_type, effect, created_at, created_by
		 FROM path_rules WHERE client_id = $1 ORDER BY pattern`, clientID,
	)
	if err != nil {
		return nil, fmt.Errorf("list path rules: %w", err)
	}
	defer rows.Close()

	var rules []domain.PathRule
	for rows.Next() {
		rule, err := scanPathRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, *rule)
	}
	return rules, rows.Err()
}

// GetByID retrieves a single PathRule by primary key.
func (r *PathRuleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.PathRule, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, client_id, pattern, pattern_type, effect, created_at, created_by
		 FROM path_rules WHERE id = $1`, id,
	)
	var pr domain.PathRule
	var pt string
	err := row.Scan(&pr.ID, &pr.ClientID, &pr.Pattern, &pt, &pr.Effect, &pr.CreatedAt, &pr.CreatedBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get path rule: %w", err)
	}
	pr.PatternType = domain.PatternType(pt)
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
