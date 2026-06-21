# Feature Specification: Paginated, Filterable Client List

**Feature Branch**: `013-clients-list-endpoint`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #22 — `[client-admin] GET /v1/clients — paginated, filterable client list` (Parent epic #16, PRD ref FR-120, chunk 7.1)

## Clarifications

### Session 2026-06-21

These decisions resolve `/speckit-analyze` and review findings and are reflected consistently across `spec.md`, `plan.md`, `tasks.md`, and `contracts/list-clients.md`.

- Q: Does the default view (no status filter) include `deleted` clients? → A: Yes. The default view returns clients of **all** statuses, including `deleted`; no implicit status filter is applied (FR-005). This aligns with the existing plan/research default ("absent ⇒ all statuses").
- Q: What does "stale cursor" mean in the cursor edge case? → A: A malformed/unparseable or tampered cursor is a client error (rejected). A *stale* cursor — well-formed but whose position is past the end of the data — is NOT an error: it returns an empty page with an empty cursor and a success status.
- Q: Does the bounded-work guarantee (SC-005) apply to offset paging? → A: No. SC-005 is scoped to the cursor (keyset) path. Offset paging (FR-002) is a caller-convenience mode that is best-effort and carries the standard offset trade-off (deep offsets scan offset+limit rows).
- Q: What is the query-parameter name for the name-substring filter — `q` or `name`? → A: `name`, matching the spec's "name substring" wording. The contract and tasks use `name` consistently.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Enumerate clients for the operator dashboard (Priority: P1)

An operator opens the Users area of the Operator Dashboard and needs to see the full set of registered clients. The client-admin service must return clients in a stable, paginated list so the dashboard can render them page by page without loading everything at once.

**Why this priority**: Today there is no way to enumerate clients — only fetch-by-id and create/delete exist. Without a list endpoint the Users tab cannot show anything, so this is the foundational capability the whole Users experience depends on.

**Independent Test**: Seed several clients, call the list endpoint with no filters, and confirm a bounded page of clients is returned together with a cursor that retrieves the next page. Delivers immediate value: the dashboard can list clients.

**Acceptance Scenarios**:

1. **Given** more clients exist than one page holds, **When** the operator requests the list with default settings, **Then** the first page of clients is returned in a stable order along with a cursor that fetches the remaining clients with no gaps or duplicates.
2. **Given** a returned next cursor, **When** the operator requests the next page using that cursor, **Then** the following clients are returned and the cursor is empty once the final page is reached.
3. **Given** each returned client, **When** the operator inspects an item, **Then** its shape matches the existing single-client representation already returned by fetch-by-id.

---

### User Story 2 - Filter clients by status (Priority: P2)

An operator wants to focus on clients in a particular lifecycle state (for example only active clients, or both suspended and deleted) to triage access.

**Why this priority**: Status filtering is the primary triage tool for operators managing access; it builds directly on the list capability but is not required for a minimal listing.

**Independent Test**: Seed clients across multiple statuses, request the list filtered to one or more statuses, and confirm only matching clients are returned.

**Acceptance Scenarios**:

1. **Given** clients in different statuses, **When** the operator filters by a single status, **Then** only clients in that status are returned.
2. **Given** clients in different statuses, **When** the operator filters by multiple statuses at once, **Then** clients in any of the selected statuses are returned and others are excluded.

---

### User Story 3 - Search clients by name (Priority: P3)

An operator typing part of a client's display name wants the list narrowed to matching clients so they can find a specific client quickly.

**Why this priority**: Free-text search is a convenience that improves findability in large fleets; valuable but secondary to listing and status filtering.

**Independent Test**: Seed clients with distinct display names, request the list with a name substring, and confirm only clients whose display name contains that substring are returned.

**Acceptance Scenarios**:

1. **Given** clients with varied display names, **When** the operator supplies a name substring, **Then** only clients whose display name contains that substring are returned.
2. **Given** a name substring combined with a status filter, **When** the operator requests the list, **Then** results satisfy both the name and status constraints.

---

### Edge Cases

- What happens when no clients match the supplied filters? The endpoint returns an empty list with an empty cursor and a success status (not an error).
- How does the system handle a page-size request above the maximum? The page size is capped at the maximum rather than rejected.
- How does the system distinguish a malformed cursor from a stale one? A malformed/unparseable or tampered cursor is rejected with a clear client error (rather than returning arbitrary data). A *stale* cursor — one that is well-formed but whose position is past the end of the data — is NOT an error: it returns an empty page with an empty cursor and a success status.
- How does the system handle a name substring with no matches versus an empty name filter? An empty/absent name filter applies no name constraint; a non-matching substring returns an empty list.
- What ordering guarantees hold while clients are being created or deleted concurrently? The list provides a stable, deterministic order so pagination remains consistent.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST expose a read endpoint that returns the list of registered clients.
- **FR-002**: The system MUST support paginating results via a cursor returned with each page, and MUST also support offset-based paging so callers can choose either mode. Offset paging is a caller-convenience mode; the bounded-work guarantee in SC-005 applies to the cursor (keyset) path (see SC-005).
- **FR-003**: The system MUST return a response envelope containing the page of client items and a next-page cursor, where the cursor is empty when no further results exist.
- **FR-004**: Each returned client item MUST use the same representation as the existing single-client fetch so the dashboard reuses one client shape.
- **FR-005**: The system MUST support filtering by client status, accepting multiple status values (`active`, `suspended`, `deleted`) in a single request and returning clients matching any selected value. When no status filter is supplied, the default view MUST return clients of **all** statuses, including `deleted` clients — no implicit status filter is applied.
- **FR-006**: The system MUST support a free-text substring filter on the client display name.
- **FR-007**: The system MUST accept a caller-specified page size, default to 50 when unspecified, and enforce a maximum of 200.
- **FR-008**: The system MUST return results in a stable, deterministic order so cursor pagination yields no gaps or duplicates across pages.
- **FR-009**: The endpoint MUST be read-only and MUST NOT emit audit events (per FR-105).
- **FR-010**: The endpoint MUST reuse the service's standard request handling (request identification, request logging, panic recovery, and telemetry) consistent with other client-admin routes (per FR-008 platform convention).
- **FR-011**: When filters exclude all clients, the system MUST return an empty list and success status rather than an error.
- **FR-012**: The system MUST reject malformed pagination input (e.g., an unparseable cursor) with a clear client error.

### Key Entities *(include if feature involves data)*

- **Client**: A registered client of the platform, with at least a unique identifier, a display name, and a lifecycle status (`active`, `suspended`, `deleted`). Represented identically to the existing single-client response.
- **Client Page**: A bounded slice of clients plus the cursor needed to retrieve the next slice.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can retrieve the complete set of clients by following the returned cursor across pages, with every client appearing exactly once and none missing.
- **SC-002**: Filtering by one or more statuses returns only clients in those statuses, verified across all status combinations.
- **SC-003**: A display-name substring search returns exactly the clients whose names contain the substring and no others.
- **SC-004**: Requests asking for more than the maximum page size still succeed and return at most the maximum number of items per page.
- **SC-005**: When paginating via the returned cursor (the keyset path), listing the full client set requires only bounded memory and bounded per-request work proportional to page size, independent of total client count. Offset-based paging (FR-002) is best-effort and exempt from this guarantee: deep offsets scan offset+limit rows per the standard offset trade-off.

## Assumptions

- The Operator Dashboard (and its backend-for-frontend) is the primary consumer; "operator" denotes a human operator acting through that dashboard.
- The set of valid statuses is exactly `active`, `suspended`, and `deleted`, matching the existing client lifecycle.
- Name search is a case-insensitive substring match on the display name unless existing platform conventions dictate otherwise.
- The existing single-client JSON representation is the source of truth for each list item's shape.
- Authentication/authorization for this endpoint follows the same model already applied to other client-admin read routes; no new authorization model is introduced by this feature.
- This feature adds a route to the existing `client-admin` service and does not introduce a new service or datastore.
