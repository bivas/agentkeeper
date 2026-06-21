---
description: "Task list for Audit Event Query API (GET /v1/events)"
---

# Tasks: Audit Event Query API

**Input**: Design documents from `/specs/016-events-query-endpoint/`

**Prerequisites**: plan.md, spec.md (user stories), research.md, data-model.md, contracts/

**Tests**: Tests ARE included and ordered **before** implementation. The constitution (§I
Test-First Delivery) makes TDD non-negotiable: unit tests must be written and FAIL before
production code, and every user story has at least one Testcontainers system test.

**Organization**: Tasks are grouped by user story. Phases 1–2 are shared prerequisites;
Phases 3–5 are the three user stories in priority order (US1 P1 = MVP, US2 P1, US3 P2);
Phase 6 is polish & reconciliation.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task).
- **[Story]**: US1 / US2 / US3 — maps to the user stories in spec.md.
- Every task includes an exact file path.

## Path Conventions

Single Go project at repository root. Query domain + engine live in `pkg/audit/`; HTTP
transport in `internal/auditor/transport/http/`; wiring in `cmd/client-auditor/`; system
tests in `tests/system/`. Paths below are repo-relative.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm the toolchain and create the new source files this feature adds. No new
external dependencies are introduced (go.mod/go.sum stay unchanged — see plan.md).

- [X] T001 Verify Go 1.26 toolchain and that no new modules are required (`go build ./...` compiles; `go.mod` unchanged) from repo root.
- [X] T002 [P] Create empty `pkg/audit/query.go` and `pkg/audit/query_test.go` package files (package `audit`).
- [X] T003 [P] Create empty `pkg/audit/filescan.go` and `pkg/audit/filescan_test.go` package files (package `audit`).
- [X] T004 [P] Create empty `internal/auditor/transport/http/query_handler.go` and `internal/auditor/transport/http/query_handler_test.go` (package `http`).

**Checkpoint**: New files exist and the module still builds.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The shared query domain (types, validation, cursor codec, `Querier` seam) and
the file-scan engine core (candidate-file selection, line scanning, the 11-filter predicate,
bounded-heap infra, telemetry). These are required by ALL user stories.

**⚠️ CRITICAL**: No user story phase can begin until this phase is complete.

### Tests (write first, must FAIL)

- [X] T005 Unit tests for `Query.Validate()` in `pkg/audit/query_test.go`: missing range → `ErrTimeRangeRequired`; `start>end` → `ErrInvalidTimeRange`; window > 7d → `ErrWindowTooLarge`; both cursor+after_id → `ErrConflictingCursor`; page-size clamp (0→50, 600→500) (FR-003, FR-004, FR-008). (No `[P]`: shares `query_test.go` with T006 — run before T006.)
- [X] T006 Unit tests for cursor codec in `pkg/audit/query_test.go`: `encodeCursor`/`decodeCursor` round-trip; malformed/empty/bad-timestamp token → `ErrInvalidCursor`; composite `less()` total order incl. equal-timestamp id tiebreak (FR-005, edge case). (No `[P]`: shares `query_test.go` with T005 — run after T005.)
- [X] T007 [P] Unit tests for candidate-file selection + filter predicate + in-window check in `pkg/audit/filescan_test.go`: filename UTC-date pruning to `[floor(start),ceil(end)]`; each of the 11 filters matches/excludes; AND semantics; `[Start,End]` timestamp bound; ~1 MiB line is read without truncation (FR-002, FR-004, research D6/D7).

### Implementation

- [X] T008 Implement `Query`, `EventPage`, `PageItem`, constants (`DefaultPageSize=50`, `MaxPageSize=500`, `MaxQueryWindow=7*24h`), typed errors, and `Query.Validate()` (with page-size clamp) + `Query.Forward()` in `pkg/audit/query.go` (FR-002, FR-003, FR-004, FR-008).
- [X] T009 Implement the opaque cursor codec `encodeCursor`/`decodeCursor` and composite `less()` comparison in `pkg/audit/query.go` (research D4; FR-005, FR-006, FR-007).
- [X] T010 Define the `Querier` interface in `pkg/audit/query.go` per `contracts/query-engine.md` (FR-012/FR-127 replaceable seam).
- [X] T011 Implement `FileScanQuerier` scaffold in `pkg/audit/filescan.go`: `NewFileScanQuerier(dir, logger)`, candidate-file selection by filename date, line streaming via `bufio.Reader` sized for ~1 MiB events, JSON decode, the 11-filter predicate, and `[Start,End]` window check (FR-002, FR-004, research D6/D7).
- [X] T012 Add query observability scaffolding in `pkg/audit/filescan.go`: OTel instruments (`audit_query_total`, `audit_query_duration_seconds`, `audit_query_results`, `audit_query_files_scanned`), a `FileScanQuerier.Query` span, and zap events (`audit.query.completed` / `.rejected` / `.error`); honor `ctx` cancellation (plan §Observability; constitution §V).

**Checkpoint**: Domain validates, cursors round-trip, and the engine can scan + filter +
window-bound events. Ordering/paging modes are added per story next.

---

## Phase 3: User Story 1 - Query audit events with filters (Priority: P1) 🎯 MVP

**Goal**: Operators can query stored events with a valid (required, ≤7d) time range and any
of the 11 filters, returned newest-first with a backward cursor that walks to older events
with no gaps/duplicates.

**Independent Test**: Ingest a set of events; `GET /v1/events` with a window + filters;
confirm only matching events return `timestamp DESC, id DESC`, and walking `next_cursor`
returns every event exactly once.

### Tests for User Story 1 (write first, must FAIL) ⚠️

- [X] T013 [P] [US1] Engine unit tests in `pkg/audit/filescan_test.go`: backward ordering `(ts DESC, id DESC)`; equal-timestamp tiebreak by id; backward `cursor` continuation across pages with no gaps/dupes; bounded heap returns top `page_size`; empty match → `Items:[]`, `NextCursor:""` (FR-005, FR-006, FR-011, SC-001, SC-005).
- [X] T014 [P] [US1] Handler unit tests in `internal/auditor/transport/http/query_handler_test.go` (mock `Querier`): happy-path 200 backward shape `{items,next_cursor,elapsed_ms}`; missing range → 400 `time_range_required`; window>7d → 400 `window_too_large`; bad cursor → 400 `invalid_cursor`; non-int page_size → 400 `invalid_page_size`; over-max page_size clamped (FR-001, FR-003, FR-004, FR-008, FR-009, FR-011, SC-004).
- [X] T015 [P] [US1] System test in `tests/system/us1_events_query_test.go` (Testcontainers): start auditor, ingest events via `POST /v1/events`, query window+filters via `GET /v1/events`, assert newest-first + full cursor walk = exactly-once (SC-001, SC-002).

### Implementation for User Story 1

- [X] T016 [US1] Implement backward query mode in `pkg/audit/filescan.go`: min-heap of size `page_size` keeping largest `(ts,id) < cursor`, drain DESC, set `NextCursor` to oldest item (empty when exhausted), populate `ElapsedMS` (FR-005, FR-006, FR-009, FR-011, SC-005).
- [X] T017 [US1] Add `eventPageResponse` + `eventItem` JSON response types in `internal/auditor/transport/http/response.go` matching `contracts/http-api.md` (FR-009).
- [X] T018 [US1] Implement `HandleQuery` (backward path) in `internal/auditor/transport/http/query_handler.go`: parse all 11 filter params + `start`/`end`/`page_size`/`cursor`, build `audit.Query`, call `Querier`, map typed errors → 400 codes, encode 200 response (FR-001, FR-002, FR-003, FR-004, FR-008, FR-009, FR-011).
- [X] T019 [US1] Extend `NewHandler` in `internal/auditor/transport/http/handler.go` to accept and store a `audit.Querier` (constructor signature `NewHandler(a audit.Auditor, q audit.Querier, logger)`).
- [X] T020 [US1] Register `r.Get("/v1/events", h.HandleQuery)` in `internal/auditor/transport/http/routes.go` so it reuses the existing middleware chain (FR-014).
- [X] T021 [US1] Wire `audit.NewFileScanQuerier(cfg.Audit.OutputDir, logger)` and pass it to `NewHandler` in `cmd/client-auditor/main.go` (no config schema change).

**Checkpoint**: `GET /v1/events` works end-to-end for filtered, newest-first, backward-paged
queries — the MVP is independently deployable and testable.

---

## Phase 4: User Story 2 - Live-tail newly arriving events (Priority: P1)

**Goal**: Operators can poll with an `after_id` marker to fetch only strictly-newer events in
chronological ascending order, with each event delivered exactly once across polls.

**Independent Test**: Query to obtain a marker; ingest new events; request `after_id=<marker>`
and confirm only newer events return oldest-first; repeated polls never duplicate or skip.

### Tests for User Story 2 (write first, must FAIL) ⚠️

- [X] T022 [P] [US2] Engine unit tests in `pkg/audit/filescan_test.go`: forward mode returns only `(ts,id) > marker` ascending; max-heap keeps smallest `page_size`; empty poll → `Items:[]` and `NextCursor` echoes the marker; sequential polls during simulated ingestion deliver each event exactly once (FR-007, FR-010, SC-003).
- [X] T023 [P] [US2] Handler unit tests in `internal/auditor/transport/http/query_handler_test.go`: `after_id` forward path 200 ascending; `cursor`+`after_id` together → 400 `conflicting_cursor`; malformed `after_id` → 400 `invalid_cursor` (FR-007, edge cases).
- [X] T024 [P] [US2] System test in `tests/system/us2_events_livetail_test.go` (Testcontainers): obtain marker via initial query, ingest more events, poll `after_id` and assert only-newer + ascending + exactly-once across two polls (SC-003).

### Implementation for User Story 2

- [X] T025 [US2] Implement forward query mode in `pkg/audit/filescan.go`: decode `after_id`, max-heap of size `page_size` keeping smallest `(ts,id) > marker`, drain ASC, set `NextCursor` to newest item (echo marker on empty poll) (FR-007, FR-010).
- [X] T026 [US2] Add the `after_id` branch + `cursor`/`after_id` mutual-exclusion handling to `HandleQuery` in `internal/auditor/transport/http/query_handler.go` (FR-007; `ErrConflictingCursor`/`ErrInvalidCursor` → 400).

**Checkpoint**: Live-tail works; US1 and US2 are both independently testable.

---

## Phase 5: User Story 3 - Filter precisely across all supported dimensions (Priority: P2)

**Goal**: Operators can combine the full 11-filter set to pinpoint events, including grouping
all events by a shared correlation id within the window.

**Independent Test**: Ingest events spanning every filterable attribute; apply combinations;
confirm results satisfy all constraints simultaneously; a `correlation_id` query returns all
events sharing that id.

### Tests for User Story 3 (write first, must FAIL) ⚠️

- [X] T027 [P] [US3] Engine unit tests in `pkg/audit/filescan_test.go`: each of the 11 filters individually returns exactly matching events and excludes non-matching; multi-filter AND combinations; `correlation_id` returns the full correlated group within the window (FR-002, SC-002).
- [X] T028 [P] [US3] Handler unit test in `internal/auditor/transport/http/query_handler_test.go`: all 11 query params parse into the corresponding `audit.Query` fields (param→field mapping) (FR-002).
- [X] T029 [P] [US3] System test in `tests/system/us3_events_filters_test.go` (Testcontainers): ingest events differing across every dimension, apply filter combinations + a correlation-id grouping query, assert exact matches (SC-002).

### Implementation for User Story 3

- [X] T030a [P] [US3] Verify/complete that all 11 filter fields are applied in the file-scan predicate in `pkg/audit/filescan.go`; close any gap surfaced by T027 (FR-002, FR-078 correlation grouping).
- [X] T030b [P] [US3] Verify/complete that all 11 query params are mapped to the corresponding `audit.Query` fields in `internal/auditor/transport/http/query_handler.go`; close any gap surfaced by T028 (FR-002).

**Checkpoint**: All three stories independently functional; the full filter set is verified.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Reconciliation, docs, and validation gates that span the feature.

- [ ] T031 [P] FR-015: add a cross-reference note to `specs/001-client-auditor/spec.md` §201 stating that feature 016 (this feature) overturns the read-API exclusion (FR-128).
- [ ] T032 [P] Update `docs/` if an auditor endpoint list exists, adding `GET /v1/events` (skip if no such doc).
- [ ] T033 Run `quickstart.md` Scenarios 1–3 against a locally running auditor and confirm expected outputs.
- [ ] T034 Run all constitution validation gates from repo root: `make fmt`, `make lint`, `make test`, `make test-system`, `make vulncheck`; fix any failures.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies — start immediately.
- **Foundational (Phase 2)**: depends on Setup — **BLOCKS all user stories**.
- **User Stories (Phases 3–5)**: all depend on Foundational completion.
  - US1 (P1) is the MVP and adds the shared HTTP handler/route/wiring used by US2/US3.
  - US2 (P1) depends on Foundational + the `HandleQuery`/route/wiring delivered in US1.
  - US3 (P2) depends on Foundational + the `HandleQuery`/route/wiring delivered in US1.
  - US2 and US3 are independent **in behavior** and can be planned/tested separately after
    US1, but their implementation tasks edit the same two shared files
    (`pkg/audit/filescan.go` via T025/T030a and
    `internal/auditor/transport/http/query_handler.go` via T026/T030b), so those edits MUST
    be serialized — they cannot be run in parallel.
- **Polish (Phase 6)**: depends on the desired user stories being complete.

### User Story Dependencies

- **US1**: Foundational only. Delivers the working endpoint (MVP).
- **US2**: Foundational + US1 transport wiring (T018–T021). Engine forward mode is additive.
- **US3**: Foundational + US1 transport wiring. Filter predicate is foundational; US3 verifies
  and closes gaps. Independently testable from US2.

### Within Each Story

- Tests are written FIRST and must FAIL before implementation (constitution §I).
- Engine (`pkg/audit`) before transport (`internal/...`) before wiring (`cmd/...`).
- Story complete (incl. its system test green) before moving to the next priority.

---

## Parallel Opportunities

- Phase 1: T002, T003, T004 in parallel (different files).
- Phase 2 tests: T007 runs in parallel (separate file `filescan_test.go`). T005 and T006
  are **not** `[P]` — they edit the same file (`pkg/audit/query_test.go`) and MUST run
  sequentially (T005 then T006).
- US1 tests: T013, T014, T015 in parallel (different files).
- US2 tests: T022, T023, T024 in parallel (different files).
- US3 tests: T027, T028, T029 in parallel (different files).
- US3 implementation: T030a (`filescan.go`) and T030b (`query_handler.go`) in parallel
  (different files); each closes the gap surfaced by its own test (T027 / T028).
- Polish: T031, T032 in parallel (different files).
- After US1 completes, US2 (Phase 4) and US3 (Phase 5) are independent in behavior and can
  be picked up separately, but their implementation tasks must be **serialized**: US2's
  T025 and US3's T030a both edit `pkg/audit/filescan.go`, and US2's T026 and US3's T030b both
  edit `internal/auditor/transport/http/query_handler.go`. Do not run these two stories'
  edits to those shared files in parallel.

### Parallel Example: User Story 1

```bash
# Write US1 tests together (different files), confirm they FAIL:
Task: "Engine backward tests in pkg/audit/filescan_test.go"          # T013
Task: "Handler tests in internal/auditor/transport/http/query_handler_test.go" # T014
Task: "System test in tests/system/us1_events_query_test.go"          # T015
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Phase 1 Setup → Phase 2 Foundational (CRITICAL — blocks all stories).
2. Phase 3 US1 → **STOP and VALIDATE**: filtered, newest-first, backward-paged query works
   end-to-end with a green system test. Deployable MVP.

### Incremental Delivery

1. Setup + Foundational → engine + domain ready.
2. US1 → test independently → demo (MVP: query + filters + backward paging).
3. US2 → test independently → demo (live-tail).
4. US3 → test independently → demo (full 11-filter precision + correlation grouping).
5. Polish: reconcile 001 spec (FR-015), run all gates.

---

## Notes

- [P] = different files, no dependency on an incomplete task.
- [Story] label maps each user-story task for traceability to spec.md.
- Verify each test FAILS before implementing (constitution §I, non-negotiable).
- No new external Go dependencies; `go.mod`/`go.sum` remain unchanged.
- Commit after each task or logical group; stop at any checkpoint to validate a story.
