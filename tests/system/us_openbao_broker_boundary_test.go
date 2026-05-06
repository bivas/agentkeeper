//go:build system

package system

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	api "github.com/openbao/openbao/api/v2"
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

// TestUS1_OpenBaoBroker_MappedPortRetry_ClassifiesTransientErrors
// (R4-V/F1 / T143) pins the contract of isOpenBaoMappedPortTransient so
// TestUS1_OpenBaoBroker_BoundaryHTTP (and every other OpenBao-backed
// broker-boundary test that goes through newOpenBaoTestEnv) does not
// flake when testcontainers' dynamic port publication lags behind
// `Started: true`.
//
// The helper MUST:
//   - classify `invalid port ""` (Docker's bare-empty-spec error) as
//     transient — retryable,
//   - classify `port "8200/tcp" not found` (testcontainers' own lookup
//     miss) as transient — retryable,
//   - treat anything else (connection refused, permission denied, nil,
//     etc.) as a fail-fast error so real failures aren't masked by the
//     retry loop.
//
// If any of these invariants drift, TestUS1 and its siblings start
// flaking on CI in ways that are notoriously hard to reproduce locally.
// Locking the classifier at the system-test boundary is the cheapest
// way to keep US1's broker-HTTP coverage deterministic.
func TestUS1_OpenBaoBroker_MappedPortRetry_ClassifiesTransientErrors(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		transient bool
	}{
		{
			name:      "invalid_port_empty_spec",
			err:       &stringErr{msg: `invalid port ""`},
			transient: true,
		},
		{
			name:      "port_not_found_in_inspection",
			err:       &stringErr{msg: `port "8200/tcp" not found`},
			transient: true,
		},
		{
			name:      "wrapped_invalid_port",
			err:       &stringErr{msg: `mapped port lookup: invalid port "": parse failure`},
			transient: true,
		},
		{
			name:      "connection_refused_is_not_transient",
			err:       &stringErr{msg: "connect: connection refused"},
			transient: false,
		},
		{
			name:      "permission_denied_is_not_transient",
			err:       &stringErr{msg: "permission denied"},
			transient: false,
		},
		{
			name:      "nil_error_is_not_transient",
			err:       nil,
			transient: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isOpenBaoMappedPortTransient(tc.err)
			assert.Equal(t, tc.transient, got,
				"isOpenBaoMappedPortTransient(%v) transient classification must match contract",
				tc.err)
		})
	}
}

// stringErr is a minimal error with a deterministic message so the
// table above can exercise isOpenBaoMappedPortTransient without
// depending on any specific Docker / testcontainers error type.
type stringErr struct{ msg string }

func (e *stringErr) Error() string { return e.msg }

// TestUS1_OpenBaoBroker_EmitsBrokerAuditOnSuccess (T103 / R2-H4a) extends
// the US1 broker-boundary coverage with an assertion that the broker emits
// a broker-side audit event on every successful secret read. The event
// MUST carry the requested secret path as its target, `provider_type =
// openbao` metadata, and a `success` result — this is the spec-level
// SC-005 guarantee at the broker boundary, independent of any OpenBao
// server-side audit device.
func TestUS1_OpenBaoBroker_EmitsBrokerAuditOnSuccess(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "payments/api-key", map[string]interface{}{
		"api_key": "us1-audit-boundary",
	})
	provider := newTokenAuthProvider(t, oe, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, oe)

	token, clientID := env.provisionBrokerClient(t, "us1-openbao-audit", "payments/*")

	resp := brokerAccessSecret(t, env.broker.brokerURL, token, "payments/api-key")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	// Broker audit writes are best-effort via a buffered channel; give the
	// drain goroutine a brief window to persist the record before reading.
	var secretAccessEvent map[string]interface{}
	require.Eventually(t, func() bool {
		events := readAuditEvents(t, env.broker.auditDir)
		for _, e := range events {
			if action, _ := e["action"].(string); action != "secret.access" {
				continue
			}
			if target, ok := e["target"].(map[string]interface{}); ok {
				if id, _ := target["id"].(string); id == "payments/api-key" {
					secretAccessEvent = e
					return true
				}
			}
		}
		return false
	}, 3*time.Second, 50*time.Millisecond,
		"broker must emit a secret.access audit event for the OpenBao read")

	result, _ := secretAccessEvent["result"].(map[string]interface{})
	assert.Equal(t, "success", result["status"],
		"audit event must record result=success for the happy-path read")

	metadata, _ := secretAccessEvent["metadata"].(map[string]interface{})
	assert.Equal(t, "openbao", metadata["provider_type"],
		"audit event must carry provider_type=openbao metadata")

	actor, _ := secretAccessEvent["actor"].(map[string]interface{})
	assert.Equal(t, clientID, actor["id"],
		"audit event actor.id must match the provisioned client ID")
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
		Address: oe.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				MountPath: "jwt",
				Role:      "us2-role",
				Audience:  "agentkeeper",
				Issuer:    "agentkeeper-broker",
				Algorithm: "RS256",
				KeyFile:   signingKey,
				TTL:       5 * time.Minute,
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
		Address: oe.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				MountPath:    "approle",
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

// TestUS6_OpenBaoBroker_HealthEndpoint_200 asserts the broker's /readyz
// endpoint (the dependency-aware readiness probe target) returns 200
// while an OpenBao provider is healthy (SC-006 / T035). /healthz is the
// kubelet liveness probe target and stays 200 regardless of upstream
// dependency state — the dependency-aware aggregation lives on /readyz
// (010-kind-up-dev / Phase 8 / T113 fix #1).
func TestUS6_OpenBaoBroker_HealthEndpoint_200(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	provider := newTokenAuthProvider(t, oe, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, oe)

	resp, err := http.Get(env.broker.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode,
		"broker /readyz must report 200 while the OpenBao provider is healthy")
}

// TestUS6_OpenBaoBroker_Readyz_SealedThenRecovered (T106 / R2-H2) exercises
// the aggregate broker /readyz endpoint — the kubelet readiness probe
// target — across three operator-visible states:
//
//  1. healthy OpenBao → /readyz returns 200 with provider.healthy=true
//     and no reason.
//  2. `bao operator seal` → /readyz transitions to 503 with
//     provider.reason == "server sealed" within the health poll window.
//  3. `bao operator unseal` → /readyz recovers to 200 with
//     provider.reason == "" once the server is back on-line.
//
// This is the broker-boundary expression of US6: operators must be able to
// reason about seal/unseal transitions via the broker's readiness surface,
// not just via provider.Health() in isolation.
func TestUS6_OpenBaoBroker_Readyz_SealedThenRecovered(t *testing.T) {
	nonDev := newOpenBaoNonDevTestEnv(t)
	provider := newTokenAuthProvider(t, nonDev.openbaoTestEnv, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, nonDev.openbaoTestEnv)

	healthURL := env.broker.brokerURL + "/readyz"

	happy := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusOK, happy.status,
		"broker /readyz must report 200 while OpenBao is unsealed and reachable")
	assert.True(t, happy.body.Healthy, "aggregate broker health must be healthy before seal")
	assert.True(t, happy.body.Provider.Healthy, "provider component must be healthy before seal")
	assert.Empty(t, happy.body.Provider.Reason)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, nonDev.client.Sys().SealWithContext(ctx),
		"seal OpenBao out-of-band to simulate operator-initiated seal")

	sealed := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusServiceUnavailable, sealed.status,
		"broker /readyz must report 503 immediately after OpenBao is sealed")
	assert.False(t, sealed.body.Healthy, "aggregate broker health must be unhealthy when sealed")
	assert.False(t, sealed.body.Provider.Healthy, "provider component must be unhealthy when sealed")
	assert.Equal(t, "server sealed", sealed.body.Provider.Reason,
		"broker /readyz must surface the operator-readable 'server sealed' reason")

	unsealCtx, unsealCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer unsealCancel()
	_, err := nonDev.client.Sys().UnsealWithContext(unsealCtx, nonDev.unsealKey)
	require.NoError(t, err, "unseal OpenBao to simulate operator-initiated recovery")
	waitForOpenBao(t, nonDev.client)

	recovered := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusOK, recovered.status,
		"broker /readyz must recover to 200 once OpenBao is unsealed and ready")
	assert.True(t, recovered.body.Healthy, "aggregate broker health must recover after unseal")
	assert.True(t, recovered.body.Provider.Healthy, "provider component must recover after unseal")
	assert.Empty(t, recovered.body.Provider.Reason)
}

// TestUS6_OpenBaoBroker_Readyz_TokenRevoked (T145 / V-F3) is the
// broker-boundary expression of the out-of-band token revocation drill
// that US6's /readyz surface must observe. The sibling test
// TestUS7_OpenBaoBroker_TokenRevokedThenRecovered already verifies the
// secret-fetch path flips to 503 when the provider's token is revoked;
// this test closes the R4 V-F3 gap by asserting the same transition is
// visible on the aggregate /readyz endpoint that the kubelet readiness
// probe hits.
//
// Scenario:
//  1. Boot the broker with a revocable child token (child of the root
//     token, TTL=1h, renewable) written to a file-backed token source.
//  2. Assert /readyz returns 200 with provider.healthy=true and no
//     reason, confirming the happy path before the degradation.
//  3. Revoke the token by accessor through the OpenBao root client —
//     the same mechanism `bao token revoke-accessor` uses, but driven
//     through the Go SDK so we do not shell out to the container.
//  4. Poll /readyz via require.Eventually until it flips to 503 with a
//     provider.reason that matches the documented revocation-class
//     contract in specs/008-openbao-provider/contracts/provider-interface.md
//     (currently "auth token invalid"). The regex is kept loose so that
//     future tightening of the reason string (e.g. "token revoked",
//     "permission denied") still satisfies the contract without
//     requiring a cascade of test edits.
//
// Tight WithReauthBackoff is used so the lifecycle watcher observes the
// revocation inside a few hundred milliseconds, keeping the test well
// under the 10s Eventually budget in CI.
func TestUS6_OpenBaoBroker_Readyz_TokenRevoked(t *testing.T) {
	oe := newOpenBaoTestEnv(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	trueVal := true
	child, err := oe.client.Auth().Token().CreateWithContext(ctx, &api.TokenCreateRequest{
		Policies:  []string{"root"},
		TTL:       "1h",
		Renewable: &trueVal,
	})
	require.NoError(t, err)
	require.NotNil(t, child)
	require.NotNil(t, child.Auth)
	childToken := child.Auth.ClientToken
	childAccessor := child.Auth.Accessor

	tokenFile := writeChildTokenFile(t, childToken)

	cfg := openbao.Config{
		Address: oe.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg,
		openbao.WithLogger(oe.logger),
		openbao.WithReauthBackoff(50*time.Millisecond, 200*time.Millisecond),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	env := setupOpenBaoBrokerEnv(t, provider, oe)
	healthURL := env.broker.brokerURL + "/readyz"

	happy := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusOK, happy.status,
		"broker /readyz must report 200 while the child token is still valid")
	assert.True(t, happy.body.Healthy,
		"aggregate broker health must be healthy before revocation")
	assert.True(t, happy.body.Provider.Healthy,
		"provider component must be healthy before revocation")
	assert.Empty(t, happy.body.Provider.Reason)

	revCtx, revCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer revCancel()
	require.NoError(t,
		oe.client.Auth().Token().RevokeAccessorWithContext(revCtx, childAccessor),
		"revoke the child token via accessor (operator revocation drill)")

	// Revocation reason is pinned to the FR-060 closed enum token
	// "auth token invalid" at the /healthz boundary. contracts/provider-
	// interface.md §Health Table B, plan.md §FR-060, and
	// pkg/openbao/provider.go HealthWithContext all converge on this
	// exact reason when lookup-self fails (token revoked / expired /
	// invalid) after sys/health is healthy. Any broader alternation
	// would weaken the FR-060 boundary contract (CC-R8-M1 / AGE-422) —
	// if the upstream reason string is ever re-spelled, update both
	// the code and this regex together so the boundary remains pinned.
	revokedReasonRE := regexp.MustCompile(`^auth token invalid$`)

	var lastStatus int
	var lastReason string
	require.Eventually(t, func() bool {
		resp := doGETJSON[brokerHealthJSON](t, healthURL)
		lastStatus = resp.status
		lastReason = resp.body.Provider.Reason
		if resp.status != http.StatusServiceUnavailable {
			return false
		}
		if resp.body.Healthy || resp.body.Provider.Healthy {
			return false
		}
		return revokedReasonRE.MatchString(resp.body.Provider.Reason)
	}, 10*time.Second, 200*time.Millisecond,
		"broker /readyz must flip to 503 with a revocation-class provider.reason after token revocation (last status=%d, last reason=%q)",
		lastStatus, lastReason)
}

// brokerHealthJSON is a test-only mirror of the broker's /readyz JSON shape.
// We intentionally decode only the fields we assert on; extra fields (audit,
// sessionManager, clientAdmin) are allowed to drift without breaking this
// test as long as the provider branch keeps its contract.
type brokerHealthJSON struct {
	Healthy  bool `json:"healthy"`
	Provider struct {
		Healthy bool   `json:"healthy"`
		Reason  string `json:"reason"`
	} `json:"provider"`
}

type jsonHTTPResponse[T any] struct {
	status int
	body   T
}

func doGETJSON[T any](t *testing.T, url string) jsonHTTPResponse[T] {
	t.Helper()
	resp, err := http.Get(url)
	require.NoError(t, err, "GET %s", url)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "read body of %s", url)
	out := jsonHTTPResponse[T]{status: resp.StatusCode}
	require.NoError(t, json.Unmarshal(raw, &out.body),
		"decode JSON body of %s: %s", url, string(raw))
	return out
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

// TestUS1_OpenBaoBroker_BadKVMount_ReadyzReports503 (T111 / R2-H5)
// asserts that when the broker is configured with a KV mount that does not
// exist on the OpenBao server, `/readyz` surfaces the misconfiguration at
// the aggregate broker readiness endpoint — the kubelet readiness probe
// target. Mount mismatch is a misconfiguration (FR-011) and must NOT be
// classified as "secret not found" on a downstream secret request;
// reporting it on `/readyz` gives operators actionable feedback without
// any caller traffic.
//
// Phase 20 / AGE-413 (FR-060 Full-method enum addendum, Table A row 6
// applied to kv-mount-missing): the public `/readyz` Reason surface is
// the canonical FR-060 closed-enum token "server unreachable" — the
// mount-existence probe issues an HTTP request to the configured KV
// path, and a 404 / "no handler for route" body is a non-200 response
// per Table A row 6. The specific missing-mount name is preserved for
// operator detail on the provider-internal observability surface (the
// `openbao.health.kv_mount_missing` zap log record's `mount` field and
// the OTel counter's `reason="kv_mount_missing"` attribute — pinned by
// the unit-level `TestHealth_KVMountMissing_ReturnsUnhealthyWithReason`).
// The HTTP `/readyz` body is intentionally the closed-enum token so
// operators and autoscalers read a stable, known vocabulary off the
// broker's readiness surface.
func TestUS1_OpenBaoBroker_BadKVMount_ReadyzReports503(t *testing.T) {
	oe := newOpenBaoTestEnv(t)

	const missingMount = "missing-mount"
	cfg := openbao.Config{
		Address: oe.address,
		KV: openbao.KVConfig{
			Mount:   missingMount,
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: oe.tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(oe.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	env := setupOpenBaoBrokerEnv(t, provider, oe)

	resp, err := http.Get(env.broker.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode,
		"broker /readyz must surface 503 when provider.openbao.kv_mount is missing on the server")

	bodyBytes, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var body struct {
		Healthy  bool `json:"healthy"`
		Provider struct {
			Healthy bool   `json:"healthy"`
			Reason  string `json:"reason"`
		} `json:"provider"`
	}
	require.NoError(t, json.Unmarshal(bodyBytes, &body))

	assert.False(t, body.Healthy, "aggregate health must report unhealthy")
	assert.False(t, body.Provider.Healthy, "provider health must report unhealthy")
	assert.Equal(t, "server unreachable", body.Provider.Reason,
		"Reason on the broker /readyz surface must be the canonical FR-060 "+
			"\"server unreachable\" enum token — Table A row 6 semantic applied "+
			"to kv-mount-missing per Phase 20 / AGE-413; specific missing-mount "+
			"name %q remains observable via the openbao.health.kv_mount_missing "+
			"zap log + OTel counter reason=kv_mount_missing attribute (pinned at "+
			"the unit level, not the /readyz surface)",
		missingMount)
}

// jwtLoginRecorder is a minimal http.RoundTripper that captures the JSON
// body of every POST to /v1/auth/<mount>/login and extracts the "jwt"
// claim sent in the body. Used by TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E
// to verify the broker-issued JWT's claims without parsing the server-
// issued OpenBao token.
type jwtLoginRecorder struct {
	mu        sync.Mutex
	mountPath string
	jwts      []string
	// loginRoles mirrors `jwts` in index: position i holds the `role`
	// body parameter from the same /auth/<mount>/login request that
	// produced jwts[i]. Populated to pin FR-090's requirement that the
	// auth layer sends the configured role to OpenBao verbatim
	// (contracts/auth-method.md §Login flow).
	loginRoles []string
	seen       []string
	next       http.RoundTripper
}

func (r *jwtLoginRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.seen = append(r.seen, req.Method+" "+req.URL.Path)
	r.mu.Unlock()
	// OpenBao's Logical().Write path uses HTTP PUT (not POST) for
	// login-style writes; accept both so we don't silently miss the
	// target request when the SDK or server version changes verbs.
	if (req.Method == http.MethodPost || req.Method == http.MethodPut) &&
		strings.HasSuffix(req.URL.Path, "/auth/"+r.mountPath+"/login") &&
		req.Body != nil {
		body, err := io.ReadAll(req.Body)
		if err == nil {
			_ = req.Body.Close()
			req.Body = io.NopCloser(bytes.NewReader(body))
			var payload struct {
				JWT  string `json:"jwt"`
				Role string `json:"role"`
			}
			if jerr := json.Unmarshal(body, &payload); jerr == nil && payload.JWT != "" {
				r.mu.Lock()
				r.jwts = append(r.jwts, payload.JWT)
				r.loginRoles = append(r.loginRoles, payload.Role)
				r.mu.Unlock()
			}
		}
	}
	next := r.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

func (r *jwtLoginRecorder) capturedJWTs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.jwts))
	copy(out, r.jwts)
	return out
}

// capturedLoginRoles returns the `role` body parameter seen on every
// captured /auth/<mount>/login request, in the same order as
// capturedJWTs. FR-090: the auth layer must forward the configured
// role verbatim.
func (r *jwtLoginRecorder) capturedLoginRoles() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.loginRoles))
	copy(out, r.loginRoles)
	return out
}

func (r *jwtLoginRecorder) seenRequests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.seen))
	copy(out, r.seen)
	return out
}

// TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E (T104 / R2-H4b, R4-V/F2 / T144)
// verifies the broker's issued JWT claims end-to-end THROUGH THE BROKER
// HTTP BOUNDARY. A recording HTTP transport sits on each provider's
// outbound OpenBao client and captures every jwt-login body; the test
// drives fetches via `POST /v1/secrets/access` on the broker so the
// claims pipeline is validated at the contract surface downstream
// clients actually use.
//
// The test asserts the spec-level JWT claim contract against every
// captured login body:
//
//   - iss == configured issuer
//   - sub == configured subject
//   - aud contains the configured audience
//   - jti is non-empty AND unique across two sequential fetches
//   - iat is within ±5s of test start (loose to accommodate clock skew)
//   - exp > iat
//
// To force TWO distinct JWT issuances without brittle mid-test re-auth
// plumbing the test wires two parallel (broker, provider) pairs — each
// broker drives its own provider's login on startup. Every secret
// fetch that confirms the pipeline still works flows through
// `brokerAccessSecret`, which is the broker HTTP boundary Codex R4-V/F2
// required.
func TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "apps/jwt-e2e", map[string]interface{}{"password": "us2-jwt-e2e"})

	rsa := generateRSAKeyPair(t)
	signingKey := writeKeyFile(t, rsa.PrivatePEM, "jwt-signing.pem")
	const (
		jwtMount = "jwt"
		role     = "us2-role-e2e"
		audience = "agentkeeper"
		issuer   = "agentkeeper-broker"
	)
	// FR-090: the `sub` claim is derived per-login as "<issuer>/<role>";
	// the pre-closure configurable Subject field is retired (see
	// contracts/auth-method.md §Login flow + plan Appendix A R10.1 H2).
	subject := issuer + "/" + role
	oe.enableJWTAuth(t, jwtAuthOpts{
		MountPath:    jwtMount,
		PublicKeyPEM: string(rsa.PublicPEM),
		RoleName:     role,
		BoundAud:     audience,
	})

	recorder := &jwtLoginRecorder{mountPath: jwtMount, next: http.DefaultTransport}
	httpClient := &http.Client{Transport: recorder, Timeout: 10 * time.Second}

	testStart := time.Now()
	cfg := openbao.Config{
		Address: oe.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				MountPath: jwtMount,
				Role:      role,
				Audience:  audience,
				Issuer:    issuer,
				Algorithm: "RS256",
				KeyFile:   signingKey,
				TTL:       5 * time.Minute,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg,
		openbao.WithLogger(oe.logger),
		openbao.WithHTTPClient(httpClient),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	// Broker #1 wraps provider #1. Provider construction already
	// emitted a JWT login (captured in `recorder`); the broker fetch
	// confirms the full HTTP pipeline stays green end-to-end using the
	// token obtained from that login.
	env1 := setupOpenBaoBrokerEnv(t, provider, oe)
	token1, _ := env1.provisionBrokerClient(t, "us2-jwt-e2e-1", "apps/*")

	resp1 := brokerAccessSecret(t, env1.broker.brokerURL, token1, "apps/jwt-e2e")
	require.Equal(t, http.StatusOK, resp1.StatusCode,
		"broker #1 must serve the secret over the HTTP boundary after JWT login")
	payload1 := decodeBrokerSecretJSON(t, resp1)
	assert.Equal(t, "us2-jwt-e2e", payload1["password"],
		"broker #1 response payload must carry the seeded KVv2 secret")

	// Broker #2 wraps a fresh provider #2 so we observe a SECOND,
	// distinct JWT issuance (needed to prove `jti` uniqueness across
	// sequential fetches). Subsequent `provider.Get` calls would reuse
	// the already-obtained OpenBao client token and not mint a new
	// outbound JWT, so this two-provider split is the cheapest way to
	// exercise the claim contract without brittle mid-test re-auth.
	recorder2 := &jwtLoginRecorder{mountPath: jwtMount, next: http.DefaultTransport}
	httpClient2 := &http.Client{Transport: recorder2, Timeout: 10 * time.Second}
	provider2, err := openbao.NewProvider(cfg,
		openbao.WithLogger(oe.logger),
		openbao.WithHTTPClient(httpClient2),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider2.Close() })

	env2 := setupOpenBaoBrokerEnv(t, provider2, oe)
	token2, _ := env2.provisionBrokerClient(t, "us2-jwt-e2e-2", "apps/*")

	resp2 := brokerAccessSecret(t, env2.broker.brokerURL, token2, "apps/jwt-e2e")
	require.Equal(t, http.StatusOK, resp2.StatusCode,
		"broker #2 must serve the secret over the HTTP boundary after JWT login")
	payload2 := decodeBrokerSecretJSON(t, resp2)
	assert.Equal(t, "us2-jwt-e2e", payload2["password"],
		"broker #2 response payload must carry the seeded KVv2 secret")

	jwts1 := recorder.capturedJWTs()
	jwts2 := recorder2.capturedJWTs()
	require.NotEmpty(t, jwts1,
		"recorder must capture at least one jwt login body; seen=%v",
		recorder.seenRequests())
	require.NotEmpty(t, jwts2,
		"second provider must also emit a jwt login body; seen=%v",
		recorder2.seenRequests())

	// FR-090 body contract: every /auth/<mount>/login request must
	// forward the configured role verbatim in the `role` body
	// parameter. Pin both recorders so a future refactor that drops
	// the role from the outbound body (or sends a different role)
	// surfaces immediately.
	for i, r := range recorder.capturedLoginRoles() {
		assert.Equal(t, role, r,
			"recorder #1 jwt-login body %d must send role=%q (FR-090)", i, role)
	}
	for i, r := range recorder2.capturedLoginRoles() {
		assert.Equal(t, role, r,
			"recorder #2 jwt-login body %d must send role=%q (FR-090)", i, role)
	}

	jtis := make(map[string]struct{})
	for i, raw := range append(append([]string{}, jwts1...), jwts2...) {
		tok, _, perr := jwt.NewParser(jwt.WithoutClaimsValidation()).ParseUnverified(
			raw, jwt.MapClaims{},
		)
		require.NoError(t, perr, "captured jwt %d must be parseable", i)
		claims, ok := tok.Claims.(jwt.MapClaims)
		require.True(t, ok, "captured jwt %d must carry MapClaims", i)

		assert.Equal(t, issuer, claims["iss"], "jwt %d: iss", i)
		assert.Equal(t, subject, claims["sub"], "jwt %d: sub", i)

		switch aud := claims["aud"].(type) {
		case string:
			assert.Equal(t, audience, aud, "jwt %d: aud (string form)", i)
		case []interface{}:
			found := false
			for _, v := range aud {
				if s, _ := v.(string); s == audience {
					found = true
				}
			}
			assert.True(t, found, "jwt %d: aud array must contain %q", i, audience)
		default:
			t.Fatalf("jwt %d: unexpected aud type %T", i, claims["aud"])
		}

		jti, _ := claims["jti"].(string)
		assert.NotEmpty(t, jti, "jwt %d: jti must be non-empty", i)
		_, dup := jtis[jti]
		assert.False(t, dup, "jwt %d: jti must be unique across sequential fetches", i)
		jtis[jti] = struct{}{}

		iat, err := claims.GetIssuedAt()
		require.NoError(t, err, "jwt %d: iat must parse", i)
		require.NotNil(t, iat, "jwt %d: iat must be present", i)
		skew := iat.Sub(testStart)
		if skew < 0 {
			skew = -skew
		}
		assert.LessOrEqual(t, skew, 5*time.Second, "jwt %d: iat within ±5s of test start", i)

		exp, err := claims.GetExpirationTime()
		require.NoError(t, err, "jwt %d: exp must parse", i)
		require.NotNil(t, exp, "jwt %d: exp must be present", i)
		assert.True(t, exp.After(iat.Time), "jwt %d: exp (%v) must be after iat (%v)", i, exp, iat)
	}
}

// TestUS7_OpenBaoBroker_TokenRevokedThenRecovered (T107 / R2-H3 + R2-H7)
// exercises the full token-revocation + auto-recovery lifecycle at the
// broker boundary. The flow is:
//
//  1. Mint a renewable child token C1 with a short lease and point a
//     file-backed token-auth provider at it. The lifecycle watcher
//     starts proactive renewal on top of that lease.
//  2. Revoke C1 out-of-band via `revoke-accessor` (the production recovery
//     drill used by operators). Within ~2× the configured reauth max
//     backoff the lifecycle watcher detects the dead lease, retryReauth
//     fails re-reading the revoked token file, and degrades the
//     provider.
//  3. A secret fetch issued through the broker returns HTTP 503
//     (ErrProviderUnavailable → ErrCategoryDependencyUnavail) while the
//     provider is degraded — NOT a generic 500 or a 403 leaked from the
//     upstream token check.
//  4. The operator drops a freshly minted token C2 into the same token
//     file. The next retryReauth iteration reads it, LookupSelf
//     succeeds, degraded flips back to false, and a follow-up fetch
//     returns 200 with the expected secret payload.
//
// To keep the test deterministic without multi-minute waits, the
// provider is constructed with WithReauthBackoff(50ms, 200ms), so the
// degraded→recovered window is bounded to a few hundred milliseconds
// plus one renewal cycle. The test waits up to 10s for each state
// transition to tolerate CI scheduler noise but typically finishes well
// under 5s.
func TestUS7_OpenBaoBroker_TokenRevokedThenRecovered(t *testing.T) {
	oe := newOpenBaoTestEnv(t)
	oe.seedKVv2Secret(t, "recover/password", map[string]interface{}{
		"password": "us7-revoke-recover",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	trueVal := true
	c1, err := oe.client.Auth().Token().CreateWithContext(ctx, &api.TokenCreateRequest{
		Policies:  []string{"root"},
		TTL:       "10s",
		Renewable: &trueVal,
	})
	require.NoError(t, err)
	require.NotNil(t, c1)
	require.NotNil(t, c1.Auth)
	c1Token := c1.Auth.ClientToken
	c1Accessor := c1.Auth.Accessor

	tokenFile := writeChildTokenFile(t, c1Token)

	cfg := openbao.Config{
		Address: oe.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg,
		openbao.WithLogger(oe.logger),
		openbao.WithReauthBackoff(50*time.Millisecond, 200*time.Millisecond),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	env := setupOpenBaoBrokerEnv(t, provider, oe)
	token, _ := env.provisionBrokerClient(t, "us7-revoke-recover", "recover/*")

	happy := brokerAccessSecret(t, env.broker.brokerURL, token, "recover/password")
	require.Equal(t, http.StatusOK, happy.StatusCode,
		"broker must return 200 before revocation (token still valid)")
	happy.Body.Close()

	revCtx, revCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer revCancel()
	require.NoError(t,
		oe.client.Auth().Token().RevokeAccessorWithContext(revCtx, c1Accessor),
		"revoke C1 via accessor (operator recovery drill)")

	require.Eventually(t, func() bool {
		resp := brokerAccessSecret(t, env.broker.brokerURL, token, "recover/password")
		code := resp.StatusCode
		resp.Body.Close()
		return code == http.StatusServiceUnavailable
	}, 10*time.Second, 100*time.Millisecond,
		"broker must surface 503 once the lifecycle watcher detects revocation")

	c2, err := oe.client.Auth().Token().CreateWithContext(ctx, &api.TokenCreateRequest{
		Policies:  []string{"root"},
		TTL:       "10m",
		Renewable: &trueVal,
	})
	require.NoError(t, err)
	require.NotNil(t, c2)
	require.NotNil(t, c2.Auth)

	require.NoError(t,
		os.WriteFile(tokenFile, []byte(c2.Auth.ClientToken), 0o600),
		"drop freshly minted token into the provider's token file",
	)

	require.Eventually(t, func() bool {
		resp := brokerAccessSecret(t, env.broker.brokerURL, token, "recover/password")
		code := resp.StatusCode
		resp.Body.Close()
		return code == http.StatusOK
	}, 10*time.Second, 100*time.Millisecond,
		"broker must recover to 200 once the lifecycle re-authenticates with C2")

	finalResp := brokerAccessSecret(t, env.broker.brokerURL, token, "recover/password")
	defer finalResp.Body.Close()
	require.Equal(t, http.StatusOK, finalResp.StatusCode)
	payload := decodeBrokerSecretJSON(t, finalResp)
	assert.Equal(t, "us7-revoke-recover", payload["password"],
		"after recovery the broker must return the originally-seeded secret data")
}
