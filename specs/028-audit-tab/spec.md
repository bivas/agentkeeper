# Feature Specification: Operator Dashboard — Audit Tab (Log Viewer, Live Tail, Export, Saved Views)

**Feature Branch**: `028-audit-tab`

**Created**: 2026-07-01

**Status**: Draft

**Input**: GitHub issue #36 — `[web/dashboard] Audit tab — log viewer, live tail, export, saved views (chunk 7.7)` (Parent epic #16, chunk 7.7, PRD ref FR-070–089; acceptance AC-11, AC-12, AC-13). Depends on #33 (frontend scaffold, merged as `specs/020-frontend-scaffold`) and #29 (BFF Audit endpoints, merged as `specs/025-bff-audit`). Runs in parallel with the Users tab (#34) and Sessions tab (#35).

## Overview

This feature builds the Operator Dashboard's **Audit tab** — the operator-facing interface for investigating the audit log. An operator can narrow the log with eleven structured filters, browse a paginated results table, open any event in a side drawer to read every field and copy it as JSON, follow a correlation ID to surface the events that belong together, watch the log update live as new events arrive, download the current view as a CSV or JSONL file, and save frequently-used filter combinations for reuse.

The tab is deliberately **structured-filter only**: it exposes one filter per audit-event field and has **no free-text / full-text search** in this version. Every filter combination is fully reflected in the page URL, so any view is bookmarkable, shareable, and reachable as a deep link from other tabs (for example, the Sessions tab's "View audit events" action that targets a specific session).

This tab is a pure presentation layer over the Audit backend-for-frontend (BFF): it holds no data of its own, reads through the already-delivered audit query and export endpoints, and relies on the frontend scaffold for its app shell, routing, validated data-fetch boundary, notification surface, and URL/preference helpers. Those upstream contracts are treated as available dependencies, not open questions.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Filter and browse the audit log (Priority: P1)

An operator opens the Audit tab and sees the most recent audit events. They narrow the log using structured filters — who acted, what action, what was targeted, the result, a correlation ID, the originating service, and a time range — and page through the matching results, seeing how many matched and how long the query took. The filter state is reflected in the URL so the view can be bookmarked or shared.

**Why this priority**: The filtered log viewer is the entry point and reason for the tab; every other capability (inspecting, tailing, exporting, saving) operates on the result set this story produces. It is the minimum viable slice.

**Independent Test**: Load the Audit tab against a populated backend and confirm the results table renders the expected columns, that each of the eleven filters narrows the results correctly (and that they combine), that the time range defaults to the last 24 hours and rejects ranges longer than 7 days, that the result count and elapsed time are shown, that paging advances through the full result set, and that the current filter state is captured in and restored from the URL.

**Acceptance Scenarios**:

1. **Given** audit events exist, **When** the Audit tab loads, **Then** a paginated results table lists recent events with: timestamp (absolute, with a relative-time tooltip), actor (type indicator + name), action, target, a result-status badge, and a truncated correlation ID with a copy affordance.
2. **Given** the filter controls, **When** the operator sets any of the eleven filters — actor type, actor id, actor name, action, target type, target id, target name, result status, correlation id, source service, or time range — **Then** only matching events are shown, and multiple filters combine (logical AND).
3. **Given** no filter is set, **When** the tab loads, **Then** the time range defaults to the last 24 hours; **And** when the operator selects a range longer than 7 days, the range is rejected with a clear message rather than being queried.
4. **Given** a filtered result set, **When** results are returned, **Then** the total result count and the query elapsed time are displayed.
5. **Given** more results than one page holds, **When** the operator advances pages, **Then** the next batch is fetched in a stable order (most recent first) with a fixed page size, without duplicating or skipping events.
6. **Given** any filter combination, **When** it is applied, **Then** it is reflected in the page URL; **And** loading that URL (or sharing it) reproduces the identical filtered view, including a deep link that pre-applies a target filter arriving from another tab.
7. **Given** a filter combination that matches nothing, **When** it is applied, **Then** an explicit "no events" empty state is shown rather than an error.
8. **Given** there is intentionally no free-text search, **When** the operator inspects the filter controls, **Then** every filter maps to a specific event field and no free-text / full-text search input is present.

---

### User Story 2 - Inspect an event and trace its correlation (Priority: P1)

An operator selects an event from the results table and a side drawer opens showing every field of that event as a readable key/value list, including its metadata. The operator can copy the whole event as JSON, and can pivot to "group by correlation ID" to re-query the log for every event that shares that correlation ID — surfacing, for example, the two-event operator-action pair.

**Why this priority**: Reading the full event and following its correlation is the core investigative action of an audit tool; the table alone (US1) shows only a summary. This story turns the tab from a list into an investigation surface.

**Independent Test**: Open an event drawer and confirm all event fields and metadata render as a key/value list, that "Copy JSON" places the complete event on the clipboard, and that "Group by correlation ID" re-queries the log filtered to that correlation ID and surfaces the correlated events (including the paired operator-action events).

**Acceptance Scenarios**:

1. **Given** a results table, **When** the operator selects an event row, **Then** a side drawer opens showing all of the event's fields flattened into a key/value list plus its metadata key/value pairs.
2. **Given** an open event drawer, **When** the operator activates "Copy JSON", **Then** the complete event is copied to the clipboard as JSON, with a brief confirmation.
3. **Given** an open event drawer for an event with a correlation ID, **When** the operator activates "Group by correlation ID", **Then** the log is re-queried filtered to that correlation ID and the correlated events (including the two-event operator-action pair) are shown together.
4. **Given** a correlation ID copy affordance in the table or drawer, **When** the operator uses it, **Then** the full correlation ID is copied to the clipboard.

---

### User Story 3 - Live tail incoming events (Priority: P2)

An operator turns on live tail to watch the audit log update in near real time. New matching events are prepended to the current view as they arrive, the operator's active filters stay in effect, and after ten minutes the tail automatically turns itself off (the operator can turn it back on).

**Why this priority**: Live tail is high-value for active monitoring but is an enhancement over the on-demand filtered view; the tab is fully usable without it. It ranks below the core viewer and event inspection.

**Independent Test**: Enable live tail on a filtered view, generate new matching events, and confirm they appear prepended within a couple of seconds without clearing existing rows and without dropping the active filters; confirm the tail auto-disables after ten minutes and can be re-enabled.

**Acceptance Scenarios**:

1. **Given** a filtered view, **When** the operator enables live tail, **Then** the view begins polling for events newer than the newest one already shown, on a short interval (about every 2 seconds).
2. **Given** live tail is on, **When** new matching events arrive, **Then** they are prepended to the top of the current view without clearing or reordering the events already displayed.
3. **Given** live tail is on, **When** it polls, **Then** the operator's active filters continue to apply so only matching new events appear.
4. **Given** live tail has been on for ten minutes, **When** that limit is reached, **Then** live tail automatically turns off; **And** the operator can turn it back on, restarting the ten-minute window.

---

### User Story 4 - Export the current view (Priority: P2)

An operator exports the currently filtered log to a file. They choose CSV or JSONL; the download streams from the backend, reflects the exact active filters, and is named with a timestamp and the chosen format. If the selected range exceeds the seven-day cap, the export is blocked with a clear error before any download begins.

**Why this priority**: Export supports offline analysis, sharing, and retention workflows, but it is a secondary action layered on the filtered view; investigation (US1/US2) is usable without it.

**Independent Test**: Apply filters, export as CSV and again as JSONL, and confirm each download reflects the active filters, is named `audit-<timestamp>-<format>.<ext>`, and streams rather than requiring the whole result set to be assembled first; then attempt an export with a range beyond seven days and confirm it is blocked with a clear error.

**Acceptance Scenarios**:

1. **Given** a filtered view, **When** the operator exports as CSV, **Then** a streaming download begins that contains the events matching the current filters, named `audit-<YYYYMMDD-HHMMSS>-csv.csv`.
2. **Given** a filtered view, **When** the operator exports as JSONL, **Then** a streaming download begins that contains the events matching the current filters, named `audit-<YYYYMMDD-HHMMSS>-jsonl.jsonl`.
3. **Given** the current filters, **When** an export runs, **Then** the exported file honors exactly those filters (same events as the on-screen view would return).
4. **Given** a selected time range longer than seven days (for example, thirty-one days), **When** the operator attempts an export, **Then** the export is blocked client-side with a clear error and no download starts.

---

### User Story 5 - Save and reuse filter views (Priority: P3)

An operator saves a frequently-used filter combination under a name, then later applies it in one action. They can rename or delete saved views. Saved views are stored locally in the operator's own browser, scoped to the operator's identity, and are not shared to the server or to other operators.

**Why this priority**: Saved views are a convenience that speeds up repeat investigations, but they are the least essential capability — every view they save is already reachable by setting filters directly (US1). Lowest priority.

**Independent Test**: Save the current filter combination under a name, reload the tab, apply the saved view and confirm the filters (and URL) are restored, rename it and confirm the new name is used, delete it and confirm it is gone — all persisting for the same operator across sessions and not appearing for a different operator identity.

**Acceptance Scenarios**:

1. **Given** an active filter combination, **When** the operator saves it under a name, **Then** it is stored as a named saved view for that operator and appears in the saved-views list.
2. **Given** a saved view, **When** the operator applies it, **Then** its filter combination is restored (and reflected in the URL) in a single action.
3. **Given** a saved view, **When** the operator renames it, **Then** the list shows the new name and the stored filters are unchanged.
4. **Given** a saved view, **When** the operator deletes it, **Then** it is removed from the list.
5. **Given** saved views exist for the current operator, **When** the tab is reopened later in the same browser, **Then** those saved views persist; **And** they are scoped to the operator's identity so a different operator does not see them.

---

### Edge Cases

- **Empty log / no matches**: A filter combination (or an empty log) that returns nothing renders an explicit empty state, not an error or a blank page.
- **Query failure**: When a query or a page fetch fails, the tab shows a retry-able error state rather than failing silently or clearing the existing view.
- **Range boundary**: A time range of exactly seven days is allowed; anything longer is rejected for both browsing (US1) and export (US4).
- **Live tail with no new events**: When live tail is on but nothing new matches, the view stays stable (no flicker, no re-ordering) until either a new event arrives or the ten-minute window expires.
- **Live tail interaction with paging/inspection**: Enabling live tail preserves the operator's active filters; opening the event drawer or copying JSON does not interrupt or reset the tail's ten-minute window unexpectedly.
- **Correlation ID with a single event**: "Group by correlation ID" on an event whose correlation ID has only one event returns just that event rather than erroring.
- **Very large export**: An export within the seven-day cap that still contains a large number of events streams to the file rather than being fully buffered before the download starts.
- **Saved view name collisions**: Saving under an existing name is handled predictably (overwrite or reject with a clear message) rather than silently creating an ambiguous duplicate.
- **Copy affordance without clipboard access**: When the clipboard is unavailable, copy affordances surface a clear failure rather than appearing to succeed.
- **Deep link with unknown/invalid filter values**: A shared URL containing an unrecognized or malformed filter value degrades gracefully (ignoring or flagging the bad value) instead of crashing the tab.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001** (FR-070): The Audit tab MUST provide exactly eleven structured filters, each mapping one-to-one to an audit-event field: actor type, actor id, actor name, action, target type, target id, target name, result status, correlation id, source service, and time range.
- **FR-002** (FR-075): The tab MUST NOT provide any free-text or full-text search in this version; all narrowing is done through the structured filters in FR-001.
- **FR-003** (FR-071): A time-range filter MUST always be present, MUST default to the last 24 hours, and MUST enforce a maximum span of 7 days; ranges longer than 7 days MUST be rejected with a clear message and MUST NOT be queried.
- **FR-004** (FR-072): All filter state MUST be synchronized to the page URL query parameters so that any view is bookmarkable and shareable, and MUST accept a deep link that pre-applies filters supplied by another tab (for example, a target identifier arriving from the Sessions tab).
- **FR-005** (FR-073): Results MUST be paginated using a cursor over a stable ordering (most-recent-first, tie-broken deterministically) with a fixed page size of 50, advancing without duplicating or skipping events.
- **FR-006** (FR-074): The tab MUST display the result count and the query elapsed time for the current result set.
- **FR-007** (FR-076): The results table MUST show, per event: timestamp (absolute value with a relative-time tooltip), actor (type indicator + name), action, target, a result-status badge, and a truncated correlation id with a copy affordance.
- **FR-008** (FR-077): Selecting an event MUST open a side drawer presenting all of the event's fields flattened into a key/value list plus its metadata key/value pairs, and MUST provide a "Copy JSON" action that copies the complete event to the clipboard.
- **FR-009** (FR-078): The event drawer MUST provide a "Group by correlation ID" action that re-queries the log filtered to that event's correlation id, surfacing the correlated events (including the two-event operator-action pair).
- **FR-010** (FR-079–082): The tab MUST provide a live-tail toggle that, when enabled, polls for events newer than the newest displayed event on a short interval (about every 2 seconds), prepends newly arrived matching events without clearing existing ones, keeps the active filters in effect, and automatically disables itself after 10 minutes with the operator able to re-enable it.
- **FR-011** (FR-083–086): The tab MUST support exporting the current view as CSV or JSONL via a streaming download that honors the active filters, uses the filename pattern `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>`, and enforces the 7-day cap client-side by blocking the export with a clear error when the selected range exceeds it.
- **FR-012** (FR-087–089): The tab MUST let the operator save the current filter combination as a named view and later apply, rename, and delete it; saved views MUST persist in the operator's own browser, MUST be scoped to the operator's identity, and MUST NOT be synchronized to the server.
- **FR-013**: The tab MUST present consistent loading, empty, and error states across the results table, pagination, live tail, and the event drawer, with a retry affordance when a load fails.
- **FR-014**: Copy affordances (correlation id, full event JSON) MUST copy the full value to the clipboard and give a brief success confirmation, and MUST surface a clear failure when the clipboard is unavailable.
- **FR-015**: The tab MUST be read-only with respect to audit data — it MUST NOT create, modify, or delete audit events; its only outputs are on-screen views, clipboard copies, exported files, and locally-stored saved views.

### Key Entities *(include if feature involves data)*

- **Audit Event**: An immutable log record the tab displays — timestamp, actor (type, id, name), action, target (type, id, name), result status, correlation id, source service, and free-form metadata key/value pairs.
- **Filter Set**: The combination of the eleven filter values (including the time range) that defines a query; representable as URL query parameters and as a saved view.
- **Correlation Group**: The set of events sharing a single correlation id — notably the two-event operator-action pair surfaced by "Group by correlation ID".
- **Saved View**: A named, operator-scoped filter set persisted in the operator's browser and never sent to the server.
- **Export Artifact**: A downloadable CSV or JSONL file reflecting the current filters, named `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can narrow the audit log to a specific actor, action, target, result, service, correlation id, and/or time range and reach the matching events using only structured filters (no free-text search) in under 15 seconds.
- **SC-002**: 100% of filter state round-trips through the URL — a copied link reproduces the identical filtered view for another operator, and a cross-tab deep link opens the tab with its target filter pre-applied.
- **SC-003**: Every returned result set displays a result count and query elapsed time, and pagination advances through the full set with no duplicated or skipped events across pages.
- **SC-004**: With live tail enabled, newly created matching events appear at the top of the view within about 2 seconds without clearing existing rows, and live tail auto-disables after 10 minutes in 100% of sessions (and can be re-enabled).
- **SC-005**: An export reflects exactly the active filters, is named `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` for the chosen format, and 100% of export attempts with a range beyond 7 days are blocked with a clear error and no download.
- **SC-006**: Saved views round-trip end to end (save → apply → rename → delete), persist across sessions for the same operator in the same browser, and are not visible to a different operator identity.
- **SC-007**: "Group by correlation ID" surfaces every event sharing a given correlation id — including both events of an operator-action pair — in a single re-query.
- **SC-008**: Every results, pagination, live-tail, and drawer state renders a clear empty state when there is no data and a retry-able error state when a load fails, rather than a blank or silent failure.

## Assumptions

- **Upstream contracts are available (not open questions)**: The Audit BFF endpoints — the 11-filter event query (with cursor pagination and an `after_id`-style cursor for live tail) and the streaming CSV/JSONL export — already exist (#29, merged as `specs/025-bff-audit`) and are the data surface this tab consumes. The frontend scaffold (#33, merged as `specs/020-frontend-scaffold`) provides the app shell, routing, the validated data-fetch/refresh boundary, notification surface, and URL/preference helpers this tab builds on. These are treated as available dependencies, not blockers.
- **Runs in parallel with sibling tabs (not blockers)**: The Users tab (#34) and Sessions tab (#35) are authored concurrently. This tab does not depend on their code; the only cross-tab coupling is that the Audit tab accepts a deep link (URL parameters) that another tab may point at it (for example, the Sessions tab's "View audit events" targeting a session id/type). That is consumed as a URL contract, not a code dependency.
- **This is a presentation layer only**: The tab holds no data of its own and never mutates audit data; all storage, retention, and audit emission happen in the BFF and backend services and are out of scope here. The tab's only writes are to the operator's own browser storage (saved views).
- **Operator identity for scoping**: Saved views are keyed by the operator's identity as provided by the established operator-identity foundation (the forwarded operator identity used across the dashboard). The exact identity header/mechanism is settled upstream; this spec only requires that saved views are scoped per operator and stay local to the browser.
- **AC mapping (from epic #16, not this spec)**: Issue #36 cites acceptance criteria AC-11, AC-12, AC-13 by number; their full text lives in the parent epic #16 / original PRD and is not reproduced in the issue body. They are addressed here by the filtered log-viewer and event-inspection capabilities (US1/US2), the live-tail and export capabilities (US3/US4), and the saved-views capability (US5) respectively; the numbers are cited for traceability and do not change this spec's intent.
- **FR range mapping (from epic #16, not this spec)**: Issue #36 cites PRD range FR-070–089. The issue body ties FR-070 (11 filters), FR-071 (time range default/cap), FR-072 (URL sync), FR-073 (cursor pagination), FR-074 (result meta), FR-075 (no full-text search), FR-076 (results table), FR-077/078 (event drawer + Copy JSON + group-by-correlation-id), FR-079–082 (live tail), FR-083–086 (export), and FR-087–089 (saved views). Supporting requirements not separately enumerated in the issue body (consistent loading/empty/error states, copy affordances, read-only guarantee) are covered here by informed-default requirements (FR-013–FR-015) to keep the cited range fully addressed; these derive from epic #16 and do not change the spec's intent.
- **Concrete stack (pinned by epic #16, not this spec)**: The production SPA stack — React + TypeScript + Vite, Mantine components (including its date and drawer primitives), Tailwind for layout, SWR for data fetching, Zod validation at the fetch boundary, and client-side routing — is fixed by the parent epic and delivered by the scaffold. This spec is written in technology-agnostic user-value terms; concrete realizations from the issue body (the `GET /api/audit/events` and `GET /api/audit/events/export` routes, the `after_id` cursor, the `(timestamp DESC, id DESC)` ordering, `localStorage` keyed by `X-Forwarded-User`, and "Mantine error" notifications) are settled during planning.
- **Design reference**: The `web/dashboard/` HTML prototype (`pages/audit.jsx`, #39 §3) is the visual/interaction reference for this tab — expanding its basic filtering + event modal into the 11-filter viewer, side drawer, live tail, export, and saved views described here — not the shipping artifact.
- **Standard web UX defaults**: Loading indicators, keyboard-dismissable drawers, accessible focus handling, relative-time tooltips, and responsive table behavior follow standard modern-web expectations unless the issue specifies otherwise.
