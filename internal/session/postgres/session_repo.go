package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// SessionRepository implements domain.SessionRepository with PostgreSQL.
type SessionRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewSessionRepository creates a new SessionRepository backed by the given pool.
func NewSessionRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*SessionRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &SessionRepository{pool: pool, inst: inst}, nil
}

// Create persists a new Session row.
func (r *SessionRepository) Create(ctx context.Context, s *domain.Session) error {
	return r.inst.observe(ctx, "INSERT", "sessions", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`INSERT INTO sessions (id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 RETURNING created_at`,
			s.ID, s.ClientID, s.TokenHash, string(s.Status),
			s.CreatedAt, s.ExpiresAt, s.LastActivityAt, s.RevokedAt,
		).Scan(&s.CreatedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: token hash already exists", domain.ErrConflict)
			}
			return fmt.Errorf("insert session: %w", err)
		}
		return nil
	})
}

// GetByID retrieves a Session by primary key.
func (r *SessionRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Session, error) {
	var s *domain.Session
	err := r.inst.observe(ctx, "SELECT", "sessions", func(ctx context.Context) error {
		row := r.pool.QueryRow(ctx,
			`SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at
			 FROM sessions WHERE id = $1`, id,
		)
		var err error
		s, err = scanSession(row)
		return err
	})
	return s, err
}

// GetByTokenHash retrieves a Session by its token hash (hot-path for validation).
func (r *SessionRepository) GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error) {
	var s *domain.Session
	err := r.inst.observe(ctx, "SELECT", "sessions", func(ctx context.Context) error {
		row := r.pool.QueryRow(ctx,
			`SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at
			 FROM sessions WHERE token_hash = $1`, tokenHash,
		)
		var err error
		s, err = scanSession(row)
		return err
	})
	return s, err
}

// UpdateLastActivity touches the last_activity_at timestamp.
func (r *SessionRepository) UpdateLastActivity(ctx context.Context, id uuid.UUID, at time.Time) error {
	return r.inst.observe(ctx, "UPDATE", "sessions", func(ctx context.Context) error {
		_, err := r.pool.Exec(ctx,
			`UPDATE sessions SET last_activity_at = $1 WHERE id = $2`,
			at, id,
		)
		if err != nil {
			return fmt.Errorf("update last activity: %w", err)
		}
		return nil
	})
}

// RefreshExpiry extends the session's expiry and updates last_activity_at.
func (r *SessionRepository) RefreshExpiry(ctx context.Context, id uuid.UUID, newExpiresAt time.Time) error {
	return r.inst.observe(ctx, "UPDATE", "sessions", func(ctx context.Context) error {
		_, err := r.pool.Exec(ctx,
			`UPDATE sessions SET expires_at = $1, last_activity_at = now() WHERE id = $2`,
			newExpiresAt, id,
		)
		if err != nil {
			return fmt.Errorf("refresh session expiry: %w", err)
		}
		return nil
	})
}

// RevokeByClient revokes all active sessions for the given client, returning
// the IDs of revoked sessions.
func (r *SessionRepository) RevokeByClient(ctx context.Context, clientID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.inst.observe(ctx, "UPDATE", "sessions", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`UPDATE sessions SET status = 'revoked', revoked_at = now()
			 WHERE client_id = $1 AND status = 'active'
			 RETURNING id`,
			clientID,
		)
		if err != nil {
			return fmt.Errorf("revoke sessions by client: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return fmt.Errorf("scan revoked session id: %w", err)
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	return ids, err
}

// RevokeByID revokes a single session by primary key.
func (r *SessionRepository) RevokeByID(ctx context.Context, id uuid.UUID) (*domain.Session, error) {
	var s *domain.Session
	err := r.inst.observe(ctx, "UPDATE", "sessions", func(ctx context.Context) error {
		row := r.pool.QueryRow(ctx,
			`UPDATE sessions SET status = 'revoked', revoked_at = now()
			 WHERE id = $1 AND status <> 'revoked'
			 RETURNING id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at`,
			id,
		)
		session, scanErr := scanSession(row)
		if scanErr == nil {
			s = session
			return nil
		}
		if !errors.Is(scanErr, domain.ErrNotFound) {
			return fmt.Errorf("revoke session by id: %w", scanErr)
		}

		existing, getErr := r.GetByID(ctx, id)
		if getErr != nil {
			return getErr
		}
		s = existing
		return nil
	})
	return s, err
}

// SweepExpired marks active sessions past their expiry as expired, returning
// the IDs of affected sessions.
func (r *SessionRepository) SweepExpired(ctx context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.inst.observe(ctx, "UPDATE", "sessions", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`UPDATE sessions SET status = 'expired'
			 WHERE status = 'active' AND expires_at < now()
			 RETURNING id`,
		)
		if err != nil {
			return fmt.Errorf("sweep expired sessions: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return fmt.Errorf("scan swept session id: %w", err)
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	return ids, err
}

func scanSession(row pgx.Row) (*domain.Session, error) {
	var s domain.Session
	var status string

	err := row.Scan(&s.ID, &s.ClientID, &s.TokenHash, &status,
		&s.CreatedAt, &s.ExpiresAt, &s.LastActivityAt, &s.RevokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan session: %w", err)
	}
	s.Status = domain.SessionStatus(status)
	return &s, nil
}
