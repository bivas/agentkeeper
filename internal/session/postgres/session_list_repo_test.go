//go:build system

package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
)

func insertSessionWithCreatedAt(t *testing.T, repo *sessionpg.SessionRepository, clientID uuid.UUID, status domain.SessionStatus, createdAt time.Time) *domain.Session {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	s := &domain.Session{
		ID:             id,
		ClientID:       clientID,
		TokenHash:      strings.ReplaceAll(id.String()+uuid.New().String(), "-", ""),
		Status:         status,
		CreatedAt:      createdAt,
		ExpiresAt:      createdAt.Add(time.Hour),
		LastActivityAt: createdAt,
	}
	require.NoError(t, repo.Create(ctx, s))
	return s
}

func listFilter(start, end time.Time, limit int, cursor *domain.SessionCursor) domain.SessionFilter {
	f := domain.SessionFilter{
		Start:  start,
		End:    end,
		Limit:  limit,
		Cursor: cursor,
	}
	_ = f.Validate()
	return f
}

func TestSessionRepository_List_WindowBound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	clientID := uuid.New()

	before := insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(-time.Hour))
	inside := insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Hour))
	after := insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowEnd.Add(time.Hour))

	page, err := repo.List(ctx, listFilter(windowStart, windowEnd, 50, nil))
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	assert.Equal(t, inside.ID, page.Sessions[0].ID)
	assert.NotEqual(t, before.ID, page.Sessions[0].ID)
	assert.NotEqual(t, after.ID, page.Sessions[0].ID)
}

func TestSessionRepository_List_DefaultOrdering(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)

	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	sA2 := insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(2*time.Hour))
	sA1 := insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(3*time.Hour))
	sB1 := insertSessionWithCreatedAt(t, repo, clientB, domain.SessionStatusActive, windowStart.Add(time.Hour))

	page, err := repo.List(ctx, listFilter(windowStart, windowEnd, 50, nil))
	require.NoError(t, err)
	require.Len(t, page.Sessions, 3)

	assert.Equal(t, sA1.ID, page.Sessions[0].ID)
	assert.Equal(t, sA2.ID, page.Sessions[1].ID)
	assert.Equal(t, sB1.ID, page.Sessions[2].ID)
}

func TestSessionRepository_List_KeysetPaging(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 2

	var seeded []*domain.Session
	for i := 0; i < 5; i++ {
		clientID := uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
		seeded = append(seeded, insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Hour)))
	}

	expectedOrder, err := repo.List(ctx, listFilter(windowStart, windowEnd, 50, nil))
	require.NoError(t, err)

	seen := make(map[uuid.UUID]int)
	var cursor *domain.SessionCursor
	var lastNextCursor *domain.SessionCursor

	for pageNum := 0; pageNum < 10; pageNum++ {
		page, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, cursor))
		require.NoError(t, err)
		require.LessOrEqual(t, len(page.Sessions), limit)

		for _, s := range page.Sessions {
			seen[s.ID]++
		}

		lastNextCursor = page.NextCursor
		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}

	require.Nil(t, lastNextCursor, "final page should have no next cursor")
	assert.Len(t, seen, len(expectedOrder.Sessions))
	for _, s := range expectedOrder.Sessions {
		assert.Equal(t, 1, seen[s.ID], "session %s should appear exactly once", s.ID)
	}
}

func TestSessionRepository_List_LimitPlusOneDetection(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 2

	for i := 0; i < 3; i++ {
		clientID := uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
		insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Hour))
	}

	page, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, nil))
	require.NoError(t, err)
	require.Len(t, page.Sessions, limit)
	require.NotNil(t, page.NextCursor)

	lastPage, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, page.NextCursor))
	require.NoError(t, err)
	require.Len(t, lastPage.Sessions, 1)
	assert.Nil(t, lastPage.NextCursor)
}

func TestSessionRepository_List_EmptyResult(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)

	page, err := repo.List(ctx, listFilter(windowStart, windowEnd, 50, nil))
	require.NoError(t, err)
	assert.Empty(t, page.Sessions)
	assert.Nil(t, page.NextCursor)
}

func TestSessionRepository_List_BoundedPerPageCost(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 10

	for i := 0; i < 100; i++ {
		clientID := uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", i%50))
		insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Minute))
	}

	var cursor *domain.SessionCursor
	for pageNum := 0; pageNum < 20; pageNum++ {
		page, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, cursor))
		require.NoError(t, err)
		assert.LessOrEqual(t, len(page.Sessions), limit, "page %d exceeds limit", pageNum)

		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}
}
