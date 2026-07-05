# Feature Specification: Operator Dashboard BFF — Sessions Endpoints

**Feature Branch**: `024-bff-sessions`

**Created**: 2026-06-22

**Status**: Draft

**Input**: GitHub issue #28 — `[dashboard-api] BFF Sessions endpoints — /api/sessions/*` (Parent epic #16, chunk 7.3, PRD ref FR-050–057, FR-100–104; acceptance AC-09)

## Overview

This feature adds the Sessions slice of the Operator Dashboard's backend-for-frontend (BFF). It powers the dashboard's Sessions tab: a client-grouped view of active sessions and the ability to revoke an individual session.

The BFF is a thin fan-out over the session management service. Its distinctive responsibility here is aggregation: the session management service returns a flat list of sessions, and the BFF groups them by client into summary rows the dashboard can render directly. Revoking a session is operator-attributed and recorded as a paired audit trail.

This slice depends on the BFF meta/identity foundation (#30) for operator-identity extraction and downstream identity-threading.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See active sessions grouped by client (Priority: P1)

An operator opens the Sessions tab and sees active sessions organized by client, with one summary row per client rather than a long undifferentiated list. Each group row summarizes that client's sessions so the operator can scan activity at a glance.

**Why this priority**: The grouped overview is the core value of the Sessions tab — it turns a flat session list into an operator-readable, per-client picture. Nothing else on the tab is useful without it.

**Independent Test**: Request the grouped sessions for a set of clients with several sessions each and confirm the response returns one summary row per client with the expected aggregated values, plus a way to page through more groups.

**Acceptance Scenarios**:

1. **Given** multiple clients each with several sessions, **When** the grouped-sessions endpoint is called, **Then** the response returns one summary row per client, each with the client's name and identifier, its session count, the earliest created time, the latest expiry time, the latest activity time, and the latest rotation time.
2. **Given** more groups exist than fit in one page, **When** the endpoint is called, **Then** a cursor/continuation is returned so the next page of groups can be retrieved.
3. **Given** the grouped-sessions endpoint is a read, **When** it is called, **Then** no audit event is emitted.

---

### User Story 2 - Revoke a single session (Priority: P1)

An operator can revoke one specific session. The revocation is applied through the session management service, attributed to the operator, and recorded as a paired audit trail targeting that session.

**Why this priority**: Targeted revocation is the primary action of the Sessions tab and a key incident-response control; it must be reliably attributed and audited.

**Independent Test**: Revoke a single session and confirm it is revoked downstream and that a paired audit trail (operator-intent linked to the service event) is recorded with the session as the target.

**Acceptance Scenarios**:

1. **Given** an active session, **When** the revoke-session endpoint is called, **Then** the session is revoked via the session management service and a paired audit trail is recorded with a session-revoke verb and the session as the target.
2. **Given** a downstream failure during revocation, **When** the action is attempted, **Then** an operator-intent event is still recorded with a result reflecting the real outcome.
3. **Given** an operator performs the revocation, **When** the downstream call is made, **Then** the operator's identity is conveyed to the session management service.

---

### Edge Cases

- What happens when a client has exactly one session? It still appears as a one-session group with consistent aggregate values.
- How are the per-group timestamps computed when sessions have mixed states? The group reflects the earliest created, the latest expiry, the latest activity, and the latest rotation across that client's included sessions.
- What happens when revoking a session that is already revoked or expired? The action surfaces the real outcome from the session management service rather than fabricating success. *(Exact already-revoked behavior mirrors the downstream service and is finalized in planning.)*
- What happens when the grouped read returns no sessions? An empty result is returned (not an error).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The BFF MUST expose a grouped-sessions read that aggregates the session management service's flat session list into one summary row per client.
- **FR-002**: Each client group row MUST include the client's name and identifier, its session count, the earliest created time, the latest expiry time, the latest activity time, and the latest rotation time across that client's sessions. *(See assumption A1 — CLOSED by `032-session-rotated-at`: the latest rotation time is now sourced directly from the downstream session list's dedicated `rotatedAt` field, not the activity-time proxy this requirement originally shipped with; the field name/position and this requirement are unchanged.)*
- **FR-003**: The grouped-sessions read MUST support cursor/continuation paging so large numbers of groups can be retrieved incrementally.
- **FR-004**: The BFF MUST expose a revoke-single-session action that fans out to the session management service.
- **FR-005**: The revoke-single-session action MUST record a two-event audit trail: a BFF operator-intent event (session-revoke verb, session as target) linked by a shared correlation to the underlying service event.
- **FR-006**: The operator-intent event MUST be recorded even when the downstream revocation fails, with a result status reflecting the real outcome.
- **FR-007**: The revoke-single-session action MUST be attributed to the acting operator, and the operator's identity MUST be conveyed to the session management service on the downstream call.
- **FR-008**: The grouped-sessions read MUST NOT emit an audit event.

### Key Entities *(include if feature involves data)*

- **Session**: An active session as exposed by the session management service, with created, expiry, last-activity, and rotation timestamps and an owning client.
- **Client Session Group**: An aggregated summary for one client — client name and id, session count, and the earliest-created / latest-expiry / latest-activity / latest-rotation timestamps across its sessions.
- **Operator-Intent Audit Event**: The BFF-side record of the operator's revoke request, linked by correlation to the underlying service event, with the session as its target.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The grouped-sessions read returns exactly one summary row per client and the aggregate values (count and the four timestamps) match the underlying sessions for 100% of groups. *(Assumption A1 is CLOSED: the latest rotation time now matches directly against the downstream's dedicated `rotatedAt` field — `max(rotatedAt)`, empty when no session in the group has rotated — like the other three timestamps and the count, which match their underlying source fields directly.)*
- **SC-002**: 100% of single-session revocations record a BFF operator-intent event that carries the shared correlation id with the session as the target, and convey that same correlation id (and the operator's identity) to the session management service on the downstream call. *(See assumption A2: the underlying service event literally carries the same correlation id only once the session management service stamps its correlation from the propagated request id; until then, this criterion is scoped to the BFF-side guarantee — Event A's correlation plus correlation/identity propagation downstream — and the two events are paired by that shared id once the downstream emitter is enriched.)*
- **SC-003**: 100% of single-session revocations that fail downstream still record an operator-intent event with a result status reflecting the failure.
- **SC-004**: 100% of revocation downstream calls convey the acting operator's identity.
- **SC-005**: 0 audit events are emitted for the grouped-sessions read.

## Terminology

- **session management service** = **session-manager**. This spec uses the descriptive phrase "session management service"; the plan, tasks, research, and contracts name the same component `session-manager`. The terms are interchangeable.

## Assumptions

- This slice depends on the BFF meta/identity foundation (#30) for operator-identity extraction and downstream identity-threading.
- The BFF is a thin fan-out and stores no data; session state remains in the session management service.
- The downstream session list (Wave 1) and the per-session revoke endpoint (Wave 1) already exist; this slice fans out to them and adds grouping plus operator-intent auditing.
- Client-side grouping is performed by the BFF because the dashboard needs per-client summary rows that the flat session list does not provide.
- The two-event audit pattern (operator-intent linked by correlation to the service event) is the agreed approach for operator-attributable mutations.
- The drill-down from a session to the audit trail is a frontend concern handled in the dashboard UI work, not in this BFF slice; this slice only provides the session reads and revoke.
- **A1 (latest rotation time source) — CLOSED by `032-session-rotated-at`**: The latest rotation time (FR-002 / SC-001) was originally sourced as an activity-time proxy — the latest activity time across the client's sessions — because the downstream session list exposed no dedicated rotation timestamp. `032-session-rotated-at` added a dedicated per-session `rotatedAt` field to the downstream session list, and the BFF now computes `latestRotationAt = max(rotatedAt)` (empty when no session in the group has rotated) instead of the proxy, with no change to FR-002 or the response shape.
- **A2 (shared-correlation scope)**: The underlying session management service event carries the same correlation id as the BFF operator-intent event only once that service stamps its correlation from the propagated request id (it does not do so today). Until then, SC-002's enforceable scope is the BFF-side guarantee: the operator-intent event carries the shared correlation id and that same id (plus operator identity) is propagated downstream, so the two events pair by correlation once the downstream emitter is enriched. *(Downstream/foundation-owned enrichment.)*
