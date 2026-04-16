# Research: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16

## R-1: OpenBao Go API v2 SDK

**Decision**: Use `github.com/openbao/openbao/api/v2` as the client library.

**Rationale**: This is the official Go SDK for OpenBao. It provides:
- `api.Client` for HTTP communication with configurable TLS
- `api.KVv2(mount)` / `api.KVv1(mount)` helpers for KV engine operations
- `api.Auth().Login(ctx, authMethod)` for pluggable authentication
- `api.LifetimeWatcher` for automatic token renewal with channel-based notifications
- Built-in retry, redirect handling, and rate limiting

**Alternatives considered**:
- Raw HTTP client: Rejected — reimplements path construction, error parsing, token
  lifecycle, and TLS configuration that the SDK handles correctly
- HashiCorp Vault SDK: Rejected — OpenBao forked from Vault and maintains its own
  SDK with divergent features; mixing SDKs risks compatibility issues

**Key API patterns**:
```go
config := api.DefaultConfig()
config.Address = "https://openbao.example.com:8200"
client, err := api.NewClient(config)

// KV v2 read
kv := client.KVv2("secret")
secret, err := kv.Get(ctx, "my-secret")
value := secret.Data["data"]

// KV v1 read
resp, err := client.Logical().ReadWithContext(ctx, "kv/my-secret")
value := resp.Data["value"]
```

**Dependency impact (OQ-2)**: The `openbao/api/v2` module pulls in HTTP, TLS,
and JSON dependencies. These largely overlap with the existing dependency tree.
`govulncheck` must be run after adding the dependency to validate no known
vulnerabilities exist. The OpenBao provider will live in `pkg/openbao/` to
isolate the dependency from `pkg/secret/`.

---

## R-2: JWT Auth Method with In-Process Signing

**Decision**: Implement an in-process JWT issuer in `pkg/jwtissuer/` that signs
short-lived JWTs using Go stdlib `crypto/*` packages. Present the signed JWT to
OpenBao's `/auth/jwt/login` endpoint.

**Rationale**: In production Kubernetes, distributing OpenBao tokens or AppRole
secrets to every broker replica is fragile. A cert-manager-managed signing key
per namespace provides a stateless, rotatable credential model. The broker signs
a JWT at startup and renewal time, and OpenBao validates the signature against
pre-configured public keys.

**Alternatives considered**:
- External OIDC provider: Rejected — adds deployment complexity; the broker is
  a single-service consumer, not part of a broader OIDC ecosystem
- Kubernetes service account tokens: Rejected — ties auth to K8s; doesn't work
  for non-K8s deployments

**JWT claims**:
- `iss`: `"agentkeeper-broker"` (configurable)
- `sub`: configurable service identity (e.g., `"secret-broker-prod"`)
- `aud`: matches OpenBao JWT auth role's `bound_audiences`
- `iat`, `exp`: current time and TTL (default 5 min)
- `jti`: unique ID per token (`google/uuid`)

**Supported algorithms**:
- RS256 (default): RSA PKCS#1 v1.5, PEM-encoded private key
- ES256: ECDSA P-256, PEM-encoded private key
- HS256: Symmetric HMAC, raw key file (dev/test only)

**OpenBao JWT auth mount configuration** (pre-provisioned):
```
bao write auth/jwt/config \
  jwt_validation_pubkeys=@/path/to/public.pem \
  bound_issuer="agentkeeper-broker"

bao write auth/jwt/role/broker-role \
  role_type="jwt" \
  bound_audiences="openbao" \
  user_claim="sub" \
  policies="broker-policy" \
  ttl="15m"
```

---

## R-3: AppRole Auth Method

**Decision**: Use `openbao/api/auth/approle/v2` package or direct
`/auth/approle/login` API call with role-id and secret-id read from files.

**Rationale**: AppRole is the standard auth method for CI/automation where PKI
infrastructure may not be available. Reading credentials from files follows the
same pattern as JWT key file loading and aligns with FR-005 (no inline
credentials).

**Login flow**:
1. Read `role_id` from configured file path
2. Read `secret_id` from configured file path
3. POST to `/auth/approle/login` with both credentials
4. Receive client token in response

---

## R-4: Token Lifecycle and Automatic Renewal

**Decision**: Use OpenBao SDK's `api.LifetimeWatcher` for token renewal, wrapped
in a `TokenLifecycleManager` that manages degraded-state transitions.

**Rationale**: The `LifetimeWatcher` handles renewal timing, jitter, and
backoff. The wrapper adds:
- Degraded state tracking (healthy → degraded → re-authenticated)
- Metrics emission (renewal success/failure, time-to-expiry)
- Re-authentication when renewal fails (token expired or revoked)
- Graceful shutdown with context cancellation

**State machine**:
```
healthy ─── renewal_failure ──→ degraded
   ↑                              │
   └── re-auth_success ───────────┘
   
degraded ─── Get() called ──→ returns ErrProviderUnavailable
```

**Renewal trigger**: At 2/3 of token TTL (LifetimeWatcher default). If renewal
fails, attempt re-authentication using the original auth method. If
re-authentication also fails, enter degraded state.

---

## R-5: Testcontainers for OpenBao (OQ-3)

**Decision**: Use `quay.io/openbao/openbao:latest` Docker image with
Testcontainers generic container API (no dedicated module exists).

**Rationale**: OpenBao publishes official images to `quay.io`. There is no
dedicated `testcontainers-go/modules/openbao` module, so we use
`testcontainers.GenericContainer` with custom startup configuration.

**Container setup pattern**:
```go
req := testcontainers.ContainerRequest{
    Image:        "quay.io/openbao/openbao:latest",
    ExposedPorts: []string{"8200/tcp"},
    Env: map[string]string{
        "BAO_DEV_ROOT_TOKEN_ID": "test-root-token",
    },
    Cmd:        []string{"server", "-dev"},
    WaitingFor: wait.ForHTTP("/v1/sys/health").WithPort("8200"),
}
```

**Seal/unseal testing reliability**: OpenBao seal operations in containers may
take a few seconds. System tests for degraded state (US-7) must include:
- Retry loops with exponential backoff for seal confirmation
- Timeout guards (10s max wait for state transition)
- Health endpoint polling after seal/unseal commands
- The `bao operator seal` CLI runs inside the container via `Exec()`

---

## R-6: SessionContext Header Propagation

**Decision**: Create a per-request `api.Client` clone with custom headers set
via `client.SetHeaders()` when `SessionContext` is present in the context.

**Rationale**: The OpenBao SDK's `api.Client` supports request-scoped headers.
When a `SessionContext` is present (MCP mode), the provider clones the client
and sets `X-Agentkeeper-Client-ID`, `X-Agentkeeper-Session-ID`, and
`X-Agentkeeper-Correlation-ID` headers. When absent (HTTP bearer mode), the
base client is used without custom headers.

**Alternatives considered**:
- Global middleware on the HTTP transport: Rejected — request headers must vary
  per-request based on context, not be global
- Custom `http.RoundTripper`: Rejected — adds complexity; `SetHeaders()` is
  simpler and explicitly supported by the SDK

**Implementation**: Use `client.CloneWithHeaders()` (or set headers on a cloned
client per-request) to avoid race conditions in concurrent access.

---

## R-7: OpenBao Path Resolution

**Decision**: Map logical names to OpenBao paths using:
`{mount}/{prefix}/{logical-name}` where mount and prefix are configurable.

**Rationale**: OpenBao KV paths follow `mount/data/path` (v2) or `mount/path`
(v1). The SDK's `KVv2(mount).Get(ctx, path)` handles the `data/` prefix
internally. The provider constructs the path as `{prefix}/{logical-name}` and
passes it to the SDK.

**Additional path validation** (per spec assumption): After `ValidateName()`
passes, the provider additionally validates the resolved path does not begin
with `/`, does not contain `//`, and does not end with `/`. These rules are
already covered by `ValidateName()` in `pkg/secret/name.go`.

---

## R-8: TLS/mTLS Configuration

**Decision**: Use `api.TLSConfig` from the OpenBao SDK for TLS configuration.

**Rationale**: The SDK's `api.Config` accepts a `TLSConfig` struct with fields
for CA cert, client cert, client key, and insecure skip verify. This maps
directly to the spec's FR-010.

**Config mapping**:
```yaml
openbao:
  tls:
    ca_cert_file: "/etc/agentkeeper/tls/ca.crt"       # → TLSConfig.CACert
    client_cert_file: "/etc/agentkeeper/tls/tls.crt"   # → TLSConfig.ClientCert
    client_key_file: "/etc/agentkeeper/tls/tls.key"    # → TLSConfig.ClientKey
    skip_verify: false                                  # → TLSConfig.Insecure
```
