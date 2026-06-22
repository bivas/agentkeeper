//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"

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
}

func TestUS1_RevokeByID_Idempotent(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	first := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID))
	require.Equal(t, http.StatusOK, first.StatusCode)
	firstBody := decodeSessionBody[sessionRevokeByIDResp](t, first)
	assert.Equal(t, "revoked", firstBody.Status)

	second := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID))
	require.Equal(t, http.StatusOK, second.StatusCode)
	secondBody := decodeSessionBody[sessionRevokeByIDResp](t, second)
	assert.Equal(t, created.SessionID, secondBody.SessionID)
	assert.Equal(t, "revoked", secondBody.Status)
}
