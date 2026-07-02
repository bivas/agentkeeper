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
)

func TestUS4_RevokeByClient_RevokesAllSessions(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	s1 := env.createSession(t, clientID, secret)
	s2 := env.createSession(t, clientID, secret)
	s3 := env.createSession(t, clientID, secret)

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeResp](t, resp)
	assert.Equal(t, clientID, body.ClientID)
	assert.Equal(t, 3, body.RevokedCount)

	for _, tok := range []string{s1.Token, s2.Token, s3.Token} {
		_, vr := env.validateToken(t, tok)
		assert.False(t, vr.Valid, "token should be invalid after revocation")
		assert.Equal(t, "session revoked", vr.Reason)
	}
}

func TestUS4_RevokeByClient_NoActiveSessions(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeResp](t, resp)
	assert.Equal(t, clientID, body.ClientID)
	assert.Equal(t, 0, body.RevokedCount)
}

func TestUS4_RevokeByClient_AuditEvent(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	env.createSession(t, clientID, secret)
	env.createSession(t, clientID, secret)

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeResp](t, resp)

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
	require.Len(t, revokeEvts, body.RevokedCount, "one audit event per revoked session")
	for _, evt := range revokeEvts {
		assert.Equal(t, "success", evt.Result.Status)
		assert.Equal(t, "session", evt.Target.Type)
	}
}

func TestUS4_RevokeByClient_InvalidClientID(t *testing.T) {
	env := setupSessionTestEnv(t)

	resp := env.deleteHTTP(t, "/v1/sessions/by-client/not-a-uuid")
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	body := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "validation_failed", body.Error)
}

func TestUS4_RevokeByClient_CacheEvicted(t *testing.T) {
	env := setupSessionTestEnvWithCache(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	s1 := env.createSession(t, clientID, secret)
	s2 := env.createSession(t, clientID, secret)

	_, vr1 := env.validateToken(t, s1.Token)
	assert.True(t, vr1.Valid, "token should be valid before revocation")
	_, vr2 := env.validateToken(t, s2.Token)
	assert.True(t, vr2.Valid, "token should be valid before revocation")

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeResp](t, resp)
	assert.Equal(t, 2, body.RevokedCount)

	_, vr1After := env.validateToken(t, s1.Token)
	assert.False(t, vr1After.Valid, "cached token should be invalid after revocation")
	assert.Equal(t, "session revoked", vr1After.Reason)

	_, vr2After := env.validateToken(t, s2.Token)
	assert.False(t, vr2After.Valid, "cached token should be invalid after revocation")
	assert.Equal(t, "session revoked", vr2After.Reason)
}

func TestUS4_RevokeByClient_BlankCorrelationIDTreatedAsAbsent(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	env.createSession(t, clientID, secret)
	env.createSession(t, clientID, secret)

	const blankHeader = "   "
	resp := env.deleteHTTPWithHeaders(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID), map[string]string{
		"X-Request-Id": blankHeader,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeResp](t, resp)

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
	require.Len(t, revokeEvts, body.RevokedCount, "one audit event per revoked session")
	for _, evt := range revokeEvts {
		assert.NotEmpty(t, evt.CorrelationID, "SC-002/FR-004: blank correlation value must fall back to self-generated id")
		assert.NotEqual(t, blankHeader, evt.CorrelationID, "blank header must not be stamped verbatim")
		_, err := uuid.Parse(evt.CorrelationID)
		assert.NoError(t, err, "blank correlation value must fall back to self-generated UUID")
	}
}

func TestUS4_RevokeByClient_StampsPropagatedCorrelationID(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	env.createSession(t, clientID, secret)
	env.createSession(t, clientID, secret)

	const requestID = "revoke-by-client-corr-prop-001"
	resp := env.deleteHTTPWithHeaders(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID), map[string]string{
		"X-Request-Id": requestID,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeResp](t, resp)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
	require.Len(t, revokeEvts, body.RevokedCount, "one audit event per revoked session")
	for _, evt := range revokeEvts {
		assert.Equal(t, requestID, evt.CorrelationID, "FR-007: every session.revoke Event B must adopt propagated correlation id")
	}
}
