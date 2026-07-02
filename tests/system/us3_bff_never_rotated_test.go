//go:build system

package system

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS3_BFFNeverRotatedGroup(t *testing.T) {
	env := setupBFFGroupedSessionsEnv(t)

	now := time.Now().UTC().Truncate(time.Second)
	windowQuery := fmt.Sprintf("?start=%s&end=%s",
		now.Add(-48*time.Hour).Format(time.RFC3339),
		now.Add(time.Hour).Format(time.RFC3339),
	)

	t.Run("never_rotated_client_empty_latestRotationAt", func(t *testing.T) {
		client := env.clients["alpha-svc"]
		clientID := client.ID
		_, secret := sessionProvisionCredentials(t, env.sessionURL, clientID)

		sessionA := sessionCreateSessionFull(t, env.sessionURL, clientID, secret)
		time.Sleep(1100 * time.Millisecond)
		sessionB := sessionCreateSessionFull(t, env.sessionURL, clientID, secret)
		require.NotEmpty(t, sessionB.SessionID)

		time.Sleep(1100 * time.Millisecond)
		sessionValidateToken(t, env.sessionURL, sessionA.Token)

		downstream := listDownstreamSessions(t, env.sessionURL, clientID)
		for _, s := range downstream.Sessions {
			assert.Nil(t, s.RotatedAt, "initial sessions must have null rotatedAt")
		}

		page := env.getGroupedSessions(t, windowQuery+fmt.Sprintf("&client_id=%s", clientID))
		require.Len(t, page.Groups, 1)
		group := page.Groups[0]

		assert.Equal(t, clientID, group.ClientID)
		assert.Equal(t, "alpha-svc", group.ClientName)
		assert.GreaterOrEqual(t, group.SessionCount, 2)
		assert.Empty(t, group.LatestRotationAt,
			"never-rotated group must report empty latestRotationAt, not the activity proxy")
		assert.NotEmpty(t, group.LatestActivityAt,
			"group must still report latest activity independently")
		assert.NotEqual(t, group.LatestActivityAt, group.LatestRotationAt,
			"empty latestRotationAt must not fall back to latestActivityAt")
	})

	t.Run("mixed_client_max_over_rotated_only", func(t *testing.T) {
		client := env.clients["beta-svc"]
		clientID := client.ID
		_, secret := sessionProvisionCredentials(t, env.sessionURL, clientID)

		initialA := sessionCreateSessionFull(t, env.sessionURL, clientID, secret)
		time.Sleep(1100 * time.Millisecond)
		rotatedB := sessionCreateRotationSuccessor(t, env.sessionURL, clientID, secret, initialA.SessionID)
		time.Sleep(1100 * time.Millisecond)
		_ = sessionCreateSessionFull(t, env.sessionURL, clientID, secret)
		time.Sleep(1100 * time.Millisecond)
		rotatedD := sessionCreateRotationSuccessor(t, env.sessionURL, clientID, secret, rotatedB.SessionID)
		require.NotEmpty(t, rotatedD.SessionID)

		downstream := listDownstreamSessions(t, env.sessionURL, clientID)
		var rotatedAtValues []time.Time
		for _, s := range downstream.Sessions {
			if s.RotatedAt != nil {
				parsed, err := time.Parse(time.RFC3339, *s.RotatedAt)
				require.NoError(t, err)
				rotatedAtValues = append(rotatedAtValues, parsed)
			}
		}
		require.GreaterOrEqual(t, len(rotatedAtValues), 2, "need at least two rotation-successor sessions")

		maxRotatedAt := rotatedAtValues[0]
		for _, v := range rotatedAtValues[1:] {
			if v.After(maxRotatedAt) {
				maxRotatedAt = v
			}
		}

		page := env.getGroupedSessions(t, windowQuery+fmt.Sprintf("&client_id=%s", clientID))
		require.Len(t, page.Groups, 1)
		group := page.Groups[0]

		assert.Equal(t, clientID, group.ClientID)
		assert.Equal(t, "beta-svc", group.ClientName)
		assert.GreaterOrEqual(t, group.SessionCount, 4)
		assert.Equal(t, maxRotatedAt.UTC().Format(time.RFC3339), group.LatestRotationAt,
			"mixed group latestRotationAt must equal max(rotatedAt) over rotated sessions only")
		assert.NotEmpty(t, group.LatestActivityAt)
	})
}
