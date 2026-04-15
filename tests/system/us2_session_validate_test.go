//go:build system

package system

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS2_ValidateSession_ValidToken(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader", "writer"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, result := env.validateToken(t, created.Token)

	assert.True(t, result.Valid)
	assert.Equal(t, created.SessionID, result.SessionID)
	assert.Equal(t, clientID, result.ClientID)
	assert.Equal(t, []string{"reader", "writer"}, result.Roles)
	assert.Equal(t, "active", result.Status)
	assert.NotEmpty(t, result.ExpiresAt)
	require.NotNil(t, result.RemainingTTLSeconds)
	assert.True(t, *result.RemainingTTLSeconds > 0)
}

func TestUS2_ValidateSession_UnknownToken(t *testing.T) {
	env := setupSessionTestEnv(t)

	_, result := env.validateToken(t, "0000111122223333444455556666777788889999aaaabbbbccccddddeeeeffff")

	assert.False(t, result.Valid)
	assert.Equal(t, "session not found", result.Reason)
}

func TestUS2_ValidateSession_RevokedToken(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, err := env.pool.Exec(context.Background(),
		"UPDATE sessions SET status = 'revoked', revoked_at = NOW() WHERE id = $1",
		created.SessionID,
	)
	require.NoError(t, err)

	_, result := env.validateToken(t, created.Token)

	assert.False(t, result.Valid)
	assert.Equal(t, "session revoked", result.Reason)
}

func TestUS2_ValidateSession_ExpiredToken(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, err := env.pool.Exec(context.Background(),
		"UPDATE sessions SET expires_at = $1 WHERE id = $2",
		time.Now().UTC().Add(-time.Hour), created.SessionID,
	)
	require.NoError(t, err)

	_, result := env.validateToken(t, created.Token)

	assert.False(t, result.Valid)
	assert.Equal(t, "session expired", result.Reason)
}

func TestUS2_ValidateSession_CacheHit_RepeatedValidation(t *testing.T) {
	env := setupSessionTestEnvWithCache(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, result1 := env.validateToken(t, created.Token)
	require.True(t, result1.Valid)

	_, result2 := env.validateToken(t, created.Token)
	require.True(t, result2.Valid)
	assert.Equal(t, result1.SessionID, result2.SessionID)
	assert.Equal(t, result1.ClientID, result2.ClientID)
}

func TestUS2_ValidateSession_GracefulDegradation_NilCache(t *testing.T) {
	env := setupSessionTestEnvWithTypedNilCache(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, result := env.validateToken(t, created.Token)

	assert.True(t, result.Valid)
	assert.Equal(t, created.SessionID, result.SessionID)
}

func TestUS2_ValidateSession_AuditEvent_SuccessfulValidation_WhenEnabled(t *testing.T) {
	env := setupSessionTestEnvWithValidationAudit(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, result := env.validateToken(t, created.Token)
	require.True(t, result.Valid)

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	validateEvts := findAllSessionAuditEvents(events, "session.validate")
	require.NotEmpty(t, validateEvts, "expected session.validate audit event when enabled")
	assert.Equal(t, "success", validateEvts[0].Result.Status)
	assert.Equal(t, "session", validateEvts[0].Target.Type)
}

func TestUS2_ValidateSession_AuditEvent_SuccessfulValidation_WhenDisabled(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	_, result := env.validateToken(t, created.Token)
	require.True(t, result.Valid)

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	validateEvts := findAllSessionAuditEvents(events, "session.validate")
	assert.Empty(t, validateEvts, "no session.validate audit event when disabled")
}

func TestUS2_ValidateSession_AuditEvent_DeniedValidation(t *testing.T) {
	env := setupSessionTestEnv(t)

	resp := env.postJSON(t, "/v1/sessions/validate", map[string]string{
		"token": "0000111122223333444455556666777788889999aaaabbbbccccddddeeeeffff",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	denied := findAllSessionAuditEvents(events, "session.validate-denied")
	require.NotEmpty(t, denied, "expected session.validate-denied audit event")
	assert.Equal(t, "denied", denied[0].Result.Status)
}
