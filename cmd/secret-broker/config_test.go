package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_CredentialSecretFromEnv(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET", "test-secret-value")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, "test-secret-value", cfg.Identity.CredentialSecret)
}

func TestLoadConfig_CredentialSecretFromYAML(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("identity:\n  credential_secret: yaml-secret\n"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, "yaml-secret", cfg.Identity.CredentialSecret)
}

func TestLoadConfig_CredentialSecretDefaultEmpty(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)
	assert.Empty(t, cfg.Identity.CredentialSecret)
}

// TestLoadConfig_OpenBaoNestedDefaults (T226): asserts the Viper
// defaults wired by setDefaults for the post-FR-090 nested schema —
// `provider.openbao.auth.jwt.role == "broker"` (R5.2 PO-fidelity fix)
// and `provider.openbao.kv.version == "v2"` (string, per
// contracts/broker-config.md §Removed vs. Old Schema
// `kv_version (int) → kv.version (string "v1"/"v2")`). Does NOT assert
// `timeout` / `health_timeout` — FR-090 removes both from the public
// YAML surface (they live as unexported constants in pkg/openbao).
func TestLoadConfig_OpenBaoNestedDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "broker", cfg.Provider.OpenBao.Auth.JWT.Role,
		`provider.openbao.auth.jwt.role must default to "broker" (R5.2)`)
	assert.Equal(t, "v2", cfg.Provider.OpenBao.KV.Version,
		`provider.openbao.kv.version must default to "v2" (string, FR-090)`)
	assert.Equal(t, "secret", cfg.Provider.OpenBao.KV.Mount,
		`provider.openbao.kv.mount must default to "secret" (FR-090)`)
	assert.Equal(t, "jwt", cfg.Provider.OpenBao.Auth.JWT.MountPath,
		`provider.openbao.auth.jwt.mount_path must default to "jwt" (FR-090)`)
	assert.Equal(t, "approle", cfg.Provider.OpenBao.Auth.AppRole.MountPath,
		`provider.openbao.auth.approle.mount_path must default to "approle" (FR-090)`)
	assert.Equal(t, "agentkeeper-broker", cfg.Provider.OpenBao.Auth.JWT.Issuer)
	assert.Equal(t, "openbao", cfg.Provider.OpenBao.Auth.JWT.Audience)
	assert.Equal(t, "RS256", cfg.Provider.OpenBao.Auth.JWT.Algorithm)
}

// TestLoadConfig_OpenBaoNestedEnvBindings (T227): asserts env vars
// documented in contracts/broker-config.md §Env Var Bindings bind to
// the nested struct fields via viper.BindEnv wiring installed by
// bindOpenBaoEnv. Iterates the full canonical surface so a future
// rename is caught immediately.
func TestLoadConfig_OpenBaoNestedEnvBindings(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_NAMESPACE", "platform/secrets")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_KV_MOUNT", "kv-custom")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_KV_VERSION", "v1")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_KV_PATH_PREFIX", "agentkeeper/team")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_MOUNT_PATH", "jwt-ci")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_KEY_FILE", "/env/key.pem")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_ROLE", "env-role")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_AUDIENCE", "env-audience")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_APPROLE_ROLE_ID_FILE", "/env/approle-role-id")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_APPROLE_SECRET_ID_FILE", "/env/approle-secret-id")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_AUTH_TOKEN_TOKEN_FILE", "/env/token")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_TLS_CA_FILE", "/env/ca.pem")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_TLS_CLIENT_CERT_FILE", "/env/client.crt")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_TLS_CLIENT_KEY_FILE", "/env/client.key")
	t.Setenv("AGENTKEEPER_PROVIDER_OPENBAO_TLS_SKIP_VERIFY", "true")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	ob := cfg.Provider.OpenBao
	assert.Equal(t, "platform/secrets", ob.Namespace)
	assert.Equal(t, "kv-custom", ob.KV.Mount)
	assert.Equal(t, "v1", ob.KV.Version)
	assert.Equal(t, "agentkeeper/team", ob.KV.PathPrefix)
	assert.Equal(t, "jwt-ci", ob.Auth.JWT.MountPath)
	assert.Equal(t, "/env/key.pem", ob.Auth.JWT.KeyFile)
	assert.Equal(t, "env-role", ob.Auth.JWT.Role)
	assert.Equal(t, "env-audience", ob.Auth.JWT.Audience)
	assert.Equal(t, "/env/approle-role-id", ob.Auth.AppRole.RoleIDFile)
	assert.Equal(t, "/env/approle-secret-id", ob.Auth.AppRole.SecretIDFile)
	assert.Equal(t, "/env/token", ob.Auth.Token.TokenFile)
	assert.Equal(t, "/env/ca.pem", ob.TLS.CA.File)
	assert.Equal(t, "/env/client.crt", ob.TLS.Client.CertFile)
	assert.Equal(t, "/env/client.key", ob.TLS.Client.KeyFile)
	assert.True(t, ob.TLS.SkipVerify)
}

// TestLoadConfig_OpenBaoLegacyFlatKey_Rejected (T228): table-driven
// over the same 11-entry canonical deny-list as T221 but scoped to the
// broker-side loader. Each sub-case writes a YAML config that contains
// exactly one legacy flat key under `provider.openbao.*` and asserts
// loadConfig surfaces an error naming the key. The broker-side check
// shares the same openbao.LegacyFlatKeys source so a drift in the
// canonical list is caught by both T221 and T228 simultaneously.
func TestLoadConfig_OpenBaoLegacyFlatKey_Rejected(t *testing.T) {
	cases := []struct {
		name       string
		yamlBlock  string
		legacyKey  string
		fullPrefix string
	}{
		{
			name:       "kv_mount",
			yamlBlock:  "kv_mount: \"secret\"",
			legacyKey:  "kv_mount",
			fullPrefix: "provider.openbao.kv_mount",
		},
		{
			name:       "kv_version",
			yamlBlock:  "kv_version: 2",
			legacyKey:  "kv_version",
			fullPrefix: "provider.openbao.kv_version",
		},
		{
			name:       "path_prefix",
			yamlBlock:  "path_prefix: \"agentkeeper\"",
			legacyKey:  "path_prefix",
			fullPrefix: "provider.openbao.path_prefix",
		},
		{
			name:       "timeout",
			yamlBlock:  "timeout: \"10s\"",
			legacyKey:  "timeout",
			fullPrefix: "provider.openbao.timeout",
		},
		{
			name:       "health_timeout",
			yamlBlock:  "health_timeout: \"2s\"",
			legacyKey:  "health_timeout",
			fullPrefix: "provider.openbao.health_timeout",
		},
		{
			name:       "auth.mount_path",
			yamlBlock:  "auth:\n      mount_path: \"jwt\"",
			legacyKey:  "auth.mount_path",
			fullPrefix: "provider.openbao.auth.mount_path",
		},
		{
			name:       "auth.jwt.signing_key_file",
			yamlBlock:  "auth:\n      jwt:\n        signing_key_file: \"/tmp/key.pem\"",
			legacyKey:  "auth.jwt.signing_key_file",
			fullPrefix: "provider.openbao.auth.jwt.signing_key_file",
		},
		{
			name:       "auth.jwt.subject",
			yamlBlock:  "auth:\n      jwt:\n        subject: \"secret-broker\"",
			legacyKey:  "auth.jwt.subject",
			fullPrefix: "provider.openbao.auth.jwt.subject",
		},
		{
			name:       "tls.ca_cert_file",
			yamlBlock:  "tls:\n      ca_cert_file: \"/tmp/ca.pem\"",
			legacyKey:  "tls.ca_cert_file",
			fullPrefix: "provider.openbao.tls.ca_cert_file",
		},
		{
			name:       "tls.client_cert_file",
			yamlBlock:  "tls:\n      client_cert_file: \"/tmp/c.pem\"",
			legacyKey:  "tls.client_cert_file",
			fullPrefix: "provider.openbao.tls.client_cert_file",
		},
		{
			name:       "tls.client_key_file",
			yamlBlock:  "tls:\n      client_key_file: \"/tmp/k.pem\"",
			legacyKey:  "tls.client_key_file",
			fullPrefix: "provider.openbao.tls.client_key_file",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cfgPath := filepath.Join(dir, "config.yaml")
			yaml := fmt.Sprintf("provider:\n  openbao:\n    %s\n", tc.yamlBlock)
			require.NoError(t, os.WriteFile(cfgPath, []byte(yaml), 0o644))

			_, err := loadConfig(cfgPath)
			require.Error(t, err,
				"legacy flat key %q must be rejected at broker-side load", tc.legacyKey)
			assert.True(t,
				strings.Contains(err.Error(), tc.fullPrefix) ||
					strings.Contains(err.Error(), tc.legacyKey),
				"error must name the legacy key (got %q)", err.Error())
		})
	}
}

// TestLoadConfig_TopLevelUnknownKey_Rejected (T297 / M1): a bogus
// top-level key that is not mapped to any AppConfig section MUST be
// rejected by the UnmarshalExact allow-list. This closes the
// "11-key deny-list != allow-list" CISO finding: prior to the
// v.UnmarshalExact switch, unknown root-level keys were silently
// discarded with no signal to the operator.
func TestLoadConfig_TopLevelUnknownKey_Rejected(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("unknown_field: \"bar\"\n"), 0o644))

	_, err := loadConfig(cfgPath)
	require.Error(t, err, "unknown top-level key must be rejected by UnmarshalExact")
	assert.Contains(t, err.Error(), "unknown_field",
		"decoder error must name the offending unknown key (got %q)", err.Error())
}

// TestLoadConfig_AuditorDefaults (T052 / 010-kind-up-dev / Phase 4):
// asserts the new `auditor:` block defaults preserve file-only audit
// when no overrides exist (FR-061 / audit-http-sink.md §5):
//
//   - BaseURL defaults to "" (file-only mode preserved)
//   - Timeout defaults to 5s
//   - MaxAttempts defaults to 4
func TestLoadConfig_AuditorDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "", cfg.Auditor.BaseURL,
		"auditor.base_url must default to empty (file-only mode preserved per FR-061)")
	assert.Equal(t, 5*time.Second, cfg.Auditor.Timeout, "auditor.timeout must default to 5s")
	assert.Equal(t, 4, cfg.Auditor.MaxAttempts, "auditor.max_attempts must default to 4")
}

// TestLoadConfig_AuditorEnvOverrides (T052 / 010-kind-up-dev / Phase 4):
// asserts the AGENTKEEPER_AUDITOR_* env vars override yaml defaults via
// the existing SetEnvKeyReplacer(".", "_") pattern documented in
// audit-http-sink.md §5.
func TestLoadConfig_AuditorEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("{}"), 0o644))

	t.Setenv("AGENTKEEPER_AUDITOR_BASE_URL", "http://auditor.test:9999")
	t.Setenv("AGENTKEEPER_AUDITOR_TIMEOUT", "12s")
	t.Setenv("AGENTKEEPER_AUDITOR_MAX_ATTEMPTS", "7")

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "http://auditor.test:9999", cfg.Auditor.BaseURL)
	assert.Equal(t, 12*time.Second, cfg.Auditor.Timeout)
	assert.Equal(t, 7, cfg.Auditor.MaxAttempts)
}

// TestLoadConfig_AuditorYAMLOverrides (T052 / 010-kind-up-dev / Phase 4):
// asserts that explicit yaml values flow through UnmarshalExact into
// AppConfig.Auditor without the broker's allow-list rejecting the new
// top-level key (the AppConfig.Auditor field is the gating registration).
func TestLoadConfig_AuditorYAMLOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	yaml := []byte(`auditor:
  base_url: "http://yaml.example:8080"
  timeout: "9s"
  max_attempts: 2
`)
	require.NoError(t, os.WriteFile(cfgPath, yaml, 0o644))

	cfg, err := loadConfig(cfgPath)
	require.NoError(t, err)

	assert.Equal(t, "http://yaml.example:8080", cfg.Auditor.BaseURL)
	assert.Equal(t, 9*time.Second, cfg.Auditor.Timeout)
	assert.Equal(t, 2, cfg.Auditor.MaxAttempts)
}
