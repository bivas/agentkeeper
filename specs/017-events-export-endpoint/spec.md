# Feature Specification: Streaming Audit Event Export

**Feature Branch**: `017-events-export-endpoint`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #26 — `[client-auditor] GET /v1/events/export — streaming CSV/JSONL export` (Parent epic #16, PRD ref FR-125/FR-126, chunk 7.1, acceptance AC-12)

## Clarifications

### 2026-06-21

These decisions resolve `/speckit-analyze` and review findings against `spec.md` / `plan.md` /
`tasks.md` / `contracts/`. They are recorded here as the authoritative record; the affected
artifacts were updated to match.

- **Filter parameter set is provisional pending feature #25 convergence (U1)**: The exact filter
  query-parameter names are currently inferred because feature #25 (`016-events-query-endpoint`)
  is not present in this worktree. The shared `internal/auditor/query` package is the **single
  source of truth** for filter parsing/validation/matching, and `contracts/http-export-api.md` is
  the canonical enumeration of the parameter set. When the #25/#26 branches converge, the exact
  parameter names MUST be reconciled against #25's spec; any additions land in `internal/auditor/query`
  and both endpoints inherit them. Treated as a bounded assumption, not a gap.
- **Empty-result behavior is verified end-to-end (C1)**: FR-009's "no events match" case is
  asserted not only at the encoder level but also at the handler level (unit) and the system level
  (Testcontainers): an empty filtered export streams a valid empty file — header-only for CSV,
  empty body for JSONL — with a `200` success status.
- **US1 and US2 ship together; the route is gated until both land (X1)**: US1 wires only the JSONL
  path and temporarily returns `unsupported_format` for `format=csv`, which contradicts FR-003 in
  the interim. This is intentional and bounded: the `GET /v1/events/export` route MUST NOT be
  exposed in a released build until US2 (CSV) also lands. FR-003 is fully satisfied only at the
  US1+US2 boundary; no release advertises the route with one format missing.
- **Bounded-memory is asserted concretely (tasks T028)**: The streaming/bounded-memory guarantee
  (FR-005/SC-004) is verified by a `-benchmem` allocation benchmark over the reader proving
  allocations-per-op and bytes-per-op do not scale with event count, rather than by a prose
  "verify constant working set" check.
- **JSONL round-trip is verified by true re-decode, not only byte-equality (SC-003)**: The
  lossless round-trip is asserted by re-parsing the exported JSONL back through the auditor's
  record decoder and comparing decoded records to the originals (in addition to byte-equality
  against the on-disk lines), and the round-trip system test includes an empty-window case.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Export filtered audit events as a downloadable file (Priority: P1)

An operator has narrowed the Audit tab to a set of events and wants to download them as a file for offline analysis, sharing, or record-keeping. The client-auditor must stream the matching events as a downloadable export in the operator's chosen format.

**Why this priority**: Export is the headline deliverable of this feature; without it the Audit tab's Export action cannot function. This is the core capability.

**Independent Test**: Ingest events, request an export with a valid time range and filters in a chosen format, and confirm a downloadable file is returned containing exactly the matching events.

**Acceptance Scenarios**:

1. **Given** stored events and a valid time range, **When** the operator requests an export, **Then** a downloadable file is returned containing exactly the events that match the supplied filters.
2. **Given** a requested format, **When** the operator exports, **Then** the response is marked as a file attachment with the content type appropriate to that format.
3. **Given** the same filters used for browsing events, **When** the operator exports, **Then** the export reflects the identical filter state, including the time-range window with no bypass of the maximum window.

---

### User Story 2 - Choose between tabular and line-delimited formats (Priority: P1)

An operator wants either a spreadsheet-friendly tabular file or a line-delimited record file, depending on the downstream tool.

**Why this priority**: Both formats are required by the Audit tab Export menu (FR-083–086); supporting both is part of the minimal deliverable.

**Independent Test**: Export the same filtered set in each format and confirm the tabular file has the defined columns and the line-delimited file is a faithful per-record representation.

**Acceptance Scenarios**:

1. **Given** a tabular export request, **When** the file is produced, **Then** each event is a row with the defined columns in the defined order, including flattened actor/target/result/source fields, roles joined by a separator, and structured metadata encoded as text.
2. **Given** a line-delimited export request, **When** the file is produced, **Then** each line is a single event record that is a lossless one-to-one match of the auditor's stored record format.

---

### User Story 3 - Export large result sets without exhausting memory (Priority: P1)

An operator may export a large window of events; the service must stream the file so neither the service nor the operator waits for the entire set to be assembled in memory.

**Why this priority**: Streaming (no full-set buffering, FR-084) is an explicit, security-and-reliability-relevant requirement; a buffered implementation would be unacceptable even if functionally correct.

**Independent Test**: Export a large matching set and confirm bytes begin flowing before the full result is computed and that peak memory does not scale with total result size.

**Acceptance Scenarios**:

1. **Given** a large matching result set, **When** the operator exports, **Then** the file is streamed incrementally and the service does not buffer the entire result set in memory.
2. **Given** a streaming export in progress, **When** it is observed, **Then** memory use remains bounded regardless of how many events match.

---

### Edge Cases

- What happens when no events match the filters? A valid, empty (header-only for tabular) file is streamed with success status.
- What happens when the time range is absent or exceeds the maximum window? The request is rejected with a clear client error; the export cannot bypass the window cap.
- What happens when an unsupported format is requested? The request is rejected with a clear client error.
- How are special characters (separators, quotes, newlines) in field values handled in the tabular format? They are encoded so the file remains correctly parseable.
- How is structured metadata represented in the tabular format? It is encoded as a single text-encoded value within its column.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST expose an export endpoint on the client-auditor that returns matching audit events as a downloadable file.
- **FR-002**: The export MUST accept the same filters as the audit event query, including the required time range and its maximum-window cap, with no bypass.
- **FR-003**: The system MUST support a tabular (CSV) format and a line-delimited (JSONL) format, selected by the caller.
- **FR-004**: The response MUST be marked as a file attachment and MUST carry the content type appropriate to the selected format.
- **FR-005**: The system MUST stream the response and MUST NOT buffer the full result set in memory (per FR-084).
- **FR-006**: The tabular format MUST emit one row per event with these columns, in order: event id, timestamp, schema version, action, actor id, actor type, actor name, actor roles (joined by a separator), target id, target type, target name, result status, result reason, source service, source instance, correlation id, and metadata (text-encoded).
- **FR-007**: The line-delimited format MUST be a lossless one-to-one representation of the auditor's on-disk stored record format.
- **FR-008**: The tabular format MUST safely encode field values containing separators, quotes, or newlines so the file remains correctly parseable.
- **FR-009**: When filters match no events, the system MUST stream a valid empty result (header-only for tabular) with success status.
- **FR-010**: The system MUST reject an unsupported format, a missing time range, or an over-cap window with a clear client error.
- **FR-011**: The endpoint MUST reuse the service's standard request handling (request identification, request logging, panic recovery, and telemetry).

### Key Entities *(include if feature involves data)*

- **Audit Event**: A stored record with timestamp, identifier, schema version, action, actor (id/type/name/roles), target (id/type/name), result (status/reason), source (service/instance), correlation id, and metadata.
- **Export Request**: A format selection plus the same filter set as the audit query, including the required, capped time range.
- **Export Stream**: The incrementally produced file content (tabular or line-delimited) delivered as a download.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can export a filtered event set and obtain a downloadable file containing exactly the matching events.
- **SC-002**: The tabular export's columns exactly match the defined set and order for every row, and special characters never corrupt the file.
- **SC-003**: The line-delimited export round-trips losslessly against the auditor's stored records (re-importing yields identical records).
- **SC-004**: Exporting a large set streams incrementally with bounded, result-size-independent memory.
- **SC-005**: Exports cannot exceed the maximum time window; over-cap or missing-window requests are always rejected.

## Assumptions

- The Operator Dashboard (and its backend-for-frontend) is the primary consumer; "operator" denotes a human operator acting through that dashboard.
- The download filename is chosen by the client (dashboard) following a timestamped pattern; the service supplies the attachment disposition and content type.
- The export shares filter semantics with the audit event query feature (#25 / 016) and must remain consistent with it. Because #25/016 is not present in this worktree, the exact filter parameter names are inferred from the issue and pinned in `contracts/http-export-api.md`; the shared `internal/auditor/query` package is the single source of truth, and the parameter names MUST be reconciled with #25 when the branches converge (see Clarifications 2026-06-21).
- The line-delimited record format is exactly the auditor's existing on-disk record format.
- Authentication/authorization for this endpoint follows the platform model applied to auditor routes.
- This feature adds a route to the existing `client-auditor` service and does not introduce a new datastore.
