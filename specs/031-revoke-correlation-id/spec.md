# Feature Specification: Stamp session-revoke audit event with the operator's correlation id

**Feature Branch**: `031-revoke-correlation-id`

**Created**: 2026-07-02

**Status**: Draft

**Input**: GitHub issue #42 — `session-manager: stamp session.revoke (Event B) with BFF correlation id (X-Request-Id)` (Downstream follow-up from Wave 2 of the Operator Dashboard epic #16; sessions feature issue #28 / branch `024-bff-sessions`; tracked as Category C1 — session-manager-owned)

## Overview

When an operator revokes a session from the operator dashboard, two audit
records are produced for the same real-world action:

- **Event A** — the dashboard's operator-intent record (verb `session.revoke`,
  the session as target), which already carries a correlation id and forwards
  that same id downstream.
- **Event B** — the session management service's own revoke record (same
  `session.revoke` verb), which today generates its *own* unrelated correlation
  id.

Because Event B does not adopt the propagated correlation id, the two records
cannot be joined into a single trail. This feature makes the session management
service **read the correlation id propagated by the dashboard and stamp Event B
with that same value**, so operators can trace one revoke action end-to-end
across both records in the Audit tab. When no correlation id is propagated (for
example, a direct non-dashboard caller), the service keeps its existing
behavior. This is a backend correctness fix only — no deployment, UI, or schema
scope.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Correlation-joined revoke trail (Priority: P1)

An operator revokes a single session from the dashboard. The dashboard records
its operator-intent event and propagates a correlation id on the downstream
revoke call. The session management service adopts that correlation id and
stamps its own revoke audit event with it, so both events share one join key.

**Why this priority**: This is the entire purpose of the feature and the only
part that unblocks the previously BFF-scoped guarantee (SC-002 of #28) into a
literally joinable pair of events. Without it, operators cannot follow a revoke
from operator intent through to the underlying service outcome.

**Independent Test**: Drive a dashboard revoke (operator dashboard revoke →
downstream single-session revoke) and confirm the dashboard's operator-intent
event and the service's revoke event carry the **same** correlation id and both
target the same session — delivering an end-to-end joinable trail on its own.

**Acceptance Scenarios**:

1. **Given** an active session and an operator initiating a revoke through the
   dashboard, **When** the downstream single-session revoke request carries the
   propagated correlation id, **Then** the service's revoke audit event is
   stamped with that exact correlation id.
2. **Given** a completed dashboard-driven revoke, **When** an operator searches
   the audit trail by that correlation id, **Then** both the operator-intent
   event and the service revoke event are returned as a matched pair for the
   same session.
3. **Given** a dashboard-driven revoke, **When** the two events are compared,
   **Then** their correlation id values are identical.

---

### User Story 2 - No regression for direct callers (Priority: P2)

A caller revokes a session directly, without going through the dashboard and
without supplying a correlation id. The service continues to behave exactly as
it does today, generating its own correlation id for the revoke audit event.

**Why this priority**: Guarantees the change is purely additive for the common
non-dashboard path and introduces no behavioral regression for existing
integrations. It protects the reliability of the feature but does not itself
deliver the new joinable-trail value.

**Independent Test**: Issue a single-session revoke with no correlation id
supplied and confirm the revoke still succeeds and its audit event carries a
self-generated correlation id, identical to pre-feature behavior.

**Acceptance Scenarios**:

1. **Given** a revoke request with no correlation id supplied, **When** the
   service processes the revoke, **Then** the revoke audit event carries a
   self-generated correlation id (unchanged from today's behavior).
2. **Given** a revoke request with an empty or blank correlation value, **When**
   the service processes the revoke, **Then** it is treated as absent and the
   self-generated fallback is used.
3. **Given** the feature is deployed, **When** the full existing revoke audit
   behavior is exercised for non-dashboard callers, **Then** no field other than
   the correlation id sourcing changes.

---

### User Story 3 - Consistent correlation across operator-attributable mutations (Priority: P3)

For consistency, other mutating operations that produce operator-attributable
audit events also adopt a propagated correlation id when one is present, so any
operator-driven mutation can be traced across services by a shared id.

**Why this priority**: A consistency and future-proofing improvement called out
as optional ("ideally") in the issue. It is valuable but not required to close
the specific revoke-pairing gap, so it ships after the P1/P2 correctness work.

**Independent Test**: Exercise another operator-attributable mutating operation
with a propagated correlation id and confirm its audit event carries that id;
exercise it without one and confirm unchanged behavior.

**Acceptance Scenarios**:

1. **Given** an operator-attributable mutating operation invoked with a
   propagated correlation id, **When** the service records its audit event,
   **Then** that event is stamped with the propagated correlation id.
2. **Given** the same operation invoked without a propagated correlation id,
   **When** the service records its audit event, **Then** existing behavior is
   preserved.

---

### Edge Cases

- **Empty or whitespace-only correlation value**: treated as absent; the
  existing self-generated fallback is used.
- **Malformed or oversized correlation value**: sanitized/validated using the
  same rules the platform already applies to inbound correlation values; if it
  cannot be accepted, fall back to a self-generated id rather than failing the
  revoke.
- **Duplicate/multiple correlation values on one request**: a single value is
  selected deterministically so the stamped id is unambiguous.
- **Idempotent revoke (session already revoked)**: whatever revoke audit event
  is emitted is still stamped with the propagated correlation id.
- **Unknown session id**: correlation stamping follows the existing emission
  rules for that case (if no audit event is emitted for an unknown target, none
  is stamped).
- **Audit stamping/emission failure**: never fails or alters the revoke
  operation itself (observability is best-effort).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The session management service MUST read the inbound correlation
  identifier propagated by the operator dashboard on the single-session revoke
  request. The propagation surface is the request-id correlation header the
  dashboard already forwards (`X-Request-Id`).
- **FR-002**: The service MUST stamp the resulting `session.revoke` audit event
  (Event B) with that inbound correlation identifier as its correlation id.
- **FR-003**: The stamped correlation id MUST equal the value the dashboard set
  on its operator-intent event (Event A), so the two events can be joined by a
  single shared correlation id.
- **FR-004**: When no inbound correlation identifier is present (absent, empty,
  or invalid), the service MUST fall back to its existing behavior (a
  self-generated correlation id) with no observable change for non-dashboard
  callers.
- **FR-005**: The revoke audit event's existing shape and all other fields MUST
  remain unchanged; only the sourcing of the correlation id changes (no audit
  schema change).
- **FR-006**: Correlation stamping MUST be observability-only: it MUST NOT
  change whether or how a session is revoked, and MUST NOT cause the revoke
  request to fail if stamping or emission encounters a problem.
- **FR-007**: The service SHOULD apply the same inbound-correlation adoption to
  other mutating operations that emit operator-attributable audit events, for
  cross-service traceability consistency. *(Priority P3; optional per the
  issue.)*
- **FR-008**: The behavior MUST be verifiable end-to-end: a dashboard-driven
  revoke produces an operator-intent event and a service revoke event that share
  the same correlation id and target the same session.

### Key Entities *(include if feature involves data)*

- **Correlation Identifier**: The shared join key that links an operator's
  intent record to the underlying service's outcome record for the same action.
  Sourced from the inbound request when propagated, otherwise self-generated.
- **Session Revoke Audit Event (Event B)**: The record the session management
  service emits when a session is revoked. This feature changes only where its
  correlation id comes from.
- **Operator-Intent Audit Event (Event A)**: The dashboard-side record of the
  operator's revoke request (delivered by #28). Event B pairs with it by the
  shared correlation id.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: For 100% of dashboard-driven single-session revocations, the
  service's revoke audit event and the dashboard's operator-intent event carry
  the same correlation id and target the same session — making SC-002 of #28
  verifiable as a literally joined pair rather than only a BFF-side guarantee.
- **SC-002**: For 100% of revocations with no propagated correlation id, the
  revoke audit event's correlation behavior is identical to pre-feature
  behavior (self-generated id) — zero regressions for direct callers.
- **SC-003**: An operator can retrieve both paired records (operator intent and
  underlying revoke) for any dashboard-driven revoke using one shared
  correlation id.
- **SC-004**: The revoke operation's success/failure outcome is unchanged by
  this feature — zero behavioral regressions to session revocation.

## Assumptions

- **Depends on epic #16 and issue #28**: The operator dashboard (epic #16) and
  its BFF sessions endpoints (#28, branch `024-bff-sessions`) already mint or
  forward the correlation id, stamp the operator-intent event (Event A), and
  propagate the same id downstream. This feature enriches only the downstream
  emitter (Event B).
- **Closes Assumption A2 of `024-bff-sessions`**: Per
  `specs/024-bff-sessions/spec.md` Assumption A2 and
  `contracts/operator-intent-audit.md`, the two events share a correlation id
  *only once the downstream service stamps its correlation from the propagated
  request id*. This feature is that downstream enrichment, making the paired
  trail real.
- **Existing revoke audit event**: The single-session revoke endpoint (#24,
  closed) already emits a `session.revoke` audit event; this feature changes
  only how that event's correlation id is sourced, not its shape.
- **Propagation surface**: The dashboard forwards the correlation id as the
  request-id header (`X-Request-Id`); the service adopts that value as the
  correlation id for the revoke event.
- **Observability-only, best-effort**: Correlation stamping never alters revoke
  semantics and never fails the request, consistent with the platform's
  no-dropped-audit-outcome principle.
- **Scope boundary**: Backend correctness fix only. No deployment/Kustomize
  changes, no UI work, and no audit schema change. The Audit-tab join/drill-down
  experience is delivered by separate dashboard work.

## Dependencies

- **Epic**: #16 (Operator Dashboard).
- **Upstream feature**: #28 (BFF sessions endpoints) — provides Event A and
  correlation propagation; builds on closed issue #24 (single-session revoke).
- **Reference spec**: `specs/024-bff-sessions` — Assumption A2, FR-100–104 /
  SC-002, and `contracts/operator-intent-audit.md` (Event A / Event B table).
