//go:build system

package system

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS6_BrokerProvider_CorrectRetrieval(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us6-agent")
	adminGrantPathRule(t, env.adminURL, clientID, "svc/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	secrets := map[string]string{
		"svc/db-password": "db-pass-value",
		"svc/api-key":     "api-key-value",
		"svc/tls-cert":    "-----BEGIN CERTIFICATE-----\nMIIBxTCCA...",
	}
	for path, value := range secrets {
		writeSecretFile(t, env.secretsDir, path, []byte(value))
	}

	for path, expected := range secrets {
		resp := brokerAccessSecret(t, env.brokerURL, token, path)
		require.Equal(t, http.StatusOK, resp.StatusCode, "expected 200 for path %s", path)

		body := readResponseBody(t, resp)
		valueStr, ok := body["value"].(string)
		require.True(t, ok, "response must contain 'value'")
		decoded, err := base64.StdEncoding.DecodeString(valueStr)
		require.NoError(t, err)
		assert.Equal(t, expected, string(decoded), "wrong value for %s", path)
	}
}

func TestUS6_BrokerProvider_NotFound_NoFilePaths(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us6-agent-nf")
	adminGrantPathRule(t, env.adminURL, clientID, "missing/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	resp := brokerAccessSecret(t, env.brokerURL, token, "missing/nonexistent")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "secret_not_found", body["error"])

	msg, _ := body["message"].(string)
	assert.False(t, strings.Contains(msg, env.secretsDir),
		"error message must not expose filesystem path")
	assert.False(t, strings.Contains(msg, "/"),
		"error message must not contain path separators")
}

func TestUS6_BrokerProvider_CorruptedFile_NoBackendDetails(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us6-agent-corrupt")
	adminGrantPathRule(t, env.adminURL, clientID, "corrupt/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	corruptPath := filepath.Join(env.secretsDir, "corrupt", "bad-secret")
	require.NoError(t, os.MkdirAll(filepath.Dir(corruptPath), 0o755))
	require.NoError(t, os.WriteFile(corruptPath, []byte{0xFF, 0xFE, 0xFD}, 0o644))

	resp := brokerAccessSecret(t, env.brokerURL, token, "corrupt/bad-secret")
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)

	body := readResponseBody(t, resp)
	assert.Equal(t, "internal_error", body["error"])

	msg, _ := body["message"].(string)
	assert.False(t, strings.Contains(msg, env.secretsDir),
		"error must not expose filesystem path")
	assert.False(t, strings.Contains(msg, "decrypt"),
		"error must not expose decryption details")
	assert.False(t, strings.Contains(msg, "file"),
		"error must not expose provider type")
	assert.Equal(t, "Internal server error", msg,
		"error must be a fixed broker-level message")
}

func TestUS6_BrokerProvider_FixedMessages(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us6-agent-msgs")
	adminGrantPathRule(t, env.adminURL, clientID, "test/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	// Not-found case
	resp := brokerAccessSecret(t, env.brokerURL, token, "test/does-not-exist")
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	body := readResponseBody(t, resp)
	assert.Equal(t, "Secret not found", body["message"],
		"not-found must use fixed message")

	// Corrupted file case
	corruptPath := filepath.Join(env.secretsDir, "test", "corrupted")
	require.NoError(t, os.MkdirAll(filepath.Dir(corruptPath), 0o755))
	require.NoError(t, os.WriteFile(corruptPath, []byte{0xFF, 0xFE}, 0o644))

	resp2 := brokerAccessSecret(t, env.brokerURL, token, "test/corrupted")
	require.Equal(t, http.StatusInternalServerError, resp2.StatusCode)
	body2 := readResponseBody(t, resp2)
	assert.Equal(t, "Internal server error", body2["message"],
		"internal error must use fixed message")
}
