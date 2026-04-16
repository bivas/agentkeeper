//go:build system

package system

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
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
		Address:    env.address,
		KVMount:    mount,
		KVVersion:  kvVersion,
		PathPrefix: pathPrefix,
		Timeout:    10 * time.Second,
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
