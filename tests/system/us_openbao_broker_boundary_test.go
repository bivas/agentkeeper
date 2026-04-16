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

// TestUS6_OpenBaoBroker_Healthz_SealedThenRecovered (T106 / R2-H2) exercises
// the aggregate broker /healthz endpoint — the same endpoint the readiness
// probe hits — across three operator-visible states:
//
//  1. healthy OpenBao → /healthz returns 200 with provider.healthy=true
//     and no reason.
//  2. `bao operator seal` → /healthz transitions to 503 with
//     provider.reason == "server sealed" within the health poll window.
//  3. `bao operator unseal` → /healthz recovers to 200 with
//     provider.reason == "" once the server is back on-line.
//
// This is the broker-boundary expression of US6: operators must be able to
// reason about seal/unseal transitions via the broker's health surface, not
// just via provider.Health() in isolation.
func TestUS6_OpenBaoBroker_Healthz_SealedThenRecovered(t *testing.T) {
	nonDev := newOpenBaoNonDevTestEnv(t)
	provider := newTokenAuthProvider(t, nonDev.openbaoTestEnv, 2, "secret", "")
	env := setupOpenBaoBrokerEnv(t, provider, nonDev.openbaoTestEnv)

	healthURL := env.broker.brokerURL + "/healthz"

	happy := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusOK, happy.status,
		"broker /healthz must report 200 while OpenBao is unsealed and reachable")
	assert.True(t, happy.body.Healthy, "aggregate broker health must be healthy before seal")
	assert.True(t, happy.body.Provider.Healthy, "provider component must be healthy before seal")
	assert.Empty(t, happy.body.Provider.Reason)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, nonDev.client.Sys().SealWithContext(ctx),
		"seal OpenBao out-of-band to simulate operator-initiated seal")

	sealed := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusServiceUnavailable, sealed.status,
		"broker /healthz must report 503 immediately after OpenBao is sealed")
	assert.False(t, sealed.body.Healthy, "aggregate broker health must be unhealthy when sealed")
	assert.False(t, sealed.body.Provider.Healthy, "provider component must be unhealthy when sealed")
	assert.Equal(t, "server sealed", sealed.body.Provider.Reason,
		"broker /healthz must surface the operator-readable 'server sealed' reason")

	unsealCtx, unsealCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer unsealCancel()
	_, err := nonDev.client.Sys().UnsealWithContext(unsealCtx, nonDev.unsealKey)
	require.NoError(t, err, "unseal OpenBao to simulate operator-initiated recovery")
	waitForOpenBao(t, nonDev.client)

	recovered := doGETJSON[brokerHealthJSON](t, healthURL)
	assert.Equal(t, http.StatusOK, recovered.status,
		"broker /healthz must recover to 200 once OpenBao is unsealed and ready")
	assert.True(t, recovered.body.Healthy, "aggregate broker health must recover after unseal")
	assert.True(t, recovered.body.Provider.Healthy, "provider component must recover after unseal")
	assert.Empty(t, recovered.body.Provider.Reason)
}

// brokerHealthJSON is a test-only mirror of the broker's /healthz JSON shape.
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

// TestUS1_OpenBaoBroker_BadKVMount_HealthzReports503 (T111 / R2-H5)
// asserts that when the broker is configured with a KV mount that does not
// exist on the OpenBao server, `/healthz` surfaces the misconfiguration at
// the aggregate broker health endpoint — the same endpoint that the
// readiness probe hits — with an operator-readable reason naming the
// misconfigured mount. Mount mismatch is a misconfiguration (FR-011) and
// must NOT be classified as "secret not found" on a downstream secret
// request; reporting it on `/healthz` gives operators actionable feedback
// without any caller traffic.
func TestUS1_OpenBaoBroker_BadKVMount_HealthzReports503(t *testing.T) {
	oe := newOpenBaoTestEnv(t)

	const missingMount = "missing-mount"
	cfg := openbao.Config{
		Address:   oe.address,
		KVMount:   missingMount,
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

	env := setupOpenBaoBrokerEnv(t, provider, oe)

	resp, err := http.Get(env.broker.brokerURL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode,
		"broker /healthz must surface 503 when provider.openbao.kv_mount is missing on the server")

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
	assert.True(t, strings.Contains(body.Provider.Reason, missingMount),
		"health reason must name the misconfigured mount for operator visibility; got %q",
		body.Provider.Reason)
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
	seen      []string
	next      http.RoundTripper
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
				JWT string `json:"jwt"`
			}
			if jerr := json.Unmarshal(body, &payload); jerr == nil && payload.JWT != "" {
				r.mu.Lock()
				r.jwts = append(r.jwts, payload.JWT)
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

func (r *jwtLoginRecorder) seenRequests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.seen))
	copy(out, r.seen)
	return out
}

// TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E (T104 / R2-H4b) verifies the
// broker's issued JWT claims end-to-end at the broker boundary. A
// recording HTTP transport sits on the provider's outbound OpenBao client
// and captures every jwt-login body; the test then decodes the captured
// JWT with github.com/golang-jwt/jwt/v5 and asserts the spec-level claim
// contract:
//
//   - iss == configured issuer
//   - sub == configured subject
//   - aud contains the configured audience
//   - jti is non-empty AND unique across two sequential fetches
//   - iat is within ±5s of test start (loose to accommodate clock skew)
//   - exp > iat
//
// This is the broker-boundary assertion Codex H4b required: the provider
// actually issues the claims the spec promises.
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
		subject  = "agentkeeper-broker"
	)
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
		Address:   oe.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method:    "jwt",
			MountPath: jwtMount,
			JWT: openbao.JWTAuthConfig{
				Role:           role,
				Audience:       audience,
				Issuer:         issuer,
				Subject:        subject,
				Algorithm:      "RS256",
				SigningKeyFile: signingKey,
				TTL:            5 * time.Minute,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg,
		openbao.WithLogger(oe.logger),
		openbao.WithHTTPClient(httpClient),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	// Two sequential fetches; the first one happens at provider
	// construction (Login), so to observe a SECOND distinct login we
	// either re-auth or accept that subsequent Get() calls reuse the
	// client token. To force a second issued JWT we construct a second
	// provider sharing the recorder.
	_, err = provider.Get(context.Background(), "apps/jwt-e2e")
	require.NoError(t, err, "happy-path Get must succeed after JWT login")

	recorder2 := &jwtLoginRecorder{mountPath: jwtMount, next: http.DefaultTransport}
	httpClient2 := &http.Client{Transport: recorder2, Timeout: 10 * time.Second}
	provider2, err := openbao.NewProvider(cfg,
		openbao.WithLogger(oe.logger),
		openbao.WithHTTPClient(httpClient2),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider2.Close() })

	jwts1 := recorder.capturedJWTs()
	jwts2 := recorder2.capturedJWTs()
	require.NotEmpty(t, jwts1,
		"recorder must capture at least one jwt login body; seen=%v",
		recorder.seenRequests())
	require.NotEmpty(t, jwts2,
		"second provider must also emit a jwt login body; seen=%v",
		recorder2.seenRequests())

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
		Address:   oe.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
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
