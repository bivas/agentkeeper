//go:build system

package system

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sessionRefreshResp struct {
	SessionID string `json:"sessionId"`
	ExpiresAt string `json:"expiresAt"`
	Status    string `json:"status"`
}

func TestUS3_RefreshSession_ExtendsExpiry(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	shortenedExpiry := time.Now().UTC().Add(10 * time.Minute)
	_, err := env.pool.Exec(context.Background(),
		"UPDATE sessions SET expires_at = $1 WHERE id = $2",
		shortenedExpiry, created.SessionID,
	)
	require.NoError(t, err)

	resp := env.postJSON(t, fmt.Sprintf("/v1/sessions/%s/refresh", created.SessionID), nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeSessionBody[sessionRefreshResp](t, resp)

	assert.Equal(t, created.SessionID, body.SessionID)
	assert.Equal(t, "active", body.Status)

	newExpiry, err := time.Parse(time.RFC3339, body.ExpiresAt)
	require.NoError(t, err)
	assert.True(t, newExpiry.After(shortenedExpiry),
		"new expiry (%v) should be after shortened original (%v)", newExpiry, shortenedExpiry)
}

func TestUS3_RefreshSession_ExpiredSession_Returns410(t *testing.T) {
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

	resp := env.postJSON(t, fmt.Sprintf("/v1/sessions/%s/refresh", created.SessionID), nil)
	require.Equal(t, http.StatusGone, resp.StatusCode)
	errBody := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "session_gone", errBody.Error)
}

func TestUS3_RefreshSession_RevokedSession_Returns410(t *testing.T) {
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

	resp := env.postJSON(t, fmt.Sprintf("/v1/sessions/%s/refresh", created.SessionID), nil)
	require.Equal(t, http.StatusGone, resp.StatusCode)
	errBody := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "session_gone", errBody.Error)
}

func TestUS3_RefreshSession_NotFound_Returns404(t *testing.T) {
	env := setupSessionTestEnv(t)

	resp := env.postJSON(t, fmt.Sprintf("/v1/sessions/%s/refresh", uuid.New().String()), nil)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	errBody := decodeSessionBody[sessionErrorResp](t, resp)
	assert.Equal(t, "not_found", errBody.Error)
}

func TestUS3_RefreshSession_AuditEvent(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)
	created := env.createSession(t, clientID, secret)

	resp := env.postJSON(t, fmt.Sprintf("/v1/sessions/%s/refresh", created.SessionID), nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	refreshEvt := findSessionAuditEvent(events, "session.refresh")
	require.NotNil(t, refreshEvt, "expected session.refresh audit event")
	assert.Equal(t, "success", refreshEvt.Result.Status)
	assert.Equal(t, created.SessionID, refreshEvt.Target.ID)
}
