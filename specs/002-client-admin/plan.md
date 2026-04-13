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
**Storage**: PostgreSQL 16+ with 4 tables (clients, roles, client_roles, path_rules)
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
  All required make targets planned. Note: cobra is not used — the service uses flag + viper
  (same as 001-client-auditor) since there are no subcommands.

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
go.mod                            # Updated with new dependencies (pgx, migrate)
go.sum
Makefile                          # Updated with client-admin build target
config.yaml                       # Default configuration for client-admin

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
    └── main.go                   # Binary entrypoint: config → DB → repos → services → server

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
- **§II Simple Design**: ✅ PASS. No unnecessary abstractions. Direct DB queries, simple cache,
  linear rule evaluation. OTel uses standard Go SDK patterns — no custom frameworks.
  Phase 10 fixes use stdlib patterns (`url.Redacted()`, `http.MaxBytesReader`).
  Phase 11: cache bounded growth uses simple sweep + size cap (no LRU library).
  AuditEmitter interface simplified by removing unused error return.
  Phase 12: reject-on-full cache cap chosen over LRU (simpler, no library). Actor
  field validation reuses the printable-ASCII pattern from Phase 11 M9. 499 status
  follows established Nginx convention (no custom status invention).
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
- **§IV Interface-Driven**: ✅ PASS. Interfaces at meaningful seams: 3 repository interfaces,
  1 authorization service interface, 1 audit emitter interface. No speculative interfaces.
  OTel `metric.Meter` and `trace.Tracer` are standard SDK interfaces — injectable and
  testable with noop implementations. Phase 10 adds no new interfaces. Phase 11: AuditEmitter
  interface updated to reflect honest contract (no error return). Service constructors gain
  error return per repo constructor pattern — consistent with §IV.
  Phase 12: no new interfaces. `AuthorizationCache.Len()` is a concrete method for test
  observability, not an interface addition. `validateActorField` is a package-private helper.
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
