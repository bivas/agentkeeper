# Implementation Plan: Audit Event Query API

**Branch**: `016-events-query-endpoint` | **Date**: 2026-06-21 | **Spec**: `specs/016-events-query-endpoint/spec.md`

**Input**: Feature specification from `specs/016-events-query-endpoint/spec.md` (GitHub issue #25, parent epic #16, PRD FR-123/FR-124, chunk 7.1, acceptance AC-11)

## Summary

Add a read endpoint `GET /v1/events` to the existing **ingest-only** `client-auditor`
service. The endpoint returns stored audit events filtered by the eleven FR-070 filters
(actor type/id/name, action, target type/id/name, result status, correlation id, source
service, and a **required** time range), paginated newest-first via an opaque cursor, with
a forward `after_id` live-tail mode that returns strictly-newer events in ascending order.
The query backend is a **file-scan** over the append-only JSON Lines files that the
auditor already writes (FR-012/FR-127), placed behind a narrow `Querier` interface so a
future indexed/external backend (e.g. SQLite FTS5) can be substituted without changing the
HTTP contract. No full-text search in v1 (FR-013/FR-075). The endpoint reuses the
service's existing chi middleware stack (request id, logging, panic recovery, metrics,
tracing) per FR-014, and adds no new external Go dependencies.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod` `go 1.26.2`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (already present for IDs). Query path uses only the Go stdlib (`bufio`, `container/heap`, `encoding/json`, `encoding/base64`, `os`, `path/filepath`, `time`) — **no new external dependencies**.

**Storage**: Local filesystem — the same append-only JSON Lines files (`audit-YYYYMMDD-NNNN.jsonl`) written by `pkg/audit.FileWriter`, on PVC-backed volumes. No new datastore (spec Assumptions).

**Testing**: Go `testing` + testify for unit tests; Testcontainers-go for one system test per user story (ingest via existing `POST /v1/events`, read back via the new `GET /v1/events`).

**Target Platform**: Linux container on Kubernetes; the auditor reads the same PVC it writes.

**Project Type**: Go library extension (`pkg/audit`) + Go microservice transport (`internal/auditor/transport/http`) + binary wiring (`cmd/client-auditor`). Single project, no frontend in scope.

**Performance Goals**: Bounded per-request work and memory (SC-005) — O(events-in-window) scan time, O(page_size) memory via a streaming bounded heap. The 7-day window cap (FR-004) bounds the number of candidate files. v1 explicitly accepts file-scan latency (FR-012) in exchange for zero new infrastructure.

**Constraints**: time range required (FR-003); 7-day max window (FR-004); page size default 50, max 500 with over-max **capped** not rejected (FR-008, edge case); deterministic order `(timestamp DESC, id DESC)` with `id` tiebreaker (FR-005); exactly-once across forward polls (FR-010); opaque cursor that rejects stale/invalid values (edge case). Single audit event line ≤ 1 MiB (ingest cap in `handler.go`), so the scanner buffer must accommodate ~1 MiB lines.

**Scale/Scope**: One new HTTP endpoint; ~2 new `pkg/audit` source files (+ tests), ~1 new transport file (+ tests), small edits to `routes.go`, `response.go`, `NewHandler`, and `main.go`; 3 user stories; 15 functional requirements; 1 cross-reference edit to `specs/001-client-auditor/spec.md` §201 (FR-015).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **§I Test-First Delivery**: ✅ PASS. TDD order is explicit (see Implementation Order). Unit
  tests precede code for: query parsing/validation, cursor codec, the file-scan engine
  (each filter, ordering, backward + forward paging, exactly-once, empty results, bounded
  memory), and the HTTP handler (with a mock `Querier`). Each of the 3 user stories gets a
  Testcontainers system test (FR per constitution: every story has ≥1 system test).

- **§II Simple, Production-Grade Design**: ✅ PASS. File-scan over existing files — no DB,
  no index, no background process, no new dependency. A single new interface (`Querier`).
  Bounded-heap top-N keeps memory page-sized without sorting whole files. Complexity is
  justified by explicit requirements, not speculation (FR-012/FR-127).

- **§III Explicit Layer Boundaries**: ✅ PASS. Domain query rules (required range, 7-day
  cap, page-size clamp, ordering, cursor semantics) live in `pkg/audit`; the
  `internal/auditor/transport/http` handler only parses request params, calls the
  `Querier`, and maps typed errors to HTTP. No business rules in the transport layer.

- **§IV Interface-Driven Composition**: ✅ PASS. One interface — `Querier` — introduced at
  the exact seam the spec mandates as replaceable (FR-012/FR-127: file-scan now, indexed
  backend later, same request/response contract). The interface mirrors the existing
  `Auditor` write seam. Not speculative.

- **§V Security, Errors, Observability**: ✅ PASS. The 7-day window cap + page-size clamp +
  bounded heap bound per-request resource use (DoS resistance). Opaque cursors are
  validated and rejected when stale/malformed (no silent fallback). All errors are typed
  and explicitly mapped to HTTP status; no silent drops. Structured zap logs + new
  OpenTelemetry query metrics/traces are emitted. Authentication follows the existing
  auditor route model (service-mesh deferral, per spec Assumptions) — documented, not
  silently omitted; no new auth code is introduced by this feature.

- **§Technical Standards / Required Make targets**: ✅ PASS. No toolchain change. `make fmt`,
  `make lint`, `make test`, `make test-system`, `make vulncheck` remain the gates. No new
  module imports, so `go.mod`/`go.sum` are untouched.

**Result**: All gates pass. No entries required in Complexity Tracking.

## Project Structure

### Documentation (this feature)

```text
specs/016-events-query-endpoint/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 — query/cursor/engine decisions
├── data-model.md        # Phase 1 — Query, EventPage, Cursor entities
├── quickstart.md        # Phase 1 — build, run, query, test guide
├── contracts/
│   ├── http-api.md      # Phase 1 — GET /v1/events request/response/error contract
│   └── query-engine.md  # Phase 1 — Querier Go interface seam (FR-012/FR-127)
├── checklists/
│   └── requirements.md  # Existing spec-quality checklist
└── tasks.md             # Phase 2 — created by /speckit-tasks
```

### Source Code (repository root)

```text
pkg/
└── audit/                              # Public Go SDK (existing)
    ├── event.go                        # (existing) Event, Actor, Target, Result, Source
    ├── writer.go                       # (existing) FileWriter — defines file naming + JSONL format
    ├── query.go                        # NEW: Query, EventPage, PageItem, Querier interface,
    │                                    #      cursor codec, query constants + typed errors
    ├── query_test.go                   # NEW: unit tests — validation, page-size clamp, cursor codec
    ├── filescan.go                     # NEW: FileScanQuerier — streaming bounded-heap file scan
    └── filescan_test.go                # NEW: unit tests — filters, ordering, paging, forward mode

internal/
└── auditor/
    └── transport/
        └── http/
            ├── routes.go               # EDIT: register GET /v1/events
            ├── handler.go              # EDIT: NewHandler accepts a Querier
            ├── query_handler.go        # NEW: HandleQuery — param parse → Query → Querier → response
            ├── query_handler_test.go   # NEW: handler unit tests with mock Querier
            └── response.go             # EDIT: eventPageResponse / eventItem response types

cmd/
└── client-auditor/
    └── main.go                         # EDIT: build FileScanQuerier, pass to NewHandler

specs/
└── 001-client-auditor/
    └── spec.md                         # EDIT (FR-015): §201 cross-reference note overturning
                                        #                 the read-API exclusion

tests/
└── system/
    ├── us1_events_query_test.go        # NEW: US1 — query with filters + backward cursor
    ├── us2_events_livetail_test.go     # NEW: US2 — after_id forward live-tail, exactly-once
    └── us3_events_filters_test.go      # NEW: US3 — combined 11-filter precision
```

**Structure Decision**: Extend the existing library-first layout established by feature
001. The query domain (types, validation, cursor codec, `Querier` interface) and the
`FileScanQuerier` implementation live in `pkg/audit` alongside `FileWriter`, because the
query reuses the `Event` type, the `audit-YYYYMMDD-NNNN.jsonl` naming convention, and the
JSON Lines decode logic that already live there. The HTTP transport in `internal/auditor`
stays a thin adapter over the `Querier` interface, exactly mirroring how it already adapts
the `Auditor` write interface.

## Requirement Traceability

| Req    | Component                                   | Design Element                                                            |
|--------|---------------------------------------------|--------------------------------------------------------------------------|
| FR-001 | `internal/.../routes.go`, `query_handler.go`| `GET /v1/events` registered + handler delegating to `Querier`            |
| FR-002 | `pkg/audit/query.go`, `filescan.go`         | `Query` carries all 11 filters; engine applies them as AND predicates    |
| FR-003 | `pkg/audit/query.go`                        | `Query.Validate()` rejects a missing/zero time range                     |
| FR-004 | `pkg/audit/query.go`                        | `MaxQueryWindow = 7*24h`; `Validate()` rejects `End-Start > window`       |
| FR-005 | `pkg/audit/filescan.go`                     | Default order `(timestamp DESC, id DESC)` via bounded min-heap            |
| FR-006 | `pkg/audit/query.go`, `filescan.go`         | Backward cursor = oldest returned position; empty when exhausted          |
| FR-007 | `pkg/audit/query.go`, `filescan.go`         | `after_id` forward mode: events `> marker`, ascending order              |
| FR-008 | `pkg/audit/query.go`                        | `DefaultPageSize=50`, `MaxPageSize=500`; over-max **clamped**             |
| FR-009 | `internal/.../response.go`, `filescan.go`   | Response `{items, next_cursor, elapsed_ms}`; engine measures elapsed      |
| FR-010 | `pkg/audit/filescan.go`                     | Strict `> marker` + `next_cursor` advance ⇒ exactly-once forward polls    |
| FR-011 | `pkg/audit/filescan.go`, `query_handler.go` | Empty match ⇒ `200` with `items: []` (backward `next_cursor:""`)          |
| FR-012 | `pkg/audit/query.go`                        | `Querier` interface seam; `FileScanQuerier` is the v1 implementation      |
| FR-013 | (no code)                                   | No full-text search added; only exact-match + time-range filters          |
| FR-014 | `internal/.../routes.go`                    | GET route uses the existing chi middleware chain (id/log/recover/otel)    |
| FR-015 | `specs/001-client-auditor/spec.md` §201     | Cross-reference note stating this feature overturns the read-API exclusion|

## User Story Coverage

| Story | Description                          | Unit Tests                                                        | System Test (Testcontainers)                          |
|-------|-------------------------------------|------------------------------------------------------------------|-------------------------------------------------------|
| US-1  | Query events with filters + paging  | range required/cap, page-size clamp, backward cursor, ordering    | ingest set → query window → newest-first + cursor walk |
| US-2  | Live-tail newly arriving events     | forward `after_id` ascending, strict `>`, empty echo, exactly-once| query marker → ingest more → after_id returns only new |
| US-3  | Precise filtering across 11 filters | each filter + combinations, correlation grouping, AND semantics  | ingest varied events → filter combos → exact matches   |

## Implementation Order (TDD)

Each phase writes failing tests first, then the code to pass them (constitution §I).

### Phase A — Query domain (`pkg/audit/query.go`)
1. Unit tests: `Query.Validate()` — missing range, range > 7 days, start > end, page-size
   clamp (0→50, 600→500), mutually-exclusive `cursor` vs `after_id`.
2. Unit tests: cursor codec — encode/decode round-trip, malformed/stale → error.
3. Implement `Query`, `EventPage`, `PageItem`, `Querier` interface, constants, typed errors,
   cursor `encode/decode`.

### Phase B — File-scan engine (`pkg/audit/filescan.go`)
4. Unit tests: candidate-file selection from the time window (date-bounded filenames).
5. Unit tests: each of the 11 filters individually + combined (AND), empty result.
6. Unit tests: backward ordering `(ts DESC, id DESC)`, page boundaries, cursor continuation
   (no gaps/dupes), tie on equal timestamps resolved by id.
7. Unit tests: forward `after_id` ascending, strict `>`, exactly-once across sequential
   polls, empty-poll cursor echo.
8. Unit tests: bounded memory (large input, page-sized heap) + ~1 MiB line handling.
9. Implement `FileScanQuerier` with streaming bounded heap + `elapsed_ms` measurement.

### Phase C — HTTP transport (`internal/auditor/transport/http`)
10. Unit tests: `HandleQuery` with a mock `Querier` — param parsing, 400s (missing range,
    bad window, bad cursor, both modes), 200 happy path, empty result shape.
11. Implement `query_handler.go`, add `eventPageResponse`/`eventItem` to `response.go`,
    extend `NewHandler` to take a `Querier`, register the route in `routes.go`.

### Phase D — Wiring (`cmd/client-auditor/main.go`)
12. Construct `audit.NewFileScanQuerier(cfg.Audit.OutputDir, logger)` and pass it to
    `NewHandler`. No config schema change (reuses `audit.output_dir`).

### Phase E — System tests (`tests/system`)
13. US-1, US-2, US-3 Testcontainers tests (ingest via `POST`, read via `GET`).

### Phase F — Docs & reconciliation
14. FR-015: add the §201 cross-reference note to `specs/001-client-auditor/spec.md`.
15. `quickstart.md` validation; run all make gates.

## Observability Design

**Structured logs (zap)** — emitted from the query path:
- `audit.query.completed` (info): filter count, window, mode (backward/forward), result
  count, files scanned, elapsed_ms.
- `audit.query.rejected` (warn): reason (missing_range / window_too_large / invalid_cursor).
- `audit.query.error` (error): unexpected scan/IO error.

**Metrics (OpenTelemetry)** — new instruments in `pkg/audit`:
- `audit_query_total` (counter) — by `status` (ok / rejected / error) and `mode`.
- `audit_query_duration_seconds` (histogram) — end-to-end query latency.
- `audit_query_results` (histogram) — number of events returned per query.
- `audit_query_files_scanned` (histogram) — candidate files read per query.

**Traces (OpenTelemetry)**:
- HTTP span via existing `TracingMiddleware`.
- `FileScanQuerier.Query` span with attributes (mode, window days, files scanned, results).

## Security & Auth

- **AuthN/AuthZ**: Follows the existing auditor route model (service-mesh deferral per spec
  Assumptions and feature 001 Board Q-1). This feature adds **no** new auth code; if the
  platform later adds auth middleware to auditor routes, `GET /v1/events` inherits it via
  the shared chi chain.
- **Resource bounds**: required time range + 7-day cap + page-size clamp + page-sized
  bounded heap prevent unbounded scans/allocations from a single request.
- **Cursor integrity**: cursors are opaque, base64-encoded `(timestamp,id)` tokens;
  malformed or unparhseable values are rejected with `400` (no silent reset to page 1).
- **No data mutation**: read-only endpoint; the write path and file format are unchanged.

## Complexity Tracking

No constitution violations require justification. The single new interface (`Querier`) is
explicitly mandated by FR-012/FR-127 as the replaceable-backend seam; the bounded-heap scan
is the simplest correct way to honor `(timestamp DESC, id DESC)` ordering and SC-005 memory
bounds given append-ordered files whose id tiebreak is not aligned with append order.

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ TDD order per phase; one system test per story.
- **§II Simple Design**: ✅ File-scan, no new deps, one interface, no background work.
- **§III Layer Boundaries**: ✅ Query rules in `pkg/audit`; transport is a thin adapter.
- **§IV Interface-Driven**: ✅ `Querier` at the mandated replaceable seam; not speculative.
- **§V Security/Errors/Observability**: ✅ Bounded requests, validated cursors, typed errors
  mapped explicitly, structured logs + query metrics/traces.
