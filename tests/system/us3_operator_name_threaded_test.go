//go:build system

package system

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestUS3_OperatorNameThreaded verifies SC-003: the operator name survives from
// request through to the emitted JSONL record and matches across both services
// for the same operator; system actions leave actor.name empty.
func TestUS3_OperatorNameThreaded(t *testing.T) {
	const operatorName = "alice"

	t.Run("client-admin operator action carries actor.name", func(t *testing.T) {
		env := setupAdminTestEnv(t)

		body, err := json.Marshal(map[string]interface{}{
			"displayName": "us3-op-client-" + uuid.New().String()[:8],
		})
		require.NoError(t, err)

		req, err := http.NewRequest(http.MethodPost, env.baseURL+"/v1/clients", bytes.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		withOperatorHeaders(req, operatorName, "alice@example.com")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		_ = decodeBody[adminClientResp](t, resp)

		time.Sleep(200 * time.Millisecond)
		evt := findLatestAuditEventByAction(readAuditEventsFromDir(t, env.auditDir), "client.create")
		require.NotNil(t, evt, "expected client.create audit event")
		require.Equal(t, operatorName, evt.Actor.Name, "operator name must reach audit record")
		assertOperatorActor(t, evt.Actor, operatorName)
	})

	t.Run("session-manager operator action carries actor.name", func(t *testing.T) {
		env := setupSessionTestEnv(t)
		clientID := uuid.New().String()

		env.setMockAdminActiveClient([]string{"reader"})
		secret := env.provisionCredential(t, clientID)
		env.createSession(t, clientID, secret)

		req, err := http.NewRequest(http.MethodDelete, env.baseURL+fmt.Sprintf("/v1/sessions/by-client/%s", clientID), nil)
		require.NoError(t, err)
		withOperatorHeaders(req, operatorName, "alice@example.com")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_ = decodeSessionBody[sessionRevokeResp](t, resp)

		time.Sleep(200 * time.Millisecond)
		events := env.sessionAuditEvents(t)
		revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
		require.NotEmpty(t, revokeEvts, "expected session.revoke audit events")
		for _, evt := range revokeEvts {
			require.Equal(t, operatorName, evt.Actor.Name, "operator name must reach audit record")
			assertOperatorActor(t, evt.Actor, operatorName)
		}
	})

	t.Run("system action leaves actor.name empty", func(t *testing.T) {
		env := setupAdminTestEnv(t)

		body, err := json.Marshal(map[string]interface{}{
			"displayName": "us3-sys-client-" + uuid.New().String()[:8],
		})
		require.NoError(t, err)

		req, err := http.NewRequest(http.MethodPost, env.baseURL+"/v1/clients", bytes.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		_ = decodeBody[adminClientResp](t, resp)

		time.Sleep(200 * time.Millisecond)
		evt := findLatestAuditEventByAction(readAuditEventsFromDir(t, env.auditDir), "client.create")
		require.NotNil(t, evt, "expected client.create audit event")
		assertSystemActor(t, evt.Actor)
	})
}
