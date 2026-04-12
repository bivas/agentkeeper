# Implementation Plan: Client Auditor

**Branch**: `001-client-auditor` | **Date**: 2026-04-12 | **Spec**: `specs/001-client-auditor/spec.md`
**Input**: Feature specification from `specs/001-client-auditor/spec.md`

## Summary

Build the client-auditor service: a Go library and thin HTTP wrapper for durable,
append-only audit event persistence in JSON Lines format. The design follows a
library-first architecture (FR-019) where internal Agentkeeper services import the
Go SDK directly (`pkg/audit`) and external/non-Go services use a JSON HTTP API.
File rotation by day boundary and size threshold, concurrent write safety for 50+
writers, per-event fsync by default, and Kubernetes deployment with PVC storage.

## Technical Context

**Language/Version**: Go 1.24+ (latest stable per constitution)
**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (event IDs)
**Storage**: Local filesystem — append-only JSON Lines files on PVC-backed volumes
**Testing**: Go `testing` + testify for unit tests; Testcontainers for system tests
**Target Platform**: Linux containers on Kubernetes with PersistentVolumeClaim storage
**Project Type**: Go library (`pkg/audit`) + Go microservice (`cmd/client-auditor`)
**Performance Goals**: Sub-millisecond enqueue latency (FR SC-001); 50+ concurrent writers with zero loss (FR-008, SC-003)
**Constraints**: Per-event fsync default (Board Q-4); no app-level auth (Board Q-1); 503 on disk full (Board Q-5); max 1000 events per batch (FR-015)
**Scale/Scope**: Single service, ~15 Go source files, 3 HTTP endpoints, 5 user stories, 20 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (§III)**: ✅ PASS. Four distinct layers:
  - **Domain**: `pkg/audit/` — event types, validation, sanitization, `Auditor` interface
  - **Infrastructure**: `internal/auditor/writer/` — `FileWriter` implementing `Auditor`
  - **Transport**: `internal/auditor/transport/http/` — HTTP handlers, routing, middleware
  - **Application**: `cmd/client-auditor/` — wiring, config loading, lifecycle
  Business rules (validation, sanitization) never appear in HTTP handlers or file I/O.

- **Simplest design (§II)**: ✅ PASS. Single writer goroutine with mutex — no WAL, no
  message queue, no database. `chi` router for 3 endpoints — no framework overhead.
  File rotation is post-write check, not a separate daemon. No speculative abstractions.

- **Interface seams at meaningful boundaries (§IV)**: ✅ PASS. One interface: `Auditor`.
  Used for: (a) testability — mock writer in HTTP handler tests, (b) future extensibility —
  the spec notes the interface enables database backends later. No other interfaces
  introduced speculatively.

- **Security, errors, observability (§V)**: ✅ PASS.
  - Auth deferred to service mesh (Board Q-1, FR-010) — documented, not silently omitted
  - Metadata sanitization strips sensitive keys (FR-013)
  - All errors handled explicitly (FR-017) — no silent drops
  - Structured logging via zap (FR-018)
  - OpenTelemetry metrics and traces on write path and HTTP endpoints (FR-018)
  - Health endpoint exposes writer state (FR-012)

- **TDD execution order (§I)**: ✅ PASS. Plan follows test-first order:
  1. Domain types and validation (unit tests first)
  2. Writer mechanics (unit tests for write, rotation, fsync)
  3. HTTP handlers (unit tests with mock Auditor)
  4. System tests per user story (Testcontainers)

- **Required toolchain (constitution Technical Standards)**: ✅ PASS. All mandated tools
  included: cobra (CLI, future use — binary uses viper for config), viper, zap,
  OpenTelemetry, testing + testify, golangci-lint, gofmt, goimports. All required make
  targets planned.

## Project Structure

### Documentation (this feature)

```text
specs/001-client-auditor/
├── plan.md              # This file
├── research.md          # Phase 0 output — technology decisions
├── data-model.md        # Phase 1 output — entity definitions
├── quickstart.md        # Phase 1 output — build and usage guide
├── contracts/
│   ├── http-api.md      # Phase 1 output — HTTP endpoint contracts
│   └── go-sdk.md        # Phase 1 output — Go library interface contracts
└── tasks.md             # Phase 2 output (created by /speckit-tasks)
```

### Source Code (repository root)

```text
go.mod
go.sum
Makefile
config.yaml                       # Default configuration

pkg/
└── audit/                         # Public Go SDK (importable library)
    ├── auditor.go                 # Auditor interface, Config, constructor
    ├── event.go                   # Event, Actor, Target, Result, Source types
    ├── validation.go              # Schema validation logic
    ├── sanitize.go                # Metadata sanitization
    ├── errors.go                  # Sentinel errors (ValidationError, ErrBatchTooLarge, etc.)
    ├── health.go                  # HealthStatus type
    └── writer.go                  # FileWriter implementation (Auditor interface)

internal/
└── auditor/
    ├── transport/
    │   └── http/
    │       ├── handler.go         # Event ingestion handlers (single + batch)
    │       ├── health.go          # /healthz handler
    │       ├── routes.go          # Router setup with chi
    │       ├── middleware.go      # Request logging, metrics, panic recovery
    │       └── response.go        # Shared response helpers
    └── config/
        └── config.go              # Viper-based configuration loading

cmd/
└── client-auditor/
    └── main.go                    # Binary entry point: config → auditor → server → lifecycle

deploy/
└── kustomize/
    └── base/
        ├── kustomization.yaml
        ├── deployment.yaml
        ├── service.yaml
        ├── configmap.yaml
        └── pvc.yaml

tests/
└── system/
    ├── auditor_test.go            # System tests using Testcontainers
    └── testdata/                   # Test fixtures
```

**Structure Decision**: Library-first monorepo layout per FR-019. `pkg/audit/` is the
public API surface — all event types, validation, the `Auditor` interface, and the
`FileWriter` implementation live here so any Go service can import and use them directly.
The HTTP transport in `internal/` is a thin adapter that delegates to the `Auditor`
interface. The `FileWriter` lives in `pkg/` (not `internal/`) because internal services
need direct access without the HTTP hop.

## Requirement Traceability

| Req    | Component                | Design Element                                         |
|--------|--------------------------|--------------------------------------------------------|
| FR-001 | `pkg/audit/auditor.go`   | `Auditor.Write` + `Auditor.WriteBatch` interface       |
| FR-002 | `internal/.../handler.go`| HTTP handlers delegating to `Auditor` interface        |
| FR-003 | `pkg/audit/validation.go`| `Validate(Event)` with structured per-field errors     |
| FR-004 | `pkg/audit/writer.go`    | UUID v4 generated on acceptance in `FileWriter.Write`  |
| FR-005 | `pkg/audit/writer.go`    | `json.Encoder` writing one event per `\n`-delimited line |
| FR-006 | `pkg/audit/writer.go`    | Post-write rotation check: day boundary + size threshold |
| FR-007 | `pkg/audit/writer.go`    | `audit-YYYYMMDD-NNNN.jsonl` naming in configured dir   |
| FR-008 | `pkg/audit/writer.go`    | Mutex-serialized writes; concurrent callers block on lock |
| FR-009 | `pkg/audit/writer.go`    | `fsync` after write (default); configurable batch interval |
| FR-010 | (no code)                | No auth middleware. Documented as deferred (Board Q-1) |
| FR-011 | `pkg/audit/writer.go`    | Writer detects disk-full, sets unhealthy; HTTP returns 503 |
| FR-012 | `internal/.../health.go` | `/healthz` endpoint reads `Auditor.Health()`           |
| FR-013 | `pkg/audit/sanitize.go`  | Key-pattern matching + `[REDACTED]` replacement + zap warn |
| FR-014 | `pkg/audit/writer.go`    | `WriteBatch` iterates events, collects per-event results |
| FR-015 | `internal/.../handler.go`| Batch handler rejects >1000 events before processing   |
| FR-016 | `cmd/.../main.go`        | `signal.NotifyContext` + `Auditor.Close(ctx)` with timeout |
| FR-017 | All files                | No silenced errors anywhere; constitution §V enforced  |
| FR-018 | `internal/.../middleware.go`, `pkg/audit/writer.go` | zap structured logs + OTel spans/metrics |
| FR-019 | Architecture             | Library in `pkg/audit/`, thin HTTP wrapper in `internal/` |
| FR-020 | `deploy/kustomize/`      | Deployment, Service, PVC, ConfigMap manifests          |

## Board Decision Compliance

| Decision | Requirement | Implementation                                          |
|----------|-------------|---------------------------------------------------------|
| Q-1      | FR-010      | No auth middleware. Service mesh handles authentication. |
| Q-4      | FR-009      | `FsyncPerEvent: true` as default in `Config`. Batch fsync opt-in via `BatchFsyncInterval`. |
| Q-5      | FR-011      | Writer checks for write errors (including ENOSPC). On failure: sets internal `healthy=false`, `Health()` returns unhealthy, HTTP returns 503. K8s restartPolicy handles recovery. |

## User Story Coverage

| Story | Description                    | Unit Tests                              | System Test                              |
|-------|--------------------------------|-----------------------------------------|------------------------------------------|
| US-1  | Go library audit emission      | Validation, write, batch, ID generation | TC: binary + Go lib → verify files       |
| US-2  | HTTP API ingestion             | Handler tests with mock Auditor         | TC: HTTP POST → verify files             |
| US-3  | Rotation config                | Rotation by day, by size, combined      | TC: small max size → verify rotation     |
| US-4  | File format review             | JSON Lines format, naming convention    | TC: jq/grep verification in container    |
| US-5  | Concurrent write safety        | 50+ goroutine writer test               | TC: 50+ concurrent → verify completeness |

## Implementation Order (TDD)

The implementation follows test-first order per Constitution §I. Each phase writes
failing tests first, then implementation to make them pass.

### Phase 1: Foundation — Domain Types and Validation
1. Define `Event`, `Actor`, `Target`, `Result`, `Source` types
2. Write validation unit tests (all valid/invalid cases from spec)
3. Implement `Validate()` function
4. Write sanitization unit tests
5. Implement `Sanitize()` function
6. Define `Auditor` interface, `Config`, error types

### Phase 2: Core — File Writer
1. Write unit tests for single event write (happy path, validation failure)
2. Implement `FileWriter.Write` with JSON Lines output
3. Write unit tests for UUID generation
4. Write unit tests for fsync behavior
5. Write unit tests for batch write with partial success
6. Implement `FileWriter.WriteBatch`
7. Write unit tests for file rotation (day boundary, size, combined)
8. Implement rotation logic
9. Write unit tests for concurrent writes (50+ goroutines)
10. Verify concurrent safety with race detector

### Phase 3: Transport — HTTP API
1. Write handler unit tests with mock `Auditor`
2. Implement single event handler (`POST /v1/events`)
3. Implement batch handler (`POST /v1/events/batch`)
4. Implement health handler (`GET /healthz`)
5. Wire middleware (logging, metrics, panic recovery)
6. Write middleware unit tests

### Phase 4: Application — Wiring and Config
1. Implement viper-based config loading
2. Implement `main.go` — config → auditor → HTTP server → signal handling
3. Implement graceful shutdown with drain timeout

### Phase 5: Deployment — Kubernetes Manifests
1. Create Dockerfile (multi-stage build)
2. Create Kustomize base manifests (Deployment, Service, PVC, ConfigMap)

### Phase 6: System Tests
1. US-1 system test: Go library writes → verify output files
2. US-2 system test: HTTP POST → verify output files
3. US-3 system test: small max file size → verify rotation
4. US-4 system test: jq/grep verification of JSON Lines format
5. US-5 system test: 50+ concurrent writers → verify completeness

### Phase 7: Build and Quality
1. Create Makefile with all required targets
2. Create go.mod with dependencies
3. golangci-lint configuration
4. Verify all make targets pass

## Observability Design

**Structured logs (zap)**:
- Event write: `audit.event.written` (info) with event ID, file name
- Validation failure: `audit.event.validation_failed` (warn) with field details
- Sanitization: `audit.event.sanitized` (warn) with redacted key names
- Rotation: `audit.file.rotated` (info) with old/new file names
- Writer error: `audit.writer.error` (error) with error details
- Disk full: `audit.writer.disk_full` (error)

**Metrics (OpenTelemetry)**:
- `audit_events_written_total` (counter) — by status (accepted/rejected)
- `audit_events_batch_size` (histogram) — batch sizes
- `audit_write_duration_seconds` (histogram) — write latency
- `audit_file_size_bytes` (gauge) — current file size
- `audit_file_rotations_total` (counter) — rotation count

**Traces (OpenTelemetry)**:
- Span per HTTP request (handler level)
- Span per write operation (writer level)
- Span per batch (wrapping individual write spans)

## Complexity Tracking

No constitution violations requiring justification. The design uses the simplest
approach for each concern:
- Single mutex for concurrency (no channels, no lock-free)
- Post-write rotation check (no background timer)
- `encoding/json` for serialization (no custom codec)
- `chi` for routing (stdlib-compatible, minimal)
- Single `Auditor` interface (no speculative abstractions)

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ TDD order explicit in each phase. System tests per user story.
- **§II Simple Design**: ✅ No unnecessary abstractions identified.
- **§III Layer Boundaries**: ✅ Domain (`pkg/audit`), Infrastructure (`writer.go`),
  Transport (`internal/.../http`), Application (`cmd/`) clearly separated.
- **§IV Interface-Driven**: ✅ Single `Auditor` interface at the architectural seam
  between library and transport. No speculative interfaces.
- **§V Security/Errors/Observability**: ✅ Sanitization, explicit error handling,
  structured logs, metrics, traces all designed.
