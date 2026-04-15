package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_CredentialSecretFromEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET", "test-secret-value")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, "test-secret-value", cfg.Identity.CredentialSecret)
}

func TestLoadConfig_CredentialSecretFromYAML(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("identity:\n  credential_secret: yaml-secret\n"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, "yaml-secret", cfg.Identity.CredentialSecret)
}

func TestLoadConfig_CredentialSecretDefaultEmpty(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.Empty(t, cfg.Identity.CredentialSecret)
}
