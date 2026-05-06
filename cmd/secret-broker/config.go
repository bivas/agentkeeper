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

// AuditorConfig holds optional central-auditor HTTP-sink settings. When
// BaseURL is empty the broker keeps the file-only audit path (FR-061
// preserved). Per audit-http-sink.md §5 (010-kind-up-dev).
type AuditorConfig struct {
	BaseURL     string        `mapstructure:"base_url"`
	Timeout     time.Duration `mapstructure:"timeout"`      // default 5s
	MaxAttempts int           `mapstructure:"max_attempts"` // default 4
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
	Auditor        AuditorConfig        `mapstructure:"auditor"`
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
	bindOpenBaoEnv(v)

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("reading config: %w", err)
		}
	}

	// FR-090: reject the 11-entry legacy flat-key deny-list on the
	// `provider.openbao.*` subtree before unmarshal. The deny-list is
	// sourced from pkg/openbao.LegacyFlatKeys so we never drift from
	// the canonical contract (broker-config.md §Removed vs. Old Schema).
	if err := openbao.CheckLegacyFlatKeys(v.AllKeys(), "provider.openbao"); err != nil {
		return nil, err
	}

	// FR-090 / M1: UnmarshalExact extends allow-list semantics from the
	// nested openbao subtree (guarded by CheckLegacyFlatKeys above) to
	// the full top-level broker config. Any unknown key — whether at the
	// root or inside any registered section — surfaces as a decoder
	// error instead of being silently discarded. Closes the "11-key
	// deny-list != allow-list" CISO finding.
	var cfg AppConfig
	if err := v.UnmarshalExact(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshalling config: %w", err)
	}

	return &cfg, nil
}

// bindOpenBaoEnv registers explicit env-var bindings for every nested
// `provider.openbao.*` key documented in
// specs/008-openbao-provider/contracts/broker-config.md §Env Var
// Bindings. AutomaticEnv alone covers keys that have a SetDefault (the
// default registers the key with Viper so `_`-normalised env lookups
// succeed), but several FR-090 keys — notably the TLS file paths, the
// top-level `namespace`, and the per-method AppRole/token credential
// file paths — either have no meaningful default or are deliberately
// unset so the operator opts in. Explicit BindEnv ensures those keys
// are still resolved from the environment in env-only deployments
// (Codex Round-1 finding — env-only AppRole/token auth otherwise
// surfaced as blank credential paths and tripped startup validation).
func bindOpenBaoEnv(v *viper.Viper) {
	keys := []string{
		"provider.openbao.namespace",
		"provider.openbao.kv.mount",
		"provider.openbao.kv.version",
		"provider.openbao.kv.path_prefix",
		"provider.openbao.auth.jwt.mount_path",
		"provider.openbao.auth.jwt.key_file",
		"provider.openbao.auth.jwt.role",
		"provider.openbao.auth.jwt.audience",
		"provider.openbao.auth.approle.role_id_file",
		"provider.openbao.auth.approle.secret_id_file",
		"provider.openbao.auth.token.token_file",
		"provider.openbao.tls.ca.file",
		"provider.openbao.tls.client.cert_file",
		"provider.openbao.tls.client.key_file",
		"provider.openbao.tls.skip_verify",
	}
	for _, k := range keys {
		// BindEnv with a single argument lets Viper compute the env-var
		// name via the configured prefix + key replacer, producing the
		// AGENTKEEPER_PROVIDER_OPENBAO_* surface documented in
		// contracts/broker-config.md.
		_ = v.BindEnv(k)
	}
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("session_manager.base_url", "http://localhost:8083")
	v.SetDefault("session_manager.timeout", "5s")

	v.SetDefault("client_admin.base_url", "http://localhost:8081")
	v.SetDefault("client_admin.timeout", "5s")

	v.SetDefault("provider.type", "file")
	v.SetDefault("provider.base_dir", "/var/lib/agentkeeper/secrets")
	v.SetDefault("provider.encryption_key_file", "")

	// FR-090 nested schema (contracts/broker-config.md §Viper Defaults).
	// The pre-closure flat keys (kv_mount, kv_version, path_prefix,
	// timeout, health_timeout, auth.mount_path, auth.jwt.signing_key_file,
	// auth.jwt.subject, tls.ca_cert_file, tls.client_cert_file,
	// tls.client_key_file) are retired and rejected at load time via
	// openbao.CheckLegacyFlatKeys.
	v.SetDefault("provider.openbao.address", "http://127.0.0.1:8200")
	v.SetDefault("provider.openbao.namespace", "")

	v.SetDefault("provider.openbao.kv.mount", "secret")
	v.SetDefault("provider.openbao.kv.version", "v2")
	v.SetDefault("provider.openbao.kv.path_prefix", "")

	v.SetDefault("provider.openbao.auth.method", "")

	v.SetDefault("provider.openbao.auth.jwt.mount_path", "jwt")
	v.SetDefault("provider.openbao.auth.approle.mount_path", "approle")

	v.SetDefault("provider.openbao.auth.jwt.algorithm", "RS256")
	v.SetDefault("provider.openbao.auth.jwt.issuer", "agentkeeper-broker")
	v.SetDefault("provider.openbao.auth.jwt.audience", "openbao")
	v.SetDefault("provider.openbao.auth.jwt.ttl", "5m")
	// R5.2 PO-fidelity fix (AGE-343, 2026-04-17): `role` is OPTIONAL,
	// defaulted here to "broker". Validate() rejects only an explicit
	// empty override.
	v.SetDefault("provider.openbao.auth.jwt.role", "broker")

	v.SetDefault("provider.openbao.tls.skip_verify", false)

	v.SetDefault("audit.output_dir", "/var/lib/agentkeeper/audit")
	v.SetDefault("audit.max_file_size", 1<<30)
	v.SetDefault("audit.rotate_day_boundary", true)
	v.SetDefault("audit.fsync_per_event", true)
	v.SetDefault("audit.drain_timeout", "30s")

	// auditor.* — central client-auditor HTTP sink (010-kind-up-dev /
	// FR-060 / audit-http-sink.md §5). Empty BaseURL preserves the
	// pre-feature file-only behaviour (FR-061); non-empty wires the
	// MultiAuditor[file, http] composition in main.go's newAuditor.
	v.SetDefault("auditor.base_url", "")
	v.SetDefault("auditor.timeout", "5s")
	v.SetDefault("auditor.max_attempts", 4)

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
