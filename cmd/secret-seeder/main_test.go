package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/pkg/secret"
)

// T016: TestSeederNeverLogsValue — security invariant from
// contracts/seeder-cli.md §"Log shape": no log event ever carries
// a `value` field.

func makeEncryptionKeyFile(t *testing.T) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "enc-*.key")
	require.NoError(t, err)
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	_, err = f.Write(key)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	return f.Name()
}

func makeSeedsFile(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "seeds-*.yaml")
	require.NoError(t, err)
	_, err = f.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	return f.Name()
}

func TestSeederNeverLogsValue(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := makeEncryptionKeyFile(t)
	seedsContent := `seeds:
  - path: demo/secret
    value: "super-secret-value-that-must-not-be-logged"
`
	seedsFile := makeSeedsFile(t, seedsContent)

	// Build an observer core to capture all log output.
	core, recorded := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	provider, err := secret.NewFileProvider(baseDir, secret.WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	spec, err := LoadSeeds(seedsFile)
	require.NoError(t, err)

	err = runSeeder(context.Background(), logger, provider, spec)
	require.NoError(t, err)

	// Verify no log entry contains the secret value.
	secretValue := "super-secret-value-that-must-not-be-logged"
	for _, entry := range recorded.All() {
		assert.NotContains(t, entry.Message, secretValue,
			"log message must not contain the secret value")
		// Check all structured fields.
		for _, f := range entry.Context {
			if f.Type == zapcore.StringType {
				assert.NotContains(t, f.String, secretValue,
					"log field %q must not contain the secret value", f.Key)
			}
		}
		// Double-check via JSON encoding.
		raw, _ := json.Marshal(entry)
		assert.NotContains(t, string(raw), secretValue,
			"JSON-encoded log entry must not contain the secret value")
	}
}

// T017: TestSeederIdempotentOverwrite — running seeder twice on the
// same base dir + key results in identical readable values and Job
// exit 0 both times (R7).

func TestSeederIdempotentOverwrite(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := makeEncryptionKeyFile(t)
	seedsContent := `seeds:
  - path: demo/idempotent
    value: "idempotent-value"
`
	seedsFile := makeSeedsFile(t, seedsContent)
	logger := zap.NewNop()

	runAndRead := func() string {
		provider, err := secret.NewFileProvider(baseDir, secret.WithEncryptionKeyFile(keyFile))
		require.NoError(t, err)
		spec, err := LoadSeeds(seedsFile)
		require.NoError(t, err)
		err = runSeeder(context.Background(), logger, provider, spec)
		require.NoError(t, err, "seeder must exit 0")

		// Read back the value through the provider.
		readProvider, err := secret.NewFileProvider(baseDir, secret.WithEncryptionKeyFile(keyFile))
		require.NoError(t, err)
		val, err := readProvider.Get(context.Background(), "demo/idempotent")
		require.NoError(t, err)
		return string(val.Data)
	}

	first := runAndRead()
	second := runAndRead()

	assert.Equal(t, "idempotent-value", first)
	assert.Equal(t, first, second, "second run must produce identical readable value")
}

// TestSeederWritesEncryptedFile verifies that the seeder writes using the
// encrypted codec (first byte 0x02 = FormatVersionEncrypted).

func TestSeederWritesEncryptedFile(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := makeEncryptionKeyFile(t)
	seedsContent := `seeds:
  - path: demo/encrypted
    value: "plaintext-that-must-be-encrypted"
`
	seedsFile := makeSeedsFile(t, seedsContent)
	logger := zap.NewNop()

	provider, err := secret.NewFileProvider(baseDir, secret.WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)
	spec, err := LoadSeeds(seedsFile)
	require.NoError(t, err)
	err = runSeeder(context.Background(), logger, provider, spec)
	require.NoError(t, err)

	// Read raw bytes from the written file.
	filePath := filepath.Join(baseDir, "demo", "encrypted")
	raw, err := os.ReadFile(filePath)
	require.NoError(t, err)

	require.NotEmpty(t, raw, "written file must not be empty")
	assert.Equal(t, secret.FormatVersionEncrypted, raw[0], "first byte must be FormatVersionEncrypted")

	// Plaintext must NOT appear in the raw file bytes.
	assert.False(t, strings.Contains(string(raw), "plaintext-that-must-be-encrypted"),
		"plaintext must not appear in the encrypted file")
}
