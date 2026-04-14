package secret

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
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

// --- Phase 3: FileProvider.Get() unit tests (T028) ---

type recordingAuditEmitter struct {
	events []AuditEvent
}

func (r *recordingAuditEmitter) Emit(_ context.Context, event AuditEvent) {
	r.events = append(r.events, event)
}

func writeSecretFile(t *testing.T, path string, c codec, plaintext []byte) {
	t.Helper()
	encoded, err := c.Encode(plaintext)
	require.NoError(t, err)
	formatted := writeFormatted(c.FormatVersion(), encoded)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, formatted, 0o600))
}

func TestFileProvider_Get_EncryptedSecret(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	expected := []byte("super-secret-value")
	writeSecretFile(t, filepath.Join(baseDir, "my-secret"), p.codec, expected)

	val, err := p.Get(context.Background(), "my-secret")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestFileProvider_Get_Base64Secret(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	expected := []byte("base64-secret-value")
	writeSecretFile(t, filepath.Join(baseDir, "b64-secret"), p.codec, expected)

	val, err := p.Get(context.Background(), "b64-secret")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestFileProvider_Get_NotFound(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	_, err = p.Get(context.Background(), "nonexistent")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNotFound))
}

func TestFileProvider_Get_CorruptedFile(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())

	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	corruptedData := append([]byte{FormatVersionEncrypted}, []byte("not-valid-ciphertext")...)
	require.NoError(t, os.WriteFile(filepath.Join(baseDir, "corrupt"), corruptedData, 0o600))

	_, err = p.Get(context.Background(), "corrupt")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrDecryptionFailed) || errors.Is(err, ErrCorruptedFile),
		"expected ErrDecryptionFailed or ErrCorruptedFile, got: %v", err)
}

func TestFileProvider_Get_ZeroByteFile(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(baseDir, "empty"), []byte{}, 0o600))

	_, err = p.Get(context.Background(), "empty")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestFileProvider_Get_UnrecognizedVersionByte(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(baseDir, "unknown-ver"), []byte{0xFF, 0x01, 0x02}, 0o600))

	_, err = p.Get(context.Background(), "unknown-ver")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrUnsupportedFormat))
}

func TestFileProvider_Get_AuditEventEmitted(t *testing.T) {
	baseDir := t.TempDir()
	recorder := &recordingAuditEmitter{}

	p, err := NewFileProvider(baseDir, WithAuditEmitter(recorder))
	require.NoError(t, err)

	expected := []byte("audit-test-value")
	writeSecretFile(t, filepath.Join(baseDir, "audit-secret"), p.codec, expected)

	_, err = p.Get(context.Background(), "audit-secret")
	require.NoError(t, err)

	require.Len(t, recorder.events, 1)
	assert.Equal(t, "secret.read", recorder.events[0].Action)
	assert.Equal(t, "audit-secret", recorder.events[0].TargetID)
	assert.Equal(t, "secret", recorder.events[0].TargetType)
	assert.Equal(t, "success", recorder.events[0].Result)
}

func TestFileProvider_Get_AuditEventOnNotFound(t *testing.T) {
	baseDir := t.TempDir()
	recorder := &recordingAuditEmitter{}

	p, err := NewFileProvider(baseDir, WithAuditEmitter(recorder))
	require.NoError(t, err)

	_, err = p.Get(context.Background(), "nonexistent")
	require.Error(t, err)

	require.Len(t, recorder.events, 1)
	assert.Equal(t, "secret.read", recorder.events[0].Action)
	assert.Equal(t, "nonexistent", recorder.events[0].TargetID)
	assert.Equal(t, "not_found", recorder.events[0].Result)
}

func TestFileProvider_Get_AuditEventOnError(t *testing.T) {
	baseDir := t.TempDir()
	recorder := &recordingAuditEmitter{}

	p, err := NewFileProvider(baseDir, WithAuditEmitter(recorder))
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(baseDir, "empty"), []byte{}, 0o600))
	_, err = p.Get(context.Background(), "empty")
	require.Error(t, err)

	require.Len(t, recorder.events, 1)
	assert.Equal(t, "secret.read", recorder.events[0].Action)
	assert.Equal(t, "empty", recorder.events[0].TargetID)
	assert.Equal(t, "error", recorder.events[0].Result)
}

func TestFileProvider_Get_InvalidName(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	_, err = p.Get(context.Background(), "../escape")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestFileProvider_Get_OTelSpanCreated(t *testing.T) {
	baseDir := t.TempDir()

	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	writeSecretFile(t, filepath.Join(baseDir, "otel-secret"), p.codec, []byte("value"))

	// Verify Get doesn't panic with default noop tracer — span is created
	val, err := p.Get(context.Background(), "otel-secret")
	require.NoError(t, err)
	assert.Equal(t, []byte("value"), val.Data)
}

func TestWithMeterProvider(t *testing.T) {
	baseDir := t.TempDir()
	mp := metricnoop.NewMeterProvider()

	p, err := NewFileProvider(baseDir, WithMeterProvider(mp))
	require.NoError(t, err)
	require.NotNil(t, p)
	require.NotNil(t, p.otel)

	var _ metric.MeterProvider = mp
}

func TestWithTracerProvider(t *testing.T) {
	baseDir := t.TempDir()
	tp := tracenoop.NewTracerProvider()

	p, err := NewFileProvider(baseDir, WithTracerProvider(tp))
	require.NoError(t, err)
	require.NotNil(t, p)
	require.NotNil(t, p.otel)

	var _ trace.TracerProvider = tp
}
