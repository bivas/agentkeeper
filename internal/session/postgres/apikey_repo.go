package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// APIKeyRepository implements domain.APIKeyRepository with PostgreSQL.
type APIKeyRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewAPIKeyRepository creates a new APIKeyRepository backed by the given pool.
func NewAPIKeyRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*APIKeyRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &APIKeyRepository{pool: pool, inst: inst}, nil
}

// Create persists a new API key row.
func (r *APIKeyRepository) Create(ctx context.Context, key *domain.APIKey) error {
	return r.inst.observe(ctx, "INSERT", "api_keys", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`INSERT INTO api_keys (id, client_id, key_hash, key_prefix, status, created_at, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 RETURNING created_at`,
			key.ID, key.ClientID, key.KeyHash, key.KeyPrefix, string(key.Status), key.CreatedAt, key.ExpiresAt,
		).Scan(&key.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert api key: %w", err)
		}
		return nil
	})
}

// CreateWithLimit atomically checks the active key count for the client and
// inserts the key only if the count is below maxActive. Uses a transaction
// with an advisory lock to prevent concurrent creations from exceeding the cap.
func (r *APIKeyRepository) CreateWithLimit(ctx context.Context, key *domain.APIKey, maxActive int) error {
	if maxActive <= 0 {
		return fmt.Errorf("maxActive must be positive, got %d", maxActive)
	}
	return r.inst.observe(ctx, "INSERT", "api_keys", func(ctx context.Context) error {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin tx: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		_, err = tx.Exec(ctx,
			`SELECT pg_advisory_xact_lock(hashtext('apikey_limit_' || $1::text))`,
			key.ClientID,
		)
		if err != nil {
			return fmt.Errorf("acquire advisory lock: %w", err)
		}

		var count int
		err = tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM api_keys WHERE client_id = $1 AND status = 'active'
			 AND (expires_at IS NULL OR expires_at > NOW())`,
			key.ClientID,
		).Scan(&count)
		if err != nil {
			return fmt.Errorf("count active keys in tx: %w", err)
		}
		if count >= maxActive {
			return domain.ErrKeyLimitReached
		}

		err = tx.QueryRow(ctx,
			`INSERT INTO api_keys (id, client_id, key_hash, key_prefix, status, created_at, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 RETURNING created_at`,
			key.ID, key.ClientID, key.KeyHash, key.KeyPrefix, string(key.Status), key.CreatedAt, key.ExpiresAt,
		).Scan(&key.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert api key: %w", err)
		}

		return tx.Commit(ctx)
	})
}

// GetByKeyHash retrieves an API key by its SHA-256 hash.
func (r *APIKeyRepository) GetByKeyHash(ctx context.Context, keyHash string) (*domain.APIKey, error) {
	var key domain.APIKey
	err := r.inst.observe(ctx, "SELECT", "api_keys", func(ctx context.Context) error {
		var status string
		err := r.pool.QueryRow(ctx,
			`SELECT id, client_id, key_hash, key_prefix, status, created_at, expires_at, revoked_at, last_validated_at
			 FROM api_keys
			 WHERE key_hash = $1`, keyHash,
		).Scan(&key.ID, &key.ClientID, &key.KeyHash, &key.KeyPrefix, &status,
			&key.CreatedAt, &key.ExpiresAt, &key.RevokedAt, &key.LastValidatedAt)
		if err != nil {
			if err == pgx.ErrNoRows {
				return domain.ErrKeyNotFound
			}
			return fmt.Errorf("select api key by hash: %w", err)
		}
		key.Status = domain.APIKeyStatus(status)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &key, nil
}

// ListByClientID returns all API keys for the given client, ordered by creation time.
func (r *APIKeyRepository) ListByClientID(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error) {
	var keys []domain.APIKey
	err := r.inst.observe(ctx, "SELECT", "api_keys", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT id, client_id, key_hash, key_prefix, status, created_at, expires_at, revoked_at, last_validated_at
			 FROM api_keys
			 WHERE client_id = $1
			 ORDER BY created_at`, clientID,
		)
		if err != nil {
			return fmt.Errorf("query api keys by client: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var k domain.APIKey
			var status string
			if err := rows.Scan(&k.ID, &k.ClientID, &k.KeyHash, &k.KeyPrefix, &status,
				&k.CreatedAt, &k.ExpiresAt, &k.RevokedAt, &k.LastValidatedAt); err != nil {
				return fmt.Errorf("scan api key: %w", err)
			}
			k.Status = domain.APIKeyStatus(status)
			keys = append(keys, k)
		}
		return rows.Err()
	})
	return keys, err
}

// Revoke sets an API key's status to revoked and records the revocation time.
// Returns the revoked key with updated fields for audit enrichment.
// Returns ErrKeyRevoked if the key is already revoked, ErrKeyNotFound if it
// does not exist.
func (r *APIKeyRepository) Revoke(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) (*domain.APIKey, error) {
	var key domain.APIKey
	err := r.inst.observe(ctx, "UPDATE", "api_keys", func(ctx context.Context) error {
		var status string
		err := r.pool.QueryRow(ctx,
			`UPDATE api_keys SET status = 'revoked', revoked_at = $1
			 WHERE id = $2 AND status = 'active'
			 RETURNING id, client_id, key_hash, key_prefix, status, created_at, expires_at, revoked_at, last_validated_at`,
			revokedAt, keyID,
		).Scan(&key.ID, &key.ClientID, &key.KeyHash, &key.KeyPrefix, &status,
			&key.CreatedAt, &key.ExpiresAt, &key.RevokedAt, &key.LastValidatedAt)
		if err != nil {
			if err == pgx.ErrNoRows {
				var existingStatus string
				checkErr := r.pool.QueryRow(ctx,
					`SELECT status FROM api_keys WHERE id = $1`, keyID,
				).Scan(&existingStatus)
				if checkErr != nil {
					if checkErr == pgx.ErrNoRows {
						return domain.ErrKeyNotFound
					}
					return fmt.Errorf("check existing key status: %w", checkErr)
				}
				if existingStatus == "revoked" {
					return domain.ErrKeyRevoked
				}
				return domain.ErrKeyNotFound
			}
			return fmt.Errorf("revoke api key: %w", err)
		}
		key.Status = domain.APIKeyStatus(status)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &key, nil
}

// CountActiveByClientID returns the number of active (non-revoked) API keys for a client.
func (r *APIKeyRepository) CountActiveByClientID(ctx context.Context, clientID uuid.UUID) (int, error) {
	var count int
	err := r.inst.observe(ctx, "SELECT", "api_keys", func(ctx context.Context) error {
		return r.pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM api_keys WHERE client_id = $1 AND status = 'active'
			 AND (expires_at IS NULL OR expires_at > NOW())`,
			clientID,
		).Scan(&count)
	})
	return count, err
}

// UpdateLastValidated updates the last_validated_at timestamp for an API key.
func (r *APIKeyRepository) UpdateLastValidated(ctx context.Context, keyID uuid.UUID, at time.Time) error {
	return r.inst.observe(ctx, "UPDATE", "api_keys", func(ctx context.Context) error {
		_, err := r.pool.Exec(ctx,
			`UPDATE api_keys SET last_validated_at = $1 WHERE id = $2`,
			at, keyID,
		)
		if err != nil {
			return fmt.Errorf("update last validated: %w", err)
		}
		return nil
	})
}
