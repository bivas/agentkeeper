# Implementation Plan: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16 | **Spec**: `specs/008-openbao-provider/spec.md`
**Input**: Feature specification from `/specs/008-openbao-provider/spec.md`

**Note**: This template is filled in by the `/speckit.plan` command. See `.specify/templates/plan-template.md` for the execution workflow.

## Revision History

### R3 — Second Four-Reviewer Gate Remediation (2026-04-16)

After R2 remediation landed as commit `4198c88`, the four-reviewer gate re-ran
(Code Reviewer [AGE-306], Codex Code Reviewer [AGE-307], Quality Reviewer
[AGE-308], CISO [AGE-309]) and reported **FAIL** with two new finding streams.
Consolidated R2 finding counts:

| Severity | Count | Source |
|----------|-------|--------|
| Critical | 2 | Quality: 2 git-hygiene (commits `cd15b48`, `575814a` missing `Co-Authored-By` trailer) |
| High | 7 | Codex: 4 broker-boundary E2E verify gaps (R2-H1–H4), 1 `kv_mount` error-mapping contract (R2-H5), 1 Makefile/CI gate tooling + system-test flake (R2-H6), 1 US7 token-revocation review cross-ref (R2-H7) |
| Medium | 1 | Codex: degraded-state `Get()` short-circuits before OTel span/metric (R2-M1) |
| Low | 0 | — |

Code Reviewer R2 and CISO R2 reported **PASS** with zero findings — all R1 Code
and Security fixes landed cleanly. R3 remediation is scoped to the delta
flagged by Codex (verify + review) and Quality (git hygiene).

Per CTO zero-deferral policy, **no finding may be deferred** — a single
remediation pass must address every R2 finding at every severity.

**Revision scope classification: FIX-LEVEL (no material architecture change).**

Rationale:

- **R2-H1–H4 are fix-level expansions of the existing broker-boundary E2E
  suite** (`tests/system/us_openbao_broker_boundary_test.go`) introduced in
  T059. No new test infrastructure, helpers, or packages are required — the
  existing pattern (start broker → hit HTTP API → assert on broker response)
  is expanded to cover the missing US1/US2/US5/US6/US7 scenarios. This is
  spec-compliance follow-through on T019, T035, T039, T042, T052, not a
  test-architecture rework.
- **R2-H5 is a mapping-rule refinement, not an arch change.** The fix is
  confined to `pkg/openbao/provider.go:mapError` (and `Health`) and adds a
  single mapping rule "mount-not-found → `ErrProviderUnavailable` with
  operator-visible reason" in place of the current "404 → `ErrNotFound`"
  fall-through when the OpenBao body indicates the mount does not exist. No
  new error type, no new sentinel in `pkg/secret/`, no interface change.
  Theme 8 in the Remediation Addendum below is extended with this rule.
- **R2-H6 gate tooling is pure dev/CI hygiene + test-helper hardening.** Fix:
  add a `make tools` target that installs pinned `goimports`,
  `golangci-lint`, `govulncheck` via `go install`; harden the Postgres and
  OpenBao Testcontainers bring-up with explicit `wait.ForListeningPort` and
  `wait.ForLog` strategies plus a bounded one-retry helper to eliminate the
  `port "5432/tcp" not found` and container-startup flakes Codex observed on
  full `make test-system` runs. No production code, no contract, no
  architecture touched.
- **R2-M1 is moving the `IsDegraded()` short-circuit inside the existing OTel
  span + metric emission scope** so degraded requests are still observable
  per FR-016. Single-file change in `pkg/openbao/provider.go:Get`.
- **R2-C1/C2 are git hygiene only.** Fix: `git filter-branch --msg-filter`
  (precedent: AGE-272, commit `f0962ec` on `007-caller-identity`) appends the
  missing `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer to
  commits `cd15b48` and `575814a`, then force-push the branch. The branch
  has no PR yet; force-push is safe. This does not touch source code,
  architecture, contracts, or the speckit branch itself (branch creation
  policy is preserved — only message rewriting on the existing branch).

All nine architectural decisions (D-1 through D-9) remain intact and do not
require board re-approval. The CTO's two-step LLD gate (PO re-review + board
LLD approval) is **not** re-triggered; R3 flows straight through Implement →
Review → Ship → Merge with only the merge-board approval needed after a green
R3 four-reviewer gate.

Full R3 remediation tasks are enumerated in `tasks.md` **Phase 12: R3 Review
Remediation**. Each task is keyed to its originating finding ID (e.g.,
R2-C1, R2-H3, R2-M1) for end-to-end traceability during the re-run of the
four-reviewer gate.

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

**R3 addition — kv_mount mismatch (R2-H5):** OpenBao responds to a request
against a non-existent KV mount with an HTTP 404 whose body contains
`"no handler for route "<mount>/data/..."` (or `"preflight capability check
returned 404"` via the SDK's KV helper). The R2 `mapError` routes any 404 to
`ErrNotFound` so a bad `provider.openbao.kv_mount` is indistinguishable from
a missing secret, while `Health()` still reports healthy. Per spec edge-case
("clear mount error at startup or first access, not a 404-style secret-not-
found response") the mapping is refined to detect the mount-mismatch body
signature and return `ErrProviderUnavailable` wrapped with
`openbao: mount %q does not exist on server` so the broker emits 503 and the
log line names the misconfigured mount. `Health()` is extended with a
`checkKVMount` probe that performs a metadata HEAD on the configured mount
(`sys/internal/ui/mounts/<mount>`) so misconfiguration surfaces at the
aggregate health endpoint before first `Get`. The sentinel alphabet and
interface are unchanged.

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

---

## R3 Remediation Addendum (2026-04-16)

The R2 four-reviewer gate on commit `4198c88` reported FAIL with 2 Critical
(Quality git-hygiene), 7 High (Codex verify + review), and 1 Medium (Codex
observability). R3 addresses each finding as fix-level remediation within the
existing plan — no material arch change, no new components, no new threat
surface. Themes 21–25 below map every R2 finding to actionable remediation;
the concrete tasks are enumerated in `tasks.md` **Phase 12**.

### Theme 21 — Commit Trailer Hygiene (R3-Critical)

Two docs commits on the branch (`cd15b48` — Task Owner stall policy;
`575814a` — governance-doc four-reviewer-gate alignment) are missing the
mandatory `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer per
agent commit rule. Fix: use `git filter-branch --msg-filter` scoped to the
range `<base>..HEAD` to append the trailer to commit messages that (a) match
those two hashes AND (b) do not already contain the trailer. Verify every
commit between feature start and `HEAD` carries both the `#ai-powered` tag in
the subject AND the `Co-Authored-By` trailer as the final non-empty trailer
block. Force-push the rewritten branch (no PR exists yet, so force-push is
safe). Precedent: AGE-272 on `007-caller-identity` used the same approach.

- Findings: **R2-C1**, **R2-C2**

### Theme 22 — Broker-Boundary E2E Completeness (R3-High)

Phase 11's T059 established the broker-boundary E2E pattern
(`tests/system/us_openbao_broker_boundary_test.go`): start the secret-broker
HTTP server pointed at a Testcontainers OpenBao, issue requests through the
broker's `/v1/secrets/*` endpoint (or MCP transport for US5), assert broker
responses. Codex R2 identified that this pattern was not applied to five
scenarios — all within scope of spec user-story acceptance criteria.

- **US1 broker-boundary audit emission (R2-H4a):** the broker audit
  subsystem writes a JSON line per successful secret fetch. The US1 boundary
  test currently asserts only the HTTP payload. Fix: capture the broker's
  audit sink (`internal/audit/` file writer or testcontainers log stream) in
  the test fixture and assert an audit record with the fetched secret name
  and the MCP-absent session metadata is emitted.
- **US2 JWT end-to-end claims (R2-H4b):** the US2 boundary test validates
  that broker → OpenBao JWT login succeeds but does not verify the JWT
  itself. Fix: either (a) configure the Testcontainers OpenBao with an
  inspectable JWT auth endpoint (OIDC discovery JWKS exposed) and assert the
  broker's issued token decodes with `iss`, `sub`, `iat`, `exp`, `jti`
  matching the config, or (b) intercept the JWT bearer at the broker's
  outbound call using an HTTP-recording transport and decode in the test.
- **US5 broker MCP-mode + audit-log verification (R2-H1):** the existing
  US5 audit test asserts only provider-level header propagation. Fix: extend
  the broker-boundary suite with an MCP-mode flow (broker started with
  `--mode mcp`, MCP client invokes `get_secret` with SessionContext), assert
  the three `X-Agentkeeper-*` headers land in OpenBao's file-audit device
  (already enabled in T060). Keep the provider-level assertions in
  `us5_openbao_audit_test.go` but migrate the spec-satisfying broker-level
  assertion into the boundary suite.
- **US6 sealed / revoked-token / recovered /healthz (R2-H2):** extend
  `us_openbao_broker_boundary_test.go` with three scenarios: (1) start
  broker + healthy OpenBao → `GET /healthz` returns 200 with JSON `"openbao":
  "healthy"`; (2) `bao operator seal` the container → `GET /healthz` returns
  503 with reason `"server sealed"`; (3) `bao operator unseal` → `GET
  /healthz` recovers to 200 within the health timeout.
- **US7 token-revocation broker-boundary (R2-H3 / R2-H7):** the current US7
  broker boundary only exercises backend-termination. Fix: add a scenario
  that starts broker + healthy OpenBao, uses `bao token revoke-accessor` to
  externally revoke the broker's auth token, issues a secret read through
  the broker HTTP API, asserts broker responds 503 once the lifecycle
  watcher detects the revocation, and asserts that after the lifecycle
  successfully re-authenticates the next read returns 200.

All five scenarios are fix-level additions to the existing suite — no new
helper packages, no new SDK dependencies, no new production code. They
reuse the `tests/system/openbao_helpers_test.go` Testcontainers harness and
the broker bootstrap fixtures introduced in T026 and T059.

- Findings: **R2-H1**, **R2-H2**, **R2-H3**, **R2-H4**, **R2-H7** (same as R2-H3)

### Theme 23 — KV Mount Mismatch Error Contract (R3-High)

See Theme 8 (R3 addition). Implementation: (1) extend `mapError` with a
mount-mismatch body-signature check that returns
`ErrProviderUnavailable` when the response body contains `"no handler for
route"` or the SDK's KV helper reports `"preflight capability check returned
404"`; (2) extend `Health()` with a `checkKVMount` call that probes
`sys/internal/ui/mounts/<mount>` and returns
`HealthStatus{Healthy: false, Reason: "kv mount <mount> not found"}` on 404;
(3) add a unit test in `pkg/openbao/provider_test.go` that drives both
paths via `httptest` and asserts `ErrProviderUnavailable` plus the Health
reason string; (4) add a broker-boundary system test that starts the broker
with an intentionally wrong `kv_mount` and asserts the aggregate
`/healthz` reports unhealthy with the mount-specific reason visible to
operators.

- Findings: **R2-H5**

### Theme 24 — Build Toolchain & Test Harness Reproducibility (R3-High)

Codex R2 flagged (a) `make fmt` / `make lint` / `make vulncheck` fail in its
runtime because `goimports`, `golangci-lint`, `govulncheck` are not pre-
installed, and (b) `make test-system` is flaky on full repeat runs — US4
OpenBao container-startup timeout, then US3 / broker helper
`port "5432/tcp" not found` Testcontainers races. Code Reviewer treated the
same Postgres flake as a non-finding because it disappears on isolated
re-run, but the gate must be reproducibly green per SC-007.

Fix (two prongs):

- **Toolchain bootstrap.** Add a `make tools` target that runs
  `go install golang.org/x/tools/cmd/goimports@<pin>`,
  `go install github.com/golangci/golangci-lint/cmd/golangci-lint@<pin>`,
  and `go install golang.org/x/vuln/cmd/govulncheck@<pin>`, writing a
  `.tools-installed` sentinel under `.cache/` so subsequent `make fmt`,
  `make lint`, and `make vulncheck` depend on it (or surface a clear
  `error: run 'make tools' first` if the sentinel is missing). Update
  `specs/008-openbao-provider/quickstart.md` and the top-level README to
  call out `make tools` as part of onboarding. Reviewer runtimes then have
  a single reproducible command to bootstrap the gate before running
  `fmt`/`lint`/`vulncheck`.
- **Testcontainers stability.** Harden Postgres container bring-up in
  `tests/system/broker_helpers_test.go`: (i) use
  `wait.ForListeningPort("5432/tcp").WithStartupTimeout(90 * time.Second)`,
  (ii) add a package-level `sync.Once` + `sync.Mutex` gate so the first
  Postgres bring-up in a test run serializes the initial Docker pull/start
  (subsequent containers benefit from the warm image cache), (iii) wrap
  the `container.Host`/`MappedPort` calls in a single retry with a 250 ms
  back-off on the `"port \"5432/tcp\" not found"` error class. Harden
  OpenBao container bring-up in `tests/system/openbao_helpers_test.go`:
  use `wait.ForLog("Vault server started!")` (or the OpenBao equivalent)
  combined with `wait.ForListeningPort("8200/tcp")`, with
  `WithStartupTimeout(120 * time.Second)`. No changes to production
  containers or helmdocs — purely test-harness hygiene.

- Findings: **R2-H6** (toolchain + flakes)

### Theme 25 — Degraded-State Observability Scope (R3-Medium)

`pkg/openbao/provider.go:Get` currently returns `ErrProviderUnavailable`
early when `lifecycle.IsDegraded()` is true, BEFORE the OTel span is opened
and BEFORE `openbao_get_total` / `openbao_get_duration_seconds` metrics are
recorded — violating FR-016's "all failure modes observable" requirement for
the primary failure mode. Fix: move the degraded-state short-circuit inside
the span scope, after `span := otel.startSpan(...)` and before
`p.get(ctx, name)`. Emit metric with a `result="degraded"` attribute label
and set `span.SetStatus(codes.Error, "token lifecycle degraded")` plus
`span.SetAttributes(attribute.Bool("openbao.degraded", true))`. Duration
should still record (it will be sub-millisecond). Unit test extends
`provider_test.go` to drive a fake degraded lifecycle through `Get()` and
assert both the span error status and the metric-label tagging via the OTel
test meter/tracer already used in existing tests.

- Findings: **R2-M1**

### Post-R3 Gate

After all Phase 12 tasks complete:

1. **Toolchain bootstrap**: run `make tools` once in the runtime that will
   re-execute the gate.
2. **Local gate** must be fully green, reproducibly on repeat runs:
   `make fmt && make lint && make test-unit && make test-system &&
   make vulncheck`. `make test-system` is executed twice in sequence to
   confirm the hardened Postgres + OpenBao helpers pass the flake fix.
3. **Branch hygiene** verify: every commit from the speckit branch base
   through `HEAD` carries both the `#ai-powered` tag in the subject AND the
   `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer.
4. Task Owner re-runs the parallel four-reviewer gate (R3). All four
   reviewers must PASS with zero findings at any severity before the Ship
   phase resumes. Any new finding at any severity re-enters the remediation
   loop (R4) per CTO zero-deferral policy.
