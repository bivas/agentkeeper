package postgres

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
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
			`INSERT INTO sessions (id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at, rotated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			 RETURNING created_at`,
			s.ID, s.ClientID, s.TokenHash, string(s.Status),
			s.CreatedAt, s.ExpiresAt, s.LastActivityAt, s.RevokedAt, s.RotatedAt,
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
			`SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at, rotated_at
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
			`SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at, rotated_at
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

// RevokeByID revokes a single session by primary key. The returned bool is true
// when the session was already revoked before this call. Same-session revokes are
// serialized via a transaction-scoped advisory lock keyed on the session id.
func (r *SessionRepository) RevokeByID(ctx context.Context, id uuid.UUID) (*domain.Session, bool, error) {
	var s *domain.Session
	var alreadyRevoked bool
	err := r.inst.observe(ctx, "UPDATE", "sessions", func(ctx context.Context) error {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin tx: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		// Compute a stable 64-bit advisory lock key (FNV-1a) over the session id.
		// The FOR UPDATE row lock below is the correctness backstop; this advisory
		// lock serializes concurrent same-session revoke calls before they hit the row.
		h := fnv.New64a()
		_, _ = h.Write([]byte("session_revoke_" + id.String()))
		lockKey := int64(h.Sum64()) //nolint:gosec

		_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockKey)
		if err != nil {
			return fmt.Errorf("acquire advisory lock: %w", err)
		}

		row := tx.QueryRow(ctx,
			`SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at, rotated_at
			 FROM sessions WHERE id = $1 FOR UPDATE`,
			id,
		)
		existing, scanErr := scanSession(row)
		if scanErr != nil {
			return scanErr
		}

		if existing.Status == domain.SessionStatusRevoked {
			s = existing
			alreadyRevoked = true
			return tx.Commit(ctx)
		}

		row = tx.QueryRow(ctx,
			`UPDATE sessions SET status = 'revoked', revoked_at = now()
			 WHERE id = $1
			 RETURNING id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at, rotated_at`,
			id,
		)
		session, scanErr := scanSession(row)
		if scanErr != nil {
			return fmt.Errorf("revoke session by id: %w", scanErr)
		}
		s = session
		return tx.Commit(ctx)
	})
	return s, alreadyRevoked, err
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

// List returns a paginated slice of sessions matching the filter.
func (r *SessionRepository) List(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
	if filter.Limit <= 0 {
		filter.Limit = domain.DefaultPageSize
	}
	var page *domain.SessionPage
	err := r.inst.observe(ctx, "SELECT", "sessions", func(ctx context.Context) error {
		query, args := buildListQuery(filter)

		rows, err := r.pool.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("list sessions: %w", err)
		}
		defer rows.Close()

		var sessions []*domain.Session
		for rows.Next() {
			s, err := scanSession(rows)
			if err != nil {
				return fmt.Errorf("list sessions scan: %w", err)
			}
			sessions = append(sessions, s)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("list sessions rows: %w", err)
		}

		limit := filter.Limit
		var nextCursor *domain.SessionCursor
		if len(sessions) > limit {
			last := sessions[limit-1]
			nextCursor = &domain.SessionCursor{
				ClientID:  last.ClientID,
				CreatedAt: last.CreatedAt,
				ID:        last.ID,
			}
			sessions = sessions[:limit]
		}

		page = &domain.SessionPage{
			Sessions:   sessions,
			NextCursor: nextCursor,
		}
		return nil
	})
	return page, err
}

func buildListQuery(filter domain.SessionFilter) (string, []any) {
	args := []any{filter.Start, filter.End}
	query := `SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at, rotated_at
FROM sessions
WHERE created_at >= $1 AND created_at <= $2`

	argIdx := 3

	if filter.ClientID != nil {
		query += fmt.Sprintf(" AND client_id = $%d", argIdx)
		args = append(args, *filter.ClientID)
		argIdx++
	}

	if len(filter.Statuses) > 0 {
		statuses := make([]string, len(filter.Statuses))
		for i, s := range filter.Statuses {
			statuses[i] = string(s)
		}
		query += fmt.Sprintf(" AND status = ANY($%d::text[])", argIdx)
		args = append(args, statuses)
		argIdx++
	}

	if filter.Cursor != nil {
		query += fmt.Sprintf(` AND (
			(client_id > $%d)
			OR (client_id = $%d AND created_at < $%d)
			OR (client_id = $%d AND created_at = $%d AND id > $%d)
		)`, argIdx, argIdx, argIdx+1, argIdx, argIdx+1, argIdx+2)
		args = append(args, filter.Cursor.ClientID, filter.Cursor.CreatedAt, filter.Cursor.ID)
		argIdx += 3
	}

	query += fmt.Sprintf(" ORDER BY client_id ASC, created_at DESC, id ASC LIMIT $%d", argIdx)
	args = append(args, filter.Limit+1)

	return query, args
}

func scanSession(row pgx.Row) (*domain.Session, error) {
	var s domain.Session
	var status string

	err := row.Scan(&s.ID, &s.ClientID, &s.TokenHash, &status,
		&s.CreatedAt, &s.ExpiresAt, &s.LastActivityAt, &s.RevokedAt, &s.RotatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan session: %w", err)
	}
	s.Status = domain.SessionStatus(status)
	return &s, nil
}
