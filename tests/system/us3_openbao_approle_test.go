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
)

func newAppRoleAuthProvider(t *testing.T, env *openbaoTestEnv, roleIDFile, secretIDFile string) *openbao.Provider {
	t.Helper()
	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   roleIDFile,
				SecretIDFile: secretIDFile,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

func TestUS3_OpenBao_AppRoleAuth_SecretRetrieval(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName:      "ci-role",
		TokenPolicies: []string{"default"},
	})

	env.seedKVv2Secret(t, "ci/deploy-key", map[string]interface{}{
		"key": "approle-secret-value",
	})

	provider := newAppRoleAuthProvider(t, env, creds.RoleIDFile, creds.SecretIDFile)

	sv, err := provider.Get(context.Background(), "ci/deploy-key")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "approle-secret-value", data["key"])
	verifySecretMetadata(t, sv.Metadata)
}

func TestUS3_OpenBao_AppRoleAuth_ProviderName(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "name-role",
	})

	provider := newAppRoleAuthProvider(t, env, creds.RoleIDFile, creds.SecretIDFile)
	assert.Equal(t, "openbao", provider.Name())
}

func TestUS3_OpenBao_AppRoleAuth_MultipleSecrets(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "multi-role",
	})

	env.seedKVv2Secret(t, "ci/first", map[string]interface{}{
		"value": "first-ci-secret",
	})
	env.seedKVv2Secret(t, "ci/second", map[string]interface{}{
		"value": "second-ci-secret",
	})

	provider := newAppRoleAuthProvider(t, env, creds.RoleIDFile, creds.SecretIDFile)

	sv1, err := provider.Get(context.Background(), "ci/first")
	require.NoError(t, err)
	data1 := parseSecretData(t, sv1.Data)
	assert.Equal(t, "first-ci-secret", data1["value"])

	sv2, err := provider.Get(context.Background(), "ci/second")
	require.NoError(t, err)
	data2 := parseSecretData(t, sv2.Data)
	assert.Equal(t, "second-ci-secret", data2["value"])
}

func TestUS3_OpenBao_AppRoleAuth_MissingSecretIDFile(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "missing-file-role",
	})

	missingFile := filepath.Join(t.TempDir(), "nonexistent-secret-id")

	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   creds.RoleIDFile,
				SecretIDFile: missingFile,
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when secret-id file does not exist")
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestUS3_OpenBao_AppRoleAuth_MissingRoleIDFile(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "missing-roleid-role",
	})

	missingFile := filepath.Join(t.TempDir(), "nonexistent-role-id")

	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   missingFile,
				SecretIDFile: creds.SecretIDFile,
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when role-id file does not exist")
	assert.ErrorIs(t, err, os.ErrNotExist)
}
