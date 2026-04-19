//go:build system

package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
// surface an `auth token invalid` failure so the broker's /healthz endpoint
// can report SUS rather than silently serve requests that will fail.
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
// the SAME reason Get() implicitly does ("lifecycle degraded"), not a
// downstream network / auth reason. If it reports anything else, operators
// and autoscalers observing only /healthz will not see that every /secrets/*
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
//     - Reason MUST be exactly "lifecycle degraded" (the canonical string
//     agreed in T202's implementation block, also pinned by T199).
//
// On current HEAD (pre-T202) step 7 MUST FAIL because HealthWithContext()
// skips the lifecycle check and contacts the server. The expected RED
// symptom is Reason == "auth token invalid" (from LookupSelfWithContext
// failing against the revoked token at pkg/openbao/provider.go:450-454) or
// another downstream-stage reason — any value other than "lifecycle
// degraded" is a valid RED signal. The captured RED evidence in the
// tasks.md Execution Notes will show the actual symptom observed.
// (Story: Post-Merge Quality / F6; Plan: Theme 49.1; R5-v3 / T200)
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
	assert.Equal(t, "lifecycle degraded", hs.Reason,
		"Reason must be the canonical \"lifecycle degraded\" string "+
			"(verbatim contract with T202's implementation and T199's "+
			"unit-level pin); anything else is the RED symptom of F6")
}
