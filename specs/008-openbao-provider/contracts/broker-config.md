# Contract: Broker Configuration Extension

> **Reshaped under AGE-341 / Closure / FR-090.** The schema now follows
> the nested PRD Option A shape. Flat keys (`kv_mount`, `kv_version`,
> `path_prefix`, shared `auth.mount_path`, flat TLS `*_file` keys,
> `signing_key_file`, `subject`) are removed. Top-level `namespace` is
> added. Public `timeout` / `health_timeout` knobs are removed and
> promoted to hard-coded internal defaults. The only two PRD field
> additions permitted under this closure are `auth.jwt.audience` and
> `auth.jwt.role` — `audience` is **required**; `role` is **optional
> with a Viper default of `"broker"`** (R5.2 PO-fidelity fix,
> 2026-04-17). Both are justified in `data-model.md` (JWTAuthConfig
> section) because FR-010 / R-2 require them end-to-end and they cannot
> be inferred by the broker.

## Extended ProviderConfig

```go
// cmd/secret-broker/config.go — EXTENDED (post-FR-090)
type ProviderConfig struct {
    Type              string        `mapstructure:"type"`
    BaseDir           string        `mapstructure:"base_dir"`
    EncryptionKeyFile string        `mapstructure:"encryption_key_file"`
    OpenBao           OpenBaoConfig `mapstructure:"openbao"`
}
```

The `OpenBaoConfig` sub-struct is only used when `type: "openbao"`.

## YAML Configuration Example (post-FR-090 nested schema)

```yaml
provider:
  type: "openbao"
  openbao:
    address: "https://openbao.example.com:8200"
    namespace: "admin/prod/secret-broker"   # NEW (FR-090); empty disables

    kv:
      mount: "secret"
      version: "v2"            # string per PRD; internally mapped to int
      path_prefix: "agentkeeper"

    auth:
      method: "jwt"
      jwt:
        mount_path: "jwt"
        key_file: "/etc/agentkeeper/openbao/signing-key.pem"
        algorithm: "RS256"
        issuer: "agentkeeper-broker"
        audience: "openbao"     # PRD edit (FR-090) — required
        ttl: "5m"
        role: "broker"          # PRD edit (FR-090) — OPTIONAL, Viper default "broker" (R5.2)
      # approle:
      #   mount_path: "approle"
      #   role_id_file: "/etc/agentkeeper/openbao/role_id"
      #   secret_id_file: "/etc/agentkeeper/openbao/secret_id"
      # token:
      #   token_file: "/etc/agentkeeper/openbao/token"

    tls:
      ca:
        file: "/etc/agentkeeper/tls/ca.crt"
      client:
        cert_file: "/etc/agentkeeper/tls/tls.crt"
        key_file: "/etc/agentkeeper/tls/tls.key"
      skip_verify: false
```

### Removed vs. Old Schema (for migration reviewers)

| Old (flat) key | New (nested) location | Notes |
|----------------|----------------------|-------|
| `kv_mount` | `kv.mount` | same semantics |
| `kv_version` (int) | `kv.version` (string `"v1"`/`"v2"`) | PRD wording; parser rejects ints with a clear error |
| `path_prefix` | `kv.path_prefix` | same semantics |
| `timeout` | *(removed)* | internal `clientTimeoutDefault = 10s` |
| `health_timeout` | *(removed)* | internal `healthTimeoutDefault = 2s` |
| `auth.mount_path` | `auth.<method>.mount_path` | each per-method block owns its own |
| `auth.jwt.signing_key_file` | `auth.jwt.key_file` | renamed to PRD wording |
| `auth.jwt.subject` | *(removed)* | `sub` derived from `issuer` + role name at issue time |
| `tls.ca_cert_file` | `tls.ca.file` | |
| `tls.client_cert_file` | `tls.client.cert_file` | |
| `tls.client_key_file` | `tls.client.key_file` | |

The `OpenBaoConfig.Validate()` method MUST reject *any* presence of the
old flat keys with a diagnostic pointing to the new nested key, so
operators migrating from pre-closure configs get an actionable error
rather than silent misbehaviour.

## Provider Initialization in main.go

```go
// cmd/secret-broker/main.go — EXTENDED provider switch
switch cfg.Provider.Type {
case "file":
    // existing file provider initialization
case "openbao":
    provider, err = openbao.NewProvider(cfg.Provider.OpenBao, openbao.Options{...})
    if err != nil { ... }
    // type-assert io.Closer for shutdown
default:
    return fmt.Errorf("unsupported provider type: %q", cfg.Provider.Type)
}
```

## Viper Defaults for OpenBao (post-FR-090)

```go
// cmd/secret-broker/config.go
v.SetDefault("provider.openbao.address", "http://127.0.0.1:8200")
v.SetDefault("provider.openbao.namespace", "")                   // FR-090 — opt-in

v.SetDefault("provider.openbao.kv.mount", "secret")
v.SetDefault("provider.openbao.kv.version", "v2")                // string, not int
v.SetDefault("provider.openbao.kv.path_prefix", "")

v.SetDefault("provider.openbao.auth.method", "")

// Per-method mount-path defaults (each method owns its own)
v.SetDefault("provider.openbao.auth.jwt.mount_path", "jwt")
v.SetDefault("provider.openbao.auth.approle.mount_path", "approle")
// Token auth is mount-less — no mount_path default.

// JWT-specific defaults
v.SetDefault("provider.openbao.auth.jwt.algorithm", "RS256")
v.SetDefault("provider.openbao.auth.jwt.issuer", "agentkeeper-broker")
v.SetDefault("provider.openbao.auth.jwt.audience", "openbao")
v.SetDefault("provider.openbao.auth.jwt.ttl", "5m")
viper.SetDefault("provider.openbao.auth.jwt.role", "broker") // R5.2 PO-fidelity fix (2026-04-17) — role is OPTIONAL, defaulted to "broker".
// No default for `auth.jwt.key_file` — required; must fail fast if missing.
// No `subject` — removed under FR-090.

v.SetDefault("provider.openbao.tls.skip_verify", false)
// No defaults for tls.ca.file / tls.client.cert_file / tls.client.key_file
// — all optional; absence means "no mTLS / system CA bundle".
```

### Environment-Variable Bindings

Viper env-binding must switch from the flat to nested dotted paths so
operators injecting via env vars continue to work. The broker uses the
repo-wide `AGENTKEEPER` prefix (`cmd/secret-broker/config.go:95` —
`v.SetEnvPrefix("AGENTKEEPER")`), so every env var below is
`AGENTKEEPER_PROVIDER_OPENBAO_*`. Example:

| Env var | Viper key |
|---------|-----------|
| `AGENTKEEPER_PROVIDER_OPENBAO_NAMESPACE` | `provider.openbao.namespace` |
| `AGENTKEEPER_PROVIDER_OPENBAO_KV_MOUNT` | `provider.openbao.kv.mount` |
| `AGENTKEEPER_PROVIDER_OPENBAO_KV_VERSION` | `provider.openbao.kv.version` |
| `AGENTKEEPER_PROVIDER_OPENBAO_KV_PATH_PREFIX` | `provider.openbao.kv.path_prefix` |
| `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_MOUNT_PATH` | `provider.openbao.auth.jwt.mount_path` |
| `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_KEY_FILE` | `provider.openbao.auth.jwt.key_file` |
| `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_ROLE` | `provider.openbao.auth.jwt.role` |
| `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_AUDIENCE` | `provider.openbao.auth.jwt.audience` |
| `AGENTKEEPER_PROVIDER_OPENBAO_TLS_CA_FILE` | `provider.openbao.tls.ca.file` |
| `AGENTKEEPER_PROVIDER_OPENBAO_TLS_CLIENT_CERT_FILE` | `provider.openbao.tls.client.cert_file` |
| `AGENTKEEPER_PROVIDER_OPENBAO_TLS_CLIENT_KEY_FILE` | `provider.openbao.tls.client.key_file` |
| `AGENTKEEPER_PROVIDER_OPENBAO_TLS_SKIP_VERIFY` | `provider.openbao.tls.skip_verify` |

`cmd/secret-broker/config.go` must use `viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))`
so nested dots map to underscores in env-var names (standard Viper idiom),
paired with the `AGENTKEEPER` prefix set via `SetEnvPrefix`.

## Regression Tests

The FR-090 regression surface is split across two files — `pkg/openbao/
config_test.go` (nine tests exercising `OpenBaoConfig` + `Validate()`
directly) and `cmd/secret-broker/config_test.go` (three tests exercising
the Viper loader + env-var bindings). The inventory below matches
`plan.md` §Test Coverage Summary row 3 + row 4 (FR-090) exactly; any
drift between this section and the plan TCS is a reviewer-blocking
finding per plan.md Appendix B, FR-090 row.

### `pkg/openbao/config_test.go` (nine tests)

1. **`TestLoad_NestedSchema_HappyPath`** — YAML round-trip with every
   nested field populated (`kv.*`, `auth.jwt.*`, `tls.ca.*`,
   `tls.client.*`, top-level `namespace`).
2. **`TestValidate_MissingAudience_RejectsJWT`** — when
   `auth.method: "jwt"`, missing `auth.jwt.audience` returns an error
   naming `audience`.
3. **`TestValidate_MissingRole_UsesDefault`** — missing
   `auth.jwt.role` resolves to the Viper default `"broker"` and passes
   validation; asserts `cfg.Auth.JWT.Role == "broker"` after load.
4. **`TestValidate_ExplicitEmptyRole_Rejected`** — YAML with
   `auth.jwt.role: ""` (explicit empty) fails validation with
   `"openbao: auth.jwt.role must be non-empty when explicitly set"`.
5. **`TestValidate_LegacyFlatKey_Rejected`** — table-driven test whose
   sub-cases exercise the full canonical deny-list (`kv_mount`,
   `kv_version` including the integer-version sub-case, `path_prefix`,
   `timeout`, `health_timeout`, `auth.mount_path`,
   `auth.jwt.signing_key_file`, `auth.jwt.subject`, `tls.ca_cert_file`,
   `tls.client_cert_file`, `tls.client_key_file`). Each sub-case fails
   strict decode or surfaces a validation error that names the new
   nested replacement path. This row subsumes what a standalone
   `RejectsIntVersion` check would cover.
6. **`TestValidate_NamespacePassThrough`** — non-empty `namespace`
   round-trips without sanitization; the field is preserved verbatim
   into `cfg.Namespace`. Namespace propagation into the `*api.Client`
   (via `client.SetNamespace`) is exercised at the provider layer by
   `pkg/openbao/provider_test.go`, not here (provider-level
   behaviour, not config-level).
7. **`TestValidate_TLSClient_RequiresBothCertAndKey`** — asserts
   `tls.client.cert_file` and `tls.client.key_file` are
   both-or-neither (R5.5).
8. **`TestValidate_SkipVerifyWithoutCA_Rejected`** — asserts
   `tls.skip_verify: true` with no `tls.ca.file` is rejected (R5.5).
9. **`TestValidate_KVPathPrefix_RejectsTraversal`** — asserts
   `kv.path_prefix` values containing `..` / absolute paths are
   rejected (R5.5).

### `cmd/secret-broker/config_test.go` (three tests)

1. **`TestLoadConfig_OpenBaoNestedDefaults`** — asserts Viper defaults
   after `loadConfig()` for the nested schema:
   `provider.openbao.auth.jwt.role == "broker"`,
   `provider.openbao.kv.version == "v2"` (string per
   §Removed vs. Old Schema row `kv_version (int) → kv.version
   (string "v1"/"v2")` and §FR-090 `Validate()` rule
   `KV.Version ∈ {"v1", "v2"}`). This test does **not** assert
   `provider.openbao.timeout` or `provider.openbao.health_timeout` as
   public-key defaults — FR-090 removes both from the public YAML
   surface; the request-timeout and health-timeout values live as
   unexported constants in `pkg/openbao/config.go`.
2. **`TestLoadConfig_OpenBaoNestedEnvBindings`** — asserts env vars
   `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_{AUDIENCE,ROLE,KEY_FILE,MOUNT_PATH}`,
   `AGENTKEEPER_PROVIDER_OPENBAO_KV_{MOUNT,VERSION,PATH_PREFIX}`,
   `AGENTKEEPER_PROVIDER_OPENBAO_TLS_{CA_FILE,CLIENT_CERT_FILE,CLIENT_KEY_FILE,SKIP_VERIFY}`,
   and `AGENTKEEPER_PROVIDER_OPENBAO_NAMESPACE` bind to the nested
   struct fields via `viper.BindEnv` (prefix set via
   `SetEnvPrefix("AGENTKEEPER")` at `cmd/secret-broker/config.go:95`).
3. **`TestLoadConfig_OpenBaoLegacyFlatKey_Rejected`** — asserts that a
   legacy flat-key YAML (`provider.openbao.kv_mount`,
   `provider.openbao.kv_version`, `provider.openbao.path_prefix`,
   `provider.openbao.timeout`, `provider.openbao.health_timeout`,
   `provider.openbao.auth.mount_path`,
   `provider.openbao.auth.jwt.signing_key_file`,
   `provider.openbao.auth.jwt.subject`,
   `provider.openbao.tls.ca_cert_file`,
   `provider.openbao.tls.client_cert_file`,
   `provider.openbao.tls.client_key_file`) produces a clear loader
   error rather than silently binding into an adjacent field.
   `timeout` and `health_timeout` are explicitly in the deny-list
   because FR-090 removes them from the public YAML surface entirely.
