package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// T015: unit tests covering flag parsing, env-var override, and every
// config validation error code from contracts/seeder-cli.md.

func writeSeedsFile(t *testing.T) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "seeds-*.yaml")
	require.NoError(t, err)
	_, err = f.WriteString("seeds:\n  - path: demo/example\n    value: \"hello\"\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	return f.Name()
}

func writeKeyFile(t *testing.T) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "encryption-*.key")
	require.NoError(t, err)
	_, err = f.Write(make([]byte, 32))
	require.NoError(t, err)
	require.NoError(t, f.Close())
	return f.Name()
}

func TestValidateConfig_Valid(t *testing.T) {
	dir := t.TempDir()
	keyFile := writeKeyFile(t)
	seedsFile := writeSeedsFile(t)

	cfg := &SeederConfig{
		BaseDir:           dir,
		EncryptionKeyFile: keyFile,
		SeedsFile:         seedsFile,
		LogLevel:          "info",
		LogEncoding:       "json",
	}
	err := validateConfig(cfg)
	require.NoError(t, err)
}

func TestValidateConfig_BaseDirInvalid_Missing(t *testing.T) {
	keyFile := writeKeyFile(t)
	seedsFile := writeSeedsFile(t)

	cfg := &SeederConfig{
		BaseDir:           "/nonexistent/path/that/does/not/exist",
		EncryptionKeyFile: keyFile,
		SeedsFile:         seedsFile,
		LogLevel:          "info",
		LogEncoding:       "json",
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BASE_DIR_INVALID")
}

func TestValidateConfig_BaseDirInvalid_NotDir(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "not-a-dir-*")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	keyFile := writeKeyFile(t)
	seedsFile := writeSeedsFile(t)

	cfg := &SeederConfig{
		BaseDir:           f.Name(),
		EncryptionKeyFile: keyFile,
		SeedsFile:         seedsFile,
		LogLevel:          "info",
		LogEncoding:       "json",
	}
	err = validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BASE_DIR_INVALID")
}

func TestValidateConfig_KeyFileInvalid_Missing(t *testing.T) {
	dir := t.TempDir()
	seedsFile := writeSeedsFile(t)

	cfg := &SeederConfig{
		BaseDir:           dir,
		EncryptionKeyFile: filepath.Join(t.TempDir(), "nonexistent.key"),
		SeedsFile:         seedsFile,
		LogLevel:          "info",
		LogEncoding:       "json",
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "KEY_FILE_INVALID")
}

func TestValidateConfig_KeyFileInvalid_WrongSize(t *testing.T) {
	dir := t.TempDir()
	seedsFile := writeSeedsFile(t)

	// key file with 16 bytes (not 32)
	f, err := os.CreateTemp(t.TempDir(), "key-*.key")
	require.NoError(t, err)
	_, err = f.Write(make([]byte, 16))
	require.NoError(t, err)
	require.NoError(t, f.Close())

	cfg := &SeederConfig{
		BaseDir:           dir,
		EncryptionKeyFile: f.Name(),
		SeedsFile:         seedsFile,
		LogLevel:          "info",
		LogEncoding:       "json",
	}
	err = validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "KEY_FILE_INVALID")
}

func TestValidateConfig_SeedsFileMissing(t *testing.T) {
	dir := t.TempDir()
	keyFile := writeKeyFile(t)

	cfg := &SeederConfig{
		BaseDir:           dir,
		EncryptionKeyFile: keyFile,
		SeedsFile:         filepath.Join(t.TempDir(), "nonexistent.yaml"),
		LogLevel:          "info",
		LogEncoding:       "json",
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SEEDS_FILE_MISSING")
}

func TestValidateConfig_InvalidLogLevel(t *testing.T) {
	dir := t.TempDir()
	keyFile := writeKeyFile(t)
	seedsFile := writeSeedsFile(t)

	cfg := &SeederConfig{
		BaseDir:           dir,
		EncryptionKeyFile: keyFile,
		SeedsFile:         seedsFile,
		LogLevel:          "verbose",
		LogEncoding:       "json",
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "INVALID_LOG_LEVEL")
}

func TestValidateConfig_InvalidLogEncoding(t *testing.T) {
	dir := t.TempDir()
	keyFile := writeKeyFile(t)
	seedsFile := writeSeedsFile(t)

	cfg := &SeederConfig{
		BaseDir:           dir,
		EncryptionKeyFile: keyFile,
		SeedsFile:         seedsFile,
		LogLevel:          "info",
		LogEncoding:       "text",
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "INVALID_LOG_ENCODING")
}

func TestLoadConfig_Defaults(t *testing.T) {
	cfg := loadConfig()
	assert.Equal(t, "/etc/agentkeeper/seeds/seeds.yaml", cfg.SeedsFile)
	assert.Equal(t, "info", cfg.LogLevel)
	assert.Equal(t, "json", cfg.LogEncoding)
}

func TestLoadConfig_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	keyFile := writeKeyFile(t)
	seedsFile := writeSeedsFile(t)

	t.Setenv("AGENTKEEPER_SEEDER_BASE_DIR", dir)
	t.Setenv("AGENTKEEPER_SEEDER_ENCRYPTION_KEY_FILE", keyFile)
	t.Setenv("AGENTKEEPER_SEEDER_SEEDS_FILE", seedsFile)
	t.Setenv("AGENTKEEPER_SEEDER_LOG_LEVEL", "debug")
	t.Setenv("AGENTKEEPER_SEEDER_LOG_ENCODING", "console")

	cfg := loadConfig()
	assert.Equal(t, dir, cfg.BaseDir)
	assert.Equal(t, keyFile, cfg.EncryptionKeyFile)
	assert.Equal(t, seedsFile, cfg.SeedsFile)
	assert.Equal(t, "debug", cfg.LogLevel)
	assert.Equal(t, "console", cfg.LogEncoding)
}
