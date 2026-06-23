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
	require.NoError(t, cfg.Validate())

	assert.Equal(t, ":8084", cfg.Server.Address)
	assert.Equal(t, 10*time.Second, cfg.Server.ReadTimeout)
	assert.Equal(t, 10*time.Second, cfg.Server.WriteTimeout)
	assert.Equal(t, 120*time.Second, cfg.Server.IdleTimeout)
	assert.Equal(t, 30*time.Second, cfg.Server.ShutdownTimeout)

	assert.Equal(t, "X-Agentkeeper-Operator-Name", cfg.Operator.NameHeader)
	assert.Equal(t, "X-Agentkeeper-Operator-Email", cfg.Operator.EmailHeader)
	assert.Equal(t, "X-Agentkeeper-Operator-Name", cfg.Operator.Downstream.NameHeader)
	assert.Equal(t, "X-Agentkeeper-Operator-Email", cfg.Operator.Downstream.EmailHeader)
	assert.False(t, cfg.Operator.Dev.Enabled)
	assert.Equal(t, "", cfg.Operator.Dev.Name)
	assert.Equal(t, "", cfg.Operator.Dev.Email)

	assert.Equal(t, "http://client-admin:8081", cfg.Upstream.ClientAdmin.BaseURL)
	assert.Equal(t, 5*time.Second, cfg.Upstream.ClientAdmin.Timeout)
	assert.Equal(t, "http://session-manager:8083", cfg.Upstream.SessionManager.BaseURL)
	assert.Equal(t, 5*time.Second, cfg.Upstream.SessionManager.Timeout)

	assert.Equal(t, 720*time.Hour, cfg.BFF.ActiveSessionCountLookback)
	assert.Equal(t, 168*time.Hour, cfg.BFF.ActiveSessionCountWindow)
	assert.Equal(t, 20, cfg.BFF.ActiveSessionCountMaxPages)

	assert.Equal(t, "http://session-manager:8083", cfg.Upstream.SessionManager.BaseURL)
	assert.Equal(t, 5*time.Second, cfg.Upstream.SessionManager.Timeout)

	assert.Equal(t, 7*24*time.Hour, cfg.Dashboard.Sessions.DefaultWindow)
	assert.Equal(t, 50, cfg.Dashboard.Sessions.DefaultGroupLimit)
	assert.Equal(t, 200, cfg.Dashboard.Sessions.MaxGroupLimit)
	assert.Equal(t, 2*time.Second, cfg.Dashboard.Sessions.NameResolutionTimeout)

	assert.Equal(t, "/var/lib/agentkeeper/audit", cfg.Audit.OutputDir)
	assert.Equal(t, int64(1<<30), cfg.Audit.MaxFileSize)
	assert.True(t, cfg.Audit.RotateDayBoundary)
	assert.True(t, cfg.Audit.FsyncPerEvent)
	assert.Equal(t, 30*time.Second, cfg.Audit.DrainTimeout)
	assert.Equal(t, "", cfg.Auditor.BaseURL)
	assert.Equal(t, 5*time.Second, cfg.Auditor.Timeout)
	assert.Equal(t, 4, cfg.Auditor.MaxAttempts)

	assert.Equal(t, "info", cfg.Log.Level)
	assert.Equal(t, "json", cfg.Log.Encoding)

	assert.True(t, cfg.OTel.Enabled)
	assert.Equal(t, "dashboard-api", cfg.OTel.ServiceName)
	assert.Equal(t, "stdout", cfg.OTel.MetricExporter)
	assert.Equal(t, "stdout", cfg.OTel.TraceExporter)

	assert.Equal(t, "http://client-auditor:8088", cfg.Downstreams.Auditor.BaseURL)
	assert.Equal(t, 10*time.Second, cfg.Downstreams.Auditor.Timeout)
}

func TestLoadConfig_EnvOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_SERVER_ADDRESS", ":9090")
	t.Setenv("AGENTKEEPER_OPERATOR_NAME_HEADER", "X-Custom-Name")
	t.Setenv("AGENTKEEPER_OPERATOR_EMAIL_HEADER", "X-Custom-Email")
	t.Setenv("AGENTKEEPER_OPERATOR_DOWNSTREAM_NAME_HEADER", "X-Downstream-Name")
	t.Setenv("AGENTKEEPER_OPERATOR_DOWNSTREAM_EMAIL_HEADER", "X-Downstream-Email")
	t.Setenv("AGENTKEEPER_OPERATOR_DEV_ENABLED", "true")
	t.Setenv("AGENTKEEPER_OPERATOR_DEV_NAME", "Dev Operator")
	t.Setenv("AGENTKEEPER_OPERATOR_DEV_EMAIL", "dev@example.com")
	t.Setenv("AGENTKEEPER_UPSTREAM_CLIENT_ADMIN_BASE_URL", "http://admin.test:8081")
	t.Setenv("AGENTKEEPER_UPSTREAM_CLIENT_ADMIN_TIMEOUT", "12s")
	t.Setenv("AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_LOOKBACK", "360h")
	t.Setenv("AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_WINDOW", "72h")
	t.Setenv("AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_MAX_PAGES", "10")
	t.Setenv("AGENTKEEPER_LOG_LEVEL", "debug")
	t.Setenv("AGENTKEEPER_LOG_ENCODING", "console")
	t.Setenv("AGENTKEEPER_OTEL_ENABLED", "false")
	t.Setenv("AGENTKEEPER_OTEL_SERVICE_NAME", "custom-dashboard")
	t.Setenv("AGENTKEEPER_OTEL_METRIC_EXPORTER", "none")
	t.Setenv("AGENTKEEPER_OTEL_TRACE_EXPORTER", "none")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())

	assert.Equal(t, ":9090", cfg.Server.Address)
	assert.Equal(t, "X-Custom-Name", cfg.Operator.NameHeader)
	assert.Equal(t, "X-Custom-Email", cfg.Operator.EmailHeader)
	assert.Equal(t, "X-Downstream-Name", cfg.Operator.Downstream.NameHeader)
	assert.Equal(t, "X-Downstream-Email", cfg.Operator.Downstream.EmailHeader)
	assert.True(t, cfg.Operator.Dev.Enabled)
	assert.Equal(t, "Dev Operator", cfg.Operator.Dev.Name)
	assert.Equal(t, "dev@example.com", cfg.Operator.Dev.Email)
	assert.Equal(t, "http://admin.test:8081", cfg.Upstream.ClientAdmin.BaseURL)
	assert.Equal(t, 12*time.Second, cfg.Upstream.ClientAdmin.Timeout)
	assert.Equal(t, 360*time.Hour, cfg.BFF.ActiveSessionCountLookback)
	assert.Equal(t, 72*time.Hour, cfg.BFF.ActiveSessionCountWindow)
	assert.Equal(t, 10, cfg.BFF.ActiveSessionCountMaxPages)
	assert.Equal(t, "debug", cfg.Log.Level)
	assert.Equal(t, "console", cfg.Log.Encoding)
	assert.False(t, cfg.OTel.Enabled)
	assert.Equal(t, "custom-dashboard", cfg.OTel.ServiceName)
	assert.Equal(t, "none", cfg.OTel.MetricExporter)
	assert.Equal(t, "none", cfg.OTel.TraceExporter)
}

func TestLoadConfig_AuditorEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_DOWNSTREAMS_AUDITOR_BASE_URL", "http://auditor.test:9090")
	t.Setenv("AGENTKEEPER_DOWNSTREAMS_AUDITOR_TIMEOUT", "15s")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())

	assert.Equal(t, "http://auditor.test:9090", cfg.Downstreams.Auditor.BaseURL)
	assert.Equal(t, 15*time.Second, cfg.Downstreams.Auditor.Timeout)
}

func validAppConfig() *AppConfig {
	return &AppConfig{
		Upstream: UpstreamConfig{
			ClientAdmin: ClientAdminConfig{
				BaseURL: "http://client-admin:8081",
				Timeout: 5 * time.Second,
			},
			SessionManager: SessionManagerConfig{
				BaseURL: "http://session-manager:8083",
				Timeout: 5 * time.Second,
			},
		},
		Dashboard: DashboardConfig{
			Sessions: SessionsConfig{
				DefaultWindow:         7 * 24 * time.Hour,
				DefaultGroupLimit:     50,
				MaxGroupLimit:         200,
				NameResolutionTimeout: 2 * time.Second,
			},
		},
	}
}

func TestValidate_DevEnabledBlankName(t *testing.T) {
	cfg := validAppConfig()
	cfg.Operator = OperatorConfig{
		Dev: DevOperatorConfig{Enabled: true, Name: "   "},
	}

	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dev operator enabled but operator.dev.name is blank")
}

func TestValidate_BaseURLRequired(t *testing.T) {
	cfg := &AppConfig{
		Upstream: UpstreamConfig{
			ClientAdmin: ClientAdminConfig{Timeout: 5 * time.Second},
		},
	}

	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "upstream.client_admin.base_url is required")
}

func TestValidate_BaseURLNotParseable(t *testing.T) {
	cfg := &AppConfig{
		Upstream: UpstreamConfig{
			ClientAdmin: ClientAdminConfig{
				BaseURL: "://bad-url",
				Timeout: 5 * time.Second,
			},
		},
	}

	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "upstream.client_admin.base_url is required")
}

func TestValidate_TimeoutOutOfRange(t *testing.T) {
	cases := []struct {
		name    string
		timeout time.Duration
	}{
		{name: "too_short", timeout: 500 * time.Millisecond},
		{name: "too_long", timeout: 31 * time.Second},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validAppConfig()
			cfg.Upstream.ClientAdmin.Timeout = tc.timeout

			err := cfg.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "upstream.client_admin.timeout out of range")
		})
	}
}

func TestValidate_TimeoutBounds(t *testing.T) {
	for _, timeout := range []time.Duration{time.Second, 30 * time.Second} {
		cfg := validAppConfig()
		cfg.Upstream.ClientAdmin.Timeout = timeout
		cfg.Upstream.SessionManager.Timeout = timeout
		require.NoError(t, cfg.Validate())
	}
}
