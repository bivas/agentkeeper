//go:build system

package system

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS2_SimplifiedMCPTool_PathOnly_ReturnsSecret(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	adminGrantPathRule(t, env.adminURL, env.clientID, "app/*")
	writeSecretFile(t, env.secretsDir, "app/db-password", []byte("s3cret-value"))

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "app/db-password"})
	require.NoError(t, err)
	require.False(t, result.IsError, "tool call should succeed")

	text := result.Content[0].(mcp.TextContent).Text
	var resp struct {
		Value         string `json:"value"`
		CorrelationID string `json:"correlationId"`
		AccessedAt    string `json:"accessedAt"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &resp))

	decoded, err := base64.StdEncoding.DecodeString(resp.Value)
	require.NoError(t, err)
	assert.Equal(t, "s3cret-value", string(decoded))
	assert.NotEmpty(t, resp.CorrelationID)
	assert.NotEmpty(t, resp.AccessedAt)
}

func TestUS2_SimplifiedMCPTool_NoSessionTokenInSchema(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)

	listReq := mcp.ListToolsRequest{}
	tools, err := env.mcpClient.Client().ListTools(context.Background(), listReq)
	require.NoError(t, err)

	var secretGetTool *mcp.Tool
	for _, tool := range tools.Tools {
		if tool.Name == "agentkeeper_secret_get" {
			toolCopy := tool
			secretGetTool = &toolCopy
			break
		}
	}
	require.NotNil(t, secretGetTool, "agentkeeper_secret_get tool should exist")

	props := secretGetTool.InputSchema.Properties
	require.NotNil(t, props)

	_, hasPath := props["path"]
	assert.True(t, hasPath, "schema should have path parameter")

	_, hasSessionToken := props["session_token"]
	assert.False(t, hasSessionToken, "schema should NOT have session_token parameter")
}

func TestUS2_SimplifiedMCPTool_UnauthorizedPath_Denied(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	writeSecretFile(t, env.secretsDir, "forbidden/secret", []byte("nope"))

	adminRevokeAllPathRules(t, env.adminURL, env.clientID)

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "forbidden/secret"})
	require.NoError(t, err)
	assert.True(t, result.IsError, "tool call should fail for unauthorized path")

	text := result.Content[0].(mcp.TextContent).Text
	assert.Contains(t, text, "authorization_denied")
}

func TestUS2_SimplifiedMCPTool_MissingPath_ReturnsError(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)

	_, err := identityMCPCallSecretGet(t, env, map[string]any{})
	require.Error(t, err, "tool call should fail with missing path parameter")
}

func TestUS2_SimplifiedMCPTool_SecretNotFound_ReturnsError(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	adminGrantPathRule(t, env.adminURL, env.clientID, "nonexistent/*")

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "nonexistent/path"})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	assert.Contains(t, text, "secret_not_found")
}

func TestUS2_AuditEvent_AuthorizedAccess(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	adminGrantPathRule(t, env.adminURL, env.clientID, "us2-audit/*")
	writeSecretFile(t, env.secretsDir, "us2-audit/test-secret", []byte("audit-data"))

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "us2-audit/test-secret"})
	require.NoError(t, err)
	require.False(t, result.IsError)

	time.Sleep(500 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	var found bool
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "secret.access" {
			meta, _ := e["metadata"].(map[string]interface{})
			if meta != nil && meta["auth_method"] == "caller_identity" {
				found = true
				assert.NotEmpty(t, meta["key_prefix"], "key_prefix must be present")
				assert.NotEmpty(t, meta["key_id"], "key_id must be present")
				assert.NotEmpty(t, meta["session_id"], "session_id must be present")

				actor, _ := e["actor"].(map[string]interface{})
				if actor != nil {
					assert.NotEmpty(t, actor["id"], "actor.id (client_id) must be present")
				}
			}
		}
	}
	assert.True(t, found, "secret.access audit event with caller_identity must be emitted for authorized access")
}

func TestUS2_AuditEvent_UnauthorizedAccess(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	writeSecretFile(t, env.secretsDir, "us2-denied/secret", []byte("denied-data"))
	adminRevokeAllPathRules(t, env.adminURL, env.clientID)

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "us2-denied/secret"})
	require.NoError(t, err)
	assert.True(t, result.IsError, "access to unauthorized path must fail")

	time.Sleep(500 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	var found bool
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "secret.access.denied" {
			meta, _ := e["metadata"].(map[string]interface{})
			if meta != nil && meta["auth_method"] == "caller_identity" {
				found = true
				assert.NotEmpty(t, meta["key_prefix"], "key_prefix must be present in denial event")
				assert.NotEmpty(t, meta["key_id"], "key_id must be present in denial event")
				assert.NotEmpty(t, meta["session_id"], "session_id must be present in denial event")
			}
		}
	}
	assert.True(t, found, "secret.access.denied audit event with identity fields must be emitted for unauthorized access")
}
