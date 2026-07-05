# Implementation Plan: Stamp session-revoke audit event with the operator's correlation id

**Branch**: `031-revoke-correlation-id` | **Date**: 2026-07-02 | **Spec**: [`spec.md`](./spec.md)

**Input**: Feature specification from `/specs/031-revoke-correlation-id/spec.md`

## Summary

When an operator revokes a session from the dashboard, two `session.revoke`
audit records are produced: **Event A** (dashboard-api operator-intent) and
**Event B** (session-manager's own revoke record). The feature requires Event B
to adopt the correlation id the dashboard propagates downstream (as
`X-Request-Id`) so both records share one join key, while direct/non-dashboard
callers keep the existing self-generated-id behavior. This is a backend
correctness fix in session-manager only — no deployment, UI, or audit-schema
change (spec §Assumptions "Scope boundary").

**Technical approach (from research):** the propagation-and-stamping *mechanism*
already exists in the tree, delivered by commit `81ad75b`
("propagate correlation IDs …"): the shared `pkg/httpmw.CorrelationID`
middleware resolves an inbound correlation id (`X-Correlation-Id`, falling back
to `X-Request-Id`, else a fresh UUID) into the request context via
`operator.WithCorrelationID`, and `internal/session/service.auditEmitter.Emit`
already stamps every emitted event with `operator.CorrelationIDFromContext(ctx)`.
The session-manager router already wires that middleware
(`internal/session/transport/http/routes.go`). Therefore the deliverable for
this feature is **not new plumbing** but **locking the spec guarantee in with
tests**: promote the currently *conditional* Event-B correlation assertion in the
end-to-end revoke suite to an **unconditional** joined-pair assertion (US1/P1),
add explicit no-regression coverage for correlation-absent direct callers
(US2/P2), and verify the same context-based adoption already covers other
operator-attributable mutations (US3/P3). Any production delta is limited to
small, additive hardening only if a test exposes a real gap. See
[`research.md`](./research.md) for all decisions and the current-state audit.

## Technical Context

**Language/Version**: Go 1.26.2 (per `go.mod`; latest stable per constitution).

**Primary Dependencies**: existing repo deps only — chi (HTTP router), viper
(config), zap (logging), OpenTelemetry SDK (metrics/traces), cobra (CLI),
`google/uuid`, `pkg/audit` (audit emission + `audit.Event.CorrelationID`),
`pkg/operator` (`WithCorrelationID` / `CorrelationIDFromContext` / `Attribution`),
`pkg/httpmw` (`CorrelationID` + operator-identity middleware), pgx/v5 + pgxpool
(session store, tests), testify + Testcontainers-go (tests). **No new external
dependencies.**

**Storage**: None added. Session state stays in session-manager's PostgreSQL
(`sessions` table, unchanged). The only persisted artifact touched is the audit
JSONL written via `pkg/audit`; the `CorrelationID` field already exists —
**no schema/struct change** (FR-005).

**Testing**: Go `testing` + `testify` unit tests (service/middleware level);
Testcontainers-go system tests (`//go:build system`) standing up real
session-manager + PostgreSQL (+ dashboard-api + client-admin + client-auditor for
the joined-pair scenario) — one independently-runnable path per user story.

**Target Platform**: Linux container on Kubernetes. session-manager service; this
feature touches only request-scoped behavior + tests, so it adds **no** manifest,
config key, or deployment change.

**Project Type**: Backend correctness fix / test-hardening in an existing Go
microservice (session-manager) plus shared `pkg/httpmw` + `pkg/operator` seams
(consumed, already present).

**Performance Goals**: No new hot-path work. Correlation resolution is an O(1)
header read + sanitize already performed once per request by existing middleware;
stamping is a struct-field assignment in the existing emit path. No measurable
latency impact.

**Constraints**: Observability-only and best-effort — correlation stamping MUST
NOT change whether/how a session is revoked and MUST NOT fail the revoke if
stamping/emission errs (FR-006, Principle V no-dropped-audit-outcome). Absent,
empty/whitespace, or invalid (oversized/non-printable) inbound values fall back
to a self-generated id (FR-004). No audit-schema change (FR-005).

**Scale/Scope**: One revoke path (`DELETE /v1/sessions/{sessionId}`) as the P1
target; the same context-based adoption already spans every session-manager
mutation emitter (create/refresh/revoke-by-client/expire) for P3 consistency.
Deliverable centers on ~3 test surfaces (unit emitter, unit/middleware, system
joined-pair + regression).

**Key dependencies & assumptions**:
- **D1 (satisfied)** — the correlation middleware, operator context helpers, and
  emitter stamping are already merged in this branch's history
  (commit `81ad75b`); the BFF revoke client already forwards the shared id as
  `X-Request-Id` (`internal/dashboard/sessions/clients.go`). No cross-branch
  merge is required for this feature to build or run.
- **A1 (closes 024's A2)** — per `specs/024-bff-sessions` Assumption A2 and
  `contracts/operator-intent-audit.md`, Event A/Event B share a correlation id
  *only once the downstream service stamps it*. This feature makes that stamping
  a guaranteed, regression-protected behavior rather than an optional one.
- **A2 (non-blocking)** — the existing end-to-end revoke system test
  (`tests/system/us2_bff_session_revoke_test.go`) still guards Event-B
  correlation behind `if eventB.CorrelationID != ""`; tightening it to an
  unconditional equality is the P1 lock and the "fails-first" TDD anchor
  (see Constitution Check §I).

## Constitution Check

*GATE: re-evaluated after Phase 1 design — still PASS.*

| Principle | Verdict | Evidence |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS | The guaranteeing tests are authored/tightened before any production edit. The TDD "red" anchor is the **unconditional** Event-B correlation assertion (US1) plus a dedicated single-session revoke-with-`X-Request-Id` emitter/system test; a no-regression test (US2) asserts a self-generated id when none is propagated. Each user story is independently runnable via `//go:build system` Testcontainers tests with realistic deps. Because the mechanism already exists, most tests are expected to pass on first run — they exist to **prevent regression** of a spec-critical guarantee; the tightened conditional assertion is the failing-before-lock signal. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Reuses the already-present shared `pkg/httpmw.CorrelationID` + `pkg/operator` context seam and the existing emitter — **zero new abstraction, zero new deps, no schema change** (YAGNI). No production code is added unless a test exposes a real gap; any such delta is additive and minimal. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Correlation resolution lives in transport middleware (`pkg/httpmw`), is carried as a request-scoped value (`pkg/operator`), and is consumed by the application/service emitter. No business rule moves into HTTP/DB adapters; the revoke domain logic is untouched. |
| **IV. Interface-Driven Composition** | ✅ PASS | No new interfaces are invented. Existing seams (`domain.AuditEmitter`, `audit.Auditor`) are reused; unit tests fake the auditor to assert the stamped `CorrelationID`. |
| **V. Security, Errors, Observability** | ✅ PASS | Stamping is observability-only and best-effort: `auditEmitter.Emit` logs + counts (`session_audit_emit_total`) on write failure and never returns an error into the revoke path (FR-006). Inbound values are sanitized (≤128 bytes, printable ASCII, trim; whitespace-only ⇒ absent) preventing header-injection/log-forging; a single header value is selected deterministically. Existing OTel spans/metrics remain. |
| **Technical Standards** | ✅ PASS | Go + chi + viper + zap + OTel + cobra + testify + Testcontainers; validated via `make fmt`/`make lint`/`make test`/`make test-system`/`make vulncheck`. Runtime behavior remains K8s-deployable with no config/manifest change. |

**Initial gate (pre-Phase 0)**: PASS — no violations. The only unknowns were the
current-implementation-status and edge-case-mapping research items, now resolved
in `research.md`.

**Post-design gate (after Phase 1)**: PASS — the design adds no new production
component, dependency, interface, or schema; nothing to record in Complexity
Tracking.

## Project Structure

### Documentation (this feature)

```text
specs/031-revoke-correlation-id/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 — decisions R1–R8 + current-state audit
├── quickstart.md        # Phase 1 — runnable validation mapped to FR/SC
├── contracts/           # Phase 1
│   └── revoke-correlation.md   # inbound correlation surface + Event B stamping contract
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

> **Note:** `data-model.md` is intentionally omitted — this feature introduces no
> new persisted entity and **no `audit.Event` field** (`CorrelationID` already
> exists). The correlation-identifier entity and Event A/Event B relationship are
> documented in [`contracts/revoke-correlation.md`](./contracts/revoke-correlation.md)
> and the spec's Key Entities section.

### Source Code (repository root)

```text
pkg/httpmw/
├── correlation.go            # CorrelationID middleware (PRESENT — X-Correlation-Id → X-Request-Id → UUID)
├── correlation_test.go       # middleware unit tests (may add absent/blank/oversized cases)
└── operator.go               # SanitizeOperatorValue (PRESENT — ≤128B, printable ASCII, trim)

pkg/operator/
└── identity.go               # WithCorrelationID / CorrelationIDFromContext (PRESENT)

internal/session/
├── service/audit_emitter.go       # Emit stamps CorrelationID from ctx (PRESENT — no change expected)
├── service/audit_emitter_test.go  # unit: stamped-when-present / empty-when-absent (may extend for revoke)
├── service/session_service.go     # Revoke / RevokeByClient emit path (context flows through — no change expected)
└── transport/http/routes.go       # wires httpmw.CorrelationID after RequestID (PRESENT)

internal/dashboard/sessions/
└── clients.go                # BFF forwards shared id as X-Request-Id on DELETE (PRESENT — reference only)

tests/system/
├── us1_session_revoke_by_id_test.go     # US1 — extend: single-session revoke stamps propagated X-Request-Id
├── us2_bff_session_revoke_test.go       # US1 — tighten: UNCONDITIONAL Event A == Event B correlation join
└── us4_session_revoke_test.go           # US2/US3 — no-regression (absent id) + revoke-by-client consistency
```

**Structure Decision**: No new package or file is required by the mechanism.
Work is concentrated in **tests** that pin the spec guarantee, exercising the
existing session-manager emitter through the existing shared middleware, plus the
existing BFF→session-manager end-to-end path. Production files are listed to make
explicit that they already implement the behavior; edits to them are expected
only if a test reveals a real gap, and would be minimal and additive.

## Complexity Tracking

No constitution violations require justification. The feature adds no new
project, dependency, interface, abstraction, or schema change; the entire
mechanism composes onto already-present shared seams.
