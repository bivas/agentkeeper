//go:build system

package system

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/secret"
)

const (
	formatVersionEncrypted byte = 0x01
	formatVersionBase64    byte = 0x02
	aesKeySize                  = 32
	nonceSize                   = 12
)

// secretTestEnv holds the infrastructure for secret provider system tests.
type secretTestEnv struct {
	baseDir string
	keyFile string
	keyData []byte
	logger  *zap.Logger
}

// newSecretTestEnv creates a temp directory structure with a random 32-byte
// encryption key file. The temp dirs are cleaned up by t.Cleanup.
func newSecretTestEnv(t *testing.T) *secretTestEnv {
	t.Helper()

	baseDir := t.TempDir()
	keyDir := t.TempDir()

	key := make([]byte, aesKeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)

	keyFile := filepath.Join(keyDir, "encryption.key")
	require.NoError(t, os.WriteFile(keyFile, key, 0o600))

	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	return &secretTestEnv{
		baseDir: baseDir,
		keyFile: keyFile,
		keyData: key,
		logger:  logger,
	}
}

// newEncryptedProvider returns a FileProvider configured with encryption.
func (e *secretTestEnv) newEncryptedProvider(t *testing.T, opts ...secret.Option) *secret.FileProvider {
	t.Helper()
	allOpts := []secret.Option{
		secret.WithEncryptionKeyFile(e.keyFile),
		secret.WithLogger(e.logger),
	}
	allOpts = append(allOpts, opts...)
	p, err := secret.NewFileProvider(e.baseDir, allOpts...)
	require.NoError(t, err)
	return p
}

// newBase64Provider returns a FileProvider in base64 (unencrypted) mode.
func (e *secretTestEnv) newBase64Provider(t *testing.T, opts ...secret.Option) *secret.FileProvider {
	t.Helper()
	allOpts := []secret.Option{
		secret.WithLogger(e.logger),
	}
	allOpts = append(allOpts, opts...)
	p, err := secret.NewFileProvider(e.baseDir, allOpts...)
	require.NoError(t, err)
	return p
}

// recordingEmitter captures audit events for assertion.
type recordingEmitter struct {
	events []secret.AuditEvent
}

func (r *recordingEmitter) Emit(_ context.Context, event secret.AuditEvent) {
	r.events = append(r.events, event)
}

// writeEncryptedSecretFile creates a properly formatted encrypted secret file
// using the raw AES-256-GCM key. This bypasses Put() so it can be used in
// phases before write support is implemented.
func writeEncryptedSecretFile(t *testing.T, baseDir string, key []byte, name string, plaintext []byte) {
	t.Helper()

	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)

	nonce := make([]byte, nonceSize)
	_, err = io.ReadFull(rand.Reader, nonce)
	require.NoError(t, err)

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	formatted := make([]byte, 1+len(ciphertext))
	formatted[0] = formatVersionEncrypted
	copy(formatted[1:], ciphertext)

	absPath := filepath.Join(baseDir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(absPath), 0o700))
	require.NoError(t, os.WriteFile(absPath, formatted, 0o600))
}

// writeBase64SecretFile creates a properly formatted base64 secret file.
// This bypasses Put() so it can be used in phases before write support.
func writeBase64SecretFile(t *testing.T, baseDir string, name string, plaintext []byte) {
	t.Helper()

	encoded := make([]byte, base64.StdEncoding.EncodedLen(len(plaintext)))
	base64.StdEncoding.Encode(encoded, plaintext)

	formatted := make([]byte, 1+len(encoded))
	formatted[0] = formatVersionBase64
	copy(formatted[1:], encoded)

	absPath := filepath.Join(baseDir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(absPath), 0o700))
	require.NoError(t, os.WriteFile(absPath, formatted, 0o600))
}

// generateKey creates a random 32-byte AES-256 key for testing.
func generateKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, aesKeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return key
}
