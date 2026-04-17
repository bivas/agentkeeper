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
operators injecting via env vars continue to work. Example:

| Env var | Viper key |
|---------|-----------|
| `AK_PROVIDER_OPENBAO_NAMESPACE` | `provider.openbao.namespace` |
| `AK_PROVIDER_OPENBAO_KV_MOUNT` | `provider.openbao.kv.mount` |
| `AK_PROVIDER_OPENBAO_KV_VERSION` | `provider.openbao.kv.version` |
| `AK_PROVIDER_OPENBAO_AUTH_JWT_KEY_FILE` | `provider.openbao.auth.jwt.key_file` |
| `AK_PROVIDER_OPENBAO_AUTH_JWT_ROLE` | `provider.openbao.auth.jwt.role` |
| `AK_PROVIDER_OPENBAO_AUTH_JWT_AUDIENCE` | `provider.openbao.auth.jwt.audience` |
| `AK_PROVIDER_OPENBAO_TLS_CA_FILE` | `provider.openbao.tls.ca.file` |
| `AK_PROVIDER_OPENBAO_TLS_CLIENT_CERT_FILE` | `provider.openbao.tls.client.cert_file` |
| `AK_PROVIDER_OPENBAO_TLS_CLIENT_KEY_FILE` | `provider.openbao.tls.client.key_file` |

`cmd/secret-broker/config.go` must use `viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))`
so nested dots map to underscores in env-var names (standard Viper idiom).

## Regression Tests

Tests added in `pkg/openbao/config_test.go` and
`cmd/secret-broker/config_test.go`:

1. **`TestConfig_Validate_RejectsFlatKeys`** — loading a YAML with any
   pre-closure flat key (`kv_mount`, `kv_version`, `path_prefix`,
   shared `auth.mount_path`, `signing_key_file`, `subject`,
   `ca_cert_file`, etc.) returns an error naming both the offending key
   and the new nested replacement path.
2. **`TestConfig_Validate_RejectsIntVersion`** — `kv.version: 2`
   (integer) is rejected with a message pointing at `"v1"` / `"v2"`.
3. **`TestConfig_Validate_RequiresJWTAudience`** — when
   `auth.method: "jwt"`, missing `auth.jwt.audience` fails validation;
   missing `auth.jwt.role` is **not** an error because Viper defaults
   it to `"broker"` (R5.2 PO-fidelity fix, 2026-04-17). A companion
   test `TestConfig_Validate_DefaultsJWTRoleToBroker` asserts the
   Viper default is applied when `role` is omitted.
   fails with a clear message.
4. **`TestConfig_NamespaceDefaultEmpty`** — when unset, `namespace: ""`
   and the provider does *not* call `client.SetNamespace` (verified via
   a mock `api.Client` in a focused unit test).
5. **`TestConfig_NamespacePropagatesToClient`** — when set,
   `client.SetNamespace(ns)` is invoked exactly once during
   `NewProvider`.
6. **`TestViperDefaults_PostFR090`** — golden snapshot of
   `v.AllSettings()` after defaults, asserting all nested keys are
   populated and no flat keys exist.
