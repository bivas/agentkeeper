//go:build system

package system

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS2_SessionValidation_ValidSession(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us2-valid")
	adminGrantPathRule(t, env.adminURL, clientID, "us2/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "us2/secret", []byte("valid-session-value"))

	resp := brokerAccessSecret(t, env.brokerURL, token, "us2/secret")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
}

func TestUS2_SessionValidation_ExpiredSession(t *testing.T) {
	env := setupBrokerTestEnvWithTTL(t, 1*time.Second)

	clientID := adminCreateClient(t, env.adminURL, "us2-expired")
	adminGrantPathRule(t, env.adminURL, clientID, "us2/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "us2/expired-secret", []byte("should-not-see"))

	time.Sleep(2 * time.Second)

	resp := brokerAccessSecret(t, env.brokerURL, token, "us2/expired-secret")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "authentication_failed", body["error"])

	events := readAuditEvents(t, env.auditDir)
	var unauthEvents []map[string]interface{}
	for _, e := range events {
		if action, _ := e["action"].(string); action == "secret.access.unauthenticated" {
			unauthEvents = append(unauthEvents, e)
		}
	}
	assert.NotEmpty(t, unauthEvents, "expected secret.access.unauthenticated audit event for expired session")
}

func TestUS2_SessionValidation_RevokedSession(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us2-revoked")
	adminGrantPathRule(t, env.adminURL, clientID, "us2/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "us2/revoked-secret", []byte("should-not-see"))

	// Verify token works before revocation
	resp := brokerAccessSecret(t, env.brokerURL, token, "us2/revoked-secret")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	sessionRevokeByClient(t, env.sessionURL, clientID)

	resp = brokerAccessSecret(t, env.brokerURL, token, "us2/revoked-secret")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "authentication_failed", body["error"])

	events := readAuditEvents(t, env.auditDir)
	foundUnauthEvent := false
	for _, e := range events {
		if action, _ := e["action"].(string); action == "secret.access.unauthenticated" {
			foundUnauthEvent = true
			break
		}
	}
	assert.True(t, foundUnauthEvent, "expected secret.access.unauthenticated audit event for revoked session")
}

func TestUS2_SessionValidation_NonExistentToken(t *testing.T) {
	env := setupBrokerTestEnv(t)
	writeSecretFile(t, env.secretsDir, "us2/nonexist-secret", []byte("should-not-see"))

	resp := brokerAccessSecret(t, env.brokerURL, "totally-bogus-token-that-does-not-exist", "us2/nonexist-secret")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "authentication_failed", body["error"])

	events := readAuditEvents(t, env.auditDir)
	foundUnauthEvent := false
	for _, e := range events {
		if action, _ := e["action"].(string); action == "secret.access.unauthenticated" {
			foundUnauthEvent = true
			break
		}
	}
	assert.True(t, foundUnauthEvent, "expected secret.access.unauthenticated audit event for non-existent token")
}

func TestUS2_SessionValidation_SessionManagerUnavailable(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us2-unavail")
	adminGrantPathRule(t, env.adminURL, clientID, "us2/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "us2/unavail-secret", []byte("should-not-see"))

	// Verify works before shutdown
	resp := brokerAccessSecret(t, env.brokerURL, token, "us2/unavail-secret")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	// Simulate session-manager unavailability
	env.sessionSrv.Close()

	resp = brokerAccessSecret(t, env.brokerURL, token, "us2/unavail-secret")
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode,
		"fail-closed: session-manager unavailability must deny the request")

	body := readResponseBody(t, resp)
	assert.Equal(t, "dependency_unavailable", body["error"])
}
