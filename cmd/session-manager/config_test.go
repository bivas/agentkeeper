package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_Defaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.False(t, cfg.Audit.LogSuccessfulValidations)
}

func TestLoadConfig_LogSuccessfulValidations(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("audit:\n  log_successful_validations: true\n"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.True(t, cfg.Audit.LogSuccessfulValidations)
}

func TestLoadConfig_TTLWithinBound(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("session:\n  ttl: 12h\n"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.NotNil(t, cfg)
}

func TestLoadConfig_TTLExceedsUpperBound(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("session:\n  ttl: 25h\n"), 0o644))

	_, err := loadConfig(cfgPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds maximum")
}

func TestLoadConfig_TTLExactly24h(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("session:\n  ttl: 24h\n"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.NotNil(t, cfg)
}
