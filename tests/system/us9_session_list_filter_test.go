//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestUS9_SessionListFilters(t *testing.T) {
	env := setupSessionTestEnv(t)

	windowStart := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)

	clientA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	clientB := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	sAActive := env.seedSession(t, clientA, domain.SessionStatusActive, windowStart.Add(time.Hour))
	env.seedSession(t, clientA, domain.SessionStatusRevoked, windowStart.Add(2*time.Hour))
	env.seedSession(t, clientA, domain.SessionStatusExpired, windowStart.Add(3*time.Hour))
	sBActive := env.seedSession(t, clientB, domain.SessionStatusActive, windowStart.Add(4*time.Hour))
	env.seedSession(t, clientB, domain.SessionStatusRevoked, windowStart.Add(5*time.Hour))

	queryBase := fmt.Sprintf("?start=%s&end=%s",
		windowStart.Format(time.RFC3339),
		windowEnd.Format(time.RFC3339),
	)

	t.Run("client_only", func(t *testing.T) {
		page := env.listSessions(t, queryBase+fmt.Sprintf("&client_id=%s", clientA))
		require.Len(t, page.Sessions, 3)
		for _, item := range page.Sessions {
			assert.Equal(t, clientA.String(), item.ClientID)
		}
	})

	t.Run("status_only_multi", func(t *testing.T) {
		page := env.listSessions(t, queryBase+"&status=active&status=revoked")
		require.Len(t, page.Sessions, 4)
		for _, item := range page.Sessions {
			assert.Contains(t, []string{"active", "revoked"}, item.Status)
		}
	})

	t.Run("combined_client_status_window", func(t *testing.T) {
		page := env.listSessions(t, queryBase+fmt.Sprintf("&client_id=%s&status=active", clientA))
		require.Len(t, page.Sessions, 1)
		assert.Equal(t, sAActive.String(), page.Sessions[0].SessionID)
		assert.Equal(t, clientA.String(), page.Sessions[0].ClientID)
		assert.Equal(t, "active", page.Sessions[0].Status)

		// client B active session must not appear when filtering client A
		for _, item := range page.Sessions {
			assert.NotEqual(t, sBActive.String(), item.SessionID)
		}
	})

	t.Run("missing_range", func(t *testing.T) {
		resp := env.listSessionsRaw(t, "")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		resp.Body.Close()

		resp = env.listSessionsRaw(t, "?start="+windowStart.Format(time.RFC3339))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		resp.Body.Close()
	})

	t.Run("window_exceeds_7_days", func(t *testing.T) {
		resp := env.listSessionsRaw(t, "?start=2026-06-01T00:00:00Z&end=2026-06-21T00:00:00Z")
		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
		errResp := decodeSessionBody[sessionErrorResp](t, resp)
		assert.Equal(t, "validation_failed", errResp.Error)
	})
}
