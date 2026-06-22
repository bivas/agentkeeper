# Feature Specification: Audit Event Query API

**Feature Branch**: `016-events-query-endpoint`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #25 — `[client-auditor] GET /v1/events — 11-filter audit query + after_id live-tail cursor` (Parent epic #16, PRD ref FR-123/FR-124, chunk 7.1, acceptance AC-11)

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Query audit events with filters (Priority: P1)

An operator opens the Audit area of the Operator Dashboard and needs to find specific audit events — for example all failed actions by a given actor in a time window. The client-auditor, which today only ingests events, must expose a read API that returns matching events filtered and paginated.

**Why this priority**: The auditor currently has no read API at all; the entire Audit tab depends on being able to query stored events. This is the foundational capability.

**Independent Test**: Ingest a set of events, query with a valid time range and one or more filters, and confirm only matching events are returned newest-first with a cursor for older results.

**Acceptance Scenarios**:

1. **Given** stored events, **When** the operator queries with a valid time range and no other filters, **Then** matching events are returned newest-first with a cursor that fetches older events with no gaps or duplicates.
2. **Given** events with varied attributes, **When** the operator applies any of the supported filters, **Then** only events matching all supplied filters are returned.
3. **Given** no time range is supplied, **When** the operator queries, **Then** the request is rejected because a time range is required.
4. **Given** a time range longer than the maximum window, **When** the operator queries, **Then** the request is rejected.

---

### User Story 2 - Live-tail newly arriving events (Priority: P1)

An operator wants the Audit tab to "live tail" — repeatedly fetching only events newer than the last one already shown, in chronological order, so new rows can be prepended as they arrive.

**Why this priority**: Live tail (FR-079–082) is a headline Audit tab capability and requires a dedicated forward cursor; it is as critical as the base query for the intended experience.

**Independent Test**: Query once to obtain the latest event marker, ingest new events, then request events after that marker and confirm only the newer events are returned in chronological ascending order.

**Acceptance Scenarios**:

1. **Given** a marker identifying the most recent event already seen, **When** the operator requests events after that marker, **Then** only strictly newer events are returned, ordered oldest-to-newest for correct prepend.
2. **Given** no new events since the marker, **When** the operator requests events after it, **Then** an empty result is returned without error.
3. **Given** repeated after-marker requests during steady ingestion, **When** the operator polls, **Then** each event is delivered exactly once across successive polls.

---

### User Story 3 - Filter precisely across all supported dimensions (Priority: P2)

An operator wants to combine the full set of audit filters (actor, action, target, result, correlation, and source dimensions) to pinpoint events for an investigation.

**Why this priority**: The complete filter set (FR-070) is what makes the Audit tab useful for real investigations; it extends the base query.

**Independent Test**: Ingest events spanning every filterable attribute, apply combinations of filters, and confirm results satisfy all constraints simultaneously.

**Acceptance Scenarios**:

1. **Given** events differing by actor type, actor id, actor name, action, target type, target id, target name, result status, correlation id, and source service, **When** the operator filters on any combination of these, **Then** only events matching all selected criteria within the time range are returned.
2. **Given** a correlation id filter, **When** the operator queries, **Then** all events sharing that correlation id within the window are returned to support grouping by correlation.

---

### Edge Cases

- What happens when the time range is absent or exceeds the maximum window? The request is rejected with a clear client error.
- What happens when filters match no events? An empty list with an empty cursor and success status is returned.
- What happens when a page size above the maximum is requested? It is capped at the maximum.
- How does the system handle an invalid or stale cursor (forward or backward)? The request is rejected with a clear client error.
- How is ordering kept stable when multiple events share a timestamp? A deterministic secondary key on event identifier ensures consistent ordering and paging.

## Clarifications

### Session 2026-06-21

Decisions recorded while applying `/speckit-analyze` + review findings for issue #25
(kept consistent across `spec.md`, `plan.md`, `tasks.md`, and `contracts/`):

- **FR-007 forward marker (F1)**: The "after marker" is the **opaque cursor returned by a
  prior response** (the `next_cursor` value); clients treat it as opaque and pass it back
  unchanged. FR-007 now states this explicitly, matching `contracts/http-api.md` (`after_id`
  is obtained from a prior response's `next_cursor`).
- **Auth assumption reconciliation (F2)**: The "follows the platform model" assumption is
  reconciled with `plan.md` §Security & Auth — the auditor is **service-mesh-deferred** (no
  app-level auth today), this feature introduces **no new auth code**, and the endpoint
  inherits any future auditor-route auth via the shared middleware chain (consistent with
  feature 001 Board Q-1). No new auth is introduced.
- **Task parallelism corrections (R1/R2/R4, `tasks.md` only)**: T005 and T006 lost their
  `[P]` markers because they edit the same file (`pkg/audit/query_test.go`) and must run
  sequentially; T030 was split into T030a (predicate completeness in `filescan.go`) and
  T030b (param mapping in `query_handler.go`), each file-scoped and parallelizable with each
  other; and the "US2 and US3 can proceed in parallel" note was reworded — the two stories
  are independent in behavior, but their edits to the shared files (`filescan.go`,
  `query_handler.go`) MUST be serialized. These are planning-doc clarifications and do not
  change any functional requirement.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST expose a read endpoint on the client-auditor that returns stored audit events.
- **FR-002**: The system MUST support all eleven filters: actor type, actor id, actor name, action, target type, target id, target name, result status, correlation id, source service, and time range.
- **FR-003**: The system MUST require a time-range filter on every request and reject requests that omit it.
- **FR-004**: The system MUST enforce a maximum time-range window of 7 days and reject requests exceeding it.
- **FR-005**: The system MUST return results by default newest-first, ordered by timestamp descending with event identifier descending as a deterministic tiebreaker.
- **FR-006**: The system MUST support backward (older-events) cursor pagination consistent with the newest-first default order, with the cursor empty when no further results exist.
- **FR-007**: The system MUST support a forward "after marker" mode that returns only events strictly newer than a supplied marker, ordered oldest-to-newest, to support live-tail prepend (per FR-124). The marker is the opaque cursor returned by a prior response (the `next_cursor` value); clients treat it as opaque and pass it back unchanged.
- **FR-008**: The system MUST accept a caller-specified page size, default to 50, and enforce a maximum of 500.
- **FR-009**: The system MUST return a response containing the page of events, a next cursor, and the elapsed query time.
- **FR-010**: The system MUST deliver each matching event exactly once across successive forward (live-tail) polls during steady ingestion.
- **FR-011**: When filters exclude all events, the system MUST return an empty list and success status rather than an error.
- **FR-012**: The query capability MUST be implemented as a file-scan over stored events in this version, behind a replaceable boundary so a future indexed/external backend can be substituted without changing the request/response contract (per FR-127).
- **FR-013**: Full-text search MUST NOT be included in this version (per FR-075).
- **FR-014**: The endpoint MUST reuse the service's standard request handling (request identification, request logging, panic recovery, and telemetry).
- **FR-015**: The auditor's read-API exclusion previously recorded in the client-auditor specification MUST be reconciled by adding a cross-reference note that this feature overturns it (per FR-128).

### Key Entities *(include if feature involves data)*

- **Audit Event**: A stored record with at least a timestamp, an identifier, an action, an actor (type/id/name), a target (type/id/name), a result status, a correlation id, and a source service.
- **Event Page**: A bounded slice of events plus a cursor for the next slice and the elapsed query time.
- **Time Range**: A required start/end window bounding the query, limited to at most 7 days.
- **Cursor / Marker**: An opaque position used for backward paging (older events) or forward live-tail (newer events).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can retrieve all events matching a query within a valid window by following the cursor, with every event appearing exactly once.
- **SC-002**: Each of the eleven filters, individually and in combination, returns exactly the matching events and excludes non-matching ones.
- **SC-003**: Live-tail polling returns only strictly newer events in chronological order and never duplicates or skips an event during steady ingestion.
- **SC-004**: Requests without a time range, or with a window longer than 7 days, are rejected and never return data.
- **SC-005**: Query work and memory remain bounded per request (page-sized), and the query backend can be replaced without changing the public request/response contract.

## Assumptions

- The Operator Dashboard (and its backend-for-frontend) is the primary consumer; "operator" denotes a human operator acting through that dashboard.
- Events are stored as append-only records by the existing auditor; this feature adds read access only and does not change the ingestion format.
- The 7-day cap aligns the read window with the platform's audit query policy.
- "Source service" is the single source dimension exposed as a filter in this version; a separate source-instance attribute may exist on events but is not required as a filter here.
- Authentication/authorization for this read endpoint follows the platform model applied to auditor routes. In practice that model is service-mesh-deferred: the auditor has no app-level auth today, and this feature introduces no new auth code, inheriting any future auditor-route auth via the shared middleware chain (reconciled with plan.md §Security & Auth and feature 001 Board Q-1).
- This feature adds routes to the existing `client-auditor` service and does not introduce a new datastore.
