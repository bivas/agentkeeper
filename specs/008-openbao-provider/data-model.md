# Data Model: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16

## Entities

### OpenBaoProvider

The `SecretProvider` implementation for OpenBao KV backends.

| Field | Type | Description |
|-------|------|-------------|
| client | `*api.Client` | OpenBao SDK client (base, no session headers). **(FR-090)** When `OpenBaoConfig.Namespace` is non-empty, `client.SetNamespace(ns)` is called at construction so every subsequent request carries the `X-Vault-Namespace` header. |
| authMethod | `AuthMethod` | Selected authentication strategy |
| lifecycle | `*TokenLifecycleManager` | Token renewal and degraded-state manager |
| kvVersion | `int` | KV engine version: 1 or 2 (internal int, derived from `KVConfig.Version` string `"v1"`/`"v2"`) |
| mountPath | `string` | KV engine mount point (e.g., `"secret"`, sourced from `KVConfig.Mount`) |
| pathPrefix | `string` | Optional prefix prepended to logical names (sourced from `KVConfig.PathPrefix`) |
| namespace | `string` | **(NEW, FR-090)** OpenBao namespace; empty string disables namespace propagation |
| logger | `*zap.Logger` | Structured logger |
| otel | `*otelInstrumentation` | Metrics and tracing |
| providerName | `string` | Always `"openbao"` |

**Concurrency**: Safe for concurrent use. The `api.Client` is goroutine-safe.
Session-scoped header injection uses `client.CloneWithHeaders()` per-request.

**Lifecycle**: Implements `io.Closer` on the concrete type. `Close()` stops the
token lifecycle manager. The broker's entry point type-asserts `io.Closer` at
shutdown (avoids interface-breaking change to `SecretProvider`).

---

### JWTIssuer

Signs short-lived JWTs for OpenBao auth bootstrap.

| Field | Type | Description |
|-------|------|-------------|
| algorithm | `string` | Signing algorithm: `RS256`, `ES256`, or `HS256` |
| signer | `crypto.Signer` | Private key for RS256/ES256 (nil for HS256) |
| hmacKey | `[]byte` | Symmetric key for HS256 (nil for RS256/ES256) |
| issuer | `string` | JWT `iss` claim value (default `"agentkeeper-broker"`) |
| audience | `string` | JWT `aud` claim value (required — must match role's `bound_audiences`) |
| ttl | `time.Duration` | Token validity (default 5 min) |

**Removed in FR-090:** `subject` field. `sub` is now derived at issue
time from `issuer` plus the configured role name, eliminating a
config foot-gun where operators set a `subject` that did not match the
role's `bound_subject`.

**State transitions**: None — stateless. Each `Issue()` call produces an
independent JWT.

**Validation**: PEM key parsed and validated at construction time. Malformed
keys cause immediate error. Key bytes zeroed after parsing.

---

### AuthMethod (interface)

Abstraction over the three supported authentication strategies.

```go
type AuthMethod interface {
    Login(ctx context.Context, client *api.Client) (*api.Secret, error)
    Name() string
}
```

**Implementations**:

| Implementation | Config trigger | Credentials |
|---------------|---------------|-------------|
| `jwtAuth` | `auth.method: "jwt"` | PEM signing key file |
| `appRoleAuth` | `auth.method: "approle"` | Role-ID file + Secret-ID file |
| `tokenAuth` | `auth.method: "token"` | Token file |

All credential files are read at login time (not cached), supporting external
rotation (e.g., Kubernetes Secret updates).

---

### TokenLifecycleManager

Monitors token TTL and manages automatic renewal and degraded state.

| Field | Type | Description |
|-------|------|-------------|
| client | `*api.Client` | OpenBao client (token set on successful auth) |
| authMethod | `AuthMethod` | For re-authentication on renewal failure |
| watcher | `*api.LifetimeWatcher` | SDK renewal watcher |
| degraded | `atomic.Bool` | Current degradation state |
| logger | `*zap.Logger` | Structured logger |
| otel | `*lifecycleOTel` | Renewal metrics |
| cancel | `context.CancelFunc` | Stops the lifecycle goroutine |

**State machine**:

```
            ┌───────────────────────────────────────┐
            │                                       │
  ┌─────────▼──────────┐    renewal_failure    ┌────┴──────────┐
  │      healthy       │ ───────────────────→  │   degraded    │
  │ (token valid,      │                       │ (Get returns  │
  │  renewal active)   │                       │  Unavailable) │
  └─────────▲──────────┘                       └───────────────┘
            │                                       │
            └── re-auth success ────────────────────┘
```

Transitions emit structured logs and OTel metrics.

---

### OpenBaoConfig

> **Schema reshape — AGE-341 / Closure / FR-090.** The top-level
> `OpenBaoConfig` has been reshaped to match the nested PRD Option A
> schema. Flat fields `kv_mount`, `kv_version`, `path_prefix`,
> `auth.mount_path`, and flat TLS `*_file` keys are **removed**. A new
> top-level `namespace` field is **added** (drives `api.Client.SetNamespace`
> when non-empty, enabling Vault-Enterprise-compatible OpenBao namespace
> propagation on every request). Timeouts (`timeout`, `health_timeout`)
> are **removed from the public config surface** and promoted to hard-coded
> internal defaults (`clientTimeoutDefault = 10s`, `healthTimeoutDefault =
> 2s`). The nested `kv` block uses version strings (`"v1"`/`"v2"`) rather
> than integers, matching PRD wording. Per-auth-method blocks each carry
> their own `mount_path` so the flat shared `auth.mount_path` disappears.
> The only PRD edits allowed under this closure are two additions to the
> JWT block — `audience` (string, required; mapped to the OpenBao JWT auth
> role's `bound_audiences`) and `role` (string, **optional with default
> `"broker"`**; the OpenBao JWT auth role name). Both additions are
> justified because FR-010 / R-2 already require them end-to-end and
> they cannot be inferred by the broker.
>
> **PO-fidelity clarification (R5.2, 2026-04-17).** The earlier closure
> draft mis-stated `role` as REQUIRED. Per CTO-sanctioned PRD addendum on
> AGE-275, only `audience` is REQUIRED. `role` is OPTIONAL with a
> documented default of `"broker"` — the broker picks up the default via
> Viper when the operator omits the key, so single-tenant deployments
> configure zero JWT fields beyond `key_file` + `audience`. See
> Revision History entry R5.2 in `plan.md`.

Top-level configuration struct for the OpenBao provider.

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| Address | `address` | `string` | `"http://127.0.0.1:8200"` | OpenBao server address |
| Namespace | `namespace` | `string` | `""` | **(NEW, FR-090)** OpenBao namespace applied via `api.Client.SetNamespace` when non-empty. Empty string disables namespace propagation (backwards-compatible default). |
| KV | `kv` | `KVConfig` | — | **(NEW, FR-090)** KV engine sub-block (`mount`, `version`, `path_prefix`). |
| Auth | `auth` | `AuthConfig` | — | Authentication configuration |
| TLS | `tls` | `TLSConfig` | — | TLS/mTLS configuration |

**Removed in FR-090:** `kv_mount`, `kv_version`, `path_prefix`, `timeout`,
`health_timeout` (timeouts promoted to internal constants; KV fields
pushed into nested `KVConfig`).

### KVConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| Mount | `mount` | `string` | `"secret"` | KV engine mount point |
| Version | `version` | `string` | `"v2"` | KV engine version: `"v1"` or `"v2"` (string, per PRD) |
| PathPrefix | `path_prefix` | `string` | `""` | Optional prefix prepended to logical names |

**Validation**: `version` must be one of `"v1"` / `"v2"`; `path_prefix`
validation rules from M1 remediation (no leading `/`, no trailing `/`,
no `//`, no `..`) still apply via the shared `validatePathPrefix()`
helper.

### AuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| Method | `method` | `string` | — | `"jwt"`, `"approle"`, or `"token"` (required) |
| JWT | `jwt` | `JWTAuthConfig` | — | JWT-specific settings (used when `method: "jwt"`) |
| AppRole | `approle` | `AppRoleAuthConfig` | — | AppRole-specific settings (used when `method: "approle"`) |
| Token | `token` | `TokenAuthConfig` | — | Token-specific settings (used when `method: "token"`) |

**Removed in FR-090:** shared `auth.mount_path` — each per-method block
now owns its own `mount_path` field so a single YAML file can never
ambiguously point the flat key at the wrong method block.

### JWTAuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| MountPath | `mount_path` | `string` | `"jwt"` | OpenBao JWT auth mount path |
| KeyFile | `key_file` | `string` | — | Path to PEM private key (required) |
| Algorithm | `algorithm` | `string` | `"RS256"` | Signing algorithm |
| Issuer | `issuer` | `string` | `"agentkeeper-broker"` | JWT `iss` claim |
| Audience | `audience` | `string` | `"openbao"` | **(PRD edit, FR-090)** JWT `aud` claim; must match role's `bound_audiences` |
| TTL | `ttl` | `time.Duration` | `"5m"` | JWT validity period |
| Role | `role` | `string` | `"broker"` | **(PRD edit, FR-090)** OpenBao JWT auth role name. **Optional — defaults to `"broker"` via Viper (R5.2, 2026-04-17).** Operators override only for multi-tenant deployments or when OpenBao's role name diverges from the broker's default. |

**Removed in FR-090:** `signing_key_file` (renamed to `key_file` under
the nested JWT block to match PRD wording), `subject` (not needed — the
issuer derives `sub` from `issuer` + runtime context rather than config;
eliminates a config foot-gun where operators set the claim to a value
that does not match the role's `bound_subject`).

**PRD edit justification (AGE-341 governance gate).**
`audience` and `role` are the **only two** additions to the PRD-defined
JWT schema permitted under this closure. Both are required end-to-end:

- `audience` — the OpenBao JWT auth role's `bound_audiences` field
  cannot be inferred; operators must be able to set `aud` to match.
  Without it, login returns `400 bound_audiences` and the provider is
  unusable.
- `role` — the JWT login path is `auth/{mount}/login` with a `role`
  parameter identifying which auth role to use. The broker defaults
  `role` to `"broker"` via Viper so single-tenant deployments configure
  zero JWT fields beyond `key_file` + `audience`; multi-tenant
  deployments override `role` when OpenBao's role name diverges from
  the broker's default. **Per R5.2 (2026-04-17), `role` is OPTIONAL,
  not REQUIRED — this resolves the PO-fidelity finding on AGE-343.**

No other PRD fields are added, reshaped, or renamed.

### AppRoleAuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| MountPath | `mount_path` | `string` | `"approle"` | OpenBao AppRole auth mount path |
| RoleIDFile | `role_id_file` | `string` | — | Path to role-id file (required) |
| SecretIDFile | `secret_id_file` | `string` | — | Path to secret-id file (required) |

### TokenAuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| TokenFile | `token_file` | `string` | — | Path to token file (required) |

Token auth does not use a mount path (static token lookup-self is
mount-less in OpenBao), so no `mount_path` field is present here.

### TLSConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| CA | `ca` | `TLSCA` | — | **(NEW, FR-090)** CA-material sub-block |
| Client | `client` | `TLSClient` | — | **(NEW, FR-090)** Client mTLS sub-block |
| SkipVerify | `skip_verify` | `bool` | `false` | Skip TLS verification (dev only) |

**Removed in FR-090:** flat `ca_cert_file`, `client_cert_file`,
`client_key_file`. All PEM material lives under nested sub-blocks so
cert-manager-managed `Secret` projections can be described as a single
YAML subtree.

### TLSCA

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| File | `file` | `string` | `""` | Path to CA certificate PEM |

### TLSClient

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| CertFile | `cert_file` | `string` | `""` | Path to client certificate (mTLS) |
| KeyFile | `key_file` | `string` | `""` | Path to client private key (mTLS) |

---

## Error Mapping

### New Sentinel Errors (pkg/secret/errors.go)

| Error | Triggered by |
|-------|-------------|
| `ErrProviderUnavailable` | OpenBao sealed, unreachable, degraded state, timeout |
| `ErrProviderAccessDenied` | 403 from OpenBao (policy denial, revoked token) |
| `ErrProviderInternal` | Unexpected 5xx, malformed response, SDK errors |

### Broker Error Mapping (internal/broker/service/broker.go)

| Provider Error | Broker Category | HTTP Status |
|---------------|----------------|-------------|
| `ErrProviderUnavailable` | `ErrCategoryDependencyUnavail` | 503 |
| `ErrProviderAccessDenied` | `ErrCategoryInternal` | 500 |
| `ErrProviderInternal` | `ErrCategoryInternal` | 500 |

Note: `ErrProviderAccessDenied` maps to internal (500), never exposed to
clients — backend auth details must not leak per spec FR-013.

---

## Relationships

```
cmd/secret-broker/main.go
    │
    ├── configures ──→ OpenBaoConfig
    │                      │
    │                      ├── AuthConfig ──→ JWTAuthConfig (uses JWTIssuer)
    │                      │              ──→ AppRoleAuthConfig
    │                      │              ──→ TokenAuthConfig
    │                      └── TLSConfig
    │
    ├── creates ──→ OpenBaoProvider
    │                  │
    │                  ├── uses ──→ api.Client (OpenBao SDK)
    │                  ├── uses ──→ AuthMethod (interface)
    │                  │              ├── jwtAuth ──→ JWTIssuer
    │                  │              ├── appRoleAuth
    │                  │              └── tokenAuth
    │                  ├── uses ──→ TokenLifecycleManager
    │                  │              ├── api.LifetimeWatcher
    │                  │              └── degraded state (atomic.Bool)
    │                  └── implements ──→ SecretProvider interface
    │                                     └── io.Closer (concrete type)
    │
    └── passes to ──→ BrokerService
                         └── error mapping (extended)
```
