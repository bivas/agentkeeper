//go:build system

package system

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS4_AuditTrail_SuccessfulAccess(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us4-success")
	adminGrantPathRule(t, env.adminURL, clientID, "us4/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "us4/api-key", []byte("audit-test-value"))

	resp := brokerAccessSecret(t, env.brokerURL, token, "us4/api-key")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := readResponseBody(t, resp)
	correlationID := body["correlationId"].(string)

	events := readAuditEvents(t, env.auditDir)
	var accessEvent map[string]interface{}
	for _, e := range events {
		action, _ := e["action"].(string)
		target, _ := e["target"].(map[string]interface{})
		if action == "secret.access" && target != nil && target["id"] == "us4/api-key" {
			accessEvent = e
			break
		}
	}
	require.NotNil(t, accessEvent, "expected secret.access audit event for successful retrieval")

	// Verify client ID
	actor, _ := accessEvent["actor"].(map[string]interface{})
	require.NotNil(t, actor)
	assert.Equal(t, clientID, actor["id"], "audit event must include the correct client ID")

	// Verify target path
	target, _ := accessEvent["target"].(map[string]interface{})
	require.NotNil(t, target)
	assert.Equal(t, "us4/api-key", target["id"])
	assert.Equal(t, "secret", target["type"])

	// Verify provider type in metadata
	meta, _ := accessEvent["metadata"].(map[string]interface{})
	if meta != nil {
		assert.NotEmpty(t, meta["provider_type"], "audit event should include provider type")
	}

	// Verify correlation ID links request and audit
	assert.Equal(t, correlationID, accessEvent["correlationId"],
		"audit event correlation ID must match response correlation ID")

	// Verify timestamp
	assert.NotEmpty(t, accessEvent["timestamp"])

	// Verify result status
	result, _ := accessEvent["result"].(map[string]interface{})
	require.NotNil(t, result)
	assert.Equal(t, "success", result["status"])
}

func TestUS4_AuditTrail_AuthorizationDenied(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us4-denied")
	adminGrantPathRule(t, env.adminURL, clientID, "us4/allowed/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	resp := brokerAccessSecret(t, env.brokerURL, token, "us4/forbidden/secret")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp.Body.Close()

	events := readAuditEvents(t, env.auditDir)
	var deniedEvent map[string]interface{}
	for _, e := range events {
		action, _ := e["action"].(string)
		target, _ := e["target"].(map[string]interface{})
		if action == "secret.access.denied" && target != nil && target["id"] == "us4/forbidden/secret" {
			deniedEvent = e
			break
		}
	}
	require.NotNil(t, deniedEvent, "expected secret.access.denied audit event")

	result, _ := deniedEvent["result"].(map[string]interface{})
	require.NotNil(t, result)
	assert.Equal(t, "denied", result["status"])
	assert.NotEmpty(t, result["reason"], "denied event must include a denial reason")
	assert.NotEmpty(t, deniedEvent["correlationId"])
}

func TestUS4_AuditTrail_InvalidSession(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp := brokerAccessSecret(t, env.brokerURL, "invalid-bogus-token", "us4/any-path")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp.Body.Close()

	// The broker audit emitter is intentionally async (channel + drain
	// goroutine in internal/broker/service/audit_emitter.go) so the
	// HTTP 401 can return to the caller before the unauthenticated
	// event is fsynced to disk. The other US-4 tests do a full
	// session-provisioning handshake before the bogus access, which
	// gives the drain goroutine plenty of time to flush. The
	// invalid-session path returns synchronously after a single token
	// lookup, which is too fast under full-suite load. Poll the audit
	// directory until the expected event appears (CC-R8-H1 ride-along
	// / AGE-422 — deterministic retry wrapper around the load-
	// sensitive audit-event assertion).
	var unauthEvent map[string]interface{}
	require.Eventually(t, func() bool {
		events := readAuditEvents(t, env.auditDir)
		for _, e := range events {
			if action, _ := e["action"].(string); action == "secret.access.unauthenticated" {
				unauthEvent = e
				return true
			}
		}
		return false
	}, 5*time.Second, 50*time.Millisecond,
		"expected secret.access.unauthenticated audit event on disk within the async-drain budget")

	result, _ := unauthEvent["result"].(map[string]interface{})
	require.NotNil(t, result)
	assert.Equal(t, "denied", result["status"])
	assert.NotEmpty(t, unauthEvent["correlationId"])
}

func TestUS4_AuditTrail_ProviderError(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us4-err")
	adminGrantPathRule(t, env.adminURL, clientID, "us4/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	// Write then remove the secret to trigger a provider error
	secretPath := "us4/vanished-key"
	writeSecretFile(t, env.secretsDir, secretPath, []byte("temp-value"))
	require.NoError(t, os.Remove(filepath.Join(env.secretsDir, secretPath)))

	resp := brokerAccessSecret(t, env.brokerURL, token, secretPath)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp.Body.Close()

	events := readAuditEvents(t, env.auditDir)
	var errEvent map[string]interface{}
	for _, e := range events {
		action, _ := e["action"].(string)
		target, _ := e["target"].(map[string]interface{})
		if action == "secret.access.error" && target != nil && target["id"] == secretPath {
			errEvent = e
			break
		}
	}
	require.NotNil(t, errEvent, "expected secret.access.error audit event for provider failure")

	result, _ := errEvent["result"].(map[string]interface{})
	require.NotNil(t, result)
	assert.Equal(t, "error", result["status"])

	// Verify the error event does NOT leak secret values or backend paths
	reason, _ := result["reason"].(string)
	assert.False(t, strings.Contains(reason, env.secretsDir),
		"audit error event must not contain backend filesystem paths")
	assert.False(t, strings.Contains(reason, "temp-value"),
		"audit error event must not contain secret values")

	assert.NotEmpty(t, errEvent["correlationId"])
}

func TestUS4_AuditTrail_CorrelationIDsLinkAllEvents(t *testing.T) {
	env := setupBrokerTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "us4-corr")
	adminGrantPathRule(t, env.adminURL, clientID, "us4/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "us4/corr-secret", []byte("corr-value"))

	// Generate events for each type: success, denied, unauthenticated
	resp := brokerAccessSecret(t, env.brokerURL, token, "us4/corr-secret")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	successBody := readResponseBody(t, resp)
	successCorrID := successBody["correlationId"].(string)

	resp = brokerAccessSecret(t, env.brokerURL, token, "forbidden/path")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	deniedBody := readResponseBody(t, resp)
	deniedCorrID := deniedBody["correlationId"].(string)

	resp = brokerAccessSecret(t, env.brokerURL, "no-such-token", "us4/any")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	unauthBody := readResponseBody(t, resp)
	unauthCorrID := unauthBody["correlationId"].(string)

	// All correlation IDs must be unique per request
	assert.NotEqual(t, successCorrID, deniedCorrID)
	assert.NotEqual(t, successCorrID, unauthCorrID)
	assert.NotEqual(t, deniedCorrID, unauthCorrID)

	// Each audit event must carry the matching correlation ID
	events := readAuditEvents(t, env.auditDir)

	corrIDsByAction := make(map[string][]string)
	for _, e := range events {
		action, _ := e["action"].(string)
		cid, _ := e["correlationId"].(string)
		if cid != "" {
			corrIDsByAction[action] = append(corrIDsByAction[action], cid)
		}
	}

	assert.Contains(t, corrIDsByAction["secret.access"], successCorrID,
		"success audit event must carry the response correlation ID")
	assert.Contains(t, corrIDsByAction["secret.access.denied"], deniedCorrID,
		"denied audit event must carry the response correlation ID")
	assert.Contains(t, corrIDsByAction["secret.access.unauthenticated"], unauthCorrID,
		"unauthenticated audit event must carry the response correlation ID")
}
