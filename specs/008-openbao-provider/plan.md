# Implementation Plan: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16 | **Spec**: `specs/008-openbao-provider/spec.md`
**Input**: Feature specification from `/specs/008-openbao-provider/spec.md`

**Note**: This template is filled in by the `/speckit.plan` command. See `.specify/templates/plan-template.md` for the execution workflow.

## Revision History

### R4 — Third Four-Reviewer Gate Remediation (2026-04-17)

After Phase 12 (R3) remediation landed across commits `aa94be2` (plan revision)
and `e79daf5` / `e7a4be2` (implementation + T124 commit-hygiene verification),
the four-reviewer gate re-ran (Code Reviewer [AGE-311], Codex Code Reviewer
[AGE-312], Quality Reviewer [AGE-317] supersedes [AGE-313], CISO [AGE-314])
and reported **FAIL** on the same commit train with two new finding streams:

| Reviewer | Sub-issue | Verdict | Severity counts |
|----------|-----------|---------|-----------------|
| Code Reviewer | [AGE-311](/AGE/issues/AGE-311) | **PASS** | 0C / 0H / 0M / 0L |
| Codex Code Reviewer | [AGE-312](/AGE/issues/AGE-312) | **FAIL** | 1C / 2H / 1M + 3 Verification fails |
| Quality Reviewer | [AGE-317](/AGE/issues/AGE-317) | **FAIL** | 0C / 0H / 1M / 3L |
| CISO Security Review | [AGE-314](/AGE/issues/AGE-314) | **PASS** | 0C / 0H / 0M / 0L |

Merged R3 finding totals (zero-deferral policy): **1 Critical / 2 High /
2 Medium / 3 Low + 3 Verification failures**. See coordination issue
[AGE-289 merged findings](/AGE/issues/AGE-289) for the full backlog. Quick
index:

- **C1 (Critical, Codex)** — `Makefile:94-95,109-114` + `cmd/secret-broker/config_test.go:12-41`. `make test-unit` skips `./cmd/...` (so `TestLoadConfig_*` tests sit outside the advertised unit gate), and `make fmt`/`make lint`/`make vulncheck` are not self-bootstrapping in a fresh reviewer runtime because the `export PATH := $(TOOL_BIN):$(PATH)` statement targets `$GOBIN`/`$GOPATH/bin` rather than a workspace-local directory that the recipes can reliably resolve.
- **H1 (High, Codex)** — `cmd/secret-broker/main.go:261-295,313-347`. Both `runHTTP` and `runMCP` have a `return fmt.Errorf("server error: %w", err)` / `"MCP server error: %w"` branch that short-circuits past the cleanup block below, so on server-error exits `emitter.Stop()`, `auditor.Close()`, and `otelResult.Shutdown()` never run — the buffered audit events and telemetry operators most need on a crash are lost.
- **H2 (High, Codex)** — `pkg/openbao/provider.go:395-430` + `internal/broker/service/broker.go:287-345`. Broker's documented 2s health budget is not enforced because (a) provider `Health()` takes no context and creates its own `context.WithTimeout(context.Background(), p.healthTimeout)`, and (b) the broker's aggregator loop has no `ctx.Done()` case on its channel reads. A slow provider cannot be pre-empted by the broker's outer budget.
- **M1 (Medium, Codex)** — `pkg/openbao/config.go:77-96` + `pkg/openbao/path_resolver.go:14-34`. Invalid `provider.openbao.path_prefix` values (trailing `/`, leading `/`, contains `//`, contains `..`) surface as a generic runtime error on the first `Get` call; `Config.Validate()` accepts them at startup.
- **M2 (Medium, Quality)** — `tests/system/postgres_helpers_test.go:46-80`. The `postgresFirstStartupOnce` + `postgresFirstStartupMu` pair is a no-op: the `sync.Once.Do(...)` body runs once and sets `releaseFirstStartup = postgresFirstStartupMu.Unlock`, but every subsequent caller skips the body entirely (Once's contract) and never touches the mutex. The `tests/system` package has zero `t.Parallel()` call-sites so the pattern is also architecturally unnecessary.
- **L1 (Low, Quality)** — `pkg/openbao/provider_test.go:9,797`. Dead `"sync"` import kept alive by the 3-line `var _ = sync.Mutex{}` sentinel plus a misleading `//go:build system` comment; no other code in the file references `sync`.
- **L2 (Low, Quality)** — `pkg/openbao/options.go:65-66` vs `pkg/openbao/token_lifecycle.go:222-290`. The `WithReauthBackoff` doc-comment claims `maxBackoff` is clamped to `initialBackoff` when `max < initial`, but `retryReauth` never applies the clamp — `maxBackoff` is used unchanged as the ceiling in `if backoff > maxBackoff { backoff = maxBackoff }`.
- **L3 (Low, Quality)** — `tests/system/us5_openbao_broker_mcp_test.go:91`. Fixed `time.Sleep(250 * time.Millisecond)` to let the OpenBao audit device flush — diverges from the `require.Eventually` pattern used throughout the R3 remediation.
- **V-F1 (Verification, Codex)** — SC-007 / R2-H6 still not reproducibly green. `TestUS1_OpenBaoBroker_BoundaryHTTP` (`tests/system/us_openbao_broker_boundary_test.go:91`) flakes on the second pass of a full `make test-system` run with `"invalid port"` / ctx deadline errors traced back to `tests/system/openbao_helpers_test.go:54-90,120-121` — the `startOpenBaoContainer` retry handles `"container did not become ready"` but `container.Host(ctx)` / `container.MappedPort(ctx, "8200")` have no retry wrapper.
- **V-F2 (Verification, Codex)** — R2-H4b only partially closed. `TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E` (`tests/system/us_openbao_broker_boundary_test.go:521-644`) calls `provider.Get(...)` directly rather than routing through the broker HTTP/MCP boundary, so the spec-level "broker-issued JWT carries the configured claims" contract is still asserted at the provider layer.
- **V-F3 (Verification, Codex)** — US6 AC-3 revoked-token path only covered at the provider layer by `TestUS6_Health_TokenRevoked` (`tests/system/us6_openbao_health_test.go:97-134`). Broker `/healthz` coverage in `tests/system/us_openbao_broker_boundary_test.go:268-335` exercises healthy + sealed + recovered but has no revoked-token case.

Code Reviewer R3 and CISO R3 reported **PASS** with zero findings — every R2
correctness and security fix held firm. R4 remediation is scoped to the delta
flagged by Codex (verify + review) and Quality (code hygiene + test resilience).

Per CTO zero-deferral policy, **no finding may be deferred** — a single
remediation pass (Phase 13) must address every R3 finding at every severity.

**Revision scope classification: FIX-LEVEL (no material architecture change).**

Rationale:

- **C1 is Makefile gate-hygiene only.** Add `./cmd/...` to `test-unit`; move
  pinned dev tools from `$GOBIN`/`$GOPATH/bin` into workspace-local
  `.cache/tools/bin`, prepend onto `PATH` AND invoke with explicit path in
  every recipe so the gate no longer relies on the caller's shell PATH.
  Internal to `Makefile` — no architecture touched.
- **H1 is defer-chain hygiene in `cmd/secret-broker/main.go`.** Consolidate
  the three-step cleanup (`emitter.Stop()` + `auditor.Close()` +
  `otelResult.Shutdown()`) into a shared helper and route every exit path
  (signal, HTTP error, MCP error) through it with `errors.Join`-aggregated
  errors. No interface change, no contract change.
- **H2 is a concrete-type signature addition.** Add
  `HealthWithContext(ctx context.Context) secret.HealthStatus` on the
  `*openbao.Provider` concrete type only; the `secret.SecretProvider`
  interface keeps its existing `Health()` method unchanged. The broker
  type-asserts for the richer method (same D-2 `io.Closer` pattern used
  elsewhere) and passes its bounded ctx through. Additionally guard the
  broker's aggregator channel-reads with `ctx.Done()` so the 2s budget is
  enforced end-to-end. No interface change.
- **M1 is a shared validator extracted from the existing `ResolvePath`
  rules** and called from `Config.Validate()` — single source of truth for
  path-prefix validation, with a deterministic startup-time error naming
  the offending value.
- **M2 / L1 / L2 / L3 are test-file and doc-code hygiene.** All are narrow,
  local fixes; zero architectural impact.
- **V-F1 is test-harness hardening.** Add `openbaoMappedEndpointWithRetry`
  mirroring the existing `postgresConnectionStringWithRetry` pattern, and
  couple it with the C1 self-bootstrapping gates so the full local gate
  (`make fmt && make lint && make test-unit && make test-system &&
  make vulncheck`) can be run twice in a fresh shell with no PATH
  manipulation and land fully green both times.
- **V-F2 is a re-route of the existing JWT-claims assertion** through the
  broker HTTP boundary using `setupOpenBaoBrokerEnv` +
  `brokerAccessSecret` + `provisionBrokerClient` (already present in
  `us_openbao_broker_boundary_test.go`). The existing `jwtLoginRecorder`
  remains as the observation mechanism — only the trigger path changes
  from `provider.Get` to `broker HTTP GET /v1/secrets/access`.
- **V-F3 is one additional broker-boundary scenario** modelled on the
  existing `TestUS6_OpenBaoBroker_Healthz_SealedThenRecovered`. No new
  helpers required.

All nine architectural decisions (D-1 through D-9) remain intact. The CTO's
two-step LLD gate (PO re-review + board LLD approval) is **not** re-triggered;
R4 flows straight through Implement → Review → Ship → Merge with only the
merge-board approval needed after a green R4 four-reviewer gate.

Full remediation tasks are enumerated in `tasks.md` **Phase 13: R3 Review
Remediation**. Each task is keyed to its originating finding ID (C1, H1, H2,
M1, M2, L1, L2, L3, V-F1, V-F2, V-F3) for end-to-end traceability during the
R4 gate re-run.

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

---

## R4 Remediation Addendum (2026-04-17)

This addendum corresponds to the merged findings from the R3 four-reviewer
gate (see Revision History → R4 entry above). All nine architectural
decisions (D-1 through D-9) remain unchanged. The CTO two-step LLD gate
(PO re-review + board LLD approval) is **not** re-triggered because this
revision is fix-level: no new components, no threat-surface change, no
contract change to `secret.SecretProvider`. Under CTO zero-deferral policy,
all seven severity tiers (1 Critical / 2 High / 2 Medium / 3 Low + 3
Verification failures) are addressed in a single Phase 13 pass before R4.

### Theme 26 — Make Gate Self-Consistency (R4-Critical)

`Makefile:94-95` unit-test recipe only covers `./pkg/... ./internal/...` —
`cmd/secret-broker/config_test.go:12-41` (`TestLoadConfig_Defaults`,
`TestLoadConfig_EnvOverride`, `TestLoadConfig_MissingFilePropagatesError`,
`TestLoadConfig_InvalidYAMLFails`) never runs in the advertised unit gate.
`Makefile:109-114` expects `goimports`/`golangci-lint`/`govulncheck` on
`$PATH` via an `export PATH := $(TOOL_BIN):$(PATH)` directive at line 45
where `TOOL_BIN := $(shell go env GOBIN)` — in a fresh reviewer runtime
with no `GOBIN` set and a clean go-env this resolves to the default
`$GOPATH/bin`, which is not available to a reviewer that has not run the
project's setup instructions. Recipes fail with `goimports: command not
found` even when the caller has run `make tools` from a parent shell,
because the exported PATH propagation across subshell invocations is not
guaranteed when a per-recipe `SHELL` is in play.

Fix (three tightly coupled sub-fixes, all Theme 26, single commit):

1. **Workspace-local tool cache.** Change `TOOL_BIN` to a pinned workspace
   path: `TOOL_BIN := $(CURDIR)/.cache/tools/bin`. The `tools` recipe
   runs `GOBIN=$(TOOL_BIN) go install ...` for each pinned tool, so they
   always land in a directory the `Makefile` controls. Add `.cache/` to
   `.gitignore` if not already ignored.
2. **Explicit tool invocation in every recipe.** Stop relying on PATH
   propagation. Every `fmt`, `lint`, `vulncheck` recipe invokes
   `$(TOOL_BIN)/goimports`, `$(TOOL_BIN)/golangci-lint`,
   `$(TOOL_BIN)/govulncheck` with explicit paths. Keep the `PATH` prepend
   for interactive convenience but do not depend on it.
3. **Extend unit gate to `./cmd/...`.** `test-unit` recipe changes from
   `go test ./pkg/... ./internal/... -run ...` to
   `go test ./pkg/... ./internal/... ./cmd/... -run ...`. The `cmd` tree
   contains only the two binaries (`secret-broker`, `httpclient`) plus
   their test files — no hidden system-test cost.

Additionally, the `tools` recipe emits a stable sentinel file
`$(TOOL_BIN)/.tools-ok` after a successful install, which every other
recipe depends on via `$(TOOL_BIN)/.tools-ok`. First invocation from a
fresh checkout auto-bootstraps tools; subsequent runs skip the install
step. Quickstart documentation in `specs/008-openbao-provider/quickstart.md`
gets a one-sentence note that the local gate is self-bootstrapping — no
manual `make tools` call needed.

- Findings: **C1**

### Theme 27 — Lifecycle Cleanup on Server Exit (R4-High)

`cmd/secret-broker/main.go:runHTTP` (lines 261-295) and
`cmd/secret-broker/main.go:runMCP` (lines 313-347) both have an error-return
branch that reads channel `err := <-errCh` and then
`return fmt.Errorf("server error: %w", err)` / `"MCP server error: %w"`
without executing the shutdown sequence below. When either server crashes
mid-flight (e.g., port in use, upstream Postgres session-manager
unreachable) the caller never invokes `emitter.Stop()`, `auditor.Close()`,
or `otelResult.Shutdown()` — the buffered audit events that a crash report
needs most are lost, and the OTel exporter's in-flight batches are
abandoned.

Fix:

1. **Extract `shutdownAll(ctx context.Context) error`** as a package-scope
   helper in `cmd/secret-broker/main.go`. It accepts a context with a
   configurable shutdown deadline (reuse the existing
   `shutdownTimeout` derivation), sequentially calls
   `auditEmitter.Stop(ctx)`, `auditor.Close(ctx)`, and
   `otelResult.Shutdown(ctx)`, aggregates errors with `errors.Join`, and
   returns the combined error. Each sub-call is tolerant of its own ctx
   deadline (e.g., `errors.Is(err, context.DeadlineExceeded)` does not
   abort the other two).
2. **Route every exit path through `shutdownAll`.** The signal path
   (`<-ctx.Done()`) keeps its graceful semantics (server.Shutdown first,
   then shutdownAll). The error paths in `runHTTP` and `runMCP` also call
   `shutdownAll` with a bounded ctx and return
   `errors.Join(serverErr, shutdownErr)` so both the originating failure
   AND any cleanup failure are reported to the caller.
3. **Unit test coverage** in `cmd/secret-broker/main_test.go` drives
   three exit scenarios using fake implementations of the auditor,
   emitter, and OTel shutdown closures: graceful-signal, server-error,
   shutdown-timeout. Each asserts that all three cleanup closures were
   called exactly once.

- Findings: **H1**

### Theme 28 — Health Check Context Budget (R4-High)

`pkg/openbao/provider.go:Health()` (lines 395-430) creates its own timeout
context via `context.WithTimeout(context.Background(), p.healthTimeout)`,
ignoring any deadline the caller may have set. `internal/broker/service/
broker.go:Health` (lines 287-345) wraps every provider in a
`context.WithTimeout(ctx, 2*time.Second)` and launches a goroutine per
provider, but since provider `Health()` doesn't take a context, the 2s
budget is never enforced on the OpenBao call. The broker's aggregator
`for len(results) < expected { select { case <-results: ... } }` also
has no `<-ctx.Done()` branch — once a goroutine has been kicked off, the
aggregator blocks until the goroutine itself returns.

Fix:

1. **Add `HealthWithContext(ctx context.Context) secret.HealthStatus`**
   to the `*openbao.Provider` concrete type in `pkg/openbao/provider.go`.
   It computes `effectiveTimeout := min(callerDeadlineRemaining,
   p.healthTimeout)` (falling back to `p.healthTimeout` when the caller
   has no deadline) and passes a bounded sub-context into
   `client.Sys().HealthWithContext(ctx)` and `p.checkKVMount(ctx)`. On
   `ctx.Err() != nil` it returns
   `HealthStatus{Status: HealthStatusUnhealthy, Reason: "health check cancelled"}`
   without making any remote call.
2. **Keep `Health() secret.HealthStatus` as a thin wrapper** that calls
   `HealthWithContext(context.Background())` — preserves backward
   compatibility with the `secret.SecretProvider` interface; no interface
   change.
3. **Broker type-asserts** `if hp, ok := provider.(interface{
   HealthWithContext(context.Context) secret.HealthStatus }); ok {
   status := hp.HealthWithContext(ctx); } else { status := provider.Health(); }`.
   The bounded ctx from
   `ctx, cancel := context.WithTimeout(ctx, b.healthBudget)` (2s) flows
   straight through.
4. **Add `<-ctx.Done()` branch** to the broker aggregator select so a
   slow/stuck provider does not prevent the overall health response from
   returning within the 2s budget. On `<-ctx.Done()`, any not-yet-returned
   providers are reported as `Unhealthy` with reason
   `"health aggregation timeout"`.
5. **Unit tests** in `pkg/openbao/provider_test.go` assert that a
   pre-cancelled context causes `HealthWithContext` to return unhealthy
   without any outbound request. Broker tests in
   `internal/broker/service/broker_test.go` add a scenario where a fake
   provider blocks on `<-ctx.Done()` for 5 seconds — the broker must
   return within 2s + 100ms slack with an aggregate `Unhealthy` status.

- Findings: **H2**

### Theme 29 — Path-Prefix Startup Validation (R4-Medium)

`pkg/openbao/config.go:Config.Validate()` (lines 77-96) validates
`namespace` + `path_prefix` existence but not the `path_prefix` shape.
`pkg/openbao/path_resolver.go:ResolvePath` (lines 14-34) already rejects
trailing-`/`, leading-`/`, `..`-traversal, and `//`-doubling at runtime —
but that rejection happens on the first `Get`, not at process startup,
yielding a confusing first-request error instead of a fail-fast config
error.

Fix:

1. **Extract `validatePathPrefix(prefix string) error`** as an exported
   helper in `pkg/openbao/path_resolver.go`. Apply the existing
   inline rules (reject empty, leading `/`, trailing `/`, `//`,
   `..`-segment) once, producing a wrapped error with the offending
   value and rule name.
2. **Call `validatePathPrefix(c.PathPrefix)` from `Config.Validate()`.**
   `ResolvePath` keeps its own invocation for defense-in-depth against
   future callers that construct a `Provider` without going through
   `NewProvider(Config{...})`.
3. **Unit test** covers each reject-case and the all-pass case.

- Findings: **M1**

### Theme 30 — Remove No-Op Startup Synchronization (R4-Medium)

`tests/system/postgres_helpers_test.go:46-80` declares
`postgresFirstStartupOnce sync.Once` + `postgresFirstStartupMu sync.Mutex`
with the stated intent of serializing the first Postgres-container
startup. But `sync.Once.Do` skips the body on subsequent calls, so every
caller after the first never touches the mutex — the mutex is never
contended. Combined with the `tests/system` package having zero
`t.Parallel()` call-sites, the pattern is both non-functional and
architecturally unnecessary.

Fix:

1. **Delete** `postgresFirstStartupOnce`, `postgresFirstStartupMu`, and
   the `releaseFirstStartup` closure. The existing `wait.ForAll(
   wait.ForLog(...), wait.ForListeningPort(...))` strategy plus the
   surrounding retry logic already bounds the startup timing.
2. **Remove `"sync"` import** from the helpers file if no other code in
   the file references it.
3. **Update docstring** on the remaining helpers to drop references to
   the deleted synchronization primitives.

- Findings: **M2**

### Theme 31 — Code Hygiene & Doc-Code Mismatch (R4-Low, consolidated)

Three narrow low-severity issues grouped for commit efficiency (each is a
single-file fix but shares the "hygiene" theme):

1. **L1 — Dead `sync` import in provider_test.go.**
   `pkg/openbao/provider_test.go:9` imports `"sync"` solely to keep
   `var _ = sync.Mutex{}` at line 797 alive. Delete both the sentinel
   and the import. Confirm there are no other `sync.` references in the
   file before removal. File has no build tags so no conditional-compile
   caveat applies.
2. **L2 — `WithReauthBackoff` clamp not enforced.**
   `pkg/openbao/options.go:65-66` doc-comment promises that `maxBackoff`
   is clamped to `initialBackoff` when `max < initial`, but
   `pkg/openbao/token_lifecycle.go:retryReauth` (lines 222-290) uses
   `maxBackoff` unchanged as the ceiling in
   `if backoff > maxBackoff { backoff = maxBackoff }`. Fix by adding
   `if maxBackoff < initialBackoff { maxBackoff = initialBackoff }`
   guard at the top of `retryReauth`. Unit test extends
   `token_lifecycle_test.go` with an inverted-bounds scenario using the
   existing `fakeWatcher` and asserts the backoff stays clamped at
   `initialBackoff`.
3. **L3 — Replace fixed sleep with `require.Eventually`.**
   `tests/system/us5_openbao_broker_mcp_test.go:91` uses
   `time.Sleep(250 * time.Millisecond)` to let the OpenBao audit device
   flush. Replace with `require.Eventually(t, func() bool { ... }, 2s,
   25ms, "audit entry not observed")` polling for the expected audit
   entry. Same pattern already used throughout the R3 remediation.

- Findings: **L1, L2, L3**

### Theme 32 — Broker-Boundary Verification Completeness (R4-Verification)

Three verification gaps flagged by Codex that are not code bugs but gate
bugs — the tests exist but assert the wrong layer or race on container
startup.

1. **V-F1 — OpenBao container port-mapping retry.**
   `tests/system/openbao_helpers_test.go:120-121` calls
   `container.Host(ctx)` and `container.MappedPort(ctx, "8200")` with no
   retry wrapper. Under load or on a second sequential
   `make test-system` run, the container occasionally reports ready
   (passes the wait strategy at line 86) but returns `"invalid port"`
   from `MappedPort` for a few hundred milliseconds — the symptom seen
   in `TestUS1_OpenBaoBroker_BoundaryHTTP`'s `"invalid port"` /
   ctx-deadline flake. Fix by adding
   `openbaoMappedEndpointWithRetry(ctx, container, maxAttempts int,
   backoff time.Duration) (host string, port nat.Port, error)`
   mirroring the existing `postgresConnectionStringWithRetry` pattern.
   `newOpenBaoTestEnv` + `startOpenBaoContainer` call the retry helper
   instead of the direct calls. Retry budget: 10 attempts × 500ms,
   retry only on `"invalid port"` / ctx-deadline — other errors fail
   fast.
2. **V-F2 — Route JWT-claims assertion through broker boundary.**
   `TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E`
   (`tests/system/us_openbao_broker_boundary_test.go:521-644`) currently
   calls `provider.Get(ctx, name)` directly. Refactor to use the broker
   HTTP boundary: (a) keep the `jwtLoginRecorder` helper in place on the
   OpenBao container so the JWT is captured at the auth endpoint; (b)
   invoke `http.Get(brokerURL + "/v1/secrets/"+name)` through the
   existing `setupOpenBaoBrokerEnv` + `provisionBrokerClient` helpers;
   (c) `recorder.WaitForJWT(t, 5*time.Second)` after the HTTP response
   arrives; (d) assertions on `iss`, `sub`, `aud`, `jti`, `iat`, `exp`
   remain identical. No new infrastructure — the helpers are already in
   the same file.
3. **V-F3 — Revoked-token /healthz broker-boundary coverage.**
   Add `TestUS6_OpenBaoBroker_Healthz_TokenRevoked` alongside the
   existing `TestUS6_OpenBaoBroker_Healthz_SealedThenRecovered`
   (`tests/system/us_openbao_broker_boundary_test.go:268-335`). The new
   test (a) boots broker with a revocable child token (see existing
   helper pattern), (b) asserts broker `/healthz` returns 200 initially,
   (c) revokes the token via OpenBao root client, (d) polls broker
   `/healthz` via `require.Eventually` until the response flips to
   `503 Service Unavailable` with a reason matching
   `openbao.*(unauth|forbidden|revoked)`. Uses existing helpers only.

- Findings: **V-F1, V-F2, V-F3**

### Post-R4 Gate

After all Phase 13 tasks complete:

1. **Clean-shell reproducibility check.** In a fresh shell with no custom
   `$PATH`, `$GOBIN`, or `$GOPATH` export, run
   `make tools && make fmt && make lint && make test-unit &&
   make test-system && make vulncheck` — green.
2. **Immediately repeat.** In the same shell, re-run
   `make fmt && make lint && make test-unit && make test-system &&
   make vulncheck` (skipping `make tools` — proves tool cache is sticky)
   — green again. This double-run catches both the V-F1 container flake
   and any residual non-idempotent gate behaviour.
3. **Branch hygiene** verify: every new commit added during Phase 13
   carries both `#ai-powered` tag and
   `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer.
4. Task Owner re-runs the parallel four-reviewer gate (R4). All four
   reviewers must PASS with zero findings at any severity before Ship
   resumes. Any new finding at any severity re-enters remediation (R5)
   per CTO zero-deferral policy.
