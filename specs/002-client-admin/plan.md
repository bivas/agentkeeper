# Implementation Plan: Client Admin Service

**Branch**: `002-client-admin` | **Date**: 2026-04-13 | **Spec**: `specs/002-client-admin/spec.md`
**Input**: Feature specification from `specs/002-client-admin/spec.md`

## Summary

Build the client-admin service: a Go microservice providing client registration,
role management, path authorization rule management, and a fast authorization check
API for secret-broker consumption. PostgreSQL-backed persistence with versioned
migrations, in-memory authorization cache with 30s TTL and explicit invalidation,
best-effort audit event emission via the existing `pkg/audit` Go SDK, and
Kubernetes deployment with Kustomize. The design follows the same layered
architecture established by 001-client-auditor.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod; latest stable per constitution)
**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission)
**Storage**: PostgreSQL 18+ with 4 tables (clients, roles, client_roles, path_rules)
**Testing**: Go `testing` + testify for unit tests; Testcontainers with PostgreSQL module for system tests
**Target Platform**: Linux containers on Kubernetes
**Project Type**: Go microservice (`cmd/client-admin`) consuming `pkg/audit` library
**Performance Goals**: Authorization check <10ms p99 when cached (SC-002)
**Constraints**: Single replica per environment; in-memory cache (not distributed)
**Scale/Scope**: Single service, ~25 Go source files, 12 HTTP endpoints, 7 user stories, 26 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (§III)**: ✅ PASS. Four distinct layers:
  - **Domain**: `internal/admin/domain/` — entity types, validation, repository interfaces, service interfaces
  - **Infrastructure**: `internal/admin/postgres/` — PostgreSQL repository implementations; `internal/admin/cache/` — authorization cache
  - **Transport**: `internal/admin/transport/http/` — HTTP handlers, routing, middleware
  - **Application**: `cmd/client-admin/` — wiring, config loading, lifecycle
  Business rules (authorization evaluation, validation) never appear in HTTP handlers or database code.

- **Simplest design (§II)**: ✅ PASS. Direct pgxpool queries (no ORM). Simple map-based
  cache (no external cache library). Linear rule evaluation (no trie). Single `Authorizer`
  interface at the service layer. No speculative abstractions.

- **Interface seams at meaningful boundaries (§IV)**: ✅ PASS. Interfaces at:
  - `ClientRepository` — testability: mock DB in service tests
  - `RoleRepository` — testability: mock DB in service tests
  - `PathRuleRepository` — testability: mock DB in service tests
  - `Authorizer` — testability: mock in handler tests; substitution boundary for cache
  - `AuditEmitter` — testability: mock audit in service tests; decouples from pkg/audit
  No other interfaces introduced speculatively.

- **Security, errors, observability (§V)**: ✅ PASS.
  - Auth deferred to service mesh (Board Q-1, FR-026) — documented, not silently omitted
  - All errors handled explicitly (FR-019) — no silent drops
  - Fail-closed on DB failure: health probe → 503, K8s restarts pod (FR-018, Board Q-6)
  - Best-effort audit emission: log failure, increment metric, proceed (FR-016, Board Q-5)
  - Structured logging via zap (FR-020)
  - OpenTelemetry metrics and traces on all endpoints and DB operations (FR-020)
  - Authorization cache invalidation on path rule mutations (FR-014, Board Q-2)

- **TDD execution order (§I)**: ✅ PASS. Plan follows test-first order:
  1. Domain types and validation (unit tests first)
  2. Repository implementations (unit tests with test DB)
  3. Service layer with authorization logic (unit tests with mocks)
  4. HTTP handlers (unit tests with mock services)
  5. System tests per user story (Testcontainers)

- **Required toolchain (constitution Technical Standards)**: ✅ PASS. All mandated tools
  included: viper, zap, OpenTelemetry, testing + testify, golangci-lint, gofmt, goimports.
  All required make targets planned. Phase 14 migrates CLI from `flag` to `cobra` per
  constitution mandate. The service has no subcommands but uses cobra's root command
  pattern for flag parsing and help generation.

## Project Structure

### Documentation (this feature)

```text
specs/002-client-admin/
├── plan.md              # This file
├── research.md          # Phase 0 output — technology decisions
├── data-model.md        # Phase 1 output — entity definitions and PostgreSQL schema
├── quickstart.md        # Phase 1 output — build and usage guide
├── contracts/
│   └── http-api.md      # Phase 1 output — HTTP endpoint contracts
└── tasks.md             # Phase 2 output (created by /speckit-tasks)
```

### Source Code (repository root)

```text
go.mod                            # Updated with new dependencies (pgx, migrate, cobra)
go.sum
Makefile                          # Updated with client-admin build target
Dockerfile                        # Unified multi-binary Dockerfile (Phase 14)

internal/
└── admin/
    ├── domain/
    │   ├── client.go             # Client entity, ClientStatus, validation
    │   ├── role.go               # Role entity, validation
    │   ├── path_rule.go          # PathRule entity, PatternType, validation
    │   ├── errors.go             # Domain error types (ErrNotFound, ErrConflict, etc.)
    │   ├── repository.go         # ClientRepository, RoleRepository, PathRuleRepository interfaces
    │   └── service.go            # ClientService, RoleService, AuthorizationService interfaces
    ├── postgres/
    │   ├── client_repo.go        # ClientRepository PostgreSQL implementation
    │   ├── role_repo.go          # RoleRepository PostgreSQL implementation
    │   ├── path_rule_repo.go     # PathRuleRepository PostgreSQL implementation
    │   └── migrations/
    │       └── 001_initial.up.sql  # Schema creation with seed data
    │       └── 001_initial.down.sql
    ├── service/
    │   ├── client_service.go     # Client lifecycle: create, get, delete + audit emission
    │   ├── role_service.go       # Role CRUD: create, list, delete + audit emission
    │   ├── authorization_service.go  # Authorization evaluation with cache
    │   └── audit_emitter.go      # AuditEmitter interface + pkg/audit implementation
    ├── cache/
    │   └── authorization_cache.go  # In-memory cache: 30s TTL, explicit invalidation
    └── transport/
        └── http/
            ├── handler.go        # Request handlers for all endpoints
            ├── routes.go         # Router setup with chi
            ├── middleware.go     # Request logging, metrics, panic recovery
            ├── response.go       # Shared response/error helpers
            └── health.go         # /healthz handler with DB ping

cmd/
└── client-admin/
    └── main.go                   # Binary entrypoint: cobra root cmd → config → DB → repos → services → server

deploy/
└── kustomize/
    └── client-admin/
        └── base/
            ├── kustomization.yaml
            ├── deployment.yaml
            ├── service.yaml
            └── configmap.yaml

tests/
└── system/
    ├── admin_helpers_test.go     # Shared test helpers for client-admin system tests
    ├── us1_register_client_test.go
    ├── us2_path_rules_test.go
    ├── us3_authorization_test.go
    ├── us4_role_assignment_test.go
    ├── us5_role_crud_test.go
    ├── us6_remove_client_test.go
    └── us7_client_details_test.go
```

**Structure Decision**: Service-scoped internal package (`internal/admin/`) following
the same pattern as `internal/auditor/` from 001. Domain entities, repository interfaces,
and service interfaces live in `domain/`. PostgreSQL implementations in `postgres/`.
The `pkg/audit` library is consumed directly for audit emission — no new public
library is created since client-admin is a consuming service, not a library provider.

## Requirement Traceability

| Req    | Component                          | Design Element                                           |
|--------|------------------------------------|----------------------------------------------------------|
| FR-001 | `service/client_service.go`        | `Create()` generates UUID, persists client               |
| FR-002 | `postgres/client_repo.go`          | Partial unique index on `display_name WHERE status != 'deleted'` |
| FR-003 | `service/client_service.go`        | `Delete()` sets `deletedAt` and status `deleted`         |
| FR-004 | `service/client_service.go`        | `Get()` returns full profile with roles and path rules   |
| FR-005 | `postgres/role_repo.go`            | Role CRUD + seed roles in migration                      |
| FR-006 | `service/role_service.go`          | `Delete()` checks assignment count before deletion       |
| FR-007 | `service/client_service.go`        | `AssignRole()` with ON CONFLICT DO NOTHING (idempotent)  |
| FR-008 | `service/client_service.go`        | Status check before role assign / path rule grant        |
| FR-009 | `service/client_service.go`        | `GrantPathRule()` / `RevokePathRule()` + cache invalidation |
| FR-010 | `service/authorization_service.go` | Default-deny: no matching rule → denied                  |
| FR-011 | `service/authorization_service.go` | `CheckAuthorization()` returns decision + matching rule  |
| FR-012 | `service/authorization_service.go` | Exact match checked before prefix wildcard               |
| FR-013 | `service/authorization_service.go` | Status check: non-active → denied                        |
| FR-014 | `cache/authorization_cache.go`     | 30s TTL + explicit invalidation on mutations             |
| FR-015 | `service/audit_emitter.go`         | Emits events for all lifecycle operations                |
| FR-016 | `service/audit_emitter.go`         | Best-effort: log failure, increment metric, proceed      |
| FR-017 | `postgres/migrations/`             | golang-migrate with embedded SQL files                   |
| FR-018 | `transport/http/health.go`         | DB ping → 503 if unreachable; all endpoints return 503   |
| FR-019 | All files                          | No silenced errors; constitution §V enforced             |
| FR-020 | `transport/http/middleware.go`      | zap structured logs + OTel spans/metrics                 |
| FR-021 | Architecture                       | Domain/Infrastructure/Transport/Application separation   |
| FR-022 | `domain/client.go`                 | `suspended` in ClientStatus enum                         |
| FR-023 | `deploy/kustomize/client-admin/`   | Deployment, Service, ConfigMap manifests                  |
| FR-024 | `transport/http/health.go`         | `/healthz` endpoint with DB connectivity check           |
| FR-025 | `cmd/client-admin/main.go`         | Signal handling + graceful shutdown + connection close    |
| FR-026 | (no code)                          | No auth middleware; documented as deferred (Board Q-1)   |

## Board Decision Compliance

| Decision | Requirement | Implementation                                           |
|----------|-------------|----------------------------------------------------------|
| Q-1      | FR-026      | No auth middleware. Service mesh handles authentication.  |
| Q-2      | FR-014      | `AuthorizationCache` with 30s TTL + `Invalidate(clientID)` on path rule mutations. |
| Q-3      | FR-022      | `suspended` in `ClientStatus` enum and DB CHECK constraint. No suspend/unsuspend endpoints. |
| Q-4      | FR-005      | Full role CRUD: `POST /v1/roles`, `GET /v1/roles`, `DELETE /v1/roles/{roleId}`. |
| Q-5      | FR-016      | `AuditEmitter.Emit()` wraps `pkg/audit.Auditor.Write()`. On error: zap.Error log + OTel counter increment. Operation proceeds. |
| Q-6      | FR-018      | All handlers check DB health via pgxpool. On failure: return 503. `/healthz` reports unhealthy. K8s liveness probe restarts pod. |
| Q-7      | FR-009      | Path rules are client-level. `path_rules` table FK to `clients`. No role-based policy evaluation. |

## User Story Coverage

| Story | Description                     | Unit Tests                                        | System Test                                          |
|-------|---------------------------------|---------------------------------------------------|------------------------------------------------------|
| US-1  | Register a new client           | Validation, service create, handler, audit         | TC: POST /clients → verify DB + audit event          |
| US-2  | Manage path authorization rules | Grant/revoke service, cache invalidation           | TC: Grant rules, verify, revoke, verify audit        |
| US-3  | Check path authorization        | Exact/prefix/default-deny, cache hit/miss          | TC: Full auth flow with various path patterns        |
| US-4  | Assign and revoke roles         | Assign/revoke service, idempotent, audit           | TC: Assign, re-assign (idempotent), revoke, audit    |
| US-5  | Manage roles via API            | Create/list/delete, seed roles, FK protection      | TC: Seed roles exist, CRUD, delete protection        |
| US-6  | Remove a client                 | Soft-delete service, auth denied after delete      | TC: Delete, verify auth denied, verify retrievable   |
| US-7  | Retrieve client details         | Full profile with roles and rules                  | TC: Create + assign + grant → GET full profile       |

## Implementation Order (TDD)

The implementation follows test-first order per Constitution §I. Each phase writes
failing tests first, then implementation to make them pass.

### Phase 1: Foundation — Domain Types and Validation

1. Define `Client`, `ClientStatus`, validation rules
2. Write client validation unit tests (valid/invalid display names, status values)
3. Define `Role`, validation rules
4. Write role validation unit tests
5. Define `PathRule`, `PatternType`, pattern validation
6. Write path rule validation unit tests (exact, wildcard, invalid patterns)
7. Define domain error types (`ErrNotFound`, `ErrConflict`, `ErrClientNotActive`)
8. Define repository interfaces (`ClientRepository`, `RoleRepository`, `PathRuleRepository`)
9. Define service interfaces (`ClientService`, `RoleService`, `AuthorizationService`)
10. Define `AuditEmitter` interface

### Phase 2: Infrastructure — PostgreSQL Repositories

1. Create migration SQL files (schema + seed roles)
2. Write repository unit tests using Testcontainers PostgreSQL
3. Implement `ClientRepository` (create, get, get-with-profile, delete, check-name-unique)
4. Implement `RoleRepository` (create, get, list, delete, count-assignments)
5. Implement `PathRuleRepository` (grant, revoke, list-by-client, get)
6. Implement migration runner (golang-migrate with embedded SQL)

### Phase 3: Service — Business Logic and Cache

1. Write `AuthorizationCache` unit tests (TTL expiry, invalidation, concurrent access)
2. Implement `AuthorizationCache` (30s TTL, map + RWMutex, per-client invalidation)
3. Write `ClientService` unit tests with mock repositories and audit emitter
4. Implement `ClientService` (create, get, delete + audit emission)
5. Write `RoleService` unit tests with mock repositories
6. Implement `RoleService` (create, list, delete with FK check)
7. Write role assignment/revocation unit tests
8. Implement role assign/revoke on `ClientService` (idempotent assign, audit emission)
9. Write path rule grant/revoke unit tests with cache invalidation
10. Implement path rule grant/revoke on `ClientService` (cache invalidation, audit emission)
11. Write `AuthorizationService` unit tests (exact match, prefix, default-deny, cache hit/miss, non-active client)
12. Implement `AuthorizationService` (evaluation algorithm with cache)
13. Write `AuditEmitter` unit tests (success, failure with best-effort)
14. Implement `AuditEmitter` wrapping `pkg/audit.Auditor`

### Phase 4: Transport — HTTP API

1. Write handler unit tests with mock services
2. Implement client handlers (POST /clients, GET /clients/{id}, DELETE /clients/{id})
3. Implement role handlers (POST /roles, GET /roles, DELETE /roles/{id})
4. Implement role assignment handlers (POST /clients/{id}/roles, DELETE /clients/{id}/roles/{roleId})
5. Implement path rule handlers (POST /clients/{id}/path-rules, DELETE /clients/{id}/path-rules/{ruleId})
6. Implement authorization handler (POST /authorize)
7. Implement health handler (GET /healthz with DB ping)
8. Wire middleware (logging, metrics, panic recovery, request ID)
9. Write middleware unit tests

### Phase 5: Application — Wiring and Config

1. Define configuration struct (database, cache, audit, server, log sections)
2. Implement viper-based config loading with AGENTKEEPER_ env prefix
3. Implement `main.go`: config → pgxpool → migrate → repos → services → server → signal handling
4. Implement graceful shutdown: stop server → close services → close DB pool

### Phase 6: Deployment — Kubernetes Manifests

1. Create Dockerfile (multi-stage build)
2. Create Kustomize base manifests for client-admin (Deployment, Service, ConfigMap)
3. Update Makefile with client-admin build target

### Phase 7: System Tests

1. US-1 system test: Register client → verify DB state → verify audit event
2. US-2 system test: Grant/revoke path rules → verify → verify audit events
3. US-3 system test: Full authorization flow (exact, prefix, default-deny, non-active)
4. US-4 system test: Role assignment (assign, idempotent, revoke, non-active rejection)
5. US-5 system test: Role CRUD (seed roles, create, list, delete protection)
6. US-6 system test: Soft-delete → auth denied → still retrievable
7. US-7 system test: Full profile retrieval with roles and path rules

### Phase 8: Build and Quality

1. Update Makefile to include client-admin targets
2. Update go.mod with new dependencies (pgx, golang-migrate)
3. Verify all make targets pass (fmt, lint, test-unit, test-system, vulncheck)

### Phase 9: OTel Instrumentation & Code Review Fixes

**Source**: Code Reviewer findings report (AGE-69). Six findings (F1–F6) require
plan updates and new tasks. This phase is inserted after Phase 8 and must be
completed before the feature is eligible for ship.

**Rationale**: Constitution §V mandates that every service emits structured logs,
metrics, and traces. The initial implementation delivered the logging layer but
left all 9 planned metrics and all 4 trace categories unimplemented. Additionally,
the review found 5 correctness/security bugs (F2–F6) that must be fixed.

| Finding | Severity | Root Cause | Fix Scope |
|---------|----------|------------|-----------|
| F1 | **CRITICAL** | OTel providers never initialised; no metrics or traces anywhere | New: OTel provider setup, otelhttp middleware, service + repo instrumentation |
| F2 | **HIGH** | `AuditEmitter.Emit()` logs failure but never increments OTel counter | Modify: `service/audit_emitter.go` — add `admin_audit_emit_total` counter |
| F3 | **HIGH** | `us5_role_crud_test.go` omits audit event verification | Modify: `tests/system/us5_role_crud_test.go` — add audit assertions |
| F4 | MEDIUM | `writeServiceError` fallback returns 500 on DB errors instead of 503 | Modify: `transport/http/response.go` — detect pgx/DB errors → 503 |
| F5 | MEDIUM | `RevokePathRule` handler ignores `clientId` URL param | Modify: `transport/http/handler.go` + `service/client_service.go` — validate ownership |
| F6 | LOW | `writeJSON` discards `json.Encoder.Encode` error with `_ =` | Modify: `transport/http/response.go` — log encoding errors |

#### 9A — OTel Provider Setup (F1 prerequisite)

1. Add OTel SDK dependencies to `go.mod`: `go.opentelemetry.io/otel`,
   `go.opentelemetry.io/otel/metric`, `go.opentelemetry.io/otel/trace`,
   `go.opentelemetry.io/otel/sdk`, `go.opentelemetry.io/otel/sdk/metric`,
   `go.opentelemetry.io/otel/exporters/stdout/stdoutmetric`,
   `go.opentelemetry.io/otel/exporters/stdout/stdouttrace`,
   `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp`
2. Create `cmd/client-admin/otel.go`: initialise `MeterProvider` (OTLP or
   stdout exporter) and `TracerProvider` (OTLP or stdout exporter) using
   configuration from viper. Return shutdown function.
3. Wire providers in `main.go`: call OTel setup after config load, register
   global providers, defer shutdown. Pass `metric.Meter` and `trace.Tracer`
   to service and repository constructors.
4. Add `otelhttp.NewMiddleware` to the chi router for automatic HTTP
   request duration, request count, and active request metrics/traces.
   This covers `admin_http_request_duration_seconds` from the Observability
   Design.

#### 9B — Service-Layer Metrics & Traces (F1 + F2)

1. **AuditEmitter** (`service/audit_emitter.go`):
   - Accept `metric.Meter` and `trace.Tracer` in constructor
   - Create `admin_audit_emit_total` counter with `status` attribute
     (`success` | `failure`)
   - Increment on every `Emit()` call (success or failure path)
   - Add trace span `audit.emit` around the write call
   - **This also fixes F2**

2. **AuthorizationService** (`service/authorization_service.go`):
   - Accept `metric.Meter` and `trace.Tracer` in constructor
   - Create `admin_authz_decisions_total` counter (attrs: `result`, `reason`)
   - Create `admin_authz_duration_seconds` histogram
   - Create `admin_authz_cache_hits_total` and `admin_authz_cache_misses_total` counters
   - Record on every `CheckAuthorization()` call
   - Add trace span `authz.evaluate` around the evaluation logic

3. **ClientService** (`service/client_service.go`):
   - Accept `metric.Meter` in constructor
   - Create `admin_clients_created_total` and `admin_clients_deleted_total` counters
   - Record on successful `Create()` and `Delete()` calls

#### 9C — Repository-Level Instrumentation (F1)

1. Create a shared instrumentation helper `internal/admin/postgres/instrument.go`
   that wraps a DB operation with:
   - `admin_db_query_duration_seconds` histogram (attrs: `operation`, `table`)
   - trace span `db.query` with `db.operation` and `db.table` attributes
2. Apply to all repository methods: `ClientRepository`, `RoleRepository`,
   `PathRuleRepository`, `ClientRoleRepository`
3. Pass `metric.Meter` and `trace.Tracer` to repository constructors

#### 9D — Bug Fixes (F4, F5, F6)

1. **F4** — DB error detection in `writeServiceError`:
   - Add `pgx` and `pgxpool` error detection (e.g. `pgconn.ConnectError`,
     connection refused, context deadline exceeded on DB calls)
   - For DB-originated errors: return `503 Service Unavailable` with
     `"service_unavailable"` code
   - Write unit test for the new 503 branch

2. **F5** — `RevokePathRule` client ownership validation:
   - Parse `clientId` from URL in `RevokePathRule` handler
   - Pass `clientId` to `ClientService.RevokePathRule()` (update service method
     signature to accept `clientID uuid.UUID`)
   - In the service, verify the path rule's `clientID` matches before revoking
   - Return `404 Not Found` if the rule doesn't belong to the specified client
   - Write unit test for cross-client revocation rejection

3. **F6** — `writeJSON` encoding error:
   - Replace `_ = json.NewEncoder(w).Encode(v)` with error check
   - On encoding failure: log with `zap.Error` at error level
   - Since headers are already sent, the client sees a truncated response
     (unavoidable), but the failure is no longer silent
   - Write unit test for encoding error logging

#### 9E — Test Gap Fix (F3)

1. Update `tests/system/us5_role_crud_test.go` to verify audit events:
   - After creating a custom role: no audit event expected (roles are not
     audited per spec — only client lifecycle operations are)
   - After assigning a role: verify `client.role.assign` audit event
   - After revoking a role: verify `client.role.revoke` audit event
   - Consistent with audit verification in other user story system tests

#### 9F — Validation

1. `go mod tidy` — update dependencies
2. `make fmt` — format all modified files
3. `make lint` — verify zero lint issues
4. `make test-unit` — all unit tests pass including new OTel tests
5. `make test-system` — all system tests pass including updated US5
6. `make vulncheck` — no new vulnerabilities from OTel dependencies

**Constructor Signature Changes (§IV compliance)**:
Adding `metric.Meter` and `trace.Tracer` parameters to service and repository
constructors changes their signatures. All callers (`main.go`, test files) must
be updated. Mock-based unit tests can pass `noop` meter/tracer instances from
`go.opentelemetry.io/otel/metric/noop` and `go.opentelemetry.io/otel/trace/noop`.
This keeps the design testable and avoids global state.

## Observability Design

**Structured logs (zap)**:
- Client create: `admin.client.created` (info) with client ID
- Client delete: `admin.client.deleted` (info) with client ID
- Role assign/revoke: `admin.role.assigned` / `admin.role.revoked` (info)
- Path rule grant/revoke: `admin.path_rule.granted` / `admin.path_rule.revoked` (info)
- Authorization check: `admin.authz.checked` (info) with client ID, path, allowed
- Authorization cache hit/miss: `admin.authz.cache_hit` / `admin.authz.cache_miss` (debug)
- Audit emission failure: `admin.audit.emit_failed` (error) with error details
- DB error: `admin.db.error` (error) with operation and error details
- Validation failure: `admin.validation_failed` (warn) with field details

**Metrics (OpenTelemetry)**:
- `admin_clients_created_total` (counter) — client registrations
- `admin_clients_deleted_total` (counter) — client soft-deletions
- `admin_authz_decisions_total` (counter) — by result (allowed/denied) and reason
- `admin_authz_duration_seconds` (histogram) — authorization check latency
- `admin_authz_cache_hits_total` (counter) — cache hits
- `admin_authz_cache_misses_total` (counter) — cache misses
- `admin_audit_emit_total` (counter) — by status (success/failure)
- `admin_db_query_duration_seconds` (histogram) — by operation
- `admin_authz_cache_rejections_total` (counter) — cache entries rejected at hard cap
- `admin_http_request_duration_seconds` (histogram) — by endpoint and status

**Traces (OpenTelemetry)**:
- Span per HTTP request (handler level)
- Span per DB query (repository level)
- Span per authorization evaluation (service level)
- Span per audit event emission

### Phase 10: Quality Review Fixes — Critical & High Findings (C1-C2, H1-H6)

**Source**: Quality Reviewer findings report (AGE-85). Two critical and six high
findings require plan updates and new tasks. This phase is inserted after Phase 9
and must be completed before the feature is eligible for ship.

**Rationale**: Constitution §V mandates that security, errors, and observability
are designed intentionally. The quality review uncovered credential leakage in
logging (C1), incomplete database error classification (C2), authorization logic
that ignores the `Effect` field (H1), silently dropped DB errors (H2),
infrastructure detail leakage in API responses (H3, H5), missing domain
validation (H4), and no request body size limit (H6).

| Finding | Severity | Root Cause | Fix Scope |
|---------|----------|------------|-----------|
| C1 | **CRITICAL** | `sanitizeDSN` truncates DSN to 40 chars instead of redacting credentials | Modify: `cmd/client-admin/main.go` — use `url.Parse` + `url.Redacted()` |
| C2 | **CRITICAL** | `isDBError` only recognizes `context.DeadlineExceeded` and `*net.OpError`; misses pgx/pgconn errors | Modify: `internal/admin/transport/http/response.go` — add pgconn error type checks |
| H1 | **HIGH** | `evaluate` treats any matched rule as allow regardless of `Effect` field | Modify: `internal/admin/service/authorization_service.go` — check `Effect == "allow"` |
| H2 | **HIGH** | `ClientRepository.Delete` discards error from `exists()` call | Modify: `internal/admin/postgres/client_repo.go` — handle and propagate error |
| H3 | **HIGH** | Health endpoint `Reason` field exposes raw `err.Error()` with connection details | Modify: `internal/admin/transport/http/health.go` — generic reason, log detail server-side |
| H4 | **HIGH** | `PathRule.Validate` does not check `PatternType` or `Effect` fields | Modify: `internal/admin/domain/path_rule.go` — validate both fields |
| H5 | **HIGH** | `ErrConflict` and `ErrClientNotActive` responses leak `err.Error()` to API clients | Modify: `internal/admin/transport/http/response.go` — stable messages, log detail |
| H6 | **HIGH** | `decodeJSON` reads unbounded request body — memory exhaustion vector | Modify: `internal/admin/transport/http/response.go` — add `http.MaxBytesReader` |

#### 10A — Credential Redaction in DSN Logging (C1)

1. **Unit test first**: Write test for `sanitizeDSN` that asserts credentials are
   not present in the output for inputs like `postgres://user:password@host:5432/db`
   and `postgres://user:password@host:5432/db?sslmode=disable`
2. Replace the truncation implementation in `cmd/client-admin/main.go:228-235`:
   - Parse the DSN as a URL with `net/url.Parse`
   - If parsing succeeds and `Userinfo` is present, use `url.Redacted()` which
     replaces the password with `xxxxx`
   - If parsing fails (non-URL DSN format), redact the entire string to `[redacted]`
3. Verify test passes — no credentials visible in any output format

**Security impact**: Eliminates secret leakage in application logs. Critical for
a secret management platform where operator trust depends on credential hygiene.

#### 10B — Comprehensive Database Error Detection (C2)

1. **Unit test first**: Write tests for `isDBError` covering:
   - `*pgconn.PgError` (PostgreSQL protocol errors)
   - `*pgconn.ConnectError` (connection failures)
   - `pgxpool` exhaustion errors (pool `Acquire` timeout)
   - Wrapped combinations of the above with `fmt.Errorf("...: %w", err)`
   - Existing cases still pass (`context.DeadlineExceeded`, `*net.OpError`)
2. Update `isDBError` in `internal/admin/transport/http/response.go`:
   - Add `errors.As` checks for `*pgconn.PgError`, `*pgconn.ConnectError`
   - Add check for `pgxpool.ErrNotAvailable` (pool exhaustion) if the sentinel
     exists, otherwise match the known error string from pgxpool `Acquire`
   - Add `errors.Is(err, context.Canceled)` for client-disconnection during DB ops
3. Add import for `github.com/jackc/pgx/v5/pgconn`
4. Verify all handlers return 503 (not 500) for any database-originated error

**Compliance**: FR-018 (fail-closed → 503), Board Decision Q-6.

#### 10C — Authorization Effect Field Check (H1)

1. **Unit test first**: Write test for `evaluate` that creates a rule with
   `Effect: "deny"` (or any non-"allow" value) and asserts the result is denied,
   even when the pattern matches
2. Update `evaluate` in `internal/admin/service/authorization_service.go:154-189`:
   - In the exact-match loop: add condition `rules[i].Effect == "allow"` before
     returning `Allowed: true`
   - In the prefix-match loop: add condition `rules[i].Effect == "allow"` before
     considering a rule as a candidate match
   - Non-allow rules that match: skip them (defense-in-depth; deny rules are
     deferred per spec, but the evaluator must not treat unknown effects as allow)
3. Update existing unit tests to explicitly set `Effect: "allow"` on all test
   rule fixtures to ensure they still pass
4. **System test**: Add a scenario to `us3_authorization_test.go` that inserts a
   rule with a non-allow effect directly via SQL and verifies authorization is denied

**Defense-in-depth**: Even though only "allow" rules exist today, a bad migration,
manual DB edit, or future deny-rule feature must not silently grant access.

#### 10D — Propagate DB Error in ClientRepository.Delete (H2)

1. **Unit test first**: Write test that mocks `exists()` to return an error and
   asserts `Delete()` propagates the infrastructure error (not `ErrNotFound`)
2. Update `internal/admin/postgres/client_repo.go:113`:
   - Change `exists, _ := r.exists(ctx, id)` to `exists, err := r.exists(ctx, id)`
   - If `err != nil`, return `fmt.Errorf("check client existence: %w", err)`
3. Verify existing tests still pass (the happy path and not-found path are unchanged)

**Compliance**: Constitution §V — all errors handled explicitly; no silent drops.

#### 10E — Redact Health Endpoint Error Details (H3)

1. **Unit test first**: Write test that injects a DB pinger returning an error with
   connection details (e.g., `"dial tcp 10.0.0.1:5432: connection refused"`) and
   asserts the HTTP response body does NOT contain the IP, port, or driver details
2. Update `internal/admin/transport/http/health.go:30-35`:
   - Change `Reason: err.Error()` to `Reason: "database connectivity check failed"`
   - Add server-side logging: `responseLogger.Error("health check failed", zap.Error(err))`
3. Verify the health handler still returns 503 with `status: "unhealthy"` on failure

**Security impact**: Prevents infrastructure reconnaissance via the health endpoint.

#### 10F — PathRule Validation for PatternType and Effect (H4)

1. **Unit test first**: Write tests for `PathRule.Validate` covering:
   - `PatternType` set to `"exact"` but pattern ends with `/*` → validation error
   - `PatternType` set to `"prefix_wildcard"` but pattern has no wildcard → validation error
   - `PatternType` set to `""` (empty) → validation error
   - `Effect` set to `""` → validation error
   - `Effect` set to `"deny"` → validation error (only "allow" supported)
   - `Effect` set to `"allow"` with correct `PatternType` → no error
2. Update `PathRule.Validate` in `internal/admin/domain/path_rule.go`:
   - Add validation: `PatternType` must equal `DerivePatternType(Pattern)`
   - Add validation: `Effect` must be `"allow"` (the only supported value;
     expand when deny rules are introduced per spec assumptions)
3. Ensure all callers that create `PathRule` values set both fields correctly
   (service layer `GrantPathRule` already derives `PatternType` and sets
   `Effect: "allow"` — verify this)

**Compliance**: Constitution §V — explicit error handling. Prevents silent
authorization correctness bugs from mismatched type/effect values.

#### 10G — Stable Error Messages for Conflict and Client-Not-Active (H5)

1. **Unit test first**: Write tests for `writeServiceError` that assert:
   - `ErrConflict` wrapped with detail (`fmt.Errorf("display name taken: %w", ErrConflict)`)
     → response body contains `"resource already exists"`, NOT the wrapped message
   - `ErrClientNotActive` wrapped with detail → response body contains
     `"client is not active"`, NOT the wrapped message
2. Update `internal/admin/transport/http/response.go:67-75`:
   - For `ErrConflict`: change `err.Error()` to `"resource already exists"`
   - For `ErrClientNotActive`: change `err.Error()` to `"client is not active"`
   - Add server-side logging for both: `responseLogger.Warn("...", zap.Error(err))`
3. Verify no existing tests relied on the internal error wording in responses

**Security impact**: Prevents information disclosure through error messages.

#### 10H — Request Body Size Limit (H6)

1. **Unit test first**: Write test for `decodeJSON` that sends a body larger than
   1 MB and asserts the decode returns an error (not OOM or silent truncation)
2. Update `decodeJSON` in `internal/admin/transport/http/response.go:93-96`:
   - Accept an `http.ResponseWriter` parameter (needed for `MaxBytesReader`)
   - Wrap `r.Body` with `http.MaxBytesReader(w, r.Body, 1<<20)` (1 MB limit)
   - Detect `*http.MaxBytesError` in callers and return 413 Request Entity Too Large
3. Update all handler callsites of `decodeJSON` to pass `w`:
   - `handler.go`: every handler that calls `decodeJSON(r, &req)` → `decodeJSON(w, r, &req)`
4. Add a handler-level check: if `decodeJSON` returns a `*http.MaxBytesError`,
   return `413` with message `"request body too large"`
5. Write a system test that sends a >1 MB JSON payload and asserts 413

**Security impact**: Prevents memory exhaustion attacks via oversized request bodies.

#### 10I — Validation

1. `go mod tidy` — update dependencies (pgconn import in response.go)
2. `make fmt` — format all modified files
3. `make lint` — verify zero lint issues
4. `make test-unit` — all unit tests pass including new QR fix tests
5. `make test-system` — all system tests pass including new effect and size limit scenarios
6. `make vulncheck` — no new vulnerabilities

**Constructor/Signature Changes**:
- `decodeJSON` signature changes from `(r *http.Request, v any)` to
  `(w http.ResponseWriter, r *http.Request, v any)`. All callers in `handler.go`
  must be updated. This is a mechanical change with no behavioral impact on
  existing functionality.
- `isDBError` gains new imports (`pgconn`). No signature change.
- `PathRule.Validate` gains new validation logic. No signature change; callers
  already call `Validate()` and handle the returned error.

### Phase 11: Code Review Cycle 3 Fixes — Critical, High & Selected Medium (C1-C2, H3-H5, M9-M13)

**Source**: Code Reviewer Cycle 3 findings report ([AGE-106](/AGE/issues/AGE-106)),
posted on [AGE-14](/AGE/issues/AGE-14#comment-be95b8ca).

**Rationale**: Two critical bugs affect correctness of error classification and
contract honesty. Three high findings leave actor identity unvalidated, OTel meter
errors silently dropped, and `RevokePathRule` inconsistent with other mutations.
Five medium findings address security (log injection), reliability (cache growth,
shutdown exit code), observability (stack trace), and test coverage gaps.

| Finding | Severity | Root Cause | Fix Scope |
|---------|----------|------------|-----------|
| C1 | **CRITICAL** | `isDBError` catches ALL `*pgconn.PgError` including constraint violations (class 23); returns 503 instead of 409/404 | Fix `isDBError` to exclude SQLSTATE class 23; add repo-layer wrapping for 23505→`ErrConflict`, 23503→`ErrNotFound` |
| C2 | **CRITICAL** | `Emit()` declares `error` return but always returns `nil`; Constitution §V violation | Change `AuditEmitter` interface to no error return; honest best-effort contract |
| H3 | **HIGH** | `AssignedBy`/`CreatedBy` passed without validation | Validate non-empty in handler before service call |
| H4 | **HIGH** | 7 meter creation calls discard errors via `_ =` | Service constructors return error; propagate meter creation failures |
| H5 | **HIGH** | `RevokePathRule` skips `requireActiveClient` unlike all other mutations | Add `requireActiveClient` guard |
| M9 | MEDIUM | `RequestID` middleware accepts arbitrary strings (log injection) | Validate printable ASCII ≤128 chars; generate UUID for invalid input |
| M10 | MEDIUM | Authorization cache has no eviction; unbounded growth | Add max-size cap and periodic expired-entry sweep |
| M11 | MEDIUM | Panic recovery logs error string but no stack trace | Add `runtime/debug.Stack()` to log |
| M12 | MEDIUM | 5 missing system test negative paths (US2-AC4, US4-AC4, US5-AC3, US6-AC5, US7-AC3) | Add missing scenarios to existing test files |
| M13 | MEDIUM | Shutdown errors logged but `run()` exits 0 | Track shutdown errors; return non-zero on failure |

#### 11A — isDBError Constraint Violation Fix (C1 — Critical)

1. **Unit test first**: Write tests for `isDBError` asserting:
   - `*pgconn.PgError` with SQLSTATE `23505` (unique_violation) → returns `false`
   - `*pgconn.PgError` with SQLSTATE `23503` (foreign_key_violation) → returns `false`
   - `*pgconn.PgError` with non-class-23 SQLSTATE (e.g., `42P01` table not found) → returns `true`
   - Existing cases still pass (context errors, ConnectError, OpError)
2. Update `isDBError` in `internal/admin/transport/http/response.go`:
   - When matching `*pgconn.PgError`, check if `Code` starts with `"23"` — if so,
     return `false` (these are integrity constraint violations, not infrastructure errors)
3. Add repo-layer constraint wrapping in `internal/admin/postgres/`:
   - In all repository write methods that can trigger constraint violations, wrap
     `*pgconn.PgError` code `23505` as `domain.ErrConflict` and `23503` as
     `domain.ErrNotFound` using `errors.As` + `fmt.Errorf("...: %w", domainErr)`
   - Affected repos: `client_repo.go` (Create — unique name), `path_rule_repo.go`
     (Grant — duplicate pattern), `role_repo.go` (Create — unique name)
4. **System test**: Add scenario verifying that a race-condition duplicate client
   name produces 409 (not 503) at the HTTP level

**Constitution compliance**: §V — constraint violations are domain errors, not
infrastructure failures. Correct HTTP status codes preserve client trust.

#### 11B — Honest Audit Emitter Contract (C2 — Critical)

1. Change `AuditEmitter` interface in `internal/admin/domain/service.go`:
   - From: `Emit(ctx context.Context, event AuditEvent) error`
   - To: `Emit(ctx context.Context, event AuditEvent)`
   - Document in the interface comment: best-effort; errors handled internally
     via logging and metrics (FR-016, Board Q-5)
2. Update `auditEmitter.Emit()` in `internal/admin/service/audit_emitter.go`:
   - Remove the `error` return type
   - Internal error handling (log + metric) remains unchanged
3. Update all callers in `internal/admin/service/client_service.go` (7 sites):
   - Remove `_ =` prefix from all `s.auditEmitter.Emit(...)` calls
4. Update mock implementations in all test files to match the new interface:
   - `client_service_test.go`, `audit_emitter_test.go`, and any other test
     files with `AuditEmitter` mocks

**Constitution compliance**: §V — the interface contract now honestly reflects
the behavior. No more deceptive error declaration. Best-effort semantics are
explicit via interface documentation and internal handling.

#### 11C — Actor Identity Validation (H3 — High)

1. **Unit test first**: Write handler tests asserting:
   - `AssignRole` with empty `assignedBy` → 400 validation_failed
   - `GrantPathRule` with empty `createdBy` → 400 validation_failed
2. Add validation in handler methods (`internal/admin/transport/http/handler.go`):
   - In `AssignRole`: after decoding, check `req.AssignedBy` is non-empty
   - In `GrantPathRule`: after decoding, check `req.CreatedBy` is non-empty
   - Return 400 with `validation_failed` code and field-level detail

#### 11D — Propagate OTel Meter Creation Errors (H4 — High)

1. Update service constructors to return `(T, error)`:
   - `NewClientService` → `(domain.ClientService, error)` — 2 meter calls
   - `NewAuthorizationService` → `(domain.AuthorizationService, error)` — 4 meter calls
   - `NewAuditEmitter` → `(domain.AuditEmitter, error)` — 1 meter call
2. Replace `counter, _ := meter.Int64Counter(...)` with `counter, err := ...`
   and return `fmt.Errorf("create %s meter: %w", name, err)` on failure
3. Update `cmd/client-admin/main.go` to handle constructor errors (same pattern
   as repository constructors which already return errors)
4. Update all test files that call these constructors to handle the error return
   (noop meter never fails, so add `require.NoError(t, err)`)

**Constitution compliance**: §V — all errors handled explicitly, no silent drops.

#### 11E — RevokePathRule Active-Client Guard (H5 — High)

1. **Unit test first**: Write unit test asserting `RevokePathRule` called with
   a non-active (deleted) client ID returns `ErrClientNotActive`
2. Add `requireActiveClient(ctx, clientID)` call at the start of `RevokePathRule`
   in `internal/admin/service/client_service.go`, before the `GetByID` call
3. **System test**: Add scenario to `us2_path_rules_test.go` verifying that
   revoking a path rule from a deleted client returns 422

**Consistency**: All five mutation operations on `ClientService` now perform the
active-client check: `AssignRole`, `RevokeRole`, `GrantPathRule`, `RevokePathRule`,
and `Delete` (which checks `Active` status directly).

#### 11F — RequestID Log Injection Protection (M9 — Medium)

1. **Unit test first**: Write middleware test asserting:
   - A request with control characters (`\n`, `\r`, `\x00`) in X-Request-Id
     gets a new UUID instead
   - A request with X-Request-Id exceeding 128 chars gets a new UUID
   - A valid UUID or alphanumeric string is accepted as-is
2. Update `RequestID` middleware in `internal/admin/transport/http/middleware.go`:
   - After reading the header, validate it contains only printable ASCII
     (0x20–0x7E) and is ≤128 characters
   - If invalid, generate a new UUID (existing behavior for missing header)

**Security impact**: Prevents log injection via crafted X-Request-Id headers.

#### 11G — Authorization Cache Bounded Growth (M10 — Medium)

1. **Unit test first**: Write test asserting:
   - Cache rejects new entries (or evicts oldest) when at maximum size
   - Expired entries are swept on the periodic cycle
2. Update `AuthorizationCache` in `internal/admin/cache/authorization_cache.go`:
   - Add `maxSize int` field (default 10,000, configurable)
   - In `Set()`: if map length ≥ maxSize, sweep expired entries first; if
     still at capacity after sweep, skip the insert (defense: the 30s TTL
     ensures natural turnover)
   - Add a `Sweep()` method that removes all expired entries
3. Update `cache.New()` to accept max size parameter; update caller in `main.go`

**Reliability**: Prevents memory growth in long-running deployments with many
unique client IDs.

#### 11H — Panic Recovery Stack Trace (M11 — Medium)

1. **Unit test first**: Write test triggering a panic and asserting the log
   output contains `"stacktrace"` or `"stack"` field
2. Update `PanicRecovery` in `internal/admin/transport/http/middleware.go`:
   - Add `import "runtime/debug"` and log `debug.Stack()` as a `zap.ByteString`
     field in the panic recovery handler

**Observability**: Stack traces are essential for diagnosing production panics.

#### 11I — Missing System Test Negative Paths (M12 — Medium)

Add the five missing acceptance-scenario negative paths to existing system test files:

1. **US2-AC4** in `tests/system/us2_path_rules_test.go`: Grant duplicate path
   pattern → conflict error (409)
2. **US4-AC4** in `tests/system/us4_role_assignment_test.go`: Assign role to
   non-active (deleted) client → rejected (422)
3. **US5-AC3** in `tests/system/us5_role_crud_test.go`: Delete role with active
   assignments → rejected (409 or appropriate error)
4. **US6-AC5** in `tests/system/us6_remove_client_test.go`: Grant path rule to
   deleted client → rejected (422)
5. **US7-AC3** in `tests/system/us7_client_details_test.go`: Get profile for
   non-existent client → 404

**Constitution compliance**: §I — every user story must have comprehensive
system test coverage including negative paths.

#### 11J — Shutdown Error Exit Code (M13 — Medium)

1. Update `run()` in `cmd/client-admin/main.go`:
   - Track whether shutdown errors occurred (HTTP shutdown, auditor close)
   - If any shutdown step fails, return exit code 1 instead of 0
   - Keep the existing log output for each individual error

**Correctness**: Process supervisors and Kubernetes liveness probes depend on
non-zero exit codes to detect unclean shutdowns.

#### 11K — Validation

1. `go mod tidy` — no new dependencies expected (all imports already in go.mod)
2. `make fmt` — format all modified files
3. `make lint` — verify zero lint issues
4. `make test-unit` — all unit tests pass including new Phase 11 tests
5. `make test-system` — all system tests pass including new negative paths
6. `make vulncheck` — no new vulnerabilities

**Constructor/Signature Changes**:
- `AuditEmitter.Emit` loses `error` return — all callers and mocks updated
- `NewClientService`, `NewAuthorizationService`, `NewAuditEmitter` gain `error`
  return — callers in `main.go` and tests updated
- `cache.New` gains `maxSize int` parameter — caller in `main.go` updated
- `isDBError` gains SQLSTATE class check — no signature change
- Repository write methods gain constraint wrapping — no signature change

### Phase 12: Code Review Cycle 4 Fixes — High & Medium (R1-R4, R5-R12)

**Source**: Code Reviewer Cycle 4 findings report ([AGE-120](/AGE/issues/AGE-120)),
posted on [AGE-14](/AGE/issues/AGE-14#comment-7a7e3d38).

**Rationale**: Four high findings affect observability accuracy (traces look
successful when requests fail), memory safety (cache can grow beyond soft cap),
production diagnosability (errors silently swallowed on 503/500 paths), and test
reliability (concurrent test goroutine may silently drop results). Eight medium
findings address error context consistency, audit trace completeness, actor field
abuse, HTTP semantic correctness, test gap coverage, and documentation staleness.

| Finding | Severity | Root Cause | Fix Scope |
|---------|----------|------------|-----------|
| R1 | **HIGH** | `CheckAuthorization` span never calls `span.RecordError` / `span.SetStatus` on error paths — traces show success when handler returns 500 | Add `span.RecordError(err)` + `span.SetStatus(codes.Error, msg)` on every error return in `CheckAuthorization` |
| R2 | **HIGH** | `maxSize` is a soft cap: if `sweepExpiredLocked` removes nothing (all entries fresh), `Set` still inserts — map grows unbounded under high-cardinality traffic | Skip insert (reject-on-full) when sweep cannot free space; `Set` becomes a no-op at hard cap |
| R3 | **HIGH** | `writeServiceError` 503 (`isDBError`) and fallback 500 paths do not log the underlying error | Add `responseLogger.Error(...)` with `zap.Error(err)` on both paths |
| R4 | **HIGH** | Concurrent test goroutine returns without sending on `results` channel when `http.Post` fails — consumer may see fewer results, causing false failures | Always send on `results` channel (send error status -1 on transport failure); assert total equals concurrency |
| R5 | MEDIUM | Some service methods return repo errors unwrapped — inconsistent with other paths that wrap | Wrap bare returns in service methods with `fmt.Errorf("context: %w", err)` for consistent error chains |
| R6 | MEDIUM | Audit span never calls `span.RecordError` on `auditor.Write` failure — weaker tracing than `postgres/instrument.go` | Add `span.RecordError(err)` + error status on the write-failure path in `auditEmitter.Emit` |
| R7 | MEDIUM | `assignedBy` / `createdBy` validated non-empty but have no max length or character allow-list — could bloat logs/DB | Add max-length (256) and printable-ASCII validation in handler, consistent with RequestID middleware pattern |
| R8 | MEDIUM | `context.Canceled` mapped to 503 via `isDBError` — client-initiated abort is not service unavailability | Separate `context.Canceled` handling: return 499 (client closed request) instead of 503 |
| R9 | MEDIUM | No negative test forcing meter creation failure in service constructors | Add unit tests for `NewClientService`, `NewAuthorizationService`, `NewAuditEmitter` with failing meter |
| R10 | MEDIUM | No test verifying M13 shutdown exit code behavior | Add integration-style test for `run()` shutdown path returning non-zero exitCode |
| R11 | MEDIUM | OTel shutdown failure only logs, does not set `exitCode = 1` — inconsistent with HTTP/auditor shutdown | Add `exitCode = 1` after OTel shutdown error log in `main.go` |
| R12 | MEDIUM | `auditEmitter` struct comment says "returns nil" but method is now void | Fix stale comment to match current void contract |

#### 12A — CheckAuthorization Span Error Recording (R1 — High)

1. **Unit test first**: Write test in `authorization_service_test.go` asserting:
   - When `clientRepo.GetByID` returns a non-ErrNotFound error, the span records
     the error (`span.RecordError`) and sets error status (`codes.Error`)
   - When `loadRules` returns an error, the span records the error
   - Use a test span exporter (OTel SDK `tracetest.NewInMemoryExporter`) to
     assert span status and events
2. Update `CheckAuthorization` in `internal/admin/service/authorization_service.go`:
   - Add import `"go.opentelemetry.io/otel/codes"`
   - On the infrastructure error path (line 100, `return nil, err`): add
     `span.RecordError(err)` and `span.SetStatus(codes.Error, "client lookup failed")`
   - On the `loadRules` error path (line 119, `return nil, err`): add
     `span.RecordError(err)` and `span.SetStatus(codes.Error, "rule loading failed")`
   - Non-error denial paths (ErrNotFound, not active, no matching rule) do NOT
     set error status — these are successful evaluations with a "denied" outcome

**Constitution compliance**: §V — traces must accurately reflect success/failure so
production issues are diagnosable. A span that ends without error status when the
handler returns 500 is misleading.

#### 12B — Cache Hard Cap Enforcement (R2 — High)

1. **Unit test first**: Write test in `authorization_cache_test.go` asserting:
   - When cache is at `maxSize` with all entries fresh (not expired), `Set` with
     a new key is a no-op (entry is NOT inserted)
   - When cache is at `maxSize` with some expired entries, `Set` sweeps and then
     inserts (existing behavior)
   - When `Set` is called with a key that already exists in the cache, the entry
     is updated even at capacity (replacement, not growth)
   - `Len()` method returns current entry count for test observability
2. Update `Set` in `internal/admin/cache/authorization_cache.go`:
   - After `sweepExpiredLocked()`, re-check `len(c.entries) >= c.maxSize`. If
     still at capacity and the key is not already present, return without
     inserting (reject-on-full)
   - This makes `maxSize` a hard cap: the map can never exceed `maxSize` entries
3. Add `Len() int` method to `AuthorizationCache` for test assertion use:
   - `c.mu.RLock()`, read `len(c.entries)`, `c.mu.RUnlock()`, return

**Constitution compliance**: §II — reject-on-full is simpler than LRU (no
dependency, no eviction ordering). The 30s TTL ensures natural turnover under
normal traffic; hard cap prevents pathological growth.

#### 12C — writeServiceError Error Logging (R3 — High)

1. **Unit test first**: Write test in `response_test.go` asserting:
   - When `writeServiceError` handles an `isDBError`-matching error, the logger
     receives an `Error`-level log entry with the original error
   - When `writeServiceError` hits the fallback 500 path, the logger receives an
     `Error`-level log entry with the original error
   - Use `zap.NewDevelopmentConfig()` or `zaptest.NewLogger(t)` with an
     `observer` core to capture and assert log output
2. Update `writeServiceError` in `internal/admin/transport/http/response.go`:
   - On the `isDBError` path (before writing 503): add
     `responseLogger.Error("infrastructure error", zap.Error(err))`
   - On the fallback 500 path (before writing 500): add
     `responseLogger.Error("unhandled service error", zap.Error(err))`

**Constitution compliance**: §V — all errors must be handled explicitly. Silent
503/500 responses without logging violate production diagnosability requirements.

#### 12D — Concurrent Test Result Channel Fix (R4 — High)

1. Update `TestUS1_RegisterClient_ConcurrentDuplicateName_Returns409Not503` in
   `tests/system/us1_register_client_test.go`:
   - In the goroutine, when `http.Post` returns an error, still send on the
     `results` channel with a sentinel status code (e.g., -1 for transport error)
   - After the consumer loop, assert the total number of results equals
     `concurrency` to detect any dropped goroutine results
   - Add a transport-error counter in the consumer loop; assert it is 0 to surface
     hidden transport failures instead of silently ignoring them
2. Alternate approach (simpler): use `t.Errorf` inside the goroutine to report
   transport errors directly, and always send on the channel regardless:
   ```go
   resp, postErr := http.Post(...)
   if postErr != nil {
       results <- result{statusCode: -1}
       return
   }
   ```

**Test robustness**: The original code silently drops transport errors, which can
mask real failures and cause the final assertion (`created+conflict == concurrency`)
to fail with a misleading count mismatch.

#### 12E — Consistent Error Wrapping in Service Methods (R5 — Medium)

1. **Unit test first**: Write tests asserting that errors from repo calls in
   `Get`, `RevokeRole`, `RevokePathRule`, and `loadRules` are wrapped with
   context (use `errors.Is` to verify the original error is preserved while
   asserting the wrapper message contains a descriptive prefix)
2. Update `internal/admin/service/client_service.go`:
   - `Get` (line 107): wrap `return nil, fmt.Errorf("get client profile: %w", err)`
   - `RevokeRole` (line 184): wrap `return fmt.Errorf("revoke role: %w", err)`
   - `RevokePathRule` (line 256-258): wrap the `GetByID` call
     `return fmt.Errorf("get path rule: %w", err)` and the `Revoke` call
     `return fmt.Errorf("revoke path rule: %w", err)`
3. Update `internal/admin/service/authorization_service.go`:
   - `loadRules` (line 159): wrap
     `return nil, fmt.Errorf("list rules for client %s: %w", clientID, err)`
   - `CheckAuthorization` (line 100): wrap the non-ErrNotFound path
     `return nil, fmt.Errorf("lookup client: %w", err)`

**Constitution compliance**: §V — consistent error wrapping provides error chain
context for production diagnosis. Unwrapped errors lose the call site.

#### 12F — Audit Span Error Recording (R6 — Medium)

1. **Unit test first**: Write test in `audit_emitter_test.go` asserting:
   - When `auditor.Write` returns an error, the span records the error and sets
     error status
   - Use `tracetest.NewInMemoryExporter` to verify span events and status
2. Update `Emit` in `internal/admin/service/audit_emitter.go`:
   - Add import `"go.opentelemetry.io/otel/codes"`
   - In the `err != nil` branch (line 69-75): add `span.RecordError(err)` and
     `span.SetStatus(codes.Error, "audit write failed")` before the existing
     log + counter logic

**Observability consistency**: Matches the error-recording pattern already used in
`internal/admin/postgres/instrument.go` for DB operations.

#### 12G — Actor Field Length and Character Validation (R7 — Medium)

1. **Unit test first**: Write handler tests asserting:
   - `AssignRole` with `assignedBy` >256 chars → 400 `validation_failed`
   - `AssignRole` with `assignedBy` containing control chars → 400 `validation_failed`
   - `GrantPathRule` with `createdBy` >256 chars → 400 `validation_failed`
   - `GrantPathRule` with `createdBy` containing control chars → 400 `validation_failed`
   - Valid strings ≤256 chars with printable ASCII → accepted
2. Extract a `validateActorField(field, value string) *fieldDetail` helper in
   `internal/admin/transport/http/handler.go`:
   - Max length: 256 characters
   - Character allow-list: printable ASCII (0x20–0x7E) — same validation pattern
     as `RequestID` middleware (M9 Phase 11 fix)
   - Returns `nil` if valid, or a `*fieldDetail` with the field name and message
3. Call `validateActorField` in both `AssignRole` (after empty check) and
   `GrantPathRule` (after empty check). Return 400 with details on failure.

**Security**: Prevents log/DB bloat from oversized or control-character-laden
actor fields. Follows the same validation pattern established in Phase 11 (M9).

#### 12H — context.Canceled HTTP Semantics (R8 — Medium)

1. **Unit test first**: Write test in `response_test.go` asserting:
   - `writeServiceError` with `context.Canceled` error returns 499 (not 503)
   - `writeServiceError` with `context.DeadlineExceeded` still returns 503
2. Update `isDBError` in `internal/admin/transport/http/response.go`:
   - Remove `context.Canceled` from the `isDBError` check (it is NOT an
     infrastructure error — the client disconnected)
3. Add a new check in `writeServiceError` before the `isDBError` check:
   - If `errors.Is(err, context.Canceled)`: log at Warn level
     (`responseLogger.Warn("client disconnected", zap.Error(err))`) and return
     status 499 with code `client_closed_request`
   - 499 is the de facto standard (Nginx convention) for client-closed connections

**HTTP semantics**: 503 signals server-side failure and can trigger client retries.
Client-initiated cancellation is not a server fault.

#### 12I — Meter Creation Failure Tests (R9 — Medium)

1. Write unit tests in new file `internal/admin/service/constructor_error_test.go`:
   - `TestNewClientService_MeterFailure`: inject a `metric.Meter` implementation
     that returns an error on `Int64Counter` (use a custom test double or
     configure `oteltest` to fail). Assert constructor returns non-nil error.
   - `TestNewAuthorizationService_MeterFailure`: same pattern for each of the 4
     meter calls. Test that failure on any single call propagates.
   - `TestNewAuditEmitter_MeterFailure`: same pattern for the single meter call.
2. Implementation: create a `failingMeter` test helper that wraps `noop.Meter`
   but returns `errors.New("meter creation failed")` on the configured call
   index (first call, second call, etc.)

**Constitution compliance**: §I — H4 error branches from Phase 11 are now
regression-tested. This closes the test gap without changing production code.

#### 12J — Shutdown Exit Code Test (R10 — Medium)

1. Write a test in `cmd/client-admin/main_test.go` (or
   `internal/admin/service/shutdown_test.go` if `run()` is extracted):
   - Since `run()` is in `package main`, the simplest approach is to verify
     the shutdown behavior indirectly via the existing system test infrastructure
   - Alternative: extract the shutdown sequence into a testable function in the
     service layer and unit-test it directly
2. Practical approach: add a system test that starts the server, sends SIGTERM,
   and verifies the process exits with code 0 under normal conditions. This
   validates the happy path; the error path is covered by the OTel shutdown
   fix (12K) and existing logging.

**Note**: Full negative testing of `run()` requires either extracting the function
or using `exec.Command` to launch the binary. The cost/benefit of the `exec`
approach is low given that individual shutdown steps (HTTP, auditor) are already
tested. Mark as best-effort.

#### 12K — OTel Shutdown Exit Code Consistency (R11 — Medium)

1. **Unit test first**: If `run()` extraction is feasible (see 12J), write a test
   asserting that OTel shutdown failure results in non-zero exit code. Otherwise,
   this is a code-review-validated mechanical fix.
2. Update `cmd/client-admin/main.go`, in the OTel shutdown deferred function
   (lines 58–62):
   - Change from:
     ```go
     defer func() {
         if err := otelResult.Shutdown(context.Background()); err != nil {
             logger.Error("OTel shutdown error", zap.Error(err))
         }
     }()
     ```
   - To: move OTel shutdown into the explicit shutdown sequence (after auditor
     close, before `logger.Info("shutdown complete")`), matching the pattern
     used for HTTP server and auditor:
     ```go
     if err := otelResult.Shutdown(context.Background()); err != nil {
         logger.Error("OTel shutdown error", zap.Error(err))
         exitCode = 1
     }
     ```

**Consistency**: All three shutdown steps (HTTP server, auditor, OTel) now set
`exitCode = 1` on failure. Process supervisors get accurate exit signals.

#### 12L — Stale Audit Emitter Comment (R12 — Medium)

1. Update struct comment in `internal/admin/service/audit_emitter.go` (lines 17–19):
   - From: `"On write failure it logs the error and returns nil so the caller's
     operation is never blocked."`
   - To: `"On write failure it logs the error and increments a failure metric.
     The caller's operation is never blocked (Emit is void)."`

**Documentation accuracy**: Comment now matches the void contract established in
Phase 11 (C2 fix).

#### 12M — Validation

1. `go mod tidy` — no new dependencies expected (all imports already in go.mod;
   `go.opentelemetry.io/otel/codes` is part of the existing OTel SDK dependency)
2. `make fmt` — format all modified files
3. `make lint` — verify zero lint issues
4. `make test-unit` — all unit tests pass including new Phase 12 tests
5. `make test-system` — all system tests pass including updated concurrent test
6. `make vulncheck` — no new vulnerabilities

**Constructor/Signature Changes**:
- `AuthorizationCache.Len() int` — new method, no existing caller changes
- `validateActorField` — new helper, called from two handler methods
- `isDBError` — `context.Canceled` removed; `writeServiceError` gains new
  branch. Behavioral change: client cancellation now returns 499 instead of 503.
- OTel shutdown moved from `defer` to explicit sequence — behavioral change:
  failures now affect exit code.

### Phase 13: Code Review Cycle 5 Fixes — Transport Layer Decoupling, Shutdown Safety & Test Quality (C1, H1–H5)

**Source**: Code Reviewer Cycle 5 findings report ([AGE-127](/AGE/issues/AGE-127)).

**Rationale**: CR5 verified all 12 Phase 12 (CR4) fixes are correctly implemented but
surfaced 1 Critical + 5 High new findings. The critical finding (C1) is a constitution
§III violation: the transport layer imports `pgconn`, a PostgreSQL infrastructure type.
The five high findings address shutdown safety (H1), error wrapping inconsistency (H2),
silent operational failure (H3), test isolation hazard (H4), and order-coupled test
helpers (H5). Five medium findings (M1–M5) do not block ship but may be addressed if
the surrounding code is touched.

| Finding | Severity | Root Cause | Fix Scope |
|---------|----------|------------|-----------|
| C1 | **CRITICAL** | `response.go:11` imports `pgconn`; `isDBError` references infrastructure types directly | Introduce `domain.ErrInfrastructure` sentinel; wrap infra errors centrally in `dbInstrument.observe`; replace pgconn checks in transport with `errors.Is` |
| H1 | **HIGH** | `main.go:190` calls `otelResult.Shutdown(context.Background())` with no deadline | Use `context.WithTimeout` with `cfg.Server.ShutdownTimeout` |
| H2 | **HIGH** | `client_service.go` Delete/GrantPathRule/requireActiveClient and `role_service.go` Create/Delete return bare repo errors without `fmt.Errorf` wrapping | Wrap all bare returns with descriptive context |
| H3 | **HIGH** | `authorization_cache.go:72` — hard-cap rejection is silent; no metric/log signal | Add `admin_authz_cache_rejections_total` counter; accept `metric.Meter` in cache constructor |
| H4 | **HIGH** | `response_test.go` — tests swap package-level `responseLogger` via direct assignment + defer; data race if `t.Parallel()` added | Introduce test-scoped mutex + `swapResponseLogger` helper that serializes logger access |
| H5 | **HIGH** | `constructor_error_test.go` — `failingMeter` fails by call ordinal; silently passes on wrong counter if creation order changes | Match on metric name string instead of call index |

#### 13A — Transport Layer pgconn Decoupling (C1 — Critical)

The transport layer (`internal/admin/transport/http/response.go`) imports
`github.com/jackc/pgx/v5/pgconn` to type-check `*pgconn.PgError` and
`*pgconn.ConnectError` in `isDBError`. Constitution §III mandates cross-layer
access through well-defined contracts. PostgreSQL driver types are infrastructure
details that must not leak into the transport layer.

**Design**: Introduce a `domain.ErrInfrastructure` sentinel error. The repository
layer (specifically `dbInstrument.observe`) wraps non-domain pgconn errors with
this sentinel before they propagate. The transport layer checks
`errors.Is(err, domain.ErrInfrastructure)` instead of importing pgconn.

1. **Domain sentinel** — add to `internal/admin/domain/errors.go`:
   - `ErrInfrastructure = errors.New("infrastructure error")` — signals a
     database or external system failure that is NOT a domain constraint violation
   - Document: callers should return 503 when this sentinel is present

2. **Repo-layer wrapping** — update `internal/admin/postgres/errors.go`:
   - Add `wrapInfraError(err error) error` helper:
     - If `err` is `*pgconn.PgError` with class-23 code → return `err` unchanged
       (constraint violations are domain errors, already wrapped as
       `ErrConflict`/`ErrNotFound` by individual repo methods)
     - If `err` is `*pgconn.PgError` (non-class-23), `*pgconn.ConnectError`,
       `*net.OpError`, or `context.DeadlineExceeded` →
       return `fmt.Errorf("%w: %w", domain.ErrInfrastructure, err)`
       (preserves the original error chain for logging while adding the sentinel)
     - Otherwise → return `err` unchanged

3. **Centralized application** — update `internal/admin/postgres/instrument.go`:
   - In `dbInstrument.observe`, after `fn(ctx)` returns a non-nil error, call
     `wrapInfraError(err)` before returning. This ensures every repo operation
     classifies infrastructure errors consistently without modifying individual
     repo methods.
   - **Unit test first**: write test in `internal/admin/postgres/errors_test.go`
     for `wrapInfraError` covering: non-class-23 PgError → wrapped,
     class-23 PgError → unchanged, ConnectError → wrapped, net.OpError → wrapped,
     context.DeadlineExceeded → wrapped, generic error → unchanged

4. **Transport layer cleanup** — update `internal/admin/transport/http/response.go`:
   - Replace `isDBError` implementation:
     ```go
     func isDBError(err error) bool {
         return errors.Is(err, domain.ErrInfrastructure)
     }
     ```
   - Remove the `pgconn` import (`"github.com/jackc/pgx/v5/pgconn"`)
   - Remove the `"net"` and `"strings"` imports (no longer needed by `isDBError`;
     verify no other function in the file uses them before removing)

5. **Transport test cleanup** — update `internal/admin/transport/http/response_test.go`:
   - Remove the `pgconn` import
   - Replace all `isDBError` tests that construct `*pgconn.PgError` or
     `*pgconn.ConnectError` with equivalent tests using
     `fmt.Errorf("%w: ...", domain.ErrInfrastructure)` — these now test the
     transport layer's contract (sentinel-based detection) rather than
     infrastructure type knowledge
   - Remove class-23 exclusion tests from `response_test.go` — that logic now
     lives in the repo layer and is tested in `errors_test.go`
   - Keep `context.DeadlineExceeded` and `*net.OpError` tests only if `isDBError`
     still checks those directly; after the refactor it should not (the repo
     layer's `wrapInfraError` handles them), so these tests also move to
     `errors_test.go`

**Constitution compliance**: §III — transport layer no longer imports infrastructure
types. The boundary is enforced through `domain.ErrInfrastructure`, a domain-level
contract. §IV — the interface seam is a sentinel error, the simplest Go contract
for error classification. §II — no new abstractions; sentinel errors are idiomatic Go.

#### 13B — OTel Shutdown Bounded Context (H1 — High)

1. Update `cmd/client-admin/main.go:190`:
   - From: `otelResult.Shutdown(context.Background())`
   - To:
     ```go
     otelShutdownCtx, otelShutdownCancel := context.WithTimeout(
         context.Background(), cfg.Server.ShutdownTimeout,
     )
     defer otelShutdownCancel()
     if err := otelResult.Shutdown(otelShutdownCtx); err != nil {
     ```
   - This reuses the existing `cfg.Server.ShutdownTimeout` configuration,
     consistent with the HTTP server shutdown context (line 171)
2. No new tests needed — the shutdown path is exercised by existing system tests
   and the OTel shutdown timeout is a configuration concern, not a logic branch.
   The fix is mechanical: adding a deadline to an existing context.

**Constitution compliance**: §V — the process no longer hangs indefinitely when
the OTel collector is unreachable. Shutdown remains bounded and diagnosable.

#### 13C — Consistent Error Wrapping in Service Methods (H2 — High)

Phase 12E fixed error wrapping in `Get`, `RevokeRole`, `RevokePathRule`, and
`loadRules`/`CheckAuthorization`. CR5 identified five remaining bare-return sites.

1. **Unit test first**: Write tests asserting errors from the following methods
   are wrapped with descriptive context (use `errors.Is` to verify original error
   preservation while asserting the wrapper contains a prefix):
   - `client_service.go` `Delete` — `GetByID` error path (line 116)
   - `client_service.go` `GrantPathRule` — `pathRuleRepo.Grant` error path (line 224)
   - `client_service.go` `requireActiveClient` — `GetByID` error path (line 294)
   - `role_service.go` `Create` — `roleRepo.Create` error path (line 40)
   - `role_service.go` `Delete` — `roleRepo.Delete` error path (line 64)

2. Update `internal/admin/service/client_service.go`:
   - `Delete` line 116: `return err` → `return fmt.Errorf("delete client: %w", err)`
   - `GrantPathRule` line 224-225: `return nil, err` →
     `return nil, fmt.Errorf("grant path rule: %w", err)`
   - `requireActiveClient` line 294: `return err` →
     `return fmt.Errorf("require active client: %w", err)`

3. Update `internal/admin/service/role_service.go`:
   - `Create` line 40: `return nil, err` →
     `return nil, fmt.Errorf("create role: %w", err)`
   - `Delete` line 64: `return err` →
     `return fmt.Errorf("delete role: %w", err)`

**Constitution compliance**: §V — consistent error wrapping provides error chain
context for production diagnosis. All service methods now follow the same pattern
established by the Phase 12E fixes.

#### 13D — Cache Rejection Telemetry (H3 — High)

When the authorization cache hard cap rejects a new entry (line 72-74), `Set`
returns silently. §V requires operational issues to be diagnosable. A persistently
full cache means every authz check for uncached clients hits the DB, with no
signal to operators.

1. **Unit test first**: Write test in `authorization_cache_test.go` asserting:
   - When cache is at `maxSize` with all fresh entries, `Set` with a new key
     increments the rejection counter
   - When cache is below capacity, `Set` does NOT increment the counter
   - Counter is queryable via OTel test infrastructure (`metricdata.ScopeMetrics`)
     or by wrapping with a test-observable counter

2. Update `internal/admin/cache/authorization_cache.go`:
   - Add `rejectCounter metric.Int64Counter` field to `AuthorizationCache`
   - Update `New` signature: `New(ttl time.Duration, maxSize int, meter metric.Meter) (*AuthorizationCache, error)`:
     - Create `admin_authz_cache_rejections_total` counter with description
       "Authorization cache entries rejected due to hard cap"
     - Return error if meter creation fails
   - In `Set`, on the hard-cap rejection path (line 72-74): increment
     `c.rejectCounter.Add(context.Background(), 1)` before returning
   - Add a `context.Background()` import — cache operations don't have a request
     context, so use background (metric recording only, non-blocking)

3. Update callers:
   - `cmd/client-admin/main.go`: pass `meter` to `cache.New()`:
     ```go
     authzCache, err := cache.New(cfg.Cache.AuthorizationTTL, cfg.Cache.MaxSize, meter)
     ```
   - Handle the new error return
   - Update all test files that call `cache.New()` to pass `noop.Meter{}` and
     handle the error return (noop meter never fails, add `require.NoError`)

**Constitution compliance**: §V — operational issues are now diagnosable. Operators
can alert on the rejection counter to detect cache sizing problems. §IV —
`metric.Meter` is an existing OTel interface already used throughout the codebase.

#### 13E — Response Logger Test Isolation (H4 — High)

Four tests in `response_test.go` swap the package-level `responseLogger` via
direct assignment + `defer` restore. If `t.Parallel()` is added to any of these
tests, concurrent reads/writes to `responseLogger` cause a data race.

1. **Add serialization helper** — in `response_test.go`:
   - Add a `var loggerMu sync.Mutex` at package scope
   - Create helper:
     ```go
     func swapResponseLogger(t *testing.T, l *zap.Logger) {
         t.Helper()
         loggerMu.Lock()
         prev := responseLogger
         responseLogger = l
         t.Cleanup(func() {
             responseLogger = prev
             loggerMu.Unlock()
         })
     }
     ```

2. **Update all four test sites** that swap `responseLogger`:
   - `TestWriteJSON_EncodingError_Logged` (lines 84-86)
   - `TestWriteServiceError_DBError_LogsAtError` (lines 138-140)
   - `TestWriteServiceError_Fallback500_LogsAtError` (lines 158-160)
   - `TestWriteServiceError_ContextCanceled_Returns499` (lines 201-203)
   - Replace the 3-line `prev := ...; responseLogger = ...; defer func() { ... }()`
     pattern with a single call to `swapResponseLogger(t, zap.New(core))`

3. No production code changes needed — the fix is test-infrastructure only.

**Constitution compliance**: §I — tests are now safe for `t.Parallel()` without
data races. §II — mutex + helper is the simplest approach that fully eliminates
the race without changing production code signatures.

#### 13F — Name-Based Meter Failure Testing (H5 — High)

`failingMeter` in `constructor_error_test.go` fails by call ordinal
(`failOnCall: 2`). If constructor meter creation order changes (e.g., a new
counter is added before the existing ones), the test silently passes on the wrong
counter. Tests must be resilient to creation order.

1. **Refactor `failingMeter`** in `internal/admin/service/constructor_error_test.go`:
   - Replace `failOnCall int` / `callCount int` fields with `failOnName string`
   - Update `Int64Counter`:
     ```go
     func (m *failingMeter) Int64Counter(name string, opts ...metric.Int64CounterOption) (metric.Int64Counter, error) {
         if name == m.failOnName {
             return nil, errMeterCreate
         }
         return m.Meter.Int64Counter(name, opts...)
     }
     ```
   - Update `Float64Histogram`:
     ```go
     func (m *failingMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
         if name == m.failOnName {
             return nil, errMeterCreate
         }
         return m.Meter.Float64Histogram(name, opts...)
     }
     ```

2. **Update all test callsites** to use metric name instead of ordinal:
   - `TestNewClientService_MeterFailure_CreatedCounter`:
     `&failingMeter{failOnName: "admin_clients_created_total"}`
   - `TestNewClientService_MeterFailure_DeletedCounter`:
     `&failingMeter{failOnName: "admin_clients_deleted_total"}`
   - `TestNewAuthorizationService_MeterFailure_Decisions`:
     `&failingMeter{failOnName: "admin_authz_decisions_total"}`
   - `TestNewAuthorizationService_MeterFailure_Duration`:
     `&failingMeter{failOnName: "admin_authz_duration_seconds"}`
   - `TestNewAuthorizationService_MeterFailure_CacheHits`:
     `&failingMeter{failOnName: "admin_authz_cache_hits_total"}`
   - `TestNewAuthorizationService_MeterFailure_CacheMisses`:
     `&failingMeter{failOnName: "admin_authz_cache_misses_total"}`
   - `TestNewAuditEmitter_MeterFailure`:
     `&failingMeter{failOnName: "admin_audit_emit_total"}`

3. No production code changes needed — the fix is test-infrastructure only.

**Constitution compliance**: §I — tests now explicitly target the metric they
intend to fail, making failures meaningful regardless of constructor internal
ordering. Tests are self-documenting and resilient to future metric additions.

#### 13G — Validation

1. `go mod tidy` — no new external dependencies expected (all imports already in
   go.mod; `domain.ErrInfrastructure` is a stdlib sentinel)
2. `make fmt` — format all modified files
3. `make lint` — verify zero lint issues
4. `make test-unit` — all unit tests pass including new Phase 13 tests
5. `make test-system` — all system tests pass (C1 refactor changes error wrapping
   that system tests exercise; verify no regressions)
6. `make vulncheck` — no new vulnerabilities

**Constructor/Signature Changes**:
- `cache.New` gains `metric.Meter` parameter and `error` return — callers in
  `main.go` and all test files updated. Behavioral change: cache rejection is
  now metered.
- `isDBError` — implementation simplified to sentinel check; no signature change.
  Behavioral change: infrastructure error detection now depends on repo-layer
  wrapping rather than transport-layer type introspection.
- `wrapInfraError` — new package-private function in `postgres/errors.go`.
  Applied centrally in `dbInstrument.observe`.
- `domain.ErrInfrastructure` — new sentinel. No interface changes.
- `failingMeter` — test-only struct, field change from `failOnCall`/`callCount`
  to `failOnName`. No production code impact.
- `swapResponseLogger` — test-only helper. No production code impact.

## Complexity Tracking

No constitution violations requiring justification. The design uses the simplest
approach for each concern:
- Direct pgxpool queries (no ORM, no query builder)
- Simple map + RWMutex for cache (no external cache library)
- Linear scan for path rule evaluation (no trie)
- Single migration file for initial schema (no incremental per-table migrations)
- Same config pattern as 001-client-auditor (viper + YAML + env)
- Same transport patterns as 001-client-auditor (chi + middleware)

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ PASS. TDD order explicit in each phase. System tests per user story.
  Phase 9 follows TDD: tests written before implementation for F4, F5, F6 fixes.
  Phase 10 follows TDD: unit test written before each fix for C1-C2, H1-H6.
  Phase 11 follows TDD: unit tests before every fix; 5 missing negative-path system
  tests added (US2-AC4, US4-AC4, US5-AC3, US6-AC5, US7-AC3).
  Phase 12 follows TDD: unit tests precede every production-code change for R1-R12.
  Meter creation failure tests (R9) and concurrent test fix (R4) close residual
  test gaps from Phase 11.
  Phase 13 follows TDD: `wrapInfraError` unit tests before repo-layer wrapping (13A),
  error wrapping tests before service fixes (13C), cache rejection counter tests
  before cache changes (13D). Test isolation (13E) and name-based meter tests (13F)
  are test-infrastructure improvements that strengthen existing coverage.
- **§II Simple Design**: ✅ PASS. No unnecessary abstractions. Direct DB queries, simple cache,
  linear rule evaluation. OTel uses standard Go SDK patterns — no custom frameworks.
  Phase 10 fixes use stdlib patterns (`url.Redacted()`, `http.MaxBytesReader`).
  Phase 11: cache bounded growth uses simple sweep + size cap (no LRU library).
  AuditEmitter interface simplified by removing unused error return.
  Phase 12: reject-on-full cache cap chosen over LRU (simpler, no library). Actor
  field validation reuses the printable-ASCII pattern from Phase 11 M9. 499 status
  follows established Nginx convention (no custom status invention).
  Phase 13: `domain.ErrInfrastructure` is a simple sentinel error (idiomatic Go,
  no abstraction overhead). Cache rejection counter reuses existing OTel `metric.Meter`
  pattern. Test mutex helper is minimal infrastructure for race safety.
- **§III Layer Boundaries**: ✅ PASS. Domain (`internal/admin/domain`), Infrastructure
  (`internal/admin/postgres`, `internal/admin/cache`), Transport (`internal/admin/transport/http`),
  Application (`cmd/client-admin`) clearly separated. OTel instrumentation stays in
  the layer it observes (service metrics in service, DB metrics in repos). Phase 10 fixes
  stay within their respective layers (domain validation in domain, transport fixes in transport).
  Phase 11: constraint wrapping at repo layer (infra), actor validation at handler (transport),
  interface contract at domain — each fix within its correct layer.
  Phase 12: span error recording stays in service layer (R1, R6). Error logging stays in
  transport layer (R3). Actor validation stays in handler (R7). Cache hard cap stays in
  cache layer (R2). OTel shutdown stays in application layer (R11). Each fix within its
  correct layer.
  Phase 13: C1 fix eliminates the §III violation — transport layer no longer imports
  `pgconn`. Infrastructure error classification moved to repo layer via
  `wrapInfraError` in `dbInstrument.observe`. Transport layer uses
  `domain.ErrInfrastructure` sentinel (domain contract). Cache telemetry stays in
  cache layer (infra). Error wrapping stays in service layer. Each fix within its
  correct layer.
- **§IV Interface-Driven**: ✅ PASS. Interfaces at meaningful seams: 3 repository interfaces,
  1 authorization service interface, 1 audit emitter interface. No speculative interfaces.
  OTel `metric.Meter` and `trace.Tracer` are standard SDK interfaces — injectable and
  testable with noop implementations. Phase 10 adds no new interfaces. Phase 11: AuditEmitter
  interface updated to reflect honest contract (no error return). Service constructors gain
  error return per repo constructor pattern — consistent with §IV.
  Phase 12: no new interfaces. `AuthorizationCache.Len()` is a concrete method for test
  observability, not an interface addition. `validateActorField` is a package-private helper.
  Phase 13: `domain.ErrInfrastructure` is a sentinel error (the simplest Go contract for
  error classification), not an interface. Cache gains `metric.Meter` dependency — same
  OTel interface already used by services and repos. No new speculative interfaces.
- **§V Security/Errors/Observability**: ✅ PASS (after Phase 12). Auth deferred (documented).
  Fail-closed on DB failure: F4 fix + C2 fix ensures 503 for infrastructure pgx errors; C1
  Phase 11 fix ensures class-23 constraint violations are NOT misclassified as 503.
  Best-effort audit with logging + OTel counter (F2 fix); honest contract (C2 Phase 11 fix).
  All errors handled explicitly: F6 fix for writeJSON, H2 fix for `exists()` error propagation,
  H4 Phase 11 fix for OTel meter creation errors, M13 Phase 11 fix for shutdown exit code.
  Cross-client rule revocation blocked (F5 fix). RevokePathRule active-client guard added (H5
  Phase 11 fix). Actor identity validated (H3 Phase 11 fix). Log injection prevented via
  RequestID validation (M9 Phase 11 fix). Panic recovery includes stack trace (M11 Phase 11 fix).
  Structured logs, all 9 metrics, all 4 trace categories via Phase 9. Credential redaction
  in logs (C1 Phase 10 fix). No infrastructure leakage in API responses (H3, H5 Phase 10 fixes).
  Domain validation enforces Effect/PatternType consistency (H4 Phase 10 fix). Request body
  size limit prevents memory exhaustion (H6 Phase 10 fix). Cache bounded growth prevents
  memory leak (M10 Phase 11 fix).
  Phase 12 additions: CheckAuthorization traces now accurately report errors (R1). Cache
  enforces hard cap (R2). 503/500 error paths log underlying errors (R3). Audit traces
  record write failures (R6). Actor fields length-bounded and character-validated (R7).
  Client cancellation returns 499 not 503 (R8). OTel shutdown failure sets non-zero exit
  code (R11). Error wrapping consistent across all service methods (R5).
  Phase 13 additions: Transport layer decoupled from pgconn (C1) — infrastructure error
  detection via `domain.ErrInfrastructure` sentinel at repo layer. OTel shutdown bounded
  by timeout (H1) — process cannot hang indefinitely. Remaining bare error returns wrapped
  with context (H2). Cache hard-cap rejection now emits `admin_authz_cache_rejections_total`
  counter (H3) — operators can detect persistent cache saturation. Test logger swap
  serialized via mutex (H4) — `t.Parallel()` safe. Meter failure tests match on name
  not ordinal (H5) — resilient to constructor order changes.
  Phase 14 additions: Compile blockers fixed (range-over-int replaced). Deployment
  manifests gain writable audit volume. CLI migrated to cobra (constitution compliance).
  Config moved to /deploy. Unified Dockerfile builds all binaries. Race condition in
  active-client guard eliminated via atomic DB operations. PostgreSQL upgraded to 18.
  Pool config semantics corrected. Migration doc and gen_random_uuid documented.

### Phase 14: PR #8 Review Comment Fixes — Compile, Deploy, Architecture, Correctness

**Source**: GitHub PR #8 review comments (16 findings). PR was merged by mistake with
all comments unresolved. Merge reverted on main. This phase is a targeted fix of the
existing implementation — NOT a re-plan from scratch.

**Rationale**: These are the original PR review comments that were never addressed.
They span compile blockers, deployment failures, architecture misalignment with the
audit service and constitution, a behavioral race condition, version mismatches, and
config/doc inaccuracies.

| # | Category | Finding | Severity | Fix Scope |
|---|----------|---------|----------|-----------|
| 1 | Compile | `for i := range len(id)` in `middleware.go:36` | **P0** | Replace with traditional for loop |
| 2 | Compile | `for i := range len(s)` in `role.go:44` | **P0** | Replace with traditional for loop |
| 3 | Deploy | `readOnlyRootFilesystem: true` with no writable audit volume | **P0** | Add emptyDir volume mount for audit dir |
| 4 | Deploy | `audit.output_dir` in configmap points to non-writable path | **P0** | Resolved by #3 volume mount |
| 5 | Deploy | Same writable audit storage mount missing (Codex confirmation) | **P0** | Resolved by #3 volume mount |
| 6 | Arch | Must use cobra (not `flag`) — constitution Technical Standards | **P1** | Migrate `cmd/client-admin/main.go` to cobra |
| 7 | Arch | `config.yaml` should be in `/deploy` folder | **P1** | Move config to `deploy/`, update config loading |
| 8 | Arch | `Dockerfile.client-admin` — reuse generic Dockerfile | **P1** | Unify into single multi-binary Dockerfile |
| 9 | Arch | Architecture must be identical to audit service | **P1** | Align router middleware, health handler pattern |
| 10 | Behavior | Race: active-status guard and mutation are separate calls | **P1** | Atomic check-and-mutate in repository SQL |
| 11 | Version | PostgreSQL 16 used — should be 18 | **P1** | Update all references and test images |
| 12 | Version | Testcontainers use `postgres:16-alpine` | **P1** | Update to `postgres:18-alpine` |
| 13 | Config | `max_idle_conns` mapped to `pgxpool.MinConns` — semantics mismatch | **P2** | Rename config field to `min_conns` |
| 14 | Doc | `RunMigrations` doc says returns count but only returns error | **P2** | Fix doc comment |
| 15 | Doc | Migration uses `gen_random_uuid()` without `pgcrypto` | **P2** | Document: PG13+ core function, no extension needed |
| 16 | Deploy | Unified Dockerfile must also create writable audit dir | **P0** | Ensure `mkdir` and `chown` for audit path in unified Dockerfile |

#### 14A — Compile Blocker Fixes (#1, #2 — P0)

The `for i := range len(x)` syntax is valid Go 1.22+ (range-over-integer), but
the PR reviewers flagged it as a compile blocker. While technically valid with Go
1.26.2, this syntax is non-idiomatic and may confuse readers or break with older
analysis tools. Replace with traditional for loops for maximum clarity.

1. Update `internal/admin/transport/http/middleware.go:36`:
   - From: `for i := range len(id) {`
   - To: `for i := 0; i < len(id); i++ {`

2. Update `internal/admin/domain/role.go:44`:
   - From: `for i := range len(s) {`
   - To: `for i := 0; i < len(s); i++ {`

3. Verify: `go build ./...` succeeds. Run `make lint` to confirm no related
   warnings.

No test changes needed — existing tests exercise both functions.

#### 14B — Deployment Volume Mount Fix (#3, #4, #5, #16 — P0)

The deployment manifest sets `readOnlyRootFilesystem: true` (correct security
posture) but provides no writable volume for the audit output directory
(`/var/lib/agentkeeper/audit`). The configmap sets `audit.output_dir` to that
path, which is unwritable. The audit emitter will fail on first write.

1. Update `deploy/kustomize/client-admin/base/deployment.yaml`:
   - Add an `emptyDir` volume named `audit-data`:
     ```yaml
     volumes:
       - name: config
         configMap:
           name: client-admin-config
       - name: audit-data
         emptyDir: {}
     ```
   - Add volume mount to the container:
     ```yaml
     volumeMounts:
       - name: config
         mountPath: /etc/agentkeeper
         readOnly: true
       - name: audit-data
         mountPath: /var/lib/agentkeeper/audit
     ```

2. **Design note**: `emptyDir` is appropriate here because audit events from
   client-admin are best-effort (FR-016, Board Q-5). The primary audit store is
   the client-auditor service with PVC-backed persistence. If the client-admin
   pod restarts, losing its local best-effort audit buffer is acceptable. For
   production environments that require persistent client-admin audit files, an
   overlay can replace `emptyDir` with a PVC.

3. Verify: `kubectl apply --dry-run=client -f deploy/kustomize/client-admin/base/`
   should succeed with no schema errors.

#### 14C — Cobra Migration (#6 — P1, Constitution Compliance)

The constitution Technical Standards section mandates `cobra` for CLI and flag
parsing. Both `cmd/client-auditor/main.go` and `cmd/client-admin/main.go`
currently use the `flag` package. This phase migrates client-admin; the auditor
migration is tracked separately.

1. Add `github.com/spf13/cobra` to `go.mod` (already have `github.com/spf13/viper`).

2. Update `cmd/client-admin/main.go`:
   - Replace `flag.String("config", "", "path to config file")` + `flag.Parse()`
     with a cobra root command:
     ```go
     var cfgFile string

     func newRootCmd() *cobra.Command {
         cmd := &cobra.Command{
             Use:   "client-admin",
             Short: "Agentkeeper client administration service",
             RunE: func(cmd *cobra.Command, args []string) error {
                 return runServer(cfgFile)
             },
         }
         cmd.Flags().StringVar(&cfgFile, "config", "", "path to config file")
         return cmd
     }
     ```
   - Extract the existing `run()` body into `runServer(configPath string) error`
     that returns an error instead of an exit code.
   - Update `main()` to create and execute the root command:
     ```go
     func main() {
         if err := newRootCmd().Execute(); err != nil {
             os.Exit(1)
         }
     }
     ```

3. Update `cmd/client-admin/main_test.go` if it tests `run()` directly —
   adjust to test `runServer()` or the cobra command.

4. Verify: `go build ./cmd/client-admin` succeeds. `client-admin --help` prints
   cobra-generated usage. `client-admin --config /path/to/config.yaml` starts
   the server as before.

**Scope boundary**: The auditor service (`cmd/client-auditor/main.go`) also uses
`flag` but is part of the 001-client-auditor feature. Its cobra migration should
be tracked as a separate backlog item to avoid cross-feature changes on this branch.

#### 14D — Config File Location (#7 — P1)

The repo-root `config.yaml` serves as the client-admin development default. The
review requires config files to live under `/deploy`. The auditor service already
follows this pattern with `deploy/config.yaml`.

1. Move `config.yaml` (repo root) to `deploy/client-admin-config.yaml`:
   - This avoids collision with the existing `deploy/config.yaml` (auditor config)
   - Clear naming convention: `deploy/{service}-config.yaml`

2. Update `cmd/client-admin/config.go` config search paths:
   - From:
     ```go
     v.AddConfigPath(".")
     v.AddConfigPath("/etc/agentkeeper")
     ```
   - To:
     ```go
     v.AddConfigPath("/etc/agentkeeper")
     v.AddConfigPath("deploy")
     v.SetConfigName("client-admin-config")
     ```
   - The `/etc/agentkeeper` path remains for container deployments (configmap mount).
   - The `deploy` path supports local development (`go run ./cmd/client-admin`
     from repo root).

3. Update `Makefile` if it references `config.yaml` for local dev runs.

4. Update `specs/002-client-admin/quickstart.md` to reference the new path.

5. Verify: `go run ./cmd/client-admin` from repo root picks up `deploy/client-admin-config.yaml`.

#### 14E — Unified Dockerfile (#8 — P1)

The review requires a single generic Dockerfile that builds all service binaries,
rather than per-service Dockerfiles. This reduces duplication and ensures consistent
build settings.

1. Update the existing `Dockerfile` to build both binaries:
   ```dockerfile
   FROM golang:1.26-alpine AS builder

   RUN apk add --no-cache git ca-certificates

   WORKDIR /src
   COPY go.mod go.sum ./
   RUN go mod download

   COPY . .
   RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
       go build -ldflags="-s -w" -o /bin/client-auditor ./cmd/client-auditor && \
       go build -ldflags="-s -w" -o /bin/client-admin ./cmd/client-admin

   FROM alpine:3.21

   RUN apk add --no-cache ca-certificates tzdata \
       && addgroup -S agentkeeper && adduser -S agentkeeper -G agentkeeper

   COPY --from=builder /bin/client-auditor /usr/local/bin/client-auditor
   COPY --from=builder /bin/client-admin /usr/local/bin/client-admin

   RUN mkdir -p /var/lib/agentkeeper/audit \
       && chown -R agentkeeper:agentkeeper /var/lib/agentkeeper

   USER agentkeeper

   EXPOSE 8080 8081
   ```
   - No `ENTRYPOINT` or `CMD` — each Kustomize deployment overrides the command
     via `args` or `command` in the pod spec.
   - Alternatively, Kustomize overlays can set the entrypoint per service.

2. Delete `Dockerfile.client-admin`.

3. Update Kustomize deployment manifests to specify the command:
   - `deploy/kustomize/base/deployment.yaml` (auditor):
     add `command: ["client-auditor"]` and `args: ["--config", "/etc/agentkeeper/config.yaml"]`
   - `deploy/kustomize/client-admin/base/deployment.yaml`:
     add `command: ["client-admin"]` and `args: ["--config", "/etc/agentkeeper/config.yaml"]`

4. Update `Makefile` docker build targets to use the unified Dockerfile.

5. Verify: `docker build .` succeeds and produces an image containing both binaries.

#### 14F — Handler Architecture Alignment (#9 — P1)

The review requests client-admin architecture to match the audit service. The key
structural differences are in the router middleware stack and health handler
integration. The handler method structure (CRUD operations vs event ingestion)
is necessarily different due to different API surfaces, but the middleware wiring
and handler composition patterns must align.

1. **Health handler consolidation**: Merge `HealthHandler` into the main `Handler`
   struct, matching the audit service pattern where `HandleHealth` is a method on
   `Handler`:
   - Move `health.go` `ServeHTTP` logic into a `Handler.HandleHealth` method
   - Pass `*pgxpool.Pool` (or a `Pinger` interface) to `Handler` constructor
   - Remove the separate `HealthHandler` struct
   - Update `NewRouter` signature: remove `health *HealthHandler` parameter

2. **Router middleware alignment**: The audit service router uses chi's built-in
   `middleware.RealIP` and `middleware.RequestID`. Client-admin uses a custom
   `RequestID` middleware with validation (added in Phase 11 M9 fix). The custom
   middleware is superior (log injection protection) — keep it, but add
   `middleware.RealIP` for consistency:
   ```go
   r.Use(middleware.RealIP)
   r.Use(RequestID)
   ```

3. Update `cmd/client-admin/main.go` to construct `Handler` with the pool/pinger
   and remove separate `HealthHandler` creation.

4. Update handler unit tests to reflect the consolidated constructor.

5. Verify: all existing unit tests pass. Health endpoint still works as before.

**Scope note**: The audit service `writeJSON(w, logger, status, body)` passes the
logger explicitly, while client-admin uses a package-level `responseLogger` (with
thread-safe swap helper from Phase 13 H4 fix). Both patterns are valid; the
package-level approach was chosen to avoid threading the logger through every
response helper. No change here — the functional behavior and thread safety are
equivalent.

#### 14G — Race Condition Fix (#10 — P1)

`requireActiveClient` performs a `SELECT` to check client status, then the caller
performs a separate `INSERT`/`UPDATE`/`DELETE`. Between the two queries, a
concurrent request could soft-delete the client, causing the mutation to operate
on a non-active client.

**Design**: The simplest fix per constitution §II is to make the status check
part of the mutation query itself, eliminating the TOCTOU (time-of-check/time-of-use)
window. This avoids introducing explicit transaction management at the service layer.

1. **Repository-level atomic guards** — update all repository write methods that
   currently depend on `requireActiveClient`:

   - `ClientRoleRepository.Assign` (`postgres/client_role_repo.go`):
     Change INSERT to include a subquery that verifies client status:
     ```sql
     INSERT INTO client_roles (client_id, role_id, assigned_at, assigned_by)
     SELECT $1, $2, $3, $4
     WHERE EXISTS (SELECT 1 FROM clients WHERE id = $1 AND status = 'active')
     ON CONFLICT (client_id, role_id) DO NOTHING
     ```
     If the subquery returns no rows (client not active), the INSERT inserts 0 rows.
     Check `rowsAffected == 0` and return `domain.ErrClientNotActive`.
     Handle the ON CONFLICT case: if the assignment already exists, this is
     idempotent (FR-007), so 0 rows is ambiguous. Resolve by querying the
     assignment after a 0-row insert to distinguish idempotent from not-active.

   - `PathRuleRepository.Grant` (`postgres/path_rule_repo.go`):
     Change INSERT to include active-client subquery:
     ```sql
     INSERT INTO path_rules (id, client_id, pattern, pattern_type, effect, created_by)
     SELECT $1, $2, $3, $4, $5, $6
     WHERE EXISTS (SELECT 1 FROM clients WHERE id = $2 AND status = 'active')
     ```
     Check `rowsAffected == 0` and return `domain.ErrClientNotActive` (after
     verifying the 0 is not from a unique constraint violation on pattern).

   - `PathRuleRepository.Revoke` (`postgres/path_rule_repo.go`):
     Add a JOIN to the DELETE query:
     ```sql
     DELETE FROM path_rules pr
     USING clients c
     WHERE pr.id = $1 AND pr.client_id = $2
       AND c.id = pr.client_id AND c.status = 'active'
     ```
     Check `rowsAffected == 0`: either rule not found, wrong client, or
     client not active. Disambiguate with a follow-up SELECT if needed.

   - `ClientRoleRepository.Revoke` (`postgres/client_role_repo.go`):
     Same pattern as PathRule revoke — JOIN with clients table in DELETE.

   - `ClientRepository.Delete` (`postgres/client_repo.go`):
     The soft-delete UPDATE already targets the specific client. Add
     `AND status = 'active'` to the WHERE clause:
     ```sql
     UPDATE clients SET status = 'deleted', deleted_at = now(), updated_at = now()
     WHERE id = $1 AND status = 'active'
     ```
     Check `rowsAffected == 0` and return `domain.ErrNotFound` (client not found
     or already deleted).

2. **Service-level simplification**: Once the repositories perform atomic
   active-client checks, the `requireActiveClient` method is no longer the
   sole guard. Keep it as a fast-fail optimization (avoids the full mutation
   query when the client is clearly not active), but the correctness guarantee
   now lives at the DB level.

3. **Unit tests**: Write tests for each repository method verifying:
   - Mutation succeeds when client is active
   - Mutation returns `ErrClientNotActive` when client is deleted
   - Mutation is atomic (no TOCTOU window) — test by soft-deleting between
     the `requireActiveClient` call and the mutation (this requires injecting
     a delay or using a concurrent test pattern)

4. **System test**: Add a scenario to `tests/system/us2_path_rules_test.go` or
   a new concurrent test file that:
   - Creates a client
   - Launches two concurrent requests: one soft-deletes, one grants a path rule
   - Asserts no path rule exists for a deleted client (the grant either
     succeeds before deletion or fails with ErrClientNotActive)

#### 14H — PostgreSQL Version Update (#11, #12 — P1)

The spec and plan reference PostgreSQL 16+, but the review requires PostgreSQL 18.

1. Update `specs/002-client-admin/plan.md` (this file):
   - Technical Context: change `PostgreSQL 16+` to `PostgreSQL 18+`

2. Update `specs/002-client-admin/quickstart.md`:
   - Change `postgres:16` to `postgres:18` in the docker run example

3. Update `internal/admin/postgres/testhelper_test.go`:
   - Change `"postgres:16-alpine"` to `"postgres:18-alpine"`

4. Update `tests/system/admin_helpers_test.go`:
   - Change `"postgres:16-alpine"` to `"postgres:18-alpine"`

5. Update `specs/002-client-admin/data-model.md` if it references PG16.

6. Verify: `make test-unit` and `make test-system` pass with PG18 containers.
   PG18 is backward-compatible with the schema; no migration changes needed.

#### 14I — Pool Config Semantics Fix (#13 — P2)

`DatabaseConfig.MaxIdleConns` is mapped to `pgxpool.MinConns` in `connectDB`.
These have different semantics:
- `MaxIdleConns`: "maximum connections allowed to remain idle" (implies a ceiling)
- `MinConns`: "minimum connections kept alive in the pool" (implies a floor)

The current mapping causes confusion. An operator setting `max_idle_conns: 5`
expects at most 5 idle connections, but `MinConns: 5` means "always keep at
least 5 connections open".

1. Rename the config field in `cmd/client-admin/config.go`:
   - From: `MaxIdleConns int32 \`mapstructure:"max_idle_conns"\``
   - To: `MinConns int32 \`mapstructure:"min_conns"\``

2. Update `setDefaults` in `config.go`:
   - From: `v.SetDefault("database.max_idle_conns", 5)`
   - To: `v.SetDefault("database.min_conns", 5)`

3. Update `connectDB` in `main.go`:
   - From: `poolCfg.MinConns = cfg.Database.MaxIdleConns`
   - To: `poolCfg.MinConns = cfg.Database.MinConns`

4. Update `deploy/kustomize/client-admin/base/configmap.yaml` if it references
   this field.

5. Update `deploy/client-admin-config.yaml` (after 14D move).

6. Verify: config loading works with the renamed field. Existing env var
   `AGENTKEEPER_DATABASE_MIN_CONNS` overrides correctly.

#### 14J — RunMigrations Doc Fix (#14 — P2)

The `RunMigrations` doc comment says "It returns the number of applied migrations
or an error" but the function signature is `func RunMigrations(databaseURL string) error`.

1. Update `internal/admin/postgres/migrate.go:17-19`:
   - From: `// RunMigrations applies all pending database migrations to the PostgreSQL
     // instance at the given DSN. It returns the number of applied migrations or
     // an error.`
   - To: `// RunMigrations applies all pending database migrations to the PostgreSQL
     // instance at the given DSN. It returns an error if migration fails;
     // nil when all migrations are applied successfully or no changes are needed.`

No test changes needed — this is a doc-only fix.

#### 14K — gen_random_uuid() Documentation (#15 — P2)

The review flags `gen_random_uuid()` usage without a `pgcrypto` extension.
However, `gen_random_uuid()` has been a core PostgreSQL function since
PostgreSQL 13 (moved from `pgcrypto` to `pg_proc`). Since the target is now
PostgreSQL 18 (per #11), no extension is required.

1. Add a documentation comment to `internal/admin/postgres/migrations/001_initial.up.sql`:
   ```sql
   -- gen_random_uuid() is a core PostgreSQL function since PG13.
   -- No pgcrypto extension is required for PG18+.
   ```

2. No schema changes needed — the migration is correct as-is.

#### 14L — Validation

1. `go build ./...` — verify compile blockers are resolved
2. `go mod tidy` — pick up cobra dependency
3. `make fmt` — format all modified files
4. `make lint` — verify zero lint issues
5. `make test-unit` — all unit tests pass with PG18 containers and new repo tests
6. `make test-system` — all system tests pass with PG18 containers
7. `make vulncheck` — no new vulnerabilities
8. `docker build .` — unified Dockerfile builds successfully
9. `kubectl apply --dry-run=client` — deployment manifests validate

**Constructor/Signature Changes**:
- `Handler` gains `Pinger` dependency (pool or interface), loses separate
  `HealthHandler`. `NewHandler` and `NewRouter` signatures change. All callers
  (`main.go`, test files) updated.
- `DatabaseConfig.MaxIdleConns` renamed to `MinConns`. Config field name change
  requires updating any existing deployment configs.
- `run()` replaced by `runServer(configPath string) error` + cobra command.
  `main()` simplified. Test files updated.
- Repository `Assign`, `Grant`, `Revoke`, `Delete` methods gain atomic
  active-client checks in SQL. No Go signature changes; behavioral change only.
- `config.yaml` moved to `deploy/client-admin-config.yaml`. Search paths updated.
- `Dockerfile.client-admin` deleted. `Dockerfile` builds all binaries.
