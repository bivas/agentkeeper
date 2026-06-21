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

	"github.com/bivas/agentkeeper/pkg/audit"
)

// TestUS2_SystemDefaultAttribution verifies SC-002: mutating actions without
// operator headers attribute to system; mixed traffic attributes each event
// per its originating request.
func TestUS2_SystemDefaultAttribution(t *testing.T) {
	t.Run("client-admin without operator headers", func(t *testing.T) {
		env := setupAdminTestEnv(t)

		body, err := json.Marshal(map[string]interface{}{
			"displayName": "us2-sys-client-" + uuid.New().String()[:8],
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

	t.Run("session-manager without operator headers", func(t *testing.T) {
		env := setupSessionTestEnv(t)
		clientID := uuid.New().String()

		env.setMockAdminActiveClient([]string{"reader"})
		secret := env.provisionCredential(t, clientID)
		env.createSession(t, clientID, secret)

		req, err := http.NewRequest(http.MethodDelete, env.baseURL+fmt.Sprintf("/v1/sessions/by-client/%s", clientID), nil)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		_ = decodeSessionBody[sessionRevokeResp](t, resp)

		time.Sleep(200 * time.Millisecond)
		events := env.sessionAuditEvents(t)
		revokeEvts := findAllSessionAuditEvents(events, "session.revoke")
		require.NotEmpty(t, revokeEvts, "expected session.revoke audit events")
		for _, evt := range revokeEvts {
			assertSystemActor(t, evt.Actor)
		}
	})

	t.Run("mixed-traffic alternating attribution", func(t *testing.T) {
		env := setupAdminTestEnv(t)
		const operatorName = "alice"

		type requestSpec struct {
			withOperator bool
		}
		specs := []requestSpec{
			{withOperator: false},
			{withOperator: true},
			{withOperator: false},
			{withOperator: true},
		}

		baselineCount := len(readAuditEventsFromDir(t, env.auditDir))

		for i, spec := range specs {
			body, err := json.Marshal(map[string]interface{}{
				"displayName": fmt.Sprintf("us2-mixed-%d-%s", i, uuid.New().String()[:8]),
			})
			require.NoError(t, err)

			req, err := http.NewRequest(http.MethodPost, env.baseURL+"/v1/clients", bytes.NewReader(body))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			if spec.withOperator {
				withOperatorHeaders(req, operatorName, "alice@example.com")
			}

			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			require.Equal(t, http.StatusCreated, resp.StatusCode)
			_ = decodeBody[adminClientResp](t, resp)
		}

		time.Sleep(300 * time.Millisecond)
		allEvents := readAuditEventsFromDir(t, env.auditDir)
		createEvents := filterAuditEventsByAction(allEvents[baselineCount:], "client.create")
		require.Len(t, createEvents, len(specs), "expected one client.create event per request")

		for i, spec := range specs {
			if spec.withOperator {
				assertOperatorActor(t, createEvents[i].Actor, operatorName)
			} else {
				assertSystemActor(t, createEvents[i].Actor)
			}
		}
	})
}

func filterAuditEventsByAction(events []audit.Event, action string) []audit.Event {
	var result []audit.Event
	for _, evt := range events {
		if evt.Action == action {
			result = append(result, evt)
		}
	}
	return result
}
