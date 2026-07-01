// Package main is the entrypoint for the dashboard-api BFF service.
//
// Sessions slice (024-bff-sessions) routes (mounted under the foundation middleware stack):
//   - GET    /api/sessions              — grouped active sessions by client (no audit)
//   - DELETE /api/sessions/{sessionId}  — revoke one session + operator-intent audit
//
// Sessions slice config keys (viper / AGENTKEEPER_* env overrides):
//   - dashboard.sessions.default_window            — trailing list window (default 168h / 7d)
//   - dashboard.sessions.default_group_limit       — default page size for client groups (default 50)
//   - dashboard.sessions.max_group_limit           — max page size for client groups (default 200)
//   - dashboard.sessions.name_resolution_timeout   — best-effort client-admin name lookup (default 2s)
//   - upstream.session_manager.base_url            — session-manager base URL
//   - upstream.session_manager.timeout             — session-manager HTTP timeout (default 5s)
//   - upstream.client_admin.base_url               — client-admin base URL
//   - upstream.client_admin.timeout                — client-admin HTTP timeout (default 5s)
//   - audit.*                                      — durable file sink (pkg/audit.Config)
//   - auditor.base_url                             — optional central client-auditor HTTP sink
package main

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/viper"

	dashboardidentity "github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/audit"
)

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Address         string        `mapstructure:"address"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	IdleTimeout     time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

// DownstreamHeadersConfig holds outbound operator identity header names.
type DownstreamHeadersConfig struct {
	NameHeader  string `mapstructure:"name_header"`
	EmailHeader string `mapstructure:"email_header"`
}

// DevOperatorConfig holds the opt-in development-operator settings.
type DevOperatorConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	Name    string `mapstructure:"name"`
	Email   string `mapstructure:"email"`
}

// OperatorConfig holds inbound and downstream operator identity settings.
type OperatorConfig struct {
	NameHeader  string                  `mapstructure:"name_header"`
	EmailHeader string                  `mapstructure:"email_header"`
	Downstream  DownstreamHeadersConfig `mapstructure:"downstream"`
	Dev         DevOperatorConfig       `mapstructure:"dev"`
}

// ClientAdminConfig holds the client-admin upstream HTTP client settings.
type ClientAdminConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// SessionManagerConfig holds the session-manager upstream HTTP client settings.
type SessionManagerConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// UpstreamConfig holds upstream dependency settings.
type UpstreamConfig struct {
	ClientAdmin    ClientAdminConfig    `mapstructure:"client_admin"`
	SessionManager SessionManagerConfig `mapstructure:"session_manager"`
}

// SessionsConfig holds grouped-read defaults and best-effort name-resolution bounds.
type SessionsConfig struct {
	DefaultWindow         time.Duration `mapstructure:"default_window"`
	DefaultGroupLimit     int           `mapstructure:"default_group_limit"`
	MaxGroupLimit         int           `mapstructure:"max_group_limit"`
	NameResolutionTimeout time.Duration `mapstructure:"name_resolution_timeout"`
}

// DashboardConfig holds dashboard slice settings.
type DashboardConfig struct {
	Sessions SessionsConfig `mapstructure:"sessions"`
}

// LogConfig holds structured logging settings.
type LogConfig struct {
	Level    string `mapstructure:"level"`
	Encoding string `mapstructure:"encoding"`
}

// OTelConfig holds OpenTelemetry provider settings.
type OTelConfig struct {
	Enabled        bool   `mapstructure:"enabled"`
	ServiceName    string `mapstructure:"service_name"`
	MetricExporter string `mapstructure:"metric_exporter"`
	TraceExporter  string `mapstructure:"trace_exporter"`
}

// BFFConfig holds slice-specific BFF settings (active-session count windowing).
type BFFConfig struct {
	ActiveSessionCountLookback time.Duration `mapstructure:"active_session_count_lookback"`
	ActiveSessionCountWindow   time.Duration `mapstructure:"active_session_count_window"`
	ActiveSessionCountMaxPages int           `mapstructure:"active_session_count_max_pages"`
}

// AuditorConfig holds operator-intent audit WRITE-PATH sink settings.
//
// This governs the audit emitter that records operator actions (e.g.
// session revocations) originating inside this BFF. When BaseURL is empty
// the service uses the durable file sink only (FR-061 preserved). When
// non-empty a MultiAuditor[file, http] is wired so events also reach the
// central client-auditor service. MaxAttempts controls retry behaviour on
// the HTTP sink; it is meaningful and required here.
//
// Default: base_url="" (file-only, opt-in HTTP). Config key: auditor.*
// Per audit-http-sink.md §5 (010-kind-up-dev).
type AuditorConfig struct {
	BaseURL     string        `mapstructure:"base_url"`
	Timeout     time.Duration `mapstructure:"timeout"`      // default 5s
	MaxAttempts int           `mapstructure:"max_attempts"` // default 4
}

// DownstreamAuditorConfig holds audit READ-PATH query/export client settings.
//
// This governs the HTTP client used to forward audit-trail queries and
// streaming exports to the downstream client-auditor service (025-bff-audit).
// Unlike the write-path AuditorConfig, this client is always-on (it hits a
// real service URL, not an opt-in sink), and there is no retry concept — a
// failed query is simply returned as an error to the caller. MaxAttempts is
// therefore absent from this type.
//
// Default: base_url="http://client-auditor:8088" (always-on downstream).
// Config key: downstreams.auditor.*
type DownstreamAuditorConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"` // default 10s
}

// DownstreamsConfig holds downstream service dependency settings.
type DownstreamsConfig struct {
	Auditor DownstreamAuditorConfig `mapstructure:"auditor"`
}

// AppConfig is the top-level configuration loaded from YAML + env overrides.
type AppConfig struct {
	Server      ServerConfig      `mapstructure:"server"`
	Operator    OperatorConfig    `mapstructure:"operator"`
	Upstream    UpstreamConfig    `mapstructure:"upstream"`
	BFF         BFFConfig         `mapstructure:"bff"`
	Dashboard   DashboardConfig   `mapstructure:"dashboard"`
	Downstreams DownstreamsConfig `mapstructure:"downstreams"`
	Audit       audit.Config      `mapstructure:"audit"`
	Auditor     AuditorConfig     `mapstructure:"auditor"`
	Log         LogConfig         `mapstructure:"log"`
	OTel        OTelConfig        `mapstructure:"otel"`
}

// Validate checks fail-fast startup constraints from contracts/config.md.
func (c *AppConfig) Validate() error {
	if err := dashboardidentity.ValidateDevConfig(dashboardidentity.DevConfig{
		Enabled: c.Operator.Dev.Enabled,
		Name:    c.Operator.Dev.Name,
		Email:   c.Operator.Dev.Email,
	}); err != nil {
		return err
	}

	baseURL := strings.TrimSpace(c.Upstream.ClientAdmin.BaseURL)
	if baseURL == "" {
		return fmt.Errorf("upstream.client_admin.base_url is required")
	}
	if _, err := url.ParseRequestURI(baseURL); err != nil {
		return fmt.Errorf("upstream.client_admin.base_url is required")
	}

	timeout := c.Upstream.ClientAdmin.Timeout
	if timeout < time.Second || timeout > 30*time.Second {
		return fmt.Errorf("upstream.client_admin.timeout out of range")
	}

	smBaseURL := strings.TrimSpace(c.Upstream.SessionManager.BaseURL)
	if smBaseURL == "" {
		return fmt.Errorf("upstream.session_manager.base_url is required")
	}
	if _, err := url.ParseRequestURI(smBaseURL); err != nil {
		return fmt.Errorf("upstream.session_manager.base_url is required")
	}

	smTimeout := c.Upstream.SessionManager.Timeout
	if smTimeout < time.Second || smTimeout > 30*time.Second {
		return fmt.Errorf("upstream.session_manager.timeout out of range")
	}

	const maxSessionListWindow = 7 * 24 * time.Hour
	if c.Dashboard.Sessions.DefaultWindow != maxSessionListWindow {
		return fmt.Errorf("dashboard.sessions.default_window must be 168h (7d)")
	}

	if c.Dashboard.Sessions.DefaultGroupLimit < 1 || c.Dashboard.Sessions.DefaultGroupLimit > c.Dashboard.Sessions.MaxGroupLimit {
		return fmt.Errorf("dashboard.sessions.default_group_limit out of range")
	}

	if c.Dashboard.Sessions.MaxGroupLimit < 1 || c.Dashboard.Sessions.MaxGroupLimit > 200 {
		return fmt.Errorf("dashboard.sessions.max_group_limit out of range")
	}

	nameTimeout := c.Dashboard.Sessions.NameResolutionTimeout
	if nameTimeout < time.Second || nameTimeout > 30*time.Second {
		return fmt.Errorf("dashboard.sessions.name_resolution_timeout out of range")
	}

	return nil
}

// loadConfig reads configuration from the given YAML file path and overlays
// environment variable overrides (prefix AGENTKEEPER_, nested with _).
func loadConfig(configPath string) (*AppConfig, error) {
	v := viper.New()

	setDefaults(v)

	v.SetConfigType("yaml")
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("dashboard-api-config")
		v.AddConfigPath("/etc/agentkeeper")
		v.AddConfigPath("deploy")
	}

	v.SetEnvPrefix("AGENTKEEPER")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("reading config: %w", err)
		}
	}

	var cfg AppConfig
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshalling config: %w", err)
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.address", ":8084")
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "120s")
	v.SetDefault("server.shutdown_timeout", "30s")

	v.SetDefault("operator.name_header", "X-Agentkeeper-Operator-Name")
	v.SetDefault("operator.email_header", "X-Agentkeeper-Operator-Email")
	v.SetDefault("operator.downstream.name_header", "X-Agentkeeper-Operator-Name")
	v.SetDefault("operator.downstream.email_header", "X-Agentkeeper-Operator-Email")
	v.SetDefault("operator.dev.enabled", false)
	v.SetDefault("operator.dev.name", "")
	v.SetDefault("operator.dev.email", "")

	v.SetDefault("upstream.client_admin.base_url", "http://client-admin:8081")
	v.SetDefault("upstream.client_admin.timeout", "5s")

	v.SetDefault("upstream.session_manager.base_url", "http://session-manager:8083")
	v.SetDefault("upstream.session_manager.timeout", "5s")

	v.SetDefault("bff.active_session_count_lookback", "720h")
	v.SetDefault("bff.active_session_count_window", "168h")
	v.SetDefault("bff.active_session_count_max_pages", 20)

	v.SetDefault("dashboard.sessions.default_window", "168h")
	v.SetDefault("dashboard.sessions.default_group_limit", 50)
	v.SetDefault("dashboard.sessions.max_group_limit", 200)
	v.SetDefault("dashboard.sessions.name_resolution_timeout", "2s")

	v.SetDefault("downstreams.auditor.base_url", "http://client-auditor:8088")
	v.SetDefault("downstreams.auditor.timeout", "10s")

	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.batch_fsync_interval", "0s")
	v.SetDefault("audit.drain_timeout", "30s")

	// auditor.* — central client-auditor HTTP sink (010-kind-up-dev /
	// audit-http-sink.md §5). Empty BaseURL preserves file-only behaviour;
	// non-empty wires MultiAuditor[file, http] in main.go's newAuditor.
	v.SetDefault("auditor.base_url", "")
	v.SetDefault("auditor.timeout", "5s")
	v.SetDefault("auditor.max_attempts", 4)

	v.SetDefault("log.level", "info")
	v.SetDefault("log.encoding", "json")

	v.SetDefault("otel.enabled", true)
	v.SetDefault("otel.service_name", "dashboard-api")
	v.SetDefault("otel.metric_exporter", "stdout")
	v.SetDefault("otel.trace_exporter", "stdout")
}
