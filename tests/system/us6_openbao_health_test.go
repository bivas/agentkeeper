//go:build system

package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

// writeChildTokenFile materializes a token to disk and returns the path,
// suitable for feeding a token-auth provider.
func writeChildTokenFile(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(f, []byte(token), 0o600))
	return f
}

// newTokenAuthProviderWithTokenFile mirrors newTokenAuthProvider but uses an
// explicit token file instead of the dev-root token. Used by the revocation
// test so revocation does not cascade to the environment's root client.
func newTokenAuthProviderWithTokenFile(t *testing.T, env *openbaoTestEnv, kvVersion int, mount, pathPrefix, tokenFile string) *openbao.Provider {
	t.Helper()
	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:      mount,
			Version:    kvVersionString(t, kvVersion),
			PathPrefix: pathPrefix,
		},
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

func TestUS6_Health_HealthyServer(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "health-test",
	})

	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	hs := provider.Health()
	assert.True(t, hs.Healthy)
	assert.Empty(t, hs.Reason)
}

func TestUS6_Health_SealedThenRecovered(t *testing.T) {
	env := newOpenBaoNonDevTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "health-test",
	})

	provider := newTokenAuthProvider(t, env.openbaoTestEnv, 2, "secret", "")

	hs := provider.Health()
	require.True(t, hs.Healthy, "expected healthy before seal")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, env.client.Sys().SealWithContext(ctx))

	hs = provider.Health()
	assert.False(t, hs.Healthy, "expected unhealthy after seal")
	assert.Equal(t, "server sealed", hs.Reason)

	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	_, err := env.client.Sys().UnsealWithContext(ctx2, env.unsealKey)
	require.NoError(t, err)

	waitForOpenBao(t, env.client)

	hs = provider.Health()
	assert.True(t, hs.Healthy, "expected healthy after unseal")
	assert.Empty(t, hs.Reason)
}

// TestUS6_Health_TokenRevoked covers US6 AC-3 (T095 / V3): once the broker's
// OpenBao auth token is revoked out-of-band, the provider's health check must
// surface an `auth token invalid` failure so the broker's /readyz endpoint
// can report SUS rather than silently serve requests that will fail. (/healthz
// is the kubelet liveness probe target and stays 200 regardless — the
// dependency-aware aggregation lives on /readyz; see Phase 8 T113 fix #1.)
func TestUS6_Health_TokenRevoked(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "health-test",
	})

	// Mint a child token and use it for the provider (so we can revoke it
	// without taking down the shared dev-root token).
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tok, err := env.client.Auth().Token().CreateWithContext(ctx, &api.TokenCreateRequest{
		Policies: []string{"root"},
		TTL:      "1h",
	})
	require.NoError(t, err)
	require.NotNil(t, tok)
	require.NotNil(t, tok.Auth)
	childToken := tok.Auth.ClientToken

	tokenFile := writeChildTokenFile(t, childToken)
	provider := newTokenAuthProviderWithTokenFile(t, env, 2, "secret", "", tokenFile)

	require.True(t, provider.Health().Healthy, "provider must be healthy with fresh token")

	// Revoke the token out-of-band. The provider's token is now invalid.
	revokeCtx, revokeCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer revokeCancel()
	require.NoError(t, env.client.Auth().Token().RevokeTreeWithContext(revokeCtx, childToken))

	hs := provider.Health()
	assert.False(t, hs.Healthy, "provider must report unhealthy after its token is revoked")
	assert.Equal(t, "auth token invalid", hs.Reason)
}

// TestUS6_Health_DegradedLifecycleSplitBrain is the R5-v3 / F6 system RED test
// that pins the split-brain between Provider.Get() and Provider.HealthWithContext()
// under a degraded TokenLifecycleManager, against a real OpenBao instance.
//
// Context: TestUS7_DegradedState_TokenRevoked already proves that when the
// broker's auth token is revoked out-of-band, Get() eventually returns
// secret.ErrProviderUnavailable (the portable observable signal that
// p.lifecycle.IsDegraded() is true — Get() short-circuits on it at
// pkg/openbao/provider.go:178). TestUS6_Health_TokenRevoked just above proves
// that Health() under the same revocation reports Reason == "auth token
// invalid". What neither test pins — and what R5-v3 F6 flagged — is the
// contract under the combined condition: once the lifecycle manager has
// given up and entered the degraded state, HealthWithContext() must report
// the SAME reason Get() implicitly does ("auth token invalid"), not a
// downstream network / auth reason. If it reports anything else, operators
// and autoscalers observing only /readyz will not see that every /secrets/*
// call is already short-circuiting to ErrProviderUnavailable, and the
// provider is effectively a silent zombie.
//
// This test is the system-level companion to the unit-level T199 RED
// (TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy): the unit test
// pins the "no outbound I/O" half of the contract with a pure stub
// lifecycle, and this test pins the "real lifecycle + real OpenBao +
// observable Reason" half, because a behaviour-preserving fix must hold
// end-to-end, not just under a fake lifecycle.
//
// Phase 20 / AGE-413 note: the public HealthStatus.Reason surface was
// re-bucketed into the FR-060 closed enum (see plan.md §Per-FR Decisions
// → FR-060 Full-method enum addendum, Table B row 8 extended). A
// degraded TokenLifecycleManager now surfaces as Reason == "auth token
// invalid", not the pre-Phase-20 free-form "lifecycle degraded" string;
// the old free-form string is preserved for log-based audit trails on
// the openbao.health.lifecycle_degraded zap record's "lifecycle_state"
// field.
//
// Scenario:
//  1. Seed KV v2 so Get() has a valid target when it would otherwise succeed.
//  2. Mint a renewable child token under "secret-reader" and write it to a
//     token file so the provider's TokenLifecycleManager owns its lifecycle.
//  3. Build the provider with WithReauthBackoff(50ms, 200ms) so the lifecycle
//     watcher observes the post-revocation re-auth failure and transitions
//     to degraded within a few hundred milliseconds (vs. the 2s→60s
//     production defaults which would blow past the Eventually budget).
//  4. Verify the provider is healthy and can Get() before revocation.
//  5. Revoke the child token by accessor via the root client (the same
//     operator path `bao token revoke-accessor` uses).
//  6. Wait (Eventually, bounded at 30s with 250ms probes) until Get()
//     returns secret.ErrProviderUnavailable — this is the portable signal
//     that p.lifecycle.IsDegraded() is true and Get() is short-circuiting.
//  7. Immediately probe Health() and pin the post-remediation contract:
//     - Healthy MUST be false.
//     - Reason MUST be exactly "auth token invalid" — the canonical
//     FR-060 closed-enum token (Phase 20 / AGE-413 Full-method enum
//     addendum, Table B row 8 extended); see the Phase 20 / AGE-413
//     note above for the pre-/post-Phase-20 string migration.
//
// (Story: Post-Merge Quality / F6; Plan: Theme 49.1; R5-v3 / T200,
// Phase 20 / AGE-413)
func TestUS6_Health_DegradedLifecycleSplitBrain(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "split-brain-test",
	})
	env.createSecretReadPolicy(t, "secret-reader")

	ctx := context.Background()

	// Use a short TTL (10s) so the SDK's LifetimeWatcher attempts renewal
	// within the test window; at ~2/3 of TTL it will hit the revoked token,
	// bubble through DoneCh, trigger retryReauth (which fails against the
	// revoked token), and set lifecycle.degraded=true. This mirrors the
	// portable pattern already pinned by TestUS7_DegradedState_TokenRevoked.
	childToken := createRenewableToken(t, env, "10s", []string{"default", "secret-reader"})

	tokenFile := writeChildTokenFile(t, childToken)

	cfg := openbao.Config{
		Address: env.address,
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
		openbao.WithLogger(env.logger),
		openbao.WithReauthBackoff(50*time.Millisecond, 200*time.Millisecond),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	require.True(t, provider.Health().Healthy,
		"provider must be healthy before revocation")
	_, err = provider.Get(ctx, "db/password")
	require.NoError(t, err, "provider must serve Get() before revocation")

	_, err = env.client.Logical().WriteWithContext(ctx, "auth/token/revoke", map[string]interface{}{
		"token": childToken,
	})
	require.NoError(t, err, "revoke the child token (operator revocation drill)")

	// Wait for the lifecycle to observe the revocation + re-auth failure
	// and enter the degraded state. Get() returning ErrProviderUnavailable
	// is the portable observable signal that p.lifecycle.IsDegraded() is
	// true — the same signal TestUS7_DegradedState_TokenRevoked already
	// pins. Once we see it, Health() is the subject under test.
	assert.Eventually(t, func() bool {
		_, getErr := provider.Get(ctx, "db/password")
		return errors.Is(getErr, secret.ErrProviderUnavailable)
	}, 30*time.Second, 250*time.Millisecond,
		"Get() must short-circuit to ErrProviderUnavailable once the lifecycle is degraded")

	hs := provider.Health()
	assert.False(t, hs.Healthy,
		"HealthWithContext must report unhealthy when the token "+
			"lifecycle is degraded (F6 split-brain with Get())")
	assert.Equal(t, "auth token invalid", hs.Reason,
		"Reason must be the canonical FR-060 \"auth token invalid\" enum token — "+
			"Table B row 8 semantic extended to pre-probe lifecycle state per Phase 20 / AGE-413")
}

// startUninitializedOpenBaoContainer launches an OpenBao container in
// server mode without running `bao operator init`. The returned address
// points at a server that responds to /v1/sys/health with HTTP 501
// (uninitialized) — the FR-060 Table A row 1 canary. The container is
// registered for termination via t.Cleanup so tests never leak state.
//
// Unlike newOpenBaoNonDevTestEnv, this helper deliberately skips Init
// and Unseal so the server stays in the pre-initialization state for
// the full test lifetime. Callers get just an address string; building
// a Provider against it must go through openbao.NewProviderForSystemTest
// because NewProvider's Login bootstrap cannot succeed against an
// uninitialized server. (Phase 16e / AGE-350 / T257)
func startUninitializedOpenBaoContainer(t *testing.T) string {
	t.Helper()

	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        openbaoImage,
		ExposedPorts: []string{openbaoPort},
		Env: map[string]string{
			"BAO_LOCAL_CONFIG": `{"storage":{"inmem":{}},"listener":{"tcp":{"address":"0.0.0.0:8200","tls_disable":"true"}},"disable_mlock":true}`,
		},
		Cmd: []string{"server"},
		WaitingFor: wait.ForAll(
			wait.ForLog(openbaoReadyLogLine),
			wait.ForListeningPort(openbaoPort),
		).WithStartupTimeout(openbaoStartupTimeout),
	}

	container, err := startOpenBaoContainer(ctx, req)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, mappedPort, err := openbaoMappedEndpointWithRetry(ctx, container, 0, 0)
	require.NoError(t, err)

	return fmt.Sprintf("http://%s:%s", host, mappedPort.Port())
}

// TestHealth_Uninitialized_ReportsReason (T257 / FR-060 Table A row 1)
// pins the uninitialized-server canary at the system-test layer: a real
// OpenBao container running in server mode with `bao operator init` NOT
// invoked must cause Provider.HealthWithContext to return the canonical
// "server uninitialized" Reason.
//
// The Provider is built via openbao.NewProviderForSystemTest (the
// `system`-tagged test backdoor in pkg/openbao) because NewProvider's
// Login bootstrap cannot succeed against an uninitialized server — no
// auth method can mint a token until /sys/init has run. Since
// /v1/sys/health is unauthenticated, a minimal Provider shell with just
// a client, a logger, and an OTel instrumentation is sufficient to
// exercise the Table A reason mapping end-to-end.
//
// Pre-closure (single-bucket "unhealthy") this assertion would have
// failed. Post-T260 wiring of HealthWithContext through mapHealthReason,
// it pins the binding 501 → "server uninitialized" row for operators.
// (Phase 16e / AGE-350 / T257)
func TestHealth_Uninitialized_ReportsReason(t *testing.T) {
	address := startUninitializedOpenBaoContainer(t)

	cfg := api.DefaultConfig()
	cfg.Address = address
	cfg.MaxRetries = 0
	cfg.Timeout = 10 * time.Second
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	provider := openbao.NewProviderForSystemTest(client, 2, "secret", "", logger)
	t.Cleanup(func() { _ = provider.Close() })

	hs := provider.Health()
	assert.False(t, hs.Healthy,
		"provider must report unhealthy against an uninitialized OpenBao")
	assert.Equal(t, "server uninitialized", hs.Reason,
		"FR-060 Table A row 1: HTTP 501 (uninitialized) must surface the canonical "+
			"\"server uninitialized\" Reason, not a generic unhealthy bucket")
}

// TestHealth_Sealed_ReportsReason (T258 / FR-060 Table A row 3) pins
// the sealed-server canary at the system-test layer in the minimum form
// required by the FR-060 closure: start a non-dev container, initialize
// with `bao operator init`, then seal with `bao operator seal`, and
// assert that Provider.HealthWithContext emits the canonical
// "server sealed" Reason.
//
// This is the focused complement to TestUS6_Health_SealedThenRecovered:
// where that test additionally exercises the seal→unseal recovery
// transition, this one pins only the sealed→Reason mapping so a
// regression that changes the recovery path (e.g. an unseal timing
// change) cannot mask a regression in the pre-closure reason bucket.
// (Phase 16e / AGE-350 / T258)
func TestHealth_Sealed_ReportsReason(t *testing.T) {
	env := newOpenBaoNonDevTestEnv(t)

	provider := newTokenAuthProvider(t, env.openbaoTestEnv, 2, "secret", "")

	require.True(t, provider.Health().Healthy,
		"provider must be healthy before seal")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, env.client.Sys().SealWithContext(ctx),
		"seal OpenBao out-of-band to drive the Table A row 3 canary")

	hs := provider.Health()
	assert.False(t, hs.Healthy,
		"provider must report unhealthy against a sealed OpenBao")
	assert.Equal(t, "server sealed", hs.Reason,
		"FR-060 Table A row 3: HTTP 503 + Sealed=true must surface the canonical "+
			"\"server sealed\" Reason, not a generic unhealthy bucket")
}

// TestHealth_Standby_ReportsReason_SKIPPED (T261 / FR-060 Table A row 2
// scaffold) is intentionally parked as a t.Skipf scaffold because
// OpenBao's dev mode cannot reliably produce a standby state — doing so
// requires an HA cluster configuration that is out of scope for the
// AGE-341 six-FR closure. The skip keeps a live test-shaped anchor in
// the test suite so when HA support lands (tracked under AGE-341), the
// follow-up PR can remove the Skipf and fill in the standby drive:
// e.g. start two OpenBao nodes with Raft HA, wait for leader election,
// hit the follower's /sys/health via the provider's client, and assert
// Reason == "server standby".
//
// Until then, T251's unit test (`TestMapHealthReason_Standby` covering
// HTTP 429 and 473) pins the helper-layer contract so the Table A row 2
// mapping is not left untested. See plan §FR-060 Decision last
// paragraph. (Phase 16e / AGE-350 / T261)
func TestHealth_Standby_ReportsReason_SKIPPED(t *testing.T) {
	t.Skipf("AGE-341: standby reason is not exercised by system tests — " +
		"OpenBao dev mode cannot reliably emit a standby /sys/health " +
		"response; an HA Raft cluster is required. The helper-level " +
		"contract is pinned by TestMapHealthReason_Standby (HTTP 429 " +
		"and 473) in pkg/openbao/provider_test.go (FR-060 Table A row 2).")
}
