//go:build system

package system

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS5_BrokerMCP_HappyPath(t *testing.T) {
	env := setupBrokerMCPTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "mcp-agent")
	adminGrantPathRule(t, env.adminURL, clientID, "payments/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "payments/db-password", []byte("mcp-secret-value"))

	result, err := mcpCallSecretGet(t, env, map[string]any{
		"session_token": token,
		"path":          "payments/db-password",
	})
	require.NoError(t, err)
	assert.False(t, result.IsError, "expected success via MCP")

	text := extractTextContent(t, result)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))

	valueStr, ok := body["value"].(string)
	require.True(t, ok, "response must contain 'value' field")
	decoded, err := base64.StdEncoding.DecodeString(valueStr)
	require.NoError(t, err)
	assert.Equal(t, "mcp-secret-value", string(decoded))
	assert.NotEmpty(t, body["correlationId"])
	assert.NotEmpty(t, body["accessedAt"])
}

func TestUS5_BrokerMCP_InvalidSession(t *testing.T) {
	env := setupBrokerMCPTestEnv(t)

	result, err := mcpCallSecretGet(t, env, map[string]any{
		"session_token": "non-existent-token",
		"path":          "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected error for invalid session via MCP")

	text := extractTextContent(t, result)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "authentication_failed", body["error"])
}

func TestUS5_BrokerMCP_Unauthorized(t *testing.T) {
	env := setupBrokerMCPTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "mcp-agent-unauth")
	adminGrantPathRule(t, env.adminURL, clientID, "payments/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)

	result, err := mcpCallSecretGet(t, env, map[string]any{
		"session_token": token,
		"path":          "admin/master-key",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected authz error via MCP")

	text := extractTextContent(t, result)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "authorization_denied", body["error"])
}

func TestUS5_BrokerMCP_MissingParams(t *testing.T) {
	env := setupBrokerMCPTestEnv(t)

	_, err := mcpCallSecretGet(t, env, map[string]any{
		"path": "payments/db-password",
	})
	require.Error(t, err, "expected JSON-RPC error for missing session_token, not a tool result")
	assert.Contains(t, err.Error(), "session_token")
}

func TestUS5_BrokerMCP_AuditParity(t *testing.T) {
	env := setupBrokerMCPTestEnv(t)

	clientID := adminCreateClient(t, env.adminURL, "mcp-audit-agent")
	adminGrantPathRule(t, env.adminURL, clientID, "audit/*")
	credClientID, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	token := sessionCreateSession(t, env.sessionURL, credClientID, credSecret)
	writeSecretFile(t, env.secretsDir, "audit/key", []byte("audit-value"))

	result, err := mcpCallSecretGet(t, env, map[string]any{
		"session_token": token,
		"path":          "audit/key",
	})
	require.NoError(t, err)
	assert.False(t, result.IsError)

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
}

func TestUS5_BrokerMCP_TransportParity_WithHTTP(t *testing.T) {
	httpEnv := setupBrokerTestEnv(t)
	mcpEnv := setupBrokerMCPTestEnv(t)

	for _, e := range []struct {
		name     string
		adminURL string
		sessURL  string
		secrDir  string
	}{
		{"http", httpEnv.adminURL, httpEnv.sessionURL, httpEnv.secretsDir},
		{"mcp", mcpEnv.adminURL, mcpEnv.sessionURL, mcpEnv.secretsDir},
	} {
		clientID := adminCreateClient(t, e.adminURL, "parity-"+e.name)
		adminGrantPathRule(t, e.adminURL, clientID, "parity/*")
		credID, credSec := sessionProvisionCredentials(t, e.sessURL, clientID)
		token := sessionCreateSession(t, e.sessURL, credID, credSec)
		writeSecretFile(t, e.secrDir, "parity/key", []byte("parity-value"))

		if e.name == "http" {
			resp := brokerAccessSecret(t, httpEnv.brokerURL, token, "parity/key")
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			body := readResponseBody(t, resp)
			assert.NotEmpty(t, body["value"])
			assert.NotEmpty(t, body["correlationId"])
		} else {
			result, err := mcpCallSecretGet(t, mcpEnv, map[string]any{
				"session_token": token,
				"path":          "parity/key",
			})
			require.NoError(t, err)
			assert.False(t, result.IsError)
			text := extractTextContent(t, result)
			var body map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(text), &body))
			assert.NotEmpty(t, body["value"])
			assert.NotEmpty(t, body["correlationId"])
		}
	}

	httpEvents := readAuditEvents(t, httpEnv.auditDir)
	mcpEvents := readAuditEvents(t, mcpEnv.auditDir)

	httpAccessCount := countEventsByAction(httpEvents, "secret.access")
	mcpAccessCount := countEventsByAction(mcpEvents, "secret.access")
	assert.Equal(t, httpAccessCount, mcpAccessCount,
		"MCP and HTTP should produce same number of audit events for identical scenarios")
}

func extractTextContent(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, result.Content, "expected at least one content block")
	tc, ok := result.Content[0].(mcp.TextContent)
	require.True(t, ok, "expected TextContent, got %T", result.Content[0])
	return tc.Text
}

func TestUS5_BrokerMCP_ErrorPathParity_SecretNotFound(t *testing.T) {
	mcpEnv := setupBrokerMCPTestEnv(t)

	clientID := adminCreateClient(t, mcpEnv.adminURL, "mcp-notfound")
	adminGrantPathRule(t, mcpEnv.adminURL, clientID, "missing/*")
	credID, credSec := sessionProvisionCredentials(t, mcpEnv.sessionURL, clientID)
	token := sessionCreateSession(t, mcpEnv.sessionURL, credID, credSec)

	result, err := mcpCallSecretGet(t, mcpEnv, map[string]any{
		"session_token": token,
		"path":          "missing/secret",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected isError for not-found secret via MCP")

	text := extractTextContent(t, result)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "secret_not_found", body["error"])
}

func TestUS5_BrokerMCP_ErrorPathParity_SizeExceeded(t *testing.T) {
	mcpEnv := setupBrokerMCPTestEnv(t)

	clientID := adminCreateClient(t, mcpEnv.adminURL, "mcp-oversized")
	adminGrantPathRule(t, mcpEnv.adminURL, clientID, "large/*")
	credID, credSec := sessionProvisionCredentials(t, mcpEnv.sessionURL, clientID)
	token := sessionCreateSession(t, mcpEnv.sessionURL, credID, credSec)

	oversized := make([]byte, 1<<20+1)
	for i := range oversized {
		oversized[i] = 'x'
	}
	writeSecretFile(t, mcpEnv.secretsDir, "large/blob", oversized)

	result, err := mcpCallSecretGet(t, mcpEnv, map[string]any{
		"session_token": token,
		"path":          "large/blob",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected isError for oversized secret via MCP")

	text := extractTextContent(t, result)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "size_exceeded", body["error"])
}

func TestUS5_BrokerMCP_ErrorPathParity_DependencyUnavailable(t *testing.T) {
	mcpEnv := setupBrokerMCPTestEnv(t)

	mcpEnv.sessionSrv.Close()

	result, err := mcpCallSecretGet(t, mcpEnv, map[string]any{
		"session_token": "any-token",
		"path":          "some/path",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected isError for dependency unavailable via MCP")

	text := extractTextContent(t, result)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "dependency_unavailable", body["error"])
}

func countEventsByAction(events []map[string]interface{}, action string) int {
	count := 0
	for _, ev := range events {
		if ev["action"] == action {
			count++
		}
	}
	return count
}
