package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// CredentialRepository implements domain.CredentialRepository with PostgreSQL.
type CredentialRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewCredentialRepository creates a new CredentialRepository backed by the given pool.
func NewCredentialRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*CredentialRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &CredentialRepository{pool: pool, inst: inst}, nil
}

// Create persists a new ClientCredential row.
func (r *CredentialRepository) Create(ctx context.Context, c *domain.ClientCredential) error {
	return r.inst.observe(ctx, "INSERT", "client_credentials", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`INSERT INTO client_credentials (id, client_id, secret_hash, status)
			 VALUES ($1, $2, $3, $4)
			 RETURNING created_at`,
			c.ID, c.ClientID, c.SecretHash, string(c.Status),
		).Scan(&c.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert credential: %w", err)
		}
		return nil
	})
}

// GetActiveByClientID returns all active credentials for the given client.
func (r *CredentialRepository) GetActiveByClientID(ctx context.Context, clientID uuid.UUID) ([]domain.ClientCredential, error) {
	var creds []domain.ClientCredential
	err := r.inst.observe(ctx, "SELECT", "client_credentials", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT id, client_id, secret_hash, status, created_at, last_used_at
			 FROM client_credentials
			 WHERE client_id = $1 AND status = 'active'
			 ORDER BY created_at`, clientID,
		)
		if err != nil {
			return fmt.Errorf("query active credentials: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var c domain.ClientCredential
			var status string
			if err := rows.Scan(&c.ID, &c.ClientID, &c.SecretHash, &status, &c.CreatedAt, &c.LastUsedAt); err != nil {
				return fmt.Errorf("scan credential: %w", err)
			}
			c.Status = domain.CredentialStatus(status)
			creds = append(creds, c)
		}
		return rows.Err()
	})
	return creds, err
}

// UpdateLastUsed touches the last_used_at timestamp on a credential.
func (r *CredentialRepository) UpdateLastUsed(ctx context.Context, id uuid.UUID, at time.Time) error {
	return r.inst.observe(ctx, "UPDATE", "client_credentials", func(ctx context.Context) error {
		_, err := r.pool.Exec(ctx,
			`UPDATE client_credentials SET last_used_at = $1 WHERE id = $2`,
			at, id,
		)
		if err != nil {
			return fmt.Errorf("update last used: %w", err)
		}
		return nil
	})
}
