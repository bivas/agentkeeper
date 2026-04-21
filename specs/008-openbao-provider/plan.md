# Implementation Plan: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16 | **Spec**: `specs/008-openbao-provider/spec.md`
**Input**: Feature specification from `/specs/008-openbao-provider/spec.md`

> **Plan-Reset Baseline (2026-04-19).** This document is the
> board-mandated plan-reset baseline authorised on
> [AGE-344](/AGE/issues/AGE-344) (board directive comment
> `e270f58f-5d0e-4c99-8be8-4af13e446c6c`). It consolidates the
> R5.10 committed baseline (`becfade`) plus the three R5.11
> substantive fixes committed in `a5da414` — both superseded in
> place by this reset — and retires all self-validating
> plan-internal artefacts: the nine Audit Checklist Proof
> Matrices, the revision-history regex tripwire, and the
> cross-matrix row-count cross-checks. The flat
> `Appendix B — Cross-Artifact Traceability` table at the end of
> this document is the reviewer's anchor set; cross-FR
> consistency against `research.md` / `data-model.md` /
> `contracts/*.md` / `quickstart.md` is checked via direct `rg`
> against the Appendix B columns, not via plan-internal
> validators. Supporting artifacts are byte-consistent with the
> per-FR decisions recorded here and are **NOT** modified by this
> reset. The NO-CODE lock from [AGE-341](/AGE/issues/AGE-341)
> remains in force — this is a documentation-only restructure.
> No per-FR decision, no test assertion, no Makefile target
> binding, and no scope boundary is changed by the reset.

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
**Testing**: Go testing, testify, Testcontainers (`ghcr.io/openbao/openbao:latest` — GHCR-pinned per FR-101)
**Target Platform**: Linux containers on Kubernetes (also runs locally on macOS/Linux)
**Project Type**: Go microservice (secret-broker extension)
**Performance Goals**: Sub-100ms secret retrieval for local/in-cluster OpenBao (per SC-001)
**Constraints**: All auth credentials from files (FR-005), goroutine-safe (FR-014), zero key bytes in memory after loading (FR-019)
**Scale/Scope**: Single provider implementation, 7 user stories, 22 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (Principle III)**: PASS. The OpenBao provider
  lives in `pkg/openbao/` (infrastructure layer), implements the `SecretProvider`
  interface (domain contract in `pkg/secret/`), and is wired into the broker via
  `cmd/secret-broker/main.go` (application layer). The JWT issuer is a standalone
  `pkg/jwtissuer/` package with no broker dependencies. No business rules are
  embedded in the OpenBao SDK adapter.

- **Simple design (Principle II)**: PASS. The design reuses the existing
  `SecretProvider` interface without modification. New abstractions are limited
  to meaningful seams: `AuthMethod` (3 implementations selected by config),
  `TokenLifecycleManager` (wraps SDK's `LifetimeWatcher`), and `JWTIssuer`
  (encapsulates crypto operations). No speculative abstractions are introduced.

- **Interface seams (Principle IV)**: PASS. The `AuthMethod` interface enables
  testing each auth strategy in isolation and allows the provider to be
  constructed with any auth method. The `SecretProvider` interface is reused
  unchanged. `io.Closer` is implemented on the concrete type (not added to the
  interface) to avoid breaking changes.

- **Security and observability (Principle V)**: PASS. PEM key bytes zeroed
  after parsing (FR-019). All credentials from files (FR-005). SessionContext
  headers for audit correlation (FR-008). Structured logs, metrics, and traces
  for auth, renewal, retrieval, and health (FR-016). All errors handled
  explicitly with sentinel error mapping (FR-011, FR-015). Provider access-denied
  errors never exposed to clients (FR-013).

- **TDD execution order (Principle I)**: PASS. Each component has unit tests
  written before implementation. Each user story has at least one Testcontainers
  system test. Test order follows dependency graph: JWT issuer → auth methods →
  token lifecycle → provider → broker integration → system tests.

- **Toolchain (Constitution standards)**: PASS. Uses cobra, viper, zap,
  OpenTelemetry, testing+testify, golangci-lint, gofmt, goimports. All required
  make targets preserved (`build`, `test`, `test-unit`, `test-system`, `lint`,
  `fmt`, `vulncheck`, `all`).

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

tests/system/
├── openbao_helpers_test.go    # Testcontainers harness shared by all OpenBao US tests (image pin lives here per FR-101)
├── us1_openbao_read_test.go   # US1: KV v2 read with static-token auth
├── us2_openbao_jwt_test.go    # US2: JWT auth → secret retrieval (FR-090 fixture YAML uses nested shape)
├── us3_openbao_approle_test.go # US3: AppRole auth → secret retrieval (FR-090 fixture YAML uses nested shape)
├── us4_openbao_token_test.go  # US4: static-token auth E2E
├── us5_openbao_audit_test.go  # US5: audit-trail correlation
├── us6_openbao_health_test.go # US6: health-state reporting (FR-060 reason taxonomy)
└── us7_openbao_degraded_test.go # US7: degraded-state token-revocation recovery

deploy/kustomize/secret-broker/overlays/openbao/   # path renamed per FR-103
├── kustomization.yaml         # Overlay extending base
├── configmap.yaml             # OpenBao-specific config (nested schema per FR-090)
├── secret.yaml                # JWT signing key, TLS certs (placeholder)
├── networkpolicy.yaml         # OpenBao egress policy
├── certmanager.yaml           # NEW (FR-104 / FR-105): cert-manager Certificate resources
└── deployment-patch.yaml      # file-provider PVC/Secret removal
```

**Structure Decision**: Two new packages under `pkg/` following the existing
convention. `pkg/openbao/` isolates the `openbao/api/v2` dependency from the
rest of the codebase. `pkg/jwtissuer/` is a standalone utility usable by other
services. Existing files are modified in place (errors, broker service, config,
main). System tests co-locate with existing tests in `tests/system/`.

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

System tests use `ghcr.io/openbao/openbao:latest` with
`testcontainers.GenericContainer`. No dedicated Testcontainers module exists for
OpenBao. The container starts in dev mode for most tests; seal/unseal tests use
the CLI inside the container. The helper
`tests/system/openbao_helpers_test.go` carries the single source of truth for
the pin (FR-101); no hard-coded occurrence of `quay.io/openbao/...` may remain
in the repo after the closure lands (verified by the §Post-Closure Gate item 7
`rg` tripwire).

### D-6: Error Mapping Strategy

New sentinel errors in `pkg/secret/errors.go` maintain the existing pattern of
provider-agnostic errors. The broker's error mapping in
`internal/broker/service/broker.go` is extended with three new `errors.Is()`
checks before the existing catch-all. Order matters:
`ErrProviderUnavailable` → 503, `ErrProviderAccessDenied` → 500,
`ErrProviderInternal` → 500, then existing catch-all → 500.

### D-7: Configuration Convention

OpenBao config nests under `provider.openbao` in the YAML. When
`provider.type: "openbao"`, the broker reads `provider.openbao.*` fields. When
`provider.type: "file"`, the `openbao` sub-struct is ignored. This follows
viper's hierarchical config model and supports env overrides via
`AGENTKEEPER_PROVIDER_OPENBAO_*` prefix.

### D-8: Kustomize Overlay

The OpenBao overlay lives under
`deploy/kustomize/secret-broker/overlays/openbao/` (renamed from
`deploy/kustomize/secret-broker/openbao/` by FR-103). It extends
`../../base` (shared deployment base) and `../../../base` (broker base). It
replaces the ConfigMap with OpenBao-specific provider configuration (nested
schema per FR-090), adds a Secret resource for JWT signing keys and TLS
certificates, adds a cert-manager `Certificate` resource for mTLS materials
(FR-104 / FR-105), and adds an egress NetworkPolicy allowing traffic to the
OpenBao service.

**Base/overlay boundary (binding).** All OpenBao-specific resources live under
`overlays/openbao/`. The broker base (`deploy/kustomize/secret-broker/base/`)
MUST NOT be mutated by the closure — it remains provider-agnostic. Any leakage
of OpenBao-only keys into the base is a reviewer-blocking drift.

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

- **Layer boundaries**: `pkg/openbao/` (infra) → `pkg/secret/` (domain) → `internal/broker/` (app) → `cmd/` (entry). No layer violations.
- **Simple design**: Three new types (`AuthMethod`, `TokenLifecycleManager`, `JWTIssuer`) each serve a concrete, tested purpose. No YAGNI violations.
- **Interface seams**: `AuthMethod` enables isolated testing. `SecretProvider` unchanged. `io.Closer` on concrete type only.
- **Security**: Key zeroing, file-only credentials, audit headers, explicit error mapping, no credential leakage to clients.
- **TDD**: Test order follows dependency graph. Every user story has a system test. Unit tests precede implementation.
- **Toolchain**: All make targets pass. `govulncheck` validates new dependency.

---

## Closure (AGE-341 / AGE-342) Addendum — Board-Directed FR Remediation

**Revision-history anchor.** This addendum is logged in
§Appendix A — Revision History as the `Closure Addendum` row
(2026-04-17), which is the canonical timeline entry for
everything in this section. The pairing is bidirectional: the
Revision History row identifies the addendum by name, and this
preamble points back at the row. Any subsequent re-plan that
touches this addendum MUST add a new Revision History row in
§Appendix A (e.g. R5.1 … R10.1, Plan-Reset, Plan-Reset
Remediation) rather than mutating the `Closure Addendum` row in
place.

**Authority.** Board directive AGE-341 (status: `hold`; CTO board comment,
2026-04-17) re-opens `008-openbao-provider` solely to close six named Feature
Requests (FR-041, FR-060, FR-090, FR-101, FR-103, FR-104, FR-105). The
directive **explicitly overrides Company Policy #9** — which normally forbids
a second board LLD approval on a feature — so this closure may proceed
through a second board-LLD approval step issued by the CTO after both
parallel reviews (see §Review Tracks) return PASS.

**Scope boundary (binding).** This addendum is strictly limited to:

- `pkg/openbao/**` (for FR-041, FR-060, FR-090 runtime changes).
- `cmd/secret-broker/config.go` (for FR-090 config wiring — defaults +
  env-var bindings).
- `deploy/kustomize/secret-broker/overlays/openbao/**` (for FR-103 path
  move and FR-104/FR-105 cert-manager manifests).
- `specs/008-openbao-provider/**` (LLD + supporting artifacts).
- `tests/system/openbao_helpers_test.go` (for FR-101 image pin).
- `Makefile` (for FR-103 path references only).
- Root `AGENTS.md` *Recent Changes* entry (see §AGENTS.md deviation below).

No other packages, no other features, and no already-closed themes (R1 –
R5-v3) are reopened. If a finding arises during parallel review that cannot
be resolved inside this scope, the correct response is to re-open AGE-341
with the finding attached and wait for a fresh board directive — **not** to
broaden this addendum in-place.

### AGENTS.md deviation (documented)

The board comment attached to AGE-342 asked for updates to a spec-local
`specs/008-openbao-provider/AGENTS.md`. This repository does not carry
spec-local `AGENTS.md` files — the root `AGENTS.md` is the single "Active
Technologies / Recent Changes" register used by every previous feature (001 …
007). To stay consistent with that project-wide convention, this closure
updates the **root** `AGENTS.md`'s *Recent Changes* list with an
008-openbao-provider entry that enumerates FR-041, FR-060, FR-090, FR-101,
FR-103, FR-104/FR-105 and states that no new external Go dependencies are
introduced. No spec-local `AGENTS.md` file is created. This deviation is
explicitly called out here so reviewers can trace it back to the board
comment.

### Per-FR Decisions (binding)

#### FR-041 — OTel counter `openbao_token_renewal_errors_total`

**Decision.** Add a new `metric.Int64Counter` initialized in
`pkg/openbao/otel.go` alongside the existing
`openbao_token_renewals_total` / `openbao_token_renewal_failures_total`
counters. The new counter is named
`openbao_token_renewal_errors_total` with **unit `{error}`** and
description *"Count of OpenBao token renewal/re-auth errors, partitioned by
reason."*

**`reason` attribute taxonomy (binding).** The counter MUST be recorded with
exactly one of the following string values for attribute `reason`:

| `reason`                 | When recorded                                                                                                                                      |
|--------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------|
| `"renew_self_failed"`    | `client.Auth().Token().RenewSelf(...)` returned an error (network, 5xx, or explicit deny) before falling through to re-auth.                       |
| `"reauth_login_failed"`  | Fallback `authMethod.Login(...)` returned an error (login rejected by OpenBao, file not readable, JWT sign failure).                               |
| `"empty_client_token"`   | Login returned a `*api.Secret` whose `ClientToken` was empty.                                                                                      |
| `"lookup_self_failed"`   | `tokenAuth.Login` lookup-self validation failed.                                                                                                   |
| `"context_cancelled"`    | Parent context cancelled while retry loop was in flight (program shutdown). Recorded **once** per cancel, not per retry attempt.                   |
| `"backoff_exhausted"`    | Exponential-backoff loop exhausted all attempts without a successful renewal/re-auth. Recorded **once** at the final give-up point.                |

Any other reason bucket is a bug — `retryReauth` MUST NOT record the counter
with a free-form string.

**Increment sites (binding).** In `pkg/openbao/token_lifecycle.go`,
`retryReauth` — and **only** `retryReauth` — MUST increment the counter. It
MUST NOT be incremented from `Login`, `Renew`, or `HealthWithContext`. The
backoff loop MUST record at most **one** increment per distinct failure
point per retry attempt (i.e. a single attempt that fails `RenewSelf` then
fails `Login` records two distinct increments with two distinct `reason`
values — one `"renew_self_failed"`, one `"reauth_login_failed"` — never a
single generic one).

**Zero-spam guarantee.** Successful renewal/re-auth paths (`renewals_total`
incremented; token updated on the provider) MUST NOT record `errors_total`.
Unit tests enforce this (`TestRetryReauth_Success_NoErrorCounter`).

**File-level edits.**

- `pkg/openbao/otel.go` — add `TokenRenewalErrors metric.Int64Counter` to
  the instrument struct; initialize in `newInstruments` with name /
  description / unit as above; propagate through existing noop fallback in
  error branches.
- `pkg/openbao/token_lifecycle.go` — inside `retryReauth`, wrap each error
  branch with `p.instruments.TokenRenewalErrors.Add(ctx, 1,
  metric.WithAttributes(attribute.String("reason", <bucket>)))` using the
  taxonomy above. Reuse the existing `attribute.String` helper — do **not**
  pull `attribute.Key(...)` in a new style.
- `pkg/openbao/token_lifecycle_test.go` — add three table-driven cases:
  1. `TestRetryReauth_RenewSelfFailure_RecordsCounter` — asserts one
     datapoint, `reason="renew_self_failed"`, with an OTel `metric.Reader`
     `Collect` snapshot.
  2. `TestRetryReauth_ReauthLoginFailure_RecordsCounter` — asserts
     `reason="reauth_login_failed"` (after `RenewSelf` also fails).
  3. `TestRetryReauth_BackoffExhausted_RecordsCounter` — asserts
     `reason="backoff_exhausted"` exactly once at give-up.
- `pkg/openbao/token_lifecycle_test.go` — add negative test
  `TestRetryReauth_Success_NoErrorCounter` asserting the counter remains at
  zero on the happy path.

**Observability verification.** No new dashboard or alert rule is required
under this closure (ops can build their own), but the metric name and
`reason` taxonomy MUST appear in `pkg/openbao/doc.go` (or package-level
comment) so ops teams can discover it via `godoc` without reading the
source.

#### FR-060 — Granular `HealthWithContext` reasons

**Decision.** `Provider.HealthWithContext` MUST classify the outcome of
`client.Sys().HealthWithContext(ctx)` along two orthogonal axes and map
each axis to one of the following exact lowercase strings as the
`Reason` field on `secret.Health`:

1. **Error-path taxonomy (HTTP-level failures).** Inspect
   `*api.ResponseError.StatusCode` extracted via `errors.As`:
   - HTTP 501 → `"server uninitialized"`
   - HTTP 429 / 473 → `"server standby"`
   - Any other non-200 status (including HTTP 503) → `"server unreachable"`
   - Network error / context deadline / DNS failure / non-
     `*api.ResponseError` wrapped error → `"server unreachable"`
2. **Happy-path classification (HTTP 200 body flags).** When
   `client.Sys().HealthWithContext(ctx)` returns a `*api.HealthResponse`
   without error, inspect the body flags on that response:
   - `resp.Sealed=true` → `"server sealed"`
   - `resp.Initialized=false` → `"server uninitialized"`
   - `resp.Standby=true` → `"server standby"`
   - All three flags clear (`Sealed=false`, `Initialized=true`,
     `Standby=false`) → healthy (`Reason=""`)

| OpenBao response                                                    | `Health.Reason`          |
|---------------------------------------------------------------------|--------------------------|
| HTTP 501 (error path)                                               | `"server uninitialized"` |
| HTTP 429 / 473 (error path)                                         | `"server standby"`       |
| Network error / context deadline / DNS failure (no HTTP response)   | `"server unreachable"`   |
| Any other non-200 from OpenBao (error path, including HTTP 503)     | `"server unreachable"`   |
| HTTP 200 body with `resp.Sealed=true`                               | `"server sealed"`        |
| HTTP 200 body with `resp.Initialized=false`                         | `"server uninitialized"` |
| HTTP 200 body with `resp.Standby=true`                              | `"server standby"`       |
| HTTP 200 body with `Sealed=false` + `Initialized=true` + `Standby=false` | (healthy; `Reason=""`)   |

The pre-closure behavior — a single generic `"unhealthy"` bucket — is
removed. The `Reason` taxonomy is **stable API** for downstream operators
and MUST match the strings above byte-for-byte. The error-path (HTTP
status code) and happy-path (200-body flags) halves MUST compose
cleanly: a 200 with `Sealed=true` classifies as operational state
`"server sealed"` (no HTTP 503 required); a non-200 with status 503
falls through the catch-all to `"server unreachable"` (the H3 Phase 17e
code change distinguishes `sys/health`-returned-503 from proxy/ingress-
injected 503).

**Scope note — contract parity.** The six-row table above is the exact
contract for the unexported helper `mapHealthReason(err, health) string`
over `sys/health` signals — it is byte-for-byte identical with
`contracts/provider-interface.md` §Health **Table A** (rows 1–6). The outer
`Provider.HealthWithContext` method composes this sys/health mapping with
the token-state outcome from `auth/token/lookup-self`: when `mapHealthReason`
yields `"" → Healthy=true`, the outer method then runs the lookup-self
probe and, on failure, downgrades the result to `Healthy=false` +
`Reason = "auth token invalid"` (`contracts/provider-interface.md` §Health
**Table B** row 8). This "Table A then Table B" composition is orthogonal
to FR-060's `mapHealthReason` scope — plan-side FR-060 is the sys/health
half, and the token-lookup half is documented exclusively on the contract
side per the SecretProvider interface's existing two-check design.

**File-level edits.**

- `pkg/openbao/provider.go` — introduce an unexported
  `mapHealthReason(err error, health *api.HealthResponse) string`
  helper used by `HealthWithContext`. Use `errors.As(err, &respErr)` to
  extract `*api.ResponseError`; otherwise treat as `"server unreachable"`.
  Do **not** import new packages — stdlib `errors` + existing `api` types
  only. (AGE-359 L1 — signature aligned with `Sys().HealthWithContext`
  return type; prior `*api.SealStatusResponse` text predated Phase 16e
  implementation.)
- `pkg/openbao/provider_test.go` — add one table-driven test covering all
  six rows above plus two edge cases (nil error + nil `*api.HealthResponse`;
  non-`*api.ResponseError` wrapped in `fmt.Errorf`).
- `tests/system/us6_openbao_health_test.go` — extend the existing system
  test to add two new scenarios:
  1. Start an OpenBao container, **do not initialize**, call `/health`,
     assert `Reason == "server uninitialized"`.
  2. Start, initialize, seal, call `/health`, assert
     `Reason == "server sealed"`.
  The standby-mode variant remains optional (requires HA cluster config)
  and is left as a `t.Skipf` with a TODO anchor to AGE-341 — not a blocker
  for closure acceptance.

**Backward-compat note.** Existing `secret.Health` consumers that checked
`Reason != ""` continue to work; no client-side migration is required.
Consumers that string-matched on `"unhealthy"` MUST be updated — none exist
in-repo (verified by `rg`).

**Full-method enum addendum (Phase 20 / AGE-413 / Codex CC-R2-H1).** The
FR-060 closed-enum rule (the five non-empty tokens `"server
uninitialized"`, `"server standby"`, `"server sealed"`, `"server
unreachable"`, `"auth token invalid"` plus `""`) binds to the **full
`Provider.HealthWithContext` method** per Appendix B Cross-Artifact
Traceability row FR-060 — not only to the `mapHealthReason` helper. The
three additional code sites inside `HealthWithContext` that previously
emitted bare free-form strings MUST map their outcomes into the same
closed enum as follows; the bare token is the contract surface, and any
non-enum detail (mount name, cancellation cause, lifecycle-degradation
reason code) flows exclusively through structured log fields and OTel
attributes, never through `HealthStatus.Reason`:

| Code site (`pkg/openbao/provider.go`)                                                          | Pre-Phase-20 Reason                                | Phase 20 Reason          | Enum-mapping rationale                                                                                                                                                                                                                                                                                                                                                                                    |
|------------------------------------------------------------------------------------------------|----------------------------------------------------|--------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `HealthWithContext` pre-call `ctx.Err()` short-circuit (pre-Phase-20 line 517)                  | `"health check cancelled"`                          | `"server unreachable"`   | A caller whose context is already cancelled observes the same operational outcome as Table A row 4 ("Network error / context deadline / DNS failure / non-`ResponseError` wrapped error → `server unreachable`") — the server is unreachable *from this caller's perspective*, irrespective of whether the underlying OpenBao process is healthy. No outbound call is issued, preserving the H2/H3/M1 budget.       |
| `isOperational()` degraded-lifecycle short-circuit (pre-Phase-20 line 227 → returned at 523)     | `"lifecycle degraded"`                              | `"auth token invalid"`   | A degraded `TokenLifecycleManager` is a stronger form of Table B row 8 — the token the lifecycle would hand to `lookup-self` is known-bad, so the downstream lookup-self probe would surface `"auth token invalid"` too. Short-circuiting with the same canonical token preserves operator signal parity across the pre-probe short-circuit and the probe-time downgrade paths. The split-brain F6 invariant is preserved (Get() still returns `secret.ErrProviderUnavailable`; HealthWithContext still returns `Healthy=false`). |
| `kvMountMissingStatus()` — mount-missing response from `checkKVMount` (pre-Phase-20 line 743)   | `fmt.Sprintf("kv mount %q not found", p.mountPath)` | `"server unreachable"`   | The mount-existence probe issues an additional HTTP request to the configured KV path; a 404 (or equivalent "no handler for route" body) is a non-200 HTTP response and therefore maps to Table A row 6 ("Any other non-200 from OpenBao → `server unreachable`"). The mount name continues to be surfaced via `openbao.health.kv_mount_missing` log fields + the OTel counter's `reason="kv_mount_missing"` attribute so operators still get the actionable mount-path detail without breaking the Reason enum. |

**Non-enum detail preservation (binding).** For all three sites above, the
previously-informational free-form strings are preserved in structured
form (zap `Warn` fields + OTel counter attributes) so nothing the
operator could previously observe is lost. Only the `HealthStatus.Reason`
surface — which the contract defines as a closed enum — is re-bucketed.
Specifically:

- Context-cancel site: `p.logger.Warn("openbao.health.ctx_cancelled", zap.Error(err))` retains the underlying ctx error; the `result="unhealthy"` OTel counter attribute is unchanged.
- Degraded-lifecycle site: `p.logger.Warn("openbao.health.lifecycle_degraded")` is extended with a `zap.String("lifecycle_state", reason)` field carrying the old `"lifecycle degraded"` string verbatim for backwards audit-trail compatibility; the `result="unhealthy"` OTel counter attribute is unchanged.
- KV-mount-missing site: `p.logger.Warn("openbao.health.kv_mount_missing", zap.String("mount", p.mountPath))` already carries the mount path; the OTel counter's `reason="kv_mount_missing"` attribute is retained so dashboards that already disaggregate on that attribute keep working.

**Contract-surface impact.** None. `contracts/provider-interface.md`
§Health Rule #2 already declares the closed enum as binding ("*Any code
path that would produce a different string is a bug and must be
reclassified into one of these buckets before merge*"). Phase 20 is a
pure implementation-side reclassification to honour the contract that
was already frozen by approval [`3b81fb55`](/AGE/approvals/3b81fb55-de2a-4578-8cb3-0ca9af34ee87).
No contract edit is required and no board re-approval is triggered
(contrast with Phase 19i / H2 which required contract-side reconciliation
because the Table-A rows themselves drifted from the helper implementation).

**Ride-along GoDoc fix (Codex CC-R2-M1 — non-FR, no cycle impact).** The
`mapHealthReason` GoDoc block at `pkg/openbao/provider.go:575-578` still
states `"err with *api.ResponseError.StatusCode == 503 → \"server
sealed\""` — this is stale and pre-dates the Phase 17e H3 remediation
that moved raw-503 through the catch-all to `"server unreachable"`
(matches Table A row 3 above). Phase 20 updates the GoDoc line to
`"err with *api.ResponseError.StatusCode == 503 → \"server unreachable\""`
for parity with both the landed switch-fall-through code at
`pkg/openbao/provider.go:615` AND Table A. PO classified this as a
non-FR ride-along (docs-rot only, no compliance or FR impact) so it
folds into the same Phase 20a commit as the three enum re-bucketings
without consuming an additional ledger cycle.

#### FR-090 — Nested config schema (Option A)

**Decision.** Reshape `OpenBaoConfig` to the nested PRD schema. The
canonical pre-closure flat-key set sourced from `pkg/openbao/config.go`
`mapstructure` tags (the actual on-disk shape) and the migration table in
`contracts/broker-config.md` §Removed vs. Old Schema is **removed** — there
is no backward-compat aliasing layer. The removed set is, in full:
`kv_mount`, `kv_version`, `path_prefix`, `timeout`, `health_timeout`,
shared `auth.mount_path`, `auth.jwt.signing_key_file` (renamed to
`auth.jwt.key_file` under the nested JWT block), `auth.jwt.subject`,
`tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`.
`timeout` and `health_timeout` are promoted to hard-coded unexported
defaults (`defaultRequestTimeout = 10 * time.Second`,
`defaultHealthTimeout = 2 * time.Second`) and removed from the public YAML
surface — operators cannot override them under this schema. The only new
public PRD fields permitted are `audience` and `role` inside `auth.jwt`:
`audience` is **REQUIRED** when `auth.method == "jwt"`, and `role` is
**OPTIONAL** with a Viper default of `"broker"` (per CTO addendum on
AGE-275 and PO finding `ff3a4b62` on AGE-343). Single-tenant deployments
therefore configure zero JWT fields beyond `key_file` + `audience`;
multi-tenant deployments override `role` when OpenBao's role name diverges
from the broker's default.

**Final schema.** See `specs/008-openbao-provider/data-model.md` and
`specs/008-openbao-provider/contracts/broker-config.md` for the Go struct
layout. In summary:

```yaml
provider:
  type: openbao
  openbao:
    address: "https://openbao.example.svc:8200"
    namespace: ""               # optional; propagated to client via X-Vault-Namespace
    kv:
      mount: "secret"            # was flat `kv_mount`
      version: "v2"              # was flat `kv_version`; only "v1" / "v2" accepted
      path_prefix: "agentkeeper"   # was flat `path_prefix`; validation: no leading "/", no trailing "/", no "//", no ".." (file-provider rules preserved)
    auth:
      method: "jwt"              # or "approle" | "token"
      jwt:
        mount_path: "jwt"        # per-method (was shared auth.mount_path)
        key_file: "/var/run/broker/jwt/tls.key"   # renamed from signing_key_file
        algorithm: "RS256"
        issuer: "agentkeeper-broker"
        audience: "openbao"       # REQUIRED (PRD addition)
        role: "broker"            # OPTIONAL — Viper default "broker"
        ttl: "5m"
      approle:
        mount_path: "approle"
        role_id_file: "/var/run/broker/approle/role-id"
        secret_id_file: "/var/run/broker/approle/secret-id"
      token:
        token_file: "/var/run/broker/token"
    tls:
      ca:
        file: "/etc/ssl/certs/ca.pem"       # was flat `tls.ca_cert_file`
      client:
        cert_file: "/var/run/broker/openbao/tls.crt"  # was flat `tls.client_cert_file`
        key_file:  "/var/run/broker/openbao/tls.key"  # was flat `tls.client_key_file`
      skip_verify: false
```

**Canonical-form reminders (binding across all artifacts).** The shapes
above are the authoritative form for the closure — they match
`specs/008-openbao-provider/contracts/broker-config.md` §YAML Example,
`data-model.md` §KVConfig (and §TLSConfig), and `quickstart.md` §Step 3 /
§Appendix Secret-key mappings. Any inconsistency between those documents
and this block is a reviewer-blocking drift. In particular:

- `kv.path_prefix` MUST NOT end with `/`. The `validatePathPrefix()` helper
  shared with the file-provider rejects leading `/`, trailing `/`, `//`,
  and `..`.
- `tls.ca.file` / `tls.client.cert_file` / `tls.client.key_file` are the
  only accepted paths for CA + mTLS material. The canonical pre-closure
  flat keys sourced from `contracts/broker-config.md` §Removed vs. Old
  Schema (`tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`)
  are NOT valid under the nested schema and MUST produce a validation
  error at `Validate()` time.

**File-level edits.**

- `pkg/openbao/config.go` — replace flat fields with nested `KVConfig`,
  `AuthConfig { JWT: JWTAuthConfig; AppRole: AppRoleAuthConfig; Token:
  TokenAuthConfig }`, and `TLSConfig` structs. Add `Namespace string`
  top-level field. Remove `Timeout` and `HealthTimeout` from the struct
  entirely; replace call sites with the unexported defaults. Rename
  `SigningKeyFile` → `KeyFile` on `JWTAuthConfig`.
- `pkg/openbao/config.go` — update `Validate()` to:
  - Require `Address` non-empty.
  - Require `KV.Mount` non-empty and `KV.Version` in `{"v1", "v2"}`.
  - Require `KV.PathPrefix` to satisfy the shared `validatePathPrefix()`
    rules: NO leading `"/"`, NO trailing `"/"`, NO `"//"`, NO `".."`.
    Empty string is valid (no prefix). These rules are the same ones
    applied to file-provider path prefixes.
  - When `Auth.Method == "jwt"`, require `Auth.JWT.KeyFile` and
    `Auth.JWT.Audience` non-empty. `Auth.JWT.Role` is **optional** and
    defaulted to `"broker"` via
    `viper.SetDefault("provider.openbao.auth.jwt.role", "broker")` in
    `cmd/secret-broker/config.go`; `Validate()` rejects only an *explicit*
    empty override (`role: ""` in YAML) with
    `"openbao: auth.jwt.role must be non-empty when explicitly set"`.
    Operators omitting the key entirely get the default and pass
    validation.
  - When `Auth.Method == "approle"`, require `RoleIDFile` + `SecretIDFile`.
  - When `Auth.Method == "token"`, require `TokenFile`.
  - `Namespace` is optional and uninterpreted (pass-through).
  - Reject any legacy flat keys found in the decoded map. The deny-list is
    sourced byte-for-byte from `contracts/broker-config.md` §Removed vs.
    Old Schema and is the single canonical reject set for `Validate()`:
    `kv_mount`, `kv_version`, `path_prefix`, `timeout`, `health_timeout`,
    shared `auth.mount_path`, `auth.jwt.signing_key_file` (renamed to
    `auth.jwt.key_file`), `auth.jwt.subject` (removed entirely),
    `tls.ca_cert_file`, `tls.client_cert_file`, `tls.client_key_file`.
    Each rejection surfaces `fmt.Errorf("openbao: legacy flat key %q is not
    supported after FR-090 reshape; see
    specs/008-openbao-provider/contracts/broker-config.md", key)`.
    Enforced via viper's `AllowEmptyEnv(false)` + an explicit
    `sliceContains`-style check inside `Validate()` against the frozen
    deny-list above. Unit-tested in `pkg/openbao/config_test.go`
    (`TestValidate_LegacyFlatKey_Rejected`).
- `cmd/secret-broker/config.go` — rewrite Viper defaults + env-var
  bindings for the nested keys (e.g.
  `AGENTKEEPER_PROVIDER_OPENBAO_KV_MOUNT`, `_AUTH_JWT_MOUNT_PATH`,
  `_AUTH_JWT_AUDIENCE`, `_AUTH_JWT_ROLE`, `_NAMESPACE`). Must include
  `viper.SetDefault("provider.openbao.auth.jwt.role", "broker")` so that
  missing `role` is resolved to `"broker"` before `Validate()` runs. The
  migration table in `contracts/broker-config.md` is the source of truth
  for the rename map and Viper default table.
- `pkg/openbao/auth.go` — drop the shared `auth.mount_path` read; each
  `*Auth` struct pulls its own `MountPath` from its config block. `jwtAuth`
  additionally reads `Audience` and `Role` and sets `aud` / `role` body
  param / derives `sub` as `"<issuer>/<role>"` at issue time (see
  `contracts/auth-method.md`).
- `pkg/openbao/provider.go` — update `New(...)` / `Open(...)` to pass
  `Namespace` to the `api.Client` via `client.SetNamespace(cfg.Namespace)`
  when non-empty.
- `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml` —
  rewrite to the nested schema. (This file lives under the new path
  post-FR-103.)
- `pkg/openbao/config_test.go` — add regression tests:
  1. `TestLoad_NestedSchema_HappyPath` — YAML round-trip with every field
     populated.
  2. `TestValidate_MissingAudience_RejectsJWT` — missing
     `auth.jwt.audience` returns error mentioning `audience`.
  3. `TestValidate_MissingRole_UsesDefault` — missing `auth.jwt.role`
     resolves to the Viper default `"broker"` and passes validation;
     asserts `cfg.Auth.JWT.Role == "broker"` after load. Companion case
     `TestValidate_ExplicitEmptyRole_Rejected` — YAML with
     `auth.jwt.role: ""` (explicit empty) still fails validation with
     `"openbao: auth.jwt.role must be non-empty when explicitly set"`.
  4. `TestValidate_LegacyFlatKey_Rejected` — YAML with top-level `kv_mount:`
     (the canonical pre-closure flat key per `pkg/openbao/config.go`
     mapstructure tags + the `contracts/broker-config.md` migration table)
     either fails strict decode or surfaces a validation error that names
     `kv.mount` as the replacement. The same test exercises the full
     canonical deny-list — `kv_mount`, `kv_version`, `path_prefix`,
     `timeout`, `health_timeout`, `auth.mount_path`,
     `auth.jwt.signing_key_file`, `auth.jwt.subject`, `tls.ca_cert_file`,
     `tls.client_cert_file`, `tls.client_key_file` — as table-driven
     sub-cases so any future drift between the YAML reject-list and the
     migration table fails the test. Strict decode is the preferred path;
     Viper's default is lenient, so `pkg/openbao/config.go` MUST call
     `viper.UnmarshalExact` or equivalent — the test pins that behavior.
  5. `TestValidate_NamespacePassThrough` — non-empty `namespace` round-trips
     without sanitization.
- `tests/system/us2_openbao_jwt_test.go` +
  `tests/system/us3_openbao_approle_test.go` — update the temporary
  `openbao_config.yaml` fixtures to the nested shape. No logic changes
  expected — the structural rename is the whole diff.

**Breaking-change mitigation.** The config reshape **is** a breaking
change for any operator who hand-crafted a YAML for 008-openbao-provider
during its `hold` period. Because 008-openbao-provider has not yet shipped
past the board-LLD gate, no production operator can be on the old shape.
The closure therefore ships **no aliasing layer** and no migration tool.
`quickstart.md` carries the new shape as the sole documented example.

#### FR-101 — Testcontainers image registry

**Decision.** Replace the Testcontainers image pin
`quay.io/openbao/openbao:latest` with `ghcr.io/openbao/openbao:latest`. The
Quay mirror has been deprecated upstream; GHCR is the canonical source
going forward (see `research.md` R-5 revise). `:latest` is retained (not
frozen to a digest) to match the rest of the repo's system-test image
policy — CI failures on upstream regressions are flagged via the normal
verification loop.

**File-level edits.**

- `tests/system/openbao_helpers_test.go` — single string replacement. The
  `testcontainers.ContainerRequest.Image` field is the only in-repo
  reference.
- `specs/008-openbao-provider/quickstart.md` — swap the two `docker
  run ...openbao:latest` invocations (dev server + compose swap note) to
  GHCR.
- `specs/008-openbao-provider/research.md` — R-5 revision note.

No unit tests are added for FR-101 — it is a registry swap, not a behavior
change. System tests continue to run against the new image via the
existing OpenBao system-test fleet:
`tests/system/us1_openbao_read_test.go`,
`tests/system/us2_openbao_jwt_test.go`,
`tests/system/us3_openbao_approle_test.go`,
`tests/system/us4_openbao_token_test.go`,
`tests/system/us5_openbao_audit_test.go`,
`tests/system/us6_openbao_health_test.go`, and
`tests/system/us7_openbao_degraded_test.go`. All seven share the single
Testcontainers harness in `tests/system/openbao_helpers_test.go` (the only
file edited under FR-101).

#### FR-103 — Kustomize overlay path rename

**Decision.** Rename
`deploy/kustomize/secret-broker/openbao/` →
`deploy/kustomize/secret-broker/overlays/openbao/` using `git mv` so
history is preserved. Every in-repo reference is updated to the new path.
No kustomize base or other overlay is introduced — the rename is
structural hygiene aligning with the repo's `overlays/<env>` convention.

**Files updated (full list; verified via `rg`).**

- `deploy/kustomize/secret-broker/openbao/**` → moved in-tree.
- `Makefile` — update any `kustomize build
  deploy/kustomize/secret-broker/openbao` target path.
- `specs/008-openbao-provider/plan.md` — this file; references in themes
  and this addendum already use the new path.
- `specs/008-openbao-provider/quickstart.md` — all "Production note" /
  overlay references updated.
- `specs/008-openbao-provider/tasks.md` — paths updated in place (task
  numbers unchanged).

A grep regression test was added at
`scripts/tests/lint-overlay-path_test.sh` (optional, advisory) that
failed if any file outside `specs/008-openbao-provider/**` still
referenced `deploy/kustomize/secret-broker/openbao/` (the pre-closure
path). The lint was **advisory** — no CI gate depended on it under
this closure. **Post-AGE-394 (commit `55dabc9`, bivas finding #5)
the advisory script has been deleted** as LLD-authored housekeeping;
FR-103 drift is now gated by §Post-Closure Gate item 6's two-glob
`rg` one-liner plus `make kustomize-check` golden-diff.

#### FR-104 + FR-105 — Cert-manager manifests + documentation

**Decision.** Add two `Certificate` resources under the new overlay path:

1. `broker-jwt-signing-key` — RS256 private key consumed by
   `auth.jwt.key_file`. Issued by the cluster-local `agentkeeper-ca`
   `Issuer` (or `ClusterIssuer` — overlay ships both samples and the
   operator picks one).
2. `broker-openbao-client` — mTLS client certificate consumed by
   `tls.client.cert_file` + `tls.client.key_file` (nested per §FR-090).
   Same issuer.

Neither `Certificate` embeds the issuer — the overlay assumes
`agentkeeper-ca` is **pre-existing** in the cluster, consistent with
cert-manager best practice. A sample `Issuer` manifest is shipped
alongside `certmanager.yaml` but is commented out so the operator makes a
deliberate choice to apply it.

`cert-manager ≥ v1.13` is documented as a prerequisite; the overlay does
**not** bundle cert-manager itself.

**File-level edits.**

- `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml`
  (new) — two `Certificate` resources as above, both in the same
  namespace as the secret-broker Deployment. Each `Certificate` produces
  a `Secret` of the same name; the Deployment volume mounts read from
  those `Secret` names.
- `deploy/kustomize/secret-broker/overlays/openbao/kustomization.yaml` —
  append `certmanager.yaml` to the `resources` list.
- `deploy/kustomize/secret-broker/overlays/openbao/README.md` (new) —
  document:
  - cert-manager version floor (`≥ v1.13`).
  - `agentkeeper-ca` `Issuer` / `ClusterIssuer` expectation and sample
    manifests.
  - `Secret` → ConfigMap path mapping (e.g. `broker-jwt-signing-key` →
    `/var/run/broker/jwt/tls.key`, `broker-openbao-client` →
    `/var/run/broker/openbao/tls.crt` + `.../tls.key`).
  - Rotation semantics (cert-manager auto-renews at 2/3 TTL; **the
    broker reads PEM materials once at startup and does NOT hot-reload
    them** — the JWT signing key is consumed in `jwtissuer.NewIssuer`,
    and mTLS client credentials are materialised in
    `provider.NewProvider` via `apiCfg.ConfigureTLS`; the reused
    `*api.Client` in `token_lifecycle.retryReauth` never rebuilds its
    transport; a Pod restart **within the cert `duration` window is
    mandatory** before Day 60 (JWT) / Day 90 (mTLS). The canonical
    mitigation is `reloader.stakater.com/auto: "true"` on the
    secret-broker Deployment so a rollout fires automatically when
    cert-manager rewrites the underlying `Secret`. AGE-359 H1).
- `specs/008-openbao-provider/quickstart.md` — new *Cert-manager
  Prerequisites (Production Overlay)* section links the overlay README
  and MUST match the no-hot-reload rotation semantics above
  byte-for-byte (AGE-359 H1 plan-side drift closure).

No `pkg/openbao` code changes are required — the broker already reads PEM
files from configured paths; cert-manager simply produces those paths via
`Secret` volume mounts.

### Test Coverage Summary (binding)

The following tests MUST be added or updated under this closure. All
other test files remain untouched.

| Scope | File | Test(s) added/updated | FR | Make target |
|-------|------|-----------------------|----|-------------|
| Unit | `pkg/openbao/token_lifecycle_test.go` | `TestRetryReauth_RenewSelfFailure_RecordsCounter`, `TestRetryReauth_ReauthLoginFailure_RecordsCounter`, `TestRetryReauth_BackoffExhausted_RecordsCounter`, `TestRetryReauth_Success_NoErrorCounter` | FR-041 | `make test` (aggregator defined at `Makefile:93` as `test: test-unit test-system`; unit half at `Makefile:99–100` covers `./pkg/...`) |
| Unit | `pkg/openbao/provider_test.go` | `TestMapHealthReason_*` (table; 8 rows — 6 canonical reasons + nil-error/nil-`*api.HealthResponse` + non-ResponseError-wrapped error) | FR-060 | `make test` |
| Unit | `pkg/openbao/config_test.go` | `TestLoad_NestedSchema_HappyPath`, `TestValidate_MissingAudience_RejectsJWT`, `TestValidate_MissingRole_UsesDefault`, `TestValidate_ExplicitEmptyRole_Rejected`, `TestValidate_LegacyFlatKey_Rejected`, `TestValidate_NamespacePassThrough`, `TestValidate_TLSClient_RequiresBothCertAndKey`, `TestValidate_SkipVerifyWithoutCA_Rejected`, `TestValidate_KVPathPrefix_RejectsTraversal` | FR-090 (TLS rows additionally pin the FR-104 cert-manager surface under `Validate()`) | `make test` |
| Unit | `cmd/secret-broker/config_test.go` | `TestLoadConfig_OpenBaoNestedDefaults` (asserts Viper defaults for the nested schema — `provider.openbao.auth.jwt.role == "broker"` and `provider.openbao.kv.version == "v2"` (string) per `contracts/broker-config.md` §Removed vs. Old Schema row `kv_version (int) → kv.version (string "v1"/"v2")` and §FR-090 `Validate()` bullet 2 `KV.Version ∈ {"v1", "v2"}`; does NOT assert `provider.openbao.timeout` or `provider.openbao.health_timeout` as public-key defaults because FR-090 removes both from the public YAML surface — the request-timeout and health-timeout values live as unexported constants in `pkg/openbao/config.go` per §FR-090 Decision), `TestLoadConfig_OpenBaoNestedEnvBindings` (asserts env vars `AGENTKEEPER_PROVIDER_OPENBAO_AUTH_JWT_{AUDIENCE,ROLE,KEY_FILE,MOUNT_PATH}`, `AGENTKEEPER_PROVIDER_OPENBAO_KV_{MOUNT,VERSION,PATH_PREFIX}`, `AGENTKEEPER_PROVIDER_OPENBAO_TLS_{CA_FILE,CLIENT_CERT_FILE,CLIENT_KEY_FILE,SKIP_VERIFY}`, and `AGENTKEEPER_PROVIDER_OPENBAO_NAMESPACE` bind to the nested struct fields via `viper.BindEnv`), `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected` (asserts that a legacy flat-key YAML — `provider.openbao.kv_mount`, `provider.openbao.kv_version`, `provider.openbao.path_prefix`, `provider.openbao.timeout`, `provider.openbao.health_timeout`, `provider.openbao.auth.mount_path`, `provider.openbao.auth.jwt.signing_key_file`, `provider.openbao.auth.jwt.subject`, `provider.openbao.tls.ca_cert_file`, `provider.openbao.tls.client_cert_file`, `provider.openbao.tls.client_key_file` — produces a clear loader error rather than silently binding into an adjacent field; `timeout` and `health_timeout` are explicitly present in this deny-list because FR-090 removes them from the public YAML surface entirely) | FR-090 (broker-side wiring) | `make test` |
| System | `tests/system/us6_openbao_health_test.go` | `TestHealth_Uninitialized_ReportsReason`, `TestHealth_Sealed_ReportsReason` (standby skipped via `t.Skipf`) | FR-060 | `make test-system` (runs `kustomize-check` as prerequisite per `Makefile:127`) |
| System | `tests/system/us2_openbao_jwt_test.go` | Fixture YAML updated to nested shape; `aud` + `role` asserted in login body | FR-090 | `make test-system` |
| System | `tests/system/us3_openbao_approle_test.go` | Fixture YAML updated to nested shape (per-method `mount_path`) | FR-090 | `make test-system` |
| System | `tests/system/openbao_helpers_test.go` | Image pin swap (no new test); system suite exercises GHCR image end-to-end | FR-101 | `make test-system` |
| Kustomize render + golden-diff | `deploy/kustomize/secret-broker/overlays/openbao/` | `make kustomize-check` (`Makefile:110–117`) renders the overlay and diffs against the committed golden manifest; any structural drift (kustomization.yaml base/overlay composition, configmap/secret wiring, or base changes leaking into the overlay) fails the gate | FR-103 | `make kustomize-check` (also runs as a prerequisite of `make test-system` per `Makefile:127`) |
| Kustomize render + golden-diff | `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` (+ `kustomization.yaml` entry wiring it into the overlay) | `make kustomize-check` golden-diff pins both `Certificate` resource `metadata.name` values (`broker-jwt-signing-key`, `broker-openbao-client`), their `spec.issuerRef.{name,kind}`, their `spec.secretName` targets, their `spec.privateKey.algorithm`+`size`, and the secret-broker Deployment volume wiring — byte-for-byte against the committed golden manifest. Strictly stronger than a schema-only `kubeval` / `kubeconform` gate would have been (which only validates the schema envelope, not the specific resource names/refs), so no separate `kubeval` target is required under this closure | FR-104 + FR-105 | `make kustomize-check` |
| Lint (advisory) | `scripts/tests/lint-overlay-path_test.sh` (landed Phase 16a, removed AGE-394) | Grep-based tripwire for old overlay path; non-gating; deleted in commit `55dabc9` (bivas finding #5). FR-103 drift is now gated by §Post-Closure Gate item 6's two-glob `rg` one-liner plus `make kustomize-check` golden-diff. | FR-103 | (none — advisory target retired) |

### Make-target contract (binding)

The closure pre-PR gate is the ten items in §Post-Closure Gate, which invoke
the constitution-required targets defined in the root `Makefile`: `make test`
(aggregator at `Makefile:93` = `test-unit` + `test-system`; unit half at
`Makefile:99–100` runs `go test … ./pkg/... ./internal/... ./cmd/...`, system
half at `Makefile:127–128` runs `-tags=system` with `kustomize-check` as a
prerequisite), `make test-system` (`Makefile:127–128`), `make kustomize-check`
(`Makefile:110–117` — renders the overlay and diffs against the committed
golden manifest under
`deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`;
`make kustomize-regenerate` at `Makefile:122–125` is the documented way to
refresh the golden when the overlay change is intentional), `make fmt`
(`Makefile:140–143`), `make lint` (`Makefile:136–138`), and `make vulncheck`
(`Makefile:145–147`). No new Makefile target is introduced by this closure —
the §Scope boundary declaration *"Makefile (for FR-103 path references
only)"* holds. Implementation agents MUST invoke the make targets by name
(no `go test` / `kubectl kustomize` / `gofmt` direct substitutions) so the
gate matches what CI and reviewers run; target-name divergence is a scope
drift. Items 6 and 7 of §Post-Closure Gate are two `rg` regression
tripwires (FR-103 overlay path and FR-101 `quay.io` residue) that have no
Makefile target — they are one-line shell invocations.

### Post-Closure Gate (AGE-341)

Before the PR lands, **all ten gates below MUST pass locally on the closure
PR branch**:

1. Both parallel reviews (Product Owner + Codex LLD Reviewer) return `PASS`
   with zero findings at any severity.
2. CTO creates the second board-LLD approval referencing AGE-342 and the
   two review sub-issues.
3. `make test` passes locally — the constitution-named aggregator at
   `Makefile:93` (`test: test-unit test-system`) runs both the unit
   surface (`Makefile:99–100`: `go test … ./pkg/... ./internal/...
   ./cmd/...`, which picks up both `pkg/openbao/*_test.go` and
   `cmd/secret-broker/config_test.go`) and the system surface
   (`Makefile:127–128`, with `kustomize-check` as a prerequisite). This
   item is bound to the constitution's `make test` target verbatim per
   `.specify/memory/constitution.md` §Delivery Workflow line 108.
4. `make test-system` passes locally — the `Makefile:127–128` recipe runs
   `-tags=system` with `kustomize-check` as a prerequisite, so the overlay
   render + golden-diff gate for
   `deploy/kustomize/secret-broker/overlays/openbao/` runs implicitly on
   every `make test-system` invocation and enforces the FR-104/FR-105
   `Certificate` resource structure (the golden file anchors the two
   `metadata.name` values `broker-jwt-signing-key` +
   `broker-openbao-client` and the secret-broker Deployment volume wiring).
5. `make kustomize-check` passes standalone as well, so a reviewer running
   only the render gate without the full system-test suite still sees a
   PASS/FAIL signal. The `Makefile:110–117` recipe renders the overlay and
   diffs against the committed golden manifest — any structural drift in
   `certmanager.yaml`, `kustomization.yaml`, configmap/secret wiring, or
   base-overlay composition fails the gate. This is the canonical
   FR-104/FR-105 manifest-structure gate; no separate `kubeval` target is
   required because the golden-diff pins `metadata.name`, `spec.issuerRef`,
   `spec.secretName`, and `spec.privateKey.*` byte-for-byte — strictly
   stronger than a schema envelope check.
6. `rg "secret-broker/openbao"` — outside the new overlay path itself and
   outside `specs/008-openbao-provider/**` — returns zero hits (FR-103
   regression tripwire).
7. `rg "quay\.io/openbao" --glob '!specs/008-openbao-provider/**' .`
   returns **zero hits** at PR-land time (FR-101 regression tripwire). The
   two pre-Commit-B references in `tests/system/openbao_helpers_test.go`
   are transitional and MUST be rewritten to `ghcr.io/openbao/openbao:latest`
   by Commit B per §Execution Ordering step 2; the gate runs **after**
   Commit B has landed. The audit-trail mentions inside
   `specs/008-openbao-provider/**` are excluded by design so that this
   closure's rationale remains readable.
8. `make fmt` leaves the working tree clean — `gofmt -s -w .` and
   `goimports -w .` produce zero diff against HEAD, proving every file in
   the closure touches a canonically-formatted state (constitution
   §Delivery Workflow line 107; `Makefile:140–143`).
9. `make lint` passes with zero warnings — `golangci-lint run ./...` exits
   0 across the whole module (constitution §Delivery Workflow line 107;
   `Makefile:136–138`). Any warning-level finding, including `revive`,
   `errcheck`, `gosec`, `staticcheck`, or `gocritic` advisories touched by
   the FR-041 / FR-060 / FR-090 runtime edits, blocks the gate.
10. `make vulncheck` reports zero High or Critical vulnerabilities —
    `govulncheck ./...` exits 0 across the whole module (constitution
    §Delivery Workflow line 108; `Makefile:145–147`). Any new
    vulnerability introduced by the FR-041 / FR-060 / FR-090 code edits
    (including by indirect dependencies pulled in through an upgraded
    `github.com/openbao/openbao/api/v2` minor bump) blocks the gate.

If any gate fails, the PR is held. Re-opening this addendum for new scope
requires a fresh board directive under AGE-341 or a successor ID — this
closure does not self-extend.

### Execution Ordering (binding)

Implementation MUST land in this order so each commit leaves the tree
green:

1. **FR-103 path rename (commit A).** `git mv` the overlay directory and
   update every in-repo reference. No behavior changes; tree MUST still
   build and test-green.
2. **FR-101 image pin (commit B).** Single-line Testcontainers edit; runs
   existing system tests against the new image.
3. **FR-090 config reshape (commit C, largest).** Bundles
   `pkg/openbao/config.go` struct reshape + `cmd/secret-broker/config.go`
   defaults/env + overlay configmap rewrite + fixture YAML updates + new
   unit tests (including `cmd/secret-broker/config_test.go`). MUST be
   atomic — splitting leaves the tree red between commits.
4. **FR-041 OTel counter (commit D).** `otel.go` + `token_lifecycle.go` +
   new unit tests.
5. **FR-060 health reasons (commit E).** `provider.go` + `provider_test.go`
   + `us6_` system test extensions.
6. **FR-104 + FR-105 cert-manager manifests (commit F).** New
   `certmanager.yaml` + overlay `README.md` + `kustomization.yaml` append
   + quickstart section.
7. **Docs closure (commit G).** This addendum itself + supporting artifact
   updates (`research.md`, `data-model.md`, `contracts/*.md`,
   `quickstart.md`, root `AGENTS.md`). Lands last so the doc commit can
   reference the final code shape.

Commits A–F MAY be parallelized across agents only if each individual
commit still builds green in isolation; in practice C blocks D/E (runtime
changes reference the new config struct), so the shortest linear path is
A → B → C → {D, E} → F → G.

### Review Tracks (AGE-341 override)

Two sub-issues are opened under AGE-275 for parallel review; both MUST
return `PASS` with zero findings before the CTO issues the second
board-LLD approval:

1. **LLD Review: OpenBao Closure** — Product Owner
   (`500c672b-88a9-4ef0-8b25-3b9ca216d9fb`). Scope: PRD fidelity of
   FR-041, FR-060, FR-090, FR-101, FR-103, FR-104, FR-105; `reason`
   taxonomy for FR-041 and FR-060 strings match PRD language; nested
   schema matches PRD Option A.
2. **LLD Audit: OpenBao Closure** — Codex LLD Reviewer
   (`1dfc93e7-ebcc-4fdd-b454-69d9c34df133`). Scope: LLD internal
   consistency (plan.md ↔ tasks.md ↔ contracts/* ↔ data-model.md ↔
   quickstart.md ↔ research.md), file-level edit list completeness, test
   coverage sufficiency, execution ordering viability.

The board-LLD approval that follows MUST be created by the CTO only (per
Company Policy; the override from AGE-341 relaxes the *one-per-feature*
cap but not the *creator* restriction).

---

## Phase 17 Re-Plan (AGE-359) — Merged Four-Reviewer Gate Remediation

**Revision-history anchor.** This section is logged in §Appendix A —
Revision History as the `R11 (AGE-359)` row (2026-04-19). It is a
docs-only re-plan produced on top of the Phase 16 closure artifacts at
HEAD `f463194`; the Per-FR Decisions, Test Coverage Summary, Make-target
contract, Post-Closure Gate, Execution Ordering, and Review Tracks above
are NOT retracted — Phase 17 appends a remediation layer, it does not
re-open Closure scope or Company Policy #9.

**Authority.** Four-reviewer gate on Phase 16 closure (HEAD `f463194`)
returned **4 / 4 FAIL**:

| Lane | Sub-issue | Verdict | Top severity |
| ---- | --------- | ------- | ------------ |
| Code Reviewer | [AGE-354](/AGE/issues/AGE-354) | FAIL (NEEDS RE-PLANNING) | Low × 2 |
| Codex Code Reviewer | [AGE-355](/AGE/issues/AGE-355) | FAIL | **Critical** |
| Quality Reviewer | [AGE-356](/AGE/issues/AGE-356) | FAIL | **High** × 2 |
| CISO Security Reviewer | [AGE-357](/AGE/issues/AGE-357) | FAIL (INSECURE) | **High** |

Per AGENTS.md §3 *Re-Planning from Review Findings* and the four-reviewer
gate's zero-deferral policy, all findings across the four lanes are
merged into a single remediation plan here, de-duplicated by file +
behavior and normalized to the highest reviewer-assigned severity.

**Scope boundary (binding, narrower than Closure Addendum).** Phase 17
MAY touch only:

- `deploy/kustomize/secret-broker/overlays/openbao/**` (C1 scheme flip,
  M2 orphan secret removal, H1 reloader annotation + README rewrite,
  golden-diff regeneration).
- `specs/008-openbao-provider/plan.md` and `specs/008-openbao-provider/tasks.md`
  (this re-plan, L1 signature fix, L2 checkbox flip, H1 plan-side
  rotation language).
- `specs/008-openbao-provider/quickstart.md` (H1 plan-side rotation
  language parity).
- `pkg/openbao/auth.go` (L3 `role_id` redaction).
- `pkg/openbao/config.go` (L5 skip_verify+ca INFO-log).
- `pkg/openbao/provider.go` (L6 `openbao_auth_total` attribute parity,
  L8 `mapError` 401/403 merge, L3-adjacent logging).
- `pkg/openbao/token_lifecycle.go` (L6 attribute parity, L7 switch
  flattening).
- `pkg/openbao/provider_test.go`, `pkg/openbao/token_lifecycle_test.go`,
  `pkg/openbao/auth_test.go` (H2 + M3 test additions).
- `tests/system/us2_openbao_jwt_test.go`, `tests/system/us3_openbao_approle_test.go`
  (H2 positive system-test assertions).
- `cmd/secret-broker/config.go` and `cmd/secret-broker/config_test.go`
  (M1 `UnmarshalExact` switch + regression test).

Testcontainers image (`:latest` — FR-101 L4 advisory) is explicitly
**OUT OF SCOPE** for Phase 17 remediation — see §Findings Accepted
As-Is below.

**Governance locks carried forward from Phase 16.**

- **PLAN-FREEZE-ish.** Only Phase 17 entries are appended to
  `specs/008-openbao-provider/plan.md` / `tasks.md` under AGE-359. The
  Per-FR Decisions, Test Coverage Summary, Make-target contract,
  Post-Closure Gate, Execution Ordering, Review Tracks, and Appendix A/B
  of the Closure Addendum are NOT rewritten — they are the still-binding
  baseline for six-FR closure.
- **NO NEW SCOPE.** Phase 17 closes merged gate findings only. Any
  apparent additional need surfaced during implementation MUST be
  escalated via Task Owner → PE → CTO, not silently addressed.
- **FOUR-REVIEWER GATE.** After Phase 17g Post-Gate passes, the Task
  Owner MUST re-run the parallel Code + Codex + Quality + CISO gate on
  the post-Phase-17 HEAD. Zero findings at any severity is required
  before PR creation. No per-reviewer PASS is transferable across the
  17f rebase — the rebase rewrites all SHAs between `ad3fa01..HEAD`
  (content-identical per CISO binding constraint below, but SHA-fresh).

### Phase 17 Findings — Merged, De-duped, Severity-Normalized

Reviewer sources and timestamps: Code Reviewer ([AGE-354](/AGE/issues/AGE-354)
R? 19:20:19Z), Codex Code Reviewer ([AGE-355](/AGE/issues/AGE-355) — **updated**
19:38:51Z re-review supersedes 19:20:19Z verdict; Task Owner reconciliation
addendum on [AGE-359](/AGE/issues/AGE-359) at 19:44:01Z), Quality Reviewer
([AGE-356](/AGE/issues/AGE-356) 19:20:19Z), CISO ([AGE-357](/AGE/issues/AGE-357)
R? 19:20:19Z + [AGE-358](/AGE/issues/AGE-358) binding follow-up comment
`88a13fc4` at 19:36:37Z). The Codex 19:38 re-review replaces the 19:20 Codex
bill (1 Critical + 2 High) with the refined Codex bill (Verification drift +
1 High FR-060 `503` taxonomy + 1 Medium mTLS-cert rotation docs). Dropped
19:20 Codex items (C1 overlay `http://`, H1 JWT-rotation-docs half, H2 FR-090
system-test) are **not** de-scoped — they are carried forward in Phase 17a /
17b / 17c per the zero-deferral policy until Phase 17g re-verifies HEAD.

| ID | Severity | Title | Source lanes | Decision |
| -- | -------- | ----- | ------------ | -------- |
| C1 | Critical | Production overlay ships plain `http://` while mounting mTLS material — FR-105 never exercised | Codex 19:20 (carried forward per zero-deferral; Codex 19:38 did not re-flag) | Fix in 17a (scheme flip on configmap `:20` **and** `:35` + overlay-lint tripwire + sibling sweep + CISO binding 5-criteria) |
| C2 | Critical | Commit-format violations (`tasks(...)` not in whitelist; `4e50c60` missing `#ai-powered`) | Quality | Fix in 17f via **option (primary)** — `git rebase -i reword` (message-only, zero tree diff per CISO constraint); rebase + SHA-pin refresh **atomic within Phase 17f** per CISO R10.2 tamper-detection constraint |
| H1 | High | Cert-rotation docs vs. implementation — multi-document drift (README + plan.md + quickstart.md) — covers **both** halves: (a) JWT signing-key re-read requires Pod restart via Stakater Reloader, and (b) mTLS client cert is **not** re-read on token re-auth — rollout is mandatory (Codex 19:38 Codex-M1 refinement) | CISO + Codex 19:20 + Codex 19:38 Codex-M1 (mTLS half) + Quality | Fix in 17b via **option (b)** — docs-only rewrite that explicitly distinguishes JWT (re-read on Pod restart) from mTLS client cert (NOT re-read; cached `*api.Client`) + Stakater Reloader annotation on Deployment patch |
| H2 | High | Missing FR-090 system-test coverage (derived `sub` + non-default AppRole `mount_path`) | Codex 19:20 (carried forward per zero-deferral; Codex 19:38 did not re-flag; CISO acceptance criterion #3 now also anchors wire-level mTLS evidence into the same system-test scope) | Fix in 17c — extended to add a **wire-level mTLS handshake assertion** (CISO C1 criterion #3) |
| H3 | High | `mapHealthReason` classifies every `*api.ResponseError.StatusCode == 503` as `"server sealed"`; OpenBao normalizes real sealed/uninitialized/standby into the decoded health body — a raw `503` at this layer is the upstream/proxy-unavailable case and must fall through to `"server unreachable"` (`pkg/openbao/provider.go:558-560` + `pkg/openbao/provider_test.go:430` test fixture) | **Codex 19:38 (new)** | Fix in 17e — drop the `case http.StatusServiceUnavailable: return "server sealed"` branch so non-2xx without a specific taxonomy row falls through to `"server unreachable"`; add regression test asserting a proxy/LB 503 maps to `"server unreachable"`; update `pkg/openbao/provider_test.go` `TestMapHealthReason_Sealed` to assert the happy path via `resp.Sealed=true` health-body flag only |
| M1 | Medium | Broker loader `cmd/secret-broker/config.go:115` uses `v.Unmarshal` instead of `v.UnmarshalExact` | CISO | Fix in 17e via **option (i)** — switch to `UnmarshalExact` + regression test |
| M2 | Medium | Orphan `secret.yaml` (+ `secret-broker-openbao-tls`) in overlay | CISO | Fix in 17a (delete + kustomization.yaml update + golden regen + README table) |
| M3 | Medium | FR-041 positive-firing test coverage gap on 3 of 6 reason buckets | Quality | Fix in 17d |
| L1 | Low | FR-060 artifact-vs-code drift — extends to **three** locations: `plan.md:410-446` §Per-FR Decisions FR-060 (Decision wording + Table A row for HTTP 503 + helper file-level-edits signature), `tasks.md:5514` T252 (HTTP 503 + `SealStatus.Sealed=true` test assertion is pre-H3 logic), and `tasks.md:5524` T259 (helper signature `*api.SealStatusResponse` is the pre-Phase-16e pre-closure signature — code is `*api.HealthResponse`) | Code + **Codex 19:38 Verification drift (extension)** | **Fixed in this re-plan commit for plan.md:444-449** (file-level edits FR-060); remaining L1 scope (plan.md:410-427 Decision+Table, tasks.md:5514 T252, tasks.md:5524 T259) addressed as part of **Phase 17f Step 6.5 L1 artifact-refresh commit** (message-only artifact refresh, not part of the rebased commits) |
| L2 | Low | `tasks.md` checkbox drift — 48 of 71 Phase 16 closure tasks still `[ ]` despite green gates | Code + Codex Verification (both 19:20 and 19:38) | Fix in 17f (trailing doc-only commit after rebase) |
| L3 | Low | AppRole `role_id` leaked into error interpolation (`pkg/openbao/auth.go:145`) | CISO | Fix in 17e |
| L4 | Low | Testcontainers image uses mutable `:latest` (`tests/system/openbao_helpers_test.go:36`) | CISO (advisory) | **Accepted as-is per PRD §FR-101** — see §Findings Accepted As-Is |
| L5 | Low | `tls.skip_verify=true && ca.file!=""` silently ignores CA | CISO (advisory) | Fix in 17e (startup INFO log) |
| L6 | Low | `openbao_auth_total` attribute-set drift (`{method}` in `NewProvider` vs. `{method, reason="reauth"}` in `tryReauthLogin`) | Quality | Fix in 17e (add `reason="initial"` on NewProvider path) |
| L7 | Low | `tryReauthLogin` empty-token switch has redundant cases | Quality (cosmetic) | Fix in 17e (flatten switch to if/else) |
| L8 | Low | `mapError` 401/403 branches structurally identical | Quality (cosmetic) | Fix in 17e (merge into one case) |

Severity rollup after de-dup: **2 Critical, 3 High, 3 Medium, 8 Low** = 16
fix-level items — all fix-level, no deferrals (the L4 advisory is *scoped
out*, not deferred — see the scope-vs-deferral distinction documented in
Revision History row R5.10 and re-affirmed here). Rollup increases by 1
compared to my 19:43 pre-reconciliation commit because H3 was added by the
Codex 19:38:51Z re-review.

### CISO Binding C1 Acceptance Criteria (from AGE-358 comment `88a13fc4` §3)

The CISO follow-up comment at 19:36:37Z enumerates five mandatory verification
items that CISO will check on post-Phase-17 HEAD before issuing a C1 PASS.
These are acceptance gates, not optional:

1. **Configmap scheme** — `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml`
   lines `:20` **and** `:35` both use `https://openbao:8200`. (Scope note:
   both lines must change; my 19:43 pre-reconciliation commit only called out
   `:20`.)
2. **TLS-enable gate scheme-predicated at config + provider layers (closed
   by Phase 18).** The pre-Phase-18 code did **not** enforce this predicate
   — `Config.Validate()` only checked `Address == ""`, and
   `pkg/openbao/provider.go:83` called `apiCfg.ConfigureTLS(...)`
   unconditionally. Independent code verification by CTO / Task Owner /
   SE on HEAD `bffe83a` confirmed the plan-vs-code drift documented on
   [AGE-368](/AGE/issues/AGE-368). Board approval
   [f723ad23](/AGE/approvals/f723ad23-284c-471b-9986-ad91f16993ca)
   granted Option A — the bounded Phase 18 re-plan lands (a) a scheme
   predicate in `pkg/openbao/config.go`'s `Config.Validate()` that
   rejects any `cfg.Address` without an `https://` prefix when any TLS
   material (`TLS.CA.File`, `TLS.Client.CertFile`, `TLS.Client.KeyFile`)
   is configured, and (b) a defensive mirror of the same predicate
   directly above the `ConfigureTLS` call in `pkg/openbao/provider.go`
   (defense-in-depth — if a future refactor moves config loading off
   the public surface, the provider-local guard still holds). After
   Phase 18 lands, **no silent plaintext fallback path** exists on
   either the config-load or provider-bootstrap surface, and the gate is
   exercised end-to-end by the new configmap. See §Phase 18 Re-Plan and
   tasks.md §Phase 18 for the binding scope and T326 / T327 file-level
   edits.
3. **mTLS client cert presented on the wire** — integration/system-test
   evidence that the first `/sys/health` probe against a TLS-terminating
   Testcontainers OpenBao **succeeds with the mounted client cert and fails
   without it**. Unit-test coverage of "cert file loads" is explicitly
   insufficient for this criterion.
4. **NetworkPolicy egress matches scheme/port** — if FR-105 shifts from
   8200/http to 8200/https or a different port, `deploy/kustomize/**/networkpolicy*.yaml`
   egress rules are updated accordingly.
5. **Sibling sweep** — one-shot ripgrep on the new HEAD:
   `rg "http://" deploy/kustomize/ -n | rg -v "^\s*#"` — any hit targeting
   a credential backend (openbao, vault, aws-kms, etc.) blocks closure.

Acceptance criterion #3 is **load-bearing**: the C1 root cause is "material
provisioned but never exercised", so a PASS requires wire-level evidence that
the mTLS handshake actually happens. Phase 17c file-level edits are extended
to cover this criterion (see §Phase 17c — FR-090 system-test coverage (H2 +
CISO C1 criterion #3)). Phase 17a file-level edits are extended to cover
criteria 1 + 2; Phase 17g gates cover criterion 5 (sibling sweep) and
wire-level mTLS integrity check. Criterion 4 is a new §File-level edit in
Phase 17a conditional on the current overlay shipping a NetworkPolicy that
references `openbao:8200` — if none exists, the criterion is satisfied
vacuously and the SE records that finding in `tasks.md` §Phase 17 Execution
Notes.

### CISO C2 Atomicity Contract (from AGE-358 comment `88a13fc4` §4)

Quoted verbatim:

> Rebase without atomic pin refresh across `plan.md` / `tasks.md` creates a
> window where the SHAs I reviewed no longer match the SHAs the plan
> documents reference — that's a **tamper-detection blind spot** in my lane,
> not just a Quality concern. Landing rebase + pin refresh in a single
> PE-coordinated commit series (or one atomic squash) is the correct
> remediation shape. No objection.

Two independent reviewers (Quality for live-anchor provenance, CISO for
tamper-detection) now require the C2 remediation to land rebase + SHA-pin
refresh **atomically within Phase 17f**. Combined with the pre-existing
"message-only, zero tree diff" constraint, the C2 remediation produces
exactly three commits in a tight sequence within Phase 17f (all within the
same SE phase, no other work interleaved):

1. `git rebase -i` reword on `4e50c60` + `e36fb87` — **zero tree diff**
   (message-only). Verified with `git diff --stat phase17-pre-rebase..HEAD`
   producing empty output.
2. `docs(008-openbao-provider): #ai-powered refresh SHA pins in plan.md /
   tasks.md to post-rebase equivalents` — **sole purpose** is SHA-pin refresh
   (if any drift is discovered by the post-rebase ripgrep scan). If the scan
   reports zero drift, this commit is **not** created (the atomicity contract
   is satisfied vacuously; document the zero-drift scan result in
   Execution Notes).
3. `docs(008-openbao-provider): #ai-powered flip 48 Phase 16 closure task
   checkboxes after Phase 17 remediation` — the L2 checkbox-flip trailing
   commit that lives **outside** the rebased range per the CISO message-only
   constraint.

The three commits land in the SE's Phase 17f work unit with no other work
interleaved — this is the "single PE-coordinated commit series" the CISO
endorses. If a Phase 17f SHA-pin refresh is needed (commit 2), it MUST land
before any other agent activity against the branch so the `plan.md` /
`tasks.md` SHAs stay self-consistent with the rebased history.

### Per-Phase Decisions (binding)

#### Phase 17a — Overlay config correctness (C1 + M2)

**Decision.** Flip the OpenBao address in
`deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml:20` from
`http://openbao:8200` to `https://openbao:8200` so the already-mounted
cert-manager-issued mTLS material is actually exercised by the provider
(FR-105 now enforced end-to-end). Delete the orphan
`deploy/kustomize/secret-broker/overlays/openbao/secret.yaml` (both
`secret-broker-openbao` Opaque with empty `signing-key.pem` and
`secret-broker-openbao-tls` `kubernetes.io/tls` with empty
`ca.crt`/`tls.crt`/`tls.key` are unreferenced after the Phase 16f
cert-manager cutover) and drop it from `kustomization.yaml`'s `resources:`
list. Regenerate `overlay-rendered.golden.yaml` via
`make kustomize-regenerate` and drop the corresponding row from the
overlay `README.md` Contents table. Add an overlay-specific scheme lint
so a plain-`http://` regression on `openbao.address` fails a tripwire
(see §File-level edits below; lives at
`scripts/tests/lint-overlay-http-scheme_test.sh` and is invoked by
Phase 17g Gate 9). The Closure Addendum §Test Coverage Summary
(binding) is NOT rewritten under the PLAN-FREEZE-ish lock — Phase 17
test additions are enumerated per-phase in this section and in the
corresponding tasks.md T279–T321 entries.

**Rationale.** C1 is the worst finding in the merged set precisely
because mTLS material is *provisioned-but-unused*: cert-manager issues
`broker-openbao-client`, kustomize mounts it at
`/var/run/broker/openbao/{tls.crt,tls.key}`, and `pkg/openbao/provider.go`
enables TLS only when `cfg.Address` starts with `https://` — the current
overlay never takes the TLS branch. The scheme flip is a one-byte config
change; the overlay lint prevents the same drift from reappearing.

**File-level edits.**

- `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml` —
  **both** line 20 `address: "http://openbao:8200"` **and** line 35 (any
  second scheme reference — e.g. health-probe target or peer URL)
  `http://openbao:8200` → `https://openbao:8200` (CISO acceptance
  criterion #1). The SE MUST `rg '"http://openbao:8200"' deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml`
  before committing and assert the scan returns zero hits.
- `pkg/openbao/provider.go` — **no code edit in Phase 17a**. Independent
  verification by CTO / Task Owner / SE on HEAD `bffe83a` (see
  [AGE-368](/AGE/issues/AGE-368)) confirmed that the pre-Phase-18
  `NewProvider` path at line 83 calls `apiCfg.ConfigureTLS(...)`
  unconditionally — no scheme predicate above the call, and
  `Config.Validate()` does not enforce one either. CISO acceptance
  criterion #2 is therefore formally **not yet satisfied** at Phase 17a
  HEAD. The tripwire is deferred to **Phase 18** (board approval
  [f723ad23](/AGE/approvals/f723ad23-284c-471b-9986-ad91f16993ca)
  granted Option A on 2026-04-20): Phase 18 adds a scheme predicate to
  `Config.Validate()` (primary enforcement) and a defensive mirror
  above `ConfigureTLS` (defense-in-depth) that together refuse
  plain-`http://` addresses whenever any TLS material
  (`TLS.CA.File` / `TLS.Client.CertFile` / `TLS.Client.KeyFile`) is
  configured. Phase 17a remains scoped to the overlay configmap flip
  (FR-105 value correctness) only — the code-level tripwire lives in
  Phase 18 per the AGE-368 re-plan lock carve-out. Phase 17g Gate 11
  wording is rewritten by Phase 18 to assert the new predicate is
  present in both `pkg/openbao/config.go` and `pkg/openbao/provider.go`
  (see §Phase 17g Gate 11 below and tasks.md T321a / T330).
- `deploy/kustomize/secret-broker/overlays/openbao/secret.yaml` —
  deleted (one file, two stanzas).
- `deploy/kustomize/secret-broker/overlays/openbao/kustomization.yaml` —
  remove the `- secret.yaml` line from `resources:` (line 6).
- `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml` —
  regenerated via `make kustomize-regenerate` to reflect the scheme flip
  and `secret.yaml` removal.
- `deploy/kustomize/secret-broker/overlays/openbao/README.md` — drop the
  `secret.yaml` row from the Contents table (if present); update any
  address examples from `http://openbao:8200` → `https://openbao:8200`.
- `deploy/kustomize/secret-broker/overlays/openbao/networkpolicy*.yaml` —
  **conditional (CISO acceptance criterion #4)**: run `rg -l
  "openbao" deploy/kustomize/secret-broker/overlays/openbao/networkpolicy*.yaml 2>/dev/null`;
  if any file exists and references the previous `http://openbao:8200`
  port/scheme, update egress rules to match the new `https://openbao:8200`.
  If the overlay does not ship a NetworkPolicy manifest that references
  `openbao` egress, record the vacuous-satisfaction result in
  `tasks.md` §Phase 17 Execution Notes and skip this edit.
- `scripts/tests/lint-overlay-http-scheme_test.sh` (new) — `sh` tripwire
  with **two** assertions (CISO acceptance criterion #5 — sibling sweep):
  (a) `rg "address: \"http://openbao"` in the overlay configmap returns
  zero hits; (b) `rg "http://" deploy/kustomize/ -n | rg -v "^\\s*#"`
  returns zero hits for any line matching credential-backend hostnames
  (`openbao|vault|aws-kms|azure-kv|gcp-kms`). The script MUST self-exclude
  so it does not flag its own comment-embedded regex literals. Mirrors
  the pattern of `scripts/tests/lint-overlay-path_test.sh` (FR-103
  tripwire) for self-exclusion. **Post-AGE-394 update (bivas finding
  #4, commit `55dabc9`):** this advisory shell tripwire — and the
  paired `scripts/tests/lint-overlay-path_test.sh` FR-103 tripwire —
  were both deleted as LLD-authored non-gating housekeeping. The
  runtime scheme predicate landed in Phase 18b (T325 /
  `pkg/openbao/config.go` + T326 / `pkg/openbao/provider.go`)
  remains the authoritative CISO criterion #2 enforcement surface
  and still rejects `http://` whenever TLS material is configured.
  FR-103 / FR-105 overlay drift is now gated by the §Post-Closure
  Gate `rg` one-liners (items 6 and 7) plus `make kustomize-check`
  golden-diff — no advisory shell script survives in the tree.

#### Phase 17b — Docs-vs-code rotation drift (H1, two halves: JWT + mTLS)

**Decision (option b, AGE-341-scope-matching).** The broker does NOT
hot-reload PEM materials in-process — but the drift is **two-sided** and
the docs MUST say so explicitly to close Codex-19:38 Codex-M1 alongside
the original Codex-19:20 H1 / CISO rotation-docs finding:

- **JWT signing-key half (re-read on process startup).**
  `jwtissuer.NewIssuer` reads `keyFile` once at startup, zeros the
  in-memory bytes, and caches the parsed key. Every `tryReauthLogin` call
  then uses the cached in-memory key — it is **not** re-read from disk on
  token re-auth. A cert-manager rewrite of `broker-jwt-signing-key`
  produces fresh PEM on disk; a Pod restart (via Stakater Reloader or
  manual `kubectl rollout restart`) is required before the broker starts
  signing with the new key. Until the restart, the broker keeps minting
  JWTs signed with the stale private key.
- **mTLS client cert half (NOT re-read, ever — Codex 19:38 Codex-M1).**
  `provider.NewProvider` calls `apiCfg.ConfigureTLS(...)` **once** with
  file paths at startup, which bakes the cert into the cached
  `*api.Client`'s HTTP transport. `token_lifecycle.retryReauth` reuses
  the same `*api.Client` and **never rebuilds its HTTP transport**, so a
  cert-manager rewrite of `broker-openbao-client` produces fresh PEM on
  disk that the broker cannot see until the provider is recreated —
  which only happens on Pod restart. The README must state this
  explicitly: **"mTLS client cert rotation requires Pod restart (via
  Reloader or rollout); re-auth alone will NOT pick up rotated cert
  material."** The two halves share the same mitigation (Pod restart via
  Stakater Reloader), but the root-cause is different — JWT is "re-read
  on startup, cached in-process"; mTLS is "configured on transport
  creation, never re-read". Rewriting the docs to match this reality is
  the AGE-341 scope-matching fix; adding `fsnotify` / `SIGHUP` /
  in-process reloader hooks or rebuilding `*api.Client` on re-auth would
  be pure code scope-creep and is NOT chosen (per Codex 19:38 remediation
  option "either correct README OR implement client rebuild-on-reauth" —
  the docs-correction option is chosen for AGE-341 scope fidelity).

Add `reloader.stakater.com/auto: "true"` to the secret-broker Deployment
spec.template.metadata.annotations so Stakater Reloader (documented as a
cluster-wide prerequisite, same tier as cert-manager ≥ v1.13) rolls the
broker whenever cert-manager rewrites `broker-jwt-signing-key` **or**
`broker-openbao-client`. The rollout consumes fresh PEM material on the
next `NewIssuer` / `NewProvider` invocation for **both** halves
simultaneously; no in-process reload is promised for either half.

**Rationale.** Day 60 (JWT keypair rotation) currently produces
`reauth_login_failed` because the broker keeps minting JWTs signed with
the stale private key. Day 90 (mTLS `NotAfter`) produces permanent
`degraded` because the cached `*api.Client` keeps using the expired
client cert. Both are production outages. The docs-only fix closes the
operator-expectation gap; the Stakater Reloader annotation gives
operators a canonical auto-rollout path that does not require adding a
reloader loop inside the broker.

**File-level edits.**

- `deploy/kustomize/secret-broker/overlays/openbao/README.md` §Rotation
  Semantics — rewrite to: (a) state explicitly that the broker does NOT
  hot-reload certificate materials; (b) remove the "No Pod restart is
  required" line; (c) state that a Pod restart within the cert duration
  window is **mandatory**; (d) recommend
  `reloader.stakater.com/auto: "true"` on the Deployment as the
  canonical mitigation; (e) document Stakater Reloader as a cluster-wide
  prerequisite alongside cert-manager.
- `deploy/kustomize/secret-broker/overlays/openbao/deployment-patch.yaml` —
  add
  `spec.template.metadata.annotations.reloader.stakater.com/auto: "true"`
  so the overlay ships with the mitigation active.
- `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml` —
  regenerated to reflect the new annotation.
- `specs/008-openbao-provider/plan.md` — §FR-104 + FR-105 *File-level
  edits* rotation bullet rewritten to match (already applied in this
  re-plan commit; see the `- no in-process hot-reload` insertion above).
- `specs/008-openbao-provider/quickstart.md` — §Cert-manager
  Prerequisites (Production) rotation paragraph rewritten to match
  plan / README byte-for-byte (no hot-reload, Pod restart required
  within cert duration, Stakater Reloader recommendation).

#### Phase 17c — FR-090 system-test coverage (H2 + CISO C1 criterion #3)

**Decision.** Add end-to-end positive assertions for the most drift-prone
schema/auth contract so `us2` and `us3` inspect actual OpenBao login
payloads instead of trusting unit-level fakes. Additionally, add a
**wire-level mTLS handshake assertion** to close CISO acceptance
criterion #3 (C1 PASS requires wire-level evidence that the mounted
mTLS client cert is actually presented on the TLS handshake, not just
a "cert file loads" unit check).

**File-level edits.**

- `tests/system/us2_openbao_jwt_test.go` — assert the JWT login body
  carries the derived `sub == "<issuer>/<role>"` plus the configured
  `aud` and `role` values (not just `role` + presence-of-`jwt`). Capture
  the login payload via a transparent HTTP request hook on the
  `testcontainers`-managed OpenBao client.
- `tests/system/us3_openbao_approle_test.go` — parameterize the login
  against a non-default `auth.approle.mount_path` (e.g.
  `approle-custom/`) and assert the resulting login URL reflects the
  custom path.
- `pkg/openbao/auth_test.go` — extend `jwtAuth.Login` unit coverage so
  the asserted login body is the full derived-`sub` shape (`issuer`,
  `aud`, `role` all inspected), not only `role` + presence-of-`jwt`.
- `tests/system/us0_openbao_mtls_test.go` (new, CISO acceptance
  criterion #3) — start an OpenBao Testcontainer fronted by a TLS
  termination proxy (e.g. `nginx` or `stunnel` in a second container)
  configured with `ssl_verify_client on` + a trusted CA that accepts the
  broker's mTLS client cert only. Two sub-tests:
  1. **Positive — cert presented.** Start the broker with
     `tls.cert.file` + `tls.key.file` pointed at a freshly issued pair
     signed by the trusted CA. Assert the first `/sys/health` probe
     succeeds (broker `Healthy=true`), i.e. the mTLS handshake
     completed with the client cert.
  2. **Negative — cert absent.** Start the broker with
     `tls.cert.file`/`tls.key.file` unset. Assert the first `/sys/health`
     probe fails with `Healthy=false` + `Reason="server unreachable"`
     (TLS handshake rejects the client; no cert presented).

  This test closes CISO acceptance criterion #3 by proving the cert is
  **presented on the wire**, not merely "loaded from disk at startup".
  It complements H2's login-body assertions by anchoring the TLS
  transport layer in a system test. Note that this test exercises the
  happy path of `pkg/openbao/provider.go`'s TLS-enable gate (CISO
  acceptance criterion #2) — any regression that silently falls back to
  plaintext would fail the negative sub-test.

#### Phase 17d — FR-041 reason-bucket coverage (M3)

**Decision.** Add the three missing positive-firing tests so every one
of the six buckets in the FR-041 `openbao_token_renewal_errors_total`
taxonomy (published in `pkg/openbao/doc.go:28-46` as a stable external
contract) has at least one end-to-end assertion.

**File-level edits — `pkg/openbao/token_lifecycle_test.go`.**

- `TestRetryReauth_ContextCancelled_RecordsCounter` — cancel `ctx`
  mid-backoff; assert the `reason="context_cancelled"` counter fires
  exactly once.
- `TestRetryReauth_LookupSelfFailure_RecordsCounter` — `fakeAuthMethod`
  returns a wrapped `errLookupSelfTokenMismatch`; assert the
  `reason="lookup_self_failed"` counter fires exactly once.
- `TestRetryReauth_EmptyClientToken_RecordsCounter` — `fakeAuthMethod`
  returns `(&api.Secret{Auth: &api.SecretAuth{ClientToken: ""}}, nil)`;
  assert the `reason="empty_client_token"` counter fires exactly once.

#### Phase 17e — Defense-in-depth + cosmetic clean-up (H3 + M1, L3, L5, L6, L7, L8)

Decisions per finding:

- **H3 (Codex 19:38 new code finding).** Drop the explicit
  `case http.StatusServiceUnavailable: return "server sealed"` branch
  from `pkg/openbao/provider.go` `mapHealthReason` (currently at line
  558-560 on HEAD `f463194`). Rationale: OpenBao surfaces real
  `Sealed=true` / `Initialized=false` / `Standby=true` in the **decoded
  health body** returned on HTTP 200, not on HTTP 503. A raw 503 at the
  `*api.ResponseError` error path is the upstream/proxy-unavailable
  case (LB, sidecar, istio-envoy, kube-proxy) and must fall through to
  `"server unreachable"` per the FR-060 Table A row "Any other non-200
  → server unreachable". The happy-path sealed detection (lines 567-572:
  `if resp.Sealed { return "server sealed" }` when `err == nil` and
  `resp != nil`) is unchanged and continues to provide the correct
  classification when OpenBao returns 200 + `Sealed=true`. File-level
  edits:
  - `pkg/openbao/provider.go` `mapHealthReason` — delete the
    `case http.StatusServiceUnavailable: return "server sealed"` line
    inside the `switch respErr.StatusCode` block. The remaining
    taxonomy rows (501 → uninitialized; 429/473 → standby) stay.
    Default fallthrough becomes `"server unreachable"` for all
    unmapped status codes including 503.
  - `pkg/openbao/provider_test.go` — update `TestMapHealthReason_Sealed`
    to assert the happy path (err=nil, `resp.Sealed=true` → `"server
    sealed"`); add a new row **`TestMapHealthReason_ProxyUnavailable503`**
    asserting a raw `*api.ResponseError{StatusCode: 503}` (no decoded
    body, e.g. from an upstream LB or proxy) maps to `"server
    unreachable"` — this is the regression test Codex 19:38 calls for.
  - No plan.md FR-060 Table A row changes in Phase 17e; the "HTTP 503
    + Sealed=true → server sealed" row is replaced in Phase 17f Step 6.5
    (L1 artifact refresh) so plan.md §Per-FR Decisions FR-060 is kept
    byte-for-byte consistent with the code AND with the broader L1
    scope extension flagged by Codex 19:38 Verification drift.
- **M1** — change `cmd/secret-broker/config.go:115` from
  `v.Unmarshal(&cfg)` to `v.UnmarshalExact(&cfg)` so the top-level
  broker config enforces FR-090 allow-list semantics end-to-end (not a
  nested-only deny-list). Add a regression test
  `TestLoadConfig_TopLevelUnknownKey_Rejected` to
  `cmd/secret-broker/config_test.go` that injects a bogus top-level key
  and asserts `LoadConfig` returns an error.
- **L3** — drop `role_id=%q` from `pkg/openbao/auth.go:145`. Align with
  `jwtAuth.Login` (emits `role=%q`, a config identifier) and
  `tokenAuth.Login` (never interpolates the token value). If a
  diagnostic length signal is desired, use `role_id_len=%d` instead —
  the re-plan prefers *no interpolation at all* because the `role_id`
  length is not actionable in the error message and the `fakeApprole`
  test fakes do not require it.
- **L5** — emit one startup INFO log from
  `pkg/openbao/config.go`'s `TLSConfig.validate()` when
  `skip_verify=true && ca.file != ""`. Message:
  `openbao.tls.skip_verify_with_ca: "CA bundle ignored because skip_verify=true; retained as a belt-and-braces signal only"`.
  No validation error; INFO-level only.
- **L6** — align the attribute set on `openbao_auth_total`. NewProvider
  emits `{method}`; `tryReauthLogin` emits `{method, reason="reauth"}`.
  Decision: add `attribute.String("reason", "initial")` to the
  NewProvider emission site so the dashboard sees one time series split
  by a canonical `reason` attribute (`initial`/`reauth`). No test
  changes required beyond the existing `authTotal` assertions — the
  tests should be updated to assert the `reason` attribute presence on
  both paths.
- **L7** — flatten `token_lifecycle.go:386-393` outer `if` + inner
  `switch` into `if / else if / else`. No behaviour change; existing
  counter + error assertions remain green.
- **L8** — merge `provider.go:360-363` 401/403 branches into
  `case respErr.StatusCode == http.StatusForbidden, respErr.StatusCode == http.StatusUnauthorized:`.
  Existing `mapError` unit tests remain green.

#### Phase 17f — Commit reword + SHA-pin refresh + checkbox flip (C2 + L2)

**Sequential, LAST before Post-Phase-17 Gate.** This phase is
executed only after Phase 17a / 17b / 17c / 17d / 17e land, because the
rebase rewrites every SHA between `ad3fa01..HEAD`. Phase 14 T180/T181
(§Phase 15 Execution Notes) establishes the precedent: a tree-only
integrity check (`git diff --stat phase17-pre-rebase..HEAD` must be
empty after the rebase) gates acceptance.

**CISO SCOPE CONSTRAINT (binding — quoted verbatim from AGE-358 comment
`d681ece4` and AGE-359 issue body):**

> **Commit message-only changes. Zero diff to tree content on `e36fb87`
> and `4e50c60`.**

**CISO rationale (verbatim paraphrase, AGE-358 comment `d681ece4`).** A
secret-management platform requires auditable commit provenance. If tree
content shifts during the reformat, every reviewer's verdict on the old
SHAs is rendered against a discarded history and the re-review on the
new HEAD becomes a full-history re-scan instead of a bounded delta
review. With the message-only guarantee the CISO's re-review scopes
cleanly to the remediation delta only.

**Decision — option (primary).** Rebase with `reword` on the two
offending commits. The alternative (amending `tasks`, `plan`, `spec` to
the conventional-commit-type whitelist in
`docs/organization/agents/{quality-reviewer,code-reviewer,codex-code-reviewer,ciso}/AGENTS.md`)
is explicitly *not* chosen because (a) the CISO issued a binding scope
constraint designed for option (primary); (b) keeping the whitelist
tight preserves auditable commit provenance across every future feature;
(c) the Phase 14 T180/T181 precedent for message-only reword is already
well-understood by the SE pipeline.

**Execution sequence.**

1. `git tag phase17-pre-rebase` on the current `008-openbao-provider`
   HEAD (whatever it is after Phase 17a–17e land).
2. Capture pre-rewrite `git log --format='%H %s' ad3fa01..HEAD` into
   tasks.md §Phase 17 Execution Notes for the CISO's delta review.
3. `git rebase -i ad3fa01` and flip `pick`→`reword` on exactly two
   lines:
   - `4e50c60` → new message:
     `docs(008-openbao-provider): #ai-powered add Phase 16 closure tasks (T208–T278) for AGE-341 six-FR gap remediation`
   - `e36fb87` → new message:
     `fix(008-openbao-provider): #ai-powered fix T274 rg invocation to self-exclude FR-103 tripwire script (AGE-353)`
   Both messages end with the mandatory `Co-Authored-By: Paperclip
   <noreply@paperclip.ing>` trailer.
4. Capture post-rewrite `git log --format='%H %s' ad3fa01..HEAD` into
   tasks.md §Phase 17 Execution Notes. Subjects/order identical to
   step 2, SHAs fresh.
5. Run `git diff --stat phase17-pre-rebase..HEAD` — MUST be empty
   output. Capture into Execution Notes as the CISO tree-only integrity
   check.
6. **Step 6 — Checkbox flip (L2).** Flip the 48 `[ ]`→`[X]` checkboxes
   in `specs/008-openbao-provider/tasks.md` for Phase 16 closure tasks
   actually completed by commits Phase 16a–Phase 16g (T214-T241,
   T250-T262, T271-T273, T275-T278; T274 already flipped post-amended-rg
   re-run). Land as a **separate trailing `docs(...)` commit** with a
   standard conventional-commit message and the mandatory trailer.
   This commit is NOT part of the rebase — the CISO binding constraint
   prohibits any tree change inside the rebased range.
7. **Step 6.5 — L1 artifact refresh (Codex 19:38 Verification drift
   extension).** In a **separate `docs(...)` commit** inside the same
   atomic Phase 17f commit series (CISO C2 atomicity contract), refresh:
   - `specs/008-openbao-provider/plan.md:410-427` §Per-FR Decisions
     FR-060 — update the Decision sentence from "MUST map
     `*api.ResponseError.StatusCode`..." to explicitly state the
     body-flag-preferred taxonomy (error-path 501/429/473 taxonomy +
     default fallthrough "server unreachable"; 200 happy-path with
     `resp.Sealed/Initialized/Standby` body flags for operational
     state). Remove the "HTTP 503 + `Sealed=true` → server sealed" row
     (it was already dead code per H3 — OpenBao normalizes sealed into
     the 200 body, not the 503 error path).
   - `specs/008-openbao-provider/tasks.md:5514` T252 — rewrite
     `TestMapHealthReason_Sealed` assertion text from "HTTP 503 with
     `SealStatus.Sealed=true` returns `server sealed`" to "HTTP 200
     with `resp.Sealed=true` returns `server sealed`" (matches H3
     Phase 17e code change).
   - `specs/008-openbao-provider/tasks.md:5524` T259 — rewrite the
     helper signature from `mapHealthReason(err error, sealStatus
     *api.SealStatusResponse) string` to `mapHealthReason(err error,
     resp *api.HealthResponse) string` (matches the Phase 16e
     implementation that is already shipped on HEAD). This is a
     T259-closure task-description refresh, not a re-open of T259
     itself.

   These three artifact refreshes are semantic continuations of the
   19:43 re-plan commit's plan.md:444-449 fix — same root cause,
   broader scope exposed by Codex 19:38 Verification drift. Land them
   **together** in one `docs(...)` commit so the L1 closure is atomic
   and the pre-/post-refresh diff is trivially auditable.
8. **Step 7 — SHA-pin refresh (CISO C2 atomicity contract).** Run
   `rg '\b[0-9a-f]{7,}\b' specs/008-openbao-provider/plan.md
   specs/008-openbao-provider/tasks.md` and rewrite any post-rebase
   drift. Baseline check at plan-time (HEAD `f463194`): no existing
   SHA references in plan.md or tasks.md point at Phase 16 commits —
   the `ad3fa01` anchor (R10.2 live-anchor contract) is *upstream* of
   the rebase target and is preserved. Land in a **dedicated commit**
   (separate from 6 and 6.5) titled `docs(008-openbao-provider):
   #ai-powered refresh post-rebase SHA pins in plan.md / tasks.md`
   **only if** the ripgrep scan reports non-zero drift. If the scan
   reports zero drift, skip this commit and record the
   `zero-drift` scan result verbatim in `tasks.md` §Phase 17 Execution
   Notes (the atomicity contract is satisfied vacuously — CISO
   acceptance of R10.2 is preserved because the rebased range's
   upstream anchor `ad3fa01` never moves).
9. **Step 8 — Force-push.** `git push --force-with-lease
   origin 008-openbao-provider` (Task Owner coordinates; Software
   Engineer executes under the standard `git push --force-with-lease`
   policy). The force-push is constrained to the feature branch; `main`
   is untouched.

**Atomicity contract (binding, CISO AGE-358 comment `88a13fc4` §4).**
Steps 3 + 6 + 6.5 + (conditional) 7 land as a **single Phase 17f commit
series** with no other agent activity interleaved against the
`008-openbao-provider` branch. The series satisfies the CISO "rebase +
pin refresh in a single PE-coordinated commit series" requirement. The
SE MUST hold the branch lock (or equivalent sequencing agreement with
the Task Owner) for the full duration of the Phase 17f work unit. If
any external push lands between Step 3 and Step 7, the SE MUST re-run
the `rg` scan, reconcile the drift, and amend Step 7 — do NOT leave the
branch with stale SHA pins.

### Phase 17g — Post-Phase-17 Gate (AGE-359) — 12-gate Pre-Re-Review Verification

Before the Task Owner re-runs the parallel four-reviewer gate, all 12
gates below MUST pass locally on HEAD after Phase 17f lands. Gates 11 +
12 were added in the 19:44Z Codex delta / 19:36Z CISO criteria
reconciliation commit — gate count grew from 10 to 12:

1. `make fmt` leaves the tree clean (`gofmt -s -w .` + `goimports -w .`
   produce zero diff).
2. `make lint` reports zero warnings.
3. `make test-unit` PASS — includes new M3 tests (three
   `TestRetryReauth_*_RecordsCounter`), new M1 regression test,
   updated `pkg/openbao/auth_test.go` derived-`sub` coverage, and
   **new H3 regression test** (`TestMapHealthReason_ProxyUnavailable503`
   — Codex 19:38 H3 remediation) plus updated `TestMapHealthReason_Sealed`
   (happy-path-only, body-flag-based).
4. `make test-system` PASS — includes updated `us2` derived-`sub`
   assertions, `us3` non-default `mount_path` run, and the **new
   `us0_openbao_mtls_test.go` wire-level mTLS handshake test** with
   both sub-tests (cert presented → Healthy=true; cert absent →
   Healthy=false with `"server unreachable"` Reason) — closes CISO C1
   acceptance criterion #3.
5. `make kustomize-check` PASS — golden-diff reflects C1 scheme flip
   on **both** configmap lines 20 and 35 (CISO criterion #1),
   M2 `secret.yaml` removal, H1 Stakater Reloader annotation, and any
   NetworkPolicy egress changes if the overlay ships one (CISO
   criterion #4; vacuous if no NetworkPolicy is present).
6. `make vulncheck` zero High/Critical.
7. FR-103 tripwire
   (`rg "secret-broker/openbao" --glob '!deploy/kustomize/secret-broker/overlays/openbao/**' --glob '!specs/008-openbao-provider/**' .`) —
   zero hits. Post-AGE-394 (commit `55dabc9`, bivas finding #5) the
   pre-existing `!scripts/tests/lint-overlay-path_test.sh` self-
   exclusion glob is dropped: the advisory tripwire script that
   embedded the pre-closure path literal has been deleted, so the
   two-glob form above is the authoritative invocation.
8. FR-101 tripwire
   (`rg "quay\.io/openbao" --glob '!specs/008-openbao-provider/**' .`) —
   zero hits (Phase 16g T275, unchanged).
9. Phase 17a C1 overlay-scheme tripwire + sibling sweep — RETIRED
   post-AGE-394 (commit `55dabc9`, bivas finding #4). Historical
   wording: invoked via the Phase 18 `make overlay-scheme-check`
   target (thin forwarder to the pre-existing
   `scripts/tests/lint-overlay-http-scheme_test.sh` authored by
   Phase 17a T284) with two chained assertions (zero `address:
   "http://openbao` hits in the overlay configmap + zero `http://`
   hits for credential-backend hostnames across `deploy/kustomize/`
   excluding the lint script — CISO acceptance criterion #5).
   Post-AGE-394 both the `make` target and the backing script were
   deleted as LLD-authored advisory tripwires (see tasks.md T320 /
   T327 / T361 retirement annotations). No runnable advisory tripwire
   survives; the authoritative CISO criterion #2 surface is the
   runtime predicate pair in `pkg/openbao/{config,provider}.go`
   covered by Gate 11 (step 11 below) and the FR-103 / FR-105
   overlay-drift gate is the two-glob `rg` one-liner in step 7.
10. Phase 17f CISO tree-only integrity check. **Sub-i (pre-rewrite
    SHA record):** unchanged — reviewer confirms §Phase 17 Execution
    Notes T304 captured the pre-rebase `ad3fa01..phase17-pre-rebase`
    SHA list verbatim. **Sub-ii (tree-only integrity proof):** the
    canonical proof range is
    `git diff --stat phase17-pre-rebase..5a93dfe` (the post-rebase tip
    recorded by T306) — output MUST be empty (zero bytes). Do **not**
    use `..HEAD` as the upper bound today: `HEAD` has advanced past the
    rebase tip, so `phase17-pre-rebase..HEAD` is expected to be
    non-empty because the trailing `docs(...)` commits created by T308
    (Phase 16 checkbox flip), T308a (L1 artifact refresh), and any
    Phase 18 doc commits land **outside** the proof range per the T307
    carve-out (message-only reword produces byte-for-byte tree parity
    over the rebase tip only). If the `phase17-pre-rebase` annotated
    tag no longer resolves locally (e.g., on a fresh clone), the gate
    uses the Execution-Notes-recorded SHA pair (`c3a23b5..5a93dfe`)
    directly. This gate is *reviewer-facing*, not a fresh command run
    — the SE records the stored Execution Notes line and the Task
    Owner confirms byte-for-byte before routing to the four-reviewer
    gate. See tasks.md T321 for the binding assertion form.
11. **Phase 18 CISO C1 criterion #2 — TLS-enable gate integrity
    (post-Phase-18).** Run
    `rg -n 'strings.HasPrefix\(cfg\.Address, "http://"\)' pkg/openbao/`
    (or equivalent predicate pattern — implementation MAY use
    `!strings.HasPrefix(cfg.Address, "https://")` depending on SE
    style) and assert **at least two hits**: one in
    `pkg/openbao/config.go` inside `Config.Validate()` (primary
    enforcement — rejects plain-`http://` whenever any TLS material is
    configured) and one in `pkg/openbao/provider.go` above the
    `ConfigureTLS` call at line 83 (defensive mirror). Additionally run
    `rg -n "// NOSONAR|// nolint:|// nosec" pkg/openbao/config.go pkg/openbao/provider.go`
    and assert the scheme-predicate and `ConfigureTLS` neighborhoods
    carry no lint-silencer that might mask a plaintext-fallback branch
    added in a future patch. This gate is a static-scan check, not a
    test run — output captured into `tasks.md` §Phase 18 Execution
    Notes verbatim (T330). **Pre-Phase-18 failure mode:** if
    the above `rg` returns zero hits in `pkg/openbao/config.go`, Phase
    18 has not landed yet and the gate MUST FAIL — escalate to §HALT
    per AGE-368, do not attempt to close the gate by editing wording.
12. **CISO C2 atomicity contract verification.** Run `git log --oneline
    ad3fa01..HEAD | head -20` and assert the Phase 17f commit sequence
    is exactly the tight series defined in §Phase 17f (rebased reword
    pair → optional SHA-pin refresh → L2 checkbox-flip doc commit →
    L1 artifact refresh doc commit) with **no interleaved commits from
    other agents**. Capture the full `git log` output into Execution
    Notes as the CISO tamper-detection proof.

If any gate fails, HALT. Open a Phase 17 re-plan sub-issue on the Task
Owner coordination issue — do not silently defer (zero-deferral policy
re-affirmed).

### Findings Accepted As-Is (scoped out, not deferred)

- **L4 — Testcontainers image uses mutable `:latest`** (`tests/system/openbao_helpers_test.go:36`).
  PRD §FR-101 explicitly chose `:latest` so the system-test suite
  tracks upstream OpenBao without a re-pin cadence. The CISO flagged
  this for visibility only; accepting as-is here mirrors the R5-era
  scope-vs-deferral distinction (Revision History row R5.10): *this is
  a PRD-sourced scope decision, not a remediation deferral*. If a
  future board directive changes the PRD on FR-101, a fresh re-plan
  re-opens the item — Phase 17 does not self-extend.

### Execution Ordering (Phase 17, binding)

Phase 17 commits MUST land in this order so each commit leaves the tree
green and the Phase 17f rebase touches the smallest plausible SHA
window:

1. **17a** — Overlay config correctness (C1 + M2). `git` tree touches
   only `deploy/kustomize/secret-broker/overlays/openbao/**` +
   `scripts/tests/lint-overlay-http-scheme_test.sh`. Standalone green.
2. **17b** — Docs-vs-code rotation drift (H1). Mostly `deploy/**/README.md`
   + `deployment-patch.yaml` + `quickstart.md`. Standalone green.
3. **17c** — FR-090 system-test coverage (H2 + CISO C1 criterion #3
   wire-level mTLS). `tests/system/us2_*` + `tests/system/us3_*` +
   `tests/system/us0_openbao_mtls_test.go` (new) +
   `pkg/openbao/auth_test.go`. Standalone green. Depends only on
   Testcontainers + existing broker — no cross-phase coupling.
4. **17d** — FR-041 reason-bucket coverage (M3). `pkg/openbao/token_lifecycle_test.go`
   only. Standalone green.
5. **17e** — Defense-in-depth + cosmetic (**H3** + M1, L3, L5, L6, L7,
   L8). `pkg/openbao/**` + `cmd/secret-broker/**`. Standalone green.
   H3 touches `pkg/openbao/provider.go` `mapHealthReason` (single-line
   case removal) + `pkg/openbao/provider_test.go` (regression test
   addition + existing sealed-test rewrite). All 17e touchpoints are
   disjoint from 17a/17b/17c/17d so 17e remains parallel-safe.
6. **17f** — Commit reword + L2 checkbox flip + L1 artifact refresh +
   optional SHA-pin refresh (C2 + L2 + L1 scope-extension). Rebase +
   up-to-three trailing `docs(...)` commits in a single atomic series.
7. **17g** — Post-Phase-17 Gate (**12-gate** — was 10, +2 for CISO
   criterion #2 TLS-gate integrity and CISO C2 atomicity
   verification). No commit; verification only.

17a / 17b / 17c / 17d / 17e MAY be parallelized across SE workers
because their file touchpoints are disjoint. 17f MUST be sequential and
land last. 17g is a verification checkpoint — no commit.

### Review Tracks (Phase 17)

After Phase 17g passes, the Task Owner re-runs the parallel
four-reviewer gate on the post-rebase HEAD:

| Lane | Assignee | Scope |
| ---- | -------- | ----- |
| Code Reviewer | `code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on Phase 17 delta — L1 artifact refresh + L2 checkbox flip + tree-only integrity of Phase 17f |
| Codex Code Reviewer | `codex-code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on Phase 17 delta — **H3 503 taxonomy fix (regression test + code branch removal)**, Codex-M1 mTLS rotation-doc split, Codex Verification drift closure (plan.md:410-427 + tasks.md:5514/5524 L1 refresh), all 19:20 Codex items re-verified dropped-or-resolved on new HEAD |
| Quality Reviewer | `quality-reviewer` | Manual audit — Phase 17 delta + CISO tree-only integrity check + commit-format compliance + atomicity check (rebase + SHA-pin refresh in single commit series) |
| CISO | `ciso` | Security review — **C1 FR-105 enforcement end-to-end per binding acceptance criteria #1–#5**, M1 FR-090 allow-list end-to-end, H1 rotation-doc parity (both JWT + mTLS halves), H3 proxy/LB 503 handling (no false-positive "server sealed" masking upstream outages), C2 atomicity of rebase + SHA-pin refresh |

Zero findings at any severity across all four lanes is required before
the Principal Engineer runs `make fmt / lint / test-unit / test-system /
vulncheck` for the Ship phase. PR creation on `008-openbao-provider`
remains blocked by AGE-341 until Phase 17 closes cleanly.

---

## Phase 18 Re-Plan (AGE-275 Option A) — CISO Criterion #2 Scheme-Predicate Tripwire + Gate 10(ii) Wording Fix

### Phase 18 Driver & Mandate

**Board mandate.** Approval
[f723ad23](/AGE/approvals/f723ad23-284c-471b-9986-ad91f16993ca) granted
**Option A** on 2026-04-20T07:52:57Z, authorising a **bounded** re-plan
against [AGE-275](/AGE/issues/AGE-275). The
[AGE-368](/AGE/issues/AGE-368) re-plan lock is lifted **only** for the
scope enumerated in the board comment of the same date — any re-plan
touching code, spec, or task surface outside this scope remains
PROHIBITED and MUST re-invoke the §HALT protocol from AGE-368. This
document records the plan-side surface of that bounded scope; the
tasks-side surface lives in `tasks.md` §Phase 18. The spec is NOT
modified — no new FRs, no new user stories, no new acceptance
criteria.

**Root cause.** Phase 17g Gate 11 (CISO binding criterion #2)
hard-failed on HEAD `bffe83a`. Independent verification by CTO (see
[AGE-275](/AGE/issues/AGE-275) comment 2026-04-20T00:44:35Z), Task
Owner ([AGE-368](/AGE/issues/AGE-368) §HALT escalation), and SE
([AGE-367](/AGE/issues/AGE-367) 12-gate verification) all agree on the
code facts at HEAD:

- `pkg/openbao/provider.go:83` calls `apiCfg.ConfigureTLS(...)`
  unconditionally. There is no scheme predicate above the call.
- `Config.Validate()` in `pkg/openbao/config.go:250` only checks
  `c.Address == ""`. There is no `https://` / `http://` branch.
- `plan.md:1075-1078` and `plan.md:1182-1189` asserted (pre-this-commit)
  that a `strings.HasPrefix(cfg.Address, "https://")` gate exists as
  pre-existing code near the `NewProvider` TLS-init block. It does
  not. This is a plan-vs-code drift, not a test flake — no amount of
  re-running gates will turn Gate 11 green on HEAD `bffe83a`.

The overlay configmap at
`deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml:20`
already ships `address: "https://openbao:8200"` (CISO criterion #1
landed in Phase 17a / `5a93dfe`), so there is **no active plaintext
leak today**. Criterion #2 is a **tripwire** requirement defending
against a **future** configmap drift back to `http://openbao`. It
cannot be satisfied by deployment hygiene alone — the code must refuse
plain-`http://` in combination with mounted TLS material, regardless
of what the overlay happens to ship on any given day.

### Phase 18 Decision

Close the gap at the **code layer**, not at the spec layer. Two
coordinated guards:

1. **Primary enforcement — `Config.Validate()` scheme predicate.** Extend
   `Config.Validate()` in `pkg/openbao/config.go` so it refuses any
   `cfg.Address` without an `https://` prefix when **any** TLS material
   is configured (`TLS.CA.File != ""` OR `TLS.Client.CertFile != ""` OR
   `TLS.Client.KeyFile != ""`). This fires at config-load time for every
   caller that parses the YAML — `cmd/secret-broker` production loader,
   unit tests, system tests.
2. **Defense-in-depth — `provider.go` mirror.** Add a mirror check
   immediately above the `ConfigureTLS` call in
   `pkg/openbao/provider.go`. Under the current `NewProvider(cfg
   Config, opts ...Option)` shape, `Validate()` is called at
   `pkg/openbao/provider.go:59` **before** control reaches
   `ConfigureTLS`, so the primary predicate (T325 in `Config.Validate()`)
   always fires first and the mirror (T326) is defensive-only in the
   happy path. The mirror's active enforcement role arises **if a
   future refactor removes the `Validate()` call from `NewProvider` or
   moves the scheme predicate out of `Validate()`** — the
   provider-local guard still holds in both scenarios. The CISO's
   `rg`-based Gate 11 static scan lands the assertion at the exact
   call site it defends. **Mirror's independent unit-test coverage is
   intentionally NOT attempted** under the board scope lock (no
   refactor of `NewProvider`, no unexported
   `newProviderFromValidatedConfig` helper that would synthesise a
   Validate-bypassing entry path); Phase 17g Gate 11's static scan
   fills that role instead — see §Phase 17g Gate 11 for the dual-hit
   assertion across `config.go` + `provider.go`.

Ship a repeatable CI-callable tripwire in the same phase:

3. **`make overlay-scheme-check` target — landed in Phase 18c,
   retired in AGE-394.** At Phase 18c close the existing
   `scripts/tests/lint-overlay-http-scheme_test.sh` (authored by
   Phase 17a T284) was bundled into a named `make` target so CI —
   not just the Phase 17g reviewer — surfaced future overlay drift.
   The script body was unchanged; only the make-target surface was
   new. **Post-AGE-394 (commit `55dabc9`, bivas finding #4):** both
   the `make` target and the backing shell script were deleted as
   LLD-authored advisory tripwires. The runtime scheme predicate in
   `pkg/openbao/config.go` (T325) + `pkg/openbao/provider.go` (T326)
   remains the authoritative CISO criterion #2 surface; no IaC-time
   shell advisory survives in the tree (see AGE-398 / AGE-400 L4).

**Why conditional-on-TLS-material, not unconditional `https://`?** The
board approval text explicitly permits either. This plan records the
conditional choice because plaintext HTTP remains a legitimate
**explicit-plaintext** mode — Testcontainers runs without mounted TLS,
and any operator who has deliberately opted out of TLS for a
lab/dev overlay needs the mode to keep working. The failure mode Gate
11 exists to defend against is specifically *provisioned-but-unused*
mTLS material due to scheme drift. Rejecting `http://` only when TLS
material is configured targets that exact failure without breaking
supported non-TLS deployments. Operators who want unconditional
`https://` enforcement can set their CI to the stricter pattern
themselves — at the platform level, we keep both modes valid and
refuse only the silent-fallback combination.

**Why both `Config.Validate()` and `provider.go`?** Two distinct entry
points. Validate() is the primary load-time gate — every production
`cmd/secret-broker` boot flows through `LoadConfig → Validate →
NewProvider`. The provider-local guard covers the test path and any
future refactor that constructs a `Config` literal without running it
through `Validate()`. No existing code is removed. The two predicates
are **textually identical** so they drift together or not at all — a
future reviewer who updates one MUST update the other (Phase 17g Gate
11 asserts both hits exist).

**Why no system/integration test (board Item 4 was "optional")?** The
scheme gap is a pure config-layer concern that two unit tests fully
cover. The overlay-scheme tripwire is a static-scan gate that already
runs end-to-end against the source-of-truth
`deploy/kustomize/**/*.yaml` tree, and `make kustomize-check` already
pins the rendered overlay byte-for-byte via its golden-diff. Adding a
Testcontainers system test for "broker refuses to boot on http:// +
TLS material" would exercise the same `Validate()` path the unit test
already exercises, without any additional wire-level assertion. The
plan explicitly scopes Phase 18 to unit-test coverage + static-scan
gates; the optional Item 4 system test is **not** added to keep the
scope minimal and the board delta bounded.

### Phase 18 File-Level Edits (Binding — Scope-Locked)

Any file not listed here is **out of bounds** for Phase 18. The SE
MUST NOT touch out-of-bounds files even for cosmetic reasons — that
would re-trigger the AGE-368 §HALT protocol.

- `pkg/openbao/config.go` — extend `Config.Validate()` with a scheme
  predicate. Insert immediately after the existing
  `if err := c.TLS.validate(); err != nil { return err }` block and
  before the final `return c.Auth.validate()` line (around the existing
  lines 265–268):
  ```go
  if strings.HasPrefix(c.Address, "http://") &&
      (c.TLS.CA.File != "" || c.TLS.Client.CertFile != "" || c.TLS.Client.KeyFile != "") {
      return fmt.Errorf(
          "openbao: address %q must use \"https://\" scheme when any TLS material is configured (ca.file / client.cert_file / client.key_file)",
          c.Address,
      )
  }
  ```
  `config.go` already imports `strings` (see `validateMountPath` at
  line 298) so no import edit is required. No error-type change — the
  predicate returns `fmt.Errorf` like the surrounding checks.
- `pkg/openbao/provider.go` — insert a defensive mirror immediately
  above the `ConfigureTLS` call at the existing line 83:
  ```go
  if strings.HasPrefix(cfg.Address, "http://") &&
      (cfg.TLS.CA.File != "" || cfg.TLS.Client.CertFile != "" || cfg.TLS.Client.KeyFile != "") {
      return nil, fmt.Errorf(
          "openbao: address %q must use \"https://\" scheme when any TLS material is configured",
          cfg.Address,
      )
  }
  ```
  `provider.go` **already imports `strings`** (added in Phase 17e
  commit `23e7cbd` as part of the H3 `mapHealthReason` remediation;
  see `pkg/openbao/provider.go:11`) — **no import edit is required**
  for this task. The existing `ConfigureTLS` invocation is
  **unchanged** (no removal of existing code per the board scope
  boundary). Auth / lifecycle / OTel code paths are **unchanged**.
- `pkg/openbao/config_test.go` — five `Config.Validate()` tests
  covering the predicate surface:
  - `TestValidate_HTTP_With_CAFile_Rejected` — `Address:
    "http://openbao:8200"` + `TLS.CA.File: "/etc/ca.pem"`. Asserts
    `Validate()` returns non-nil error whose `Error()` contains
    `"https://"` and `"TLS material"` substrings.
  - `TestValidate_HTTP_With_ClientCertFile_Rejected` — same shape but
    with `TLS.Client.CertFile` populated instead.
  - `TestValidate_HTTP_With_ClientKeyFile_Rejected` — same shape with
    `TLS.Client.KeyFile`.
  - `TestValidate_HTTPS_With_TLSMaterial_Accepted` — regression
    guard: `Address: "https://openbao:8200"` + full TLS material →
    `Validate()` returns nil. Should already pass on pre-Phase-18
    HEAD; kept as regression anchor against future over-firing of
    the predicate.
  - `TestValidate_HTTP_Without_TLSMaterial_Accepted` — regression
    guard for the **explicit-plaintext** mode: `Address:
    "http://openbao:8200"` + no `TLS.*` fields set → `Validate()`
    returns nil. Should already pass on pre-Phase-18 HEAD.
- `pkg/openbao/provider_test.go` — one belt-and-suspenders
  integration test:
  - `TestNewProvider_HTTP_With_TLSMaterial_Rejected` — builds a
    `Config` literal (bypasses `LoadConfig`) with `Address:
    "http://openbao:8200"` and a non-empty `TLS.CA.File` path
    string (the file need not exist — the scheme predicate MUST
    fire before any filesystem read reaches `ConfigureTLS`), calls
    `NewProvider(cfg)` (signature:
    `NewProvider(cfg Config, opts ...Option) (*Provider, error)` —
    **no `context.Context` argument**; `opts` are optional and
    unused here), and asserts:
    - `(provider, err) == (nil, <non-nil>)`;
    - `err.Error()` contains **both** `"https://"` **and**
      `"TLS material"` substrings — the scheme-predicate signature
      landed by T325 / T326.

    The error-text assertion matches the T322 pattern and is
    **REQUIRED**: without it, the pre-Phase-18 `ConfigureTLS`
    file-read failure (`"openbao: configuring TLS: open
    /etc/ca.pem: no such file or directory"`) would satisfy a
    bare `(nil, non-nil err)` assertion vacuously, meaning T323
    would PASS on pre-Phase-18 HEAD and fail to detect the drift
    Phase 18 exists to close. Use `t.Log(err)` to capture the
    observed error for reviewer inspection.

    **Mirror-isolation caveat (binding).** `NewProvider(cfg
    Config, opts ...Option)` calls `cfg.Validate()`
    **unconditionally** at `pkg/openbao/provider.go:59`, so the
    primary predicate landed by T325 inside `Config.Validate()`
    always fires first.
    `TestNewProvider_HTTP_With_TLSMaterial_Rejected` is therefore
    a **belt-and-suspenders integration test** — it cannot
    isolate the `provider.go` defensive mirror (T326) from the
    primary predicate (T325). The board scope lock explicitly
    prohibits refactoring `NewProvider` or adding an unexported
    `newProviderFromValidatedConfig` helper that would synthesise
    a Validate-bypassing entry path. Consequently, T326's
    **independent** coverage comes from **Phase 17g Gate 11**
    (CISO binding criterion #2 static scan — asserts ≥2 `rg` hits
    of the scheme-predicate pattern across
    `pkg/openbao/config.go` and `pkg/openbao/provider.go`, plus a
    lint-silencer sibling scan) rather than from a dedicated
    mirror-isolation unit test. See §Phase 17g Gate 11 and
    tasks.md T321a.
- `Makefile` — **historical Phase 18 edit, retired post-AGE-394.** At
  Phase 18c close a new target was added alongside the existing
  lint/test targets:
  ```make
  .PHONY: overlay-scheme-check
  overlay-scheme-check:
  	bash scripts/tests/lint-overlay-http-scheme_test.sh
  ```
  It was inserted between `kustomize-check` and `vulncheck` and
  registered in the consolidated `.PHONY` group. The backing script
  `scripts/tests/lint-overlay-http-scheme_test.sh` (authored by Phase
  17a T284) was left unchanged — Phase 18 only bundled it into a
  named `make` target so CI could depend on it
  by name. **Post-AGE-394 reality (bivas finding #4, commit
  `55dabc9`):** both the `overlay-scheme-check` target and the
  backing shell script were deleted as LLD-authored advisory
  tripwires. The runtime scheme predicate landed by T325 inside
  `Config.Validate()` and mirrored by T326 in
  `pkg/openbao/provider.go` remains the authoritative CISO
  criterion #2 surface; no IaC-time advisory shell replacement
  landed (see AGE-398 CISO defense-in-depth record and AGE-400 L4
  ride-along). This bullet is retained as historical audit context
  rather than a currently-live Makefile edit description — the
  `Makefile` hunk described here is no longer present on
  `008-openbao-provider` HEAD.
- `specs/008-openbao-provider/tasks.md` — T321 Gate 10 sub-ii and
  T321a Gate 11 wording fixes, plus the new §Phase 18 task entries
  (T322–T330) and a new `#### Phase 18 Execution Notes` sub-section
  (T330). See tasks.md §Phase 18 for the binding task list.
- `specs/008-openbao-provider/plan.md` — this commit. §Phase 17a
  `pkg/openbao/provider.go` bullet (lines ~1182), §CISO Binding C1
  Acceptance Criteria #2 (lines ~1075), §Phase 17g Gates 9 / 10 / 11
  rewritten to match Phase 18 code reality. Appendix A revision
  history row R11.2 added. No other plan content is mutated.

**Total code delta estimate (pre-review):** ~30 LOC production code in
`pkg/openbao/config.go` + `pkg/openbao/provider.go`; ~60 LOC test code
across `config_test.go` + `provider_test.go` (six new test
functions); ~4 LOC `Makefile`; spec/plan/tasks doc edits. Well under
the board's "~30 LOC + ~3 tests" estimate from the approval payload;
the extra three test functions are regression guards the plan makes
explicit to defend against predicate drift in future refactors — no
new scope, only codified expectations.

### Phase 18 Out-of-Scope (Lock Still In Force)

Per the binding approval text:

- **No** refactor of `NewProvider` auth, lifecycle, or OTel code paths.
- **No** change to the `ConfigureTLS` invocation site beyond the
  inserted scheme predicate above it.
- **No** new spec-level requirements — no new FRs, no new user
  stories, no new PRD acceptance criteria, no new edge cases in
  `spec.md`.
- **No** change to CISO acceptance criteria #1, #3, #4, #5 — this
  re-plan closes only criterion #2.
- **No** change to the 12-gate battery on
  [AGE-367](/AGE/issues/AGE-367) beyond rewording Gates 9, 10(ii), and
  11. **No Gate 13 is introduced** — at Phase 18 the
  `make overlay-scheme-check` target was invoked inside the existing
  Gate 9 (rewording above) rather than as a standalone gate, keeping
  the battery count at **12**. The board scope explicitly permitted
  a Gate 13 "if PE proposes one"; this plan recorded the decision to
  fold the (since-retired) `make` target into Gate 9 instead, so the
  gate count stayed stable and the command surface stayed narrower
  for reviewers. **Post-AGE-394 (commit `55dabc9`, bivas finding #4):**
  the `make overlay-scheme-check` target is gone; Gate 9 has no
  runnable surface on HEAD (see §Phase 17g Gate Reconciliation Gate
  9 bullet and tasks.md T320 / T361 retirement annotations). The
  12-gate count is unchanged as a historical battery — the
  currently-authoritative overlay-scheme guard is the runtime
  predicate in `pkg/openbao/{config,provider}.go` (Gate 11).
- **No** extension of Phase 18 across multiple phases — all edits land
  in a single sequential SE work unit (four commits, see §Phase 18
  Execution Ordering).

Any finding, refactor, or spec edit outside this list MUST re-invoke
the AGE-368 §HALT protocol. The PE, PO, Task Owner, and SE are each
individually responsible for rejecting scope creep at their handoff
points. A reviewer who observes drift during the four-reviewer re-gate
MUST file a sub-issue on the Task Owner coordination issue and escalate
to the CTO before any code edit lands.

### Phase 17g Gate Reconciliation (updated wording, summary)

The Phase 17g gate list is **not** re-ordered and the gate count stays
at **12**. Three gate descriptions are rewritten in this commit to
match the post-Phase-18 code reality and close the Gate 10 sub-ii
wording defect identified in the board scope:

- **Gate 9 (C1 overlay-scheme tripwire + sibling sweep) — RETIRED
  post-AGE-394.** At Phase 18c close this gate's invocation surface
  was updated from a direct shell call
  (`scripts/tests/lint-overlay-http-scheme_test.sh`) to the new
  `make overlay-scheme-check` target (T327). Script body,
  assertions, and gate semantics were unchanged. **Post-AGE-394
  (commit `55dabc9`, bivas finding #4):** both the `make` target
  and the backing shell script were deleted as LLD-authored advisory
  tripwires; Gate 9 has no runnable command surface on HEAD. The
  authoritative currently-gating FR-103 / FR-105 drift verification
  is the two-glob `rg` one-liner in §Post-Closure Gate items 6–7
  plus `make kustomize-check` golden-diff. The runtime CISO
  criterion #2 predicate is covered by Gate 11's two-hit `rg`
  assertion across `pkg/openbao/config.go` + `pkg/openbao/provider.go`.
- **Gate 10 sub-ii (CISO tree-only integrity check).** Canonical proof
  range pinned to `git diff --stat phase17-pre-rebase..5a93dfe` (the
  post-rebase tip recorded by T306) with an explicit clarifier that
  trailing `docs(...)` commits (T308, T308a, and any Phase 18 doc
  commit) land **outside** the proof range per the T307 carve-out.
  Reviewers MUST NOT use `..HEAD` as the upper bound — HEAD has
  advanced past the rebase tip and the `HEAD`-based command is expected
  to be non-empty. See tasks.md T321 (renumbered sub-ii clause) and
  §Phase 17g Gate 10 above for the binding assertion form.
- **Gate 11 (CISO criterion #2 TLS-enable gate integrity).**
  Rewritten from "exactly one hit in `pkg/openbao/provider.go`" to
  "at least two hits — one in `pkg/openbao/config.go` inside
  `Config.Validate()` and one in `pkg/openbao/provider.go` above
  the `ConfigureTLS` call". Lint-silencer sibling scan extended to
  include `pkg/openbao/config.go` alongside
  `pkg/openbao/provider.go`. Static-scan framing preserved. Exact
  commands captured in tasks.md T321a (reworded by T329) and §Phase
  18 Execution Notes (T330).

### Phase 18 Execution Ordering

Phase 18 is **sequential**, not parallel. All edits land in a single
SE work unit as a **four-commit atomic series**, mirroring the Phase
17f atomicity contract the CISO endorsed for tamper-detection (see
§Phase 17f CISO C2 Atomicity Contract). Each commit is standalone
green (compiles, full `make test` passes) and includes the mandatory
`Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer plus the
`#ai-powered` subject tag:

1. **Failing-tests commit** — `test(008-openbao-provider): #ai-powered
   phase 18 add scheme-predicate failing tests (AGE-275 Option A)`.
   Lands T322 (3 `Config.Validate()` reject tests), T323 (1
   `NewProvider` belt-and-suspenders integration test — asserts
   `(nil, err)` plus `err.Error()` contains `"https://"` AND
   `"TLS material"`), T324 (2 regression-guard tests).
   Post-commit state: six tests compile, **four fail** (T322 three
   on the reject error-text assertion + T323 one on the
   end-to-end error-text assertion — T323's pre-T325 error text is
   the `ConfigureTLS` file-read failure, which contains neither
   required substring), two pass as regression anchors.
2. **Implementation commit** — `feat(008-openbao-provider): #ai-powered
   phase 18 add scheme-predicate tripwire in Config.Validate + provider
   defensive mirror (AGE-275 Option A)`. Lands T325 (config.go) + T326
   (provider.go). Post-commit state: all six tests pass; full
   `make test` green; no regressions.
3. **Build-target commit** — `build(008-openbao-provider): #ai-powered
   phase 18 add make overlay-scheme-check target (AGE-275 Option A)`
   (commit `a4a3721`). Lands T327 (Makefile). Post-commit state:
   `make overlay-scheme-check` exits 0. **Post-AGE-394 note:** both
   the `make` target and the backing shell script were subsequently
   deleted as LLD-authored advisory housekeeping (commit `55dabc9`,
   bivas finding #4); the historical `a4a3721` commit remains in
   the branch history.
4. **Docs commit** — `docs(008-openbao-provider): #ai-powered phase 18
   record execution notes (AGE-275 Option A)`. Lands T330 (new
   `### Phase 18 Execution Notes` sub-section in tasks.md). T328 and
   T329 are verification-only companion tasks that re-confirm the
   Gate 10 sub-ii + Gate 11 wording landed by the preceding PE doc
   commit (this current commit) — no tree side-effect, so T328 and
   T329 do **not** produce commits on their own. Tree diff of the
   docs commit is confined to `specs/008-openbao-provider/tasks.md`
   only.

No other agent activity may land on the branch between these four
commits; any interleaved commit triggers the AGE-368 §HALT protocol.
The `plan.md` edits that document Phase 18 (this section + §Phase 17a
bullet + §CISO Binding criterion #2 + §Phase 17g gate wording +
§Appendix A R11.2) land in a separate PE doc commit **before** the
SE starts Phase 18 (see `tasks.md` §Phase 18 sequencing notes).

### Phase 18 Review Tracks

After Phase 17g re-runs green on post-Phase-18 HEAD, the Task Owner
re-invokes the four-reviewer parallel gate. Review scope per lane:

| Lane | Assignee | Scope |
| ---- | -------- | ----- |
| Code Reviewer | `code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on the Phase 18 delta — scheme-predicate correctness, Config.Validate() / provider.go parity, error-message quality, test-case coverage, no regression in Phase 17 tests. |
| Codex Code Reviewer | `codex-code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on the Phase 18 delta — same scope plus drift detection between the two predicate sites (`config.go` ↔ `provider.go`) and lint-silencer sibling scan of both files. |
| Quality Reviewer | `quality-reviewer` | Manual audit — plan ↔ code parity on §Phase 18 File-Level Edits, four-commit atomicity, commit-format compliance (Co-Authored-By + `#ai-powered` + conventional-commit subject), tasks.md ↔ plan.md ↔ code cross-artifact alignment, Gate 9 / 10(ii) / 11 wording parity. |
| CISO | `ciso` | Security review — CISO criterion #2 end-to-end closure; no new attack surface introduced by the predicate (check error message does not leak secrets); defensive mirror does not silently mask config errors; regression-guard tests correctly codify explicit-plaintext mode. (Historical: Phase 18 also shipped `make overlay-scheme-check` as a deterministic advisory tripwire; that target was retired in AGE-394 commit `55dabc9` — the runtime predicate in `pkg/openbao/{config,provider}.go` remains the authoritative CISO criterion #2 surface.) |

Zero findings at any severity across all four lanes is required before
PE runs Ship-phase validation gates. PR creation on
`008-openbao-provider` remains blocked by AGE-341 / AGE-368 until
Phase 18 closes cleanly and the four-reviewer re-gate PASSes.

---

## Phase 19 Re-Plan (AGE-379) — R6 Merged Four-Reviewer Gate Remediation

**Revision-history anchor.** This section was logged in §Appendix A —
Revision History as the `R12 (AGE-379)` row (2026-04-20, PE commit
`dce7f0a`) and **amended in place under the `R13 (AGE-379 board-ack
narrowing)` row** (2026-04-20, PE commit `<this-commit>`). It is an
append-only remediation layer on top of Phase 18 artifacts at HEAD
`a443e68`; §Phase 17 Re-Plan, §Phase 18 Re-Plan, and every prior
section remain the binding baseline.

**Board-ack narrowing (R13).** On `2026-04-20T12:26:47Z` board user
`local-board` posted directive comment
[`cdf55c69`](/AGE/issues/AGE-379#comment-cdf55c69-874d-4121-a570-ce8f78c8f1e2)
on [AGE-379](/AGE/issues/AGE-379):

> When re-planning, consider only issues that conflict with the GH
> functional requirements. If they are not damaging the code or
> compliance — you can ignore them.

The Task Owner applied the filter in [AGE-379 comment
`f581e2fd`](/AGE/issues/AGE-379#comment-f581e2fd-93f6-47b5-b925-e434fd678b6f)
at `12:33:32Z` and returned the PRD to the PE for amendment **inside
cycle 1 / 5 of the Re-Plan Ledger** (same row; no new cycle opened —
`re-plan-ledger` cycle-1 row's "findings summary" cell carries a
narrowing addendum + the new HEAD SHA). The filter is
**rationale-based, not severity-based**: a Quality-Reviewer Critical
can defer if it is commit-attribution policy, while a Codex Medium
stays kept if it bypasses a spec FR or a compliance invariant.

**Authority.** R6 parallel four-reviewer gate on post-Phase-18 HEAD
`a443e68` returned a merged FAIL verdict. Late-arriving Codex findings
on [AGE-376](/AGE/issues/AGE-376) at `11:55:39Z` (comment
[`05eee91e`](/AGE/issues/AGE-376#comment-05eee91e-e840-4d24-b073-0d77f8d55e4b))
fold into the same cycle-1 row per §REVIEWER STALL POLICY ("*when the
stalled reviewer's findings eventually arrive … they are appended to
the same remediation cycle rather than starting a new one*"). After
board-ack narrowing, Phase 19 retains **6 kept items** (1 Critical + 2
High + 3 Medium) and **defers 9 items** (2 Critical QR + 6 Medium + 1
Low) as non-FR / non-compliance:

| Lane | Sub-issue | Verdict | Kept (code / compliance / FR-conflict) | Deferred (policy / docs-only / dev-workspace) |
| ---- | --------- | ------- | --------------------------------------- | ---------------------------------------------- |
| Code Reviewer | [AGE-375](/AGE/issues/AGE-375) | FAIL | C1 (Critical — Gate 4 timeout), H1 (High — drain leak) | M1 (tasks.md checkbox flip), M3 (`.gitignore` dev-workspace) |
| Codex Code Reviewer | [AGE-376](/AGE/issues/AGE-376) | late — appended to cycle 1 per §REVIEWER STALL POLICY | H2 (High — FR-060 contract drift), M4 (Medium — Get ordering vs. spec.md), M5 (Medium — FR-019 memory hygiene) | M6 (docs/comment rot); duplicates of C1 + QC1 (no new work) |
| Quality Reviewer | [AGE-377](/AGE/issues/AGE-377) | FAIL | QM3 (Medium — RFC 3986 §3.1 + CISO criterion #2) | QC1, QC2 (commit-trailer policy), QM1 (commit-type policy), QM2 (error-text UX), QM4 (comment-only), QM5 (docstring-only), QL1 (closed by deferred M3) |
| CISO Security Reviewer | [AGE-378](/AGE/issues/AGE-378) | PASS | (none) | (none) |

Severity rollup (**after** board-ack narrowing): **1 Critical + 2 High
+ 3 Medium = 6 fix-level items.**

**Ledger state (per AGENTS.md §RE-PLAN LEDGER POLICY).** Cycle 1 of
batch 1 was appended to the `re-plan-ledger` document on AGE-275
before the original PE re-plan commit `dce7f0a` landed (`Cycles used
this batch: 1 / 5`). The board-ack narrowing is a refinement of the
same cycle-1 row (Task Owner AGENTS.md §RE-PLAN LEDGER HALT POLICY:
the gate is only re-invoked on a new merged-findings delivery, not on
a scope refinement of the same delivery). The ledger cycle-1
"findings summary" cell is patched with a one-line narrowing
addendum, and the HEAD column is re-patched with `<this-commit>`'s
SHA. **No new cycle row; batch 1 stays at 1 / 5 used; four cycles
remain before the 5-cycle HALT.**

**Scope boundary (binding, post-narrowing).** Phase 19 MAY touch only:

- `tests/system/broker_helpers_test.go` (H1 — `t.Cleanup(brokerAuditEmitter.Stop)` at three helper setups).
- `tests/system/us4_identity_audit_test.go` (H1 — `t.Cleanup(brokerAuditEmitter.Stop)` at one per-test setup).
- `tests/system/us5_identity_security_test.go` (H1 — `t.Cleanup(brokerAuditEmitter.Stop)` at one per-test setup).
- `pkg/openbao/config.go` (QM3 — wrap the scheme predicate in `strings.ToLower`).
- `pkg/openbao/provider.go` (QM3 — wrap the defensive-mirror predicate in `strings.ToLower`; M4 — reorder `Get()` so `ResolvePath()` runs ahead of `isOperational()`; M5 — close the `AuthMethod` on every `NewProvider` initial-login failure branch).
- `pkg/openbao/config_test.go` (QM3 regression test `TestValidate_HTTPUpperCase_With_TLSMaterial_Rejected`).
- `pkg/openbao/provider_test.go` (QM3 regression test `TestNewProvider_HTTPUpperCase_With_TLSMaterial_Rejected`; M4 regression test asserting invalid-name error in the degraded state; M5 regression test asserting the HS256 `hmacKey` buffer is zeroed after initial-login failure).
- `specs/008-openbao-provider/contracts/provider-interface.md` — **conditional on the H2 decision below**. If Phase 19i chooses contract-edit (path (a)), the Table-A wording is reconciled with the landed implementation **and the contract edit is flagged for board re-approval** because `contracts/` is under the LLD approval-frozen set (approval [`3b81fb55`](/AGE/approvals/3b81fb55-ed13-43d2-802d-c8c8ed93f99a)). If Phase 19i chooses impl-revert (path (b)), this file is untouched.
- `specs/008-openbao-provider/plan.md` (this commit — Phase 19 narrowing; Appendix A R13 row).
- `specs/008-openbao-provider/tasks.md` (this commit — Phase 19 task entries narrowed to T331–T343 + T344–T352 + T353–T365; new §Phase 19 Execution Notes sub-section after Phase 19h).
- `Makefile` — **pre-authorised contingency, fires forward in Phase 19b-bis per plan amendment R13.1 ([AGE-381](/AGE/issues/AGE-381))**. The Phase 19b slot fired the verification-only branch on post-Phase-19a HEAD (9m48s under the implicit 10m `go test` default → no commit landed). On post-Phase-19i HEAD plus the staged Phase 19j working tree, suite-time under `-race` grows to ~12m01s and the same Gate 4 TIMES-OUT condition re-triggers forward — the pre-authorised bounded timeout raise now lands as a **mandatory** single `fix(Makefile)` compensating commit in Phase 19b-bis, between the Phase 19i and Phase 19j commits. Budget picked: `-timeout=20m` (applied symmetrically to `test-system` and `test-system-session` recipes). See §Phase 19 File-Level Edits `Makefile` bullet + §Phase 19 Execution Ordering step 4b + §Appendix A R13.1 for the full rationale. `Makefile` is outside the LLD-approval-frozen `contracts/` set, so no board re-approval is required; no ledger cycle is consumed (in-flight SE-posted blocker).

**Git-history scope (post-narrowing): none.** The Phase 19f atomic
interactive-rebase was dropped when QC1 + QC2 + QM1 were deferred by
the board-ack. No commit reword, no force-with-lease push, no quiet
window coordination; `main` is untouched as before and every Phase 19
commit is a conventional append on top of `008-openbao-provider`.

Any file or commit not listed here is **out of bounds** for Phase 19.
Any apparent need outside the scope MUST escalate via Task Owner → PE
→ CTO; do NOT silently widen Phase 19.

**Governance locks carried forward.**

- **Zero-deferral** (as originally defined) is **explicitly relaxed by
  the board-ack** for this cycle: the 9 deferred items are **deferred
  with board-ack justification**, not dropped. The deferred
  Quality-Reviewer criticals (QC1 + QC2) and the remaining QR/CR
  mediums (QM1 + QM2 + QM4 + QM5 + M1 + M3 / QL1) and the deferred
  Codex M6 are enumerated under §Phase 19 Deferred (Board-Ack) below
  so a future policy-wide sweep can reopen them against a fresh
  ledger cycle if the board later directs one.
- **NO NEW SCOPE.** Phase 19 closes a subset of R6 gate findings only.
  Spec is untouched — no new FRs, no new user stories, no new
  acceptance criteria. H2 is a spec-vs-implementation **reconciliation**
  (contract already describes FR-060; the decision is how to re-align
  the two existing sides).
- **Four-reviewer gate re-run.** After Phase 19h passes the 12-gate
  battery on post-Phase-19 HEAD, the Task Owner MUST re-invoke the
  parallel Code + Codex + Quality + CISO gate as R7. Zero findings at
  any severity **on the 6 kept items** is required before PR creation.
  Per-reviewer PASSes from R6 are **not transferable** — Phase 19a and
  19c–19k add new tree changes, so all four lanes re-review from
  scratch on the post-Phase-19 HEAD. Deferred items are explicitly
  out of scope for the R7 gate; a future policy-wide sweep reopening
  any deferred item starts a **new** ledger cycle.

### Phase 19 Findings — Merged, De-duped, Severity-Normalized, Board-Ack-Narrowed

Reviewer sources: Code Reviewer ([AGE-375](/AGE/issues/AGE-375)), Codex
Code Reviewer ([AGE-376](/AGE/issues/AGE-376) — late-arrival at
`2026-04-20T11:55:39Z`, folded into cycle 1 per §REVIEWER STALL POLICY),
Quality Reviewer ([AGE-377](/AGE/issues/AGE-377)), CISO
([AGE-378](/AGE/issues/AGE-378) — PASS, zero findings; recorded for
completeness). The Code Reviewer Medium M2 was closed in-band by the
HEAD-refresh per local-board acknowledgement `1a7a8282` and therefore
does not appear below.

**Severity rollup (after board-ack narrowing):** 1 Critical + 2 High +
3 Medium = **6 fix-level items + 9 deferred items (2 QR-Critical + 6
Medium + 1 Low).** Deferrals are board-ack-justified (directive
[`cdf55c69`](/AGE/issues/AGE-379#comment-cdf55c69-874d-4121-a570-ce8f78c8f1e2),
`2026-04-20T12:26:47Z`) — each deferred item is enumerated under
§Phase 19 Deferred (Board-Ack) at the end of this section.

#### Critical (Must Fix)

- **C1 [Code Reviewer AGE-375]** — `make test-system` (Gate 4) fails
  with `panic: test timed out after 10m0s` at
  `TestUS6_Health_DegradedLifecycleSplitBrain`, reproduced both
  in-tree and in a clean-shell harness
  (`/private/tmp/agentkeeper-review.SJ1cLL`). The goroutine dump at
  the panic site shows dozens of stuck
  `broker/service.(*AuditEmitter).drain` goroutines at
  `internal/broker/service/audit_emitter.go:58` (`for w := range
  e.ch` — `chan receive`), ages 9 min / 8 min / 7 min / …, each
  corresponding to a prior system-test suite that finished without
  calling `brokerAuditEmitter.Stop()`. Cumulative wall-clock latency
  therefore grows monotonically across the suite until
  `TestUS6_Health_DegradedLifecycleSplitBrain` pushes past the 10 min
  `go test` deadline. **Compliance damage:** violates Constitution
  Principle V (Delivery Workflow gate — every validation gate MUST
  pass green). Codex independently surfaced the same failure as a
  duplicate.

#### High (Should Fix)

- **H1 [Code Reviewer AGE-375]** — Five system-test call sites create
  a `brokerAuditEmitter := brokersvc.NewAuditEmitter(...)` but never
  call `.Stop()`, leaking the drain goroutine across sub-test runs:
  `tests/system/broker_helpers_test.go:183`, `:516`, `:731`;
  `tests/system/us4_identity_audit_test.go:136`;
  `tests/system/us5_identity_security_test.go:157`. Production code
  at `cmd/secret-broker/shutdown.go:78` correctly wraps `.Stop()`
  behind the deadline-aware `adaptEmitter(e).Stop(ctx)` — confirming
  the contract the tests violate. **H1 is the contributory cause of
  C1.** Closing H1 is necessary-but-not-necessarily-sufficient for
  C1; Phase 19b's Gate-4 re-verification checkpoint confirms
  sufficiency, with a Makefile timeout-raise only as a contingency
  compensating measure if the leak closure alone doesn't restore
  Gate 4 to PASS.
- **H2 [Codex AGE-376 — late-arrival]** — FR-060 contract vs.
  implementation drift. `specs/008-openbao-provider/contracts/provider-interface.md`
  (lines 69–74 and line 100 — approval-frozen under LLD approval
  [`3b81fb55`](/AGE/approvals/3b81fb55-ed13-43d2-802d-c8c8ed93f99a))
  maps raw HTTP `503` to `Reason = "server sealed"` **and** explicitly
  forbids body-flag parsing for sealed/standby/uninitialized signals.
  Landed implementation at `pkg/openbao/provider.go:495-513,562-594`
  (`mapHealthReason`) classifies raw `503` as `"server unreachable"`
  and only emits `"server sealed"` after a healthy-body probe reads
  `SealStatus.Sealed == true`. Contract is the authoritative
  consumer-facing artifact; implementation currently contradicts it
  silently. **FR-conflict:** direct FR-060 disagreement between two
  approval-frozen sides. See §Phase 19 Decision — H2 for the
  decision point (path (a) edit contract → triggers board
  re-approval; path (b) revert impl to match contract → no board
  re-approval but loses alignment with OpenBao's actual `sys/health`
  semantics).

#### Medium (Must Fix — Kept After Narrowing)

- **QM3 [Quality Reviewer AGE-377]** — Scheme predicate is
  byte-case-sensitive: `strings.HasPrefix(c.Address, "http://")` at
  `pkg/openbao/config.go:265` + `strings.HasPrefix(cfg.Address,
  "http://")` at `pkg/openbao/provider.go:83`. RFC 3986 §3.1 declares
  URI scheme matching **case-insensitive**, so an address of
  `"HTTP://openbao:8200"` or `"Http://openbao:8200"` combined with
  mounted TLS material silently bypasses the CISO binding criterion
  #2 invariant today. **Compliance damage:** RFC 3986 §3.1 +
  CISO-binding criterion #2 (plan.md §Phase 18 Decision §Point 2).
  Fix: normalize to case-insensitive via
  `strings.HasPrefix(strings.ToLower(<addr>), "http://")` at **both**
  predicate sites, land one regression test per file. The expression
  literal (`"http://"`) is preserved so no Gate-11 `rg` wording edit
  is required.
- **M4 [Codex AGE-376 — late-arrival]** — Degraded-state ordering
  masks invalid-name errors. `pkg/openbao/provider.go:221-265`
  (`Get()`) evaluates `p.isOperational()` **before** `ResolvePath()`.
  When the lifecycle is `Degraded`, an invalid logical name (empty
  string, path-traversal, etc.) returns `secret.ErrProviderUnavailable`
  instead of the invalid-name error promised by `spec.md:135-138`
  ("*Invalid OpenBao path format (e.g., empty, too long,
  unsupported characters): Invalid-name error returned*") and
  `spec.md:165-166`. **FR-conflict:** `spec.md` Acceptance Scenario
  requires invalid-name surfacing **regardless of health**. Fix:
  reorder `Get()` so `ResolvePath()` (input validation) runs ahead
  of `isOperational()` (liveness check), with a matching regression
  test asserting an invalid-name error in the degraded state.
- **M5 [Codex AGE-376 — late-arrival]** — JWT auth method not closed
  on initial-login failure (FR-019 memory-hygiene compliance).
  `pkg/openbao/provider.go:117-145` (`NewProvider`) constructs an
  `AuthMethod` via `newAuthMethod(…)` and then returns **without
  calling `authMethod.Close()`** if the first `Login()` fails. For
  JWT (HS256), this leaves the copied HMAC key material
  (`pkg/jwtissuer/issuer.go:169-178` — the `hmacKey` buffer in
  `jwtissuer.Issuer`) un-zeroed in memory until GC, weakening the
  FR-019 guarantee (*"sensitive material MUST be zeroed promptly on
  the failure path, not left to garbage collection"*). **Compliance
  damage:** direct FR-019 violation on the auth-init failure edge.
  Fix: add an explicit `authMethod.Close()` in the error branch (or
  a `defer` that conditionally closes on failure) and add a unit test
  asserting the HMAC key buffer is zeroed after the failure path.
  Note: the current `AuthMethod` interface in `pkg/openbao/auth.go`
  already exposes `Close()`, so no interface change is required —
  only a call-site edit.

### Phase 19 Deferred (Board-Ack `cdf55c69`)

The board directive at `2026-04-20T12:26:47Z` explicitly allows
ignoring findings that do not conflict with a GH functional
requirement or damage code/compliance. The nine items below are
deferred **with recorded board-ack justification**; they remain
documented here so a future policy-wide sweep can reopen them
against a fresh ledger cycle if the board later directs one. None of
them are counted toward the R7 gate re-run.

| Deferred ID | Source | Original severity | Deferral rationale |
|-------------|--------|-------------------|--------------------|
| QC1 | [AGE-377](/AGE/issues/AGE-377) | Critical (QR) | `98894ca` trailer `paperclip@bivas.dev` — commit-attribution policy only. No FR conflict, no code correctness damage, no CISO criterion bypass. Landed SHA is already part of branch history; policy-wide trailer sweep is a future backlog item. |
| QC2 | [AGE-377](/AGE/issues/AGE-377) | Critical (QR) | `eea01f8` (AGE-368, pre-Phase-18) omits `Co-Authored-By` trailer. Same class as QC1 — commit-attribution policy, no FR conflict. |
| QM1 | [AGE-377](/AGE/issues/AGE-377) | Medium | `a4a3721` uses `build(...)` type outside the QR approved-type list. Commit-type policy only; the executed `Makefile` edit is correct. |
| QM2 | [AGE-377](/AGE/issues/AGE-377) | Medium | `provider.go:85-88` defensive-mirror error text omits the `(ca.file / client.cert_file / client.key_file)` suffix. Operator-UX / defense-in-depth; Gate 11 `rg` passes either way — not a compliance gap. |
| QM4 | [AGE-377](/AGE/issues/AGE-377) | Medium | Missing explanatory comment above `provider.go:83-89` defensive mirror. Comment-only, no code change. |
| QM5 | [AGE-377](/AGE/issues/AGE-377) | Medium | `Config.Validate` docstring does not name the scheme-predicate invariant. Docstring-only, no code change. |
| M1 | [AGE-375](/AGE/issues/AGE-375) | Medium | `tasks.md` 23-checkbox bookkeeping flip for already-landed Phase 17a/17f/18 tasks. No code, no compliance. Checkboxes will be swept together in a future backlog item alongside the 18-box pending set. |
| M3 / QL1 | [AGE-375](/AGE/issues/AGE-375) + [AGE-377](/AGE/issues/AGE-377) | Medium + Low | Uncommitted `.gitignore` `.tmp/` directive in the working tree. Not in HEAD; does not affect any gate on a clean re-clone. Task Owner handles at Ship (revert the working-tree diff or land as a separate `chore(...)` commit outside this cycle). |
| M6 | [AGE-376](/AGE/issues/AGE-376) | Medium | Stale FR-060 commentary in `tests/system/us6_openbao_health_test.go:143-194` and the pre-narrowing Phase 19 prose in `tasks.md`. Docs/comment rot only — the code under test is already correct. Documentation sweep is a future backlog item. |

### Phase 19 Decision

Six fix-level dispositions (one per kept finding) + one C1-contingency
hook, forward-fired in Phase 19b-bis per plan amendment R13.1
([AGE-381](/AGE/issues/AGE-381)) — the hook became a mandatory
single `fix(Makefile)` commit between Phase 19i and Phase 19j after
the SE measured ~12m01s on post-Phase-19i HEAD + staged Phase 19j.
Nine deferred items carry no disposition; see §Phase 19 Deferred
(Board-Ack) above. All kept items have a concrete, file-level action.

- **C1 / H1 coupling.** The Code Reviewer's C1 report explicitly notes
  H1 as the **contributory cause** ("Likely contributory cause: H1
  goroutine leak monotonically growing per-test latency") and lists
  three PE options: (a) raise `go test -timeout` in the Makefile
  `test-system` target, (b) eliminate the H1 leak, (c) split
  `./tests/system/...` into smaller sub-targets. **Phase 19 chooses
  option (b) as primary** — it addresses the root cause rather than
  masking it. The goroutine-dump evidence (dozens of stuck drain
  goroutines with strictly monotonic age labels, each aligned 1-to-1
  with a prior test's `brokerAuditEmitter` that never called
  `.Stop()`) strongly predicts option (b) alone is sufficient.
  **Phase 19b is a mandatory verification checkpoint** that
  executed on post-Phase-19a HEAD at ~9m48s under the implicit 10m
  default and PASSed the Gate 4 verification without any Makefile
  edit (no commit landed at the Phase 19b slot). Suite-time growth
  under `-race` on post-Phase-19i HEAD plus staged Phase 19j
  (~12m01s empirical — see [AGE-380 comment `00caa7e8`](/AGE/issues/AGE-380#comment-00caa7e8-2af8-490e-a65d-77ff86ac6426))
  re-triggers the same condition forward, at which point option (a)
  fires via Phase 19b-bis per plan amendment R13.1 ([AGE-381](/AGE/issues/AGE-381))
  — a **bounded, documented** Makefile `-timeout=20m` raise on both
  `test-system` and `test-system-session` recipes, landed as a
  single `fix(...)` commit between Phase 19i and Phase 19j. Phase
  19 Execution Notes captures the raw `test-system` output that
  motivated the forward-fire so Gate 4 is defensibly re-verified on
  the new 20m budget. Option (c) is rejected as out-of-scope (adds
  new `make` targets + structural test split, which would reopen
  the Phase 17 Makefile contract).
- **H1 disposition.** Phase 19a lands a single `test(...)` commit
  adding `t.Cleanup(brokerAuditEmitter.Stop)` at every call site the
  Code Reviewer identified — three in
  `tests/system/broker_helpers_test.go` (lines ~183, ~516, ~731 —
  exact line numbers may shift after Phase 19a edits), one in
  `tests/system/us4_identity_audit_test.go:136`, one in
  `tests/system/us5_identity_security_test.go:157`. `brokerAuditor`
  is already wrapped in `t.Cleanup(...)` at each of those setups
  (e.g. `broker_helpers_test.go:181`), so the cleanup slot is
  established; the mirror `t.Cleanup(brokerAuditEmitter.Stop)` is a
  one-liner insert immediately below the `NewAuditEmitter` assignment.
  `*AuditEmitter.Stop()` takes no arguments and is idempotent-safe
  via the `close(e.ch) + <-e.done` pattern — `t.Cleanup` semantics
  align exactly.
- **QM3 disposition (scope-trimmed).** Phase 19c lands a single
  `fix(008-openbao-provider): #ai-powered phase 19c case-insensitive
  scheme predicate + regression tests (QM3)` commit touching **four**
  files (QM2 error-text parity edit dropped per board-ack):
  - `pkg/openbao/config.go`: replace
    `strings.HasPrefix(c.Address, "http://")` with
    `strings.HasPrefix(strings.ToLower(c.Address), "http://")`.
    Preserves the literal `"http://"` — **no** Gate-11 `rg` pattern
    edit required.
  - `pkg/openbao/provider.go`: replace
    `strings.HasPrefix(cfg.Address, "http://")` with
    `strings.HasPrefix(strings.ToLower(cfg.Address), "http://")`.
    **Error-text format string is left untouched** — the QM2
    parity-suffix edit is deferred (board-ack), so the existing
    mirror wording stays as-is. Gate 11's two-hit `rg` passes on
    either wording.
  - `pkg/openbao/config_test.go`: add
    `TestValidate_HTTPUpperCase_With_TLSMaterial_Rejected` —
    `Address: "HTTP://openbao:8200"` + `TLS.CA.File` populated →
    `Validate()` returns non-nil error whose `Error()` contains
    `"https://"` AND `"TLS material"` substrings. Fails on
    pre-Phase-19c HEAD (byte-case-sensitive predicate lets
    `"HTTP://..."` through); PASSes after the `ToLower`
    normalization lands. **Note:** the substring assertion does NOT
    require the `"ca.file"` parity anchor (QM2 deferred).
  - `pkg/openbao/provider_test.go`: add
    `TestNewProvider_HTTPUpperCase_With_TLSMaterial_Rejected` —
    constructs a `Config` with `Address: "HTTP://openbao:8200"`
    and a non-empty `TLS.CA.File` path string, calls
    `NewProvider(cfg)`, asserts `(nil, err != nil)` and
    `err.Error()` contains the two required substrings (`"https://"`
    and `"TLS material"`). Mirror-isolation caveat matches T323 —
    belt-and-suspenders integration test.

  The two new tests are **regression anchors** guarding against a
  future reversion of the `strings.ToLower` wrap. They do not assert
  on the deferred `"ca.file"` / `"client.cert_file"` /
  `"client.key_file"` parity substrings — if the QM2 sweep is later
  reopened, the parity assertions will be added in that cycle's
  regression tests.
- **H2 disposition (FR-060 contract-vs-impl reconciliation —
  decision point).** This is the only finding in Phase 19 that
  requires an architectural decision before implementation. Two
  options are on the table; Phase 19i selects one **and documents
  the rationale in the commit message + the Phase 19 Execution
  Notes sub-section** before the chosen-path edit lands.

  **Option (a) — edit the contract to match the landed
  implementation.** Reconcile
  `specs/008-openbao-provider/contracts/provider-interface.md:69-74`
  (Table A) + `:100` (the body-parsing prohibition) with the
  implementation behaviour in `pkg/openbao/provider.go:495-513,562-594`:
  - Update Table A row 3 (raw HTTP 503) to map to
    `Reason = "server unreachable"` (matching impl).
  - Add a new row or clarification: sealed/standby/uninitialized
    signals are **only** determined from a **healthy-body**
    `Sys().SealStatusWithContext(...)` probe (i.e. after the raw
    HTTP status is 200/429/472/473), and the body-parsing
    prohibition at `:100` is narrowed to apply only to the **raw
    error path** — the body-probe path is a separate code path and
    is explicitly allowed to read `SealStatus.Sealed`.
  - **Consequence:** `contracts/` is an **approval-frozen artifact**
    under LLD approval
    [`3b81fb55`](/AGE/approvals/3b81fb55-ed13-43d2-802d-c8c8ed93f99a).
    Editing it triggers a **mandatory board re-approval request**
    compiled by the CTO per LLD gate policy (Policy 9 + APPROVAL
    CREATION POLICY). The PE MUST NOT file the approval directly;
    after Phase 19i's contract-edit commit, post a readiness
    comment on the PRD and reassign to the CTO.

  **Option (b) — revert the implementation to match the contract.**
  Edit `pkg/openbao/provider.go:495-513` so raw HTTP 503 maps to
  `Reason = "server sealed"` unconditionally (without a body probe)
  and remove the `sys/health` body-parsing code at `:562-594`
  entirely. No contract edit, no board re-approval.
  - **Consequence:** the provider would advertise `"server sealed"`
    on every raw 503, including transient network 503s from an
    intermediary proxy or a true unreachable endpoint — operators
    lose the distinction between *OpenBao is up but sealed* and
    *OpenBao endpoint is unreachable*, which is the observability
    signal that motivated the current implementation. OpenBao's
    documented `sys/health` behaviour itself distinguishes these
    cases via the body, so option (b) silently discards
    upstream-documented information.

  **Recommended path:** **Option (a).** The contract was written
  before the `sys/health` body probe was added, and the implementation
  is aligned with OpenBao's documented semantics; the contract is the
  side that drifted from reality. Path (a) preserves the
  operability distinction and requires a board re-approval, which
  the board is likely to grant as a clarification of an existing
  approval rather than a substantive spec change.

  The Software Engineer MUST NOT silently commit either path —
  Phase 19i is a **decision-record-first, action-second** sub-phase
  (see §Phase 19 Execution Ordering below).
- **M4 disposition (Get ordering vs. spec.md invariant).** Phase 19j
  lands a single `fix(008-openbao-provider): #ai-powered phase 19j
  Get() resolves path before health check so invalid-name surfaces
  in degraded state (M4)` commit touching two files:
  - `pkg/openbao/provider.go` — reorder `Get()` at lines 221-265 so
    `p.ResolvePath(name)` (or the equivalent validation step) runs
    **before** `p.isOperational()`. Invalid-name errors
    (`secret.ErrInvalidName` or the package's canonical invalid-name
    error) MUST surface regardless of lifecycle state; the
    degraded-health branch only fires after the name is proven
    valid. No other Get() semantics change.
  - `pkg/openbao/provider_test.go` — add
    `TestGet_InvalidName_DegradedLifecycle_ReturnsInvalidName`:
    constructs a provider in the `Degraded` lifecycle state (via
    the same test fixture pattern used in existing degraded-state
    tests — e.g. token-lifecycle-manager injection or health probe
    stub), calls `provider.Get(ctx, "")` (empty name) or another
    spec-recognised invalid name, asserts the error is the
    invalid-name error **not** `secret.ErrProviderUnavailable`.
    The test fails on pre-Phase-19j HEAD; PASSes after the reorder
    lands.
- **M5 disposition (FR-019 auth-close on initial-login failure).**
  Phase 19k lands a single `fix(008-openbao-provider): #ai-powered
  phase 19k NewProvider closes AuthMethod on initial-login failure
  so HS256 hmacKey is zeroed (M5)` commit touching two files:
  - `pkg/openbao/provider.go` — at lines 117-145 (`NewProvider`),
    wrap the `authMethod.Login(...)` call so a non-nil login error
    calls `authMethod.Close()` (returning the close error joined
    with the login error if both are non-nil, or preserving the
    login error alone if the close is clean). A `defer func() { if
    err != nil { _ = authMethod.Close() } }()` pattern is
    acceptable as long as the deferred close only fires on the
    error path (e.g. using a named return and a sentinel bool), to
    avoid closing a successfully-logged-in auth method. The
    existing `AuthMethod` interface in `pkg/openbao/auth.go`
    already exposes `Close()` (used by `jwtAuth.Close` at
    `pkg/openbao/auth.go:109-114`), so **no interface change** is
    required.
  - `pkg/openbao/provider_test.go` (or a sibling
    `pkg/jwtissuer/issuer_test.go` if the assertion lives closer to
    the key buffer) — add
    `TestNewProvider_JWTAuth_LoginFailure_ZeroesHMACKey`:
    constructs a JWT auth stub whose `Login(...)` returns a
    non-nil error, calls `NewProvider(cfg)`, asserts
    `(nil, err != nil)` and — via a test-only hook exposing the
    HMAC key buffer — asserts the buffer is zero-filled (all bytes
    `0x00`) after `NewProvider` returns. The test fails on
    pre-Phase-19k HEAD (buffer retains key bytes until GC); PASSes
    after the `Close()` call lands.

### Phase 19 File-Level Edits (Binding — Scope-Locked)

Any file not listed here is **out of bounds** for Phase 19. Exact
file path + edit purpose, grouped by phase (after board-ack
narrowing):

- `tests/system/broker_helpers_test.go` — [Phase 19a / H1] add
  `t.Cleanup(brokerAuditEmitter.Stop)` immediately below each of the
  three `brokersvc.NewAuditEmitter(...)` call sites (current lines
  ~183, ~516, ~731 — SE should re-scan to confirm line numbers
  post-any-drift). No other edit.
- `tests/system/us4_identity_audit_test.go` — [Phase 19a / H1] add
  `t.Cleanup(brokerAuditEmitter.Stop)` immediately below the
  `brokersvc.NewAuditEmitter(...)` call site at line ~136. No other
  edit.
- `tests/system/us5_identity_security_test.go` — [Phase 19a / H1]
  add `t.Cleanup(brokerAuditEmitter.Stop)` immediately below the
  `brokersvc.NewAuditEmitter(...)` call site at line ~157. No other
  edit.
- `pkg/openbao/config.go` — [Phase 19c / QM3] wrap the predicate
  `strings.HasPrefix(c.Address, "http://")` at the current source
  line ~265 in `strings.ToLower(c.Address)`. **QM5 docstring edit
  deferred** (board-ack).
- `pkg/openbao/provider.go` — [Phase 19c / QM3] wrap the predicate
  `strings.HasPrefix(cfg.Address, "http://")` at the current source
  line ~83 in `strings.ToLower(cfg.Address)`. [Phase 19j / M4]
  reorder `Get()` at lines ~221-265 so `ResolvePath()` runs ahead of
  `isOperational()`. [Phase 19k / M5] at lines ~117-145
  (`NewProvider`), ensure `authMethod.Close()` is called on every
  initial-login failure branch. **QM2 error-text parity and QM4
  explanatory comment both deferred** (board-ack).
- `pkg/openbao/config_test.go` — [Phase 19c / QM3] add
  `TestValidate_HTTPUpperCase_With_TLSMaterial_Rejected`.
- `pkg/openbao/provider_test.go` — [Phase 19c / QM3] add
  `TestNewProvider_HTTPUpperCase_With_TLSMaterial_Rejected`; [Phase
  19j / M4] add
  `TestGet_InvalidName_DegradedLifecycle_ReturnsInvalidName`; [Phase
  19k / M5] add
  `TestNewProvider_JWTAuth_LoginFailure_ZeroesHMACKey` (or sibling
  `pkg/jwtissuer/issuer_test.go` if the buffer assertion lives
  closer to the HMAC key).
- `specs/008-openbao-provider/contracts/provider-interface.md` —
  **[Phase 19i / H2 — CONDITIONAL ON DECISION]**. If Phase 19i
  selects path (a), edit Table A row 3 + the body-parsing
  prohibition at `:100` per §Phase 19 Decision — H2 above. If
  path (b) is selected instead, this file is untouched and the
  implementation edit at `provider.go:495-513` + `:562-594` lands
  instead. **Board re-approval gate:** the contract edit (path
  (a)) MUST be flagged for board re-approval per APPROVAL
  CREATION POLICY — the PE files a readiness comment and the CTO
  files the `request_board_approval`.
- `Makefile` — **[Phase 19b-bis — FORWARD-FIRING CONTINGENCY, MANDATORY ON
  POST-19I HEAD]** — the Phase 19b verification-only step executed on
  post-Phase-19a HEAD and PASSed in ~9m48s (under the implicit 10m
  `go test` per-package default), so no Makefile edit landed at Phase
  19b. On post-Phase-19c / Phase 19i HEAD plus the staged Phase 19j
  working tree, the `tests/system` package grows to ~12m01s under
  `-race` (empirical measurement by the Software Engineer on `ca24a05`
  + Phase 19j working tree; logs preserved at `/tmp/ts-run3.log` and
  `/tmp/ts-racelong.log`) — the same Gate-4 TIMES-OUT condition Phase
  19b was pre-authorised to compensate for re-triggers **forward** on
  the post-Phase-19i HEAD. Amendment R13.1 (this commit) forks the
  pre-authorised compensating commit into a new **Phase 19b-bis**
  micro-phase that lands **between the Phase 19i commit and the Phase
  19j commit** (see §Phase 19 Execution Ordering step 4b below and
  `tasks.md` §Phase 19b-bis T366–T367). Scope: raise `-timeout` on
  both `test-system` and `test-system-session` targets from the
  implicit 10m default to an explicit `-timeout=20m`, in a single
  `fix(008-openbao-provider): #ai-powered phase 19b-bis raise
  test-system -timeout for -race suite budget (AGE-379)` commit with
  one `# Timeout raised from the implicit 10m default by Phase 19b-bis
  (AGE-379 / C1) …` explanatory comment above each target. `Makefile`
  is **not** under the LLD approval-frozen `contracts/` surface
  (approvals [`3b81fb55`](/AGE/approvals/3b81fb55-de2a-4578-8cb3-0ca9af34ee87)
  + [`7391ef68`](/AGE/approvals/7391ef68-41b5-434e-b0bf-1d069d784e75)
  only froze `specs/008-openbao-provider/contracts/*.md`), so this
  forward fire **does not** trigger a board re-approval — it is a
  mechanical harness/infra edit that consumes the already-granted R13
  contingency allowance. Timeout budget picked: **20m** — gives ~43%
  headroom above the measured 12m01s suite time, absorbs the
  single additional unit-level test each that Phase 19j and 19k add
  (neither changes system-suite runtime materially), and matches the
  value the SE empirically validated on [AGE-380 comment
  `00caa7e8`](/AGE/issues/AGE-380#comment-00caa7e8-2af8-490e-a65d-77ff86ac6426)
  (`go test … -timeout=20m … ok  tests/system 721.035s`). 15m was
  considered and rejected — the measured 721s vs. 900s budget gives
  only ~20% headroom which would re-trip under macOS/Testcontainers
  `-race` variance. 25m was considered and rejected — over-generous
  without empirical justification. Default expectation: Phase 19b
  stays done with no commit; Phase 19b-bis lands exactly one
  `Makefile` commit (≈2 LOC of `-timeout=20m` insertion on the
  `test-system` + `test-system-session` recipes + two comment lines).
- `specs/008-openbao-provider/plan.md` — this commit (Phase 19
  narrowed re-plan); [Phase 19i / H2] decision record paragraph
  (recording which option was chosen); [Phase 19h] Appendix A R13
  revision history row.
- `specs/008-openbao-provider/tasks.md` — this commit (Phase 19 task
  entries T331 → T365 narrowed); [Phase 19h] new §Phase 19
  Execution Notes sub-section.

**Total code delta estimate (pre-review, post-narrowing).**

- Test cleanup (H1): ~5 LOC (one `t.Cleanup(...)` call per site × 5
  sites).
- Case-insensitive scheme (QM3): ~4 LOC (one `strings.ToLower`
  wrap at two predicate sites) + ~40 LOC test code (two new
  regression tests).
- H2 — either ~10 LOC of markdown contract-text edits (path (a))
  **or** ~30 LOC removal of the body-probe code path (path (b)).
- M4 ordering: ~4 LOC of provider.go reorder + ~40 LOC regression
  test.
- M5 auth-close: ~5 LOC of provider.go error-branch close + ~40-60
  LOC regression test (including test-only HMAC-buffer-access hook
  if one is needed).
- `Makefile` Phase 19b-bis (R13.1 forward-firing contingency):
  ~2 LOC of `-timeout=20m` insertion on `test-system` +
  `test-system-session` recipes + two explanatory-comment lines
  above each target.
- **Dropped vs. original Phase 19:** QM2 ~2 LOC + comment/docstring
  ~20 LOC + `.gitignore` ~4 LOC + rebase refresh (several hundred
  LOC of tasks.md SHA edits) + checkbox flip (23 bookkeeping
  edits) — all deferred. **No history rewrite, no
  `force-with-lease`, no quiet-window coordination.**

Zero new FRs, zero new user stories, zero new acceptance criteria.
H2 is a reconciliation of two existing approval-frozen sides, not
a new requirement.

### Phase 19 Out-of-Scope (Lock In Force, Post-Narrowing)

Per the binding scope boundary above plus the board-ack narrowing:

- **No** `spec.md` edits. (M4 brings the implementation into
  conformance with spec.md lines 135-138,165-166 — no spec change.)
- **No** constitution edits.
- **No** new `make` targets (contrast Phase 18 which added
  `overlay-scheme-check` — since removed in AGE-394; see §Phase
  17g Gate Reconciliation Gate 9 bullet and tasks.md T320 / T327 /
  T361 retirement annotations).
- **No** refactor of auth, lifecycle, OTel,
  TokenLifecycleManager, or `ConfigureTLS` invocation code paths —
  M4 and M5 are both scoped to `NewProvider` / `Get()` edits under
  10 LOC each; QM3 is a 1-character local wrap.
- **No** change to the Phase 18 Decision structure — QM3's
  case-insensitive normalization preserves the "reject `http://` +
  TLS material" semantics; it only covers a scheme-matching
  RFC-3986 gap that the original Phase 18 plan did not
  address.
- **No** amendment of `docs/organization/agents/quality-reviewer/AGENTS.md`
  approved-type list (QM1 deferred).
- **No** rebase, no reword, no force-push, no branch-history
  rewrite. QC1 + QC2 + QM1 are deferred (commit-attribution /
  commit-type policy — not FR-conflict).
- **No** sweep of the older non-compliant trailers flagged by the
  Quality Reviewer as "out-of-scope for R6 but worth a policy-wide
  sweep" (`fa897ce`, `3cea649`, `645cf847`, multiple T196–T201
  test/docs pairs). Those remain explicitly outside Phase 19 and
  will be reopened as a future backlog item alongside the
  board-ack-deferred QC1 / QC2 / QM1 / QM2 / QM4 / QM5 / M1 / M3 /
  QL1 / M6 items.
- **No** Gate 13 or new gate in the 12-gate battery — Phase 19h
  re-runs the existing 12 gates on the 6 kept items only.
- **No** cross-phase work — all edits land in the single SE work
  unit defined by §Phase 19 Execution Ordering below.

### Phase 19 Execution Ordering (Post-Narrowing)

Sequential, not parallel. All edits land in a single SE work unit
as a **six-commit series** (plus — post R13.1 plan amendment — one
**mandatory** Phase 19b-bis Makefile-timeout forward-fire commit
inserted between step 4 and step 5, and the Phase 19h post-gate
evidence commit). Each commit is
standalone green (compiles, full `make test` passes) and includes
the mandatory `Co-Authored-By: Paperclip <noreply@paperclip.ing>`
trailer + the `#ai-powered` subject tag. **No rebase, no reword, no
force-push** — the Phase 19f atomic rebase series from the original
Phase 19 plan has been dropped because QC1 + QC2 + QM1 were deferred
by the board-ack.

1. **H1 cleanup commit (Phase 19a)** —
   `test(008-openbao-provider): #ai-powered phase 19a add
   t.Cleanup(brokerAuditEmitter.Stop) at 5 system-test call sites
   (H1 AGE-379)`. Tree diff: three test files
   (`broker_helpers_test.go`, `us4_identity_audit_test.go`,
   `us5_identity_security_test.go`).
2. **Gate 4 re-verification (Phase 19b, verification-only —
   executed).** `make test-system` on post-Phase-19a HEAD PASSed in
   ~9m48s under the implicit 10m `go test` default; the Phase 19b
   verification-only branch fired and **no Makefile commit landed**
   at this slot. The Phase 19b pre-authorised contingency commit
   was re-forked into Phase 19b-bis at step 4b below after the SE
   measured ~12m01s on post-Phase-19i HEAD plus staged Phase 19j
   under `-race` (plan amendment R13.1 / [AGE-381](/AGE/issues/AGE-381)).
   See step 4b for the forward-fire commit that now closes C1 on
   the full post-Phase-19j HEAD.
3. **QM3 fix commit (Phase 19c, trimmed)** —
   `fix(008-openbao-provider): #ai-powered phase 19c
   case-insensitive scheme predicate + regression tests (QM3
   AGE-379)`. Tree diff: four files (`pkg/openbao/config.go`,
   `pkg/openbao/provider.go`, `pkg/openbao/config_test.go`,
   `pkg/openbao/provider_test.go`). **QM2 error-text parity
   edit intentionally excluded** (board-ack deferred).
4. **H2 FR-060 reconciliation commit (Phase 19i)** — either
   - **Path (a) — contract edit** (recommended):
     `docs(008-openbao-provider): #ai-powered phase 19i reconcile
     contracts/provider-interface.md FR-060 Table A with landed
     implementation (H2 AGE-379) — triggers board re-approval`.
     Tree diff:
     `specs/008-openbao-provider/contracts/provider-interface.md`
     only. The commit message cites approval
     [`3b81fb55`](/AGE/approvals/3b81fb55-ed13-43d2-802d-c8c8ed93f99a)
     and flags the re-approval requirement so the Task Owner
     knows to route the PRD to the CTO after this commit (and
     before R7 gate fan-out). Software Engineer MUST NOT skip
     the decision record in §Phase 19 Execution Notes; or
   - **Path (b) — implementation revert**:
     `fix(008-openbao-provider): #ai-powered phase 19i revert
     mapHealthReason body-probe path to match
     contracts/provider-interface.md FR-060 Table A (H2 AGE-379)`.
     Tree diff: `pkg/openbao/provider.go` only (lines ~495-513 +
     ~562-594 and any affected unit tests in
     `pkg/openbao/provider_test.go`). This path does **not**
     require a board re-approval.

   Whichever path is chosen, the Phase 19 Execution Notes
   (Phase 19h commit) MUST record the decision rationale + the
   board-re-approval path (if (a)) or the behavioural-regression
   note (if (b)).
4b. **Phase 19b-bis — test-system timeout budget forward-fire
    commit (R13.1 plan amendment).** The Phase 19b verification-only
    check executed on post-Phase-19a HEAD at ~9m48s under the
    implicit 10m `go test` default so no compensating Makefile edit
    landed. On post-Phase-19i HEAD plus the staged Phase 19j working
    tree, the same suite under `-race` measures ~12m01s — the
    Phase 19b Gate-4 TIMES-OUT condition re-triggers forward. This
    commit lands the pre-authorised Makefile edit that Phase 19b was
    chartered for, in a single standalone
    `fix(008-openbao-provider): #ai-powered phase 19b-bis raise
    test-system -timeout for -race suite budget (AGE-379)` commit.
    Tree diff: `Makefile` only — `test-system` recipe and the
    `test-system-session` sibling each add `-timeout=20m`, with a
    brief `# Timeout raised from the implicit 10m default by Phase
    19b-bis (AGE-379 / C1) because suite-time growth across Phase
    19a + 19c + 19j + 19k under -race pushes the `tests/system`
    package across the 10m per-package default; see plan.md §Phase
    19 File-Level Edits and §Phase 19 Execution Ordering step 4b.`
    comment above each recipe. Commit carries the canonical
    `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer and
    the `#ai-powered` subject tag per AGENTS.md commit rules. **No
    board re-approval** — `Makefile` is outside the LLD-approval-
    frozen `contracts/` set and the R13 plan already authorised the
    contingency. **No ledger cycle consumed** — this is an in-flight
    plan amendment triggered by an SE-posted blocker (AGE-380
    `00caa7e8`), not a post-implementation four-reviewer finding;
    §RE-PLAN LEDGER POLICY cycle counting applies only to the
    post-impl four-reviewer gate. Phase 19j's Gate-4 re-verification
    runs under the raised timeout immediately after this commit
    lands.
5. **M4 Get()-ordering fix commit (Phase 19j)** —
   `fix(008-openbao-provider): #ai-powered phase 19j Get() resolves
   path before health check so invalid-name surfaces in degraded
   state (M4 AGE-379)`. Tree diff: `pkg/openbao/provider.go` +
   `pkg/openbao/provider_test.go` (two files).
6. **M5 JWT-close fix commit (Phase 19k)** —
   `fix(008-openbao-provider): #ai-powered phase 19k NewProvider
   closes AuthMethod on initial-login failure so HS256 hmacKey is
   zeroed (M5 AGE-379)`. Tree diff: `pkg/openbao/provider.go` +
   `pkg/openbao/provider_test.go` (or sibling
   `pkg/jwtissuer/issuer_test.go` — one of the two test files for
   the HMAC-buffer assertion).
7. **Phase 19h verification + execution notes commit** —
   `docs(008-openbao-provider): #ai-powered phase 19h 12-gate
   re-run evidence + Phase 19 Execution Notes (AGE-379)`. Tree
   diff: `specs/008-openbao-provider/tasks.md` only — appends a
   new `### Phase 19 Execution Notes — AGE-379 R6 remediation
   evidence (narrowed)` sub-section capturing the 12-gate re-run
   output, the Phase 19i decision rationale (path a vs. b) + the
   board-re-approval status if path (a), the H2 / M4 / M5 test
   evidence blocks, the Phase 19b verification-only evidence
   (`make test-system` 9m48s PASS on post-Phase-19a HEAD, no
   commit), and the **Phase 19b-bis forward-fire evidence** per
   plan amendment R13.1 ([AGE-381](/AGE/issues/AGE-381)) — the
   10m TIMEOUT output on post-Phase-19i HEAD + staged Phase 19j,
   the Phase 19b-bis Makefile diff (two recipe-level `-timeout=20m`
   insertions + explanatory-comment lines), the raised-timeout
   PASS output from T367, and the Phase 19b-bis commit SHA.

No other agent activity may land on the branch between these
eight commits (six fix-level + one Phase 19b-bis Makefile `fix(...)`
inserted at step 4b per plan amendment R13.1 + one doc commit at
Phase 19h); any interleave re-invokes the AGE-368 §HALT protocol.
The PE doc commit landing the Phase 19 narrowed plan.md + tasks.md
description **landed before** the SE started (`dce7f0a` for R12,
`6a5f56b` for R13, **this commit** for R13.1). No additional PE doc
commit is required between R13.1 and the SE resumption on Phase
19b-bis.

### Phase 19 Post-Gate — 12-Gate Re-Run (Post-Narrowing)

After Phase 19a → 19k all complete, re-run the full 12-gate battery
from §Phase 17g on post-Phase-19 HEAD as part of Phase 19h. Expected
outcomes (narrowed):

- Gates 1–3 (fmt / lint / test-unit): unchanged semantics, expected
  PASS. Phase 19c / 19j / 19k add new unit tests that must also
  pass (`TestValidate_HTTPUpperCase_With_TLSMaterial_Rejected`,
  `TestNewProvider_HTTPUpperCase_With_TLSMaterial_Rejected`,
  `TestGet_InvalidName_DegradedLifecycle_ReturnsInvalidName`,
  `TestNewProvider_JWTAuth_LoginFailure_ZeroesHMACKey`).
- Gate 4 (test-system): expected PASS under the raised
  `-timeout=20m` budget landed by **Phase 19b-bis** (R13.1 forward-
  firing contingency — see §Phase 19 File-Level Edits `Makefile`
  bullet + §Phase 19 Execution Ordering step 4b). Phase 19b's
  9m48s verification on post-Phase-19a HEAD no longer holds on
  post-19c/19i/19j HEAD under `-race` (~12m01s empirical), so the
  pre-authorised Makefile edit fires forward in Phase 19b-bis
  ahead of Phase 19j. The raised timeout, the measured ~12m01s
  suite time, and the Phase 19b-bis commit SHA are all documented
  in §Phase 19 Execution Notes by the Phase 19h docs commit.
- Gate 5 (kustomize-check): unchanged, expected PASS.
- Gate 6 (vulncheck): unchanged, expected PASS (zero new deps).
- Gates 7 / 8 (FR-103 / FR-101 tripwires): unchanged, expected PASS.
- Gate 9 (advisory overlay-scheme tripwire): PASSed at Phase 19h
  run-time; **RETIRED post-AGE-394** (commit `55dabc9`, bivas
  finding #4 — the `make overlay-scheme-check` target and backing
  shell script are gone). No replacement advisory tripwire landed;
  the runtime scheme predicate in `pkg/openbao/{config,provider}.go`
  covered by Gate 11 is the authoritative CISO criterion #2 surface.
- Gate 10 sub-i: unchanged, expected PASS.
- Gate 10 sub-ii: unchanged proof range
  `phase17-pre-rebase..5a93dfe`. Phase 19 adds no new commits
  upstream of `eea01f8` and performs no rebase, so the invariant
  holds trivially — proof block stays empty, asserting exactly
  the same invariant the Gate codifies.
- Gate 11: two-hit `rg` assertion across `config.go` +
  `provider.go`, post-Phase-19c still PASSes — the QM3
  `strings.ToLower` wrap **preserves** the literal `"http://"`
  expression that Gate 11's pattern matches
  (`strings.HasPrefix\(.*, "http://"\)`). **No** Gate 11 pattern
  edit required; the wrap lives on the argument side of
  `HasPrefix`, not inside the pattern literal.
- Gate 12 (atomicity): re-verifies the Phase 17f + Phase 18 + Phase
  19 series is atomic. Post-narrowing Phase 19 does **not** rewrite
  any SHAs, so Gate 12's assertion range holds as-is. Expected
  PASS if no interleaved commits landed during the Phase 19
  window.

If any gate fails on the post-Phase-19 re-run, HALT per AGE-368
§HALT protocol; open a Phase 19 re-plan sub-issue on the
coordination issue. **Zero-deferral** applies to the 6 kept items;
the 9 board-ack-deferred items are explicitly out of scope for the
R7 re-gate.

### Phase 19 Review Tracks (Post-Narrowing)

After Phase 19h passes the 12-gate battery on post-Phase-19 HEAD,
the Task Owner re-invokes the four-reviewer parallel gate (this is
cycle **R7** against the PRD; R6 was the gate that produced the
findings merged here). Review scope per lane, narrowed to the 6
kept items:

| Lane | Assignee | Scope |
| ---- | -------- | ----- |
| Code Reviewer | `code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on the Phase 19 delta — H1 leak closure verification (goroutine dump on `go test -count=1 ./tests/system/...` shows zero lingering `broker/service.(*AuditEmitter).drain` goroutines post-run), C1 closure verification (Gate 4 PASS in default or raised-timeout mode), QM3 case-insensitive predicate + regression tests correctness, H2 reconciliation decision rationale (path a vs. b + board-re-approval status if applicable), M4 `Get()` ordering + regression-test correctness, M5 JWT-close + HMAC-buffer-zero test correctness. Deferred items (QC1/QC2/QM1/QM2/QM4/QM5/M1/M3/QL1/M6) are explicitly **out of review scope**. |
| Codex Code Reviewer | `codex-code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on the Phase 19 delta — same scope plus drift detection between the two predicate sites (`config.go` ↔ `provider.go`) after the QM3 edit, independent verification that the H2 decision's rationale is recorded in §Phase 19 Execution Notes, independent verification that M4's reorder does not regress any existing happy-path Get() behaviour, and that M5's close path is reached under initial-login failure without racing the healthy-auth path. |
| Quality Reviewer | `quality-reviewer` | Manual audit — plan ↔ code parity on §Phase 19 File-Level Edits, **eight-commit atomicity** (six fix-level + one Phase 19b-bis Makefile `fix(...)` at step 4b per plan amendment R13.1 + one Phase 19h doc commit), commit-format compliance (Co-Authored-By canonical trailer on **every** Phase 19 commit + `#ai-powered` + conventional-commit subject — every kept-item commit lands as `test` / `fix` / `docs`, no `build(...)` or other non-QR-approved type; Phase 19b-bis commit lands as `fix(008-openbao-provider): #ai-powered phase 19b-bis raise test-system -timeout for -race suite budget (AGE-379)`), tasks.md ↔ plan.md ↔ code cross-artifact alignment on the kept items, Phase 19 Execution Notes captures the 12-gate re-run + Phase 19b disposition (verification-only, 9m48s, no commit) + Phase 19b-bis disposition (forward-fire, Makefile `-timeout=20m`, T367 PASS evidence + commit SHA) + H2 decision rationale. Deferred items are explicitly out of QR scope for R7; a future policy-wide sweep would open a new ledger cycle. |
| CISO | `ciso` | Security review — CISO binding criterion #2 is still closed after the QM3 case-insensitive edit (in fact **strengthened** — `HTTP://` and `Http://` variants now reject too); FR-019 memory-hygiene invariant is closed by M5 (HS256 `hmacKey` buffer zeroed on initial-login failure); FR-060 taxonomy is reconciled between contract and implementation by the H2 decision (path (a) or (b) — either way the two sides agree post-19i); no new attack surface introduced by M4's ordering change (input validation before liveness is strictly safer). |

Zero findings at any severity across all four lanes on the **6 kept
items** is required before PE runs Ship-phase validation gates. PR
creation on `008-openbao-provider` remains blocked by AGE-341 /
AGE-368 until Phase 19 closes cleanly and the four-reviewer R7
re-gate PASSes.

---

## Phase 20 Re-Plan (AGE-413) — R2 Codex FR-060 `HealthWithContext` Enum Drift Remediation

**Revision-history anchor.** This section is logged in §Appendix A —
Revision History as the `R14 (AGE-413)` row (2026-04-21, PE commit
`9957996`). It is an append-only remediation layer on top of Phase 19
artifacts at HEAD `1dba965` (PR [#17](https://github.com/bivas/agentkeeper/pull/17)
Round 2 — lookup-self validation hardening); §Phase 17 Re-Plan, §Phase
18 Re-Plan, §Phase 19 Re-Plan, and every prior section remain the
binding baseline.

**Authority.** R2 post-PR parallel four-reviewer fan-out on HEAD
`1dba965` returned a merged **3 PASS + 1 FAIL** verdict: Code Reviewer
[AGE-403](/AGE/issues/AGE-403) PASS, Quality Reviewer
[AGE-405](/AGE/issues/AGE-405) PASS, CISO
[AGE-406](/AGE/issues/AGE-406) PASS, Codex Code Reviewer
[AGE-404](/AGE/issues/AGE-404) **FAIL** (one High + one Medium).
Product Owner PRD Conformance Gate on [AGE-411](/AGE/issues/AGE-411)
verdict comment `23cb7601-9986-4a19-91c4-c50600ccc806` at
`2026-04-21T09:14:15Z` classified the Codex FAIL as **FAIL — 1
FR-drift (FR-060)** plus **1 non-FR ride-along** (CC-R2-M1 stale
GoDoc). The FR-drift finding (CC-R2-H1) alone increments the
re-plan-ledger cycle counter; the non-FR ride-along folds into the
same remediation commit without consuming an additional cycle (per
AGENTS.md §RE-PLAN LEDGER POLICY — ledger cycles are driven by
FR-drift classifications, not raw reviewer severity).

**Ledger state (per AGENTS.md §RE-PLAN LEDGER POLICY).** Cycle 2 of
batch 1 was appended to the `re-plan-ledger` document on AGE-275
**before** this re-plan commit landed (`Cycles used this batch: 1 / 5
→ 2 / 5`). Three cycles remain before the 5-cycle HALT. The cycle-2
"Re-plan HEAD" column was patched to `9957996` when this re-plan
commit landed on the branch; the R8 non-FR cleanup remediation
(AGE-422) rides forward without consuming an additional ledger cycle
per AGENTS.md §RE-PLAN LEDGER POLICY — non-FR remediation commits do
not increment the batch counter.

**Scope boundary (binding).** Phase 20 MAY touch only:

- `pkg/openbao/provider.go` — three enum re-bucketings (CC-R2-H1) +
  one GoDoc line update (CC-R2-M1 ride-along). No signature changes,
  no control-flow restructuring beyond the three `Reason:` literals
  and the one structured-log field addition on the
  `openbao.health.lifecycle_degraded` zap record that preserves the
  old `"lifecycle degraded"` string as a `lifecycle_state` field for
  audit-trail continuity.
- `pkg/openbao/provider_test.go` — update the three pinning
  assertions at `TestHealthWithContext_ContextAlreadyCancelled_ReturnsUnhealthyImmediately`
  (`"health check cancelled"` → `"server unreachable"`),
  `TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy`
  (`"lifecycle degraded"` → `"auth token invalid"`), and
  `TestHealth_KVMountMissing_ReturnsUnhealthy` (`kv mount "missing-mount"
  not found` → `"server unreachable"`). Preserve every other invariant
  these tests pin (no outbound call on ctx-cancel and degraded-lifecycle
  short-circuits, unhealthy classification, F6 split-brain closure).
- `tests/system/us6_openbao_health_test.go` — update the
  `TestUS6_Health_DegradedLifecycleSplitBrain` assertion + docstring
  references from `"lifecycle degraded"` to `"auth token invalid"`.
  Preserve every other invariant the test pins (F6 split-brain closure,
  `Eventually` loop budget, broker-level aggregation).
- `specs/008-openbao-provider/plan.md` (this commit — §Per-FR
  Decisions → FR-060 Full-method enum addendum + Phase 20 section +
  Appendix A R14 row).
- `specs/008-openbao-provider/tasks.md` (this commit — Phase 20
  entries T368–T374 appended after the existing Phase 19 Execution
  Notes).

Any file or commit not listed here is **out of bounds** for Phase 20.
Any apparent need outside the scope MUST escalate via Task Owner →
PE → CTO; do NOT silently widen Phase 20.

**Git-history scope: none.** Phase 20 lands as a single fix-level
SE commit plus this plan/tasks doc commit on top of
`008-openbao-provider` HEAD `1dba965`. No rebase, no commit reword,
no force-push.

**Governance locks carried forward.**

- **Zero-deferral.** Both Codex findings (CC-R2-H1 FR-drift + CC-R2-M1
  non-FR ride-along) are remediated in the same commit; neither is
  deferred. PO classification determined only the cycle-counting
  posture, not the remediation posture — both findings are fixed.
- **No new scope.** Phase 20 is a pure implementation-side
  reclassification to honour the FR-060 closed-enum rule already
  declared binding by `contracts/provider-interface.md` §Health Rule
  #2. No new FRs, no new user stories, no new acceptance criteria,
  no contract edits, no board re-approval.
- **Zero refactor.** `NewProvider` auth/lifecycle/OTel paths,
  `ConfigureTLS` invocation, `mapHealthReason` switch table, and the
  outer `HealthWithContext` control flow remain structurally
  unchanged — only the three `Reason:` literals and the one GoDoc
  line are edited.
- **Four-reviewer gate re-run.** After Phase 20h passes the 12-gate
  battery on post-Phase-20a HEAD, the Task Owner MUST re-invoke the
  parallel Code + Codex + Quality + CISO gate as R8. Zero findings at
  any severity on the Phase 20a code delta is required before PE
  resumes the PR-push path (commit is already pushed as part of PR
  #17; the re-gate runs on the PR HEAD + Phase 20a commit stacked
  on top).

### Phase 20 Findings — Merged, De-duped, Severity-Normalized

Reviewer sources: Codex Code Reviewer
([AGE-404](/AGE/issues/AGE-404) — FAIL, two findings); Code Reviewer
([AGE-403](/AGE/issues/AGE-403) — PASS), Quality Reviewer
([AGE-405](/AGE/issues/AGE-405) — PASS), CISO
([AGE-406](/AGE/issues/AGE-406) — PASS) are recorded for completeness
but contribute zero cycle items. Product Owner PRD Conformance Gate
on [AGE-411](/AGE/issues/AGE-411) classified CC-R2-H1 as FR-drift
(cycle-driving) and CC-R2-M1 as non-FR ride-along (no cycle impact).

| # | Finding ID | Reviewer | FR / Classification | Severity | File(s) / Line(s) | Summary |
|---|------------|----------|---------------------|----------|-------------------|---------|
| 1 | **CC-R2-H1** | Codex CR ([AGE-404](/AGE/issues/AGE-404)) | **FR-060 drift (PO: FR-drift)** | High | `pkg/openbao/provider.go:513-548,227,738-745`; `pkg/openbao/provider_test.go:873,926,696`; `tests/system/us6_openbao_health_test.go:258`; `specs/008-openbao-provider/contracts/provider-interface.md:51-100` | `Provider.HealthWithContext` emits three `HealthStatus.Reason` strings outside the FR-060 closed enum pinned by `plan.md:410-450` + `contracts/provider-interface.md` §Health Rule #2 and bound to the **full method** by `plan.md:3065` Appendix B traceability row: (a) `"health check cancelled"` (pre-call ctx.Err() short-circuit); (b) `"lifecycle degraded"` via `isOperational` (degraded-lifecycle short-circuit); (c) `kv mount %q not found` in `kvMountMissingStatus`. Pinning tests compound the drift by asserting the out-of-enum strings. |
| 2 | **CC-R2-M1** | Codex CR ([AGE-404](/AGE/issues/AGE-404)) | Non-FR (PO: ride-along, no cycle impact) | Medium | `pkg/openbao/provider.go:575-578` | Stale GoDoc says `err with *api.ResponseError.StatusCode == 503 → "server sealed"` but `mapHealthReason` falls through to `"server unreachable"` at `provider.go:615` (matches `plan.md:419` Table A row 3 after Phase 17e H3 fix). Pure doc-rot; folds into the same Phase 20a remediation commit as CC-R2-H1. |

**Severity rollup:** 1 High (FR-drift, cycle-driving) + 1 Medium
(non-FR ride-along, folded) = **2 fix-level items, zero deferrals.**

### Phase 20 Decision

Both findings are remediated in a single atomic Phase 20a commit per
the canonical FR-060 enum-mapping table in §Per-FR Decisions → FR-060
Full-method enum addendum:

- **CC-R2-H1 (a) — ctx-cancelled short-circuit.** `Reason:
  "health check cancelled"` → `Reason: "server unreachable"`. The
  pre-call short-circuit at `HealthWithContext`'s entry preserves
  the H2/H3/M1 budget (no outbound call), the ctx error is still
  logged via `p.logger.Warn("openbao.health.ctx_cancelled",
  zap.Error(err))`, and the OTel counter still receives
  `result="unhealthy"`. Only the enum token changes.
- **CC-R2-H1 (b) — degraded-lifecycle short-circuit.** `Reason:
  reason` (with `reason = "lifecycle degraded"`) →
  `Reason: "auth token invalid"`. The `isOperational()` helper
  continues to return the same `(ok bool, reason string)` shape
  for the narrow internal consumer inside `HealthWithContext`
  (kept identical so no other caller breaks); the outer method
  maps `reason != ""` → canonical `"auth token invalid"` on the
  `HealthStatus.Reason` field while preserving the free-form
  `reason` string on a new `zap.String("lifecycle_state", reason)`
  field attached to the `openbao.health.lifecycle_degraded` log
  record so audit trails continue to surface the detailed
  degradation cause. Split-brain F6 closure is preserved
  byte-for-byte: `Healthy=false`, no outbound call, same counter
  attribute.
- **CC-R2-H1 (c) — kv-mount-missing.** `reason :=
  fmt.Sprintf("kv mount %q not found", p.mountPath)` →
  `reason := "server unreachable"` literal. The mount name
  continues to be surfaced via the existing
  `p.logger.Warn("openbao.health.kv_mount_missing", zap.String(
  "mount", p.mountPath))` fields AND the existing OTel counter
  attribute `reason="kv_mount_missing"` — nothing operator-visible
  is lost except the free-form text on `HealthStatus.Reason`,
  which was the FR-060 violation.
- **CC-R2-M1 — GoDoc ride-along.** Line 577 of the `mapHealthReason`
  GoDoc block updates from `// err with *api.ResponseError.StatusCode
  == 503         → "server sealed"` to `// err with
  *api.ResponseError.StatusCode == 503         → "server unreachable"`.
  One-line edit, same atomic commit as (a)/(b)/(c).

**Alternative considered and rejected:** introducing a new enum token
(e.g. `"lifecycle degraded"` or `"kv mount missing"`). Rejected because
(i) the FR-060 closed enum is the approval-frozen contract — adding a
new token would trigger a contract edit under `contracts/`, which is
under the LLD approval-frozen set (approval
[`3b81fb55`](/AGE/approvals/3b81fb55-de2a-4578-8cb3-0ca9af34ee87)) and
would require board re-approval for a strictly larger scope than the
CC-R2-H1 finding warrants; (ii) the existing five enum tokens cover
all three code sites cleanly via their canonical semantic mappings;
(iii) operator-facing detail is preserved end-to-end via structured
log fields + OTel attributes that already exist, so no observability
regression is possible.

### Phase 20 File-Level Edits (Binding — Scope-Locked)

- `pkg/openbao/provider.go`
  - Line 517 (pre-call ctx.Err() branch in `HealthWithContext`):
    replace `Reason: "health check cancelled"` with
    `Reason: "server unreachable"`. Keep the preceding
    `p.otel.healthCheck.Add(...)` and
    `p.logger.Warn("openbao.health.ctx_cancelled", zap.Error(err))`
    calls **verbatim** — they continue to carry the cancellation cause.
  - Line 522-523 (degraded-lifecycle branch in `HealthWithContext`):
    replace `Reason: reason` (where `reason` is the free-form string
    returned by `isOperational()`) with `Reason: "auth token invalid"`.
    Extend the `p.logger.Warn("openbao.health.lifecycle_degraded")`
    call to `p.logger.Warn("openbao.health.lifecycle_degraded",
    zap.String("lifecycle_state", reason))` so the old free-form
    string remains available to log-based audit trails. Leave the
    `isOperational()` helper signature and `"lifecycle degraded"`
    return value at line 227 **unchanged** — the helper's internal
    contract remains the same; only the outer method's mapping of
    the helper's return value onto the FR-060 enum changes.
  - Line 743 (`kvMountMissingStatus` function):
    replace `reason := fmt.Sprintf("kv mount %q not found",
    p.mountPath)` with `reason := "server unreachable"` (literal).
    Keep the preceding `p.otel.healthCheck.Add(...)` call with both
    `result="unhealthy"` AND `reason="kv_mount_missing"`
    attributes **verbatim** and keep the
    `p.logger.Warn("openbao.health.kv_mount_missing",
    zap.String("mount", p.mountPath))` call **verbatim** — they
    continue to carry the mount-path detail. The `fmt` import is
    still required elsewhere in the file, so no import edit.
  - Line 577 (`mapHealthReason` GoDoc — CC-R2-M1 ride-along):
    replace the comment `//	err with *api.ResponseError.StatusCode
    == 503         → "server sealed"` with `//	err with
    *api.ResponseError.StatusCode == 503         → "server unreachable"`.
    Matches the landed switch-fall-through behaviour + Table A row 3
    + `provider.go:615`. No other GoDoc or comment change.
- `pkg/openbao/provider_test.go`
  - `TestHealthWithContext_ContextAlreadyCancelled_ReturnsUnhealthyImmediately`
    (line ~873): update `assert.Equal(t, "health check cancelled",
    hs.Reason)` → `assert.Equal(t, "server unreachable", hs.Reason)`.
    Update the surrounding docstring / comment to reflect the new
    enum mapping (reference Table A row 4 — ctx deadline → server
    unreachable). Preserve every other assertion (`hs.Healthy ==
    false`, `called == false` pre-call short-circuit invariant).
  - `TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy`
    (line ~926): update `assert.Equal(t, "lifecycle degraded",
    hs.Reason, ...)` → `assert.Equal(t, "auth token invalid",
    hs.Reason, "Reason must be the canonical FR-060 \"auth token
    invalid\" enum token when the lifecycle is degraded (Table B
    row 8 semantics extended to pre-probe lifecycle state)")`.
    Update the test docstring above the `func` declaration to
    reflect the new enum mapping + reference the Full-method enum
    addendum. Preserve every other assertion (`hs.Healthy == false`,
    `serverCalled == false` pre-call short-circuit invariant).
  - `TestHealth_KVMountMissing_ReturnsUnhealthy` (line ~696):
    update `assert.Equal(t, \`kv mount "missing-mount" not found\`,
    hs.Reason)` → `assert.Equal(t, "server unreachable", hs.Reason)`.
    Add a follow-up assertion that the `openbao_health_check_total`
    counter was incremented with the `reason="kv_mount_missing"`
    attribute (or a structured-log assertion via observer) so the
    mount-path detail signal is still pinned somewhere in the test
    suite — prevents future regressions on the operator-detail
    preservation invariant. Preserve every other assertion
    (`hs.Healthy == false`).
- `tests/system/us6_openbao_health_test.go`
  - `TestUS6_Health_DegradedLifecycleSplitBrain` (line ~258):
    update `assert.Equal(t, "lifecycle degraded", hs.Reason, ...)`
    → `assert.Equal(t, "auth token invalid", hs.Reason,
    "Reason must be the canonical FR-060 \"auth token invalid\"
    enum token — Table B row 8 extended to pre-probe lifecycle
    state per Phase 20 / AGE-413")`. Update the test docstring and
    the file-top commentary at lines ~154-188 to reflect the new
    enum mapping (replace the three `"lifecycle degraded"` string
    literals in the explanatory block with `"auth token invalid"`
    + a one-sentence pointer to the Phase 20 Full-method enum
    addendum). Preserve every other invariant the test pins
    (F6 split-brain closure, `Eventually` loop budget,
    broker-level aggregation, no outbound call under degraded
    lifecycle).
- `specs/008-openbao-provider/plan.md` (this commit):
  - §Per-FR Decisions → FR-060 Full-method enum addendum (new
    paragraph + 3-row mapping table + non-enum detail preservation
    rules + contract-surface-impact note + ride-along GoDoc note),
    immediately after the Backward-compat note and before the
    FR-090 section header.
  - §Phase 20 Re-Plan (this section) inserted between §Phase 19
    Review Tracks and §Appendix A.
  - §Appendix A — Revision History: new `R14 (AGE-413)` row
    appended after the R13.1 row.
- `specs/008-openbao-provider/tasks.md` (this commit): new §Phase 20
  section (T368–T374) appended after §Phase 19 Execution Notes.

### Phase 20 Out-of-Scope (Lock In Force)

The following items are **explicitly out of Phase 20** and MUST NOT
be touched in the remediation commits:

- **No contract edit.** `contracts/provider-interface.md` §Health
  Rule #2 already declares the closed enum as binding; Phase 20 is
  a pure implementation-side reclassification. Any perceived need
  to touch the contract escalates to the CTO (would require board
  re-approval under approval `3b81fb55`).
- **No `mapHealthReason` switch table changes.** The 7-row switch
  + body-flag branches remain byte-for-byte identical to Table A.
  Only the GoDoc block at lines 575-584 is touched (ride-along
  CC-R2-M1, one-line fix).
- **No signature changes.** `Provider.HealthWithContext`,
  `mapHealthReason`, `isOperational`, `checkKVMount`,
  `kvMountMissingStatus` all retain their existing Go signatures.
- **No new imports.** `fmt` stays in the provider.go import list
  (still used by `kv mount` removal's surrounding call sites if any,
  and by other call sites in the file). No new packages.
- **No OTel counter attribute changes.** The existing
  `openbao_health_check_total` counter attributes
  (`result="unhealthy"`, `reason="kv_mount_missing"`, etc.) are
  preserved exactly so existing dashboards do not regress.
- **No commit rebase or reword.** Phase 20a lands as a fresh
  conventional-commit append on `008-openbao-provider`. No history
  rewrite, no force-push.
- **No scope expansion into other Codex findings.** R2 produced
  exactly two Codex findings (CC-R2-H1 + CC-R2-M1); Phase 20
  covers both. Any subsequent Codex re-review that surfaces a new
  finding starts a **new** ledger cycle (cycle 3 of 5 if
  CC-R2-level, not reused).

### Phase 20 Execution Ordering

Single-commit atomic remediation, followed by the post-gate 12-gate
re-run commit:

1. **Phase 20a — enum re-bucketing + test updates + GoDoc fix.** One
   SE commit with tree diff scoped to `pkg/openbao/provider.go` +
   `pkg/openbao/provider_test.go` +
   `tests/system/us6_openbao_health_test.go`. Commit subject:
   `fix(008-openbao-provider): #ai-powered phase 20a re-bucket HealthWithContext Reason into FR-060 closed enum (CC-R2-H1) + GoDoc 503 fix (CC-R2-M1 AGE-413)`.
   Standalone green required (`make fmt`, `make lint`,
   `make test-unit`, `make test-system` under the Phase 19b-bis
   raised 20m budget, `make vulncheck` — all PASS on the commit
   alone).
2. **Phase 20h — 12-gate re-run + Execution Notes.** One SE (or PE)
   `docs(...)` commit capturing the 12-gate battery PASS evidence
   on post-Phase-20a HEAD and appending a §Phase 20 Execution Notes
   sub-section to tasks.md with: per-gate PASS evidence, commit SHA
   of Phase 20a, plus a reference to the PR #17 review-thread reply
   chain where CC-R2-H1 + CC-R2-M1 are resolved. Commit subject:
   `docs(008-openbao-provider): #ai-powered phase 20h 12-gate re-run evidence + Phase 20 Execution Notes (AGE-413)`.

The PE re-plan commit that lands this plan.md + tasks.md update (the
one currently being authored) comes **before** the Phase 20a SE
commit and is **not** counted as a Phase 20 code commit — it is a
plan-doc refresh commit under the ledger-cycle-2 opening gate.

### Phase 20 Post-Gate — 12-Gate Re-Run

All twelve gates from §Phase 19h carry forward unchanged (gate
definitions are pinned to the Phase 19 baseline). The Phase 20h
commit re-runs all twelve and captures evidence:

| # | Gate | Expected post-Phase-20a | Evidence in §Phase 20 Execution Notes |
|---|------|--------------------------|----------------------------------------|
| 1 | `make fmt` | clean | `gofmt -l` output empty |
| 2 | `make lint` | `0 issues.` | `golangci-lint run ./...` output |
| 3 | `make test-unit` | 26 packages ok | test summary |
| 4 | `make test-system` | PASS under Phase 19b-bis 20m budget | test summary |
| 5 | `make vulncheck` | zero High/Critical | `govulncheck` output |
| 6 | `make kustomize-check` | golden-diff clean | diff output empty |
| 7 | `make overlay-scheme-check` | clean (no `http://` material + TLS) | script output |
| 8 | Gate 8 — commit-format | every Phase 20 commit has canonical `Co-Authored-By` + `#ai-powered` + conventional subject | `git log --format='%B' Phase20a..HEAD` |
| 9 | Gate 9 — overlay scheme predicate | pre-existing PASS carried forward | unchanged from Phase 19h |
| 10 | Gate 10 — canonical proof range | Phase 19 proof range carried forward | unchanged from Phase 19h (Phase 20a is additive, not a rebase) |
| 11 | Gate 11 — scheme predicate dual-hit | `rg` ≥2 hits across `config.go` + `provider.go` | rg output |
| 12 | Gate 12 — CISO C2 atomicity | Phase 20a is a single-tree fix commit + Phase 20h is a single-tree doc commit | `git log --name-only Phase20a..HEAD` |

### Phase 20 Review Tracks

After Phase 20h passes the 12-gate battery on post-Phase-20a HEAD,
the Task Owner re-invokes the four-reviewer parallel gate as **R8**.
Review scope per lane, narrowed to the Phase 20a code delta:

| Lane | Assignee | Scope |
| ---- | -------- | ----- |
| Code Reviewer | `code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on the Phase 20 delta — verify the three `HealthWithContext` `Reason:` literals now all sit inside the FR-060 closed enum; verify the `isOperational()` helper signature is unchanged; verify the `lifecycle_state` zap field preserves the old free-form string; verify the `kvMountMissingStatus` OTel counter attributes are unchanged. |
| Codex Code Reviewer | `codex-code-reviewer` | `/speckit-verify-run` + `/speckit-review-run` on the Phase 20 delta — independent verification that CC-R2-H1 is fully closed (no remaining out-of-enum `Reason:` literals in `pkg/openbao/provider.go` — a single `rg 'HealthStatus{.*Reason:' pkg/openbao/provider.go` cross-check over the closed enum suffices) AND that CC-R2-M1 GoDoc line 577 matches the landed code at line 615. |
| Quality Reviewer | `quality-reviewer` | Manual audit — plan ↔ code parity on §Phase 20 File-Level Edits, commit-format compliance (canonical `Co-Authored-By` + `#ai-powered` + conventional `fix(...)` / `docs(...)` type) on both Phase 20a and Phase 20h, tasks.md ↔ plan.md ↔ code cross-artifact alignment, §Phase 20 Execution Notes capturing the 12-gate re-run evidence. |
| CISO | `ciso` | Security review — FR-019 memory-hygiene invariant unchanged by Phase 20 (no `NewProvider` / auth-method path touched); FR-060 taxonomy now fully reconciled across implementation ↔ contract ↔ tests; no new attack surface introduced. |

Zero findings at any severity across all four lanes on the Phase 20a
code delta is required before the Task Owner signals completion back
to the PE for the PR #17 merge-approval handoff (the PR was created
pre-Phase-20; Phase 20a lands as a fresh commit on the same PR
branch, so external reviewers — Codex `@codex review`, Copilot
`@copilot review`, bivas — MUST also re-review per AGENTS.md §4b
after the PE pushes the Phase 20a + Phase 20h commits).

---

## Appendix A — Revision History (timeline)

Short chronological timeline. Plan-internal detail for each cycle lives
in the linked commit messages and in the referenced `tasks.md` phase.

| Date       | Cycle                     | Summary                                                                                                                                                                                                                                                                           | Landed in `tasks.md`          |
|------------|---------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-------------------------------|
| 2026-04-16 | **R1 — Initial LLD**      | Original plan authored. PO PASS + board LLD approval [`a795173b`](/AGE/approvals/a795173b-ed13-43d2-802d-c8c8ed93f99a) granted.                                                                                                                                                     | Phase 1–10 (initial)          |
| 2026-04-16 | **R2**                    | Four-reviewer gate (Code Reviewer, Codex Code Reviewer, Quality Reviewer, CISO) returned FAIL. 7C / 14H / 21M / 5L; FIX-LEVEL; all nine D-1..D-9 architectural decisions intact.                                                                                                    | Phase 11                      |
| 2026-04-16 | **R3**                    | Second four-reviewer gate FAIL after R2 commit `4198c88`. 2C / 7H / 1M / 0L. FIX-LEVEL.                                                                                                                                                                                            | Phase 12                      |
| 2026-04-17 | **R4**                    | Third four-reviewer gate FAIL after R3 commits `aa94be2` / `e79daf5` / `e7a4be2`. 1C / 2H / 2M / 3L + 3 verification fails. FIX-LEVEL.                                                                                                                                             | Phase 13                      |
| 2026-04-17 | **R4-Late**               | Late Codex second-pass findings (NEW-C1 / NEW-H1 / NEW-H2 / NEW-M1). Appended to R4 cycle per reviewer-stall policy; zero-deferral preserved. FIX-LEVEL.                                                                                                                            | Phase 13h–13j + Theme 26 ext. |
| 2026-04-17 | **R5 (R5-v3 Phase 14)**   | Final four-reviewer gate after R4 commit `2c0eef9`. Remediation landed.                                                                                                                                                                                                            | Phase 14                      |
| 2026-04-17 | **R5 Addendum #2**        | Phase 15 re-plan covering V1 / V2 / T175 / R1-new / R2-new. Four findings; all fix-level with zero deferrals.                                                                                                                                                                     | Phase 15a–15f                 |
| 2026-04-17 | **R5 Addendum #3**        | R5-v3 Phase 15g/15h extension covering F4–F6. F7 descoped on Task Owner directive (AGE-331 comment `b4c9a08d`) and reclassified as **scoping** rather than deferral — compensating controls: commit skill canonical-trailer insertion, `scripts/githooks/pre-commit-coauthor` pre-commit hook, and the Phase 15b CI wrapper. F7 reopening rule retained under a fresh addendum ID. | Phase 15g / 15h (#3b)         |
| 2026-04-17 | **Closure Addendum**      | Board-directed six-FR closure scope (FR-041, FR-060, FR-090, FR-101, FR-103, FR-104, FR-105) opened under AGE-341 / AGE-342. Company Policy #9 override.                                                                                                                          | Phase 15+ (closure phases)    |
| 2026-04-17 | **R5.1**                  | Codex LLD audit re-plan #1 (AGE-344).                                                                                                                                                                                                                                              | —                             |
| 2026-04-17 | **R5.2**                  | PO-fidelity re-plan (AGE-343) — `auth.jwt.role` OPTIONAL with Viper default `"broker"`.                                                                                                                                                                                            | —                             |
| 2026-04-17 | **R5.3**                  | Residual-drift fix (FR-104 nested TLS shape in `data-model.md` §TLSConfig + Matrix 8/9 tightening).                                                                                                                                                                                | —                             |
| 2026-04-17 | **R5.4**                  | Codex LLD audit re-plan #2 (AGE-344).                                                                                                                                                                                                                                              | —                             |
| 2026-04-18 | **R5.5**                  | Codex LLD audit re-plan #3 (AGE-344).                                                                                                                                                                                                                                              | —                             |
| 2026-04-18 | **R5.6**                  | Codex LLD audit re-plan #4 (AGE-344).                                                                                                                                                                                                                                              | —                             |
| 2026-04-19 | **R5.7**                  | Codex LLD audit re-plan #5 (AGE-344).                                                                                                                                                                                                                                              | —                             |
| 2026-04-19 | **R5.8**                  | Codex LLD audit re-plan #6 (AGE-344).                                                                                                                                                                                                                                              | —                             |
| 2026-04-19 | **R5.9**                  | Codex LLD audit re-plan #7 (AGE-344) — audit-track attribution correction.                                                                                                                                                                                                         | —                             |
| 2026-04-19 | **R5.10** (`becfade`)     | Codex LLD audit re-plan #8 (AGE-344) — closure-gate constitution alignment + scope-vs-deferral distinction. Superseded in-place by this reset (R5.10 substantive content is preserved verbatim in §Per-FR Decisions, §Post-Closure Gate, and §Test Coverage Summary).              | —                             |
| 2026-04-19 | **R5.11** (`a5da414`)     | Codex LLD audit re-plan #9 (AGE-344) — constitution-named `make test` (Makefile:93 aggregator) at §Post-Closure Gate item 3 + §Make-target contract target 1; `cmd/secret-broker/config_test.go` TCS row corrected to `kv.version == "v2"` (string) with `timeout` / `health_timeout` moved to the legacy-flat-key deny-list; Matrix 4/5 citations rebound from `kubectl kustomize` to `make kustomize-check`. Superseded in-place by this reset (the three substantive fixes are preserved in §Post-Closure Gate item 3, §Test Coverage Summary row 4, §Make-target contract, and §Per-FR Decisions — the matrices themselves are retired). | —                             |
| 2026-04-19 | **Plan-Reset**            | Board directive comment [`e270f58f`](/AGE/issues/AGE-344#comment-e270f58f-5d0e-4c99-8be8-4af13e446c6c) on AGE-344 halted the R5.x re-plan ↔ audit loop after nine FAIL verdicts. This document is the atomic reset: R5.10 baseline + R5.11 substantive fixes consolidated; nine Audit Checklist Proof Matrices retired; revision-history regex tripwire retired; cross-matrix row-count assertions retired; §Make-target contract simplified to a single paragraph with Makefile line citations. No per-FR decision, no test assertion, no Makefile target binding, and no scope boundary is changed. NO-CODE lock from AGE-341 remains in force. | — (documentation-only reset)  |
| 2026-04-19 | **Plan-Reset Remediation (R10.1)** | Post-reset Codex audit (HEAD `0deb4c1`) FAILed with three High + one Medium cross-artifact drift findings in the supporting artifacts preserved by the reset. Remediation, in place: (H1) `contracts/broker-config.md` env-var table corrected from `AK_PROVIDER_OPENBAO_*` to `AGENTKEEPER_PROVIDER_OPENBAO_*` — matches `cmd/secret-broker/config.go:95` (`v.SetEnvPrefix("AGENTKEEPER")`) and plan §FR-090 file-level edits; full binding list expanded to match plan §Test Coverage Summary row 4. (H2) Stale configurable-`subject` text brought into parity with the PO-PASSED FR-090 derived-`sub` decision across `spec.md` US-2 scenario 2, `research.md` §JWT claims, and `contracts/jwt-issuer.md` (removed `Config.Subject` field, updated `Issue()` signature note and payload example); `contracts/jwt-issuer.md` anchored in Appendix B under FR-090. (H3) `research.md` cert-manager Secret/Certificate names corrected from `openbao-jwt-signing-key` / `openbao-mtls-client` to `broker-jwt-signing-key` / `broker-openbao-client` — matches plan §FR-104 + FR-105 decision, §Post-Closure Gate items 4–5, §Test Coverage Summary rows 9–10, quickstart §Cert-manager Prerequisites, and Appendix B rows FR-104/FR-105. (M1) `contracts/broker-config.md` §Regression Tests rewritten to match the plan TCS inventory byte-for-byte — nine tests in `pkg/openbao/config_test.go` plus three tests in `cmd/secret-broker/config_test.go`, with all prior stale test names (`TestConfig_Validate_RejectsFlatKeys`, `TestConfig_Validate_RejectsIntVersion`, `TestConfig_NamespacePropagatesToClient`, `TestViperDefaults_PostFR090`, `TestConfig_NamespaceDefaultEmpty`, `TestConfig_Validate_DefaultsJWTRoleToBroker`, `TestConfig_Validate_RequiresJWTAudience`) retired. No per-FR decision, no test-coverage scope, no Makefile target binding, and no scope boundary is changed by the remediation — it closes artifact drift only. NO-CODE lock from AGE-341 remains in force. | — (supporting-artifact alignment only) |
| 2026-04-19 | **Plan-Reset Remediation (R10.2)** | Second post-reset Codex audit ([comment `5801a1ed`](/AGE/issues/AGE-344#comment-5801a1ed-ce59-4144-b738-76630ea4075f), HEAD `4a8e375`) FAILed with two Medium artifact-traceability defects. Remediation, in place: (M1) `contracts/provider-interface.md` Table A row-numbering citation rebound from the retired `§Audit Checklist Proof Matrices → Matrix 2 (Error Mapping)` to the live `§Appendix B — Cross-Artifact Traceability row FR-060`, with the byte-for-byte mirror claim rebound to `§Per-FR Decisions — FR-060`. (M2) Closure Addendum preamble now carries a leading **Revision-history anchor** paragraph pointing back to `§Appendix A — Revision History` row `Closure Addendum` (2026-04-17), establishing bidirectional linkage; the paragraph also codifies the forward rule that any subsequent re-plan touching the addendum appends a new Revision History row (this R10.2 entry) rather than mutating the `Closure Addendum` row in place. No per-FR decision, no test-coverage scope, no Makefile target binding, and no scope boundary is changed by the remediation — it closes artifact-only traceability drift. NO-CODE lock from AGE-341 remains in force. | — (supporting-artifact alignment only) |
| 2026-04-19 | **R11 (AGE-359)** (`f463194`)       | Merged four-reviewer gate FAIL on Phase 16 closure HEAD `f463194` ([AGE-354](/AGE/issues/AGE-354) Code FAIL / [AGE-355](/AGE/issues/AGE-355) Codex FAIL Critical / [AGE-356](/AGE/issues/AGE-356) Quality FAIL High×2 / [AGE-357](/AGE/issues/AGE-357) CISO FAIL High). Merged remediation plan produced per zero-deferral policy: 2 Critical (C1 overlay `http://`→`https://`, C2 commit-format reword) + 2 High (H1 rotation docs-vs-code drift, H2 FR-090 system-test gap) + 3 Medium (M1 broker-loader `UnmarshalExact`, M2 orphan `secret.yaml`, M3 FR-041 positive-firing tests) + 8 Low (L1 plan.md signature drift, L2 tasks.md checkbox drift, L3 `role_id` redaction, L4 `:latest` advisory accepted-as-is per PRD §FR-101, L5 `skip_verify+ca` INFO-log, L6 `openbao_auth_total` attribute parity, L7 switch flatten, L8 401/403 branch merge). Phase 17a–17g added with binding execution ordering (17c rebase last per CISO message-only scope constraint from AGE-358 comment `d681ece4`). L1 signature and FR-104/FR-105 rotation language corrected in-place in this re-plan commit. | Phase 17a–17g (T279+) |
| 2026-04-19 | **R11.1 (AGE-359 reconciliation)** (`<this-commit>`) | Reconciliation of the Codex Code Reviewer 19:38:51Z re-review verdict ([AGE-355](/AGE/issues/AGE-355) supersedes 19:20:19Z) and the CISO 19:36:37Z binding C1 acceptance criteria ([AGE-358](/AGE/issues/AGE-358) comment `88a13fc4`), per Task Owner addendum on [AGE-359](/AGE/issues/AGE-359) at 19:44:01Z. Changes: (a) new **H3** code finding — `mapHealthReason` 503 → "server unreachable" taxonomy fix + regression test, folded into Phase 17e; (b) **L1 scope extended** to cover plan.md:410-427 §Per-FR Decisions FR-060 + tasks.md:5514 T252 + tasks.md:5524 T259 artifact-vs-code drift (Codex 19:38 Verification drift), addressed via Phase 17f Step 6.5 L1 artifact-refresh commit; (c) **H1 decision split** into JWT signing-key half (re-read on startup) and mTLS client cert half (NOT re-read on re-auth, Codex 19:38 Codex-M1 refinement); (d) **Phase 17a** extended to cover configmap lines `:20` AND `:35`, sibling sweep, NetworkPolicy conditional check, TLS-enable gate integrity (CISO criteria #1, #2, #4, #5); (e) **Phase 17c** extended with new `us0_openbao_mtls_test.go` wire-level mTLS handshake assertion (CISO criterion #3); (f) **Phase 17f** Step sequence refactored into atomic 3-commit series (rebase + optional SHA-pin refresh + L2 checkbox + L1 artifact refresh) per CISO C2 atomicity contract (AGE-358 comment `88a13fc4` §4); (g) **Phase 17g** expanded from 10 gates to 12 (added Gate 11 TLS-enable gate integrity per CISO #2, Gate 12 CISO C2 atomicity verification). Severity rollup: **2 Critical, 3 High (was 2), 3 Medium, 8 Low** = 16 fix-level items. **Zero deferrals** — 19:20 Codex items (C1/H1/H2) carried forward for re-verification per Task Owner addendum even though they dropped from the 19:38 re-review. | Phase 17a–17g (T279+ with additions) |
| 2026-04-20 | **R11.2 (AGE-275 Option A)** (`<this-commit>`) | Board approval [f723ad23](/AGE/approvals/f723ad23-284c-471b-9986-ad91f16993ca) granted Option A on 2026-04-20T07:52:57Z, authorising a bounded re-plan against [AGE-275](/AGE/issues/AGE-275) to close Phase 17g Gate 11 (CISO binding criterion #2) plan-vs-code drift on HEAD `bffe83a`. Independent verification by CTO / Task Owner / SE confirmed that `pkg/openbao/provider.go:83` calls `apiCfg.ConfigureTLS(...)` unconditionally and `Config.Validate()` does not enforce any `https://` predicate — the plan previously (R11.1) claimed this predicate existed as pre-existing code. Changes (all landed in this commit): (a) §CISO Binding C1 Acceptance Criteria **#2** rewritten — predicate is landed by Phase 18 at both `pkg/openbao/config.go` (`Config.Validate()` primary enforcement) and `pkg/openbao/provider.go` (defensive mirror above `ConfigureTLS`), conditional on any TLS material being configured; no silent plaintext fallback path after Phase 18; (b) §Phase 17a §File-level edits `pkg/openbao/provider.go` bullet rewritten — pre-Phase-18 code does NOT enforce the scheme predicate; enforcement deferred to Phase 18; Phase 17a retains its overlay-configmap-flip-only scope; (c) §Phase 17g **Gate 9** invocation updated from a direct shell call to the new `make overlay-scheme-check` target (thin forwarder — script body unchanged); (d) §Phase 17g **Gate 10** sub-ii canonical proof range pinned to `phase17-pre-rebase..5a93dfe` (T306 post-rebase tip); `..HEAD` expected to be non-empty because trailing `docs(...)` commits (T308, T308a, any Phase 18 doc commit) land outside the proof range per the T307 carve-out; (e) §Phase 17g **Gate 11** rewritten to assert ≥2 hits across `pkg/openbao/config.go` (primary) + `pkg/openbao/provider.go` (defensive mirror); lint-silencer sibling scan extended to both files; pre-Phase-18 failure-mode HALT instruction documented; (f) **new §Phase 18 Re-Plan** section added between §Phase 17 Review Tracks and §Appendix A — covers mandate, root cause, decision, file-level edits, out-of-scope boundaries, gate reconciliation, four-commit atomic execution ordering, and four-reviewer re-gate scope. Rollup: **0 new FRs, 0 new user stories, 1 new plan phase** (Phase 18), **~30 LOC production code + ~60 LOC test code + 1 Makefile target + doc edits**. AGE-368 re-plan lock lifted ONLY for the enumerated scope; all boundaries remain enforced; any scope creep re-invokes §HALT. Board scope boundary: no refactor of `NewProvider` auth/lifecycle/OTel paths, no change to `ConfigureTLS` invocation beyond the added predicate, no new spec-level requirements, no change to CISO criteria #1/#3/#4/#5, no Gate 13 (folded into Gate 9). | Phase 18 (T322–T330) |
| 2026-04-20 | **R12 (AGE-379)** (`<this-commit>`) | R6 post-Phase-18 four-reviewer gate ([AGE-375](/AGE/issues/AGE-375) Code FAIL — C1 Gate 4 timeout + H1 drain leak + M1 checkboxes + M3 `.gitignore` / [AGE-376](/AGE/issues/AGE-376) Codex **stalled** reassigned to `local-board` via §REVIEWER STALL POLICY early-escalation / [AGE-377](/AGE/issues/AGE-377) Quality FAIL — QC1 + QC2 trailers + QM1 `build(...)` + QM2–QM5 code/docs hygiene / [AGE-378](/AGE/issues/AGE-378) CISO **PASS** zero findings) on HEAD `a443e68` returned a merged FAIL. This re-plan is the zero-deferral remediation: §Phase 19 Re-Plan added between §Phase 18 Review Tracks and §Appendix A covering C1 (H1 leak closure + optional Makefile timeout raise as contingency) + H1 (`t.Cleanup(brokerAuditEmitter.Stop)` at 5 system-test call sites) + QC1 + QC2 + QM1 (atomic interactive-rebase reword of `eea01f8`, `98894ca`, `a4a3721` per Phase 17f CISO C2 atomicity contract; no other branch commit touched; plan.md + tasks.md `build(...)`→`chore(...)` prescription refresh landed in a trailing `docs(...)` commit) + M1 (23-checkbox flip across Phase 17a / 17f / 18; 18 checkboxes deliberately left unflipped — 12-gate battery + older-phase stale) + M3 / QL1 (`.gitignore` `.tmp/` standalone `chore(...)` commit) + QM2 (`provider.go` defensive-mirror error-text parity with `Config.Validate`) + QM3 (case-insensitive scheme predicate via `strings.ToLower` at both predicate sites + two regression tests — no Gate 11 pattern edit, literal `"http://"` preserved) + QM4 (defensive-mirror explanatory comment) + QM5 (`Config.Validate` docstring extension). Ledger: cycle 1 / 5 appended to the `re-plan-ledger` on AGE-275 **before** this commit per §RE-PLAN LEDGER POLICY. Severity rollup: **2 Critical + 1 High + 7 Medium + 1 Low = 11 fix-level items, zero deferrals.** Execution ordering: seven-commit SE series (plus one optional Phase 19b contingency commit and one history-rewriting rebase pass inside Phase 19f). Scope lock: no `spec.md` edit, no constitution edit, no new FRs, no new user stories, no new acceptance criteria, no `NewProvider` / auth / lifecycle / OTel / `ConfigureTLS` refactor, no new `make` targets, no Gate 13, no amendment of `quality-reviewer/AGENTS.md` approved-type list, no policy-wide older-trailer sweep. | Phase 19a–19h (T331+) |
| 2026-04-20 | **R11.3 (AGE-369 PO FAIL addendum)** (`<this-commit>`) | Product Owner LLD review on [AGE-369](/AGE/issues/AGE-369) comment [`d5649729`](/AGE/issues/AGE-369#comment-d5649729-edc4-48a3-ae8a-9274be0ac42b) PASSed on all four explicit asks (PRD alignment, conditional-HTTPS rationale, four-commit SE ordering, Gate 10 sub-ii proof range) but returned a bounded FAIL with three wording defects inside the §Phase 18 plan/tasks surface. Fixes applied in this commit — all inside the already-approved Option A scope (no board re-approval required per PO re-request path): (a) **Defect A (High) — T323 vacuous-assertion fix.** §Phase 18 File-Level Edits `pkg/openbao/provider_test.go` bullet rewritten to require `err.Error()` contains `"https://"` AND `"TLS material"` substrings (matching T322's error-text assertion pattern) so the pre-Phase-18 `ConfigureTLS` file-read failure cannot satisfy the test vacuously. T323 explicitly rescoped as a **belt-and-suspenders integration test** with a binding **mirror-isolation caveat** documenting that T326 (`provider.go` defensive mirror) **cannot** be isolated from T325 (`Config.Validate()` primary predicate) by any test under the board scope lock (no `NewProvider` refactor, no `newProviderFromValidatedConfig` helper); T326's independent coverage comes from **Phase 17g Gate 11** static scan (CISO criterion #2 dual-hit assertion across `config.go` + `provider.go` + lint-silencer sweep). §Phase 18 Decision §Point 2 rewritten with the same semantics (`Validate()` fires first at `NewProvider:59`; mirror's active role arises only if a future refactor removes the `Validate()` call or the predicate from `Validate()`). (b) **Defect B (Low) — `strings` import parity.** §Phase 18 File-Level Edits `pkg/openbao/provider.go` bullet corrected — `provider.go` **already imports** `strings` (added in Phase 17e commit `23e7cbd` as part of H3 `mapHealthReason` remediation; `pkg/openbao/provider.go:11`); no import edit required. (c) **Defect C (Low) — `NewProvider` signature parity.** §Phase 18 File-Level Edits `pkg/openbao/provider_test.go` bullet corrected — `NewProvider(cfg Config, opts ...Option) (*Provider, error)` takes **no** `context.Context` argument (citation pinned to `pkg/openbao/provider.go:58`); test invocation is `NewProvider(cfg)`, not `NewProvider(ctx, cfg)`. Rollup: **3 wording fixes inside plan.md §Phase 18 Decision + §Phase 18 File-Level Edits + tasks.md T323 / T326 + Phase 18a / 18b checkpoints**. No new FRs, no new user stories, no new phases, no spec.md edits, no constitution.md edits, no gate-count change — all fixes inside the AGE-275 Option A scope boundary. | Phase 18 (T322–T330, wording tightened on T323 + T326 + checkpoints) |
| 2026-04-20 | **R13 (AGE-379 board-ack narrowing)** (`<this-commit>`) | Board directive on [AGE-379](/AGE/issues/AGE-379) comment [`cdf55c69`](/AGE/issues/AGE-379#comment-cdf55c69-874d-4121-a570-ce8f78c8f1e2) at `2026-04-20T12:26:47.717Z` ("*When re-planning, consider only issues that conflict with the GH functional requirements. If they are not damaging the code or compliance — you can ignore them.*") arrived after the R12 re-plan landed on `dce7f0a` (`12:19Z`) but before Task Owner dispatched the SE. Task Owner applied the filter in [AGE-379 comment `f581e2fd`](/AGE/issues/AGE-379#comment-f581e2fd-93f6-47b5-b925-e434fd678b6f) at `12:33:32Z` and returned the PRD to the PE for scope refinement **inside cycle 1 / 5 of the Re-Plan Ledger** (same row; no new cycle opened). Simultaneously, late-arriving Codex R6 findings on [AGE-376](/AGE/issues/AGE-376) comment [`05eee91e`](/AGE/issues/AGE-376#comment-05eee91e-e840-4d24-b073-0d77f8d55e4b) at `11:55:39Z` are folded into the same cycle 1 row per §REVIEWER STALL POLICY — three of the four Codex items survive the board-ack filter (H2, M4, M5 all KEEP; M6 DEFER as docs rot). Amendment applied in place: (1) §Phase 19 header + authority + ledger state + scope boundary rewritten to reflect narrowing; (2) §Phase 19 Findings severity rollup recomputed as 1 Critical + 2 High + 3 Medium = **6 fix-level items + 9 deferred items** (2 QR-Critical QC1 / QC2 + 6 Medium QM1 / QM2 / QM4 / QM5 / M1 / M6 + 1 Low QL1 + 1 Medium M3), with new §Phase 19 Deferred (Board-Ack `cdf55c69`) block enumerating all nine deferred items + rationale; (3) §Phase 19 Decision narrowed from 13 dispositions to 6 (C1 / H1 / QM3 unchanged; H2 added with two-option decision point between contract edit — triggers board re-approval under [`3b81fb55`](/AGE/approvals/3b81fb55-ed13-43d2-802d-c8c8ed93f99a) — and impl revert; M4 added as `Get()` ordering fix + regression test; M5 added as JWT-auth-close-on-failure + HS256 HMAC-buffer zero test); (4) §Phase 19f Atomic Rebase Contract section **deleted entirely** (QC1/QC2/QM1 deferred → no reword, no force-push, no quiet window); (5) §Phase 19 File-Level Edits narrowed — added `pkg/openbao/contracts/provider-interface.md` (conditional on H2 path (a)) + test entries for M4 / M5 regression tests; removed QM2 parity edit, QM4 comment, QM5 docstring, `.gitignore` edit, rebase-refresh doc edits, checkbox-flip edits; (6) §Phase 19 Out-of-Scope expanded to document the nine deferrals + no-rebase + no-force-push boundary; (7) §Phase 19 Execution Ordering narrowed from 8 commits to **6 fix-level commits + 1 contingency + 1 doc** (19a H1 → 19b C1 verify → 19c QM3 only → 19i H2 → 19j M4 → 19k M5 → 19h gate re-run); (8) §Phase 19 Post-Gate — 12-Gate Re-Run narrowed (Gate 10 sub-ii / Gate 12 assertions updated — no rebase means no SHA rewrite, assertion holds trivially; Gate 11 unchanged); (9) §Phase 19 Review Tracks narrowed to the 6 kept items with deferred items explicitly out of R7 review scope. `re-plan-ledger` cycle-1 row on AGE-275 patched with narrowing addendum in the findings-summary cell + HEAD column re-patched to this commit's SHA; **ledger stays at 1 / 5 cycles used on batch 1; four cycles remain**. Rollup: **6 kept / 9 deferred = 15 items accounted for** (was 11 in R12; +4 late Codex = H2 / M4 / M5 / M6, of which H2 / M4 / M5 kept and M6 deferred). **Zero new FRs, zero new user stories, zero new acceptance criteria, zero rebase, zero force-push, zero branch-history rewrite.** | Phase 19a–19k narrowed (T331–T365 tightened; T344–T352 re-scoped to H2 / M4 / M5; T353–T365 renumbered gate-runner tasks) |
| 2026-04-20 | **R13.1 (AGE-381 in-flight amendment — Phase 19b-bis forward-fire)** (`<this-commit>`) | Software Engineer posted blocker [`00caa7e8`](/AGE/issues/AGE-380#comment-00caa7e8-2af8-490e-a65d-77ff86ac6426) on [AGE-380](/AGE/issues/AGE-380) at `2026-04-20T15:19:29Z`: Phase 19j code is complete in working tree (TDD red→green, all pre-commit gates green) but `make test-system` under `-race` times out after the implicit 10m per-package `go test` default. Measured on post-Phase-19i HEAD (`ca24a05`) + staged Phase 19j: `tests/system` package = 721.035s (~12m01s) — panics at 10m. Identical invocation with `-timeout=20m` PASSes with exit 0. The Phase 19b slot was a pre-authorised contingency that on Phase 19b execution (post-Phase-19a HEAD) fired the verification-only branch — 9m48s under the implicit 10m, no Makefile commit landed. Post-19c / post-19i / staged-19j test additions under `-race` variance push the same suite across the 10m cliff → the Phase 19b Gate-4 TIMES-OUT condition re-triggers **forward**. Task Owner routed the scope-ambiguity escalation to the PE on [AGE-381](/AGE/issues/AGE-381) at `2026-04-20T15:47:08Z` per [`fdf49d3b`](/AGE/issues/AGE-275#comment-fdf49d3b-c067-4b70-8027-6c5886c0b933) handoff posture. Amendment landed in this commit: (a) §Phase 19 File-Level Edits `Makefile` bullet rewritten from "contingency only, on post-Phase-19a HEAD" to "Phase 19b-bis forward-firing contingency, MANDATORY on post-19i HEAD", picks `-timeout=20m` on both `test-system` and `test-system-session` targets with two explanatory `# Timeout raised …` comment lines, cites approval surface (`Makefile` NOT under `contracts/` → no board re-approval required), cites suite-time measurements + SE's 20m PASS log + headroom rationale (15m rejected as ≤20% margin, 25m rejected as over-generous, 20m ≈43% margin); (b) §Phase 19 Execution Ordering new step **4b** inserted between step 4 (Phase 19i) and step 5 (Phase 19j) describing the Phase 19b-bis commit (`fix(008-openbao-provider): #ai-powered phase 19b-bis raise test-system -timeout for -race suite budget (AGE-379)`, tree diff `Makefile` only, standalone green), plus the opening paragraph updated from "plus one optional Phase 19b contingency commit" to "plus one mandatory Phase 19b-bis Makefile-timeout forward-fire commit"; (c) §Phase 19 Post-Gate — 12-Gate Re-Run **Gate 4** row rewritten to reflect PASS under the Phase 19b-bis raised `-timeout=20m` budget on post-Phase-19 HEAD (the Phase 19b 9m48s evidence no longer holds; documentation anchor remains `§Phase 19 Execution Notes` by Phase 19h); (d) §Phase 19 Re-Plan Total Code Delta row for `Makefile` updated from "~1 LOC (only if Phase 19b falls back)" to "~2 LOC + two explanatory comments (Phase 19b-bis forward-firing)"; (e) `tasks.md` §Phase 19 execution-ordering narrative updated to splice the Phase 19b-bis commit between steps 4 (Phase 19i) and 5 (Phase 19j); (f) new `tasks.md` **§Phase 19b-bis** sub-section inserted between §Phase 19i checkpoint and §Phase 19j header with tasks **T366** (edit `Makefile` to add `-timeout=20m` on `test-system` + `test-system-session` recipes + explanatory comments) and **T367** (re-run `make test-system` on post-Phase-19i HEAD + Phase 19j working tree, assert PASS under 20m budget, capture output for §Phase 19 Execution Notes). **Non-ledger posture:** this amendment is an in-flight SE-posted blocker (not a post-implementation four-reviewer finding); §RE-PLAN LEDGER POLICY cycle counting applies only to the post-impl four-reviewer gate (Code Reviewer / Codex Code Reviewer / Quality Reviewer / CISO). Ledger stays at Batch 1 · `1 / 5 cycles used`; four cycles remain. **No board re-approval required:** `Makefile` is outside the LLD-approval-frozen `contracts/` surface (approvals [`3b81fb55`](/AGE/approvals/3b81fb55-de2a-4578-8cb3-0ca9af34ee87) + [`7391ef68`](/AGE/approvals/7391ef68-41b5-434e-b0bf-1d069d784e75) freeze only `specs/008-openbao-provider/contracts/*.md`) and the R13 plan already pre-authorised the Phase 19b contingency — this is a forward-fire of an already-granted contingency allowance, not a new scope introduction. Rollup: **0 new FRs, 0 new user stories, 0 new acceptance criteria, 0 new gates, 0 ledger cycles consumed, 0 board re-approvals triggered. +1 new phase (19b-bis) with 2 new tasks (T366, T367); +1 commit in the SE series (7 fix-level + 1 doc → 8 code commits + 1 doc)**. Post-amendment SE execution ordering: Phase 19b-bis (Makefile) → Phase 19j (M4) → Phase 19k (M5) → Phase 19h (12-gate re-run + §Phase 19 Execution Notes). | Phase 19b-bis (T366, T367) |
| 2026-04-21 | **R14 (AGE-413)** (`<this-commit>`) | R2 post-PR four-reviewer fan-out on HEAD `1dba965` (PR [#17](https://github.com/bivas/agentkeeper/pull/17) Round 2 — lookup-self validation hardening) returned a merged **3 PASS + 1 FAIL** verdict: Code Reviewer [AGE-403](/AGE/issues/AGE-403) PASS, Quality Reviewer [AGE-405](/AGE/issues/AGE-405) PASS, CISO [AGE-406](/AGE/issues/AGE-406) PASS, Codex Code Reviewer [AGE-404](/AGE/issues/AGE-404) **FAIL** (one High + one Medium). PO PRD Conformance Gate on [AGE-411](/AGE/issues/AGE-411) verdict comment `23cb7601-9986-4a19-91c4-c50600ccc806` at `2026-04-21T09:14:15Z` classified the FAIL as **FAIL — 1 FR-drift** (CC-R2-H1, FR-060 — `HealthWithContext` full-method enum drift) **plus 1 non-FR ride-along** (CC-R2-M1, stale GoDoc on `mapHealthReason` 503 line). Ledger gate: `Cycles used this batch: 1 / 5 → 2 / 5` on Batch 1 appended to the [`re-plan-ledger`](/AGE/issues/AGE-275#document-re-plan-ledger) document on [AGE-275](/AGE/issues/AGE-275) **before** this re-plan commit landed per §RE-PLAN LEDGER POLICY — three cycles remain before 5-cycle HALT. Re-plan sub-issue: [AGE-413](/AGE/issues/AGE-413). Landed changes (all in this commit): (a) new §Per-FR Decisions → FR-060 **Full-method enum addendum** (paragraph + 3-row mapping table + non-enum detail preservation rules + contract-surface-impact note + ride-along GoDoc note) inserted between the §Backward-compat note and the §FR-090 section header — clarifies that the FR-060 closed enum binds to the **full `Provider.HealthWithContext` method** per `plan.md:3065` Appendix B traceability, not only to the `mapHealthReason` helper, and records the three canonical enum re-bucketings: ctx-cancelled short-circuit → `"server unreachable"` (Table A row 4 semantic — context deadline / no-HTTP-response), degraded-lifecycle short-circuit → `"auth token invalid"` (Table B row 8 semantic extended to pre-probe lifecycle state), kv-mount-missing → `"server unreachable"` (Table A row 6 semantic — any non-200 HTTP response); (b) §Phase 20 Re-Plan (AGE-413) — R2 Codex FR-060 `HealthWithContext` Enum Drift Remediation section inserted between §Phase 19 Review Tracks and §Appendix A, covering authority, ledger state, scope boundary, governance locks carried forward, findings (1 High FR-drift + 1 Medium non-FR ride-along, zero deferrals), decision, file-level edits, out-of-scope lock, execution ordering (two-commit atomic: Phase 20a fix + Phase 20h docs), post-gate 12-gate re-run, and Phase 20 Review Tracks (R8 four-reviewer gate); (c) this Appendix A R14 row appended after R13.1. Rollup: **0 new FRs, 0 new user stories, 0 new acceptance criteria, 0 contract edits, 0 board re-approvals triggered. +1 new phase (Phase 20) with 2 new sub-phases (20a fix + 20h docs); new tasks T368–T372 in tasks.md; 1 ledger cycle consumed (cycle 2 / 5 of Batch 1)**. **Scope lock (binding):** no `spec.md` edit, no `constitution.md` edit, no `contracts/*.md` edit, no new FRs, no new user stories, no new acceptance criteria, no `NewProvider` / auth / lifecycle / OTel / `ConfigureTLS` refactor, no `mapHealthReason` switch table change (only the GoDoc ride-along line at provider.go:577), no new `make` targets, no new validation gates, no rebase, no force-push, no amendment of `quality-reviewer/AGENTS.md` approved-type list, no policy-wide older-trailer sweep. Post-R14 SE execution ordering (single-commit fix + single-commit docs): Phase 20a (provider.go + provider_test.go + us6_openbao_health_test.go) → Phase 20h (12-gate re-run + §Phase 20 Execution Notes). | Phase 20a–20h (T368–T374) |

## Appendix B — Cross-Artifact Traceability

Flat, FR-keyed anchor set. Each row names the canonical section in every
artifact that MUST agree on the FR's decision. Reviewers validating
cross-artifact consistency `rg`-grep the Appendix B columns directly — no
plan-internal regex tripwire, no recursive row-count assertion. If a
future edit breaks one of these anchors, that is a legitimate
FAIL-worthy drift and the reviewer reports it against whichever artifact
lost parity.

| FR       | `plan.md` section                                    | `contracts/*.md`                                                               | `data-model.md`                            | `quickstart.md`                              | `research.md` | Code surface                                                                                                                                                   | Tests                                                                                                                                                                 | Make target                                                |
|----------|------------------------------------------------------|--------------------------------------------------------------------------------|--------------------------------------------|----------------------------------------------|---------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------|------------------------------------------------------------|
| FR-041   | §Per-FR Decisions — FR-041                           | —                                                                              | —                                          | —                                            | §Observability | `pkg/openbao/otel.go` + `pkg/openbao/token_lifecycle.go` (`retryReauth`)                                                                                       | `pkg/openbao/token_lifecycle_test.go` — `TestRetryReauth_{RenewSelfFailure,ReauthLoginFailure,BackoffExhausted}_RecordsCounter` + `TestRetryReauth_Success_NoErrorCounter` | `make test`                                                |
| FR-060   | §Per-FR Decisions — FR-060                           | `provider-interface.md` §Health Table A (rows 1–6) + Table B (row 8)           | —                                          | —                                            | §Observability | `pkg/openbao/provider.go` (`mapHealthReason`, `HealthWithContext`)                                                                                             | `pkg/openbao/provider_test.go` — `TestMapHealthReason_*` (8 rows) + `tests/system/us6_openbao_health_test.go` — `TestHealth_Uninitialized_ReportsReason` + `TestHealth_Sealed_ReportsReason` | `make test` + `make test-system`                           |
| FR-090   | §Per-FR Decisions — FR-090                           | `broker-config.md` §Nested Schema + §Removed vs. Old Schema + §Environment-Variable Bindings + §Regression Tests + `auth-method.md` §Login flow + `jwt-issuer.md` §Config (no `Subject` field) + §Payload (derived `sub`) | §KVConfig + §AuthConfig + §TLSConfig       | §Step 3 + §Appendix Secret-key mappings + §Auth Method Quick Reference (no `subject` key) | R-3 (§JWT claims, post-FR-090 derived `sub`) | `pkg/openbao/config.go` + `cmd/secret-broker/config.go` + `pkg/openbao/auth.go` (derives `sub`) + `pkg/openbao/provider.go` (`SetNamespace`) + `pkg/jwtissuer/issuer.go` (no `Subject` field) | `pkg/openbao/config_test.go` (9 tests incl. `TestValidate_LegacyFlatKey_Rejected` + `TestValidate_NamespacePassThrough`) + `cmd/secret-broker/config_test.go` (3 tests incl. `TestLoadConfig_OpenBaoLegacyFlatKey_Rejected`) + `tests/system/us2_openbao_jwt_test.go` (asserts derived `sub` + `aud` + `role` in login body) + `tests/system/us3_openbao_approle_test.go` (fixture YAML updated to nested shape) | `make test` (`./pkg/...` + `./cmd/...`) + `make test-system` |
| FR-101   | §Per-FR Decisions — FR-101                           | —                                                                              | —                                          | §Step 1 + compose swap note                  | R-5           | `tests/system/openbao_helpers_test.go` (`testcontainers.ContainerRequest.Image`)                                                                               | Full `tests/system/us{1..7}_openbao_*_test.go` suite exercises GHCR image end-to-end                                                                                   | `make test-system`                                         |
| FR-103   | §Per-FR Decisions — FR-103                           | —                                                                              | —                                          | §Production note (overlay path)              | —             | `deploy/kustomize/secret-broker/overlays/openbao/**` (renamed from `.../openbao/**`) + `Makefile` (kustomize build path) + `specs/008-openbao-provider/tasks.md` | `make kustomize-check` golden-diff + §Post-Closure Gate item 6 `rg` one-liner (`scripts/tests/lint-overlay-path_test.sh` advisory retired in AGE-394 commit `55dabc9`) | `make kustomize-check`                                     |
| FR-104   | §Per-FR Decisions — FR-104 + FR-105                  | —                                                                              | §TLSConfig (nested)                        | §Cert-manager Prerequisites (Production)     | —             | `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` (new; `broker-jwt-signing-key` Certificate) + `kustomization.yaml` (resources append) + `README.md` (new) | `make kustomize-check` golden-diff pins `metadata.name=broker-jwt-signing-key`, `spec.issuerRef.{name,kind}`, `spec.secretName`, `spec.privateKey.{algorithm,size}` byte-for-byte | `make kustomize-check`                                     |
| FR-105   | §Per-FR Decisions — FR-104 + FR-105                  | —                                                                              | §TLSConfig (nested — `client.{cert,key}`)  | §Cert-manager Prerequisites (Production)     | —             | `deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` (`broker-openbao-client` Certificate)                                                        | `make kustomize-check` golden-diff pins `metadata.name=broker-openbao-client`, `spec.issuerRef.{name,kind}`, `spec.secretName`, `spec.privateKey.{algorithm,size}` byte-for-byte | `make kustomize-check`                                     |
