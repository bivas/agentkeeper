# Implementation Plan: Session Manager

**Branch**: `003-session-manager` | **Date**: 2026-04-14 | **Spec**: `specs/003-session-manager/spec.md`
**Input**: Feature specification from `specs/003-session-manager/spec.md`

## Summary

Build the session-manager service: a Go microservice providing session lifecycle
management — token issuance, validation (hot-path), refresh, revocation, and
auto-expiry. PostgreSQL-backed persistence with versioned migrations, optional
in-process write-through cache for sub-10ms validation, bcrypt-based client
authentication behind a pluggable interface, client registry integration via HTTP
to client-admin, background expiry sweep, best-effort audit event emission via the
existing `pkg/audit` Go SDK, and Kubernetes deployment with Kustomize. The design
follows the same layered architecture established by 001-client-auditor and
002-client-admin.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod; latest stable per constitution)
**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission), golang.org/x/crypto/bcrypt (credential hashing)
**Storage**: PostgreSQL 16+ with 2 tables (sessions, client_credentials)
**Testing**: Go `testing` + testify for unit tests; Testcontainers with PostgreSQL module for system tests; httptest for client registry mock
**Target Platform**: Linux containers on Kubernetes
**Project Type**: Go microservice (`cmd/session-manager`) consuming `pkg/audit` library and calling client-admin over HTTP
**Performance Goals**: Session validation <10ms p99 with cache (SC-002), <50ms p99 without cache (SC-003)
**Constraints**: Single replica per environment; in-process cache (not distributed); opaque tokens only (no JWT)
**Scale/Scope**: Single service, ~30 Go source files, 7 HTTP endpoints, 6 user stories, 20 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (§III)**: ✅ PASS. Four distinct layers:
  - **Domain**: `internal/session/domain/` — entity types, validation, repository interfaces, service interfaces
  - **Infrastructure**: `internal/session/postgres/` — PostgreSQL repository implementations; `internal/session/cache/` — validation cache; `internal/session/registry/` — client registry HTTP client
  - **Transport**: `internal/session/transport/http/` — HTTP handlers, routing, middleware
  - **Application**: `cmd/session-manager/` — wiring, config loading, lifecycle, background sweep
  Business rules (authentication, validation logic, expiry evaluation) never appear in HTTP handlers or database code.

- **Simplest design (§II)**: ✅ PASS. Direct pgxpool queries (no ORM). Simple map-based
  optional cache (same pattern as admin service). Bcrypt for credential hashing (standard
  library extension). SHA-256 for token hashing (stdlib). No JWT. No external cache system.
  Background sweep is a goroutine with a ticker. Client registry integration via plain
  HTTP client.

- **Interface seams at meaningful boundaries (§IV)**: ✅ PASS. Interfaces at:
  - `SessionRepository` — testability: mock DB in service tests
  - `CredentialRepository` — testability: mock DB in service tests
  - `SessionService` — testability: mock in handler tests
  - `Authenticator` — substitution: pluggable auth methods per FR-014
  - `ClientRegistryClient` — testability: mock external service; substitution boundary
  - `AuditEmitter` — testability: mock audit in service tests; decouples from pkg/audit
  - `SessionCache` — testability: mock cache; optional enablement per FR-011
  No other interfaces introduced speculatively.

- **Security, errors, observability (§V)**: ✅ PASS.
  - Admin API auth deferred to service mesh (consistent with client-admin, spec assumptions)
  - Raw tokens never persisted — only SHA-256 hashes (FR-008)
  - Credential secrets stored as bcrypt hashes (FR-014 research decision)
  - All errors handled explicitly (FR-016) — no silent drops
  - Fail-closed on DB failure: health probe → 503, K8s restarts pod
  - Fail-closed on client registry unavailability: session creation returns 503
  - Best-effort audit emission: log failure, increment metric, proceed (FR-009)
  - Structured logging via zap (FR-017)
  - OpenTelemetry metrics and traces on all endpoints, DB operations, and cache (FR-017)
  - Cache graceful degradation: unavailable cache falls back to DB-only (FR-011)

- **TDD execution order (§I)**: ✅ PASS. Plan follows test-first order:
  1. Domain types and validation (unit tests first)
  2. Repository implementations (unit tests with test DB)
  3. Service layer with authentication and session logic (unit tests with mocks)
  4. HTTP handlers (unit tests with mock services)
  5. System tests per user story (Testcontainers)

- **Required toolchain (constitution Technical Standards)**: ✅ PASS. All mandated tools
  included: viper, zap, OpenTelemetry, testing + testify, golangci-lint, gofmt, goimports.
  All required make targets planned. Note: cobra is not used — the service uses flag + viper
  (same as client-auditor and client-admin) since there are no subcommands.

## Project Structure

### Documentation (this feature)

```text
specs/003-session-manager/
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
go.mod                            # Updated with golang.org/x/crypto/bcrypt
go.sum
Makefile                          # Updated with session-manager build target

internal/
└── session/
    ├── domain/
    │   ├── session.go            # Session entity, SessionStatus, validation
    │   ├── credential.go         # ClientCredential entity, CredentialStatus, validation
    │   ├── errors.go             # Domain error types (mirrors admin pattern + session-specific)
    │   ├── repository.go         # SessionRepository, CredentialRepository interfaces
    │   └── service.go            # SessionService, Authenticator, ClientRegistryClient, AuditEmitter interfaces
    ├── postgres/
    │   ├── session_repo.go       # SessionRepository PostgreSQL implementation
    │   ├── credential_repo.go    # CredentialRepository PostgreSQL implementation
    │   ├── instrument.go         # Shared DB instrumentation (OTel metrics/traces)
    │   ├── errors.go             # Infrastructure error wrapping
    │   ├── migrate.go            # Migration runner (golang-migrate)
    │   └── migrations/
    │       ├── 001_initial.up.sql    # sessions + client_credentials tables
    │       └── 001_initial.down.sql
    ├── service/
    │   ├── session_service.go    # Session lifecycle: create, validate, refresh, revoke, get, sweep
    │   ├── authenticator.go      # Bcrypt-based Authenticator implementation
    │   └── audit_emitter.go      # AuditEmitter wrapping pkg/audit.Auditor
    ├── cache/
    │   └── session_cache.go      # Optional write-through validation cache
    ├── registry/
    │   └── client.go             # HTTP client for client-admin (ClientRegistryClient impl)
    └── transport/
        └── http/
            ├── handler.go        # Request handlers for all endpoints
            ├── routes.go         # Router setup with chi
            ├── middleware.go     # Request logging, metrics, panic recovery
            ├── response.go       # Shared response/error helpers
            └── health.go         # /healthz handler with DB + cache ping

cmd/
└── session-manager/
    ├── main.go                   # Binary entrypoint: config → DB → repos → services → sweep → server
    ├── config.go                 # Viper-based configuration struct
    └── otel.go                   # OTel provider setup

deploy/
└── kustomize/
    └── session-manager/
        └── base/
            ├── kustomization.yaml
            ├── deployment.yaml
            ├── service.yaml
            └── configmap.yaml

tests/
└── system/
    ├── session_helpers_test.go       # Shared test helpers for session-manager system tests
    ├── us1_session_create_test.go    # US-1: Client session authentication
    ├── us2_session_validate_test.go  # US-2: Session validation (hot-path)
    ├── us3_session_refresh_test.go   # US-3: Session refresh
    ├── us4_session_revoke_test.go    # US-4: Operator session revocation
    ├── us5_session_expiry_test.go    # US-5: Automatic session expiry
    └── us6_session_status_test.go    # US-6: Session status retrieval
```

**Structure Decision**: Service-scoped internal package (`internal/session/`) following
the same pattern as `internal/admin/` from 002. Domain entities, repository interfaces,
and service interfaces live in `domain/`. PostgreSQL implementations in `postgres/`.
Client registry HTTP client in `registry/` (new infra package for cross-service
communication). The `pkg/audit` library is consumed directly for audit emission.
A new dependency on `golang.org/x/crypto/bcrypt` is added for credential hashing.

## Requirement Traceability

| Req    | Component                           | Design Element                                              |
|--------|-------------------------------------|-------------------------------------------------------------|
| FR-001 | `service/session_service.go`        | `Create()` generates token, hashes it, persists session     |
| FR-002 | `service/session_service.go`        | `Validate()` returns client ID, roles, status, remaining TTL |
| FR-003 | `service/session_service.go`        | `Refresh()` extends expiry by configured TTL                |
| FR-004 | `service/session_service.go`        | `RevokeByClient()` revokes all active sessions for client   |
| FR-005 | `service/session_service.go`        | `Create()` sets expiresAt = now + configurable TTL          |
| FR-006 | `service/session_service.go`        | `SweepExpired()` background goroutine marks expired sessions |
| FR-007 | `service/session_service.go`        | `Get()` returns session metadata by ID                      |
| FR-008 | `service/session_service.go`        | SHA-256 hash of token; raw token returned once, never stored |
| FR-009 | `service/audit_emitter.go`          | Emits events for create, create-denied, refresh, revoke, expire |
| FR-010 | `service/session_service.go`        | Denied validations always audited; success configurable      |
| FR-011 | `cache/session_cache.go`            | Write-through cache with TTL + graceful degradation          |
| FR-012 | `registry/client.go`               | HTTP client to client-admin for status and role resolution   |
| FR-013 | `transport/http/handler.go`         | `DELETE /v1/sessions/by-client/{clientId}` endpoint          |
| FR-014 | `service/authenticator.go`          | `Authenticator` interface + bcrypt shared-secret impl        |
| FR-015 | (no code)                           | No session limit enforced; unlimited per client              |
| FR-016 | All files                           | No silenced errors; constitution §V enforced                 |
| FR-017 | `transport/http/middleware.go`       | zap structured logs + OTel spans/metrics                     |
| FR-018 | Architecture                        | Domain/Infrastructure/Transport/Application separation       |
| FR-019 | `transport/http/health.go`          | `/healthz` with DB ping + optional cache ping                |
| FR-020 | `cmd/session-manager/main.go`       | Signal handling + graceful shutdown + sweep stop + drain      |

## User Story Coverage

| Story | Description                     | Unit Tests                                              | System Test                                              |
|-------|---------------------------------|---------------------------------------------------------|----------------------------------------------------------|
| US-1  | Client session authentication   | Authenticator, service create, handler, audit           | TC: POST /sessions → verify DB + audit event             |
| US-2  | Session validation (hot-path)   | Validate active/expired/revoked/unknown, cache hit/miss | TC: Create → validate → revoke → validate again          |
| US-3  | Session refresh                 | Refresh active, reject expired/revoked                  | TC: Create → refresh → verify new expiry                 |
| US-4  | Operator session revocation     | Revoke all for client, cache invalidation               | TC: Create multiple → revoke → validate all invalid      |
| US-5  | Automatic session expiry        | Sweep marks expired, audit events                       | TC: Create with short TTL → wait → validate → sweep      |
| US-6  | Session status retrieval        | Get active/revoked/not-found                            | TC: Create → get → revoke → get again                    |

## Implementation Order (TDD)

The implementation follows test-first order per Constitution §I. Each phase writes
failing tests first, then implementation to make them pass.

### Phase 1: Foundation — Domain Types and Validation

1. Define `Session`, `SessionStatus`, validation rules
2. Write session validation unit tests (valid/invalid states, expiry checks)
3. Define `ClientCredential`, `CredentialStatus`, validation rules
4. Write credential validation unit tests
5. Define domain error types (`ErrNotFound`, `ErrConflict`, `ErrSessionExpired`,
   `ErrSessionRevoked`, `ErrUnauthorized`, `ErrClientNotActive`, `ErrInfrastructure`)
6. Define `ValidationError` and `FieldError` (same pattern as admin domain)
7. Define repository interfaces (`SessionRepository`, `CredentialRepository`)
8. Define service interfaces (`SessionService`, `Authenticator`, `ClientRegistryClient`,
   `SessionCache`, `AuditEmitter`)

### Phase 2: Infrastructure — PostgreSQL Repositories

1. Create migration SQL files (sessions + client_credentials tables with indexes)
2. Create shared DB instrumentation helper (`instrument.go`, `errors.go`)
3. Write `SessionRepository` unit tests using Testcontainers PostgreSQL
4. Implement `SessionRepository`:
   - `Create(ctx, session) error` — insert session row
   - `GetByID(ctx, id) (*Session, error)` — fetch by primary key
   - `GetByTokenHash(ctx, tokenHash) (*Session, error)` — fetch by token hash (hot-path)
   - `UpdateLastActivity(ctx, id, time) error` — touch last_activity_at
   - `RefreshExpiry(ctx, id, newExpiresAt) error` — extend session expiry
   - `RevokeByClient(ctx, clientID) (int, error)` — revoke all active sessions, return count
   - `SweepExpired(ctx) ([]uuid.UUID, error)` — mark expired sessions, return IDs
5. Write `CredentialRepository` unit tests using Testcontainers PostgreSQL
6. Implement `CredentialRepository`:
   - `Create(ctx, credential) error` — insert credential row
   - `GetActiveByClientID(ctx, clientID) ([]ClientCredential, error)` — active credentials
   - `UpdateLastUsed(ctx, id, time) error` — touch last_used_at
7. Implement migration runner (golang-migrate with embedded SQL, same as admin)

### Phase 3: Infrastructure — Client Registry HTTP Client

1. Write `ClientRegistryClient` unit tests using `httptest` server
2. Implement `registry/client.go`:
   - `GetClient(ctx, clientID) (*RegistryClient, error)` — calls `GET /v1/clients/{id}`
   - Maps client-admin response to domain struct (ID, status, roles)
   - Returns `ErrClientNotActive` for suspended/deleted clients
   - Returns `ErrInfrastructure` for network/5xx failures
   - Includes OTel span `registry.get_client` and timeout

### Phase 4: Service — Authentication, Session Logic, Cache

1. Write `SessionCache` unit tests (store, retrieve, TTL expiry, invalidation, disabled mode)
2. Implement `cache/session_cache.go` (map + RWMutex, configurable TTL, per-client invalidation)
3. Write `Authenticator` unit tests (valid secret, invalid secret, no credentials, revoked credential)
4. Implement `service/authenticator.go` (bcrypt.CompareHashAndPassword against active credentials)
5. Write `SessionService` unit tests with mock repos, cache, authenticator, registry, audit:
   - Create: authenticate → resolve client → generate token → hash → persist → audit → return
   - Validate: hash token → cache check → DB fallback → check status/expiry → return result
   - Refresh: get session → check active → extend expiry → update cache → audit
   - RevokeByClient: revoke all in DB → invalidate cache → audit each
   - Get: fetch by ID → return metadata
   - SweepExpired: query expired → mark expired → audit each
6. Implement `SessionService` with all methods
7. Write `AuditEmitter` unit tests (success, failure with best-effort, metrics)
8. Implement `AuditEmitter` wrapping `pkg/audit.Auditor` (same pattern as admin)

### Phase 5: Transport — HTTP API

1. Write handler unit tests with mock services
2. Implement session handlers:
   - `POST /v1/sessions` — create session (authenticate + issue token)
   - `POST /v1/sessions/validate` — validate token (hot-path)
   - `POST /v1/sessions/{sessionId}/refresh` — refresh session
   - `DELETE /v1/sessions/by-client/{clientId}` — revoke all sessions for client
   - `GET /v1/sessions/{sessionId}` — get session status
3. Implement credential handler:
   - `POST /v1/credentials` — provision client credential
4. Implement health handler (`GET /healthz` with DB ping + optional cache status)
5. Wire middleware (otelhttp, request ID, panic recovery, request logging)
6. Write middleware unit tests
7. Implement response helpers: `writeServiceError` mapping domain errors to HTTP status codes:
   - `ValidationError` → 400
   - `ErrUnauthorized` → 401
   - `ErrNotFound` → 404
   - `ErrSessionExpired` / `ErrSessionRevoked` → 410
   - `ErrClientNotActive` → 422
   - `context.Canceled` → 499
   - `ErrInfrastructure` → 503
   - else → 500

### Phase 6: Application — Wiring and Config

1. Define configuration struct (database, session, cache, client_registry, audit,
   server, log, otel sections)
2. Implement viper-based config loading with `AGENTKEEPER_` env prefix
3. Implement `otel.go`: OTel provider setup (meter + tracer)
4. Implement `main.go`:
   - Config → logger → OTel → pgxpool → migrate → repos → audit →
     cache (if enabled) → authenticator → registry client → session service →
     handler → health handler → router → http.Server → sweep goroutine → signal handling
5. Implement graceful shutdown: stop sweep → stop server → close auditor →
   close OTel → close DB pool
6. Implement background sweep goroutine with configurable interval and context cancellation

### Phase 7: Deployment

1. Create `Dockerfile.session-manager` (multi-stage build)
2. Create Kustomize base manifests (Deployment, Service, ConfigMap)
3. Update Makefile with session-manager build target (`build-session`, `docker-build-session`)

### Phase 8: System Tests

1. US-1 system test: Provision credential → authenticate → verify session in DB → verify audit
2. US-2 system test: Create session → validate (valid) → revoke → validate (invalid) →
   test expired/unknown tokens. With cache enabled: verify cache hit on repeated validation.
   With cache unavailable: verify graceful degradation.
3. US-3 system test: Create session → refresh → verify new expiry → expire session →
   attempt refresh → verify 410
4. US-4 system test: Create multiple sessions → revoke all → validate each → verify all invalid →
   verify audit events per session
5. US-5 system test: Create session with short TTL → wait → validate (expired) → trigger sweep →
   verify DB status → verify audit events
6. US-6 system test: Create session → get status → revoke → get status (shows revoked) →
   get nonexistent → verify 404

### Phase 9: Quality and Validation

1. Verify all make targets pass: `make fmt`, `make lint`, `make test-unit`,
   `make test-system`, `make vulncheck`
2. Verify test coverage meets minimum threshold
3. Cross-reference implementation against all 20 functional requirements
4. Cross-reference implementation against all 8 success criteria

## Observability Design

### Log Events

| Event Name                       | Level | When                                      |
|----------------------------------|-------|-------------------------------------------|
| `session.create.success`         | Info  | Session created successfully               |
| `session.create.denied`          | Warn  | Authentication denied (bad creds/inactive) |
| `session.validate.success`       | Debug | Token validated successfully (configurable)|
| `session.validate.denied`        | Info  | Token validation failed                    |
| `session.refresh.success`        | Info  | Session refreshed                          |
| `session.revoke.success`         | Info  | Sessions revoked for client                |
| `session.sweep.completed`        | Info  | Background sweep completed                 |
| `session.audit.emit_failed`      | Error | Audit event emission failed                |
| `session.registry.call_failed`   | Error | Client registry call failed                |
| `session.cache.degraded`         | Warn  | Cache unavailable, falling back to DB      |

### Metrics

| Metric Name                                 | Type      | Labels                    |
|---------------------------------------------|-----------|---------------------------|
| `session_http_request_duration_seconds`      | Histogram | method, path, status_code |
| `session_db_query_duration_seconds`          | Histogram | operation, table          |
| `session_create_total`                       | Counter   | status (success/denied)   |
| `session_validate_total`                     | Counter   | result (valid/expired/revoked/not_found) |
| `session_validate_duration_seconds`          | Histogram | source (cache/db)         |
| `session_refresh_total`                      | Counter   | status (success/rejected) |
| `session_revoke_total`                       | Counter   | —                         |
| `session_sweep_expired_total`                | Counter   | —                         |
| `session_cache_hits_total`                   | Counter   | —                         |
| `session_cache_misses_total`                 | Counter   | —                         |
| `session_audit_emit_total`                   | Counter   | status (success/failure)  |
| `session_registry_call_duration_seconds`     | Histogram | operation                 |

### Trace Spans

| Span Name            | Parent    | Attributes                              |
|----------------------|-----------|-----------------------------------------|
| `session.create`     | HTTP span | client_id                               |
| `session.validate`   | HTTP span | source (cache/db)                       |
| `session.refresh`    | HTTP span | session_id                              |
| `session.revoke`     | HTTP span | client_id, revoked_count                |
| `session.sweep`      | (root)    | expired_count                           |
| `db.query`           | Parent op | db.operation, db.table                  |
| `registry.get_client`| Parent op | client_id                               |
| `audit.emit`         | Parent op | action                                  |

### Phase 10: Code Review Remediation — Critical & Security (R-001, R-002, R-005, R-006, R-008)

Source: Code Reviewer findings from AGE-166 (second review cycle).

1. **R-001 + R-002 + R-005 — Sentinel error comparison bugs**: Replace all `err == domain.Err*`
   and `err != domain.Err*` comparisons with `errors.Is()`. Affected locations:
   - `session_service.go:161` — `err != domain.ErrInfrastructure` in `Create` (registry path).
     The `!=` check always fails for wrapped errors, causing infrastructure errors to be
     falsely audited as `session.create-denied`. The else branch (span recording) is dead code.
   - `session_service.go:302` — `err == domain.ErrNotFound` in `Validate` (DB lookup path).
     Wrapped not-found errors fall through to a 500 instead of the correct not-found handling.
   - `session_service.go:409` — `err == domain.ErrInfrastructure` in `evaluateSession`.
     During registry outage with wrapped errors, the `==` check fails and the code falls through
     to creating a `RegistryClient{Roles: nil}`, validating the session as **valid with nil
     roles** — a potential privilege escalation vector.
   - Add `"errors"` import to `session_service.go` if not already present.
   - **Tests**: Update existing unit tests in `session_service_test.go` to verify that wrapped
     sentinel errors are handled correctly (pass `fmt.Errorf("pg: %w", domain.ErrNotFound)`
     style errors through mocks).

2. **R-006 — TOCTOU race in cache `Get`**: The `SessionCache.Get` method releases the read lock
   before acquiring the write lock for lazy TTL eviction. Between `RUnlock()` and `Lock()`,
   another goroutine can `Store()` a fresh entry for the same tokenHash, which the subsequent
   `delete()` then incorrectly removes. Fix: re-read the entry after acquiring the write lock
   and only delete if the entry's `LoadedAt` matches the stale value observed under the read lock.
   - **Tests**: Add a concurrent unit test that exercises Store-during-eviction to verify the
     race is eliminated.

3. **R-008 — Missing domain validation before persist**: `SessionService.Create` constructs a
   `Session` entity and persists it without calling `session.Validate()`. This bypasses the
   domain validation rules (clientID non-zero, tokenHash format, expiresAt after createdAt,
   valid status). Fix: call `session.Validate()` before `s.sessions.Create(ctx, session)` and
   return the validation error if it fails.
   - **Tests**: Add a unit test verifying that a session with invalid fields is rejected at the
     service layer (not just the domain layer).

### Phase 11: Code Review Remediation — Constitution Compliance & Error Handling (R-003, R-004, R-007, R-009)

1. **R-003 — Silent error suppression (Constitution §V)**: Three locations use `_ =` to discard
   errors from non-critical write operations, violating the constitution's prohibition on silent
   failure:
   - `session_service.go:365` — `_ = s.sessions.UpdateLastActivity(...)` in `evaluateCacheEntry`
   - `session_service.go:415` — `_ = s.sessions.UpdateLastActivity(...)` in `evaluateSession`
   - `authenticator.go:34` — `_ = a.creds.UpdateLastUsed(...)`
   Fix: log each error at `warn` level with contextual fields (session/client/credential IDs).
   These are non-critical best-effort writes so the caller should not fail, but the error must
   be observable.

2. **R-004 — Business logic in transport layer (Constitution §III)**: `handler.go:266-323`
   (`CreateCredential`) contains crypto/rand secret generation, bcrypt hashing, UUID generation,
   domain entity construction, and direct repository calls. This violates explicit layer
   boundaries. Fix: introduce a `CredentialService` interface in `domain/service.go` with a
   `CreateCredential(ctx, clientID) (*ClientCredential, plainSecret, error)` method. Implement
   in `service/credential_service.go`. Refactor the handler to delegate to this service method.
   - **Tests**: Add unit tests for `CredentialService.CreateCredential` in
     `service/credential_service_test.go`. Update handler tests to use mock service.

3. **R-007 — Missing `context.DeadlineExceeded` mapping**: `response.go:89-99` maps
   `context.Canceled` to HTTP 499 but does not handle `context.DeadlineExceeded`. Deadline
   exceeded errors fall through to the generic 500 handler. Fix: add an `errors.Is(err,
   context.DeadlineExceeded)` check mapping to HTTP 504 Gateway Timeout (the service acts as a
   gateway to the database and client registry).
   - **Tests**: Add a unit test in `response_test.go` verifying `context.DeadlineExceeded`
     returns 504.

4. **R-009 — Misleading sweep error log key**: `main.go:169` logs sweep failures with the key
   `session.sweep.completed` instead of `session.sweep.failed`. This makes error detection in
   log aggregation unreliable. Fix: change the log key in the error branch to
   `session.sweep.failed`.

## Complexity Tracking

No constitution violations. All design decisions use the simplest approach:
- In-process map cache (not Redis)
- Direct pgxpool queries (not ORM)
- Goroutine sweep (not external scheduler)
- Plain HTTP client (not gRPC)
- SHA-256 token hash (not HMAC)
- Bcrypt credential hash (standard library extension)

## Post-Design Constitution Re-Check

**§I Test-First Delivery**: Every phase begins with failing tests. Each user story
has both unit tests and a dedicated system test file using Testcontainers. The
implementation order (domain → repos → service → transport → system tests) ensures
TDD discipline.

**§II Simple, Production-Grade Design**: No speculative abstractions. The optional
cache follows the same simple map pattern from client-admin. The background sweep is
a goroutine, not an external system. The client registry integration is a plain HTTP
client. Bcrypt and SHA-256 are standard library extensions, not exotic dependencies.

**§III Explicit Layer Boundaries**: Four layers with clear boundaries. Domain defines
interfaces; infrastructure implements them. Transport maps HTTP to domain calls.
Application wires everything. The client registry HTTP client is explicitly in the
infrastructure layer (`registry/`), not mixed into domain or service logic.

**§IV Interface-Driven Composition**: Seven interfaces at meaningful seams:
`SessionRepository`, `CredentialRepository`, `SessionService`, `Authenticator`,
`ClientRegistryClient`, `SessionCache`, `AuditEmitter`. Each exists for testability
or substitution (pluggable auth per FR-014, optional cache per FR-011). No
speculative interfaces.

**§V Security, Errors, and Observability**: Raw tokens never stored (SHA-256 hash
only). Credential secrets stored as bcrypt hashes. All errors handled explicitly.
Fail-closed on DB/registry failure. Best-effort audit with metrics. Full OTel
instrumentation (12 metrics, 8 trace spans). Structured logging for all lifecycle
events. Graceful cache degradation.
