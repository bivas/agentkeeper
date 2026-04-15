//go:build system

package system

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	sessionclient "github.com/bivas/agentkeeper/internal/broker/client/session"
	brokeridentity "github.com/bivas/agentkeeper/internal/broker/identity"
)

func TestUS1_BrokerMCP_ValidKey_ResolvesIdentity(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)

	identity := env.identitySrc.CallerIdentity()

	assert.Equal(t, env.clientID, identity.ClientID)
	assert.NotEmpty(t, identity.KeyID)
	assert.NotEmpty(t, identity.KeyPrefix)
	assert.False(t, identity.ResolvedAt.IsZero())

	sc, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	assert.Equal(t, env.clientID, sc.ClientID)
	assert.NotEmpty(t, sc.SessionID)
	assert.NotEmpty(t, sc.CorrelationID)
}

func TestUS1_BrokerMCP_ValidKey_CanAccessSecret(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnv(t)
	adminGrantPathRule(t, env.adminURL, env.clientID, "test/*")
	writeSecretFile(t, env.secretsDir, "test/my-secret", []byte("hello-identity"))

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "test/my-secret"})
	require.NoError(t, err)
	assert.False(t, result.IsError, "tool call should succeed")
}

func TestUS1_BrokerMCP_InvalidKey_FailsToStart(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	_ = adminCreateClient(t, env.adminURL, "us1-invalid-key")

	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	sessClient := sessionclient.NewClient(env.sessionURL, 5*time.Second, logger, tracer, meter)

	cfg := brokeridentity.Config{
		RevalidationInterval: 60 * time.Second,
		SessionTTL:           time.Hour,
		RotationThreshold:    0.8,
	}

	_, err := brokeridentity.NewCallerIdentitySource(
		"agk_invalidkeythatdoesnotexistinthesystemdatabaseatall1234567890abcdef",
		sessClient, "irrelevant-secret", cfg,
		logger, tracer, meter, nil,
	)
	require.Error(t, err, "should fail to resolve invalid key")
}

func TestUS1_BrokerMCP_NoKey_ErrorIdentityRequired(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	_ = adminCreateClient(t, env.adminURL, "us1-no-key")

	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	sessClient := sessionclient.NewClient(env.sessionURL, 5*time.Second, logger, tracer, meter)

	cfg := brokeridentity.Config{
		RevalidationInterval: 60 * time.Second,
		SessionTTL:           time.Hour,
		RotationThreshold:    0.8,
	}

	_, err := brokeridentity.NewCallerIdentitySource(
		"", sessClient, "irrelevant", cfg,
		logger, tracer, meter, nil,
	)
	require.Error(t, err, "should fail with empty key")
}

func TestUS1_BrokerMCP_RevokedKey_FailsToStart(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us1-revoked-key")
	_, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)

	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	sessionRevokeAPIKey(t, env.sessionURL, keyResp.ID)

	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	sessClient := sessionclient.NewClient(env.sessionURL, 5*time.Second, logger, tracer, meter)

	cfg := brokeridentity.Config{
		RevalidationInterval: 60 * time.Second,
		SessionTTL:           time.Hour,
		RotationThreshold:    0.8,
	}

	_, err := brokeridentity.NewCallerIdentitySource(
		keyResp.Key, sessClient, credSecret, cfg,
		logger, tracer, meter, nil,
	)
	require.Error(t, err, "should fail to start with revoked key")
}

func TestUS1_BrokerMCP_ErrorMessagesIdentical_FR018(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)

	nonExistentResp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL,
		"agk_0000000000000000000000000000000000000000000000000000000000000000", 404)
	nonExistentErr := decodeAPIKeyError(t, nonExistentResp)

	clientID := adminCreateClient(t, env.adminURL, "us1-fr018-client")
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)
	sessionRevokeAPIKey(t, env.sessionURL, keyResp.ID)

	revokedResp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL, keyResp.Key, 404)
	revokedErr := decodeAPIKeyError(t, revokedResp)

	assert.Equal(t, nonExistentErr.Error, revokedErr.Error, "error codes should be identical (FR-018)")
	assert.Equal(t, nonExistentErr.Message, revokedErr.Message, "error messages should be identical (FR-018)")
}

func TestUS1_BrokerMCP_SessionManagerUnavailable_FailsToStart(t *testing.T) {
	unavailableSrv := httptest.NewServer(nil)
	unavailableSrv.Close()

	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	sessClient := sessionclient.NewClient(unavailableSrv.URL, 2*time.Second, logger, tracer, meter)

	cfg := brokeridentity.Config{
		RevalidationInterval: 60 * time.Second,
		SessionTTL:           time.Hour,
		RotationThreshold:    0.8,
	}

	_, err := brokeridentity.NewCallerIdentitySource(
		"agk_0000000000000000000000000000000000000000000000000000000000000000",
		sessClient, "irrelevant", cfg,
		logger, tracer, meter, nil,
	)
	require.Error(t, err, "should fail when session-manager is unavailable")
}

func TestUS1_BrokerMCP_RevokeKey_DegradedState(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, time.Hour, 500*time.Millisecond)

	sc, err := env.identitySrc.CurrentSession()
	require.NoError(t, err)
	assert.NotEmpty(t, sc.SessionID)

	sessionRevokeAPIKey(t, env.sessionURL, sessionListAPIKeys(t, env.sessionURL, env.clientID).Keys[0].ID)

	require.Eventually(t, func() bool {
		_, err := env.identitySrc.CurrentSession()
		return err != nil
	}, 5*time.Second, 200*time.Millisecond, "should enter degraded state after key revocation")
}

// Verify that accessing the MCP tool while in degraded state returns identity_invalid.
func TestUS1_BrokerMCP_DegradedState_ToolReturnsError(t *testing.T) {
	env := setupBrokerIdentityMCPTestEnvWithTTL(t, time.Hour, 500*time.Millisecond)
	adminGrantPathRule(t, env.adminURL, env.clientID, "test/*")
	writeSecretFile(t, env.secretsDir, "test/degraded-secret", []byte("secret-data"))

	result, err := identityMCPCallSecretGet(t, env, map[string]any{"path": "test/degraded-secret"})
	require.NoError(t, err)
	assert.False(t, result.IsError, "tool should succeed before revocation")

	sessionRevokeAPIKey(t, env.sessionURL, sessionListAPIKeys(t, env.sessionURL, env.clientID).Keys[0].ID)

	require.Eventually(t, func() bool {
		_, err := env.identitySrc.CurrentSession()
		return err != nil
	}, 5*time.Second, 200*time.Millisecond)

	result, err = identityMCPCallSecretGet(t, env, map[string]any{"path": "test/degraded-secret"})
	require.NoError(t, err)
	assert.True(t, result.IsError, "tool should fail after entering degraded state")

	text := result.Content[0].(mcp.TextContent).Text
	assert.Contains(t, text, "identity_invalid")
}

var _ = (*brokeridentity.CallerIdentitySource)(nil)
var _ = (*sessionclient.Client)(nil)
