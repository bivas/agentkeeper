# Phase 0 Research: session-revoke correlation-id stamping

**Feature**: `031-revoke-correlation-id` | **Date**: 2026-07-02

This document resolves every unknown in the plan's Technical Context by reading
the current codebase directly. The headline finding is that the
propagation-and-stamping **mechanism already exists**; the feature's real work is
to **guarantee and regression-protect** the spec's joined-pair behavior with
tests. Decisions are recorded as Decision / Rationale / Alternatives.

## Current-state audit (what already exists)

Delivered by commit `81ad75b` ("fix(wave3): propagate correlation IDs and bound
session-count fan-out"):

| Concern | Location | Behavior today |
|---|---|---|
| Resolve inbound correlation id | `pkg/httpmw/correlation.go` — `CorrelationID` | Reads `X-Correlation-Id`; falls back to `X-Request-Id`; else mints a UUID. Sanitizes via `SanitizeOperatorValue`. Stores in ctx via `operator.WithCorrelationID`; echoes `X-Correlation-Id` on the response. |
| Sanitize header value | `pkg/httpmw/operator.go` — `SanitizeOperatorValue` | Trims; rejects `> 128` bytes and non-printable ASCII; whitespace-only ⇒ `""` (absent). |
| Carry id request-scoped | `pkg/operator/identity.go` — `WithCorrelationID` / `CorrelationIDFromContext` | Context key get/set; returns `""` when unset. |
| Stamp emitted audit events | `internal/session/service/audit_emitter.go` — `Emit` | Sets `event.CorrelationID = operator.CorrelationIDFromContext(ctx)` for **every** event it writes. |
| Wire middleware into router | `internal/session/transport/http/routes.go` | `r.Use(RequestID)` then `r.Use(httpmw.CorrelationID)` before handlers. |
| BFF forwards the shared id | `internal/dashboard/sessions/clients.go` — `sessionRevokerClient.Revoke` | Sets `X-Request-Id: <correlationID>` on the outbound `DELETE /v1/sessions/{id}`. |
| BFF mints/records Event A | `internal/dashboard/sessions/service.go` — `Revoke` / `resolveCorrelationID` | Uses inbound request id or mints one; emits the operator-intent event (Event A) with it. |

Net effect: a dashboard-driven revoke *already* results in Event B (session-manager)
carrying the same correlation id as Event A (dashboard-api). What is **not**
guaranteed is that this stays true — the end-to-end test tolerates the old
behavior (see R3).

## R1 — Propagation surface and header precedence

- **Decision**: Adopt the inbound correlation id from the existing shared
  `httpmw.CorrelationID` resolution order: prefer `X-Correlation-Id`, fall back to
  `X-Request-Id`, else mint a fresh UUID. For the dashboard revoke path the BFF
  sends only `X-Request-Id`, so session-manager adopts that value (matches FR-001,
  which names `X-Request-Id` as the propagation surface).
- **Rationale**: The middleware is already mounted on the session-manager router
  and is the single, shared, tested resolution point across services. `X-Request-Id`
  is what the BFF revoke client actually forwards. Preferring `X-Correlation-Id`
  first is forward-compatible with the Users-tab convention without breaking the
  Sessions-tab `X-Request-Id` surface.
- **Alternatives considered**: (a) A revoke-specific header read in the handler —
  rejected: duplicates middleware, splits the resolution rule, violates Principle III.
  (b) Read `X-Request-Id` only — rejected: needlessly severs the newer
  `X-Correlation-Id` convention already supported by the shared middleware.

## R2 — Where the id is stamped onto Event B

- **Decision**: Keep stamping in `auditEmitter.Emit`, sourced from
  `operator.CorrelationIDFromContext(ctx)`. No per-call plumbing of the id through
  the domain/service signatures.
- **Rationale**: Context-based stamping already covers `Revoke`,
  `RevokeByClient`, `Create`, `Refresh`, and sweep emissions uniformly because
  they all call `s.audit.Emit(ctx, …)` with the request context. This is the
  simplest production-grade design (Principle II) and automatically satisfies P3
  (R6) with no extra code.
- **Alternatives considered**: Threading a `correlationID string` argument into
  `SessionService.Revoke` and the emitter — rejected: adds parameters to domain
  interfaces for a purely observability value already available in context; more
  surface area, no benefit.

## R3 — Actual delta this feature must deliver

- **Decision**: The deliverable is **test coverage that guarantees** the spec
  behavior, not new plumbing. Specifically:
  1. **US1/P1 (join guarantee).** Tighten
     `tests/system/us2_bff_session_revoke_test.go` so the Event-B correlation
     check is **unconditional** — assert `eventB.CorrelationID == requestID` and
     `eventA.CorrelationID == eventB.CorrelationID` for the same session target
     (removes the current `if eventB.CorrelationID != ""` tolerance). Add a
     session-manager-local assertion (unit and/or `//go:build system`) that a
     single-session `DELETE /v1/sessions/{id}` carrying `X-Request-Id` emits a
     `session.revoke` Event B stamped with that exact value.
  2. **US2/P2 (no regression).** Assert that a single-session revoke with **no**
     `X-Request-Id` still succeeds and emits Event B with a **self-generated,
     non-empty** correlation id (unrelated to any caller value); and that an
     empty/blank value is treated as absent (fallback path).
  3. **US3/P3 (consistency, SHOULD).** Assert that another operator-attributable
     mutation (e.g. revoke-by-client) emitted under a propagated id also carries
     it — verifying the shared context path, no new code.
- **Rationale**: Constitution Principle I forbids shipping a spec-critical
  guarantee without a test that would catch its regression. The mechanism passing
  today does not protect it tomorrow; the tightened assertion is the concrete
  fails-first anchor for the guarantee.
- **Alternatives considered**: Declaring the feature "already done, no changes" —
  rejected: leaves SC-001/SC-003/FR-008 unenforced and the join behavior
  regressible; the existing test explicitly documents the guarantee as optional.

## R4 — Fallback for absent / empty / invalid inbound values (FR-004)

- **Decision**: Reuse the existing fallback: `SanitizeOperatorValue` returns `""`
  for empty, whitespace-only, oversized (`> 128` bytes), or non-printable values;
  when both headers resolve to `""`, `CorrelationID` mints a fresh UUID. Event B
  is then stamped with that self-generated id — identical to pre-feature behavior
  for direct callers.
- **Rationale**: Directly satisfies FR-004 and the "empty/whitespace treated as
  absent" and "malformed/oversized → self-generated fallback, never fail the
  revoke" edge cases, using logic already covered by
  `pkg/httpmw/correlation_test.go`.
- **Alternatives considered**: Propagating an invalid value verbatim — rejected:
  breaks the sanitization/security guarantee and could forge logs. Failing the
  revoke on a bad id — rejected: violates FR-006 (observability-only).

## R5 — Edge-case mapping (spec §Edge Cases)

- **Decision / mapping** (all satisfied by existing behavior):
  - **Empty/whitespace value** → `SanitizeOperatorValue` ⇒ absent ⇒ UUID fallback.
  - **Malformed/oversized value** → sanitized out (`> 128`B / non-printable) ⇒
    absent ⇒ UUID fallback; `RequestID` middleware independently regenerates an
    invalid `X-Request-Id` before `CorrelationID` runs, so an oversized inbound id
    still yields a stamped (regenerated) value rather than a failure.
  - **Duplicate/multiple header values** → `http.Header.Get` returns the first
    value deterministically ⇒ unambiguous stamped id.
  - **Idempotent revoke (already revoked)** → `SessionServiceImpl.Revoke` still
    emits a `session.revoke` event on the already-revoked path (with
    `metadata.idempotent=true`), so it is still stamped from context.
  - **Unknown session id** → returns `ErrNotFound` (HTTP 404) and emits **no**
    `session.revoke` event, so nothing is stamped — matches "follow existing
    emission rules".
  - **Audit stamping/emission failure** → `Emit` logs (`session.audit.emit_failed`)
    + increments `session_audit_emit_total{status=failure}` and returns nothing to
    the caller; the revoke outcome is unaffected (FR-006).
- **Rationale**: Confirms every enumerated edge case already resolves correctly;
  tests should assert the non-obvious ones (idempotent stamped, unknown-id not
  stamped, absent ⇒ self-generated).
- **Alternatives considered**: None needed — no behavior gap found.

## R6 — P3 scope: other operator-attributable mutations (FR-007, SHOULD)

- **Decision**: No additional production work. Because every session-manager
  mutation emitter (`Create`, `Refresh`, `Revoke`, `RevokeByClient`, sweep)
  emits via `s.audit.Emit(ctx, …)` and `Emit` stamps from context, they already
  adopt a propagated correlation id when present and fall back otherwise. P3 is
  covered by a verification test only.
- **Rationale**: Satisfies the "ideally/optional" FR-007 for free via the shared
  context path; adding per-operation handling would be speculative (Principle IV).
- **Alternatives considered**: Explicit per-endpoint stamping — rejected as
  redundant and speculative.

## R7 — No audit-schema / struct change (FR-005)

- **Decision**: Do not add any field. `audit.Event` already carries
  `CorrelationID`; Event B's shape and all other fields are unchanged — only the
  *source* of the correlation id (context vs. self-generated) is affected, and
  that source logic already exists.
- **Rationale**: FR-005 and the spec's scope boundary forbid a schema change; the
  existing struct already models the needed field. Hence `data-model.md` is
  intentionally omitted (no new persisted entity, no new struct field).
- **Alternatives considered**: A new metadata key mirroring the correlation id —
  rejected: duplicative and a de-facto schema change.

## R8 — Middleware ordering and bound consistency

- **Decision**: Keep the existing order `RequestID` → `httpmw.CorrelationID` in
  the session-manager router.
- **Rationale**: `RequestID` normalizes/validates `X-Request-Id` (regenerating
  when absent/invalid, same 128-byte printable-ASCII bound as
  `SanitizeOperatorValue`), so `CorrelationID`'s `X-Request-Id` fallback always
  sees a valid value. The two 128-byte caps are consistent, avoiding a
  valid-here/invalid-there mismatch.
- **Alternatives considered**: Reordering or merging the two middlewares —
  rejected: out of scope, risks the request-id response-header contract, and no
  defect motivates it.

## Testing strategy summary

- **Unit** (`internal/session/service/audit_emitter_test.go`): stamped-from-context
  and empty-when-absent cases already exist; extend with a `session.revoke`-action
  variant if needed to make the revoke intent explicit.
- **Unit/middleware** (`pkg/httpmw/correlation_test.go`): existing cases cover
  propagate/fallback/regenerate; add empty/blank-⇒-fallback if not already implied.
- **System** (`//go:build system`, Testcontainers): US1 joined-pair (tighten
  `us2_bff_session_revoke_test.go` + single-session stamp in
  `us1_session_revoke_by_id_test.go`), US2 no-regression + absent id, US3
  revoke-by-client consistency.
- **Gates**: `make fmt`, `make lint`, `make test`, `make test-system`,
  `make vulncheck` (constitution Delivery Workflow).

## Outcome

All Technical Context unknowns are resolved; no `NEEDS CLARIFICATION` remains.
No new dependency, interface, schema, or production component is required. Proceed
to Phase 1 (contracts + quickstart; `data-model.md` deliberately omitted per R7).
