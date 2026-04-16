# Implementation Plan: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16 | **Spec**: `specs/008-openbao-provider/spec.md`
**Input**: Feature specification from `/specs/008-openbao-provider/spec.md`

**Note**: This template is filled in by the `/speckit.plan` command. See `.specify/templates/plan-template.md` for the execution workflow.

## Revision History

### R2 — Four-Reviewer Gate Remediation (2026-04-16)

The parallel four-reviewer gate (Code Reviewer [AGE-300], Codex Code Reviewer
[AGE-301], Quality Reviewer [AGE-302], CISO [AGE-303]) reported **FAIL** on the
initial implementation. Consolidated finding counts:

| Severity | Count | Source |
|----------|-------|--------|
| Critical | 7 | Code: 5 (CR1–CR5), Codex: 2 (broker-boundary E2E, US5 audit verification) |
| High | 14 | Code: 10 (HI1–HI10), Codex: 4 (5xx map, OTel wiring, Kustomize mounts, test-system RED) |
| Medium | 21 | Code: 12 (ME1–ME12), Codex: 1, Quality: 1, CISO: 2 |
| Low | 5 | Code verify-obs: 2 (V2, V5), Quality: 2, CISO: 1 |

Per CTO policy, **no finding may be deferred** — a single remediation pass must
address every finding at every severity level.

**Revision scope classification: FIX-LEVEL (no material architecture change).**

Rationale:

- No new packages, public types, or interfaces are introduced. All fixes live in
  the existing `pkg/openbao/`, `pkg/jwtissuer/`, `cmd/secret-broker/`,
  `internal/broker/`, `deploy/kustomize/secret-broker/openbao/`, and
  `tests/system/` trees.
- The `SecretProvider` and `AuthMethod` contracts remain unchanged.
- The OpenBao API contract is unchanged (path construction bug fix uses
  `path.Join` which produces the same HTTP paths on Linux/macOS).
- No new threat surface. All security fixes (CWE-316 memory hygiene,
  mount-path traversal validation, HMAC key zeroing) harden existing
  boundaries rather than expand them.
- Test strategy strengthens existing Testcontainers-based system tests to
  exercise the **broker HTTP boundary** (as the spec already requires) instead
  of stopping at the provider boundary — this is a spec-compliance fix rather
  than a test-architecture change.
- All nine architectural decisions (D-1 through D-9) remain intact and do not
  require board re-approval. The CTO's two-step LLD gate (PO re-review + board
  LLD approval) is **not** re-triggered; remediation flows straight through
  Implement → Review → Ship → Merge with only the merge-board approval needed.

Full remediation tasks are enumerated in `tasks.md` **Phase 11: Review
Remediation**. Each task is keyed to its originating finding ID (e.g., C1, H2,
M3, L1) for end-to-end traceability during the re-run of the four-reviewer gate.

### R1 — Initial LLD (2026-04-16)

Original plan (see sections below). PO PASS and board LLD approval
[a795173b](/AGE/approvals/a795173b-ed13-43d2-802d-c8c8ed93f99a) granted on
2026-04-16.

## Summary

Implement an OpenBao-backed `SecretProvider` that plugs into the existing broker
via the `SecretProvider` interface. The provider supports three auth methods
(JWT/OIDC, AppRole, static token), includes an in-process JWT issuer for
production Kubernetes deployments, manages token lifecycle with automatic renewal
and degraded-state recovery, forwards `SessionContext` headers for audit
correlation, and provides a Kustomize deployment overlay. The implementation adds
two new packages (`pkg/openbao/`, `pkg/jwtissuer/`), extends the broker's error
mapping and configuration, and includes comprehensive unit and system tests using
Testcontainers with the OpenBao Docker image.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod)
**Primary Dependencies**: existing (chi, viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + new: `github.com/openbao/openbao/api/v2`, `github.com/golang-jwt/jwt/v5`
**Storage**: OpenBao KV v2/v1 (external, network-accessed)
**Testing**: Go testing, testify, Testcontainers (`quay.io/openbao/openbao:latest`)
**Target Platform**: Linux containers on Kubernetes (also runs locally on macOS/Linux)
**Project Type**: Go microservice (secret-broker extension)
**Performance Goals**: Sub-100ms secret retrieval for local/in-cluster OpenBao (per SC-001)
**Constraints**: All auth credentials from files (FR-005), goroutine-safe (FR-014), zero key bytes in memory after loading (FR-019)
**Scale/Scope**: Single provider implementation, 7 user stories, 22 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (Principle III)**: ✅ PASS. The OpenBao provider
  lives in `pkg/openbao/` (infrastructure layer), implements the `SecretProvider`
  interface (domain contract in `pkg/secret/`), and is wired into the broker via
  `cmd/secret-broker/main.go` (application layer). The JWT issuer is a standalone
  `pkg/jwtissuer/` package with no broker dependencies. No business rules are
  embedded in the OpenBao SDK adapter.

- **Simple design (Principle II)**: ✅ PASS. The design reuses the existing
  `SecretProvider` interface without modification. New abstractions are limited
  to meaningful seams: `AuthMethod` (3 implementations selected by config),
  `TokenLifecycleManager` (wraps SDK's `LifetimeWatcher`), and `JWTIssuer`
  (encapsulates crypto operations). No speculative abstractions are introduced.

- **Interface seams (Principle IV)**: ✅ PASS. The `AuthMethod` interface enables
  testing each auth strategy in isolation and allows the provider to be
  constructed with any auth method. The `SecretProvider` interface is reused
  unchanged. `io.Closer` is implemented on the concrete type (not added to the
  interface) to avoid breaking changes.

- **Security and observability (Principle V)**: ✅ PASS. PEM key bytes zeroed
  after parsing (FR-019). All credentials from files (FR-005). SessionContext
  headers for audit correlation (FR-008). Structured logs, metrics, and traces
  for auth, renewal, retrieval, and health (FR-016). All errors handled
  explicitly with sentinel error mapping (FR-011, FR-015). Provider access-denied
  errors never exposed to clients (FR-013).

- **TDD execution order (Principle I)**: ✅ PASS. Each component has unit tests
  written before implementation. Each user story has at least one Testcontainers
  system test. Test order follows dependency graph: JWT issuer → auth methods →
  token lifecycle → provider → broker integration → system tests.

- **Toolchain (Constitution standards)**: ✅ PASS. Uses cobra, viper, zap,
  OpenTelemetry, testing+testify, golangci-lint, gofmt, goimports. All required
  make targets preserved (build, test, test-unit, test-system, lint, fmt,
  vulncheck, all).

## Project Structure

### Documentation (this feature)

```text
specs/008-openbao-provider/
├── plan.md              # This file
├── research.md          # Phase 0: research findings
├── data-model.md        # Phase 1: entity definitions
├── quickstart.md        # Phase 1: development quickstart
├── contracts/           # Phase 1: interface contracts
│   ├── provider-interface.md
│   ├── auth-method.md
│   ├── jwt-issuer.md
│   └── broker-config.md
└── tasks.md             # Phase 2 output (created by /speckit.tasks)
```

### Source Code (repository root)

```text
pkg/jwtissuer/
├── issuer.go                  # JWT signing with RS256/ES256/HS256
├── issuer_test.go             # Unit tests for issuer
├── config.go                  # Issuer configuration struct
└── config_test.go             # Config validation tests

pkg/openbao/
├── provider.go                # OpenBaoProvider implementing SecretProvider
├── provider_test.go           # Unit tests for provider
├── auth.go                    # AuthMethod interface + 3 implementations
├── auth_test.go               # Unit tests for auth methods
├── token_lifecycle.go         # Token renewal + degraded-state manager
├── token_lifecycle_test.go    # Unit tests for lifecycle manager
├── config.go                  # OpenBaoConfig, AuthConfig, TLSConfig structs
├── config_test.go             # Config validation tests
├── otel.go                    # OpenBao-specific OTel instrumentation
├── options.go                 # Functional options for provider construction
└── path_resolver.go           # Logical name → OpenBao path resolution

pkg/secret/
└── errors.go                  # MODIFIED: +3 new sentinel errors

internal/broker/service/
└── broker.go                  # MODIFIED: extended error mapping for new errors

cmd/secret-broker/
├── config.go                  # MODIFIED: +OpenBaoConfig in ProviderConfig + defaults
└── main.go                    # MODIFIED: +openbao provider construction + io.Closer shutdown

test/system/
└── openbao_provider_test.go   # Testcontainers system tests (all 7 user stories)

deploy/kustomize/secret-broker/openbao/
├── kustomization.yaml         # Overlay extending base
├── configmap.yaml             # OpenBao-specific config
├── secret.yaml                # JWT signing key, TLS certs (placeholder)
└── networkpolicy.yaml         # OpenBao egress policy
```

**Structure Decision**: Two new packages under `pkg/` following the existing
convention. `pkg/openbao/` isolates the `openbao/api/v2` dependency from the
rest of the codebase. `pkg/jwtissuer/` is a standalone utility usable by other
services. Existing files are modified in place (errors, broker service, config,
main). System tests co-locate with existing tests in `test/system/`.

## Complexity Tracking

> No Constitution Check violations to justify.

| Decision | Justification |
|----------|---------------|
| Separate `pkg/jwtissuer/` package | JWT signing is reusable beyond OpenBao auth; decouples crypto from provider logic. Simpler alternative (inline in auth.go) rejected because the issuer has its own test surface and configuration. |
| `AuthMethod` interface with 3 implementations | Config-selected strategy pattern matches spec requirement for 3 auth methods. Simpler alternative (switch in Login) rejected because each method has distinct credential handling, error paths, and test needs. |
| `TokenLifecycleManager` wrapper | Adds degraded-state tracking, metrics, and re-authentication on top of SDK's `LifetimeWatcher`. Simpler alternative (use LifetimeWatcher directly) rejected because the SDK does not handle re-auth or degraded-state signaling. |

## Key Architectural Decisions

### D-1: Package Placement

The OpenBao provider lives in `pkg/openbao/` rather than `pkg/secret/` to
prevent `openbao/api/v2` from becoming a transitive dependency of every package
that imports `pkg/secret/`. This follows the existing pattern where the file
provider is in `pkg/secret/` because it has no external dependencies.

### D-2: io.Closer Without Interface Change

The `OpenBaoProvider` concrete type implements `io.Closer` for token lifecycle
cleanup. The `SecretProvider` interface is NOT modified. The broker's `main.go`
uses a type assertion at shutdown:

```go
if closer, ok := provider.(io.Closer); ok {
    _ = closer.Close()
}
```

This avoids a breaking change to the interface while ensuring graceful shutdown.

### D-3: JWT Library Choice

Use `github.com/golang-jwt/jwt/v5` for JWT construction rather than building
JWTs by hand. This is the de facto standard Go JWT library, handles header
encoding, claim serialization, and signature computation correctly, and supports
all three required algorithms (RS256, ES256, HS256).

### D-4: Per-Request Client Cloning for SessionContext

When `SessionContext` is present in the request context, the provider creates a
shallow clone of the `api.Client` with the three `X-Agentkeeper-*` headers set.
When absent, the base client is used directly. This ensures:
- No race conditions from concurrent goroutines modifying shared client headers
- Zero overhead for non-MCP requests
- Clean separation between session-scoped and global client state

### D-5: OpenBao Docker Image for System Tests

System tests use `quay.io/openbao/openbao:latest` with `testcontainers.GenericContainer`.
No dedicated Testcontainers module exists for OpenBao. The container starts in dev mode
for most tests; seal/unseal tests use the CLI inside the container.

### D-6: Error Mapping Strategy

New sentinel errors in `pkg/secret/errors.go` maintain the existing pattern of
provider-agnostic errors. The broker's error mapping in `internal/broker/service/broker.go`
is extended with three new `errors.Is()` checks before the existing catch-all.
Order matters: `ErrProviderUnavailable` → 503, `ErrProviderAccessDenied` → 500,
`ErrProviderInternal` → 500, then existing catch-all → 500.

### D-7: Configuration Convention

OpenBao config nests under `provider.openbao` in the YAML. When
`provider.type: "openbao"`, the broker reads `provider.openbao.*` fields. When
`provider.type: "file"`, the `openbao` sub-struct is ignored. This follows
viper's hierarchical config model and supports env overrides via
`AGENTKEEPER_PROVIDER_OPENBAO_*` prefix.

### D-8: Kustomize Overlay

The OpenBao overlay extends `../../base` (shared deployment base) and
`../base` (broker base). It replaces the ConfigMap with OpenBao-specific
provider configuration, adds a Secret resource for JWT signing keys and TLS
certificates, and adds an egress NetworkPolicy allowing traffic to the OpenBao
service.

### D-9: Token Lifecycle Manager Design

The `TokenLifecycleManager` runs a single background goroutine that:
1. Creates an `api.LifetimeWatcher` for the current token
2. Listens on the watcher's `DoneCh()` and `RenewCh()` channels
3. On successful renewal: logs + emits metric
4. On renewal failure: attempts re-auth via `AuthMethod.Login()`
5. On re-auth success: sets new token, creates new watcher, transitions to healthy
6. On re-auth failure: sets `degraded` flag (atomic.Bool), logs critical error
7. On context cancellation: stops the watcher gracefully

The `degraded` flag is checked at the top of every `Get()` call. When true,
`Get()` returns `ErrProviderUnavailable` immediately without contacting OpenBao.

## Post-Design Constitution Re-Check

- **Layer boundaries**: ✅ `pkg/openbao/` (infra) → `pkg/secret/` (domain) → `internal/broker/` (app) → `cmd/` (entry). No layer violations.
- **Simple design**: ✅ Three new types (`AuthMethod`, `TokenLifecycleManager`, `JWTIssuer`) each serve a concrete, tested purpose. No YAGNI violations.
- **Interface seams**: ✅ `AuthMethod` enables isolated testing. `SecretProvider` unchanged. `io.Closer` on concrete type only.
- **Security**: ✅ Key zeroing, file-only credentials, audit headers, explicit error mapping, no credential leakage to clients.
- **TDD**: ✅ Test order follows dependency graph. Every user story has a system test. Unit tests precede implementation.
- **Toolchain**: ✅ All make targets pass. `govulncheck` validates new dependency.

---

## Remediation Addendum (R2)

The four-reviewer gate produced 7 Critical, 14 High, 21 Medium, and 5 Low
findings. They are grouped below by remediation theme. Each theme lists the
originating finding IDs; the actionable per-finding tasks are enumerated in
`tasks.md` Phase 11.

### Theme 1 — API Path Correctness

OpenBao login paths are built with `filepath.Join`, which produces OS-native
separators. Fix: use `path.Join` and add `MountPath` traversal validation.

- Findings: **C1**, **L1** (CISO), Quality **L1**

### Theme 2 — HTTP Header Propagation for SessionContext

`clientForContext` currently replaces headers via `SetHeaders(hdrs)`. Fix:
merge existing client headers with session headers so future base-client
headers are not silently dropped.

- Findings: **C2**

### Theme 3 — Token Lifecycle Safety

Watcher goroutine is not joined after `Stop()`; `retryReauth` logs
`zap.Error(nil)` with no context; the fixed 2-second retry interval creates
thundering-herd pressure on a recovering server. Fix: wait for goroutine
completion, provide meaningful retry-context logs, switch to exponential
backoff with jitter (cap 60s), and remove the dead error return from
`NewTokenLifecycleManager`.

- Findings: **C3**, **H6**, **M2** (Quality M1), **ME5**

### Theme 4 — Auth Method Unit Coverage (Security-Critical)

`Login()` on `jwtAuth`, `appRoleAuth`, and `tokenAuth` currently has **zero**
unit test coverage — these are the primary credential flows. Fix: add
comprehensive `Login()` tests per method including TTL/renewable JSON parsing
branches, credential-file I/O errors, and failure modes.

- Findings: **C4**, **H12**

### Theme 5 — Degraded-Lifecycle Unit Coverage

The `IsDegraded()` → `ErrProviderUnavailable` short-circuit in `Get()` is
untested; `Provider.Close()` has no unit test; path traversal within prefix is
not covered. Fix: add unit tests for all three paths.

- Findings: **C5**, **H13**, **H14**

### Theme 6 — Broker-Boundary End-to-End System Tests

Current system tests for US1, US2, US3, US4, US6, and US7 stop at the
provider boundary. The spec (US1 AC, SC-006, T019 etc.) requires end-to-end
tests that start the broker HTTP server, issue requests against the broker's
endpoints, and assert broker-level responses. Fix: refactor the six affected
system-test files to boot the broker, hit its HTTP API, and assert on the
broker response payloads. Reuse the existing Testcontainers OpenBao helper.

- Findings: **C6**

### Theme 7 — US5 Audit Log Verification

Current US5 system test proxies header injection via a fake OpenBao handler.
Spec (FR-008, SC-005) requires verifying the `X-Agentkeeper-*` headers appear
in the OpenBao audit log. Fix: enable OpenBao file audit device in the
Testcontainers helper, exec `bao audit enable`, then grep the in-container
audit log for the expected header fields.

- Findings: **C7**

### Theme 8 — Error Mapping Compliance

`mapError` maps only HTTP 503 → `ErrProviderUnavailable`; other 5xx and
"sealed"/timeout conditions fall through to `ErrProviderInternal`. FR-011 and
FR-013 require: `5xx / sealed / timeout → ErrProviderUnavailable`, and
`4xx → ErrProviderAccessDenied` or `ErrProviderInternal` (never exposing raw
upstream errors). Fix: expand the mapping and wrap upstream SDK errors via
`%w` (not `%v`) for inspectable debugging without leaking to clients.

- Findings: **H1**, **ME7**

### Theme 9 — OTel Wiring

`main.go` constructs the OpenBao provider with only `WithLogger`; the six
OpenBao metrics and tracing spans fall back to no-op. Fix: pass
`openbao.WithMeterProvider(otel.GetMeterProvider())` and
`openbao.WithTracerProvider(otel.GetTracerProvider())`; log OTel meter
creation errors in `pkg/openbao/otel.go`; record errors and set span status
in `provider.Get`.

- Findings: **H2**, **ME1**, **ME3**

### Theme 10 — Kustomize Overlay Completeness

`deploy/kustomize/secret-broker/openbao/` declares the ConfigMap, Secret, and
NetworkPolicy resources but never mounts the JWT signing key and TLS CA
secrets into the base Deployment. Fix: extend the kustomization with a
Deployment patch that adds `spec.template.spec.volumes` and
`containers[*].volumeMounts` for `secret-broker-openbao-tls` and
`secret-broker-openbao` Secrets at the paths the broker config expects
(`/etc/secret-broker/openbao/signing-key.pem`,
`/etc/secret-broker/openbao/ca.crt`).

- Findings: **H3**

### Theme 11 — Red Make Gates

`make test-system` currently fails on three tests in other feature areas
(`TestUS5_NoSessionContext_NoHeaders`, `TestUS5_SessionExpiry_SweepNoopWhenNoneExpired`,
`TestUS7_HealthEndpoint_ProviderBaseDirInaccessible`). SC-007 and T052
require all system tests to pass. Fix: diagnose and repair these three
tests; `make test-system` must be fully green before four-reviewer re-run.

- Findings: **H4**

### Theme 12 — Logging & Shutdown Hygiene

- Silent TTL parse failure in `tokenAuth.Login` causes the lifecycle manager
  to skip renewal (**H5**)
- `cfg.Validate()` error not wrapped with `openbao:` prefix (**H7**)
- Invalid log level downgrades silently to Info without operator warning
  (**H10**)
- Shutdown error aggregation overwrites earlier errors instead of using
  `errors.Join` (**H11**)
- `identitySource.Close()` error discarded silently (**ME8**)

Fix: surface all operator errors; aggregate via `errors.Join`.

### Theme 13 — JWT Issuer Hygiene

- Test-only `GenerateRSAKeyPEM`/`GenerateECDSAKeyPEM` exported from
  production `pkg/jwtissuer/issuer.go` (**H8**) — move to a `testing`
  subpackage or `_test.go` helper
- HMAC working-key copy (`iss.hmacKey`) persists for the Issuer lifetime
  (**H9**) — zero on Close
- `pem.Decode`'s `block.Bytes` DER buffer not zeroed after `x509.Parse*`
  (**M4** / CISO M2, CWE-316) — add `defer zeroBytes(block.Bytes)`
- Config defaults documented in comments but not applied in package
  `Validate()` (**ME9**, **V5**) — apply defaults in the package, not only at
  the Viper layer

### Theme 14 — Credential Memory Hygiene

`readTrimmedFile` reads AppRole `role_id`, `secret_id`, and static `token`
from disk but never zeros the `[]byte` buffer (**M3** / CISO M1, CWE-316).
Fix: `defer zeroBytes(data)` before the trimmed-string conversion.

### Theme 15 — Health Timeout Configurability

Provider health hardcodes a 5-second timeout while the broker operates a
2-second aggregate health budget (**M1** — Codex). Fix: accept the health
timeout from broker-provided config or reduce the default to fit the 2s
budget.

### Theme 16 — mTLS Consistency

TLS config accepts `ClientCertFile` without `ClientKeyFile` at config time,
failing only at TLS handshake (**ME2**). Fix: enforce mTLS consistency in
`Validate()` — require both or neither.

### Theme 17 — Constants & Canonicalization

- Provider name hardcoded as `"openbao"` in multiple sites (**ME4**)
- Magic timeouts (health 5s, reauth 10s, HMAC min 32 bytes) scattered across
  files (**ME6**)
- Supported auth methods duplicated in `config.Validate()` and
  `NewAuthMethod()` (**ME10**)

Fix: centralize to package-level constants; deduplicate auth-method list.

### Theme 18 — Test Flake Reduction

`token_lifecycle_test.go` uses `time.Sleep` and wall-clock timing (6s, 30s)
(**ME11**). Fix: inject a fake clock or use channel-driven synchronization.

### Theme 19 — Missing Edge-Case Tests

- `Get` when KV returns nil data map (**ME12**)
- US6 AC-3 health with revoked/expired token (**V3**)
- US7 AC-3 proactive renewal before expiry (**V4** / **L4**) — add
  deterministic test via fake clock or document explicit deferral rationale

### Theme 20 — Code-Placement Polish

- `io.Closer` type assertion currently inside a case block instead of on the
  `provider` variable (**L3** / **V2**)
- Stale `verifyAuditEvent` comment in `tests/system/openbao_helpers_test.go`
  describes a function that is actually `verifySecretMetadata`
  (**L2** / Quality L2)

### Post-Remediation Gate

After all Phase 11 tasks complete, the local gate must be fully green
(`make fmt && make lint && make test-unit && make test-system &&
make vulncheck`) before the Task Owner re-runs the parallel four-reviewer
gate. A single finding at any severity from any of the four reviewers on the
re-run blocks the pipeline again and triggers a further `/speckit-plan`
revision per CTO policy.
