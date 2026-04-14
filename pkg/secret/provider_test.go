package secret

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func writeKeyFile(t *testing.T, dir string) string {
	t.Helper()
	key := make([]byte, aesKeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	path := filepath.Join(dir, "encryption.key")
	require.NoError(t, os.WriteFile(path, key, 0o600))
	return path
}

func TestNewFileProvider_EncryptedMode(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, FormatVersionEncrypted, p.codec.FormatVersion())
}

func TestNewFileProvider_Base64ModeNoKey(t *testing.T) {
	baseDir := t.TempDir()
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	p, err := NewFileProvider(baseDir, WithLogger(logger))
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Equal(t, FormatVersionBase64, p.codec.FormatVersion())

	found := false
	for _, entry := range logs.All() {
		if entry.Message == "secret.provider.init.no_encrypt" {
			found = true
			break
		}
	}
	assert.True(t, found, "expected warning about no encryption key")
}

func TestNewFileProvider_InvalidKeyFileSize(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := filepath.Join(t.TempDir(), "bad.key")
	require.NoError(t, os.WriteFile(keyFile, []byte("too-short"), 0o600))

	_, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrKeyFileInvalid))
}

func TestNewFileProvider_MissingKeyFile(t *testing.T) {
	baseDir := t.TempDir()

	_, err := NewFileProvider(baseDir, WithEncryptionKeyFile("/nonexistent/key"))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrKeyFileInvalid))
}

func TestNewFileProvider_MissingBaseDir(t *testing.T) {
	_, err := NewFileProvider("/nonexistent/base/dir")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrBaseDirInaccessible))
}

func TestNewFileProvider_WorldReadableBaseDir(t *testing.T) {
	baseDir := t.TempDir()
	require.NoError(t, os.Chmod(baseDir, 0o755))

	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	p, err := NewFileProvider(baseDir, WithLogger(logger))
	require.NoError(t, err)
	require.NotNil(t, p)

	found := false
	for _, entry := range logs.All() {
		if entry.Message == "secret.provider.init.perms" {
			found = true
			break
		}
	}
	assert.True(t, found, "expected warning about world-readable base dir")
}

func TestNewFileProvider_ExplicitMappings(t *testing.T) {
	baseDir := t.TempDir()
	mappings := map[string]string{
		"db-pass": "db-pass.secret",
	}

	p, err := NewFileProvider(baseDir, WithNameMappings(mappings))
	require.NoError(t, err)
	require.NotNil(t, p)
	_, isExplicit := p.resolver.(*explicitMapResolver)
	assert.True(t, isExplicit, "expected explicit map resolver")
}

func TestNewFileProvider_NoMappings(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)
	require.NotNil(t, p)
	_, isConvention := p.resolver.(*conventionResolver)
	assert.True(t, isConvention, "expected convention resolver")
}

func TestNewFileProvider_Name(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)
	assert.Equal(t, "file", p.Name())
}
