//go:build system

package system

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS5_SessionExpiry_ValidateRejectsExpired(t *testing.T) {
	env := setupSessionTestEnvWithShortTTL(t, 2*time.Second)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	s := env.createSession(t, clientID, secret)

	_, vr := env.validateToken(t, s.Token)
	assert.True(t, vr.Valid, "token should be valid immediately after creation")

	time.Sleep(3 * time.Second)

	_, vr2 := env.validateToken(t, s.Token)
	assert.False(t, vr2.Valid, "token should be invalid after TTL expires")
	assert.Equal(t, "session expired", vr2.Reason)
}

func TestUS5_SessionExpiry_SweepUpdatesDBStatus(t *testing.T) {
	env := setupSessionTestEnvWithShortTTL(t, 2*time.Second)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	s := env.createSession(t, clientID, secret)

	status := env.querySessionStatus(t, s.SessionID)
	assert.Equal(t, "active", status, "session should be active right after creation")

	time.Sleep(3 * time.Second)

	count := env.triggerSweep(t)
	require.GreaterOrEqual(t, count, 1, "sweep should mark at least one expired session")

	status = env.querySessionStatus(t, s.SessionID)
	assert.Equal(t, "expired", status, "session status should be 'expired' in DB after sweep")
}

func TestUS5_SessionExpiry_SweepEmitsAuditEvents(t *testing.T) {
	env := setupSessionTestEnvWithShortTTL(t, 2*time.Second)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	env.createSession(t, clientID, secret)
	env.createSession(t, clientID, secret)

	time.Sleep(3 * time.Second)

	count := env.triggerSweep(t)
	require.GreaterOrEqual(t, count, 2, "sweep should mark at least two expired sessions")

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	expireEvts := findAllSessionAuditEvents(events, "session.expire")
	require.GreaterOrEqual(t, len(expireEvts), 2, "expected at least two session.expire audit events")
	for _, evt := range expireEvts {
		assert.Equal(t, "success", evt.Result.Status)
	}
}

func TestUS5_SessionExpiry_SweepNoopWhenNoneExpired(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	env.createSession(t, clientID, secret)

	count := env.triggerSweep(t)
	assert.Equal(t, 0, count, "sweep should report zero when no sessions expired")
}
