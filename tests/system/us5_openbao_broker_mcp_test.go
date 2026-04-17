//go:build system

package system

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

// TestUS5_OpenBaoBroker_MCPAuditHeaders_BoundaryE2E (T105 / R2-H1) exercises
// the broker in MCP mode wired to an OpenBao backend with a file audit
// device enabled. It invokes `agentkeeper_secret_get` via mcp-go with a
// SessionContext containing ClientID/SessionID/CorrelationID, then reads
// the server-side OpenBao audit log to assert the three X-Agentkeeper-*
// headers arrived at the OpenBao API.
//
// This is the spec-level SC-005 / FR-008 guarantee at the broker MCP
// boundary (not the provider.Get() code path, which is already covered by
// tests/system/us5_openbao_audit_test.go). Codex H1 required the
// end-to-end exercise because the mcp-go transport code path differs from
// the HTTP code path for SessionContext propagation.
func TestUS5_OpenBaoBroker_MCPAuditHeaders_BoundaryE2E(t *testing.T) {
	auditPath := "/tmp/openbao_audit_mcp.log"
	oe := newOpenBaoTestEnvWithFileAudit(t, auditPath)
	oe.seedKVv2Secret(t, "mcp/password", map[string]interface{}{
		"password": "us5-mcp-audit",
	})

	cfg := openbao.Config{
		Address:   oe.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: oe.tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(oe.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	session := secret.SessionContext{
		SessionID:     "mcp-session-id-h1",
		CorrelationID: "mcp-correlation-id-h1",
	}
	env := setupBrokerMCPTestEnvWithTTL(
		t, time.Hour,
		withMCPSecretProvider(provider),
		withMCPSessionContext(session),
	)

	// Grant the identity source's default client read access to mcp/*.
	adminGrantPathRule(t, env.adminURL, env.clientID, "mcp/*")

	result, err := mcpCallSecretGet(t, env, map[string]any{"path": "mcp/password"})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.False(t, result.IsError, "MCP call must succeed for the broker boundary audit assertion")

	// Best-effort sanity check that the tool actually returned the secret
	// payload; the detailed JSON shape is covered by other MCP tests.
	require.NotEmpty(t, result.Content, "MCP tool result must carry content")
	for _, c := range result.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			if strings.Contains(tc.Text, "error") {
				continue
			}
			var body struct {
				Value string `json:"value"`
			}
			if jerr := json.Unmarshal([]byte(tc.Text), &body); jerr == nil && body.Value != "" {
				if decoded, derr := base64.StdEncoding.DecodeString(body.Value); derr == nil {
					assert.Contains(t, string(decoded), "us5-mcp-audit")
				}
			}
		}
	}

	// Poll the container-side audit log instead of sleeping a fixed
	// quantum (R4-L3). The audit device flushes on write but the
	// container filesystem + docker-cp read path has a small
	// asynchronous delay; require.Eventually makes the expectation
	// explicit and removes a flake-prone time.Sleep.
	var entries []auditRecord
	require.Eventually(t, func() bool {
		raw := oe.readContainerFile(t, auditPath)
		if len(raw) == 0 {
			return false
		}
		entries = auditEntriesForPath(t, raw, "secret/data/mcp/password")
		return len(entries) > 0
	}, 2*time.Second, 25*time.Millisecond,
		"audit entry for secret/data/mcp/password not observed within 2s")

	last := entries[len(entries)-1]
	headers := map[string][]string{}
	for k, v := range last.Request.Headers {
		headers[strings.ToLower(k)] = v
	}
	assert.Equal(t, []string{env.clientID}, headers["x-agentkeeper-client-id"],
		"MCP-mode audit must carry X-Agentkeeper-Client-ID at the OpenBao boundary")
	assert.Equal(t, []string{"mcp-session-id-h1"}, headers["x-agentkeeper-session-id"])
	assert.Equal(t, []string{"mcp-correlation-id-h1"}, headers["x-agentkeeper-correlation-id"])
}
