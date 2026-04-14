//go:build system

package system

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS3_AuthorizationEnforcement_AuthorizedPath(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us3-authz")
	adminGrantPathRule(t, env.adminURL, clientID, "payments/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "payments/db-password", []byte("pay-secret"))

	resp := brokerAccessSecret(t, env.brokerURL, token, "payments/db-password")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
}

func TestUS3_AuthorizationEnforcement_UnauthorizedPath(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us3-unauth")
	adminGrantPathRule(t, env.adminURL, clientID, "payments/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "admin/master-key", []byte("top-secret"))

	resp := brokerAccessSecret(t, env.brokerURL, token, "admin/master-key")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "authorization_denied", body["error"])

	// Verify only secret.access.denied event (no secret.access success) for the denied request
	events := readAuditEvents(t, env.auditDir)
	var deniedEvents []map[string]interface{}
	var successEventsForAdmin []map[string]interface{}
	for _, e := range events {
		action, _ := e["action"].(string)
		target, _ := e["target"].(map[string]interface{})
		var path string
		if target != nil {
			path, _ = target["id"].(string)
		}
		if action == "secret.access.denied" && path == "admin/master-key" {
			deniedEvents = append(deniedEvents, e)
		}
		if action == "secret.access" && path == "admin/master-key" {
			successEventsForAdmin = append(successEventsForAdmin, e)
		}
	}
	assert.NotEmpty(t, deniedEvents, "expected secret.access.denied audit event for unauthorized path")
	assert.Empty(t, successEventsForAdmin, "no secret.access event should exist for denied path (no provider I/O)")
}

func TestUS3_AuthorizationEnforcement_ClientAdminUnavailable(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us3-unavail")
	adminGrantPathRule(t, env.adminURL, clientID, "payments/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "payments/db-password", []byte("pay-secret"))

	// Verify works before shutdown
	resp := brokerAccessSecret(t, env.brokerURL, token, "payments/db-password")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	// Simulate client-admin unavailability
	env.adminSrv.Close()

	resp = brokerAccessSecret(t, env.brokerURL, token, "payments/db-password")
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode,
		"fail-closed: client-admin unavailability must deny the request")

	body := readResponseBody(t, resp)
	assert.Equal(t, "dependency_unavailable", body["error"])
}

func TestUS3_AuthorizationEnforcement_RevokedRule_NoBrokerCache(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us3-revoke")
	ruleID := adminGrantPathRuleReturnID(t, env.adminURL, clientID, "payments/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "payments/db-password", []byte("pay-secret"))

	// Access succeeds while rule is active
	resp := brokerAccessSecret(t, env.brokerURL, token, "payments/db-password")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	// Revoke the path rule
	adminRevokePathRule(t, env.adminURL, clientID, ruleID)

	// Next request must be denied — broker does not cache authorization
	resp = brokerAccessSecret(t, env.brokerURL, token, "payments/db-password")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "authorization_denied", body["error"])

	events := readAuditEvents(t, env.auditDir)
	foundDeniedAfterRevoke := false
	for _, e := range events {
		if action, _ := e["action"].(string); action == "secret.access.denied" {
			foundDeniedAfterRevoke = true
			break
		}
	}
	assert.True(t, foundDeniedAfterRevoke, "expected secret.access.denied audit event after rule revocation")
}
