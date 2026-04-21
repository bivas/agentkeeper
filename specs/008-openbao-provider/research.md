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

**JWT claims** (post-FR-090 — AGE-341 closure):
- `iss`: `"agentkeeper-broker"` (configurable via `auth.jwt.issuer`)
- `sub`: **derived** at issue time as `"<issuer>/<role>"` (e.g.,
  `"agentkeeper-broker/broker"` for the defaults). The pre-closure
  configurable `subject` key was removed under FR-090 to eliminate a
  foot-gun where operators could set `sub` to a value that did not
  match OpenBao's `bound_subject` and get a confusing 400 at login
  time. See `contracts/auth-method.md` §Login flow and
  `contracts/jwt-issuer.md` §Payload for the canonical claim set.
- `aud`: matches OpenBao JWT auth role's `bound_audiences` (sourced
  from `auth.jwt.audience`; required under FR-090)
- `iat`, `exp`: current time and TTL (default 5 min; `auth.jwt.ttl`)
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

**Decision**: Use `ghcr.io/openbao/openbao:latest` Docker image with
Testcontainers generic container API (no dedicated module exists).

> **Revised under AGE-341 / Closure / FR-101.** The pull source was
> previously `quay.io/openbao/openbao:latest`. Per the OpenBao project's
> registry consolidation, `quay.io` is no longer the primary distribution
> channel and has shown elevated rate-limiting and pull-through caching
> gaps for CI. GHCR (`ghcr.io/openbao/openbao`) is the new canonical
> source. The test helper `tests/system/openbao_helpers_test.go` carries
> an inline comment pointing back to FR-101 / AGE-341 so future readers
> understand why the registry differs from older OpenBao snippets.

**Rationale**: OpenBao publishes official images to GHCR. There is no
dedicated `testcontainers-go/modules/openbao` module, so we use
`testcontainers.GenericContainer` with custom startup configuration.

**Container setup pattern**:
```go
req := testcontainers.ContainerRequest{
    // FR-101 (AGE-341 closure): use ghcr.io — quay.io is no longer
    // the canonical OpenBao distribution channel.
    Image:        "ghcr.io/openbao/openbao:latest",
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

**Config mapping** (post-FR-090 nested schema; previously flat `ca_cert_file`
/ `client_cert_file` / `client_key_file` keys are removed):
```yaml
openbao:
  tls:
    ca:
      file: "/etc/agentkeeper/tls/ca.crt"              # → TLSConfig.CA.File
    client:
      cert_file: "/etc/agentkeeper/tls/tls.crt"         # → TLSConfig.Client.CertFile
      key_file: "/etc/agentkeeper/tls/tls.key"          # → TLSConfig.Client.KeyFile
    skip_verify: false                                  # → TLSConfig.SkipVerify
```

---

## R-9: cert-manager as Overlay Prerequisite (FR-104 / FR-105, AGE-341 closure)

**Decision**: Declare **cert-manager ≥ v1.13** as a prerequisite for the
`deploy/kustomize/secret-broker/overlays/openbao` overlay. The overlay
ships a `certmanager.yaml` manifest that declares a `Certificate` for
the broker's JWT signing key and a `Certificate` for mTLS client
material, plus `Issuer` / `ClusterIssuer` samples the operator can copy
into their cluster.

**Rationale**: FR-104 and FR-105 close the "operator has to hand-roll
PEM generation" gap left by R1–R5. cert-manager is the de-facto
Kubernetes certificate-management primitive (CNCF graduated, ≥ v1.13
ships stable `spec.privateKey.encoding: PKCS1` for RSA keys the broker
needs for RS256). Requiring it as a prereq is consistent with how
Istio, Linkerd, and Paperclip's own control-plane services already
ship. The overlay is deploy- and docs-only — no `pkg/openbao/*` Go
code changes accompany the cert-manager integration.

**`Secret` names and ConfigMap mapping** (documented in
`deploy/kustomize/secret-broker/overlays/openbao/README.md`):

| cert-manager `Certificate` / `Secret` (same name; cert-manager projects `spec.secretName` == `metadata.name`) | Consumer in broker ConfigMap |
|-----------------------|------------------------------|
| `broker-jwt-signing-key` | `provider.openbao.auth.jwt.key_file: /etc/agentkeeper/openbao/signing-key.pem` (projected via `volumeMounts`) |
| `broker-openbao-client` | `provider.openbao.tls.client.cert_file`, `.tls.client.key_file`, `.tls.ca.file` (projected as a three-file volume) |

**Prerequisites stanza** (prepended to `quickstart.md`):

> **Prerequisites (AGE-341 / FR-104, FR-105).**
> - Kubernetes ≥ 1.27
> - cert-manager ≥ v1.13 installed cluster-wide with at least one
>   `ClusterIssuer` (or a namespace-scoped `Issuer`) the operator can
>   reference from the `Certificate` manifests shipped in the
>   `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml`
>   overlay.

**Alternatives considered**:
- Ship raw `Secret` stubs the operator fills in: Rejected — reintroduces
  the "copy/paste a private key into a YAML file" anti-pattern FR-005
  already forbids.
- Bake `cert-manager` chart into the overlay via `helmCharts`: Rejected
  — Kustomize's `helmCharts` field is experimental; prerequisite model
  keeps the overlay declarative and Flux/Argo-friendly.

---

## R-10: OpenBao Namespace Propagation (FR-090 top-level `namespace`)

**Decision**: Add a top-level `namespace` field to `OpenBaoConfig`.
When non-empty, `pkg/openbao/provider.go` calls
`client.SetNamespace(ns)` during provider construction so every
subsequent SDK call carries the `X-Vault-Namespace` header.

**Rationale**: Customers running OpenBao in a Vault-Enterprise-compatible
namespace (`admin/prod/secret-broker`, etc.) previously had no way to
route requests through the namespace boundary — the broker always hit
the root namespace. The field is opt-in (empty string = no namespace
header), so existing deployments are unaffected.

**Interaction with per-request header cloning (R-6)**: `SetNamespace`
is set on the base client once at construction. The per-request clone
used for `SessionContext` header propagation inherits the namespace
header automatically because `client.CloneWithHeaders()` starts from
the base client's header snapshot.

**Alternatives considered**:
- Per-request namespace override: Rejected — no requirement for
  per-request namespace switching; single-tenant-per-provider model
  keeps the auth token's policy surface predictable.
- Prefix the namespace onto `path_prefix`: Rejected — path prefixes and
  namespaces are semantically different in OpenBao (namespace isolates
  mounts; path prefix is a string concat inside a mount), and conflating
  them would break path-resolver unit tests.

---

## R-11: Token-Renewal Error Observability (FR-041)

**Decision**: Add a dedicated OTel `metric.Int64Counter`
`openbao_token_renewal_errors_total` to the `otelInstrumentation` struct
in `pkg/openbao/otel.go` and increment it from `retryReauth` on every
failed re-authentication attempt, attributed with a `reason` string
label drawn from a **fixed 6-bucket enum** aligned with
`plan.md` §Closure (AGE-341 / AGE-342) Addendum → FR-041:
`"renew_self_failed"`, `"reauth_login_failed"`, `"empty_client_token"`,
`"lookup_self_failed"`, `"context_cancelled"`, `"backoff_exhausted"`.

**Rationale**: The existing `renewalTotal` counter tracks successful
and failed renewals but does not distinguish *why* a renewal failed.
Operators running OpenBao at scale need to page on
`"reauth_login_failed"` (OpenBao unavailable or policy revoked) but
can tolerate a burst of `"context_cancelled"` (shutdown in progress).
A reason-attributed counter makes this queryable without grepping
logs.

**Label enum taxonomy (binding — must match plan.md FR-041 addendum
byte-for-byte)**:

| `reason`                 | When recorded |
|--------------------------|---------------|
| `"renew_self_failed"`    | `client.Auth().Token().RenewSelf(...)` returned an error (network, 5xx, or explicit deny) before falling through to re-auth. |
| `"reauth_login_failed"`  | Fallback `authMethod.Login(...)` returned an error (login rejected by OpenBao, file not readable, JWT sign failure). |
| `"empty_client_token"`   | Login returned a `*api.Secret` whose `ClientToken` was empty (Theme 43 defensive guard hit). |
| `"lookup_self_failed"`   | `tokenAuth.Login` lookup-self validation failed (Theme 44 defensive guard hit). |
| `"context_cancelled"`    | Parent context cancelled while retry loop was in flight (program shutdown). Recorded **once** per cancel, not per retry attempt. |
| `"backoff_exhausted"`    | Theme 6 exponential-backoff loop exhausted all attempts without a successful renewal/re-auth. Recorded **once** at the final give-up point. |

The pre-closure 5-bucket enum (`login_failed`, `empty_token`,
`empty_auth`, `context_cancelled`, `other`) is superseded by the
6-bucket form above as of Closure R5.1; the 6-bucket form is the
canonical shape for all downstream alerts and dashboards. The old
`capturedReason` local in `retryReauth` will be updated
1-for-1 (`login_failed` → `reauth_login_failed`, `empty_auth` →
`reauth_login_failed` rolled into the login-failure bucket,
`empty_token` → `empty_client_token`, etc.) and the generic
`"other"` bucket is removed — any leftover path must be explicitly
bucketed or `retryReauth` refuses to record the counter (bug gate).

**Cardinality**: Reason is a 6-value enum — well under OTel's
1000-label ceiling even aggregated across dozens of replicas.

**Alternatives considered**:
- Promote `renewalTotal` to carry the reason attribute: Rejected —
  the success path shares that counter, and overloading it would make
  the label set inconsistent (`reason: "success"` is awkward).
- Emit error reasons only as structured log fields: Rejected — logs
  are already there; FR-016 requires first-class metrics-side
  observability, and Prometheus `sum by (reason)` is the canonical
  alerting surface.
- Keep the 5-bucket enum from the pre-closure research draft:
  Rejected — the 5-bucket form collapses `RenewSelf` failures into
  `login_failed` alongside `Login` failures, which prevents
  operators from distinguishing "renewal drift" (recoverable via
  re-auth) from "auth-method death" (page-worthy). The 6-bucket
  form also adds `"backoff_exhausted"` so dashboards can surface
  permanent give-ups without mining logs.
