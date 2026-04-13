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

- **§I Test-First**: ✅ TDD order explicit in each phase. System tests per user story.
- **§II Simple Design**: ✅ No unnecessary abstractions. Direct DB queries, simple cache,
  linear rule evaluation.
- **§III Layer Boundaries**: ✅ Domain (`internal/admin/domain`), Infrastructure
  (`internal/admin/postgres`, `internal/admin/cache`), Transport (`internal/admin/transport/http`),
  Application (`cmd/client-admin`) clearly separated.
- **§IV Interface-Driven**: ✅ Interfaces at meaningful seams: 3 repository interfaces,
  1 authorization service interface, 1 audit emitter interface. No speculative interfaces.
- **§V Security/Errors/Observability**: ✅ Auth deferred (documented). Fail-closed on DB
  failure. Best-effort audit with logging + metrics. All errors handled explicitly.
  Structured logs, metrics, traces designed for all operations.
