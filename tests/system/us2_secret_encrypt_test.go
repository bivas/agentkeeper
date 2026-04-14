//go:build system

package system

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/secret"
)

func TestUS2_EncryptedFileNotHumanReadable(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	plaintext := []byte("super-secret-api-key-12345")
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "api-key", plaintext)

	raw, err := os.ReadFile(filepath.Join(env.baseDir, "api-key"))
	require.NoError(t, err)

	assert.False(t, bytes.Contains(raw, plaintext),
		"raw file must not contain plaintext")
	assert.False(t, utf8.Valid(raw[1:]),
		"encrypted payload should not be valid UTF-8 text")

	val, err := provider.Get(context.Background(), "api-key")
	require.NoError(t, err)
	assert.Equal(t, plaintext, val.Data)
}

func TestUS2_WrongKeyReturnsDecryptionFailed(t *testing.T) {
	env := newSecretTestEnv(t)

	plaintext := []byte("encrypted-with-original-key")
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "wrong-key-test", plaintext)

	wrongKey := make([]byte, aesKeySize)
	_, err := rand.Read(wrongKey)
	require.NoError(t, err)

	wrongKeyFile := filepath.Join(t.TempDir(), "wrong.key")
	require.NoError(t, os.WriteFile(wrongKeyFile, wrongKey, 0o600))

	wrongProvider, err := secret.NewFileProvider(env.baseDir,
		secret.WithEncryptionKeyFile(wrongKeyFile),
		secret.WithLogger(env.logger),
	)
	require.NoError(t, err)

	_, err = wrongProvider.Get(context.Background(), "wrong-key-test")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrDecryptionFailed),
		"expected ErrDecryptionFailed, got: %v", err)
}

func TestUS2_EncryptedFileHasVersionByte(t *testing.T) {
	env := newSecretTestEnv(t)

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "version-check", []byte("check-version"))

	raw, err := os.ReadFile(filepath.Join(env.baseDir, "version-check"))
	require.NoError(t, err)
	require.NotEmpty(t, raw)

	assert.Equal(t, byte(0x01), raw[0],
		"encrypted file must have 0x01 version byte prefix")
}

func TestUS2_EncryptedRoundTrip(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	secrets := map[string][]byte{
		"cred/db-pass":   []byte("p@ssw0rd!"),
		"tokens/api-key": []byte("ak_live_xxxxxxxxxxxxxxxxxxxxxxxx"),
		"binary-secret":  {0x00, 0xFF, 0xFE, 0xAB, 0x01, 0x02},
	}

	for name, plaintext := range secrets {
		writeEncryptedSecretFile(t, env.baseDir, env.keyData, name, plaintext)
	}

	for name, expected := range secrets {
		val, err := provider.Get(context.Background(), name)
		require.NoError(t, err, "failed to read %q", name)
		assert.Equal(t, expected, val.Data, "wrong value for %q", name)
	}
}

func TestUS2_EncryptedFileUniquePerWrite(t *testing.T) {
	env := newSecretTestEnv(t)

	plaintext := []byte("same-secret-value")
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "nonce-a", plaintext)
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "nonce-b", plaintext)

	rawA, err := os.ReadFile(filepath.Join(env.baseDir, "nonce-a"))
	require.NoError(t, err)
	rawB, err := os.ReadFile(filepath.Join(env.baseDir, "nonce-b"))
	require.NoError(t, err)

	assert.NotEqual(t, rawA, rawB,
		"same plaintext encrypted twice must produce different ciphertexts (random nonce)")
}
