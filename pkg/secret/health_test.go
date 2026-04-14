package secret

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileProvider_Health_AccessibleBaseDirNoEncryption(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	status := p.Health()
	assert.True(t, status.Healthy, "provider with accessible base dir should be healthy")
	assert.Empty(t, status.Reason)
}

func TestFileProvider_Health_AccessibleDirWithAccessibleKeyFile(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	status := p.Health()
	assert.True(t, status.Healthy, "provider with accessible dir and key file should be healthy")
	assert.Empty(t, status.Reason)
}

func TestFileProvider_Health_MissingBaseDir(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(baseDir))

	status := p.Health()
	assert.False(t, status.Healthy, "provider with missing base dir should be unhealthy")
	assert.Contains(t, status.Reason, "base directory")
}

func TestFileProvider_Health_UnreadableKeyFile(t *testing.T) {
	baseDir := t.TempDir()
	keyDir := t.TempDir()
	keyFile := writeKeyFile(t, keyDir)

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	require.NoError(t, os.Remove(keyFile))

	status := p.Health()
	assert.False(t, status.Healthy, "provider with inaccessible key file should be unhealthy")
	assert.Contains(t, status.Reason, "key file")
}

func TestFileProvider_Health_MultipleCallsConsistent(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	for i := 0; i < 5; i++ {
		status := p.Health()
		assert.True(t, status.Healthy, "call %d should be healthy", i)
	}
}

func TestFileProvider_Health_KeyFileRemovedThenRestored(t *testing.T) {
	baseDir := t.TempDir()
	keyDir := t.TempDir()
	keyFile := filepath.Join(keyDir, "encryption.key")
	key := make([]byte, aesKeySize)
	for i := range key {
		key[i] = byte(i)
	}
	require.NoError(t, os.WriteFile(keyFile, key, 0o600))

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	status := p.Health()
	assert.True(t, status.Healthy)

	require.NoError(t, os.Remove(keyFile))
	status = p.Health()
	assert.False(t, status.Healthy)

	require.NoError(t, os.WriteFile(keyFile, key, 0o600))
	status = p.Health()
	assert.True(t, status.Healthy)
}

func TestFileProvider_Health_BaseDirPermissionDeniedAndRecovery(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("test requires non-root user (root bypasses permission checks)")
	}

	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	status := p.Health()
	require.True(t, status.Healthy, "provider should be healthy initially")

	require.NoError(t, os.Chmod(baseDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(baseDir, 0o755) })

	status = p.Health()
	assert.False(t, status.Healthy, "provider should be unhealthy when base dir has 0o000 permissions")
	assert.Contains(t, status.Reason, "base directory")

	require.NoError(t, os.Chmod(baseDir, 0o755))
	status = p.Health()
	assert.True(t, status.Healthy, "provider should recover when permissions are restored")
	assert.Empty(t, status.Reason)
}
