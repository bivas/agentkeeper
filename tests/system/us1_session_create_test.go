//go:build system

package system

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS1_CreateSession_ValidCredentials(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader", "writer"})

	secret := env.provisionCredential(t, clientID)

	resp := env.postJSON(t, "/v1/sessions", map[string]string{
		"clientId": clientID,
		"secret":   secret,
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	result := decodeSessionBody[sessionCreateResp](t, resp)
	assert.NotEmpty(t, result.SessionID)
	assert.NotEmpty(t, result.Token)
	assert.Len(t, result.Token, 64)
	assert.Equal(t, clientID, result.ClientID)
	assert.NotEmpty(t, result.ExpiresAt)

	events := env.sessionAuditEvents(t)
	createEvt := findSessionAuditEvent(events, "session.create")
	require.NotNil(t, createEvt, "expected session.create audit event")
	assert.Equal(t, "success", createEvt.Result.Status)
	assert.Equal(t, result.SessionID, createEvt.Target.ID)
}

func TestUS1_CreateSession_InvalidCredentials(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	_ = env.provisionCredential(t, clientID)

	resp := env.postJSON(t, "/v1/sessions", map[string]string{
		"clientId": clientID,
		"secret":   "wrong-secret",
	})
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	errResp := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "unauthorized", errResp.Error)

	events := env.sessionAuditEvents(t)
	deniedEvt := findSessionAuditEvent(events, "session.create-denied")
	require.NotNil(t, deniedEvt, "expected session.create-denied audit event")
	assert.Equal(t, "denied", deniedEvt.Result.Status)
}

func TestUS1_CreateSession_SuspendedClient(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	env.setMockAdminSuspendedClient()

	resp := env.postJSON(t, "/v1/sessions", map[string]string{
		"clientId": clientID,
		"secret":   secret,
	})
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

	errResp := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "client_not_active", errResp.Error)
}

func TestUS1_ProvisionCredential_Success(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	resp := env.postJSON(t, "/v1/credentials", map[string]string{
		"clientId": clientID,
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	result := decodeSessionBody[sessionCredResp](t, resp)
	assert.Equal(t, clientID, result.ClientID)
	assert.NotEmpty(t, result.CredentialID)
	assert.NotEmpty(t, result.Secret)
	assert.Len(t, result.Secret, 64)
	assert.NotEmpty(t, result.CreatedAt)
}

func TestUS1_ProvisionCredential_InvalidClientID(t *testing.T) {
	env := setupSessionTestEnv(t)

	resp := env.postJSON(t, "/v1/credentials", map[string]string{
		"clientId": "not-a-uuid",
	})
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUS1_CreateSession_NoCredentialsProvisioned(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})

	resp := env.postJSON(t, "/v1/sessions", map[string]string{
		"clientId": clientID,
		"secret":   "any-secret",
	})
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
