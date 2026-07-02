# Feature Specification: Real Per-Session Rotation Timestamp (`rotatedAt`)

**Feature Branch**: `032-session-rotated-at`

**Created**: 2026-07-02

**Status**: Draft

**Input**: GitHub issue #43 — `session-manager: expose per-session rotatedAt; BFF to replace lastActivityAt proxy` (Downstream follow-up from Wave 2 of the Operator Dashboard epic #16; sessions feature issue #28 / branch `024-bff-sessions`; tracked as Category C2 — session-manager-owned plus a small BFF follow-up)

## Overview

The Operator Dashboard's grouped-sessions view reports a "latest rotation time"
per client group. Today that value is a **proxy**: it is computed as the latest
*activity* time across the client's sessions, because the session management
service exposes no dedicated per-session rotation timestamp. This is the
placeholder recorded as **Assumption A1 / SC-001** of `024-bff-sessions`: the
dashboard's rotation column reflects last activity, not real rotation events.

This feature replaces that proxy with real data, end to end, in two sequenced
parts within a single spec:

- **(a) session management service** — persist and expose a real per-session
  rotation timestamp (`rotatedAt`) that reflects when that session was last
  rotated. Rotation here is the ephemeral session rotation flow described in the
  README: the atomic swap of an old session for a new one at the TTL-refresh
  threshold. The timestamp is surfaced on the session list read (`GET
  /v1/sessions`) and, for consistency, on single-session retrieval (`GET
  /v1/sessions/{sessionId}`).
- **(b) dashboard BFF** — once (a) ships, switch the grouped-sessions read (`GET
  /api/sessions`) so each client group's latest rotation time is computed from
  the real per-session `rotatedAt` (`latestRotationAt = max(rotatedAt)`) instead
  of the `max(lastActivityAt)` proxy, with **no change to the response shape**.

The result: the dashboard's per-client rotation column reflects actual session
rotation, and the proxy caveat in `024-bff-sessions` (Assumption A1 / SC-001) no
longer applies.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Session service exposes real per-session rotation time (Priority: P1)

The session management service records, per session, when that session was last
rotated, and surfaces it as a dedicated `rotatedAt` timestamp on the session
list read (and single-session retrieval). Any consumer of the session list can
now distinguish a real rotation event from last activity.

**Why this priority**: This is the foundational half of the feature — the real
rotation timestamp must exist and be readable downstream before any consumer
(including the dashboard BFF) can stop relying on the activity proxy. It
delivers standalone value: the session service now exposes real rotation data
for any caller.

**Independent Test**: Drive a session through a rotation (the atomic swap of an
old session for a new one), then read the session list and confirm the affected
session carries a `rotatedAt` timestamp that reflects the rotation event and is
distinct from its last-activity timestamp. Confirm single-session retrieval
returns the same value.

**Acceptance Scenarios**:

1. **Given** a session that has undergone a rotation, **When** the session list
   read is called, **Then** that session's response includes a `rotatedAt`
   timestamp reflecting the most recent rotation.
2. **Given** a session that has never been rotated, **When** the session list
   read is called, **Then** that session's `rotatedAt` is empty/absent rather
   than populated with an activity time.
3. **Given** a session that has undergone a rotation, **When** single-session
   retrieval is called for it, **Then** the same `rotatedAt` value is returned,
   consistent with the list read.
4. **Given** existing consumers that do not read `rotatedAt`, **When** the
   session list read is called, **Then** all previously returned fields are
   unchanged and the addition of `rotatedAt` is purely additive.

---

### User Story 2 - Operator sees accurate latest-rotation time per client (Priority: P1)

An operator viewing the dashboard's grouped-sessions view sees, per client
group, a latest rotation time that reflects real session rotation events across
that client's sessions — not a stand-in based on last activity.

**Why this priority**: This is the operator-facing outcome the issue exists to
deliver. It closes the proxy caveat so the dashboard's rotation column is
trustworthy for incident triage and session-lifecycle observability.

**Independent Test**: Given a set of a client's sessions with known per-session
`rotatedAt` values, request the grouped-sessions view and confirm the group's
`latestRotationAt` equals the maximum of those real rotation timestamps (and no
longer equals the maximum activity time when the two differ).

**Acceptance Scenarios**:

1. **Given** a client whose sessions have differing real rotation timestamps,
   **When** the grouped-sessions read is called, **Then** the group's
   `latestRotationAt` equals the maximum per-session `rotatedAt` across that
   client's sessions.
2. **Given** a client whose latest activity time differs from its latest real
   rotation time, **When** the grouped-sessions read is called, **Then** the
   group's `latestRotationAt` reflects the real rotation time, not the activity
   proxy.
3. **Given** the grouped-sessions response, **When** it is compared to the
   pre-feature response structure, **Then** the response shape is identical —
   the same fields in the same structure, with `latestRotationAt` now sourced
   from real rotation data.

---

### User Story 3 - Graceful handling when sessions have never rotated (Priority: P2)

When a client's sessions have never undergone a rotation, the dashboard reports
an empty latest-rotation time for that group rather than silently falling back
to the activity proxy — so operators are never shown activity time mislabeled as
rotation time.

**Why this priority**: Guarantees the proxy is genuinely removed (not merely
hidden) and protects the meaning of the rotation column in the common
early-lifecycle case. It hardens the feature but is not the primary
value-delivering path, so it follows the two P1 stories.

**Independent Test**: Provide a client whose sessions all lack a rotation
timestamp, request the grouped-sessions view, and confirm the group's
`latestRotationAt` is empty/absent (not the maximum activity time), while the
response shape remains unchanged.

**Acceptance Scenarios**:

1. **Given** a client whose sessions have never been rotated, **When** the
   grouped-sessions read is called, **Then** the group's `latestRotationAt` is
   empty/absent and is **not** substituted with the activity proxy.
2. **Given** a client whose sessions have a mix of rotated and never-rotated
   sessions, **When** the grouped-sessions read is called, **Then**
   `latestRotationAt` is the maximum over the sessions that have a real rotation
   timestamp, ignoring the empty ones.
3. **Given** a group with an empty `latestRotationAt`, **When** the response is
   inspected, **Then** the field is still present in the response shape (its
   value is empty), preserving backward compatibility.

---

### Edge Cases

- **Never-rotated session**: `rotatedAt` is empty/absent, clearly distinct from
  the session's creation or last-activity timestamps; it is never populated with
  an activity value as a stand-in.
- **Newly created session**: before any rotation has occurred, `rotatedAt` is
  empty.
- **Rotation time vs last-activity time differ**: the two are independent; the
  grouped aggregation uses rotation only, so `latestRotationAt` may differ from
  the (still reported) latest activity time.
- **Mixed group (some rotated, some not)**: `latestRotationAt` is the maximum
  over the sessions that carry a real rotation timestamp; empty ones are
  ignored.
- **Whole group never rotated**: `latestRotationAt` is empty rather than the
  activity proxy; the field remains present to preserve the response shape.
- **Existing non-dashboard consumers of the session list**: unaffected, because
  `rotatedAt` is an additive field and all prior fields are unchanged.
- **Rotation that fails / does not complete**: only a completed rotation updates
  the timestamp; a failed rotation attempt does not stamp a rotation time.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The session management service MUST record, per session, a
  rotation timestamp (`rotatedAt`) that reflects when that session was last
  rotated as part of the ephemeral session rotation flow (the atomic swap of an
  old session for a new one).
- **FR-002**: The rotation timestamp MUST be updated whenever a rotation
  affecting that session completes, so it always reflects the most recent
  rotation.
- **FR-003**: The session list read (`GET /v1/sessions`) MUST include the
  per-session `rotatedAt` timestamp for each session it returns.
- **FR-004**: Single-session retrieval (`GET /v1/sessions/{sessionId}`) MUST
  include the same `rotatedAt` timestamp, consistent with the list read.
- **FR-005**: When a session has never undergone a rotation, its `rotatedAt`
  MUST be represented as empty/absent — distinguishable from an actual rotation
  time and never substituted with an activity, creation, or expiry time.
- **FR-006**: Adding `rotatedAt` MUST be additive: all existing fields and the
  overall shape of the session list and single-session responses MUST remain
  unchanged apart from the new field.
- **FR-007**: The dashboard BFF grouped-sessions read (`GET /api/sessions`) MUST
  compute each client group's latest rotation time (`latestRotationAt`) as the
  maximum of the per-session `rotatedAt` values across that client's sessions,
  replacing the previous `max(lastActivityAt)` proxy.
- **FR-008**: The BFF MUST NOT change the shape of the grouped-sessions
  response; `latestRotationAt` MUST remain present with the same name and
  position, differing only in that it is now sourced from real rotation data.
- **FR-009**: When none of a client's sessions carry a rotation timestamp, the
  BFF MUST report that group's `latestRotationAt` as empty/absent and MUST NOT
  fall back to the activity proxy, while keeping the field present in the
  response shape.
- **FR-010**: When a client's sessions carry a mix of populated and empty
  rotation timestamps, `latestRotationAt` MUST be the maximum over the populated
  values only, ignoring the empty ones.
- **FR-011**: The per-session rotation-timestamp semantics MUST be such that the
  maximum `rotatedAt` across a client's sessions correctly reflects that
  client's most recent rotation event.
- **FR-012**: The behavior MUST be verifiable end-to-end: a rotation recorded by
  the session management service MUST surface through the session list read and
  propagate into the dashboard grouped view's `latestRotationAt`.
- **FR-013**: On completion of this feature, the activity-time proxy for the
  latest rotation time MUST no longer be used, and the Assumption A1 / SC-001
  proxy caveat of `024-bff-sessions` MUST no longer apply.

### Key Entities *(include if feature involves data)*

- **Session**: A client's authenticated session as owned by the session
  management service, with at least a unique identifier, owning client, status,
  creation time, expiry time, and last-activity time. This feature adds a
  per-session rotation timestamp (`rotatedAt`) that is empty until the session
  has been part of a rotation.
- **Rotation Event**: The ephemeral session rotation — the atomic swap of an old
  session for a new one at the TTL-refresh threshold. Its completion is what the
  rotation timestamp records.
- **Client Session Group**: The dashboard's per-client aggregate of a client's
  sessions, including `latestRotationAt`. This feature changes only the source of
  `latestRotationAt` — from `max(lastActivityAt)` (proxy) to `max(rotatedAt)`
  (real) — not the group's shape.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: For 100% of sessions that have undergone a rotation, the
  `rotatedAt` exposed by the session management service reflects the actual most
  recent rotation event, not last activity.
- **SC-002**: For 100% of client groups in the dashboard grouped view,
  `latestRotationAt` equals the maximum real per-session `rotatedAt` across that
  client's sessions (ignoring sessions with no rotation timestamp).
- **SC-003**: The grouped-sessions response shape is unchanged by this feature —
  the same fields in the same structure — with `latestRotationAt` now sourced
  from real rotation data.
- **SC-004**: SC-001 of `024-bff-sessions` is satisfied against the real
  rotation field, with the Assumption A1 activity-proxy caveat no longer
  applying to `latestRotationAt`.
- **SC-005**: For 100% of client groups whose sessions have never been rotated,
  `latestRotationAt` is reported as empty/absent end-to-end, with zero
  activity-proxy substitution.
- **SC-006**: Rotation-timestamp propagation is covered by tests spanning from
  session-service persistence through the session list read to the dashboard
  grouped view (end-to-end).

## Terminology

- **session management service** = **session-manager**. This spec uses the
  descriptive phrase "session management service"; the plan, tasks, research,
  and contracts name the same component `session-manager`. The terms are
  interchangeable.
- **dashboard BFF** = **dashboard-api**. The backend-for-frontend that fans out
  to the session management service and performs per-client aggregation for the
  Operator Dashboard.

## Assumptions

- **Depends on epic #16 and issues #28 / #23**: The Operator Dashboard (epic
  #16), its BFF sessions endpoints (#28, branch `024-bff-sessions`), and the
  filterable session list read (#23, `GET /v1/sessions`) already exist. This
  feature enriches that existing surface with a real rotation timestamp and
  switches the BFF aggregation to use it.
- **Closes Assumption A1 / satisfies SC-001 of `024-bff-sessions` against a real
  field**: Per `specs/024-bff-sessions/spec.md` Assumption A1 and FR-002 /
  SC-001, `latestRotationAt` is currently the latest activity time as a proxy
  because the downstream session list exposes no dedicated rotation timestamp.
  This feature is that dedicated timestamp, so the BFF switches with no change to
  FR-002 or the response shape.
- **Ephemeral session rotation flow**: Rotation is the atomic swap of an old
  session for a new one at the ~80% TTL threshold, as depicted in the README's
  "Ephemeral Session Rotation" flow; the rotation timestamp marks the completion
  of that event.
- **Internal sequencing (single spec)**: (a) the session management service
  schema + API change lands first; (b) the BFF aggregation switch lands second.
  Both are in scope of this one spec.
- **Stamping semantics resolved in planning**: The precise mechanics of which
  session record carries the rotation timestamp and exactly when it is written
  are an implementation detail resolved during planning. The observable contract
  is fixed here: `rotatedAt` reflects real rotation, is empty until a rotation
  occurs, and `max(rotatedAt)` per client reflects that client's most recent
  rotation.
- **BFF stores no data**: The dashboard BFF remains a thin fan-out and stores no
  data; the rotation timestamp is owned and persisted by the session management
  service. The BFF only reads and aggregates it.
- **No new authorization model**: This feature reuses the existing session
  management service and BFF request-handling, authentication, and pagination
  conventions; it introduces no new authorization model and no new service or
  datastore.
- **API field/endpoint names are the external contract**: `rotatedAt`,
  `latestRotationAt`, `GET /v1/sessions`, `GET /v1/sessions/{sessionId}`, and
  `GET /api/sessions` are the established external API contract of the platform
  (consistent with `014-sessions-list-endpoint` and `024-bff-sessions`), used
  here to keep requirements testable and unambiguous rather than to prescribe
  implementation internals.

## Dependencies

- **Epic**: #16 (Operator Dashboard).
- **Upstream features**: #28 (BFF sessions endpoints, branch `024-bff-sessions`)
  — provides the grouped-sessions read and the current activity proxy; #23
  (`GET /v1/sessions` filterable list, branch `014-sessions-list-endpoint`) —
  provides the session list read that surfaces `rotatedAt`.
- **Reference spec**: `specs/024-bff-sessions` — Assumption A1, `spec.md` FR-002
  / SC-001, and `contracts/bff-sessions-api.md` (`latestRotationAt` field).
