//go:build system

package system

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	sessionclient "github.com/bivas/agentkeeper/internal/broker/client/session"
	brokeridentity "github.com/bivas/agentkeeper/internal/broker/identity"
	brokersvc "github.com/bivas/agentkeeper/internal/broker/service"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func TestUS4_CreateKey_AuditEvent(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us4-create-audit")
	_ = sessionCreateAPIKey(t, env.sessionURL, clientID)

	time.Sleep(200 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	var found bool
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "apikey.created" {
			meta, _ := e["metadata"].(map[string]interface{})
			if meta != nil && meta["client_id"] == clientID {
				found = true
				assert.Equal(t, "[REDACTED]", meta["key_id"], "key_id must be redacted by audit sanitizer")
				assert.Equal(t, "[REDACTED]", meta["key_prefix"], "key_prefix must be redacted by audit sanitizer")

				for _, v := range meta {
					str, ok := v.(string)
					if ok {
						assert.NotContains(t, str, "agk_", "raw key should never appear in audit events")
					}
				}
			}
		}
	}
	assert.True(t, found, "apikey.created audit event not found")
}

func TestUS4_RevokeKey_AuditEvent(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us4-revoke-audit")
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)
	sessionRevokeAPIKey(t, env.sessionURL, keyResp.ID)

	time.Sleep(200 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	var found bool
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "apikey.revoked" {
			meta, _ := e["metadata"].(map[string]interface{})
			if meta != nil && meta["client_id"] == clientID {
				found = true
				assert.Equal(t, "[REDACTED]", meta["key_id"], "key_id must be redacted")
				assert.Equal(t, "[REDACTED]", meta["key_prefix"], "key_prefix must be redacted")
			}
		}
	}
	assert.True(t, found, "apikey.revoked audit event not found")
}

func TestUS4_IdentityResolved_AuditEvent(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)

	time.Sleep(200 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	var found bool
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "mcp.identity.resolved" {
			meta, _ := e["metadata"].(map[string]interface{})
			if meta != nil && meta["client_id"] == env.clientID {
				found = true
				assert.Equal(t, "[REDACTED]", meta["key_prefix"], "key_prefix must be redacted")
				assert.Equal(t, "[REDACTED]", meta["key_id"], "key_id must be redacted")
			}
		}
	}
	assert.True(t, found, "mcp.identity.resolved audit event not found")
}

func TestUS4_SecretAccess_AuditEvent_WithIdentity(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	adminGrantPathRule(t, env.adminURL, env.clientID, "audit/*")
	writeSecretFile(t, env.secretsDir, "audit/test-secret", []byte("audit-data"))

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "audit/test-secret"})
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
				assert.Equal(t, "caller_identity", meta["auth_method"])
				assert.Equal(t, "[REDACTED]", meta["key_prefix"], "key_prefix must be redacted")
				assert.Equal(t, "[REDACTED]", meta["key_id"], "key_id must be redacted")
				assert.NotEmpty(t, meta["session_id"])
			}
		}
	}
	assert.True(t, found, "secret.access audit event with caller_identity not found")
}

func TestUS4_IdentityFailed_AuditEvent(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)

	auditDir := t.TempDir()
	brokerAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: true,
	}, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = brokerAuditor.Close(context.Background()) }()

	brokerAuditEmitter := brokersvc.NewAuditEmitter(brokerAuditor, zap.NewNop(), metricNoop.Meter{})
	t.Cleanup(brokerAuditEmitter.Stop)

	invalidKey := "agk_0000000000000000000000000000000000000000000000000000000000000000"
	sessionValidator := sessionclient.NewClient(env.sessionURL, 5*time.Second, zap.NewNop(), traceNoop.Tracer{}, metricNoop.Meter{})

	idsCfg := brokeridentity.Config{
		RevalidationInterval: 60 * time.Second,
		SessionTTL:           5 * time.Minute,
		RotationThreshold:    0.8,
	}

	_, identityErr := brokeridentity.NewCallerIdentitySource(
		invalidKey, sessionValidator, "bogus-secret", idsCfg,
		zap.NewNop(), traceNoop.Tracer{}, metricNoop.Meter{}, brokerAuditEmitter,
	)
	require.Error(t, identityErr, "identity source creation with invalid key must fail")

	time.Sleep(200 * time.Millisecond)
	events := readAuditEvents(t, auditDir)

	var found bool
	for _, e := range events {
		action, _ := e["action"].(string)
		if action == "mcp.identity.failed" {
			found = true
			resultObj, _ := e["result"].(map[string]interface{})
			if resultObj != nil {
				assert.Equal(t, "error", resultObj["status"])
			}
			meta, _ := e["metadata"].(map[string]interface{})
			require.NotNil(t, meta)
			assert.NotEmpty(t, meta["key_prefix"], "key_prefix field must be present")

			for _, v := range meta {
				str, ok := v.(string)
				if ok {
					assert.NotContains(t, str, invalidKey, "raw key must never appear in audit events")
					assert.NotContains(t, str, invalidKey[4:], "raw key hex body must not appear in audit")
				}
			}
		}
	}
	assert.True(t, found, "mcp.identity.failed audit event must be emitted when key resolution fails")
}

func TestUS4_NoRawKey_InAnyEvent(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	adminGrantPathRule(t, env.adminURL, env.clientID, "audit/*")
	writeSecretFile(t, env.secretsDir, "audit/no-raw-key", []byte("data"))

	_, _ = identityMCPCallSecretGet(t, env, map[string]any{"path": "audit/no-raw-key"})

	time.Sleep(500 * time.Millisecond)
	events := readAuditEvents(t, env.auditDir)

	require.NotEmpty(t, events, "should have audit events")
	for _, e := range events {
		meta, _ := e["metadata"].(map[string]interface{})
		if meta != nil {
			for k, v := range meta {
				str, ok := v.(string)
				if ok {
					assert.NotContains(t, str, env.rawKey,
						"raw key found in audit event metadata field %q", k)
				}
			}
		}
	}
}
