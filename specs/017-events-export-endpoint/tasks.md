# Tasks: Streaming Audit Event Export

**Input**: Design documents from `specs/017-events-export-endpoint/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/

**Tests**: Tests are **REQUIRED** (Constitution §I — Test-First Delivery). Every unit is written
test-first (failing tests precede implementation), and every user story has at least one
Testcontainers-based system test.

**Organization**: Tasks are grouped by user story. All three user stories are priority **P1**; they
are ordered US1 → US2 → US3 for incremental delivery. US1 is the MVP.

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task).
- **[Story]**: `[US1]`/`[US2]`/`[US3]` for user-story tasks only (Setup/Foundational/Polish have none).
- All paths are relative to the repository root.

## Path Conventions

- New shared read seam: `internal/auditor/query/` (reused by feature #25).
- New encoders: `internal/auditor/export/`.
- Transport: `internal/auditor/transport/http/`.
- System tests: `tests/system/` with `//go:build system`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the new package skeletons the feature adds.

- [ ] T001 Create new packages `internal/auditor/query/` and `internal/auditor/export/` with package doc files (`internal/auditor/query/doc.go`, `internal/auditor/export/doc.go`)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The shared read seam (Filter + Reader), the format/encoder seam (incl. the lossless
JSONL encoder), config, and handler wiring that ALL user stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

### Tests first (write failing, then implement)

- [ ] T002 [P] Add failing test for `query.max_window` config default (`168h`) + env/YAML override in `internal/auditor/config/config_test.go`
- [ ] T003 [P] Add failing unit tests for `query.ParseFilter` (missing `from`/`to` → `missing_range`; non-RFC3339 → `invalid_timestamp`; `to <= from` → `invalid_range`; window exactly at cap passes and cap+1 → `window_too_large`; valid full filter) and `query.Filter.Matches` (inclusive time gate; each scalar field; empty fields ignored; AND-combined) in `internal/auditor/query/filter_test.go`
- [ ] T004 [P] Add failing unit tests for `query.FileReader` (multiple `audit-*.jsonl` files yielded in chronological order; streaming yield receives decoded event + raw line bytes; undecodable/partial trailing line skipped; `ctx` cancellation stops the scan; no full-set accumulation) in `internal/auditor/query/reader_test.go`
- [ ] T005 [P] Add failing unit tests for `export.ParseFormat` (`csv`/`jsonl` accepted; empty/other → error), `ContentType()` and `FileExtension()` per format in `internal/auditor/export/encoder_test.go`
- [ ] T006 [P] Add failing unit tests for the JSONL encoder (raw-line passthrough is byte-identical to source + trailing `\n`; `WriteHeader` is a no-op; empty input → empty body) in `internal/auditor/export/jsonl_test.go`

### Implementation

- [ ] T007 Add `query` config block with `max_window time.Duration` (viper default `168h`) in `internal/auditor/config/config.go` (struct field + `setDefaults`) — makes T002 pass
- [ ] T008 Implement `query.Filter`, `ParseFilter(url.Values, maxWindow)` with typed parse errors (`missing_range`/`invalid_timestamp`/`invalid_range`/`window_too_large`), and `Matches(audit.Event)` in `internal/auditor/query/filter.go` — makes T003 pass
- [ ] T009 Implement `query.Reader` interface + `FileReader` (list `audit-*.jsonl` in `output_dir`, sort ascending, `bufio.Scanner` per line, decode to `audit.Event`, apply `Filter.Matches`, `yield(ev, raw)`, skip+log bad lines, honor `ctx`) in `internal/auditor/query/reader.go` — makes T004 pass
- [ ] T010 Implement `export.ExportFormat`, `ParseFormat`, `ContentType`/`FileExtension`, and the `export.Encoder` interface in `internal/auditor/export/encoder.go` — makes T005 pass
- [ ] T011 Implement `jsonlEncoder` (raw-line passthrough + `\n`, no-op header/flush) in `internal/auditor/export/jsonl.go` — makes T006 pass (depends on T010)
- [ ] T012 Add `ExportHandler` struct + `NewExportHandler(reader query.Reader, maxWindow time.Duration, logger *zap.Logger)` with a stub `HandleExport` in `internal/auditor/transport/http/export.go` (depends on T009, T010, T011)
- [ ] T013 Register `GET /v1/events/export` → `ExportHandler.HandleExport` and extend `NewRouter` to accept `*ExportHandler` (reusing the existing middleware chain) in `internal/auditor/transport/http/routes.go` (depends on T012)
- [ ] T014 Construct `query.FileReader` (from `cfg.Audit.OutputDir`) + `ExportHandler` (with `cfg` `query.max_window`) and pass both to `NewRouter` in `cmd/client-auditor/main.go` (depends on T007, T012, T013)

**Checkpoint**: Read seam, encoders, JSONL output, route, and wiring exist and compile; ingest paths unaffected. User stories can begin.

---

## Phase 3: User Story 1 - Export filtered audit events as a downloadable file (Priority: P1) 🎯 MVP

**Goal**: An operator can request an export with a valid, capped time range + filters and receive a
downloadable file (attachment, format-appropriate content type) containing exactly the matching events.

**Independent Test**: Ingest events; `GET /v1/events/export?format=jsonl&from=…&to=…&<filter>`; confirm
the response is an attachment containing exactly the matching events; an over-cap/missing window → `400`.

### Tests for User Story 1 ⚠️ (write first, ensure they FAIL)

- [ ] T015 [P] [US1] Add failing handler unit tests (mock `query.Reader`): `200` with `Content-Disposition: attachment` + `Content-Type: application/x-ndjson`; body contains exactly the events the mock yields; **empty-result case (FR-009): when the mock `Reader` yields zero events, assert `200` with a valid empty body (JSONL → empty body; for CSV once US2 lands → header-only)**; filter params parsed into the `Filter` passed to the reader; pre-stream `400` for `unsupported_format`, `missing_range`, `invalid_timestamp`, `invalid_range`, `window_too_large` (no body bytes before status) in `internal/auditor/transport/http/export_test.go`
- [ ] T016 [P] [US1] Add failing system test: start `client-auditor` container, ingest a known set via `POST /v1/events`, `GET .../export?format=jsonl` with a time window + one filter, assert attachment headers + that the downloaded file contains exactly the matching events; **empty-result case (FR-009): a valid in-cap window that matches no events returns `200` with an empty JSONL body (not a `4xx`/`5xx`)**; assert an over-cap window returns `400` in `tests/system/us1_export_filters_test.go` (`//go:build system`)

### Implementation for User Story 1

- [ ] T017 [US1] Implement `ExportHandler.HandleExport`: `ParseFormat` → `ParseFilter(r.URL.Query(), maxWindow)` → on error write JSON `400` (pre-stream); else set `Content-Type` + `Content-Disposition: attachment; filename="audit-export.<ext>"`, write `200`, then `reader.Read(ctx, filter, yield)` driving `encoder.WriteHeader`/`WriteEvent`/`Flush`; JSONL path fully wired, CSV branch returns `unsupported_format` **temporarily** (completed in US2 by T023) in `internal/auditor/transport/http/export.go` (depends on T015). **NOTE (X1): this interim state contradicts FR-003 (which requires both CSV and JSONL); it is intentional and bounded — the route MUST NOT be exposed in a released build until US2 lands. See the Notes section and `plan.md` → Delivery & Consistency Notes.**
- [ ] T018 [US1] Add JSON error helpers for export (`unsupported_format`/`missing_range`/`invalid_timestamp`/`invalid_range`/`window_too_large` → 400; `service_unavailable` → 503) reusing `errorResponse` in `internal/auditor/transport/http/response.go` (depends on T017)
- [ ] T019a [US1] Add structured logs (`audit.export.started`/`completed`/`rejected`/`read_error`/`bad_line_skipped`) with the documented fields (format, parsed window, filter summary, request id; rows/bytes/duration on completion; reason on rejection; file+line on read error) in `internal/auditor/transport/http/export.go` (depends on T017)
- [ ] T019b [US1] Register and emit the named OTel metrics `audit_export_requests_total{format,outcome}` (outcome ∈ accepted/rejected/error), `audit_export_rows_total{format}`, and `audit_export_duration_seconds{format}` (histogram) in `internal/auditor/transport/http/export.go` (metric registration + increments) (depends on T017)

**Checkpoint**: US1 fully functional — filtered JSONL export downloads with correct headers; window cap + bad requests rejected pre-stream; logs + metrics emitted. All US1 unit + system tests pass.

---

## Phase 4: User Story 2 - Choose between tabular and line-delimited formats (Priority: P1)

**Goal**: The operator can select CSV (tabular, FR-126 columns) or JSONL (lossless line-delimited);
each format is produced with the correct shape and safe encoding.

**Independent Test**: Export the same filtered set as `csv` and `jsonl`; the CSV has the defined columns
in order with safe escaping; the JSONL is a 1:1 lossless match of the stored records.

### Tests for User Story 2 ⚠️ (write first, ensure they FAIL)

- [ ] T020 [P] [US2] Add failing unit tests for `csvEncoder`: 17-column header in exact FR-126 order; `actor.roles` joined by `;`; `metadata` as a JSON-encoded cell (`{}` when empty); RFC 4180 escaping of values containing commas, quotes, and newlines; zero events → header-only output in `internal/auditor/export/csv_test.go`
- [ ] T021 [US2] Add failing handler test for format selection (`format=csv` → `Content-Type: text/csv; charset=utf-8` + header row; `format=jsonl` → `application/x-ndjson`) in `internal/auditor/transport/http/export_test.go`

### Implementation for User Story 2

- [ ] T022 [US2] Implement `csvEncoder` using `encoding/csv` (header + per-event row per the FR-126 mapping in `data-model.md`; `;`-joined roles; `json.Marshal` metadata cell; RFC3339Nano timestamp) in `internal/auditor/export/csv.go` (depends on T020, T010)
- [ ] T023 [US2] Wire the `csv` case in `ExportHandler.HandleExport`'s encoder selection (replace the temporary `unsupported_format` stub from T017) in `internal/auditor/transport/http/export.go` (depends on T022, T017)
- [ ] T024 [P] [US2] Add failing→passing system test: ingest events including values with commas/quotes/newlines + roles + metadata; export the same window as `csv` and `jsonl`; assert CSV columns/order + that escaped special chars re-parse correctly, and that JSONL lines are byte-identical to the on-disk records (lossless). **True round-trip (SC-003): re-parse the exported JSONL back through the auditor's record decoder (`pkg/audit` JSON decode) and assert the decoded `audit.Event` records equal the originals (lossless beyond byte-equality).** **Empty-window case (FR-009): export an in-cap window matching no events and assert `csv` → header-only (single header row, zero data rows) and `jsonl` → empty body, both `200`.** In `tests/system/us2_export_formats_test.go` (`//go:build system`)

**Checkpoint**: Both formats work and are shape-correct; CSV escaping is safe; JSONL is lossless. US1 + US2 pass independently.

---

## Phase 5: User Story 3 - Export large result sets without exhausting memory (Priority: P1)

**Goal**: Large exports stream incrementally with bounded, result-size-independent memory.

**Independent Test**: Export a large matching set; confirm bytes begin flowing before the full set is
computed and peak memory does not scale with the match count.

### Tests for User Story 3 ⚠️ (write first, ensure they FAIL)

- [ ] T025 [P] [US3] Add failing handler test using a fake `ResponseWriter` implementing `http.Flusher` that records flush calls interleaved with writes, proving `HandleExport` flushes incrementally (per event for JSONL / per row+cadence for CSV) and does not accumulate the full body before flushing in `internal/auditor/transport/http/export_test.go`
- [ ] T026 [P] [US3] Add failing system test: ingest a large set (≥5k events via `POST /v1/events/batch`), export, assert first bytes arrive before the full body and that peak memory stays bounded/independent of count in `tests/system/us3_export_streaming_test.go` (`//go:build system`)

### Implementation for User Story 3

- [ ] T027 [US3] Wrap the `http.ResponseWriter` to `Flush()` after each event (JSONL) / per row + small cadence (CSV) via `http.Flusher`, degrading gracefully when `Flusher` is unsupported, in `internal/auditor/transport/http/export.go` (depends on T025)
- [ ] T028 [P] [US3] Add an allocation benchmark `BenchmarkFileReader_Read` (run with `-benchmem`) in `internal/auditor/query/reader_test.go` that proves a bounded working set: scan synthetic stores of two very different sizes (e.g. 1k vs 50k events), drain via a no-op `yield`, and assert `allocs/op` and `B/op` stay within a fixed bound and do **not** scale with event count; document the resulting bounded-memory contract in `internal/auditor/query/reader.go` (depends on T009)

**Checkpoint**: Streaming verified incremental + bounded; all three P1 stories pass independently.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [ ] T029 [P] (Optional, perf) Add filename-date window pruning in `FileReader` (skip files whose `YYYYMMDD` is entirely outside `[from,to]`; per-event timestamp check remains the source of truth) in `internal/auditor/query/reader.go`
- [ ] T030 [P] Run the `quickstart.md` validation (build, happy CSV/JSONL, empty-result, and all `400` rejection paths) per `specs/017-events-export-endpoint/quickstart.md`
- [ ] T031 [P] If a route inventory is documented, add `GET /v1/events/export` to it in `docs/development.md` (skip if not present)
- [ ] T032 Run the full quality gate: `make fmt && make lint && make test-unit && make test-system && make vulncheck && make build`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup; **blocks all user stories**.
- **User Stories (Phases 3–5)**: all depend on Foundational. They share the `ExportHandler`, so:
  - **US1 (P1)**: depends only on Foundational. MVP.
  - **US2 (P1)**: depends on Foundational + US1's `HandleExport` (T017) because T023 replaces US1's
    temporary CSV stub. US2's encoder work (T020/T022) is independent of US1.
  - **US3 (P1)**: depends on Foundational + US1's `HandleExport` (T017) for the flush wrapping (T027).
    T028 (reader allocation benchmark) depends only on Foundational T009 (the reader impl), **not** on
    T017/T026, so it can run independently of the handler chain.
- **Polish (Phase 6)**: depends on all desired stories complete.

### Critical path

T001 → (T002–T006 tests) → (T007–T011 impl) → T012 → T013 → T014 → T015/T016 → T017 → T018/T019a/T019b
→ T020/T021 → T022 → T023 → T024 → T025/T026 → T027 → T032. (T028 branches off T009 — the reader
impl — and can land any time after it; it is independent of the T017→T027 handler chain.)

### Within each user story

- Tests are written and MUST FAIL before implementation.
- Reader/encoders (foundational) before handler logic; handler before flush wrapping.
- Story complete and independently testable before moving to the next priority.

---

## Parallel Opportunities

- **Foundational tests** T002, T003, T004, T005, T006 are all different files → run in parallel.
- **Foundational impls** T008 (filter.go), T009 (reader.go), and T010 (encoder.go) touch different
  files and can proceed in parallel once their tests exist; T011 follows T010; T007 (config) is
  independent.
- **US1 tests** T015 (export_test.go) and T016 (system test) are different files → parallel.
- **US2**: T020 (csv_test.go) and T024 (system test) are parallel; T021/T023 touch shared files.
- **US3**: T025 (export_test.go) and T026 (system test) are parallel; T028 (reader_test.go
  benchmark) depends only on T009 and runs in parallel with the US3 handler work.
- **Polish**: T029, T030, T031 are parallel; T032 runs last.

### Parallel example: Foundational tests

```bash
# Launch the foundational failing-test tasks together (different files):
Task: "T002 config_test.go — query.max_window default + override"
Task: "T003 filter_test.go — ParseFilter + Matches"
Task: "T004 reader_test.go — FileReader streaming/order/skip/cancel"
Task: "T005 encoder_test.go — ParseFormat/ContentType/FileExtension"
Task: "T006 jsonl_test.go — raw passthrough/empty/header no-op"
```

---

## Implementation Strategy

### MVP first (User Story 1 only)

1. Complete Phase 1 (Setup) + Phase 2 (Foundational).
2. Complete Phase 3 (US1) — filtered JSONL export with attachment headers + window cap.
3. **STOP and VALIDATE**: run US1 unit + system tests; demo a download.

### Incremental delivery

1. Setup + Foundational → seam ready.
2. US1 → JSONL export download works end-to-end (MVP).
3. US2 → CSV format + both-format shape correctness.
4. US3 → streaming/bounded-memory guarantees.
5. Polish → optional perf, quickstart validation, full gate.

---

## Notes

- `[P]` = different files, no incomplete-task dependency.
- The JSONL encoder is foundational (raw passthrough, the lossless format the reader naturally
  produces); the CSV encoder is the substance of US2.
- **US1 + US2 must ship together; route gated until both land (X1)**: US1 (T017) temporarily
  returns `unsupported_format` for `format=csv`; US2 (T023) completes the CSV path. This interim
  state **contradicts FR-003** (both CSV and JSONL required) and is intentional but **bounded**:
  the `GET /v1/events/export` route MUST NOT be exposed in a released build until US2 lands. FR-003
  is satisfied only at the US1+US2 boundary — no release advertises the route with CSV stubbed out.
  See `spec.md` → Clarifications 2026-06-21 and `plan.md` → Delivery & Consistency Notes.
- Constitution gate (§I): every unit test is written before its implementation; each P1 story has a
  Testcontainers system test (`tests/system/us{1,2,3}_export_*_test.go`).
- No new external Go dependencies; reuses `internal/testutil/auditorcontainer` for system tests.
- Filter parameter set + `query.max_window` are shared with feature #25 — keep
  `internal/auditor/query` the single source of truth.
