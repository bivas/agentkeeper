# Data Model: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16

## Entities

### OpenBaoProvider

The `SecretProvider` implementation for OpenBao KV backends.

| Field | Type | Description |
|-------|------|-------------|
| client | `*api.Client` | OpenBao SDK client (base, no session headers) |
| authMethod | `AuthMethod` | Selected authentication strategy |
| lifecycle | `*TokenLifecycleManager` | Token renewal and degraded-state manager |
| kvVersion | `int` | KV engine version: 1 or 2 (default 2) |
| mountPath | `string` | KV engine mount point (e.g., `"secret"`) |
| pathPrefix | `string` | Optional prefix prepended to logical names |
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
| subject | `string` | JWT `sub` claim value (configurable service name) |
| audience | `string` | JWT `aud` claim value |
| ttl | `time.Duration` | Token validity (default 5 min) |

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

Top-level configuration struct for the OpenBao provider.

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| Address | `address` | `string` | `"http://127.0.0.1:8200"` | OpenBao server address |
| KVMount | `kv_mount` | `string` | `"secret"` | KV engine mount point |
| KVVersion | `kv_version` | `int` | `2` | KV engine version (1 or 2) |
| PathPrefix | `path_prefix` | `string` | `""` | Optional prefix for secret paths |
| Auth | `auth` | `AuthConfig` | — | Authentication configuration |
| TLS | `tls` | `TLSConfig` | — | TLS/mTLS configuration |
| Timeout | `timeout` | `time.Duration` | `"10s"` | HTTP client timeout |

### AuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| Method | `method` | `string` | — | `"jwt"`, `"approle"`, or `"token"` (required) |
| MountPath | `mount_path` | `string` | method name | Auth mount path in OpenBao |
| JWT | `jwt` | `JWTAuthConfig` | — | JWT-specific settings |
| AppRole | `approle` | `AppRoleAuthConfig` | — | AppRole-specific settings |
| Token | `token` | `TokenAuthConfig` | — | Token-specific settings |

### JWTAuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| SigningKeyFile | `signing_key_file` | `string` | — | Path to PEM private key (required) |
| Algorithm | `algorithm` | `string` | `"RS256"` | Signing algorithm |
| Issuer | `issuer` | `string` | `"agentkeeper-broker"` | JWT `iss` claim |
| Subject | `subject` | `string` | `"secret-broker"` | JWT `sub` claim |
| Audience | `audience` | `string` | `"openbao"` | JWT `aud` claim |
| TTL | `ttl` | `time.Duration` | `"5m"` | JWT validity period |
| Role | `role` | `string` | `"broker"` | OpenBao JWT auth role name |

### AppRoleAuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| RoleIDFile | `role_id_file` | `string` | — | Path to role-id file (required) |
| SecretIDFile | `secret_id_file` | `string` | — | Path to secret-id file (required) |

### TokenAuthConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| TokenFile | `token_file` | `string` | — | Path to token file (required) |

### TLSConfig

| Field | YAML Key | Type | Default | Description |
|-------|----------|------|---------|-------------|
| CACertFile | `ca_cert_file` | `string` | `""` | Path to CA certificate |
| ClientCertFile | `client_cert_file` | `string` | `""` | Path to client certificate (mTLS) |
| ClientKeyFile | `client_key_file` | `string` | `""` | Path to client private key (mTLS) |
| SkipVerify | `skip_verify` | `bool` | `false` | Skip TLS verification (dev only) |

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
