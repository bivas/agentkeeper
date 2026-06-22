package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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

// TestLoadConfig_AuditorDefaults (T054 / 010-kind-up-dev / Phase 4):
// asserts the new `auditor:` block defaults preserve file-only audit
// when no overrides exist (FR-061 / audit-http-sink.md §5).
func TestLoadConfig_AuditorDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "", cfg.Auditor.BaseURL,
		"auditor.base_url must default to empty (file-only mode preserved per FR-061)")
	assert.Equal(t, 5*time.Second, cfg.Auditor.Timeout, "auditor.timeout must default to 5s")
	assert.Equal(t, 4, cfg.Auditor.MaxAttempts, "auditor.max_attempts must default to 4")
}

// TestLoadConfig_AuditorEnvOverrides (T054 / 010-kind-up-dev / Phase 4):
// asserts the AGENTKEEPER_AUDITOR_* env vars override yaml defaults via
// the existing SetEnvKeyReplacer(".", "_") pattern.
func TestLoadConfig_AuditorEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_AUDITOR_BASE_URL", "http://auditor.test:9999")
	t.Setenv("AGENTKEEPER_AUDITOR_TIMEOUT", "12s")
	t.Setenv("AGENTKEEPER_AUDITOR_MAX_ATTEMPTS", "7")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "http://auditor.test:9999", cfg.Auditor.BaseURL)
	assert.Equal(t, 12*time.Second, cfg.Auditor.Timeout)
	assert.Equal(t, 7, cfg.Auditor.MaxAttempts)
}

// TestLoadConfig_AuditorYAMLOverrides (T054 / 010-kind-up-dev / Phase 4).
func TestLoadConfig_AuditorYAMLOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	yaml := []byte(`auditor:
  base_url: "http://yaml.example:8080"
  timeout: "9s"
  max_attempts: 2
`)
	require.NoError(t, os.WriteFile(cfgPath, yaml, 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "http://yaml.example:8080", cfg.Auditor.BaseURL)
	assert.Equal(t, 9*time.Second, cfg.Auditor.Timeout)
	assert.Equal(t, 2, cfg.Auditor.MaxAttempts)
}

func TestLoadConfig_OperatorDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "X-Agentkeeper-Operator-Name", cfg.Operator.NameHeader)
	assert.Equal(t, "X-Agentkeeper-Operator-Email", cfg.Operator.EmailHeader)
}

func TestLoadConfig_OperatorEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_OPERATOR_NAME_HEADER", "X-Custom-Operator-Name")
	t.Setenv("AGENTKEEPER_OPERATOR_EMAIL_HEADER", "X-Custom-Operator-Email")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "X-Custom-Operator-Name", cfg.Operator.NameHeader)
	assert.Equal(t, "X-Custom-Operator-Email", cfg.Operator.EmailHeader)
}
