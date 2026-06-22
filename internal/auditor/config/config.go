// Package config loads and validates client-auditor application settings.
package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/spf13/viper"
)

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Address         string        `mapstructure:"address"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	IdleTimeout     time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
	MaxBatchSize    int           `mapstructure:"max_batch_size"`
}

// LogConfig holds structured logging settings.
type LogConfig struct {
	Level            string   `mapstructure:"level"`
	Encoding         string   `mapstructure:"encoding"`
	OutputPaths      []string `mapstructure:"output_paths"`
	ErrorOutputPaths []string `mapstructure:"error_output_paths"`
}

// QueryConfig holds shared audit query settings (export and future query endpoint).
type QueryConfig struct {
	MaxWindow time.Duration `mapstructure:"max_window"`
}

// AppConfig is the top-level configuration loaded from YAML + env overrides.
type AppConfig struct {
	Audit     audit.Config          `mapstructure:"audit"`
	Retention audit.RetentionConfig `mapstructure:"retention"`
	Server    ServerConfig          `mapstructure:"server"`
	Log       LogConfig             `mapstructure:"log"`
	Query     QueryConfig           `mapstructure:"query"`
}

// Load reads configuration from the given YAML file path and overlays
// environment variable overrides (prefix AGENTKEEPER_, nested with _).
// An empty configPath uses viper's default search.
func Load(configPath string) (*AppConfig, error) {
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
	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.batch_fsync_interval", "0s")
	v.SetDefault("audit.drain_timeout", "30s")

	v.SetDefault("retention.enabled", true)
	v.SetDefault("retention.max_age", "2160h")
	v.SetDefault("retention.max_total_size", 10<<30)
	v.SetDefault("retention.interval", "24h")

	v.SetDefault("server.address", ":8088")
	v.SetDefault("server.read_timeout", "10s")
	v.SetDefault("server.write_timeout", "10s")
	v.SetDefault("server.idle_timeout", "120s")
	v.SetDefault("server.shutdown_timeout", "30s")
	v.SetDefault("server.max_batch_size", 1000)

	v.SetDefault("log.level", "info")
	v.SetDefault("log.encoding", "json")
	v.SetDefault("log.output_paths", []string{"stdout"})
	v.SetDefault("log.error_output_paths", []string{"stderr"})

	v.SetDefault("query.max_window", "168h")
}
