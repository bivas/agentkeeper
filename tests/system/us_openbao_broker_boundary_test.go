//go:build system

package system

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
)

// T059 / SC-006: every in-scope user story must produce a broker-level HTTP
// response assertion when OpenBao is the underlying secret provider. The
// tests in this file wire the real broker HTTP stack against a
// Testcontainers-hosted OpenBao and assert the broker's JSON response (for
// success paths) or status code (for degraded/health paths), exercising the
// boundary at which user traffic actually crosses.

// openbaoBrokerEnv bundles the OpenBao backend, the authenticated broker-side
// provider, and the broker HTTP test env so each test can issue a raw HTTP
// request against the broker and assert on the response shape.
type openbaoBrokerEnv struct {
	openbao  *openbaoTestEnv
	provider *openbao.Provider
	broker   *brokerTestEnv
}

// setupOpenBaoBrokerEnv wires an OpenBao-backed broker environment using the
// provided provider factory. The factory is invoked after the OpenBao
// container is ready so tests can configure bespoke auth methods (JWT,
// AppRole, token) before the broker hands out secrets.
func setupOpenBaoBrokerEnv(
	t *testing.T,
	provider *openbao.Provider,
	oe *openbaoTestEnv,
) *openbaoBrokerEnv {
	t.Helper()
	broker := setupBrokerTestEnvWithTTL(t, time.Hour, withSecretProvider(provider))
	return &openbaoBrokerEnv{
		openbao:  oe,
		provider: provider,
		broker:   broker,
	}
}

// provisionBrokerClient creates a client in client-admin, grants a path rule,
// provisions credentials, and returns the session token plus client ID so
// tests can hit the broker HTTP boundary with a valid session.
func (e *openbaoBrokerEnv) provisionBrokerClient(t *testing.T, displayName, pathPattern string) (token, clientID string) {
	t.Helper()
	clientID = adminCreateClient(t, e.broker.adminURL, displayName)
	adminGrantPathRule(t, e.broker.adminURL, clientID, pathPattern)
	credClientID, credSecret := sessionProvisionCredentials(t, e.broker.sessionURL, clientID)
	token = sessionCreateSession(t, e.broker.sessionURL, credClientID, credSecret)
	return token, clientID
}

// decodeBrokerSecretJSON peels the broker's base64-encoded value back into
// the OpenBao KV v2 JSON payload (since the provider returns the KV data
// map marshalled as JSON).
func decodeBrokerSecretJSON(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	body := readResponseBody(t, resp)
	valueStr, ok := body["value"].(string)
	require.True(t, ok, "broker response must contain a 'value' string")
	decoded, err := base64.StdEncoding.DecodeString(valueStr)
	require.NoError(t, err, "broker 'value' must be base64 decodable")
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(decoded, &payload), "decoded OpenBao KV payload must be JSON")
	return payload
}

// TestUS1_OpenBaoBroker_BoundaryHTTP asserts that a Get() issued via the
// broker's HTTP /v1/secrets/access endpoint returns the OpenBao-stored
// secret value (SC-006 / T019).
func TestUS1_OpenBaoBroker_BoundaryHTTP(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "payments/db-password", map[string]interface{}{
		"password": "us1-http-boundary",
	})
	provider := newTokenAuthProvider(t, oe, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, oe)

	token, _ := env.provisionBrokerClient(t, "us1-openbao-http", "payments/*")

	resp := brokerAccessSecret(t, env.broker.brokerURL, token, "payments/db-password")
	require.Equal(t, http.StatusOK, resp.StatusCode, "broker must return 200 on happy-path OpenBao read")

	payload := decodeBrokerSecretJSON(t, resp)
	assert.Equal(t, "us1-http-boundary", payload["password"])
}

// TestUS2_OpenBaoBroker_JWTAuth_BoundaryHTTP wires a JWT-auth OpenBao
// provider into the broker, seeds a secret, and asserts the broker response
// (SC-006 / T027).
func TestUS2_OpenBaoBroker_JWTAuth_BoundaryHTTP(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "apps/jwt", map[string]interface{}{"password": "us2-jwt-http"})

	rsa := generateRSAKeyPair(t)
	signingKey := writeKeyFile(t, rsa.PrivatePEM, "jwt-signing.pem")
	oe.enableJWTAuth(t, jwtAuthOpts{
		MountPath:    "jwt",
		PublicKeyPEM: string(rsa.PublicPEM),
		RoleName:     "us2-role",
		BoundAud:     "agentkeeper",
	})

	cfg := openbao.Config{
		Address:   oe.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method:    "jwt",
			MountPath: "jwt",
			JWT: openbao.JWTAuthConfig{
				Role:           "us2-role",
				Audience:       "agentkeeper",
				Issuer:         "agentkeeper-broker",
				Subject:        "agentkeeper-broker",
				Algorithm:      "RS256",
				SigningKeyFile: signingKey,
				TTL:            5 * time.Minute,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(oe.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	env := setupOpenBaoBrokerEnv(t, provider, oe)
	token, _ := env.provisionBrokerClient(t, "us2-openbao-http", "apps/*")

	resp := brokerAccessSecret(t, env.broker.brokerURL, token, "apps/jwt")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	payload := decodeBrokerSecretJSON(t, resp)
	assert.Equal(t, "us2-jwt-http", payload["password"])
}

// TestUS3_OpenBaoBroker_AppRoleAuth_BoundaryHTTP exercises the AppRole
// auth path through the broker HTTP boundary (SC-006 / T030).
func TestUS3_OpenBaoBroker_AppRoleAuth_BoundaryHTTP(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "apps/approle", map[string]interface{}{"password": "us3-approle-http"})

	creds := oe.enableAppRoleAuth(t, appRoleAuthOpts{
		MountPath: "approle",
		RoleName:  "us3-role",
	})

	cfg := openbao.Config{
		Address:   oe.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method:    "approle",
			MountPath: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   creds.RoleIDFile,
				SecretIDFile: creds.SecretIDFile,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(oe.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	env := setupOpenBaoBrokerEnv(t, provider, oe)
	token, _ := env.provisionBrokerClient(t, "us3-openbao-http", "apps/*")

	resp := brokerAccessSecret(t, env.broker.brokerURL, token, "apps/approle")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	payload := decodeBrokerSecretJSON(t, resp)
	assert.Equal(t, "us3-approle-http", payload["password"])
}

// TestUS4_OpenBaoBroker_TokenAuth_BoundaryHTTP exercises token auth with
// renewable TTL through the broker HTTP boundary (SC-006 / T032).
func TestUS4_OpenBaoBroker_TokenAuth_BoundaryHTTP(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "apps/token", map[string]interface{}{"password": "us4-token-http"})

	provider := newTokenAuthProvider(t, oe, 2, "secret", "apps")
	env := setupOpenBaoBrokerEnv(t, provider, oe)

	token, _ := env.provisionBrokerClient(t, "us4-openbao-http", "token")

	// PathPrefix=apps → broker receives "token" → provider reads apps/token.
	resp := brokerAccessSecret(t, env.broker.brokerURL, token, "token")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	payload := decodeBrokerSecretJSON(t, resp)
	assert.Equal(t, "us4-token-http", payload["password"])
}

// TestUS6_OpenBaoBroker_HealthEndpoint_200 asserts the broker's /healthz
// endpoint returns 200 while an OpenBao provider is healthy (SC-006 / T035).
func TestUS6_OpenBaoBroker_HealthEndpoint_200(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	provider := newTokenAuthProvider(t, oe, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, oe)

	resp, err := http.Get(env.broker.brokerURL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode,
		"broker /healthz must report 200 while the OpenBao provider is healthy")
}

// TestUS7_OpenBaoBroker_DegradedProvider_HTTP503 asserts that once the
// OpenBao backend goes away (container terminated mid-test), the broker
// HTTP boundary surfaces a 503 to the caller per FR-011 / SC-006 / T042.
func TestUS7_OpenBaoBroker_DegradedProvider_HTTP503(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "apps/degraded", map[string]interface{}{"password": "us7-degraded"})
	provider := newTokenAuthProvider(t, oe, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, oe)

	token, _ := env.provisionBrokerClient(t, "us7-openbao-http", "apps/*")

	resp := brokerAccessSecret(t, env.broker.brokerURL, token, "apps/degraded")
	require.Equal(t, http.StatusOK, resp.StatusCode, "broker must return 200 before OpenBao is stopped")
	resp.Body.Close()

	// Terminate OpenBao to force the provider into an unavailable state.
	require.NoError(t, oe.container.Terminate(context.Background()))

	degraded := brokerAccessSecret(t, env.broker.brokerURL, token, "apps/degraded")
	defer degraded.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, degraded.StatusCode,
		"broker HTTP boundary must surface 503 once the OpenBao dependency is unavailable")
}
