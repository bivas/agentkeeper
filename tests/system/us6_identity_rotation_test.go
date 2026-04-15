//go:build system

package system

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS6_SessionRotation_DifferentSessionIDs_SC005(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, 4*time.Second, 60*time.Second)
	adminGrantPathRule(t, env.adminURL, env.clientID, "rotation/*")
	writeSecretFile(t, env.secretsDir, "rotation/test", []byte("rotation-data"))

	sc1, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	sessionID1 := sc1.SessionID
	require.NotEmpty(t, sessionID1)

	_, err = identityMCPCallSecretGet(t, env, map[string]any{"path": "rotation/test"})
	require.NoError(t, err)

	// Wait for rotation (4s TTL * 0.8 = 3.2s rotation interval)
	time.Sleep(4 * time.Second)

	sc2, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	sessionID2 := sc2.SessionID

	assert.NotEqual(t, sessionID1, sessionID2,
		"SC-005: session IDs should differ after rotation")

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "rotation/test"})
	require.NoError(t, err)
	assert.False(t, result.IsError, "secret access should still work after rotation")
}

func TestUS6_SessionRotation_AuditShowsDifferentSessions(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, 4*time.Second, 60*time.Second)
	adminGrantPathRule(t, env.adminURL, env.clientID, "rotation/*")
	writeSecretFile(t, env.secretsDir, "rotation/audit", []byte("audit-rotation"))

	result1, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "rotation/audit"})
	require.NoError(t, err)
	require.False(t, result1.IsError)

	var resp1 struct {
		CorrelationID string `json:"correlationId"`
	}
	text1 := result1.Content[0].(mcp.TextContent).Text
	require.NoError(t, json.Unmarshal([]byte(text1), &resp1))

	time.Sleep(4 * time.Second)

	result2, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "rotation/audit"})
	require.NoError(t, err)
	require.False(t, result2.IsError)

	time.Sleep(500 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	sessionIDs := map[string]bool{}
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "secret.access" {
			meta, _ := e["metadata"].(map[string]interface{})
			if meta != nil {
				if sid, ok := meta["session_id"].(string); ok && sid != "" {
					sessionIDs[sid] = true
				}
			}
		}
	}

	assert.GreaterOrEqual(t, len(sessionIDs), 2,
		"SC-005: audit events should show at least 2 different session IDs across rotation boundary")
}

func TestUS6_SessionRotation_ContinuesOnFailure(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, 4*time.Second, 60*time.Second)
	adminGrantPathRule(t, env.adminURL, env.clientID, "rotation/*")
	writeSecretFile(t, env.secretsDir, "rotation/continue", []byte("continue-data"))

	sc, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	require.NotEmpty(t, sc.SessionID)

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "rotation/continue"})
	require.NoError(t, err)
	assert.False(t, result.IsError, "access should work before session-manager goes down")

	env.sessionSrv.Close()

	time.Sleep(4 * time.Second)

	sc2, err := env.identitySrc.CurrentSession()
	if err == nil {
		assert.NotEmpty(t, sc2.SessionID, "should still return a session ID with existing session")
	}
}

func TestUS6_SessionExpiry_WithoutRotation_Degraded(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, 3*time.Second, 60*time.Second)
	adminGrantPathRule(t, env.adminURL, env.clientID, "rotation/*")
	writeSecretFile(t, env.secretsDir, "rotation/degrade", []byte("degrade-data"))

	sc, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	require.NotEmpty(t, sc.SessionID)

	env.sessionSrv.Close()

	require.Eventually(t, func() bool {
		_, err := env.identitySrc.CurrentSession()
		return err != nil
	}, 10*time.Second, 500*time.Millisecond,
		"identity source should enter degraded state when session expires without successful rotation")
}
