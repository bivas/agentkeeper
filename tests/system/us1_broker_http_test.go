//go:build system

package system

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS1_BrokerHTTP_HappyPath(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Create a client in client-admin
	clientID := adminCreateClient(t, env.adminURL, "test-agent")

	// Grant path rule for payments/db-password
	adminGrantPathRule(t, env.adminURL, clientID, "payments/*")

	// Provision credentials in session-manager
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)

	// Create a session
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	// Store a secret at payments/db-password
	writeSecretFile(t, env.secretsDir, "payments/db-password", []byte("super-secret-password"))

	// Access the secret via the broker
	resp := brokerAccessSecret(t, env.brokerURL, token, "payments/db-password")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := readResponseBody(t, resp)

	// Verify correct value returned (base64-encoded)
	valueStr, ok := body["value"].(string)
	require.True(t, ok, "response must contain 'value' field")
	decoded, err := base64.StdEncoding.DecodeString(valueStr)
	require.NoError(t, err)
	assert.Equal(t, "super-secret-password", string(decoded))

	// Verify response has correlationId and accessedAt
	assert.NotEmpty(t, body["correlationId"])
	assert.NotEmpty(t, body["accessedAt"])

	// Verify response does NOT contain backend details
	for k := range body {
		assert.NotEqual(t, "providerType", k, "response must not expose provider type")
		assert.NotEqual(t, "filePath", k, "response must not expose file path")
	}
	assert.False(t, strings.Contains(valueStr, env.secretsDir), "response value must not contain secrets directory path")

	// Verify audit event emitted (M5/T073)
	events := readAuditEvents(t, env.auditDir)
	var accessEvents []map[string]interface{}
	for _, ev := range events {
		if ev["action"] == "secret.access" {
			accessEvents = append(accessEvents, ev)
		}
	}
	require.NotEmpty(t, accessEvents, "expected at least one secret.access audit event")
	lastAccess := accessEvents[len(accessEvents)-1]
	assert.NotEmpty(t, lastAccess["correlationId"], "audit event must contain correlationId")

	actor, _ := lastAccess["actor"].(map[string]interface{})
	if actor != nil {
		assert.NotEmpty(t, actor["id"], "audit event actor must have an ID (client ID)")
	}
	target, _ := lastAccess["target"].(map[string]interface{})
	if target != nil {
		assert.Equal(t, "payments/db-password", target["id"], "audit event target must match the secret path")
	}
}

func TestUS1_BrokerHTTP_NoBackendDetailsInResponse(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "test-agent-2")
	adminGrantPathRule(t, env.adminURL, clientID, "config/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	writeSecretFile(t, env.secretsDir, "config/api-key", []byte("key-12345"))

	resp := brokerAccessSecret(t, env.brokerURL, token, "config/api-key")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := readResponseBody(t, resp)

	for _, key := range []string{"providerType", "filePath", "baseDir", "storagePath"} {
		_, exists := body[key]
		assert.False(t, exists, "response must not contain backend detail key: %s", key)
	}
}

func TestUS1_BrokerHTTP_SizeExceeded(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "test-agent-3")
	adminGrantPathRule(t, env.adminURL, clientID, "large/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	// Write a secret larger than 1 MiB
	oversized := make([]byte, 1<<20+1)
	for i := range oversized {
		oversized[i] = 'x'
	}
	writeSecretFile(t, env.secretsDir, "large/blob", oversized)

	resp := brokerAccessSecret(t, env.brokerURL, token, "large/blob")
	assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "size_exceeded", body["error"])
}
