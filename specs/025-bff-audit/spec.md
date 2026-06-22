# Feature Specification: Operator Dashboard BFF — Audit Endpoints

**Feature Branch**: `025-bff-audit`

**Created**: 2026-06-22

**Status**: Draft

**Input**: GitHub issue #29 — `[dashboard-api] BFF Audit endpoints — /api/audit/*` (Parent epic #16, chunk 7.3, PRD ref FR-070–086, FR-105–106; acceptance AC-11, AC-12)

## Overview

This feature adds the Audit slice of the Operator Dashboard's backend-for-frontend (BFF). It powers the dashboard's Audit tab: querying the audit trail with rich filters and a live-tail cursor, and exporting filtered results as a downloadable file.

The BFF is a thin fan-out over the audit service. Its two responsibilities here are a filtered query read (passing the full filter set and the live-tail cursor through, and reporting how long the query took) and a streaming export passthrough that proxies the downloadable byte stream without buffering the whole result set in memory. Crucially, reading the audit trail must never itself produce audit events — there is no "audit of audit" in this version.

This slice depends on the BFF meta/identity foundation (#30) for operator-identity extraction and downstream identity-threading; it adds no operator-intent events of its own because it exposes only reads.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Query the audit trail with filters (Priority: P1)

An operator opens the Audit tab and searches the audit trail using a rich set of filters (such as actor, action, target, result, correlation, source, and time window). Results come back paged, and the operator can see how long the query took.

**Why this priority**: Filtered querying is the core of the Audit tab — it is how operators investigate "who did what, when". Everything else on the tab builds on it.

**Independent Test**: Issue a query with several filters set and confirm the BFF returns the matching events from the audit service, a continuation cursor for the next page, and an elapsed-time figure for the query.

**Acceptance Scenarios**:

1. **Given** audit events exist, **When** the events query is called with a set of filters, **Then** the BFF returns the matching events from the audit service along with a continuation cursor and an elapsed-time value.
2. **Given** more results exist than fit in one page, **When** the query is called, **Then** a continuation cursor is returned so the next page can be retrieved.
3. **Given** the events query is a read, **When** it is called, **Then** no audit event is emitted.

---

### User Story 2 - Follow new events live (Priority: P2)

An operator wants to watch new audit events as they arrive. The query accepts a forward cursor that returns only events newer than the last one seen, so the dashboard can poll and append new activity.

**Why this priority**: Live tail makes the Audit tab a real-time monitoring surface; it is high-value but builds directly on the base query, hence second.

**Independent Test**: Query once to obtain a forward cursor, generate a new event, then query again with that cursor and confirm only the newer event is returned.

**Acceptance Scenarios**:

1. **Given** a forward cursor from a prior query, **When** the events query is called with that cursor, **Then** only events newer than the cursor are returned.
2. **Given** no new events since the cursor, **When** the query is called with that cursor, **Then** an empty result is returned (not an error).

---

### User Story 3 - Export filtered results (Priority: P1)

An operator wants to download the audit results matching their current filters as a file. The export streams the file through the BFF directly from the audit service, so even large result sets download without overwhelming the dashboard, and the download keeps its correct file type and filename.

**Why this priority**: Export is a primary deliverable of the Audit tab for evidence and reporting; the streaming guarantee is what makes large exports safe.

**Independent Test**: Request an export with filters applied and confirm the file streams through without the BFF buffering the entire result set, preserving the content type and the download filename, and containing the filtered results.

**Acceptance Scenarios**:

1. **Given** filters are applied, **When** the export endpoint is called, **Then** the BFF streams the downloadable file through from the audit service for those filters.
2. **Given** a large result set, **When** the export endpoint is called, **Then** the BFF streams the bytes through without holding the full result set in memory.
3. **Given** an export response, **When** it is delivered to the client, **Then** the content type and the download filename from the audit service are preserved.
4. **Given** the export is a read, **When** it is called, **Then** no audit event is emitted.

---

### Edge Cases

- What happens when a time window beyond the allowed maximum is requested? The allowed-window cap is enforced consistently with the audit service.
- What happens when the export stream fails partway through? The failure is surfaced; the BFF does not silently return a truncated file as if complete. *(On a mid-stream downstream failure the BFF aborts the connection — it sends no terminating chunk — so the client observes a broken/incomplete download and cannot mistake the truncated file for a complete one; see research Decision 5.)*
- What happens when a query matches no events? An empty page is returned (not an error).
- What happens when the forward (live-tail) cursor points past the newest event? An empty result is returned.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The BFF MUST expose an audit-events query that passes the full filter set through to the audit service and returns the matching events.
- **FR-002**: The events query MUST support pagination via a continuation cursor and MUST support a forward (live-tail) cursor that returns only events newer than a given point.
- **FR-003**: The events query response MUST include an elapsed-time value for the query.
- **FR-004**: The BFF MUST expose an audit-events export that proxies the downloadable file from the audit service for the current filters.
- **FR-005**: The export MUST stream the response through without buffering the entire result set in BFF memory.
- **FR-006**: The export MUST preserve the audit service's content type and download filename on the response delivered to the client.
- **FR-007**: The BFF MUST NOT emit any audit event for the events query or the export (no audit-of-audit).
- **FR-008**: The BFF MUST enforce the allowed time-window cap consistently with the audit service.
- **FR-009**: When a query or export matches no data, the BFF MUST return an empty result rather than an error.

### Key Entities *(include if feature involves data)*

- **Audit Event**: A recorded event in the audit trail, with attributes spanning actor, action, target, result, correlation, source, and timestamp, exposed by the audit service.
- **Event Query**: A filtered, paged request over the audit trail, supporting both a continuation cursor and a forward live-tail cursor, returning matching events and an elapsed-time figure.
- **Export Stream**: A downloadable representation of the filtered audit results, delivered as a streamed file with a preserved content type and filename.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The events query returns results consistent with the audit service for 100% of filter combinations and supplies a continuation cursor whenever more results exist.
- **SC-002**: With a forward cursor, the query returns only events newer than the cursor for 100% of live-tail polls.
- **SC-003**: Exports stream through the BFF without buffering the full result set — operationalized by task T021 as a `-benchmem` allocation bound where `allocs/op` and `B/op` for the export relay path stay within a constant factor (target ≤ 2×) of the small-result baseline and do not scale with result-set size (a fixed, bounded copy buffer rather than a per-result allocation).
- **SC-004**: Exported downloads preserve the correct content type and filename for 100% of exports.
- **SC-005**: 0 audit events are emitted by the events query or the export.
- **SC-006**: The allowed time-window cap is enforced on 100% of queries and exports.

## Assumptions

- This slice depends on the BFF meta/identity foundation (#30) for operator-identity extraction and downstream identity-threading; it exposes only reads and therefore adds no operator-intent audit events.
- The BFF is a thin fan-out and stores no data; the audit trail remains in the audit service.
- The downstream audit query and export endpoints (delivered in Wave 1) already exist; this slice fans out to them.
- "No audit of audit" is the agreed policy for this version: reading or exporting the audit trail must not generate new audit events.
- The set of supported filters and the time-window cap are those exposed by the audit service; the BFF passes them through and mirrors the cap rather than defining its own.
- Streaming the export (rather than buffering) is required so large exports do not exhaust BFF memory.
