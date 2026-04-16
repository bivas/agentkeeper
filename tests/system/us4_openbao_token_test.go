//go:build system

package system

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

func newTokenFileAuthProvider(t *testing.T, env *openbaoTestEnv, tokenFile string) *openbao.Provider {
	t.Helper()
	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "token",
			Token: openbao.TokenAuthConfig{
				TokenFile: tokenFile,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

func TestUS4_OpenBao_TokenAuth_EndToEnd(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "dev/api-key", map[string]interface{}{
		"key":    "dev-token-secret-value",
		"format": "bearer",
	})

	provider := newTokenFileAuthProvider(t, env, env.tokenFile)

	sv, err := provider.Get(context.Background(), "dev/api-key")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "dev-token-secret-value", data["key"])
	assert.Equal(t, "bearer", data["format"])
	verifySecretMetadata(t, sv.Metadata)
}

func TestUS4_OpenBao_TokenAuth_ProviderName(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenFileAuthProvider(t, env, env.tokenFile)
	assert.Equal(t, "openbao", provider.Name())
}

func TestUS4_OpenBao_TokenAuth_MultipleSecrets(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "dev/db", map[string]interface{}{
		"password": "local-db-pass",
	})
	env.seedKVv2Secret(t, "dev/cache", map[string]interface{}{
		"password": "local-cache-pass",
	})

	provider := newTokenFileAuthProvider(t, env, env.tokenFile)

	sv1, err := provider.Get(context.Background(), "dev/db")
	require.NoError(t, err)
	data1 := parseSecretData(t, sv1.Data)
	assert.Equal(t, "local-db-pass", data1["password"])

	sv2, err := provider.Get(context.Background(), "dev/cache")
	require.NoError(t, err)
	data2 := parseSecretData(t, sv2.Data)
	assert.Equal(t, "local-cache-pass", data2["password"])
}

func TestUS4_OpenBao_TokenAuth_NotFound(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenFileAuthProvider(t, env, env.tokenFile)

	_, err := provider.Get(context.Background(), "dev/nonexistent")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrNotFound)
}

func TestUS4_OpenBao_TokenAuth_MissingTokenFile(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	missingFile := filepath.Join(t.TempDir(), "nonexistent-token")

	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "token",
			Token: openbao.TokenAuthConfig{
				TokenFile: missingFile,
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when token file does not exist")
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestUS4_OpenBao_TokenAuth_Health(t *testing.T) {
	env := newOpenBaoTestEnv(t)
	provider := newTokenFileAuthProvider(t, env, env.tokenFile)

	hs := provider.Health()
	assert.True(t, hs.Healthy)
}
