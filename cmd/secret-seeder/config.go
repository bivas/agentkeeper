// Package main implements the secret-seeder CLI binary.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// SeederConfig holds the runtime configuration for the secret-seeder binary.
type SeederConfig struct {
	BaseDir           string `mapstructure:"base_dir"`
	EncryptionKeyFile string `mapstructure:"encryption_key_file"`
	SeedsFile         string `mapstructure:"seeds_file"`
	LogLevel          string `mapstructure:"log_level"`
	LogEncoding       string `mapstructure:"log_encoding"`
}

// loadConfig reads SeederConfig from environment variables using the
// AGENTKEEPER_SEEDER_ prefix. Flag values are bound separately in the
// cobra command and passed to viper via pflags.
func loadConfig() *SeederConfig {
	v := viper.New()
	v.SetEnvPrefix("AGENTKEEPER_SEEDER")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()

	v.SetDefault("seeds_file", "/etc/agentkeeper/seeds/seeds.yaml")
	v.SetDefault("log_level", "info")
	v.SetDefault("log_encoding", "json")

	cfg := &SeederConfig{
		BaseDir:           v.GetString("base_dir"),
		EncryptionKeyFile: v.GetString("encryption_key_file"),
		SeedsFile:         v.GetString("seeds_file"),
		LogLevel:          v.GetString("log_level"),
		LogEncoding:       v.GetString("log_encoding"),
	}

	return cfg
}

// validateConfig checks that all required fields are valid and returns
// error messages using the documented error codes (seeder-cli.md).
func validateConfig(cfg *SeederConfig) error {
	if err := validateBaseDir(cfg.BaseDir); err != nil {
		return err
	}
	if err := validateKeyFile(cfg.EncryptionKeyFile); err != nil {
		return err
	}
	if err := validateSeedsFile(cfg.SeedsFile); err != nil {
		return err
	}
	if err := validateLogLevel(cfg.LogLevel); err != nil {
		return err
	}
	if err := validateLogEncoding(cfg.LogEncoding); err != nil {
		return err
	}
	return nil
}

func validateBaseDir(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("BASE_DIR_INVALID: cannot stat base dir %q: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("BASE_DIR_INVALID: %q is not a directory", path)
	}
	return nil
}

func validateKeyFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("KEY_FILE_INVALID: cannot stat encryption key file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("KEY_FILE_INVALID: %q is not a regular file", path)
	}
	if info.Size() != 32 {
		return fmt.Errorf("KEY_FILE_INVALID: encryption key file %q must be exactly 32 bytes, got %d", path, info.Size())
	}
	return nil
}

func validateSeedsFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("SEEDS_FILE_MISSING: cannot stat seeds file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("SEEDS_FILE_MISSING: %q is not a regular file", path)
	}
	return nil
}

func validateLogLevel(level string) error {
	switch level {
	case "debug", "info", "warn", "error":
		return nil
	}
	return fmt.Errorf("INVALID_LOG_LEVEL: %q is not valid; must be one of debug, info, warn, error", level)
}

func validateLogEncoding(encoding string) error {
	switch encoding {
	case "json", "console":
		return nil
	}
	return fmt.Errorf("INVALID_LOG_ENCODING: %q is not valid; must be one of json, console", encoding)
}
