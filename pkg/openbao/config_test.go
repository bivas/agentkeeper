package openbao

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// validConfig returns a minimally-valid Config (token auth) under the
// post-FR-090 nested schema. Each test clones it and mutates exactly
// the fields under test so the error surface stays tight.
func validConfig() Config {
	return Config{
		Address: "http://127.0.0.1:8200",
		KV: KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: AuthConfig{
			Method: "token",
			Token: TokenAuthConfig{
				TokenFile: "/tmp/token",
			},
		},
	}
}

// validJWTConfig returns a minimally-valid JWT-auth Config under the
// post-FR-090 nested schema. Role is set explicitly because struct-
// literal construction bypasses Viper's default wiring; callers that
// want the "broker" default must go through Load or set Role themselves.
func validJWTConfig() Config {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			KeyFile:   "/tmp/key.pem",
			Algorithm: "RS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
		},
	}
	return cfg
}

func TestOpenBaoConfig_Validate_ValidToken(t *testing.T) {
	cfg := validConfig()
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_ValidJWT(t *testing.T) {
	cfg := validJWTConfig()
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_ValidAppRole(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   "/tmp/role-id",
			SecretIDFile: "/tmp/secret-id",
		},
	}
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_MissingAddress(t *testing.T) {
	cfg := validConfig()
	cfg.Address = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "address is required")
}

func TestOpenBaoConfig_Validate_MissingKVMount(t *testing.T) {
	cfg := validConfig()
	cfg.KV.Mount = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kv.mount is required")
}

func TestOpenBaoConfig_Validate_InvalidKVVersion(t *testing.T) {
	cfg := validConfig()
	cfg.KV.Version = "v3"
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kv.version must be")
}

func TestOpenBaoConfig_Validate_KVVersion1(t *testing.T) {
	cfg := validConfig()
	cfg.KV.Version = "v1"
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_MissingAuthMethod(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.Method = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.method is required")
}

func TestOpenBaoConfig_Validate_UnsupportedAuthMethod(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.Method = "kerberos"
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported auth method")
}

func TestOpenBaoConfig_Validate_JWT_MissingKeyFile(t *testing.T) {
	cfg := validJWTConfig()
	cfg.Auth.JWT.KeyFile = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "key_file is required")
}

func TestOpenBaoConfig_Validate_JWT_InvalidAlgorithm(t *testing.T) {
	cfg := validJWTConfig()
	cfg.Auth.JWT.Algorithm = "PS256"
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported jwt algorithm")
}

func TestOpenBaoConfig_Validate_JWT_EmptyAlgorithm(t *testing.T) {
	cfg := validJWTConfig()
	cfg.Auth.JWT.Algorithm = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "algorithm is required")
}

// TestOpenBaoConfig_Validate_JWT_ExplicitEmptyRole_Rejected pins the
// struct-literal counterpart of T220's YAML-side
// `TestValidate_ExplicitEmptyRole_Rejected`: direct construction that
// leaves Role unset (the struct zero value) is semantically equivalent
// to `role: ""` in YAML and MUST be rejected at Validate() time per
// the R5.2 PO-fidelity fix. Callers that want the "broker" default
// MUST go through Load.
func TestOpenBaoConfig_Validate_JWT_ExplicitEmptyRole_Rejected(t *testing.T) {
	cfg := validJWTConfig()
	cfg.Auth.JWT.Role = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "role must be non-empty")
}

func TestOpenBaoConfig_Validate_JWT_ZeroTTL(t *testing.T) {
	cfg := validJWTConfig()
	cfg.Auth.JWT.TTL = 0
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ttl must be positive")
}

func TestOpenBaoConfig_Validate_AppRole_MissingRoleIDFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			SecretIDFile: "/tmp/secret-id",
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "role_id_file is required")
}

func TestOpenBaoConfig_Validate_AppRole_MissingSecretIDFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile: "/tmp/role-id",
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "secret_id_file is required")
}

func TestOpenBaoConfig_Validate_Token_MissingTokenFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{Method: "token"}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "token_file is required")
}

func TestOpenBaoConfig_Validate_AllAlgorithms(t *testing.T) {
	for _, alg := range []string{"RS256", "ES256", "HS256"} {
		t.Run(alg, func(t *testing.T) {
			cfg := validJWTConfig()
			cfg.Auth.JWT.Algorithm = alg
			require.NoError(t, cfg.Validate())
		})
	}
}

// --- T138 carried forward: Config.Validate routes through
// validatePathPrefix (R4-M1). Empty prefix remains valid ("no prefix"
// mode); any other malformed value must fail closed at startup. ---

func TestConfig_Validate_AcceptsEmptyPathPrefix(t *testing.T) {
	cfg := validConfig()
	cfg.KV.PathPrefix = ""
	require.NoError(t, cfg.Validate(), "empty path_prefix must remain valid (no-prefix mode)")
}

func TestConfig_Validate_AcceptsGoodPathPrefix(t *testing.T) {
	cfg := validConfig()
	cfg.KV.PathPrefix = "team/prod"
	require.NoError(t, cfg.Validate())
}

// --- FR-090 T218–T225: Nested schema RED tests. ---

// TestLoad_NestedSchema_HappyPath (T218) pins the full nested YAML
// round-trip: every field in the contract §YAML Example must decode
// into its nested Go counterpart without loss, and the resulting
// Config must Validate successfully.
func TestLoad_NestedSchema_HappyPath(t *testing.T) {
	yaml := `
address: "https://openbao:8200"
namespace: "platform/secrets"
kv:
  mount: "secret"
  version: "v2"
  path_prefix: "agentkeeper"
auth:
  method: "jwt"
  jwt:
    mount_path: "jwt"
    key_file: "/var/run/broker/jwt/tls.key"
    algorithm: "RS256"
    issuer: "agentkeeper-broker"
    audience: "openbao"
    ttl: "5m"
    role: "broker"
tls:
  ca:
    file: "/var/run/broker/openbao/ca.crt"
  client:
    cert_file: "/var/run/broker/openbao/tls.crt"
    key_file:  "/var/run/broker/openbao/tls.key"
  skip_verify: false
`
	cfg, err := Load([]byte(yaml))
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, "https://openbao:8200", cfg.Address)
	assert.Equal(t, "platform/secrets", cfg.Namespace)
	assert.Equal(t, "secret", cfg.KV.Mount)
	assert.Equal(t, "v2", cfg.KV.Version)
	assert.Equal(t, "agentkeeper", cfg.KV.PathPrefix)
	assert.Equal(t, "jwt", cfg.Auth.Method)
	assert.Equal(t, "jwt", cfg.Auth.JWT.MountPath)
	assert.Equal(t, "/var/run/broker/jwt/tls.key", cfg.Auth.JWT.KeyFile)
	assert.Equal(t, "RS256", cfg.Auth.JWT.Algorithm)
	assert.Equal(t, "agentkeeper-broker", cfg.Auth.JWT.Issuer)
	assert.Equal(t, "openbao", cfg.Auth.JWT.Audience)
	assert.Equal(t, 5*time.Minute, cfg.Auth.JWT.TTL)
	assert.Equal(t, "broker", cfg.Auth.JWT.Role)
	assert.Equal(t, "/var/run/broker/openbao/ca.crt", cfg.TLS.CA.File)
	assert.Equal(t, "/var/run/broker/openbao/tls.crt", cfg.TLS.Client.CertFile)
	assert.Equal(t, "/var/run/broker/openbao/tls.key", cfg.TLS.Client.KeyFile)
	assert.False(t, cfg.TLS.SkipVerify)
}

// TestValidate_MissingAudience_RejectsJWT (T219): JWT auth without
// `auth.jwt.audience` must fail Load with an error mentioning
// "audience".
func TestValidate_MissingAudience_RejectsJWT(t *testing.T) {
	yaml := `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "jwt"
  jwt:
    key_file: "/tmp/key.pem"
    algorithm: "RS256"
    ttl: "5m"
    role: "broker"
`
	_, err := Load([]byte(yaml))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "audience")
}

// TestValidate_MissingRole_UsesDefault (T220): JWT auth without
// `auth.jwt.role` gets the Viper default "broker" and passes Load.
func TestValidate_MissingRole_UsesDefault(t *testing.T) {
	yaml := `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "jwt"
  jwt:
    key_file: "/tmp/key.pem"
    algorithm: "RS256"
    audience: "openbao"
    ttl: "5m"
`
	cfg, err := Load([]byte(yaml))
	require.NoError(t, err, "missing auth.jwt.role must default to \"broker\"")
	require.NotNil(t, cfg)
	assert.Equal(t, "broker", cfg.Auth.JWT.Role,
		"Viper default must fill auth.jwt.role when the YAML omits it")
}

// TestValidate_ExplicitEmptyRole_Rejected (T220 companion): explicit
// `role: ""` in YAML must fail Load even though the Viper default
// would otherwise apply — an explicit empty override is semantically
// "I want no role" and MUST fail closed per the R5.2 fix.
func TestValidate_ExplicitEmptyRole_Rejected(t *testing.T) {
	yaml := `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "jwt"
  jwt:
    key_file: "/tmp/key.pem"
    algorithm: "RS256"
    audience: "openbao"
    ttl: "5m"
    role: ""
`
	_, err := Load([]byte(yaml))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "role must be non-empty when explicitly set")
}

// TestValidate_LegacyFlatKey_Rejected (T221) is table-driven across the
// canonical 11-entry legacy flat-key deny-list per
// contracts/broker-config.md §Removed vs. Old Schema. Each sub-case
// either fails strict decode or surfaces a validation error naming
// the key; the assertion only pins that an error occurs and mentions
// the legacy token so the error message stays operator-readable.
func TestValidate_LegacyFlatKey_Rejected(t *testing.T) {
	// Each sub-case is a self-contained YAML that violates FR-090 via
	// exactly one legacy flat key from the 11-entry deny-list. The YAMLs
	// are hand-rolled (not concatenated against a shared base) so we
	// avoid duplicate top-level mapping keys, which yaml.v3 would reject
	// before Viper ever sees AllKeys().
	cases := []struct {
		name string
		yaml string
		key  string
	}{
		{
			name: "kv_mount",
			yaml: `
address: "http://openbao:8200"
kv_mount: "secret"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
`,
			key: "kv_mount",
		},
		{
			name: "kv_version",
			yaml: `
address: "http://openbao:8200"
kv_version: 2
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
`,
			key: "kv_version",
		},
		{
			name: "path_prefix",
			yaml: `
address: "http://openbao:8200"
path_prefix: "agentkeeper"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
`,
			key: "path_prefix",
		},
		{
			name: "timeout",
			yaml: `
address: "http://openbao:8200"
timeout: "10s"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
`,
			key: "timeout",
		},
		{
			name: "health_timeout",
			yaml: `
address: "http://openbao:8200"
health_timeout: "2s"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
`,
			key: "health_timeout",
		},
		{
			name: "auth.mount_path",
			yaml: `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  mount_path: "jwt"
  token:
    token_file: "/tmp/token"
`,
			key: "auth.mount_path",
		},
		{
			name: "auth.jwt.signing_key_file",
			yaml: `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "jwt"
  jwt:
    signing_key_file: "/tmp/key.pem"
    key_file: "/tmp/key.pem"
    algorithm: "RS256"
    audience: "openbao"
    ttl: "5m"
    role: "broker"
`,
			key: "auth.jwt.signing_key_file",
		},
		{
			name: "auth.jwt.subject",
			yaml: `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "jwt"
  jwt:
    subject: "secret-broker"
    key_file: "/tmp/key.pem"
    algorithm: "RS256"
    audience: "openbao"
    ttl: "5m"
    role: "broker"
`,
			key: "auth.jwt.subject",
		},
		{
			name: "tls.ca_cert_file",
			yaml: `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
tls:
  ca_cert_file: "/tmp/ca.pem"
`,
			key: "tls.ca_cert_file",
		},
		{
			name: "tls.client_cert_file",
			yaml: `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
tls:
  client_cert_file: "/tmp/c.pem"
`,
			key: "tls.client_cert_file",
		},
		{
			name: "tls.client_key_file",
			yaml: `
address: "http://openbao:8200"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
tls:
  client_key_file: "/tmp/k.pem"
`,
			key: "tls.client_key_file",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load([]byte(tc.yaml))
			require.Error(t, err,
				"legacy flat key %q must not load under FR-090", tc.key)
			assert.True(t,
				strings.Contains(err.Error(), tc.key),
				"error must name the legacy key %q (got %q)", tc.key, err.Error())
		})
	}
}

// TestValidate_NamespacePassThrough (T222): non-empty top-level
// `namespace` round-trips verbatim (no sanitization / no implicit
// defaulting). Exercised separately because the field is a literal
// pass-through to client.SetNamespace on the api.Client.
func TestValidate_NamespacePassThrough(t *testing.T) {
	yaml := `
address: "http://openbao:8200"
namespace: "platform/secrets/sub-team"
kv:
  mount: "secret"
  version: "v2"
auth:
  method: "token"
  token:
    token_file: "/tmp/token"
`
	cfg, err := Load([]byte(yaml))
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, "platform/secrets/sub-team", cfg.Namespace,
		"namespace must round-trip verbatim without sanitization")
}

// TestValidate_TLSClient_RequiresBothCertAndKey (T223): `tls.client.
// cert_file` and `tls.client.key_file` must both be present or both
// empty. Table-driven over the three meaningful combinations: cert
// only, key only, both present (valid).
func TestValidate_TLSClient_RequiresBothCertAndKey(t *testing.T) {
	cases := []struct {
		name    string
		cfg     TLSConfig
		wantErr bool
	}{
		{
			name: "cert_only",
			cfg: TLSConfig{
				Client: TLSClient{CertFile: "/tmp/c.pem"},
			},
			wantErr: true,
		},
		{
			name: "key_only",
			cfg: TLSConfig{
				Client: TLSClient{KeyFile: "/tmp/k.pem"},
			},
			wantErr: true,
		},
		{
			name: "both_set",
			cfg: TLSConfig{
				Client: TLSClient{CertFile: "/tmp/c.pem", KeyFile: "/tmp/k.pem"},
			},
			wantErr: false,
		},
		{
			name:    "both_empty",
			cfg:     TLSConfig{},
			wantErr: false,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.Address = "https://127.0.0.1:8200"
			cfg.TLS = tc.cfg
			err := cfg.Validate()
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "tls.client")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// TestValidate_SkipVerifyWithoutCA_Rejected (T224): skip_verify=true
// without a CA bundle is an operator footgun (means the deployment
// has no trust anchor at all) and is rejected at Validate() time.
func TestValidate_SkipVerifyWithoutCA_Rejected(t *testing.T) {
	cfg := validConfig()
	cfg.TLS.SkipVerify = true
	cfg.TLS.CA.File = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tls.skip_verify=true requires tls.ca.file")
}

// TestValidate_SkipVerifyWithCA_Accepted is the positive companion of
// T224: skip_verify=true alongside a CA file is a valid (if unusual)
// configuration and must pass Validate() so operators still have an
// escape hatch for internal environments that need both.
func TestValidate_SkipVerifyWithCA_Accepted(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "https://127.0.0.1:8200"
	cfg.TLS.SkipVerify = true
	cfg.TLS.CA.File = "/tmp/ca.pem"
	require.NoError(t, cfg.Validate())
}

// TestTLSConfig_LogStartupAdvisories_SkipVerifyWithCA (T299 / L5):
// the `skip_verify=true` + `tls.ca.file` set combination is valid
// per Validate() but operationally ambiguous — the CA bundle is
// ignored during the handshake. LogStartupAdvisories must emit one
// INFO-level zap entry tagged `openbao.tls.skip_verify_with_ca` so
// operators see the belt-and-braces posture in startup logs.
func TestTLSConfig_LogStartupAdvisories_SkipVerifyWithCA(t *testing.T) {
	core, recorded := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	cfg := validConfig()
	cfg.TLS.SkipVerify = true
	cfg.TLS.CA.File = "/tmp/ca.pem"
	cfg.TLS.LogStartupAdvisories(logger)

	entries := recorded.FilterMessage("openbao.tls.skip_verify_with_ca").All()
	require.Len(t, entries, 1,
		"exactly one INFO entry must fire for skip_verify=true + ca.file set")
	assert.Equal(t, zapcore.InfoLevel, entries[0].Level,
		"advisory must be logged at INFO level — combination is diagnostic, not fatal")
}

// TestTLSConfig_LogStartupAdvisories_NoSkipVerify_Silent asserts that
// LogStartupAdvisories is a no-op when `skip_verify=false`, even if a
// CA file is set — a plain trust-anchor-only config is the standard
// production shape and MUST NOT emit the belt-and-braces advisory.
func TestTLSConfig_LogStartupAdvisories_NoSkipVerify_Silent(t *testing.T) {
	core, recorded := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	cfg := validConfig()
	cfg.TLS.SkipVerify = false
	cfg.TLS.CA.File = "/tmp/ca.pem"
	cfg.TLS.LogStartupAdvisories(logger)

	assert.Equal(t, 0, recorded.FilterMessage("openbao.tls.skip_verify_with_ca").Len(),
		"no advisory must fire when skip_verify=false")
}

// TestTLSConfig_LogStartupAdvisories_SkipVerifyWithoutCA_Silent
// asserts LogStartupAdvisories is a no-op for the skip_verify=true
// + empty ca.file shape — that combination is rejected upstream by
// Validate() so the advisory is unreachable in practice, but the
// method MUST still short-circuit cleanly if called in isolation.
func TestTLSConfig_LogStartupAdvisories_SkipVerifyWithoutCA_Silent(t *testing.T) {
	core, recorded := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	cfg := validConfig()
	cfg.TLS.SkipVerify = true
	cfg.TLS.CA.File = ""
	cfg.TLS.LogStartupAdvisories(logger)

	assert.Equal(t, 0, recorded.FilterMessage("openbao.tls.skip_verify_with_ca").Len(),
		"no advisory must fire when skip_verify=true but ca.file is empty (Validate() rejects this shape)")
}

// TestTLSConfig_LogStartupAdvisories_NilLogger_Safe asserts the
// method is a defensive no-op when called with a nil logger — the
// openbao provider bootstrap path always sets a real logger (or a
// zap.Nop), but library callers invoking LogStartupAdvisories
// directly must not panic.
func TestTLSConfig_LogStartupAdvisories_NilLogger_Safe(t *testing.T) {
	cfg := validConfig()
	cfg.TLS.SkipVerify = true
	cfg.TLS.CA.File = "/tmp/ca.pem"
	assert.NotPanics(t, func() {
		cfg.TLS.LogStartupAdvisories(nil)
	})
}

// TestValidate_KVPathPrefix_RejectsTraversal (T225): `kv.path_prefix`
// values violating validatePathPrefix rules (leading `/`, trailing
// `/`, `//`, `..`) are rejected at Validate() time. Delegates to the
// shared helper; this test pins the routing, not the helper's full
// surface (that lives in path_resolver_test.go).
func TestValidate_KVPathPrefix_RejectsTraversal(t *testing.T) {
	cases := []struct {
		name     string
		prefix   string
		contains string
	}{
		{"leading_slash", "/agentkeeper", "must not start with '/'"},
		{"trailing_slash", "agentkeeper/", "must not end with '/'"},
		{"double_slash", "team//prod", "must not contain '//'"},
		{"parent_traversal", "team/..", "must not contain '..' segment"},
		{"mid_traversal", "team/../prod", "must not contain '..' segment"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.KV.PathPrefix = tc.prefix
			err := cfg.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.contains)
		})
	}
}

// TestLegacyFlatKeys_Deterministic is a sanity guard for the exported
// canonical deny-list — it MUST remain exactly the 11 entries pinned
// in contracts/broker-config.md §Removed vs. Old Schema. Drift here
// means the broker-side loader in cmd/secret-broker (which reuses
// LegacyFlatKeys) would silently accept a dropped key.
func TestLegacyFlatKeys_Deterministic(t *testing.T) {
	want := []string{
		"kv_mount",
		"kv_version",
		"path_prefix",
		"timeout",
		"health_timeout",
		"auth.mount_path",
		"auth.jwt.signing_key_file",
		"auth.jwt.subject",
		"tls.ca_cert_file",
		"tls.client_cert_file",
		"tls.client_key_file",
	}
	assert.Equal(t, want, LegacyFlatKeys())
}

// --- Phase 18a (AGE-275 Option A / AGE-370 / T322–T324): scheme-predicate
// Config.Validate() coverage. CISO binding criterion #2 — when any TLS
// material is configured the address MUST use the https:// scheme. The
// error-text assertions require BOTH "https://" AND "TLS material"
// substrings so the pre-Phase-18 absence of the predicate fails the
// tests cleanly (not vacuously on unrelated TLS/pair errors). The
// T324 regression guards defend against predicate over-firing on
// https:// or on http:// without TLS material.

// TestValidate_HTTP_With_CAFile_Rejected asserts Config.Validate()
// rejects an http:// address when only TLS.CA.File is configured.
func TestValidate_HTTP_With_CAFile_Rejected(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "http://openbao:8200"
	cfg.TLS.CA.File = "/etc/ca.pem"
	err := cfg.Validate()
	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "https://",
		"scheme-predicate error text must mention the required https:// scheme")
	assert.Contains(t, msg, "TLS material",
		"scheme-predicate error text must mention the TLS material trigger")
}

// TestValidate_HTTP_With_ClientCertFile_Rejected asserts
// Config.Validate() rejects an http:// address when only
// TLS.Client.CertFile is configured.
func TestValidate_HTTP_With_ClientCertFile_Rejected(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "http://openbao:8200"
	cfg.TLS.Client.CertFile = "/etc/client.crt"
	err := cfg.Validate()
	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "https://",
		"scheme-predicate error text must mention the required https:// scheme")
	assert.Contains(t, msg, "TLS material",
		"scheme-predicate error text must mention the TLS material trigger")
}

// TestValidate_HTTP_With_ClientKeyFile_Rejected asserts
// Config.Validate() rejects an http:// address when only
// TLS.Client.KeyFile is configured.
func TestValidate_HTTP_With_ClientKeyFile_Rejected(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "http://openbao:8200"
	cfg.TLS.Client.KeyFile = "/etc/client.key"
	err := cfg.Validate()
	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "https://",
		"scheme-predicate error text must mention the required https:// scheme")
	assert.Contains(t, msg, "TLS material",
		"scheme-predicate error text must mention the TLS material trigger")
}

// TestValidate_HTTPS_With_TLSMaterial_Accepted is a regression anchor
// against predicate over-firing: an https:// address with full TLS
// material (CA + mTLS client pair) must continue to validate. Expected
// to PASS on pre-Phase-18 HEAD and after T325.
func TestValidate_HTTPS_With_TLSMaterial_Accepted(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "https://openbao:8200"
	cfg.TLS.CA.File = "/etc/ca.pem"
	cfg.TLS.Client.CertFile = "/etc/client.crt"
	cfg.TLS.Client.KeyFile = "/etc/client.key"
	require.NoError(t, cfg.Validate())
}

// TestValidate_HTTP_Without_TLSMaterial_Accepted is a regression
// anchor for the explicit-plaintext mode: an http:// address without
// any TLS material must continue to validate (the predicate only
// fires when TLS material is configured). Expected to PASS on
// pre-Phase-18 HEAD and after T325.
func TestValidate_HTTP_Without_TLSMaterial_Accepted(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "http://openbao:8200"
	require.NoError(t, cfg.Validate())
}

// TestValidate_HTTPUpperCase_With_TLSMaterial_Rejected is a Phase 19c
// (QM3 AGE-379) regression anchor asserting that the scheme predicate
// treats `HTTP://` identically to `http://`. A byte-case-sensitive
// predicate previously allowed an upper-case scheme to bypass the
// https-required check and reach ConfigureTLS with TLS material still
// attached — a CISO criterion #2 bypass. The Phase 19c strings.ToLower
// wrap normalizes the scheme before prefix-matching.
func TestValidate_HTTPUpperCase_With_TLSMaterial_Rejected(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "HTTP://openbao:8200"
	cfg.TLS.CA.File = "/etc/ca.pem"
	err := cfg.Validate()
	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "https://",
		"scheme-predicate error text must mention the required https:// scheme")
	assert.Contains(t, msg, "TLS material",
		"scheme-predicate error text must mention the TLS material trigger")
}
