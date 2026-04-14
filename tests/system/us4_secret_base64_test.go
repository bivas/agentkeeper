//go:build system

package system

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/pkg/secret"
)

func TestUS4_PutBase64ThenDecodeRawFile(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	plaintext := []byte("dev-mode-secret-value-12345")
	err := provider.Put(context.Background(), "base64-decode-test", plaintext)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(env.baseDir, "base64-decode-test"))
	require.NoError(t, err)
	require.NotEmpty(t, raw)

	assert.Equal(t, formatVersionBase64, raw[0],
		"file must have 0x02 version byte prefix for base64 mode")

	payload := raw[1:]
	decoded, err := base64.StdEncoding.DecodeString(string(payload))
	require.NoError(t, err, "payload after version byte must be valid standard base64")
	assert.Equal(t, plaintext, decoded,
		"base64-decoded payload must match original plaintext")
}

func TestUS4_GetReturnsOriginalValue(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	plaintext := []byte("round-trip-base64-secret")
	err := provider.Put(context.Background(), "base64-roundtrip", plaintext)
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "base64-roundtrip")
	require.NoError(t, err)
	assert.Equal(t, plaintext, val.Data)
}

func TestUS4_StartupWarningLogged(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)

	baseDir := t.TempDir()
	_, err := secret.NewFileProvider(baseDir, secret.WithLogger(logger))
	require.NoError(t, err)

	entries := logs.FilterMessage("secret.provider.init.no_encrypt")
	require.Equal(t, 1, entries.Len(),
		"expected exactly one startup warning about missing encryption key")

	entry := entries.All()[0]
	assert.Equal(t, zapcore.WarnLevel, entry.Level)
}

func TestUS4_FileHasBase64VersionByte(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	err := provider.Put(context.Background(), "version-byte-check", []byte("check-me"))
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(env.baseDir, "version-byte-check"))
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	assert.Equal(t, byte(0x02), raw[0],
		"base64 mode files must have 0x02 version byte prefix")
}

func TestUS4_BinaryDataRoundTrip(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	binaryData := []byte{0x00, 0xFF, 0xFE, 0xAB, 0x01, 0x02, 0x80, 0x7F}
	err := provider.Put(context.Background(), "binary-base64", binaryData)
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "binary-base64")
	require.NoError(t, err)
	assert.Equal(t, binaryData, val.Data,
		"binary data must survive base64 encode/decode round-trip")

	raw, err := os.ReadFile(filepath.Join(env.baseDir, "binary-base64"))
	require.NoError(t, err)
	decoded, err := base64.StdEncoding.DecodeString(string(raw[1:]))
	require.NoError(t, err)
	assert.Equal(t, binaryData, decoded)
}

func TestUS4_AuditEventsInBase64Mode(t *testing.T) {
	env := newSecretTestEnv(t)
	recorder := &recordingEmitter{}
	provider := env.newBase64Provider(t, secret.WithAuditEmitter(recorder))

	err := provider.Put(context.Background(), "audit-base64", []byte("audit-value"))
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "audit-base64")
	require.NoError(t, err)
	assert.Equal(t, []byte("audit-value"), val.Data)

	require.GreaterOrEqual(t, len(recorder.events), 2,
		"expected at least write and read audit events")

	var writeEvt, readEvt *secret.AuditEvent
	for i := range recorder.events {
		switch recorder.events[i].Action {
		case "secret.write":
			writeEvt = &recorder.events[i]
		case "secret.read":
			readEvt = &recorder.events[i]
		}
	}

	require.NotNil(t, writeEvt, "expected secret.write audit event")
	assert.Equal(t, "audit-base64", writeEvt.TargetID)
	assert.Equal(t, "success", writeEvt.Result)

	require.NotNil(t, readEvt, "expected secret.read audit event")
	assert.Equal(t, "audit-base64", readEvt.TargetID)
	assert.Equal(t, "success", readEvt.Result)
}
