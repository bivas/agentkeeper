# Implementation Plan: Filterable Session List

**Branch**: `014-sessions-list-endpoint` | **Date**: 2026-06-21 | **Spec**: `specs/014-sessions-list-endpoint/spec.md`

**Input**: Feature specification from `specs/014-sessions-list-endpoint/spec.md` (GitHub issue #23, PRD ref FR-121, chunk 7.1)

## Summary

Add a read-only `GET /v1/sessions` endpoint to the existing `session-manager`
service that returns a filterable, cursor-paginated list of sessions. The
endpoint requires a time-range filter (max 7-day window), optionally filters by
a single `client_id` and by one or more session statuses (`active`, `expired`,
`revoked`), and returns results in a stable default order of `client_id ASC,
created_at DESC` (with `id ASC` as a deterministic tiebreaker) to power the
Operator Dashboard's grouped-by-client Sessions view. Pagination uses **keyset
(cursor) pagination** so per-request work is bounded by page size, independent
of total session count (SC-005). The feature extends the existing layered
session module (`internal/session/{domain,service,postgres,transport/http}`),
adds one PostgreSQL index migration, and introduces no new service, datastore,
or external dependency.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution)

**Primary Dependencies**: chi (HTTP router), pgx/v5 + pgxpool (PostgreSQL),
golang-migrate/v4 (migrations), viper (config), zap (logging), OpenTelemetry SDK
(metrics/traces), google/uuid (IDs), testify (assertions), Testcontainers-go
(system tests). No new external dependency; cursor encoding uses Go stdlib
`encoding/base64` + `encoding/json`.

**Storage**: PostgreSQL 16+ — existing `sessions` table in the session-manager
database. One new index migration (`003_sessions_list_index`); no schema change
to existing columns.

**Testing**: Go `testing` + testify for unit tests; Testcontainers with
PostgreSQL for repository unit tests and per-story system tests.

**Target Platform**: Linux containers on Kubernetes.

**Project Type**: Single-endpoint addition to an existing Go microservice
(session-manager), spanning its domain, service, infrastructure, and transport
layers.

**Performance Goals**: Per-page latency bounded by page size via keyset
pagination over a composite index `(client_id, created_at DESC, id)`. Default
page size 50, maximum 200. Memory per request proportional to page size, not to
total session count (SC-005).

**Constraints**: Time range mandatory and capped at 7 days (FR-002/FR-003) to
bound query cost. Stable, deterministic ordering across page boundaries with no
gaps or duplicates (FR-008). Malformed cursor rejected with a clear 400
(FR-011). Read-only — no session state is mutated.

**Scale/Scope**: 1 new HTTP endpoint, 1 route registration, ~3 new domain types
(filter/cursor/page) + validation, 1 repository method, 1 service method, 1
cursor codec, 1 index migration, 3 user stories, 11 functional requirements, 5
success criteria. ~10 new/edited Go source files plus 3 system-test files.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **§I Test-First Delivery**: ✅ PASS. TDD order is explicit in `tasks.md`:
  domain filter/cursor validation tests → cursor-codec tests → repository tests
  (Testcontainers) → service tests (mock repo) → handler tests (mock service),
  each written and failing before implementation. Each of the 3 user stories
  gets at least one Testcontainers-backed system test
  (`tests/system/us7…us9_*`).

- **§II Simple, Production-Grade Design**: ✅ PASS. Keyset pagination is the
  simplest design that satisfies the bounded-cost success criterion (SC-005)
  and the stable-paging requirement (FR-008); offset pagination was rejected
  (see `research.md` R1). The endpoint reuses the existing handler/service/repo
  pattern and the existing router middleware stack — no new abstraction, no new
  service, no new datastore. Exactly one new index is added, justified by the
  default ordering + keyset predicate.

- **§III Explicit Layer Boundaries**: ✅ PASS. Responsibilities are split across
  the existing four layers:
  - **Domain** (`domain/session_list.go`): `SessionFilter`, `SessionCursor`,
    `SessionPage` value types + business validation (time-range required, ≤7
    days, valid statuses, page-size bounds). 7-day cap and default ordering live
    here, never in the handler.
  - **Service** (`service/session_service.go`): orchestration, metrics, logs,
    and trace span for the list operation.
  - **Infrastructure** (`postgres/session_repo.go`): dynamic parameterized SQL
    with the keyset predicate and composite-index ordering.
  - **Transport** (`transport/http/session_list_handler.go` + `cursor.go`):
    query-string parsing and opaque-cursor encode/decode (wire concern only).

- **§IV Interface-Driven Composition**: ✅ PASS. The feature extends the two
  existing seams — `domain.SessionRepository` (add `List`) and
  `domain.SessionService` (add `List`) — rather than inventing new interfaces.
  The cursor codec is a pair of pure functions, not a speculative interface. The
  existing test mocks for these interfaces are updated to satisfy the new
  methods (a required foundational task).

- **§V Security, Errors, and Observability**: ✅ PASS. Mandatory time range
  bounds query cost (a denial-of-service guard). All input is validated and all
  failures map to explicit error responses (missing/oversized range, invalid
  client UUID, unknown status, malformed cursor → 400). No silent failures. The
  service emits OTel metrics (`session_list_total`,
  `session_list_duration_seconds`), a trace span (`session.list`), and
  structured zap logs. No audit event is emitted: listing is a read-only
  enumeration, consistent with the existing `GET /v1/sessions/{id}` (`Get`) path
  which also does not audit (see `research.md` R9).

- **Required toolchain (Technical Standards)**: ✅ PASS. Uses chi, viper, zap,
  OpenTelemetry, testing + testify, pgx, golang-migrate. All standard make
  targets (`fmt`, `lint`, `test-unit`, `test-system`, `vulncheck`, `build`)
  apply unchanged. Deployable on Kubernetes with no new config required (page
  size uses constants; the 7-day cap is a fixed business rule).

**Result**: PASS — no violations. Complexity Tracking table intentionally empty.

## Project Structure

### Documentation (this feature)

```text
specs/014-sessions-list-endpoint/
├── plan.md                               # This file (/speckit-plan output)
├── research.md                           # Phase 0 — decisions & rationale
├── data-model.md                         # Phase 1 — entities, filter, cursor, page, index
├── quickstart.md                         # Phase 1 — build & validation guide
├── contracts/
│   └── session-list-api.md               # Phase 1 — GET /v1/sessions contract
├── checklists/
│   └── requirements.md                   # Pre-existing spec quality checklist
├── spec.md                               # Feature specification (pre-existing)
└── tasks.md                              # Phase 2 (created by /speckit-tasks)
```

### Source Code (repository root)

```text
internal/session/
├── domain/
│   ├── session_list.go                   # NEW: SessionFilter, SessionCursor, SessionPage,
│   │                                      #      list constants, Validate() rules
│   ├── session_list_test.go              # NEW: filter validation unit tests
│   ├── repository.go                     # EDIT: + List(ctx, SessionFilter) on SessionRepository
│   └── service.go                        # EDIT: + List(ctx, SessionFilter) on SessionService
├── service/
│   ├── session_service.go                # EDIT: + List() method, + list metrics in constructor
│   └── session_list_service_test.go      # NEW: service List() unit tests (mock repo)
├── postgres/
│   ├── session_repo.go                   # EDIT: + List() dynamic keyset SQL
│   ├── session_list_repo_test.go         # NEW: repo List() tests (Testcontainers)
│   └── migrations/
│       ├── 003_sessions_list_index.up.sql    # NEW: composite index (client_id, created_at DESC, id)
│       └── 003_sessions_list_index.down.sql  # NEW: DROP INDEX
└── transport/http/
    ├── session_list_handler.go           # NEW: ListSessions handler + request/response DTOs
    ├── session_list_handler_test.go      # NEW: handler unit tests (mock service)
    ├── cursor.go                         # NEW: opaque cursor encode/decode (wire format)
    ├── cursor_test.go                    # NEW: cursor codec round-trip + malformed-input tests
    ├── routes.go                         # EDIT: register GET /v1/sessions
    └── mock_test.go                      # EDIT: mock SessionService implements List()

tests/system/
├── session_helpers_test.go              # EDIT: + seedSession() + listSessions() helpers
├── us7_session_list_pagination_test.go  # NEW: US1 — enumerate + cursor pagination
├── us8_session_list_grouping_test.go    # NEW: US2 — default client-grouped ordering
└── us9_session_list_filter_test.go      # NEW: US3 — client + status + time-range filters
```

**Structure Decision**: Single-service feature following the established
session-manager layered pattern. New list-specific types and logic are placed in
dedicated `*_list*` files to keep existing files (`session.go`,
`session_service.go`, `session_repo.go`) focused and to minimize churn in
heavily-tested files. The two existing repository/service interfaces are
extended in place (their concrete implementations and test mocks are updated
accordingly). No new package, microservice, or external dependency.

## Requirement Traceability

| Req    | Component                                                        | Design Element                                                                 |
|--------|------------------------------------------------------------------|--------------------------------------------------------------------------------|
| FR-001 | `transport/http/session_list_handler.go`, `routes.go`            | `GET /v1/sessions` registered and handled                                      |
| FR-002 | `domain/session_list.go` (`SessionFilter.Validate`)              | `start`+`end` required; missing → validation error                             |
| FR-003 | `domain/session_list.go` (`MaxListWindow = 7*24h`)               | `end-start > 7d` → validation error                                            |
| FR-004 | `domain/session_list.go`, `postgres/session_repo.go`             | optional `ClientID`; `AND client_id = $n` when set                             |
| FR-005 | `domain/session_list.go`, `postgres/session_repo.go`             | `[]SessionStatus`; `AND status = ANY($n::text[])`; matches any selected value  |
| FR-006 | `postgres/session_repo.go`, `transport/http/cursor.go`           | fetch `limit+1`; emit `nextCursor`; empty string when no further results       |
| FR-007 | `postgres/session_repo.go`                                       | `ORDER BY client_id ASC, created_at DESC, id ASC`                              |
| FR-008 | `domain/session_list.go` (`SessionCursor`), `session_repo.go`    | keyset predicate over `(client_id, created_at, id)` → no gaps/dupes            |
| FR-009 | `service/session_service.go`, `session_list_handler.go`          | no matches → empty `sessions` + empty `nextCursor` + 200                       |
| FR-010 | `transport/http/routes.go`                                       | route mounted under existing RequestID/Logging/PanicRecovery/otelhttp stack    |
| FR-011 | `transport/http/cursor.go`, `session_list_handler.go`            | undecodable cursor → `validation_failed` 400                                   |
| SC-001 | `us7_session_list_pagination_test.go`                            | follow cursor across pages; every session appears exactly once                 |
| SC-002 | `us8_session_list_grouping_test.go`                              | client-grouped, newest-first ordering verified across page boundaries          |
| SC-003 | `us9_session_list_filter_test.go`, handler tests                 | missing range / >7d range → 400, no data returned                              |
| SC-004 | `us9_session_list_filter_test.go`                                | client and/or status filters return only matching sessions                     |
| SC-005 | `session_list_repo_test.go` (T010), `postgres/session_repo.go` + `003_sessions_list_index` | keyset + composite index → page bounded by `limit`; repo test asserts each page ≤ `limit` (≤ `limit+1` rows fetched) regardless of dataset size, plus an optional `EXPLAIN` index-usage check |

> **Note — `time_range` realization**: The spec's required time-range filter
> (FR-002) is realized on the wire as two parameters, `start` and `end`; the
> 7-day cap (FR-003) applies to the `end - start` window. There is no separate
> `time_range` parameter. See `contracts/session-list-api.md`.

## User Story Coverage

| Story | Description                              | Unit Tests                                                            | System Test                                                                      |
|-------|------------------------------------------|-----------------------------------------------------------------------|----------------------------------------------------------------------------------|
| US1   | Enumerate sessions w/ cursor pagination  | filter validation, cursor codec, repo paging, service, handler        | `us7_session_list_pagination_test.go`: seed > 1 page → follow cursor → all once  |
| US2   | Default client-grouped ordering          | repo ordering test, handler ordering assertion                        | `us8_session_list_grouping_test.go`: multi-client seed → verify order across pages |
| US3   | Filter by client and/or status           | repo filter tests, service filter passthrough, handler param parsing  | `us9_session_list_filter_test.go`: client/status/range combinations              |

## Edge Case Coverage

| Edge Case (from spec)                                        | Design Decision                                                                                          | Test Coverage                                  |
|--------------------------------------------------------------|---------------------------------------------------------------------------------------------------------|------------------------------------------------|
| Time range exceeds 7-day maximum                             | `SessionFilter.Validate()` rejects with field error on `end`; handler → 400, no query run                | `session_list_test.go`, `us9_*`                |
| Time range absent                                            | both `start` and `end` required; missing either → 400 (FR-002)                                          | `session_list_test.go`, handler test, `us9_*`  |
| No sessions match filters                                    | repo returns empty slice; service returns empty page; handler → 200 `{sessions:[],nextCursor:""}`         | `session_list_repo_test.go`, `us9_*`           |
| Invalid / stale cursor                                       | `decodeCursor` returns error for non-base64 / non-JSON / wrong shape → 400 (FR-011); valid keyset self-contained so a structurally-valid cursor never errors | `cursor_test.go`, handler test                 |
| Equal `(client_id, created_at)` for two sessions             | `id ASC` deterministic tiebreaker in ORDER BY and keyset predicate                                       | `session_list_repo_test.go`, `us7_*`           |

## Observability Design

### Metrics (OpenTelemetry)

| Metric Name                       | Type      | Labels                          | When                          |
|-----------------------------------|-----------|---------------------------------|-------------------------------|
| `session_list_total`              | Counter   | `result` (success / error)      | every list invocation         |
| `session_list_duration_seconds`   | Histogram | —                               | wall-clock of list operation  |

### Trace Spans (OpenTelemetry)

| Span Name      | Parent        | Attributes                                                            |
|----------------|---------------|----------------------------------------------------------------------|
| `session.list` | HTTP request  | `has_client_filter`, `status_filter_count`, `page_size`, `returned`  |

### Structured Logs (zap)

| Event                    | Level | When                                              |
|--------------------------|-------|---------------------------------------------------|
| `session.list.success`   | Debug | list returned N rows                              |
| `session.list.failed`    | Error | repository/infrastructure error during list       |

No audit event (read-only enumeration; consistent with the existing `Get` path —
see `research.md` R9).

## Phases (TDD Implementation Order)

Each phase writes failing tests first, then the implementation to make them pass.

### Phase 1: Setup — Index Migration

1. `003_sessions_list_index.up.sql`: `CREATE INDEX idx_sessions_client_created
   ON sessions (client_id, created_at DESC, id);`
2. `003_sessions_list_index.down.sql`: `DROP INDEX IF EXISTS idx_sessions_client_created;`

### Phase 2: Foundational — Domain Types & Interface Extensions

1. Add `SessionFilter`, `SessionCursor`, `SessionPage` types + list constants
   (`DefaultPageSize=50`, `MaxPageSize=200`, `MaxListWindow=7*24h`) and
   `SessionFilter.Validate()` in `domain/session_list.go`. Unit tests first.
2. Add `List(ctx, SessionFilter) (*SessionPage, error)` to
   `domain.SessionRepository` and `domain.SessionService`.
3. Update existing test mocks (service-test repo mock, handler `mock_test.go`)
   to implement the new interface methods so the packages compile. **Blocking
   prerequisite** for all stories.

### Phase 3: US1 — Enumerate + Cursor Pagination (P1) 🎯 MVP

Cursor codec (`cursor.go`) + tests → repository `List` with keyset paging
(`limit+1`) + Testcontainers tests → service `List` + metrics/trace/logs + tests
→ `ListSessions` handler + DTOs + tests → route registration → US1 system test.

### Phase 4: US2 — Default Client-Grouped Ordering (P1)

Repository ordering already implemented in Phase 3; add explicit ordering unit
tests (repo + handler) and the US2 system test verifying stable order across
pages.

### Phase 5: US3 — Filter by Client and/or Status (P2)

Filter parsing already wired in Phase 3; add focused unit tests for
client/status/range combinations and the US3 system test.

### Phase 6: Polish & Cross-Cutting

`make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`;
run `quickstart.md`; cross-reference all FRs/SCs; update docs if needed.

## Post-Design Constitution Re-Check

- **§I**: ✅ Tests precede implementation in every phase; each story has a
  Testcontainers system test.
- **§II**: ✅ No new abstraction beyond the keyset cursor and one index, both
  justified against SC-005/FR-008. No new service/datastore.
- **§III**: ✅ Domain (validation/ordering rules), service (orchestration/
  observability), infrastructure (SQL), transport (wire/cursor) cleanly
  separated.
- **§IV**: ✅ Extends existing `SessionRepository`/`SessionService` seams; no
  speculative interface; mocks updated.
- **§V**: ✅ Mandatory bounded time range, explicit validation/error mapping,
  metrics+traces+logs, no silent failures, no dropped audit (read-only path).

**Result**: PASS — design is consistent with the constitution.

## Complexity Tracking

> No constitution violations identified; no complexity to justify.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|--------------------------------------|
| —         | —          | —                                    |
