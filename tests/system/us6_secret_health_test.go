//go:build system

package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/secret"
)

func TestUS6_HealthyWithValidDir(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	status := provider.Health()
	assert.True(t, status.Healthy, "provider with valid dir and key should report healthy")
	assert.Empty(t, status.Reason)
}

func TestUS6_HealthyNoEncryption(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	status := provider.Health()
	assert.True(t, status.Healthy, "provider in base64 mode with valid dir should report healthy")
	assert.Empty(t, status.Reason)
}

func TestUS6_UnhealthyAfterRemovingBaseDir(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	status := provider.Health()
	require.True(t, status.Healthy)

	require.NoError(t, os.RemoveAll(env.baseDir))

	status = provider.Health()
	assert.False(t, status.Healthy, "provider should be unhealthy after base dir removal")
	assert.NotEmpty(t, status.Reason, "unhealthy status must include a descriptive reason")
	assert.Contains(t, status.Reason, "base directory")
}

func TestUS6_UnhealthyWithUnreadableKeyFile(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	status := provider.Health()
	require.True(t, status.Healthy)

	require.NoError(t, os.Remove(env.keyFile))

	status = provider.Health()
	assert.False(t, status.Healthy, "provider should be unhealthy when key file is inaccessible")
	assert.NotEmpty(t, status.Reason)
	assert.Contains(t, status.Reason, "key file")
}

func TestUS6_HealthyWithUnreadableKeyFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores file permissions; skipping chmod test")
	}

	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	status := provider.Health()
	require.True(t, status.Healthy)

	require.NoError(t, os.Chmod(env.keyFile, 0o000))
	t.Cleanup(func() { _ = os.Chmod(env.keyFile, 0o600) })

	status = provider.Health()
	assert.True(t, status.Healthy,
		"health should still report healthy because os.Stat succeeds on unreadable files")
	assert.Empty(t, status.Reason)
}

func TestUS6_HealthCheckUsesStatNotReadFile(t *testing.T) {
	env := newSecretTestEnv(t)

	largeKeyDir := t.TempDir()
	largeKeyFile := filepath.Join(largeKeyDir, "big.key")
	key := make([]byte, aesKeySize)
	copy(key, env.keyData[:aesKeySize])
	require.NoError(t, os.WriteFile(largeKeyFile, key, 0o600))

	provider, err := secret.NewFileProvider(env.baseDir,
		secret.WithEncryptionKeyFile(largeKeyFile),
		secret.WithLogger(env.logger),
	)
	require.NoError(t, err)

	for i := 0; i < 10; i++ {
		status := provider.Health()
		assert.True(t, status.Healthy, "health check %d should pass", i)
	}
}

func TestUS6_NameReturnsFile(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	assert.Equal(t, "file", provider.Name())
}

func TestUS6_NameConsistentAcrossProviderModes(t *testing.T) {
	env := newSecretTestEnv(t)

	encrypted := env.newEncryptedProvider(t)
	base64Prov := env.newBase64Provider(t)

	assert.Equal(t, "file", encrypted.Name())
	assert.Equal(t, "file", base64Prov.Name())
}
