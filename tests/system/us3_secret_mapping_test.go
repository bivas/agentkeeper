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

func TestUS3_ExplicitMappingResolvesCorrectFile(t *testing.T) {
	env := newSecretTestEnv(t)

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "secrets/db-cred", []byte("db-password-123"))
	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "secrets/api-key", []byte("api-key-xyz"))

	mappings := map[string]string{
		"database": "secrets/db-cred",
		"api":      "secrets/api-key",
	}
	provider := env.newEncryptedProvider(t, secret.WithNameMappings(mappings))

	val, err := provider.Get(context.Background(), "database")
	require.NoError(t, err)
	assert.Equal(t, []byte("db-password-123"), val.Data)

	val, err = provider.Get(context.Background(), "api")
	require.NoError(t, err)
	assert.Equal(t, []byte("api-key-xyz"), val.Data)
}

func TestUS3_UnmappedNameReturnsNotFound(t *testing.T) {
	env := newSecretTestEnv(t)

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "secrets/db-cred", []byte("db-password"))

	mappings := map[string]string{
		"database": "secrets/db-cred",
	}
	provider := env.newEncryptedProvider(t, secret.WithNameMappings(mappings))

	_, err := provider.Get(context.Background(), "unmapped-name")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrNotFound),
		"expected ErrNotFound for unmapped name, got: %v", err)
}

func TestUS3_ConventionResolverDefaultPath(t *testing.T) {
	env := newSecretTestEnv(t)

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "my-service-token", []byte("token-value-abc"))

	provider := env.newEncryptedProvider(t)

	val, err := provider.Get(context.Background(), "my-service-token")
	require.NoError(t, err)
	assert.Equal(t, []byte("token-value-abc"), val.Data)
}

func TestUS3_ConventionResolverNestedPath(t *testing.T) {
	env := newSecretTestEnv(t)

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "services/auth/token", []byte("nested-token-value"))

	provider := env.newEncryptedProvider(t)

	val, err := provider.Get(context.Background(), "services/auth/token")
	require.NoError(t, err)
	assert.Equal(t, []byte("nested-token-value"), val.Data)
}

func TestUS3_PathTraversalRejectedByNameValidation(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	traversalNames := []string{
		"../../../etc/passwd",
		"a/../b",
		"..secret-escape",
	}

	for _, name := range traversalNames {
		_, err := provider.Get(context.Background(), name)
		require.Error(t, err, "expected error for traversal name %q", name)
		assert.True(t,
			errors.Is(err, secret.ErrPathTraversal) || errors.Is(err, secret.ErrInvalidName),
			"expected ErrPathTraversal or ErrInvalidName for %q, got: %v", name, err)
	}
}

func TestUS3_SymlinkEscapeRejectedByConventionResolver(t *testing.T) {
	env := newSecretTestEnv(t)

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "escaped-secret")
	require.NoError(t, os.WriteFile(outsideFile, []byte{0x01, 0xFF}, 0o600))

	symlinkPath := filepath.Join(env.baseDir, "symlink-escape")
	require.NoError(t, os.Symlink(outsideFile, symlinkPath))

	provider := env.newEncryptedProvider(t)

	_, err := provider.Get(context.Background(), "symlink-escape")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrPathTraversal),
		"expected ErrPathTraversal for symlink escaping base dir, got: %v", err)
}

func TestUS3_ExplicitMappingAuditEvents(t *testing.T) {
	env := newSecretTestEnv(t)
	recorder := &recordingEmitter{}

	writeEncryptedSecretFile(t, env.baseDir, env.keyData, "mapped-file", []byte("secret-data"))

	mappings := map[string]string{
		"logical-name": "mapped-file",
	}
	provider := env.newEncryptedProvider(t,
		secret.WithNameMappings(mappings),
		secret.WithAuditEmitter(recorder),
	)

	_, err := provider.Get(context.Background(), "logical-name")
	require.NoError(t, err)

	_, err = provider.Get(context.Background(), "not-mapped")
	require.Error(t, err)

	require.Len(t, recorder.events, 2)

	assert.Equal(t, "secret.read", recorder.events[0].Action)
	assert.Equal(t, "success", recorder.events[0].Result)
	assert.Equal(t, "logical-name", recorder.events[0].TargetID)

	assert.Equal(t, "secret.read", recorder.events[1].Action)
	assert.Equal(t, "not_found", recorder.events[1].Result)
	assert.Equal(t, "not-mapped", recorder.events[1].TargetID)
}
