//go:build system

package system

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

type bffSessionsRevokedResp struct {
	ClientID     string `json:"clientId"`
	RevokedCount int    `json:"revokedCount"`
}

// TestUS6_BFFUsersRevokeSessions verifies revoke-all returns the revoked count,
// emits a dashboard-api session.revoke_all intent (including zero-count), and
// pairs with session-manager session.revoke downstream events.
func TestUS6_BFFUsersRevokeSessions(t *testing.T) {
	const (
		operatorName  = "Eve Operator"
		operatorEmail = "eve@example.com"
	)

	env := setupBFFUsersTestEnv(t)

	t.Run("revokes all active sessions with paired audit", func(t *testing.T) {
		client := createBFFUsersTestClient(t, env, "bff-us6-revoke")
		_, secret := sessionProvisionCredentials(t, env.sessionURL, client.ID)
		sessionCreateSession(t, env.sessionURL, client.ID, secret)
		sessionCreateSession(t, env.sessionURL, client.ID, secret)
		sessionCreateSession(t, env.sessionURL, client.ID, secret)

		before := env.auditEventCount(t)
		resp := env.postJSONWithOperator(t, "/api/users/"+client.ID+"/sessions/revoke-all", map[string]interface{}{}, operatorName, operatorEmail)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		result := decodeBody[bffSessionsRevokedResp](t, resp)
		assert.Equal(t, client.ID, result.ClientID)
		assert.Equal(t, 3, result.RevokedCount)

		time.Sleep(200 * time.Millisecond)
		after := readAuditEventsFromDir(t, env.auditDir)
		require.GreaterOrEqual(t, len(after), before+4, "revoke-all should emit BFF intent + session-manager events")

		intent := findLatestAuditEventBySourceAction(after, "dashboard-api", "session.revoke_all")
		require.NotNil(t, intent, "expected dashboard-api session.revoke_all intent")
		assert.Equal(t, audit.TargetTypeClient, intent.Target.Type)
		assert.Equal(t, client.ID, intent.Target.ID)
		assert.Equal(t, "3", intent.Metadata["revoked_count"])
		assert.Equal(t, audit.ResultStatusSuccess, intent.Result.Status)
		assertOperatorActor(t, intent.Actor, operatorName)

		var smRevokes []audit.Event
		for _, evt := range findAllSessionAuditEvents(after, "session.revoke") {
			if evt.Source.Service == "session-manager" {
				smRevokes = append(smRevokes, evt)
			}
		}
		assert.Len(t, smRevokes, 3, "session-manager should emit one session.revoke per revoked session")
	})

	t.Run("zero sessions still records intent", func(t *testing.T) {
		client := createBFFUsersTestClient(t, env, "bff-us6-zero")

		before := env.auditEventCount(t)
		resp := env.postJSONWithOperator(t, "/api/users/"+client.ID+"/sessions/revoke-all", map[string]interface{}{}, operatorName, operatorEmail)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		result := decodeBody[bffSessionsRevokedResp](t, resp)
		assert.Equal(t, client.ID, result.ClientID)
		assert.Equal(t, 0, result.RevokedCount)

		time.Sleep(200 * time.Millisecond)
		after := readAuditEventsFromDir(t, env.auditDir)
		require.Greater(t, len(after), before, "zero-count revoke-all should still emit intent")

		intent := findLatestAuditEventBySourceAction(after, "dashboard-api", "session.revoke_all")
		require.NotNil(t, intent, "expected dashboard-api session.revoke_all intent for zero count")
		assert.Equal(t, client.ID, intent.Target.ID)
		assert.Equal(t, "0", intent.Metadata["revoked_count"])
		assert.Equal(t, audit.ResultStatusSuccess, intent.Result.Status)
		assertOperatorActor(t, intent.Actor, operatorName)
	})
}
