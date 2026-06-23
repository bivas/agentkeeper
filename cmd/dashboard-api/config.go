// Package main is the entrypoint for the dashboard-api BFF service.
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

// AuditorConfig holds optional central-auditor HTTP-sink settings. When
// BaseURL is empty the service keeps the file-only audit path (FR-061
// preserved). Per audit-http-sink.md §5 (010-kind-up-dev).
type AuditorConfig struct {
	BaseURL     string        `mapstructure:"base_url"`
	Timeout     time.Duration `mapstructure:"timeout"`      // default 5s
	MaxAttempts int           `mapstructure:"max_attempts"` // default 4
}

// AppConfig is the top-level configuration loaded from YAML + env overrides.
type AppConfig struct {
	Server   ServerConfig   `mapstructure:"server"`
	Operator OperatorConfig `mapstructure:"operator"`
	Upstream UpstreamConfig `mapstructure:"upstream"`
	BFF      BFFConfig      `mapstructure:"bff"`
	Audit    audit.Config   `mapstructure:"audit"`
	Auditor  AuditorConfig  `mapstructure:"auditor"`
	Log      LogConfig      `mapstructure:"log"`
	OTel     OTelConfig     `mapstructure:"otel"`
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

	sessionBaseURL := strings.TrimSpace(c.Upstream.SessionManager.BaseURL)
	if sessionBaseURL == "" {
		return fmt.Errorf("upstream.session_manager.base_url is required")
	}
	if _, err := url.ParseRequestURI(sessionBaseURL); err != nil {
		return fmt.Errorf("upstream.session_manager.base_url is required")
	}

	sessionTimeout := c.Upstream.SessionManager.Timeout
	if sessionTimeout < time.Second || sessionTimeout > 30*time.Second {
		return fmt.Errorf("upstream.session_manager.timeout out of range")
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

	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.batch_fsync_interval", "0s")
	v.SetDefault("audit.drain_timeout", "30s")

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
