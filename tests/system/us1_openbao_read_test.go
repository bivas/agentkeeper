//go:build system

package system

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

func newTokenAuthProvider(t *testing.T, env *openbaoTestEnv, kvVersion int, mount, pathPrefix string) *openbao.Provider {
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
			Token: openbao.TokenAuthConfig{
				TokenFile: env.tokenFile,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

func TestUS1_OpenBao_RetrieveSecret_KVv2(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "super-secret-value",
		"username": "admin",
	})

	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	sv, err := provider.Get(context.Background(), "db/password")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "super-secret-value", data["password"])
	assert.Equal(t, "admin", data["username"])
	verifySecretMetadata(t, sv.Metadata)
}

func TestUS1_OpenBao_RetrieveSecret_KVv2_WithPrefix(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "myapp/db/password", map[string]interface{}{
		"password": "prefixed-secret",
	})

	provider := newTokenAuthProvider(t, env, 2, "secret", "myapp")

	sv, err := provider.Get(context.Background(), "db/password")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "prefixed-secret", data["password"])
}

func TestUS1_OpenBao_RetrieveSecret_KVv2_NotFound(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	_, err := provider.Get(context.Background(), "nonexistent/secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrNotFound)
}

func TestUS1_OpenBao_RetrieveSecret_KVv2_InvalidName(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	_, err := provider.Get(context.Background(), "../escape")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrInvalidName)
}

func TestUS1_OpenBao_RetrieveSecret_KVv2_MultipleKeys(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "config/app", map[string]interface{}{
		"host":     "localhost",
		"port":     float64(5432),
		"database": "mydb",
	})

	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	sv, err := provider.Get(context.Background(), "config/app")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "localhost", data["host"])
	assert.Equal(t, float64(5432), data["port"])
	assert.Equal(t, "mydb", data["database"])
}

func TestUS1_OpenBao_ProviderName(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenAuthProvider(t, env, 2, "secret", "")
	assert.Equal(t, "openbao", provider.Name())
}

func TestUS1_OpenBao_ProviderHealth(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	hs := provider.Health()
	assert.True(t, hs.Healthy)
}

func TestUS1_OpenBao_RetrieveSecret_KVv1(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.enableKVv1(t, "kv1")
	env.seedKVv1Secret(t, "kv1", "db/password", map[string]interface{}{
		"password": "v1-secret-value",
	})

	provider := newTokenAuthProvider(t, env, 1, "kv1", "")

	sv, err := provider.Get(context.Background(), "db/password")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "v1-secret-value", data["password"])
	verifySecretMetadata(t, sv.Metadata)
}
