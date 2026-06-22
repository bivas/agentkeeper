package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_DefaultValues(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("{}"), 0o644))

	cfg, err := Load(cfgFile)
	require.NoError(t, err)

	assert.Equal(t, "/var/lib/agentkeeper/audit", cfg.Audit.OutputDir)
	assert.Equal(t, int64(1<<30), cfg.Audit.MaxFileSize)
	assert.True(t, cfg.Audit.RotateDayBoundary)
	assert.True(t, cfg.Audit.FsyncPerEvent)
	assert.Equal(t, time.Duration(0), cfg.Audit.BatchFsyncInterval)
	assert.Equal(t, 30*time.Second, cfg.Audit.DrainTimeout)
	assert.Equal(t, ":8088", cfg.Server.Address)
	assert.Equal(t, 1000, cfg.Server.MaxBatchSize)
	assert.Equal(t, "info", cfg.Log.Level)
	assert.Equal(t, "json", cfg.Log.Encoding)
	assert.Equal(t, 168*time.Hour, cfg.Query.MaxWindow)
}

func TestLoad_QueryMaxWindow_YAMLOverride(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	yaml := `
query:
  max_window: 72h
`
	require.NoError(t, os.WriteFile(cfgFile, []byte(yaml), 0o644))

	cfg, err := Load(cfgFile)
	require.NoError(t, err)
	assert.Equal(t, 72*time.Hour, cfg.Query.MaxWindow)
}

func TestLoad_QueryMaxWindow_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_QUERY_MAX_WINDOW", "48h")

	cfg, err := Load(cfgFile)
	require.NoError(t, err)
	assert.Equal(t, 48*time.Hour, cfg.Query.MaxWindow)
}

func TestLoad_YAMLOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	yaml := `
audit:
  output_dir: /tmp/audit
  max_file_size: 512
  fsync_per_event: false
server:
  address: ":9090"
  max_batch_size: 500
log:
  level: debug
`
	require.NoError(t, os.WriteFile(cfgFile, []byte(yaml), 0o644))

	cfg, err := Load(cfgFile)
	require.NoError(t, err)

	assert.Equal(t, "/tmp/audit", cfg.Audit.OutputDir)
	assert.Equal(t, int64(512), cfg.Audit.MaxFileSize)
	assert.False(t, cfg.Audit.FsyncPerEvent)
	assert.Equal(t, ":9090", cfg.Server.Address)
	assert.Equal(t, 500, cfg.Server.MaxBatchSize)
	assert.Equal(t, "debug", cfg.Log.Level)
}

func TestLoad_EnvVarOverride(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_AUDIT_OUTPUT_DIR", "/env/audit")
	t.Setenv("AGENTKEEPER_SERVER_ADDRESS", ":7070")

	cfg, err := Load(cfgFile)
	require.NoError(t, err)

	assert.Equal(t, "/env/audit", cfg.Audit.OutputDir)
	assert.Equal(t, ":7070", cfg.Server.Address)
}

func TestLoad_MissingFile_ReturnsError(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	require.Error(t, err)
}

func TestLoad_EmptyPath_UsesDefaults(t *testing.T) {
	origDir, _ := os.Getwd()
	dir := t.TempDir()
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	cfg, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/agentkeeper/audit", cfg.Audit.OutputDir)
}

// T009: retention defaults load and AGENTKEEPER_RETENTION_* env overrides apply.
func TestLoad_RetentionDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("{}"), 0o644))

	cfg, err := Load(cfgFile)
	require.NoError(t, err)

	assert.True(t, cfg.Retention.Enabled)
	assert.Equal(t, 2160*time.Hour, cfg.Retention.MaxAge)
	assert.Equal(t, int64(10<<30), cfg.Retention.MaxTotalSize)
	assert.Equal(t, 24*time.Hour, cfg.Retention.Interval)
}

func TestLoad_RetentionEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_RETENTION_ENABLED", "false")
	t.Setenv("AGENTKEEPER_RETENTION_MAX_AGE", "720h")
	t.Setenv("AGENTKEEPER_RETENTION_MAX_TOTAL_SIZE", "5368709120")
	t.Setenv("AGENTKEEPER_RETENTION_INTERVAL", "12h")

	cfg, err := Load(cfgFile)
	require.NoError(t, err)

	assert.False(t, cfg.Retention.Enabled)
	assert.Equal(t, 720*time.Hour, cfg.Retention.MaxAge)
	assert.Equal(t, int64(5368709120), cfg.Retention.MaxTotalSize)
	assert.Equal(t, 12*time.Hour, cfg.Retention.Interval)
}
