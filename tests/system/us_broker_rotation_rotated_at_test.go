//go:build system

package system

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrokerRotation_PopulatesRotatedAt(t *testing.T) {
	t.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")

	const sessionTTL = 3 * time.Second
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, sessionTTL, 60*time.Second)

	sc1, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	initialSessionID := sc1.SessionID
	require.NotEmpty(t, initialSessionID)

	// 80% of 3s TTL ≈ 2.4s rotation interval; wait generously for CI.
	require.Eventually(t, func() bool {
		sc2, sessErr := env.identitySrc.CurrentSession()
		if sessErr != nil {
			return false
		}
		return sc2.SessionID != initialSessionID
	}, 30*time.Second, 200*time.Millisecond, "broker rotation loop should mint a successor session")

	sc2, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	successorSessionID := sc2.SessionID
	require.NotEqual(t, initialSessionID, successorSessionID)

	downstream := listDownstreamSessions(t, env.sessionURL, env.clientID)

	var initialItem, successorItem *rotatedAtListItem
	for i := range downstream.Sessions {
		switch downstream.Sessions[i].SessionID {
		case initialSessionID:
			initialItem = &downstream.Sessions[i]
		case successorSessionID:
			successorItem = &downstream.Sessions[i]
		}
	}

	require.NotNil(t, initialItem, "initial broker session should appear in session-manager list")
	require.NotNil(t, successorItem, "broker rotation successor should appear in session-manager list")

	assert.Nil(t, initialItem.RotatedAt,
		"broker's initial session create must not be stamped as a rotation")
	require.NotNil(t, successorItem.RotatedAt,
		"broker-created rotation successor must carry rotatedAt from the production path")
	assert.Equal(t, successorItem.CreatedAt, *successorItem.RotatedAt,
		"rotatedAt must reflect the rotation create time")
}
