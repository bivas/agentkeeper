//go:build system

package system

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
)

func TestUS8_SessionListGrouping(t *testing.T) {
	env := setupSessionTestEnv(t)

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 2

	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	clientC := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	tieTime := windowStart.Add(time.Hour)

	idLower := uuid.MustParse("00000000-0000-0000-0000-000000000010")
	idHigher := uuid.MustParse("00000000-0000-0000-0000-000000000020")

	seedSessionWithID(t, env, idLower, clientA, domain.SessionStatusActive, tieTime)
	seedSessionWithID(t, env, idHigher, clientA, domain.SessionStatusActive, tieTime)
	env.seedSession(t, clientA, domain.SessionStatusActive, windowStart.Add(3*time.Hour))
	env.seedSession(t, clientB, domain.SessionStatusActive, windowStart.Add(2*time.Hour))
	env.seedSession(t, clientB, domain.SessionStatusActive, windowStart)
	env.seedSession(t, clientC, domain.SessionStatusActive, windowStart.Add(4*time.Hour))

	queryBase := fmt.Sprintf("?start=%s&end=%s&limit=%d",
		windowStart.Format(time.RFC3339),
		windowEnd.Format(time.RFC3339),
		limit,
	)

	var allItems []sessionListItem
	cursor := ""

	for pageNum := 0; pageNum < 10; pageNum++ {
		query := queryBase
		if cursor != "" {
			query += "&cursor=" + cursor
		}

		page := env.listSessions(t, query)
		require.LessOrEqual(t, len(page.Sessions), limit, "page %d exceeds limit", pageNum)
		allItems = append(allItems, page.Sessions...)

		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}

	require.Len(t, allItems, 6)
	assertSessionListGroupedNewestFirst(t, allItems)
}

func seedSessionWithID(t *testing.T, env *sessionTestEnv, id, clientID uuid.UUID, status domain.SessionStatus, createdAt time.Time) {
	t.Helper()
	tokenHash := strings.ReplaceAll(id.String()+uuid.New().String(), "-", "")
	_, err := env.pool.Exec(context.Background(),
		`INSERT INTO sessions (id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, clientID, tokenHash, string(status),
		createdAt, createdAt.Add(time.Hour), createdAt, nil,
	)
	require.NoError(t, err)
}

func assertSessionListGroupedNewestFirst(t *testing.T, items []sessionListItem) {
	t.Helper()
	for i := 1; i < len(items); i++ {
		prev, curr := items[i-1], items[i]
		cmpClient := strings.Compare(prev.ClientID, curr.ClientID)
		require.LessOrEqual(t, cmpClient, 0, "sessions must be grouped by client_id ASC")
		if cmpClient < 0 {
			continue
		}

		prevCreated, err := time.Parse(time.RFC3339, prev.CreatedAt)
		require.NoError(t, err)
		currCreated, err := time.Parse(time.RFC3339, curr.CreatedAt)
		require.NoError(t, err)

		assert.True(t,
			prevCreated.After(currCreated) || prevCreated.Equal(currCreated),
			"within a client, created_at must be DESC (newest first)",
		)
		if prevCreated.Equal(currCreated) {
			assert.True(t, prev.SessionID < curr.SessionID,
				"equal (client_id, created_at) pairs must be ordered by id ASC",
			)
		}
	}
}
