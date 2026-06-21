# Feature Specification: Filterable Session List

**Feature Branch**: `014-sessions-list-endpoint`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #23 — `[session-manager] GET /v1/sessions — filterable session list, cursor pagination` (Parent epic #16, PRD ref FR-121, chunk 7.1)

## Clarifications

### Session 2026-06-21 (analyze/review remediation)

These decisions were recorded while resolving `/speckit-analyze` findings. They
refine *how* existing requirements are realized without changing their intent:

- **`time_range` realization**: The required time-range filter (FR-002) and its
  7-day cap (FR-003) are realized at the wire/contract level as two RFC 3339
  query parameters, `start` and `end`. There is no separate `time_range`
  parameter; the 7-day maximum applies to the `end - start` window. See
  `contracts/session-list-api.md` and `plan.md`.
- **SC-005 verification**: The bounded per-page work guarantee (SC-005) is now
  explicitly test-covered, not only design-justified — the repository keyset
  test asserts a returned page never exceeds `limit` (at most `limit + 1` rows
  fetched, independent of total dataset size), with an optional `EXPLAIN`
  index-usage check.
- **Traceability deliverable**: The Phase 6 cross-reference task produces a
  concrete artifact — a checked FR-001…FR-011 / SC-001…SC-005 traceability list
  appended to `quickstart.md`.
- **TDD red window**: Extending the `SessionRepository` / `SessionService`
  interfaces (Foundational) intentionally accepts a transient compile-red window
  until the real implementations land in US1; adding minimal `List` stubs in
  Foundational to keep the build green is an accepted alternative.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Enumerate sessions for the operator dashboard (Priority: P1)

An operator opens the Sessions area of the Operator Dashboard to see active and recent sessions across the platform. The session-manager service must return sessions as a paginated list so the dashboard can review them without loading every session at once.

**Why this priority**: There is currently no way to enumerate sessions — only create, validate, refresh, fetch-by-id, and revoke-by-client exist. This is described as the platform's biggest observability gap, so listing is the foundational capability the Sessions experience depends on.

**Independent Test**: Seed several sessions within a recent time window, request the list constrained to that window, and confirm a bounded page of sessions plus a next cursor is returned. Delivers immediate value: the dashboard can list sessions.

**Acceptance Scenarios**:

1. **Given** more sessions exist in the window than one page holds, **When** the operator requests the list with a valid time range, **Then** the first page is returned in a stable order with a cursor that fetches the remaining sessions with no gaps or duplicates.
2. **Given** a returned next cursor, **When** the operator requests the next page using that cursor, **Then** the following sessions are returned and the cursor is empty once the final page is reached.
3. **Given** no time range is supplied, **When** the operator requests the list, **Then** the request is rejected because a time range is required.

---

### User Story 2 - Group sessions by client (Priority: P1)

An operator wants sessions grouped by the client that owns them, with the most recent sessions surfaced first within each client, so the Sessions tab can present a client-grouped view.

**Why this priority**: The grouped-by-client view is a core Sessions tab requirement (FR-050/051); the default ordering must support it, so it is as critical as basic listing.

**Independent Test**: Seed sessions for multiple clients with varying creation times, request the list, and confirm results are ordered by client and then by most-recent-first within each client.

**Acceptance Scenarios**:

1. **Given** sessions belonging to multiple clients, **When** the operator requests the list with default ordering, **Then** sessions are ordered by client identifier ascending and, within each client, by creation time descending.
2. **Given** the client-grouped ordering, **When** the operator pages through results, **Then** the grouping and within-group ordering remain consistent across page boundaries.

---

### User Story 3 - Filter sessions by client and status (Priority: P2)

An operator wants to narrow the list to a specific client and/or to particular session states (active, expired, revoked) to support the Active-only and Recent-24h toggles.

**Why this priority**: Client and status filtering power the Sessions tab toggles (FR-052); valuable triage tools that build on listing.

**Independent Test**: Seed sessions across clients and statuses, apply a client filter and one or more status filters, and confirm only matching sessions are returned.

**Acceptance Scenarios**:

1. **Given** sessions for several clients, **When** the operator filters by one client, **Then** only that client's sessions are returned.
2. **Given** sessions in different states, **When** the operator filters by one or more statuses, **Then** only sessions in any of those states are returned.
3. **Given** combined client, status, and time-range filters, **When** the operator requests the list, **Then** all constraints are applied together.

---

### Edge Cases

- What happens when the requested time range exceeds the maximum allowed window? The request is rejected with a clear client error.
- What happens when the time range is absent? The request is rejected because the time range is required.
- What happens when no sessions match the filters? An empty list with an empty cursor and success status is returned.
- How does the system handle an invalid or stale cursor? The request is rejected with a clear client error.
- How is ordering kept stable when sessions for the same client share a creation timestamp? A deterministic tiebreaker ensures consistent paging.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST expose a read endpoint that returns the list of sessions.
- **FR-002**: The system MUST require a time-range filter on every request and MUST reject requests that omit it.
- **FR-003**: The system MUST enforce a maximum time-range window of 7 days and reject requests exceeding it.
- **FR-004**: The system MUST support filtering by a single client identifier.
- **FR-005**: The system MUST support filtering by session status, accepting multiple values (`active`, `expired`, `revoked`) and returning sessions matching any selected value.
- **FR-006**: The system MUST support cursor-based pagination, returning a next-page cursor that is empty when no further results exist.
- **FR-007**: The system MUST order results by default by client identifier ascending and then creation time descending, so the dashboard can present a client-grouped view with newest sessions first per client.
- **FR-008**: The system MUST keep ordering stable and deterministic across pages so cursor pagination yields no gaps or duplicates.
- **FR-009**: When filters exclude all sessions, the system MUST return an empty list and success status rather than an error.
- **FR-010**: The endpoint MUST reuse the service's standard request handling (request identification, request logging, panic recovery, and telemetry) consistent with other session-manager routes.
- **FR-011**: The system MUST reject malformed pagination input (e.g., an unparseable cursor) with a clear client error.

### Key Entities *(include if feature involves data)*

- **Session**: A client's authenticated session, with at least a unique identifier, the owning client identifier, a status (`active`, `expired`, `revoked`), and a creation time.
- **Session Page**: A bounded slice of sessions plus the cursor needed to retrieve the next slice.
- **Time Range**: A required start/end window bounding the query, limited to at most 7 days.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can retrieve all sessions within a valid window by following the returned cursor across pages, with every session appearing exactly once.
- **SC-002**: Default ordering reliably groups sessions by client and presents newest-first within each client, verified across page boundaries.
- **SC-003**: Requests without a time range, or with a window longer than 7 days, are rejected with a clear error and never return data.
- **SC-004**: Filtering by client and/or status returns only matching sessions across all tested combinations.
- **SC-005**: Listing sessions within a window requires only bounded memory and per-request work proportional to page size, independent of total session count.

## Assumptions

- The Operator Dashboard (and its backend-for-frontend) is the primary consumer; "operator" denotes a human operator acting through that dashboard.
- The set of valid statuses is exactly `active`, `expired`, and `revoked`.
- A time range is mandatory specifically to bound query cost and enforce the 7-day retention/observability window.
- The default page size and any maximum follow existing session-manager conventions where not otherwise specified.
- Authentication/authorization follows the same model already applied to other session-manager read routes; no new authorization model is introduced.
- This feature adds a route to the existing `session-manager` service and does not introduce a new service or datastore.
