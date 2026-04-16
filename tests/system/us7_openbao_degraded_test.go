//go:build system

package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

// TestUS7_DegradedState_TokenRevoked verifies that when the broker's auth
// token is revoked, the provider enters degraded state (returning
// ErrProviderUnavailable) and recovers automatically when a valid token is
// written to the token file.
func TestUS7_DegradedState_TokenRevoked(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "degradation-test",
	})
	env.createSecretReadPolicy(t, "secret-reader")

	ctx := context.Background()

	childToken := createRenewableToken(t, env, "10s", []string{"default", "secret-reader"})

	tokenDir := t.TempDir()
	tokenFile := filepath.Join(tokenDir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(childToken), 0o600))

	provider := newTokenAuthProviderFromFile(t, env, tokenFile)

	sv, err := provider.Get(ctx, "db/password")
	require.NoError(t, err)
	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "degradation-test", data["password"])

	_, err = env.client.Logical().WriteWithContext(ctx, "auth/token/revoke", map[string]interface{}{
		"token": childToken,
	})
	require.NoError(t, err)

	assert.Eventually(t, func() bool {
		_, getErr := provider.Get(ctx, "db/password")
		return errors.Is(getErr, secret.ErrProviderUnavailable)
	}, 30*time.Second, 500*time.Millisecond,
		"should return ErrProviderUnavailable after token revocation")
}

// TestUS7_DegradedState_RecoveryAfterNewToken verifies the full
// degrade → recover lifecycle: revoke token, wait for degraded state,
// write a new valid token, verify automatic recovery.
func TestUS7_DegradedState_RecoveryAfterNewToken(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "recovery-test",
	})
	env.createSecretReadPolicy(t, "secret-reader")

	ctx := context.Background()

	childToken := createRenewableToken(t, env, "10s", []string{"default", "secret-reader"})

	tokenDir := t.TempDir()
	tokenFile := filepath.Join(tokenDir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(childToken), 0o600))

	provider := newTokenAuthProviderFromFile(t, env, tokenFile)

	sv, err := provider.Get(ctx, "db/password")
	require.NoError(t, err)
	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "recovery-test", data["password"])

	_, err = env.client.Logical().WriteWithContext(ctx, "auth/token/revoke", map[string]interface{}{
		"token": childToken,
	})
	require.NoError(t, err)

	assert.Eventually(t, func() bool {
		_, getErr := provider.Get(ctx, "db/password")
		return errors.Is(getErr, secret.ErrProviderUnavailable)
	}, 30*time.Second, 500*time.Millisecond,
		"should enter degraded state after token revocation")

	newToken := createRenewableToken(t, env, "1h", []string{"default", "secret-reader"})
	require.NoError(t, os.WriteFile(tokenFile, []byte(newToken), 0o600))

	assert.Eventually(t, func() bool {
		sv, getErr := provider.Get(ctx, "db/password")
		if getErr != nil {
			return false
		}
		d := parseSecretData(t, sv.Data)
		return d["password"] == "recovery-test"
	}, 30*time.Second, 500*time.Millisecond,
		"should recover after new valid token is written to file")
}

// createRenewableToken creates a renewable child token with the given TTL
// and policies using the root client.
func createRenewableToken(t *testing.T, env *openbaoTestEnv, ttl string, policies []string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tokenSecret, err := env.client.Logical().WriteWithContext(ctx, "auth/token/create", map[string]interface{}{
		"ttl":       ttl,
		"renewable": true,
		"policies":  policies,
	})
	require.NoError(t, err)
	require.NotNil(t, tokenSecret)
	require.NotNil(t, tokenSecret.Auth)
	return tokenSecret.Auth.ClientToken
}

func newTokenAuthProviderFromFile(t *testing.T, env *openbaoTestEnv, tokenFile string) *openbao.Provider {
	t.Helper()

	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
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
