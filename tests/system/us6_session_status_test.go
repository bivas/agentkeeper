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

type sessionStatusResp struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RevokedAt      *string `json:"revokedAt"`
}

func (e *sessionTestEnv) getHTTP(t *testing.T, path string) *http.Response {
	t.Helper()
	resp, err := http.Get(e.baseURL + path)
	require.NoError(t, err)
	return resp
}

func TestUS6_GetSession_Active(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader", "writer"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	resp := env.getHTTP(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID))
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := decodeSessionBody[sessionStatusResp](t, resp)
	assert.Equal(t, created.SessionID, body.SessionID)
	assert.Equal(t, clientID, body.ClientID)
	assert.Equal(t, "active", body.Status)
	assert.NotEmpty(t, body.CreatedAt)
	assert.NotEmpty(t, body.ExpiresAt)
	assert.NotEmpty(t, body.LastActivityAt)
	assert.Nil(t, body.RevokedAt)
}

func TestUS6_GetSession_Revoked(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	revokeResp := env.deleteHTTP(t, fmt.Sprintf("/v1/sessions/by-client/%s", clientID))
	require.Equal(t, http.StatusOK, revokeResp.StatusCode)
	revokeResp.Body.Close()

	resp := env.getHTTP(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID))
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := decodeSessionBody[sessionStatusResp](t, resp)
	assert.Equal(t, created.SessionID, body.SessionID)
	assert.Equal(t, clientID, body.ClientID)
	assert.Equal(t, "revoked", body.Status)
	assert.NotNil(t, body.RevokedAt, "revoked session should have revokedAt timestamp")
}

func TestUS6_GetSession_NotFound(t *testing.T) {
	env := setupSessionTestEnv(t)
	nonexistentID := uuid.New().String()

	resp := env.getHTTP(t, fmt.Sprintf("/v1/sessions/%s", nonexistentID))
	require.Equal(t, http.StatusNotFound, resp.StatusCode)

	body := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "not_found", body.Error)
}
