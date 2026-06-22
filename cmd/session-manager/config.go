// Package main is the entrypoint for the session-manager service.
package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/spf13/viper"
)

// DatabaseConfig holds PostgreSQL connection pool settings.
type DatabaseConfig struct {
	URL             string        `mapstructure:"url"`
	MaxOpenConns    int32         `mapstructure:"max_open_conns"`
	MaxIdleConns    int32         `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	MigrateOnStart  bool          `mapstructure:"migrate_on_start"`
}

// SessionConfig holds session lifecycle settings.
type SessionConfig struct {
	TTL           time.Duration `mapstructure:"ttl"`
	SweepInterval time.Duration `mapstructure:"sweep_interval"`
}

// CacheConfig holds optional validation cache settings.
type CacheConfig struct {
	Enabled bool          `mapstructure:"enabled"`
	TTL     time.Duration `mapstructure:"ttl"`
}

// ClientRegistryConfig holds settings for the client-admin HTTP client.
type ClientRegistryConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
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

// AuditConfig extends the shared audit.Config with session-manager-specific options.
type AuditConfig struct {
	audit.Config             `mapstructure:",squash"`
	LogSuccessfulValidations bool `mapstructure:"log_successful_validations"`
}

// AuditorConfig holds optional central-auditor HTTP-sink settings. When
// BaseURL is empty the service keeps the file-only audit path (FR-061
// preserved). Per audit-http-sink.md §5 (010-kind-up-dev).
type AuditorConfig struct {
	BaseURL     string        `mapstructure:"base_url"`
	Timeout     time.Duration `mapstructure:"timeout"`      // default 5s
	MaxAttempts int           `mapstructure:"max_attempts"` // default 4
}

// APIKeysConfig holds API key management settings.
type APIKeysConfig struct {
	MaxPerClient int `mapstructure:"max_per_client"`
}

// OperatorConfig holds configurable operator identity header names.
type OperatorConfig struct {
	NameHeader  string `mapstructure:"name_header"`
	EmailHeader string `mapstructure:"email_header"`
}

// AppConfig is the top-level configuration loaded from YAML + env overrides.
type AppConfig struct {
	Database       DatabaseConfig       `mapstructure:"database"`
	Session        SessionConfig        `mapstructure:"session"`
	Cache          CacheConfig          `mapstructure:"cache"`
	ClientRegistry ClientRegistryConfig `mapstructure:"client_registry"`
	Audit          AuditConfig          `mapstructure:"audit"`
	Auditor        AuditorConfig        `mapstructure:"auditor"`
	Operator       OperatorConfig       `mapstructure:"operator"`
	APIKeys        APIKeysConfig        `mapstructure:"api_keys"`
	Server         ServerConfig         `mapstructure:"server"`
	Log            LogConfig            `mapstructure:"log"`
	OTel           OTelConfig           `mapstructure:"otel"`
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

	if cfg.Session.TTL <= 0 {
		return nil, fmt.Errorf("session.ttl must be positive, got %v", cfg.Session.TTL)
	}
	if cfg.Session.TTL > 24*time.Hour {
		return nil, fmt.Errorf("session.ttl %v exceeds maximum allowed value of 24h", cfg.Session.TTL)
	}
	if cfg.Session.SweepInterval <= 0 {
		return nil, fmt.Errorf("session.sweep_interval must be positive, got %v", cfg.Session.SweepInterval)
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("database.url", "postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper?sslmode=disable")
	v.SetDefault("database.max_open_conns", 10)
	v.SetDefault("database.max_idle_conns", 5)
	v.SetDefault("database.conn_max_lifetime", "5m")
	v.SetDefault("database.migrate_on_start", true)

	v.SetDefault("session.ttl", "1h")
	v.SetDefault("session.sweep_interval", "5m")

	v.SetDefault("cache.enabled", false)
	v.SetDefault("cache.ttl", "30s")

	v.SetDefault("client_registry.base_url", "http://localhost:8081")
	v.SetDefault("client_registry.timeout", "5s")

	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.batch_fsync_interval", "0s")
	v.SetDefault("audit.drain_timeout", "30s")
	v.SetDefault("audit.log_successful_validations", false)

	// auditor.* — central client-auditor HTTP sink (010-kind-up-dev /
	// FR-060 / audit-http-sink.md §5). Empty BaseURL preserves the
	// pre-feature file-only behaviour (FR-061); non-empty wires the
	// MultiAuditor[file, http] composition in main.go's newAuditor.
	v.SetDefault("auditor.base_url", "")
	v.SetDefault("auditor.timeout", "5s")
	v.SetDefault("auditor.max_attempts", 4)

	v.SetDefault("operator.name_header", "X-Agentkeeper-Operator-Name")
	v.SetDefault("operator.email_header", "X-Agentkeeper-Operator-Email")

	v.SetDefault("server.address", ":8082")
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "120s")
	v.SetDefault("server.shutdown_timeout", "30s")

	v.SetDefault("log.level", "info")
	v.SetDefault("log.encoding", "json")

	v.SetDefault("api_keys.max_per_client", 5)

	v.SetDefault("otel.enabled", true)
	v.SetDefault("otel.service_name", "session-manager")
	v.SetDefault("otel.metric_exporter", "stdout")
	v.SetDefault("otel.trace_exporter", "stdout")
}
