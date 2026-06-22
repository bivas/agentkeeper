// Package main is the entrypoint for the client-admin service.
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
	MinConns        int32         `mapstructure:"min_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	MigrateOnStart  bool          `mapstructure:"migrate_on_start"`
}

// CacheConfig holds authorization cache settings.
type CacheConfig struct {
	AuthorizationTTL time.Duration `mapstructure:"authorization_ttl"`
	MaxSize          int           `mapstructure:"max_size"`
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

// AuditorConfig holds optional central-auditor HTTP-sink settings. When
// BaseURL is empty the service keeps the file-only audit path (FR-061
// preserved). Per audit-http-sink.md §5 (010-kind-up-dev).
type AuditorConfig struct {
	BaseURL     string        `mapstructure:"base_url"`
	Timeout     time.Duration `mapstructure:"timeout"`      // default 5s
	MaxAttempts int           `mapstructure:"max_attempts"` // default 4
}

// OperatorConfig holds configurable operator identity header names.
type OperatorConfig struct {
	NameHeader  string `mapstructure:"name_header"`
	EmailHeader string `mapstructure:"email_header"`
}

// AppConfig is the top-level configuration loaded from YAML + env overrides.
type AppConfig struct {
	Database DatabaseConfig `mapstructure:"database"`
	Cache    CacheConfig    `mapstructure:"cache"`
	Audit    audit.Config   `mapstructure:"audit"`
	Auditor  AuditorConfig  `mapstructure:"auditor"`
	Operator OperatorConfig `mapstructure:"operator"`
	Server   ServerConfig   `mapstructure:"server"`
	Log      LogConfig      `mapstructure:"log"`
	OTel     OTelConfig     `mapstructure:"otel"`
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
		v.SetConfigName("client-admin-config")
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
	v.SetDefault("database.url", "postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper?sslmode=disable")
	v.SetDefault("database.max_open_conns", 10)
	v.SetDefault("database.min_conns", 5)
	v.SetDefault("database.conn_max_lifetime", "5m")
	v.SetDefault("database.migrate_on_start", true)

	v.SetDefault("cache.authorization_ttl", "30s")
	v.SetDefault("cache.max_size", 10000)

	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.batch_fsync_interval", "0s")
	v.SetDefault("audit.drain_timeout", "30s")

	// auditor.* — central client-auditor HTTP sink (010-kind-up-dev /
	// FR-060 / audit-http-sink.md §5). Empty BaseURL preserves the
	// pre-feature file-only behaviour (FR-061); non-empty wires the
	// MultiAuditor[file, http] composition in main.go's newAuditor.
	v.SetDefault("auditor.base_url", "")
	v.SetDefault("auditor.timeout", "5s")
	v.SetDefault("auditor.max_attempts", 4)

	v.SetDefault("operator.name_header", "X-Agentkeeper-Operator-Name")
	v.SetDefault("operator.email_header", "X-Agentkeeper-Operator-Email")

	v.SetDefault("server.address", ":8081")
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "120s")
	v.SetDefault("server.shutdown_timeout", "30s")

	v.SetDefault("log.level", "info")
	v.SetDefault("log.encoding", "json")

	v.SetDefault("otel.enabled", true)
	v.SetDefault("otel.service_name", "client-admin")
	v.SetDefault("otel.metric_exporter", "stdout")
	v.SetDefault("otel.trace_exporter", "stdout")
}
