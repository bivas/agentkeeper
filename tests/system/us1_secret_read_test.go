//go:build system

package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/secret"
)

func TestUS1_GetEncryptedSecret(t *testing.T) {
	env := newSecretTestEnv(t)
	recorder := &recordingEmitter{}
	provider := env.newEncryptedProvider(t, secret.WithAuditEmitter(recorder))

	expected := []byte("my-super-secret-database-password")
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "db-password", expected)

	val, err := provider.Get(context.Background(), "db-password")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestUS1_GetNonexistentSecret(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	_, err := provider.Get(context.Background(), "does-not-exist")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrNotFound))
}

func TestUS1_GetCorruptedFile(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	corruptedData := append([]byte{0x01}, []byte("definitely-not-valid-ciphertext-data")...)
	require.NoError(t, os.WriteFile(filepath.Join(env.baseDir, "corrupted"), corruptedData, 0o600))

	_, err := provider.Get(context.Background(), "corrupted")
	require.Error(t, err)
	assert.True(t,
		errors.Is(err, secret.ErrDecryptionFailed) || errors.Is(err, secret.ErrCorruptedFile),
		"expected ErrDecryptionFailed or ErrCorruptedFile, got: %v", err)
}

func TestUS1_GetZeroByteFile(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	require.NoError(t, os.WriteFile(filepath.Join(env.baseDir, "empty-file"), []byte{}, 0o600))

	_, err := provider.Get(context.Background(), "empty-file")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrCorruptedFile))
}

func TestUS1_GetBase64Secret(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	expected := []byte("base64-secret-for-dev-mode")
	writeBase64SecretFile(t, env.baseDir, "dev-secret", expected)

	val, err := provider.Get(context.Background(), "dev-secret")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestUS1_GetNestedSecretPath(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	expected := []byte("nested-secret-value")
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "payments/db-password", expected)

	val, err := provider.Get(context.Background(), "payments/db-password")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestUS1_AuditEventsEmittedOnAllOperations(t *testing.T) {
	env := newSecretTestEnv(t)
	recorder := &recordingEmitter{}
	provider := env.newEncryptedProvider(t, secret.WithAuditEmitter(recorder))

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "audit-test", []byte("audit-value"))

	// Successful read
	_, err := provider.Get(context.Background(), "audit-test")
	require.NoError(t, err)

	// Failed read (not found)
	_, err = provider.Get(context.Background(), "missing-secret")
	require.Error(t, err)

	// Failed read (corrupted)
	require.NoError(t, os.WriteFile(
		filepath.Join(env.baseDir, "bad-file"),
		[]byte{0x01, 0xFF},
		0o600,
	))
	_, _ = provider.Get(context.Background(), "bad-file")

	require.Len(t, recorder.events, 3, "expected audit event for each Get() call")

	for i, event := range recorder.events {
		assert.Equal(t, "file", event.Metadata["provider"], "event %d missing provider metadata", i)
		assert.Equal(t, "file", event.ActorID, "event %d missing ActorID", i)
	}

	assert.Equal(t, "secret.read", recorder.events[0].Action)
	assert.Equal(t, "success", recorder.events[0].Result)
	assert.Equal(t, "audit-test", recorder.events[0].TargetID)

	assert.Equal(t, "secret.read", recorder.events[1].Action)
	assert.Equal(t, "not_found", recorder.events[1].Result)
	assert.Equal(t, "missing-secret", recorder.events[1].TargetID)

	assert.Equal(t, "secret.read", recorder.events[2].Action)
	assert.Equal(t, "error", recorder.events[2].Result)
	assert.Equal(t, "bad-file", recorder.events[2].TargetID)
}

func TestUS1_GetMultipleSecrets(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	secrets := map[string][]byte{
		"secret-a":      []byte("value-a"),
		"secret-b":      []byte("value-b"),
		"nested/secret": []byte("nested-value"),
	}

	for name, val := range secrets {
		writeEncryptedSecretFile(t, env.baseDir, env.keyData, name, val)
	}

	for name, expected := range secrets {
		val, err := provider.Get(context.Background(), name)
		require.NoError(t, err, "failed to read %q", name)
		assert.Equal(t, expected, val.Data, "wrong value for %q", name)
	}
}
