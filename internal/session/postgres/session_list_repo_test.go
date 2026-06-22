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
	return insertSessionWithIDAndCreatedAt(t, repo, uuid.New(), clientID, status, createdAt)
}

func insertSessionWithIDAndCreatedAt(t *testing.T, repo *sessionpg.SessionRepository, id, clientID uuid.UUID, status domain.SessionStatus, createdAt time.Time) *domain.Session {
	t.Helper()
	ctx := context.Background()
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

func assertClientGroupedNewestFirst(t *testing.T, sessions []*domain.Session) {
	t.Helper()
	for i := 1; i < len(sessions); i++ {
		prev, curr := sessions[i-1], sessions[i]
		cmpClient := strings.Compare(prev.ClientID.String(), curr.ClientID.String())
		require.LessOrEqual(t, cmpClient, 0, "sessions must be grouped by client_id ASC")
		if cmpClient < 0 {
			continue
		}
		require.True(t,
			prev.CreatedAt.After(curr.CreatedAt) || prev.CreatedAt.Equal(curr.CreatedAt),
			"within a client, created_at must be DESC (newest first)",
		)
		if prev.CreatedAt.Equal(curr.CreatedAt) {
			require.True(t, prev.ID.String() < curr.ID.String(),
				"equal (client_id, created_at) pairs must be ordered by id ASC",
			)
		}
	}
}

func listFilter(start, end time.Time, limit int, cursor *domain.SessionCursor) domain.SessionFilter {
	return domain.SessionFilter{
		Start:  start,
		End:    end,
		Limit:  limit,
		Cursor: cursor,
	}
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

func TestSessionRepository_List_MultiClientOrdering(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)

	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	clientC := uuid.MustParse("00000000-0000-0000-0000-000000000003")

	insertSessionWithCreatedAt(t, repo, clientC, domain.SessionStatusActive, windowStart.Add(4*time.Hour))
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(3*time.Hour))
	insertSessionWithCreatedAt(t, repo, clientB, domain.SessionStatusActive, windowStart.Add(2*time.Hour))
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(time.Hour))
	insertSessionWithCreatedAt(t, repo, clientB, domain.SessionStatusActive, windowStart)
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusRevoked, windowStart.Add(30*time.Minute))

	page, err := repo.List(ctx, listFilter(windowStart, windowEnd, 50, nil))
	require.NoError(t, err)
	require.Len(t, page.Sessions, 6)
	assertClientGroupedNewestFirst(t, page.Sessions)

	assert.Equal(t, clientA, page.Sessions[0].ClientID)
	assert.Equal(t, clientA, page.Sessions[1].ClientID)
	assert.Equal(t, clientA, page.Sessions[2].ClientID)
	assert.Equal(t, clientB, page.Sessions[3].ClientID)
	assert.Equal(t, clientB, page.Sessions[4].ClientID)
	assert.Equal(t, clientC, page.Sessions[5].ClientID)

	assert.True(t, page.Sessions[0].CreatedAt.After(page.Sessions[1].CreatedAt))
	assert.True(t, page.Sessions[1].CreatedAt.After(page.Sessions[2].CreatedAt))
	assert.True(t, page.Sessions[3].CreatedAt.After(page.Sessions[4].CreatedAt))
}

func TestSessionRepository_List_EqualCreatedAtTiebreakByID(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	tieTime := windowStart.Add(2 * time.Hour)

	idLower := uuid.MustParse("00000000-0000-0000-0000-000000000010")
	idHigher := uuid.MustParse("00000000-0000-0000-0000-000000000020")

	sLower := insertSessionWithIDAndCreatedAt(t, repo, idLower, clientID, domain.SessionStatusActive, tieTime)
	sHigher := insertSessionWithIDAndCreatedAt(t, repo, idHigher, clientID, domain.SessionStatusActive, tieTime)
	insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(3*time.Hour))

	page, err := repo.List(ctx, listFilter(windowStart, windowEnd, 50, nil))
	require.NoError(t, err)
	require.Len(t, page.Sessions, 3)
	assertClientGroupedNewestFirst(t, page.Sessions)

	assert.Equal(t, sLower.ID, page.Sessions[1].ID)
	assert.Equal(t, sHigher.ID, page.Sessions[2].ID)
	assert.True(t, page.Sessions[1].CreatedAt.Equal(page.Sessions[2].CreatedAt))
}

func TestSessionRepository_List_ClientIDFilter(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)

	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	sA1 := insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(time.Hour))
	sA2 := insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusRevoked, windowStart.Add(2*time.Hour))
	insertSessionWithCreatedAt(t, repo, clientB, domain.SessionStatusActive, windowStart.Add(3*time.Hour))

	filter := listFilter(windowStart, windowEnd, 50, nil)
	filter.ClientID = &clientA

	page, err := repo.List(ctx, filter)
	require.NoError(t, err)
	require.Len(t, page.Sessions, 2)
	assert.Equal(t, sA2.ID, page.Sessions[0].ID)
	assert.Equal(t, sA1.ID, page.Sessions[1].ID)
	for _, s := range page.Sessions {
		assert.Equal(t, clientA, s.ClientID)
	}
}

func TestSessionRepository_List_StatusFilter(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	clientID := uuid.New()

	sActive := insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Hour))
	insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusExpired, windowStart.Add(2*time.Hour))
	sRevoked := insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusRevoked, windowStart.Add(3*time.Hour))

	singleFilter := listFilter(windowStart, windowEnd, 50, nil)
	singleFilter.Statuses = []domain.SessionStatus{domain.SessionStatusActive}

	page, err := repo.List(ctx, singleFilter)
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	assert.Equal(t, sActive.ID, page.Sessions[0].ID)

	multiFilter := listFilter(windowStart, windowEnd, 50, nil)
	multiFilter.Statuses = []domain.SessionStatus{domain.SessionStatusActive, domain.SessionStatusRevoked}

	page, err = repo.List(ctx, multiFilter)
	require.NoError(t, err)
	require.Len(t, page.Sessions, 2)
	assert.Equal(t, sRevoked.ID, page.Sessions[0].ID)
	assert.Equal(t, sActive.ID, page.Sessions[1].ID)
}

func TestSessionRepository_List_CombinedClientStatusWindow(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)

	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	sMatch := insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(time.Hour))
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusRevoked, windowStart.Add(2*time.Hour))
	insertSessionWithCreatedAt(t, repo, clientB, domain.SessionStatusActive, windowStart.Add(3*time.Hour))
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(-time.Hour))
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowEnd.Add(time.Hour))

	filter := listFilter(windowStart, windowEnd, 50, nil)
	filter.ClientID = &clientA
	filter.Statuses = []domain.SessionStatus{domain.SessionStatusActive}

	page, err := repo.List(ctx, filter)
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	assert.Equal(t, sMatch.ID, page.Sessions[0].ID)
}

func TestSessionRepository_List_KeysetPagingSameClient(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 2
	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	for i := 0; i < 5; i++ {
		insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Hour))
	}

	seen := make(map[uuid.UUID]int)
	var cursor *domain.SessionCursor
	for pageNum := 0; pageNum < 10; pageNum++ {
		page, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, cursor))
		require.NoError(t, err)
		require.LessOrEqual(t, len(page.Sessions), limit)

		for _, s := range page.Sessions {
			seen[s.ID]++
		}
		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}

	assert.Len(t, seen, 5, "all 5 sessions should appear across pages")
	for id, count := range seen {
		assert.Equal(t, 1, count, "session %s should appear exactly once", id)
	}
}

func TestSessionRepository_List_AllFiltersWithCursor(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 2
	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	for i := 0; i < 5; i++ {
		insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Hour))
	}
	for i := 0; i < 3; i++ {
		insertSessionWithCreatedAt(t, repo, clientB, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Hour))
	}
	insertSessionWithCreatedAt(t, repo, clientA, domain.SessionStatusRevoked, windowStart.Add(6*time.Hour))

	seen := make(map[uuid.UUID]int)
	var cursor *domain.SessionCursor
	for pageNum := 0; pageNum < 10; pageNum++ {
		filter := listFilter(windowStart, windowEnd, limit, cursor)
		filter.ClientID = &clientA
		filter.Statuses = []domain.SessionStatus{domain.SessionStatusActive}

		page, err := repo.List(ctx, filter)
		require.NoError(t, err)
		require.LessOrEqual(t, len(page.Sessions), limit)

		for _, s := range page.Sessions {
			assert.Equal(t, clientA, s.ClientID)
			assert.Equal(t, domain.SessionStatusActive, s.Status)
			seen[s.ID]++
		}
		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}

	assert.Len(t, seen, 5, "all 5 active sessions for clientA should appear exactly once")
	for id, count := range seen {
		assert.Equal(t, 1, count, "session %s appeared %d times", id, count)
	}
}

func TestSessionRepository_List_CursorPastEnd(t *testing.T) {
	pool := setupTestDB(t)
	repo := newSessionRepo(t, pool)
	ctx := context.Background()

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 10
	clientID := uuid.New()

	s := insertSessionWithCreatedAt(t, repo, clientID, domain.SessionStatusActive, windowStart.Add(time.Hour))

	firstPage, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, nil))
	require.NoError(t, err)
	require.Len(t, firstPage.Sessions, 1)
	require.Nil(t, firstPage.NextCursor)

	pastEndCursor := &domain.SessionCursor{
		ClientID:  s.ClientID,
		CreatedAt: s.CreatedAt,
		ID:        s.ID,
	}

	nextPage, err := repo.List(ctx, listFilter(windowStart, windowEnd, limit, pastEndCursor))
	require.NoError(t, err)
	assert.Empty(t, nextPage.Sessions)
	assert.Nil(t, nextPage.NextCursor)
}

func TestSessionRepository_List_IndexUsage(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()

	// Seed a realistic dataset so the cost-based planner chooses
	// idx_sessions_client_created over idx_sessions_client_id (migration 001).
	//
	// Key design: 100 clients × 1 000 sessions each = 100 000 rows spread across
	// 30 days.  The query targets a 2-day window, which covers ≈ 67 of a client's
	// 1 000 rows (selectivity ~6-7 %).  The two index paths differ dramatically:
	//
	//   idx_sessions_client_id     → must fetch all ~1 000 heap rows for the
	//                                client, apply the created_at filter, then
	//                                sort the survivors (~67 rows).
	//   idx_sessions_client_created → seeks directly to the [start, end) range
	//                                within the composite index, fetches only
	//                                ~67 heap rows, already in ORDER BY order.
	//
	// After ANALYZE the planner's cost estimates reflect this 15× difference in
	// heap pages touched, consistently choosing the composite index.
	//
	// A single generate_series INSERT loads all 100 000 rows in one SQL round-
	// trip, keeping the test fast despite the large dataset.
	_, err := pool.Exec(ctx, `
		INSERT INTO sessions
		  (id, client_id, token_hash, status, created_at, expires_at, last_activity_at)
		SELECT
		  gen_random_uuid(),
		  ('00000000-0000-0000-0000-' || lpad(c::text, 12, '0'))::uuid,
		  md5(c::text || '_' || s::text),
		  'active',
		  '2026-06-01 00:00:00'::timestamptz + (s * interval '43 minutes'),
		  '2026-06-01 00:00:00'::timestamptz + (s * interval '43 minutes') + interval '1 hour',
		  '2026-06-01 00:00:00'::timestamptz + (s * interval '43 minutes')
		FROM generate_series(0, 99)   AS c,
		     generate_series(0, 999)  AS s
	`)
	require.NoError(t, err)

	// Update planner statistics so the cost model reflects the actual table size
	// and column distribution before running EXPLAIN.
	_, err = pool.Exec(ctx, "ANALYZE sessions")
	require.NoError(t, err)

	// The index idx_sessions_client_created is (client_id, created_at DESC, id).
	// It is designed for client-scoped range queries: leading equality on
	// client_id, followed by a bounded created_at range, returning rows in the
	// ORDER BY (client_id ASC, created_at DESC, id ASC) order without sorting.
	// Without a client_id predicate the leading-column composite index cannot
	// serve a created_at-only range scan efficiently; the test must assert the
	// index for the query shape it was built to accelerate.
	targetClientID := uuid.MustParse("00000000-0000-0000-0000-000000000000")
	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	filter := domain.SessionFilter{
		Start:    windowStart,
		End:      windowEnd,
		ClientID: &targetClientID,
		Limit:    10,
	}
	query, args := sessionpg.BuildListQueryForTest(filter)

	rows, err := pool.Query(ctx, "EXPLAIN "+query, args...)
	require.NoError(t, err)
	defer rows.Close()

	var plan strings.Builder
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		plan.WriteString(line)
		plan.WriteString("\n")
	}
	require.NoError(t, rows.Err())

	planStr := plan.String()
	assert.Contains(t, planStr, "idx_sessions_client_created",
		"query plan should use idx_sessions_client_created index; plan:\n%s", planStr)
	assert.NotContains(t, planStr, "Seq Scan",
		"query plan should not contain a sequential scan; plan:\n%s", planStr)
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
