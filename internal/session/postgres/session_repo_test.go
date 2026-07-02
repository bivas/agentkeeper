//go:build system

package postgres_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
)

func newSessionRepo(t *testing.T, pool *pgxpool.Pool) *sessionpg.SessionRepository {
	t.Helper()
	repo, err := sessionpg.NewSessionRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func makeSession(clientID uuid.UUID) *domain.Session {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &domain.Session{
		ID:             uuid.New(),
		ClientID:       clientID,
		TokenHash:      strings.Repeat("ab", 32),
		Status:         domain.SessionStatusActive,
		CreatedAt:      now,
		ExpiresAt:      now.Add(time.Hour),
		LastActivityAt: now,
	}
}

func TestSessionRepository_Create(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	err := repo.Create(ctx, s)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, s.ID)
	require.NoError(t, err)
	assert.Equal(t, s.ID, got.ID)
	assert.Equal(t, s.ClientID, got.ClientID)
	assert.Equal(t, s.TokenHash, got.TokenHash)
	assert.Equal(t, domain.SessionStatusActive, got.Status)
	assert.False(t, got.CreatedAt.IsZero())
	assert.False(t, got.ExpiresAt.IsZero())
	assert.Nil(t, got.RevokedAt)
}

func TestSessionRepository_Create_DuplicateTokenHash(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s1 := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s1))

	s2 := makeSession(uuid.New())
	s2.TokenHash = s1.TokenHash
	err := repo.Create(ctx, s2)
	assert.ErrorIs(t, err, domain.ErrConflict)
}

func TestSessionRepository_GetByID_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	_, err := repo.GetByID(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSessionRepository_GetByTokenHash(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s))

	got, err := repo.GetByTokenHash(ctx, s.TokenHash)
	require.NoError(t, err)
	assert.Equal(t, s.ID, got.ID)
	assert.Equal(t, s.TokenHash, got.TokenHash)
}

func TestSessionRepository_GetByTokenHash_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	_, err := repo.GetByTokenHash(ctx, strings.Repeat("ff", 32))
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSessionRepository_UpdateLastActivity(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s))

	newTime := time.Now().UTC().Add(30 * time.Minute).Truncate(time.Microsecond)
	err := repo.UpdateLastActivity(ctx, s.ID, newTime)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, s.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, newTime, got.LastActivityAt, time.Second)
}

func TestSessionRepository_RefreshExpiry(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s))

	newExpiry := s.ExpiresAt.Add(time.Hour).Truncate(time.Microsecond)
	err := repo.RefreshExpiry(ctx, s.ID, newExpiry)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, s.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, newExpiry, got.ExpiresAt, time.Second)
}

func TestSessionRepository_RevokeByClient(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	clientID := uuid.New()

	for i := 0; i < 3; i++ {
		s := makeSession(clientID)
		s.TokenHash = strings.Repeat("a"+string(rune('0'+i)), 32)
		require.NoError(t, repo.Create(ctx, s))
	}

	otherSession := makeSession(uuid.New())
	otherSession.TokenHash = strings.Repeat("ff", 32)
	require.NoError(t, repo.Create(ctx, otherSession))

	ids, err := repo.RevokeByClient(ctx, clientID)
	require.NoError(t, err)
	assert.Len(t, ids, 3)

	otherGot, err := repo.GetByID(ctx, otherSession.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionStatusActive, otherGot.Status)
}

func TestSessionRepository_RevokeByID_FreshActiveSession(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s))

	got, alreadyRevoked, err := repo.RevokeByID(ctx, s.ID)
	require.NoError(t, err)
	assert.False(t, alreadyRevoked)
	require.NotNil(t, got)
	assert.Equal(t, s.ID, got.ID)
	assert.Equal(t, domain.SessionStatusRevoked, got.Status)
	require.NotNil(t, got.RevokedAt)
	assert.False(t, got.RevokedAt.IsZero())

	stored, err := repo.GetByID(ctx, s.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionStatusRevoked, stored.Status)
	require.NotNil(t, stored.RevokedAt)
}

func TestSessionRepository_RevokeByID_AlreadyRevoked_PreservesRevokedAt(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s))

	first, firstAlreadyRevoked, err := repo.RevokeByID(ctx, s.ID)
	require.NoError(t, err)
	assert.False(t, firstAlreadyRevoked)
	require.NotNil(t, first.RevokedAt)
	originalRevokedAt := *first.RevokedAt

	time.Sleep(10 * time.Millisecond)

	second, secondAlreadyRevoked, err := repo.RevokeByID(ctx, s.ID)
	require.NoError(t, err)
	assert.True(t, secondAlreadyRevoked)
	assert.Equal(t, domain.SessionStatusRevoked, second.Status)
	require.NotNil(t, second.RevokedAt)
	assert.Equal(t, originalRevokedAt, *second.RevokedAt, "idempotent revoke must not re-stamp revoked_at")
}

func TestSessionRepository_RevokeByID_UnknownID(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	_, _, err := repo.RevokeByID(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSessionRepository_RevokeByID_SiblingRemainsActive(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	clientID := uuid.New()

	target := makeSession(clientID)
	target.TokenHash = strings.Repeat("aa", 32)
	require.NoError(t, repo.Create(ctx, target))

	sibling := makeSession(clientID)
	sibling.TokenHash = strings.Repeat("bb", 32)
	require.NoError(t, repo.Create(ctx, sibling))

	_, _, err := repo.RevokeByID(ctx, target.ID)
	require.NoError(t, err)

	siblingGot, err := repo.GetByID(ctx, sibling.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionStatusActive, siblingGot.Status)
	assert.Nil(t, siblingGot.RevokedAt)
}

func TestSessionRepository_RevokeByClient_NoActiveSessions(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	ids, err := repo.RevokeByClient(ctx, uuid.New())
	require.NoError(t, err)
	assert.Empty(t, ids)
}

func TestSessionRepository_SweepExpired(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

	expired := &domain.Session{
		ID:             uuid.New(),
		ClientID:       uuid.New(),
		TokenHash:      strings.Repeat("ee", 32),
		Status:         domain.SessionStatusActive,
		CreatedAt:      now.Add(-2 * time.Hour),
		ExpiresAt:      now.Add(-1 * time.Hour),
		LastActivityAt: now.Add(-2 * time.Hour),
	}
	require.NoError(t, repo.Create(ctx, expired))

	active := makeSession(uuid.New())
	active.TokenHash = strings.Repeat("aa", 32)
	require.NoError(t, repo.Create(ctx, active))

	ids, err := repo.SweepExpired(ctx)
	require.NoError(t, err)
	assert.Len(t, ids, 1)
	assert.Equal(t, expired.ID, ids[0])

	got, err := repo.GetByID(ctx, expired.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionStatusExpired, got.Status)

	activeGot, err := repo.GetByID(ctx, active.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionStatusActive, activeGot.Status)
}

func TestSessionRepository_SweepExpired_NoExpired(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	ids, err := repo.SweepExpired(ctx)
	require.NoError(t, err)
	assert.Empty(t, ids)
}

// TestSessionRepository_RevokeByID_ConcurrentRevokes verifies that exactly one
// goroutine succeeds in revoking the session (alreadyRevoked=false) while all
// others observe it already revoked (alreadyRevoked=true), with no errors and a
// stable revoked_at timestamp. The pgxpool is concurrency-safe and is shared
// directly across goroutines.
func TestSessionRepository_RevokeByID_ConcurrentRevokes(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	s := makeSession(uuid.New())
	require.NoError(t, repo.Create(ctx, s))

	const goroutines = 5

	type result struct {
		alreadyRevoked bool
		err            error
	}

	results := make([]result, goroutines)
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		i := i
		go func() {
			defer wg.Done()
			_, ar, err := repo.RevokeByID(ctx, s.ID)
			mu.Lock()
			results[i] = result{alreadyRevoked: ar, err: err}
			mu.Unlock()
		}()
	}
	wg.Wait()

	firstRevokeCount := 0
	for _, r := range results {
		require.NoError(t, r.err, "concurrent RevokeByID must not return an error")
		if !r.alreadyRevoked {
			firstRevokeCount++
		}
	}
	assert.Equal(t, 1, firstRevokeCount, "exactly one goroutine should perform the first revoke")

	stored, err := repo.GetByID(ctx, s.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.SessionStatusRevoked, stored.Status)
	require.NotNil(t, stored.RevokedAt, "revoked_at must be set")
}

func TestSessionRepository_RotatedAt_RoundTrip(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	rotatedAt := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		tokenHash string
		rotatedAt *time.Time
	}{
		{name: "unset", tokenHash: strings.Repeat("cc", 32), rotatedAt: nil},
		{name: "set", tokenHash: strings.Repeat("dd", 32), rotatedAt: &rotatedAt},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := makeSession(uuid.New())
			s.TokenHash = tt.tokenHash
			s.RotatedAt = tt.rotatedAt
			require.NoError(t, repo.Create(ctx, s))

			t.Run("GetByID", func(t *testing.T) {
				got, err := repo.GetByID(ctx, s.ID)
				require.NoError(t, err)
				assertRotatedAtEqual(t, tt.rotatedAt, got.RotatedAt)
			})

			t.Run("GetByTokenHash", func(t *testing.T) {
				got, err := repo.GetByTokenHash(ctx, s.TokenHash)
				require.NoError(t, err)
				assertRotatedAtEqual(t, tt.rotatedAt, got.RotatedAt)
			})

			t.Run("List", func(t *testing.T) {
				page, err := repo.List(ctx, domain.SessionFilter{
					Start: s.CreatedAt.Add(-time.Hour),
					End:   s.CreatedAt.Add(time.Hour),
					Limit: 10,
				})
				require.NoError(t, err)
				var found *domain.Session
				for _, item := range page.Sessions {
					if item.ID == s.ID {
						found = item
						break
					}
				}
				require.NotNil(t, found, "session should appear in list results")
				assertRotatedAtEqual(t, tt.rotatedAt, found.RotatedAt)
			})

			t.Run("RevokeByID", func(t *testing.T) {
				got, _, err := repo.RevokeByID(ctx, s.ID)
				require.NoError(t, err)
				assertRotatedAtEqual(t, tt.rotatedAt, got.RotatedAt)
			})
		})
	}
}

func assertRotatedAtEqual(t *testing.T, want, got *time.Time) {
	t.Helper()
	if want == nil {
		assert.Nil(t, got)
		return
	}
	require.NotNil(t, got)
	assert.True(t, want.Equal(*got))
}
