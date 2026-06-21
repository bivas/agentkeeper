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

	"github.com/bivas/agentkeeper/pkg/audit"
)

func TestUS2_RevokeByID_OperatorAttribution(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader"})
	secret := env.provisionCredential(t, clientID)

	created := env.createSession(t, clientID, secret)

	const operatorID = "test@example.com"
	resp := env.deleteHTTPWithHeader(t, fmt.Sprintf("/v1/sessions/%s", created.SessionID), "X-Operator-Identity", operatorID)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	time.Sleep(200 * time.Millisecond)

	events := env.sessionAuditEvents(t)
	revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
	require.Len(t, revokeEvts, 1, "exactly one session.revoke audit event")
	evt := revokeEvts[0]
	assert.Equal(t, audit.ActorTypeOperator, evt.Actor.Type)
	assert.Equal(t, operatorID, evt.Actor.ID)
	assert.Equal(t, audit.TargetTypeSession, evt.Target.Type)
	assert.Equal(t, created.SessionID, evt.Target.ID)
}

func TestUS2_RevokeByID_SystemAttributionWithoutHeader(t *testing.T) {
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
	revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
	require.Len(t, revokeEvts, 1, "exactly one session.revoke audit event")
	evt := revokeEvts[0]
	assert.Equal(t, audit.ActorTypeSystem, evt.Actor.Type)
	assert.Equal(t, audit.ActorTypeSystem, evt.Actor.ID)
	assert.Equal(t, audit.TargetTypeSession, evt.Target.Type)
	assert.Equal(t, created.SessionID, evt.Target.ID)
}

func (e *sessionTestEnv) deleteHTTPWithHeader(t *testing.T, path, header, value string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.baseURL+path, nil)
	require.NoError(t, err)
	req.Header.Set(header, value)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}
