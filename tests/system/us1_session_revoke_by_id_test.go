//go:build system

package system

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sessionRevokeByIDResp struct {
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
}

func TestUS1_RevokeByID_InvalidatesTargetSession(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	target := env.createSession(t, clientID, secret)
	sibling := env.createSession(t, clientID, secret)

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/%s", target.SessionID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRevokeByIDResp](t, resp)
	assert.Equal(t, target.SessionID, body.SessionID)
	assert.Equal(t, "revoked", body.Status)

	_, vrTarget := env.validateToken(t, target.Token)
	assert.False(t, vrTarget.Valid, "revoked session token must not validate")
	assert.Equal(t, "session revoked", vrTarget.Reason)

	_, vrSibling := env.validateToken(t, sibling.Token)
	assert.True(t, vrSibling.Valid, "sibling session must remain valid")
}

func TestUS1_RevokeByID_UnknownID(t *testing.T) {
	env := setupSessionTestEnv(t)

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/%s", uuid.New().String()))
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	body := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "not_found", body.Error)

	time.Sleep(200 * time.Millisecond)
	events := env.sessionAuditEvents(t)
	assert.Nil(t, findSessionAuditEvent(events, "session.revoke"), "unknown-id revoke must not emit session.revoke audit event")
}

func TestUS1_RevokeByID_Idempotent(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	const requestID = "revoke-idem-corr-001"
	path := fmt.Sprintf("/v1/sessions/%s", created.SessionID)
	headers := map[string]string{"X-Request-Id": requestID}

	first := env.deleteHTTPWithHeaders(t, path, headers)
	require.Equal(t, http.StatusOK, first.StatusCode)
	firstBody := decodeSessionBody[sessionRevokeByIDResp](t, first)
	assert.Equal(t, "revoked", firstBody.Status)

	second := env.deleteHTTPWithHeaders(t, path, headers)
	require.Equal(t, http.StatusOK, second.StatusCode)
	secondBody := decodeSessionBody[sessionRevokeByIDResp](t, second)
	assert.Equal(t, created.SessionID, secondBody.SessionID)
	assert.Equal(t, "revoked", secondBody.Status)

	time.Sleep(200 * time.Millisecond)
	events := env.sessionAuditEvents(t)
	revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
	require.Len(t, revokeEvts, 2, "idempotent revoke emits audit event on each call")
	for _, evt := range revokeEvts {
		assert.Equal(t, requestID, evt.CorrelationID)
	}
}

func TestUS1_RevokeByID_StampsPropagatedCorrelationID(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	const requestID = "revoke-corr-prop-001"
	resp := env.deleteHTTPWithHeaders(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID), map[string]string{
		"X-Request-Id": requestID,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	evt := findSessionAuditEvent(events, "session.revoke")
	require.NotNil(t, evt, "expected session.revoke audit event")
	assert.Equal(t, requestID, evt.CorrelationID, "FR-001/FR-002: Event B must adopt propagated correlation id")
}

func TestUS1_RevokeByID_NoCorrelationID(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	resp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	evt := findSessionAuditEvent(events, "session.revoke")
	require.NotNil(t, evt, "expected session.revoke audit event")
	assert.NotEmpty(t, evt.CorrelationID, "SC-002/FR-004: absent correlation id must yield self-generated value")
	_, err := uuid.Parse(evt.CorrelationID)
	assert.NoError(t, err, "self-generated correlation id should be a valid UUID")
}

func TestUS1_RevokeByID_OversizedRequestIDFallsBack(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	oversized := strings.Repeat("x", 200)
	resp := env.deleteHTTPWithHeaders(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID), map[string]string{
		"X-Request-Id": oversized,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	evt := findSessionAuditEvent(events, "session.revoke")
	require.NotNil(t, evt, "expected session.revoke audit event")
	assert.NotEqual(t, oversized, evt.CorrelationID, "oversized header must not be stamped verbatim")
	assert.NotEmpty(t, evt.CorrelationID)
	_, err := uuid.Parse(evt.CorrelationID)
	assert.NoError(t, err, "invalid oversized value must fall back to self-generated UUID")
}

func TestUS1_RevokeByID_DuplicateRequestIDUsesFirstValue(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	const firstID = "dup-req-first-corr-001"
	const secondID = "dup-req-second-corr-002"
	path := fmt.Sprintf("/v1/sessions/%s", created.SessionID)
	req, err := http.NewRequest(http.MethodDelete, env.baseURL+path, nil)
	require.NoError(t, err)
	req.Header.Add("X-Request-Id", firstID)
	req.Header.Add("X-Request-Id", secondID)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	evt := findSessionAuditEvent(events, "session.revoke")
	require.NotNil(t, evt, "expected session.revoke audit event")
	assert.Equal(t, firstID, evt.CorrelationID, "duplicate headers: first X-Request-Id value wins per http.Header.Get semantics")
}
