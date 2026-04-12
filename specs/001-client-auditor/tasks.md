# Tasks: Client Auditor

**Input**: Design documents from `specs/001-client-auditor/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/

**Tests**: Tests are REQUIRED. Every user story includes unit tests written first and
at least one Testcontainers-based system test (per Constitution §I).

**Organization**: Tasks grouped by user story. Each story is independently testable.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US5)
- All paths are relative to repository root

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and build tooling

- [X] T001 Create project directory structure per plan.md (pkg/audit/, internal/auditor/transport/http/, internal/auditor/config/, cmd/client-auditor/, deploy/kustomize/base/, tests/system/)
- [X] T002 Initialize Go module with `go mod init github.com/bivas/agentkeeper` in go.mod
- [X] T003 [P] Add project dependencies: chi, viper, zap, OpenTelemetry SDK, testify, testcontainers-go, google/uuid in go.mod
- [X] T004 [P] Create Makefile with required targets: all, build, test, test-unit, test-system, lint, fmt, vulncheck
- [X] T005 [P] Create .golangci.yml with golangci-lint configuration
- [X] T006 [P] Create default config.yaml with audit, server, and log sections

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core domain types and interfaces that ALL user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T007 [P] Define Event, Actor, Target, Result, Source types with JSON tags in pkg/audit/event.go
- [X] T008 [P] Define Auditor interface, Config struct, and NewFileAuditor constructor signature in pkg/audit/auditor.go
- [X] T009 [P] Define HealthStatus and BatchResult types in pkg/audit/health.go
- [X] T010 [P] Define sentinel errors (ValidationError, ErrBatchTooLarge, ErrWriterUnavailable) in pkg/audit/errors.go
- [X] T011 Add failing unit tests for event validation (all valid/invalid cases from spec acceptance scenarios) in pkg/audit/validation_test.go
- [X] T012 Implement Validate() function for Event schema validation with structured per-field errors in pkg/audit/validation.go
- [X] T013 Add failing unit tests for metadata sanitization (keys containing secret, token, password, key) in pkg/audit/sanitize_test.go
- [X] T014 Implement Sanitize() function with key-pattern matching, [REDACTED] replacement, and zap warning in pkg/audit/sanitize.go
- [X] T015 Implement viper-based configuration loading with YAML + env var overrides in internal/auditor/config/config.go

**Checkpoint**: Foundation ready — domain types validated, interface defined, config loadable. User story implementation can begin.

---

## Phase 3: User Story 1 — Internal Service Emits Audit Events (Priority: P1) 🎯 MVP

**Goal**: Go services can write structured audit events via library call. Events are persisted
durably in JSON Lines format with unique IDs and sub-millisecond enqueue latency.

**Independent Test**: Invoke the library with valid/invalid events, verify persistence and format.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T016 [P] [US1] Add failing unit test for FileWriter.Write single event (happy path: returns UUID, event on disk) in pkg/audit/writer_test.go
- [X] T017 [P] [US1] Add failing unit test for FileWriter.Write with invalid event (validation error, no partial write) in pkg/audit/writer_test.go
- [X] T018 [P] [US1] Add failing unit test for FileWriter.WriteBatch with mixed valid/invalid events (partial success) in pkg/audit/writer_test.go
- [X] T019 [P] [US1] Add failing unit test for UUID v4 generation on accepted events in pkg/audit/writer_test.go
- [X] T020 [P] [US1] Add failing unit test for JSON Lines output format (one valid JSON object per line) in pkg/audit/writer_test.go
- [X] T021 [P] [US1] Add failing unit test for fsync-per-event default behavior in pkg/audit/writer_test.go
- [X] T022 [US1] Add failing system test: start auditor binary, write events via Go library, verify output file contents in tests/system/us1_library_test.go

### Implementation for User Story 1

- [X] T023 [US1] Implement FileWriter struct with file handle management, mutex, and Config in pkg/audit/writer.go
- [X] T024 [US1] Implement FileWriter.Write: validate → sanitize → generate UUID → JSON encode → write line → fsync in pkg/audit/writer.go
- [X] T025 [US1] Implement FileWriter.WriteBatch: iterate events, collect BatchResult per event, partial success in pkg/audit/writer.go
- [X] T026 [US1] Implement FileWriter.Health: return HealthStatus with current file name, size, ready state in pkg/audit/writer.go
- [X] T027 [US1] Implement FileWriter.Close: drain buffered events within configurable timeout in pkg/audit/writer.go
- [X] T028 [US1] Implement NewFileAuditor constructor: create output dir, open initial file, return FileWriter in pkg/audit/auditor.go
- [X] T029 [US1] Implement main.go: config loading → NewFileAuditor → signal handling → graceful shutdown in cmd/client-auditor/main.go
- [X] T030 [US1] Add structured logging (zap) for write operations, validation failures, sanitization warnings in pkg/audit/writer.go
- [X] T031 [US1] Add OpenTelemetry metrics (events_written_total, write_duration_seconds, file_size_bytes) and trace spans in pkg/audit/writer.go

**Checkpoint**: US1 complete — Go library writes events, generates UUIDs, persists JSON Lines, fsyncs per event. All unit and system tests pass.

---

## Phase 4: User Story 5 — Concurrent Writers Do Not Corrupt Data (Priority: P1)

**Goal**: 50+ concurrent writers produce zero data loss, zero interleaving, zero corruption.

**Independent Test**: Launch 50+ goroutines each writing known events, verify all appear exactly
once with no partial lines.

### Tests for User Story 5 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T032 [P] [US5] Add failing unit test for 50+ concurrent goroutines writing events (all present, no duplicates, no corruption) in pkg/audit/writer_test.go
- [X] T033 [P] [US5] Add failing unit test for concurrent writes during file rotation (no events lost across boundary) in pkg/audit/writer_test.go
- [X] T034 [US5] Add failing system test: 50+ concurrent goroutines via Go library, verify exact count and no malformed lines in tests/system/us5_concurrent_test.go

### Implementation for User Story 5

- [X] T035 [US5] Verify and harden mutex-based write serialization in FileWriter for concurrent safety in pkg/audit/writer.go
- [X] T036 [US5] Run all writer tests with Go race detector enabled (-race flag) and fix any races in pkg/audit/writer_test.go
- [X] T037 [US5] Add concurrency-specific metrics (audit_concurrent_writers gauge, audit_write_queue_depth gauge) in pkg/audit/writer.go

**Checkpoint**: US5 complete — 50+ concurrent writers verified with race detector. Zero loss, zero corruption.

---

## Phase 5: User Story 2 — External Service Emits Audit Events via HTTP (Priority: P2)

**Goal**: Non-Go services can send audit events over JSON HTTP API. Supports single event,
batch (up to 1000), partial success, and proper error responses.

**Independent Test**: HTTP POST to events endpoint → 202 response → event on disk.

### Tests for User Story 2 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T038 [P] [US2] Add failing unit test for single event handler: valid event → 202, invalid → 400, writer unhealthy → 503 in internal/auditor/transport/http/handler_test.go
- [X] T039 [P] [US2] Add failing unit test for batch handler: all valid → 202, partial → 207, >1000 → 400, writer unhealthy → 503 in internal/auditor/transport/http/handler_test.go
- [X] T040 [P] [US2] Add failing unit test for health handler: healthy → 200, unhealthy → 503 in internal/auditor/transport/http/health_test.go
- [X] T041 [US2] Add failing system test: HTTP POST single + batch events, verify responses and file contents in tests/system/us2_http_test.go

### Implementation for User Story 2

- [X] T042 [US2] Implement shared response helpers (JSON error response, success response) in internal/auditor/transport/http/response.go
- [X] T043 [US2] Implement single event handler (POST /v1/events) delegating to Auditor.Write in internal/auditor/transport/http/handler.go
- [X] T044 [US2] Implement batch event handler (POST /v1/events/batch) with 1000-event limit and partial success in internal/auditor/transport/http/handler.go
- [X] T045 [US2] Implement health handler (GET /healthz) reading Auditor.Health() in internal/auditor/transport/http/health.go
- [X] T046 [US2] Implement chi router setup with route registration in internal/auditor/transport/http/routes.go
- [X] T047 [US2] Implement request middleware: structured logging, OpenTelemetry trace spans, panic recovery in internal/auditor/transport/http/middleware.go
- [X] T048 [US2] Wire HTTP server into main.go: config → auditor → router → ListenAndServe → graceful shutdown in cmd/client-auditor/main.go
- [X] T049 [US2] Add OpenTelemetry HTTP metrics (request_duration_seconds, request_total by status) in internal/auditor/transport/http/middleware.go

**Checkpoint**: US2 complete — HTTP API accepts single and batch events, returns proper status codes, delegates to Auditor.

---

## Phase 6: User Story 3 — Operator Configures Rotation Policies (Priority: P2)

**Goal**: Audit files rotate on UTC day boundary and when max file size is exceeded.
Both policies are independently active and configurable.

**Independent Test**: Configure small max file size, write events until rotation triggers,
verify new files are created at expected boundaries.

### Tests for User Story 3 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T050 [P] [US3] Add failing unit test for day boundary rotation (events spanning midnight UTC create new file) in pkg/audit/rotation_test.go
- [X] T051 [P] [US3] Add failing unit test for size-based rotation (file exceeding max size triggers new file with incremented sequence) in pkg/audit/rotation_test.go
- [X] T052 [P] [US3] Add failing unit test for combined rotation (whichever threshold hits first triggers rotation) in pkg/audit/rotation_test.go
- [X] T053 [US3] Add failing system test: configure small max file size, write events, verify rotated files and naming convention in tests/system/us3_rotation_test.go

### Implementation for User Story 3

- [X] T054 [US3] Implement day boundary rotation check (compare event UTC date against active file date) in pkg/audit/writer.go
- [X] T055 [US3] Implement size-based rotation check (compare file size against maxFileSize after write) in pkg/audit/writer.go
- [X] T056 [US3] Implement file rotation mechanics: close current → rename with audit-YYYYMMDD-NNNN.jsonl pattern → open new file in pkg/audit/writer.go
- [X] T057 [US3] Add rotation-specific structured logging and metrics (audit_file_rotations_total counter) in pkg/audit/writer.go

**Checkpoint**: US3 complete — rotation by day and size verified. Files follow naming convention.

---

## Phase 7: User Story 4 — Operator Reviews Audit Files (Priority: P3)

**Goal**: Audit files are stored in a predictable directory layout with one-event-per-line
JSON formatting, parseable by standard tools (jq, grep, log shippers).

**Independent Test**: Write events across multiple days, verify each line is valid JSON,
verify directory layout and naming convention.

### Tests for User Story 4 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T058 [P] [US4] Add failing unit test verifying each written line is self-contained parseable JSON in pkg/audit/format_test.go
- [X] T059 [P] [US4] Add failing unit test verifying file naming convention (date + sequence identifiers) in pkg/audit/format_test.go
- [X] T060 [US4] Add failing system test: write events, run jq and grep inside container to verify format and layout in tests/system/us4_format_test.go

### Implementation for User Story 4

- [X] T061 [US4] Verify and harden JSON Lines output: ensure no trailing commas, no multi-line objects, newline termination in pkg/audit/writer.go
- [X] T062 [US4] Verify directory layout: configurable output dir, flat structure with dated files in pkg/audit/writer.go

**Checkpoint**: US4 complete — all files parseable by jq/grep, naming convention documented and verified.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Deployment, build validation, and documentation

- [X] T063 [P] Create multi-stage Dockerfile for client-auditor binary in Dockerfile
- [X] T064 [P] Create Kustomize base manifests (Deployment, Service, PVC, ConfigMap) in deploy/kustomize/base/
- [X] T065 Verify all Make targets pass: make all (fmt, lint, test, build) in Makefile
- [X] T066 Verify make test-unit, make test-system, make vulncheck pass individually
- [X] T067 Run quickstart.md validation: build, run, curl endpoints, verify output
- [X] T068 Final code review: verify no silenced errors (FR-017), all edge cases from spec handled

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Setup — BLOCKS all user stories
- **US1 (Phase 3)**: Depends on Foundational — core writer implementation
- **US5 (Phase 4)**: Depends on US1 — verifies concurrent safety of existing writer
- **US2 (Phase 5)**: Depends on Foundational — HTTP layer uses Auditor interface (can start in parallel with US1 for handler unit tests with mock Auditor; system test needs US1)
- **US3 (Phase 6)**: Depends on US1 — rotation extends the file writer
- **US4 (Phase 7)**: Depends on US1 — format verification needs working writer
- **Polish (Phase 8)**: Depends on all user stories complete

### User Story Dependencies

- **US1 (P1)**: Can start after Foundational — no story dependencies. 🎯 MVP
- **US5 (P1)**: Depends on US1 writer existing. Verifies concurrent correctness.
- **US2 (P2)**: Handler unit tests can start after Foundational (mock Auditor). System test needs US1.
- **US3 (P2)**: Depends on US1 writer for rotation logic.
- **US4 (P3)**: Depends on US1 writer for format verification.

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Domain types before writer logic
- Writer before HTTP transport
- Core implementation before observability
- Story complete before moving to next priority

### Parallel Opportunities

- T003, T004, T005, T006 can all run in parallel (different files)
- T007, T008, T009, T010 can all run in parallel (different files)
- All test tasks marked [P] within a story can run in parallel
- US2 handler unit tests (T038–T040) can start in parallel with US1 implementation (using mock Auditor)
- T063, T064 can run in parallel (Dockerfile vs Kustomize)

---

## Parallel Example: User Story 1

```bash
# Launch all failing tests for US1 together:
Task: "T016 [US1] Add failing unit test for FileWriter.Write single event in pkg/audit/writer_test.go"
Task: "T017 [US1] Add failing unit test for FileWriter.Write with invalid event in pkg/audit/writer_test.go"
Task: "T018 [US1] Add failing unit test for FileWriter.WriteBatch in pkg/audit/writer_test.go"
Task: "T019 [US1] Add failing unit test for UUID v4 generation in pkg/audit/writer_test.go"
Task: "T020 [US1] Add failing unit test for JSON Lines output format in pkg/audit/writer_test.go"
Task: "T021 [US1] Add failing unit test for fsync-per-event default in pkg/audit/writer_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1 (Go library write)
4. **STOP and VALIDATE**: Go library writes events, generates UUIDs, persists JSON Lines
5. Can demo library usage at this point

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. US1 (Go library) → Test independently → **MVP!**
3. US5 (concurrent safety) → Verify correctness under load
4. US2 (HTTP API) → External services can participate
5. US3 (rotation) → Operational readiness
6. US4 (format review) → Incident response readiness
7. Polish → Deployment-ready with all quality gates green

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: US1 (writer core) → then US5 (concurrent safety)
   - Developer B: US2 handler unit tests (mock Auditor) → then US2 system test after US1 completes
   - Developer C: US3 rotation tests (mock writer) → then US3 implementation after US1 completes
3. Developer D: US4 (after US1 is complete)
4. All converge on Polish phase

---

## Task Summary

| Phase       | Story | Tasks | Parallel |
|-------------|-------|-------|----------|
| Setup       | —     | 6     | 4        |
| Foundational| —     | 9     | 4        |
| US1 (P1)    | US1   | 16    | 6        |
| US5 (P1)    | US5   | 6     | 2        |
| US2 (P2)    | US2   | 12    | 3        |
| US3 (P2)    | US3   | 8     | 3        |
| US4 (P3)    | US4   | 5     | 2        |
| Polish      | —     | 6     | 2        |
| **Total**   |       | **68**| **26**   |

---

## Notes

- [P] tasks = different files, no dependencies on incomplete tasks
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable
- Tests fail before implementing (Constitution §I: TDD)
- Observability (logs, metrics, traces) is included per story, not deferred to polish
- Go race detector (-race) must pass for all tests
- Commit after each task or logical group with `Co-Authored-By: Paperclip <noreply@paperclip.ing>`
