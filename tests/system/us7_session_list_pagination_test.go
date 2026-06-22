//go:build system

package system

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestUS7_SessionListPagination(t *testing.T) {
	env := setupSessionTestEnv(t)

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	limit := 5

	var seeded []uuid.UUID
	for i := 0; i < 12; i++ {
		clientID := uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
		id := env.seedSession(t, clientID, domain.SessionStatusActive, windowStart.Add(time.Duration(i)*time.Hour))
		seeded = append(seeded, id)
	}

	queryBase := fmt.Sprintf("?start=%s&end=%s&limit=%d",
		windowStart.Format(time.RFC3339),
		windowEnd.Format(time.RFC3339),
		limit,
	)

	seen := make(map[string]int)
	cursor := ""

	for pageNum := 0; pageNum < 10; pageNum++ {
		query := queryBase
		if cursor != "" {
			query += "&cursor=" + cursor
		}

		page := env.listSessions(t, query)
		require.LessOrEqual(t, len(page.Sessions), limit, "page %d exceeds limit", pageNum)

		for _, s := range page.Sessions {
			seen[s.SessionID]++
		}

		if page.NextCursor == "" {
			if pageNum == 0 {
				require.NotEmpty(t, page.Sessions)
			}
			break
		}
		cursor = page.NextCursor
	}

	assert.Len(t, seen, len(seeded))
	for _, id := range seeded {
		assert.Equal(t, 1, seen[id.String()], "session %s should appear exactly once", id)
	}
}
