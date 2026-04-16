// Package main implements the secret-broker service entry point.
package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/spf13/viper"
)

// SessionManagerConfig holds settings for the session-manager HTTP client.
type SessionManagerConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// ClientAdminConfig holds settings for the client-admin HTTP client.
type ClientAdminConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// ProviderConfig holds secret provider settings.
type ProviderConfig struct {
	Type              string         `mapstructure:"type"`
	BaseDir           string         `mapstructure:"base_dir"`
	EncryptionKeyFile string         `mapstructure:"encryption_key_file"`
	OpenBao           openbao.Config `mapstructure:"openbao"`
}

// AuditConfig wraps the shared audit.Config.
type AuditConfig struct {
	audit.Config `mapstructure:",squash"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Address         string        `mapstructure:"address"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	IdleTimeout     time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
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

// IdentityConfig holds caller identity settings for MCP mode.
type IdentityConfig struct {
	RevalidationInterval time.Duration `mapstructure:"revalidation_interval"`
	SessionTTL           time.Duration `mapstructure:"session_ttl"`
	RotationThreshold    float64       `mapstructure:"session_rotation_threshold"`
	CredentialSecret     string        `mapstructure:"credential_secret"`
}

// AppConfig is the top-level configuration loaded from YAML + env overrides.
type AppConfig struct {
	SessionManager SessionManagerConfig `mapstructure:"session_manager"`
	ClientAdmin    ClientAdminConfig    `mapstructure:"client_admin"`
	Provider       ProviderConfig       `mapstructure:"provider"`
	Audit          AuditConfig          `mapstructure:"audit"`
	Server         ServerConfig         `mapstructure:"server"`
	Log            LogConfig            `mapstructure:"log"`
	OTel           OTelConfig           `mapstructure:"otel"`
	Identity       IdentityConfig       `mapstructure:"identity"`
}

func loadConfig(configPath string) (*AppConfig, error) {
	v := viper.New()
	setDefaults(v)

	v.SetConfigType("yaml")
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.AddConfigPath(".")
		v.AddConfigPath("/etc/agentkeeper")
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
	v.SetDefault("session_manager.base_url", "http://localhost:8083")
	v.SetDefault("session_manager.timeout", "5s")

	v.SetDefault("client_admin.base_url", "http://localhost:8081")
	v.SetDefault("client_admin.timeout", "5s")

	v.SetDefault("provider.type", "file")
	v.SetDefault("provider.base_dir", "/var/lib/agentkeeper/secrets")
	v.SetDefault("provider.encryption_key_file", "")

	v.SetDefault("provider.openbao.address", "http://127.0.0.1:8200")
	v.SetDefault("provider.openbao.kv_mount", "secret")
	v.SetDefault("provider.openbao.kv_version", 2)
	v.SetDefault("provider.openbao.path_prefix", "")
	v.SetDefault("provider.openbao.timeout", "10s")
	v.SetDefault("provider.openbao.auth.method", "")
	v.SetDefault("provider.openbao.auth.mount_path", "")
	v.SetDefault("provider.openbao.auth.jwt.algorithm", "RS256")
	v.SetDefault("provider.openbao.auth.jwt.issuer", "agentkeeper-broker")
	v.SetDefault("provider.openbao.auth.jwt.subject", "secret-broker")
	v.SetDefault("provider.openbao.auth.jwt.audience", "openbao")
	v.SetDefault("provider.openbao.auth.jwt.ttl", "5m")
	v.SetDefault("provider.openbao.auth.jwt.role", "broker")
	v.SetDefault("provider.openbao.tls.skip_verify", false)

	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.drain_timeout", "30s")

	v.SetDefault("server.address", ":8080")
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "120s")
	v.SetDefault("server.shutdown_timeout", "30s")

	v.SetDefault("log.level", "info")
	v.SetDefault("log.encoding", "json")

	v.SetDefault("otel.enabled", true)
	v.SetDefault("otel.service_name", "secret-broker")
	v.SetDefault("otel.metric_exporter", "stdout")
	v.SetDefault("otel.trace_exporter", "stdout")

	v.SetDefault("identity.revalidation_interval", "60s")
	v.SetDefault("identity.session_ttl", "5m")
	v.SetDefault("identity.session_rotation_threshold", 0.8)
	v.SetDefault("identity.credential_secret", "")
}
