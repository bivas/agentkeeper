# Tasks: Client Admin Service

**Input**: Design documents from `/specs/002-client-admin/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/http-api.md, quickstart.md

**Tests**: Tests are REQUIRED. Every user story MUST include unit tests written
first and at least one Testcontainers-based system test (Constitution §I TDD).

**Organization**: Tasks follow the plan's 8-phase TDD layered order (domain → infrastructure → service → transport → application → deployment → system tests → build). Within each phase, tasks are tagged with `[US*]` labels for user story traceability.

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## User Stories (from spec.md)

| Label | Story | Priority |
|-------|-------|----------|
| US1 | Register a New Client | P1 |
| US2 | Manage Path Authorization Rules | P1 |
| US3 | Check Path Authorization | P1 |
| US4 | Assign and Revoke Roles | P2 |
| US5 | Manage Roles via API | P2 |
| US6 | Remove a Client | P2 |
| US7 | Retrieve Client Details | P3 |

---

## Phase 1: Foundation — Domain Types and Validation

**Purpose**: Define all domain entities, validation rules, error types, repository interfaces, and service interfaces. No external dependencies — pure Go types and logic.

- [X] T001 Define domain error types (ErrNotFound, ErrConflict, ErrClientNotActive, ErrValidation) in internal/admin/domain/errors.go
- [X] T002 [P] Write Client entity validation unit tests (valid/invalid display names, status values, metadata limits) in internal/admin/domain/client_test.go
- [X] T003 [P] Define Client entity, ClientStatus enum, and validation rules in internal/admin/domain/client.go
- [X] T004 [P] Write Role entity validation unit tests (valid/invalid names, lowercase enforcement, length limits) in internal/admin/domain/role_test.go
- [X] T005 [P] Define Role entity and validation rules in internal/admin/domain/role.go
- [X] T006 [P] Write PathRule entity validation unit tests (exact patterns, wildcard patterns, invalid patterns, length limits) in internal/admin/domain/path_rule_test.go
- [X] T007 [P] Define PathRule entity, PatternType enum, pattern validation, and patternType derivation in internal/admin/domain/path_rule.go
- [X] T008 Define repository interfaces (ClientRepository, RoleRepository, PathRuleRepository) in internal/admin/domain/repository.go
- [X] T009 Define service interfaces (ClientService, RoleService, AuthorizationService) and AuditEmitter interface in internal/admin/domain/service.go

**Checkpoint**: All domain types, validation, interfaces defined. No external dependencies. Unit tests for all validation rules pass.

---

## Phase 2: Infrastructure — PostgreSQL Repositories

**Purpose**: Create database schema, migration runner, and repository implementations. Tests use Testcontainers with real PostgreSQL.

**⚠️ CRITICAL**: Phase 1 must be complete before starting this phase (repository implementations depend on domain types and interfaces).

- [X] T010 Create initial migration SQL (schema + seed roles) in internal/admin/postgres/migrations/001_initial.up.sql and internal/admin/postgres/migrations/001_initial.down.sql
- [X] T011 Implement migration runner with embedded SQL using golang-migrate in internal/admin/postgres/migrate.go
- [X] T012 [P] Write ClientRepository integration tests with Testcontainers PostgreSQL (create, get, get-with-profile, soft-delete, unique name constraint) in internal/admin/postgres/client_repo_test.go
- [X] T013 [P] Implement ClientRepository (create, get, get-with-profile, delete, check-name-unique) in internal/admin/postgres/client_repo.go
- [X] T014 [P] Write RoleRepository integration tests with Testcontainers PostgreSQL (create, get, list, delete, count-assignments, seed role verification) in internal/admin/postgres/role_repo_test.go
- [X] T015 [P] Implement RoleRepository (create, get, list, delete, count-assignments) in internal/admin/postgres/role_repo.go
- [X] T016 [P] Write PathRuleRepository integration tests with Testcontainers PostgreSQL (grant, revoke, list-by-client, duplicate constraint) in internal/admin/postgres/path_rule_repo_test.go
- [X] T017 [P] Implement PathRuleRepository (grant, revoke, list-by-client, get) in internal/admin/postgres/path_rule_repo.go

**Checkpoint**: All repositories implemented with passing integration tests against real PostgreSQL via Testcontainers.

---

## Phase 3: Service — Business Logic and Cache

**Purpose**: Implement business logic services, authorization cache, and audit emission. Tests use mock repositories (interfaces from Phase 1).

**⚠️ CRITICAL**: Phase 2 must be complete before starting this phase (services depend on repository interfaces and may reference domain types).

- [X] T018 [P] Write AuthorizationCache unit tests (TTL expiry, explicit invalidation, concurrent read/write safety, cache miss) in internal/admin/cache/authorization_cache_test.go
- [X] T019 [P] Implement AuthorizationCache (30s TTL, sync.RWMutex + map, per-client invalidation, lazy eviction) in internal/admin/cache/authorization_cache.go
- [X] T020 [P] Write AuditEmitter unit tests (successful emission, failure with best-effort logging, metric increment on failure) in internal/admin/service/audit_emitter_test.go
- [X] T021 [P] Implement AuditEmitter interface wrapping pkg/audit.Auditor with best-effort semantics in internal/admin/service/audit_emitter.go
- [X] T022 [US1] Write ClientService unit tests for create and get (mock repos, mock audit emitter) in internal/admin/service/client_service_test.go
- [X] T023 [US1] Implement ClientService create (UUID generation, persist, audit emission) and get in internal/admin/service/client_service.go
- [X] T024 [US6] Write ClientService unit tests for soft-delete (status transition, audit emission) in internal/admin/service/client_service_test.go
- [X] T025 [US6] Implement ClientService soft-delete (set deletedAt, status=deleted, audit emission) in internal/admin/service/client_service.go
- [X] T026 [US5] Write RoleService unit tests (create, list, delete with FK check, duplicate name rejection) in internal/admin/service/role_service_test.go
- [X] T027 [US5] Implement RoleService (create, list, delete with assignment count check) in internal/admin/service/role_service.go
- [X] T028 [US4] Write role assignment/revocation unit tests (assign, idempotent re-assign, revoke, reject on non-active client, audit emission) in internal/admin/service/client_service_test.go
- [X] T029 [US4] Implement role assign/revoke on ClientService (idempotent assign with ON CONFLICT, status check, audit emission) in internal/admin/service/client_service.go
- [X] T030 [US2] Write path rule grant/revoke unit tests (grant, revoke, duplicate rejection, non-active client rejection, cache invalidation, audit emission) in internal/admin/service/client_service_test.go
- [X] T031 [US2] Implement path rule grant/revoke on ClientService (persist, cache invalidation, audit emission) in internal/admin/service/client_service.go
- [X] T032 [US3] Write AuthorizationService unit tests (exact match, prefix match, default-deny, cache hit/miss, non-active client denied, client not found) in internal/admin/service/authorization_service_test.go
- [X] T033 [US3] Implement AuthorizationService (evaluation algorithm: status check → cache lookup → exact match → longest prefix match → default deny) in internal/admin/service/authorization_service.go

**Checkpoint**: All service logic implemented with passing unit tests using mock repositories. Cache and audit emission verified.

---

## Phase 4: Transport — HTTP API

**Purpose**: Implement HTTP handlers, middleware, routing, and health endpoint. Tests use mock services.

**⚠️ CRITICAL**: Phase 3 must be complete before starting this phase (handlers depend on service interfaces).

- [X] T034 Implement shared response/error helpers (JSON encoding, error code mapping, validation error formatting) in internal/admin/transport/http/response.go
- [X] T035 [P] Write middleware unit tests (request logging, panic recovery, request ID propagation) in internal/admin/transport/http/middleware_test.go
- [X] T036 [P] Implement request logging, metrics, panic recovery, and request ID middleware in internal/admin/transport/http/middleware.go
- [X] T037 [P] [US1] Write client handler unit tests (POST /v1/clients, GET /v1/clients/{id}, DELETE /v1/clients/{id}) with mock services in internal/admin/transport/http/handler_test.go
- [X] T038 [US1] [US6] [US7] Implement client handlers (POST /v1/clients → create, GET /v1/clients/{id} → get profile, DELETE /v1/clients/{id} → soft-delete) in internal/admin/transport/http/handler.go
- [X] T039 [P] [US5] Write role handler unit tests (POST /v1/roles, GET /v1/roles, DELETE /v1/roles/{id}) with mock services in internal/admin/transport/http/handler_test.go
- [X] T040 [US5] Implement role handlers (POST /v1/roles → create, GET /v1/roles → list, DELETE /v1/roles/{id} → delete) in internal/admin/transport/http/handler.go
- [X] T041 [P] [US4] Write role assignment handler unit tests (POST /v1/clients/{id}/roles, DELETE /v1/clients/{id}/roles/{roleId}) with mock services in internal/admin/transport/http/handler_test.go
- [X] T042 [US4] Implement role assignment handlers (POST → assign, DELETE → revoke) in internal/admin/transport/http/handler.go
- [X] T043 [P] [US2] Write path rule handler unit tests (POST /v1/clients/{id}/path-rules, DELETE /v1/clients/{id}/path-rules/{ruleId}) with mock services in internal/admin/transport/http/handler_test.go
- [X] T044 [US2] Implement path rule handlers (POST → grant, DELETE → revoke) in internal/admin/transport/http/handler.go
- [X] T045 [P] [US3] Write authorization handler unit tests (POST /v1/authorize) with mock services in internal/admin/transport/http/handler_test.go
- [X] T046 [US3] Implement authorization handler (POST /v1/authorize → check) in internal/admin/transport/http/handler.go
- [X] T047 [P] Write health handler unit tests (healthy DB, unhealthy DB) in internal/admin/transport/http/health_test.go
- [X] T048 Implement health handler (GET /healthz with DB ping) in internal/admin/transport/http/health.go
- [X] T049 Wire all routes with chi router in internal/admin/transport/http/routes.go

**Checkpoint**: All 12 HTTP endpoints implemented with passing unit tests using mock services. Middleware and error handling verified.

---

## Phase 5: Application — Wiring and Config

**Purpose**: Create the binary entrypoint that wires all layers together with configuration, database connection, and graceful shutdown.

**⚠️ CRITICAL**: Phases 1-4 must be complete before starting this phase.

- [X] T050 Define configuration struct (database, cache, audit, server, log sections) and implement viper-based config loading with AGENTKEEPER_ env prefix in cmd/client-admin/config.go
- [X] T051 Create default config.yaml for client-admin (database, cache, audit, server, log) in config.yaml
- [X] T052 Implement main.go entrypoint: config loading → pgxpool connection → migrate → build repos → build services → build server → start in cmd/client-admin/main.go
- [X] T053 Implement graceful shutdown: signal handling → stop HTTP server → close services → close DB pool in cmd/client-admin/main.go

**Checkpoint**: Service binary builds and starts successfully. Connects to PostgreSQL, runs migrations, and serves all endpoints.

---

## Phase 6: Deployment — Kubernetes Manifests

**Purpose**: Create container image build and Kubernetes deployment artifacts.

- [X] T054 [P] Create multi-stage Dockerfile for client-admin binary in Dockerfile.client-admin
- [X] T055 [P] Create Kustomize base manifests (kustomization.yaml, deployment.yaml, service.yaml, configmap.yaml) in deploy/kustomize/client-admin/base/
- [X] T056 Update Makefile with client-admin build target and docker-build target in Makefile

**Checkpoint**: Container image builds successfully. Kustomize manifests render without errors.

---

## Phase 7: System Tests

**Purpose**: End-to-end tests per user story using Testcontainers with real PostgreSQL. Each test spins up the full service and exercises the HTTP API.

**⚠️ CRITICAL**: Phases 1-5 must be complete (system tests exercise the full stack).

- [X] T057 Create shared system test helpers (Testcontainers PostgreSQL + client-admin server setup, HTTP client utilities, audit log reader) in tests/system/admin_helpers_test.go
- [X] T058 [P] [US1] System test: Register client via POST /v1/clients → verify response fields → GET to confirm → verify audit event in tests/system/us1_register_client_test.go
- [X] T059 [P] [US2] System test: Create client → grant exact + wildcard path rules → verify queryable → revoke one → verify removal → verify audit events in tests/system/us2_path_rules_test.go
- [X] T060 [P] [US3] System test: Create client → grant rules → authorize exact match (allowed) → prefix match (allowed) → no match (denied) → soft-delete → authorize (denied) in tests/system/us3_authorization_test.go
- [X] T061 [P] [US4] System test: Create client + roles → assign role → re-assign (idempotent) → revoke → verify audit events in tests/system/us4_role_assignment_test.go
- [X] T062 [P] [US5] System test: Verify seed roles exist → create custom role → list all → assign to client → attempt delete (rejected) → unassign → delete (success) in tests/system/us5_role_crud_test.go
- [X] T063 [P] [US6] System test: Create client with path rules → soft-delete → verify auth denied → verify still retrievable with deleted status → verify audit event in tests/system/us6_remove_client_test.go
- [X] T064 [P] [US7] System test: Create client → assign roles → grant path rules → GET full profile → verify roles, path rules, metadata present in tests/system/us7_client_details_test.go

**Checkpoint**: All 7 user stories have passing end-to-end system tests. Audit events verified in each test.

---

## Phase 8: Build and Quality

**Purpose**: Ensure all build targets, dependencies, and quality gates pass.

- [X] T065 Update go.mod with new dependencies (pgx/v5, pgxpool, golang-migrate/v4, testcontainers-go) and run go mod tidy
- [X] T066 [P] Verify all make targets pass: fmt, lint, test-unit, test-system, vulncheck
- [X] T067 [P] Run quickstart.md validation (build binary, start with config, exercise example curl commands)
- [X] T068 Code cleanup: ensure all exported types have doc comments, no TODO/FIXME left unresolved

**Checkpoint**: All quality gates pass. Service is ready for review.

---

## Phase 9: OTel Instrumentation & Code Review Fixes

**Purpose**: Implement all planned OpenTelemetry metrics and traces (9 metrics, 4 trace categories), fix 5 correctness/security bugs found during code review (F1–F6). This phase satisfies Constitution §V observability requirements.

**Source**: Code Reviewer findings report on [AGE-69](/AGE/issues/AGE-69).

**⚠️ CRITICAL**: Phases 1-8 must be complete (this phase modifies code across all layers and updates constructor signatures).

### 9A — OTel Provider Setup

- [X] T069 Add OTel SDK dependencies to go.mod: go.opentelemetry.io/otel, /metric, /trace, /sdk, /sdk/metric, /exporters/stdout/stdoutmetric, /exporters/stdout/stdouttrace, go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp. Run go mod tidy.
- [X] T070 Create OTel provider setup in cmd/client-admin/otel.go: initialise MeterProvider and TracerProvider with stdout exporters (configurable via viper), return a shutdown function. Add OTelConfig section to cmd/client-admin/config.go.
- [X] T071 Wire OTel providers in cmd/client-admin/main.go: call OTel setup after config load, register global providers, defer shutdown. Create metric.Meter and trace.Tracer instances and pass to service/repository constructors.
- [X] T072 Add otelhttp.NewMiddleware to chi router in internal/admin/transport/http/routes.go for automatic HTTP request metrics and traces (covers admin_http_request_duration_seconds).

**Checkpoint**: OTel providers initialised, HTTP-level metrics and traces emitted on every request.

### 9B — Service-Layer Metrics & Traces (F1 + F2 fix)

- [X] T073 [P] Write AuditEmitter unit tests for OTel counter increment (success and failure paths) and trace span creation in internal/admin/service/audit_emitter_test.go
- [X] T074 [F2] Update AuditEmitter constructor to accept metric.Meter and trace.Tracer. Add admin_audit_emit_total counter (attr: status=success|failure). Add trace span audit.emit. Increment counter on every Emit() call. in internal/admin/service/audit_emitter.go
- [X] T075 [P] Write AuthorizationService unit tests for OTel metrics (decisions counter, duration histogram, cache hit/miss counters) and trace span in internal/admin/service/authorization_service_test.go
- [X] T076 Update AuthorizationService constructor to accept metric.Meter and trace.Tracer. Add admin_authz_decisions_total counter (attrs: result, reason), admin_authz_duration_seconds histogram, admin_authz_cache_hits_total and admin_authz_cache_misses_total counters. Add trace span authz.evaluate. in internal/admin/service/authorization_service.go
- [X] T077 [P] Update ClientService constructor to accept metric.Meter. Add admin_clients_created_total and admin_clients_deleted_total counters. Record on successful Create() and Delete() calls. in internal/admin/service/client_service.go

**Checkpoint**: All 7 service-layer metrics recording. Audit failure counter working (F2 fixed). Authorization and audit trace spans emitted.

### 9C — Repository-Level Instrumentation (F1)

- [X] T078 Create shared instrumentation helper in internal/admin/postgres/instrument.go: wraps DB operations with admin_db_query_duration_seconds histogram (attrs: operation, table) and trace span db.query (attrs: db.operation, db.table).
- [X] T079 [P] Update all repository constructors (ClientRepository, RoleRepository, PathRuleRepository, ClientRoleRepository) to accept metric.Meter and trace.Tracer. Wrap all DB operations with instrumentation helper. in internal/admin/postgres/*.go

**Checkpoint**: All DB queries instrumented with duration histogram and trace spans. All 9 planned metrics implemented.

### 9D — Bug Fixes (F4, F5, F6)

- [X] T080 [P] [F4] Write unit tests for DB error detection in writeServiceError: verify pgx connection errors and context deadline exceeded return 503 Service Unavailable in internal/admin/transport/http/response_test.go
- [X] T081 [F4] Add DB error detection to writeServiceError: check for pgconn errors, connection refused, context.DeadlineExceeded on DB paths → return 503 with service_unavailable code in internal/admin/transport/http/response.go
- [X] T082 [P] [F5] Write unit tests for RevokePathRule client ownership validation: verify cross-client revocation returns 404 in internal/admin/transport/http/handler_test.go and internal/admin/service/client_service_test.go
- [X] T083 [F5] Parse clientId URL parameter in RevokePathRule handler. Update ClientService.RevokePathRule signature to accept clientID uuid.UUID. Verify rule ownership in service before revoking — return ErrNotFound if rule does not belong to specified client. in internal/admin/transport/http/handler.go and internal/admin/service/client_service.go
- [X] T084 [P] [F6] Write unit test for writeJSON encoding error logging in internal/admin/transport/http/response_test.go
- [X] T085 [F6] Replace _ = json.NewEncoder(w).Encode(v) with error check and zap.Error logging in internal/admin/transport/http/response.go. Accept *zap.Logger parameter or use package-level logger.

**Checkpoint**: All bug fixes implemented with tests. 503 on DB failure, cross-client revocation blocked, encoding errors logged.

### 9E — Test Gap Fix (F3)

- [X] T086 [F3] [US5] Add audit event verification to us5_role_crud_test.go: after role assignment verify client.role.assign audit event, after role revocation verify client.role.revoke audit event. Consistent with other user story system tests. in tests/system/us5_role_crud_test.go

**Checkpoint**: All 7 user story system tests verify audit events consistently.

### 9F — Validation

- [X] T087 Update all unit test files to pass noop OTel meter/tracer to modified constructors (services, repositories, audit emitter). Verify all existing tests still pass.
- [X] T088 Run go mod tidy, make fmt, make lint, make test-unit, make test-system, make vulncheck. All must pass with zero errors.

**Checkpoint**: All validation gates pass. Feature ready for ship.

---

## Phase 10: Quality Review Fixes — Critical & High Findings (C1-C2, H1-H6)

**Purpose**: Fix 2 critical and 6 high findings from Quality Reviewer report ([AGE-85](/AGE/issues/AGE-85)). Covers credential leakage, database error classification, authorization logic, silent error drops, information disclosure, domain validation, and memory exhaustion protection.

**Source**: Re-plan issue [AGE-99](/AGE/issues/AGE-99), Quality Review [AGE-85](/AGE/issues/AGE-85).

**⚠️ CRITICAL**: Phase 9 must be complete (this phase modifies code across domain, infrastructure, service, transport, and application layers).

### 10A — Credential Redaction in DSN Logging (C1 — Critical)

- [X] T089 [P] [C1] Write unit test for sanitizeDSN asserting credentials are fully redacted for URL-format DSNs (e.g. postgres://user:password@host:5432/db) and non-URL-format DSNs in cmd/client-admin/main_test.go
- [X] T090 [C1] Replace truncation implementation in sanitizeDSN with url.Parse + url.Redacted(); redact entirely to "[redacted]" for non-URL formats in cmd/client-admin/main.go

### 10B — Comprehensive Database Error Detection (C2 — Critical)

- [X] T091 [P] [C2] Write unit tests for isDBError covering *pgconn.PgError, *pgconn.ConnectError, pool exhaustion, context.Canceled, and wrapped combinations via fmt.Errorf in internal/admin/transport/http/response_test.go
- [X] T092 [C2] Add errors.As checks for *pgconn.PgError and *pgconn.ConnectError, errors.Is check for context.Canceled to isDBError; add import for github.com/jackc/pgx/v5/pgconn in internal/admin/transport/http/response.go

### 10C — Authorization Effect Field Check (H1 — High)

- [X] T093 [P] [H1] Write unit test for evaluate asserting a rule with Effect != "allow" (e.g. "deny") results in denied even when the pattern matches in internal/admin/service/authorization_service_test.go
- [X] T094 [H1] Add Effect == "allow" condition in evaluate for both exact-match and prefix-match loops; non-allow rules are skipped in internal/admin/service/authorization_service.go
- [X] T095 [H1] Update all existing authorization unit test rule fixtures to explicitly set Effect: "allow" to ensure they still pass in internal/admin/service/authorization_service_test.go
- [X] T096 [H1] [US3] Add system test scenario inserting a rule with non-allow effect directly via SQL and asserting authorization is denied in tests/system/us3_authorization_test.go

### 10D — Propagate DB Error in ClientRepository.Delete (H2 — High)

- [X] T097 [P] [H2] Write unit test asserting ClientRepository.Delete propagates infrastructure error from exists() call (not ErrNotFound) in internal/admin/postgres/client_repo_test.go
- [X] T098 [H2] Change exists, _ := r.exists(ctx, id) to exists, err := r.exists(ctx, id) and return fmt.Errorf("check client existence: %w", err) if err != nil in internal/admin/postgres/client_repo.go

### 10E — Redact Health Endpoint Error Details (H3 — High)

- [X] T099 [P] [H3] Write unit test asserting health response body does not contain IP addresses, ports, or driver details when DB ping fails in internal/admin/transport/http/health_test.go
- [X] T100 [H3] Replace Reason: err.Error() with Reason: "database connectivity check failed" and add server-side zap.Error logging in internal/admin/transport/http/health.go

### 10F — PathRule Validation for PatternType and Effect (H4 — High)

- [X] T101 [P] [H4] Write unit tests for PathRule.Validate covering PatternType consistency with DerivePatternType(Pattern), Effect must be "allow", empty PatternType, empty Effect in internal/admin/domain/path_rule_test.go
- [X] T102 [H4] Add PatternType must equal DerivePatternType(Pattern) check and Effect must be "allow" check to PathRule.Validate in internal/admin/domain/path_rule.go

### 10G — Stable Error Messages for Conflict and Client-Not-Active (H5 — High)

- [X] T103 [P] [H5] Write unit tests for writeServiceError asserting ErrConflict produces "resource already exists" and ErrClientNotActive produces "client is not active" (not internal error text) in internal/admin/transport/http/response_test.go
- [X] T104 [H5] Replace err.Error() with stable messages "resource already exists" for ErrConflict and "client is not active" for ErrClientNotActive; add zap.Warn server-side logging in internal/admin/transport/http/response.go

### 10H — Request Body Size Limit (H6 — High)

- [X] T105 [P] [H6] Write unit test for decodeJSON asserting body >1MB returns an error in internal/admin/transport/http/response_test.go
- [X] T106 [H6] Update decodeJSON signature to accept http.ResponseWriter parameter; wrap r.Body with http.MaxBytesReader(w, r.Body, 1<<20) in internal/admin/transport/http/response.go
- [X] T107 [H6] Update all decodeJSON callsites in handlers to pass w parameter and detect *http.MaxBytesError returning 413 Request Entity Too Large in internal/admin/transport/http/handler.go
- [X] T108 [H6] Write system test sending >1MB JSON payload to POST /v1/clients asserting 413 response in tests/system/us1_register_client_test.go

### 10I — Validation

- [X] T109 Run go mod tidy, make fmt, make lint, make test-unit, make test-system, make vulncheck — all must pass with zero errors
- [X] T110 Code cleanup: verify no TODO/FIXME left unresolved from Phase 10 changes, ensure all modified functions have accurate doc comments

**Checkpoint**: All 8 quality findings fixed with tests. Credential redaction, comprehensive DB error classification, authorization effect check, error propagation, health redaction, domain validation, stable error messages, and body size limit all verified.

---

## Phase 11: Code Review Cycle 3 Fixes — Critical, High & Selected Medium

**Purpose**: Fix 2 critical, 3 high, and 5 medium findings from Code Review Cycle 3 ([AGE-106](/AGE/issues/AGE-106)). Covers DB error misclassification, deceptive audit contract, actor validation, OTel error propagation, mutation consistency, log injection, cache growth, stack traces, test gaps, and shutdown exit code.

**Source**: Re-plan issue [AGE-109](/AGE/issues/AGE-109), Code Review Cycle 3 findings on [AGE-14](/AGE/issues/AGE-14#comment-be95b8ca).

**⚠️ CRITICAL**: Phase 10 must be complete (this phase modifies code across domain, infrastructure, service, transport, and application layers; some fixes touch the same files as Phase 10).

### 11A — isDBError Constraint Violation Fix (C1 — Critical)

- [X] T111 [P] [C1] Write unit tests for isDBError asserting: *pgconn.PgError with SQLSTATE 23505 (unique_violation) → false, SQLSTATE 23503 (foreign_key_violation) → false, non-class-23 SQLSTATE (e.g. 42P01) → true, existing cases still pass in internal/admin/transport/http/response_test.go
- [X] T112 [C1] Update isDBError to exclude SQLSTATE class 23: when matching *pgconn.PgError, return false if Code starts with "23" (integrity constraint violations are domain errors not infrastructure errors) in internal/admin/transport/http/response.go
- [X] T113 [C1] Add repo-layer constraint wrapping: in client_repo.go Create wrap 23505 as domain.ErrConflict, in path_rule_repo.go Grant wrap 23505 as domain.ErrConflict, in role_repo.go Create wrap 23505 as domain.ErrConflict, in all repos wrap 23503 as domain.ErrNotFound using errors.As + fmt.Errorf in internal/admin/postgres/*.go
- [X] T114 [C1] [US1] Add system test scenario verifying duplicate client name via race-condition path (concurrent creation) returns 409 not 503 in tests/system/us1_register_client_test.go

### 11B — Honest Audit Emitter Contract (C2 — Critical)

- [X] T115 [C2] Update AuditEmitter interface in internal/admin/domain/service.go: change Emit signature from Emit(ctx context.Context, event AuditEvent) error to Emit(ctx context.Context, event AuditEvent) with documented best-effort contract comment
- [X] T116 [C2] Update auditEmitter.Emit() implementation to remove error return type in internal/admin/service/audit_emitter.go; internal error handling (log + metric) unchanged
- [X] T117 [C2] Update all 7 AuditEmitter caller sites in internal/admin/service/client_service.go: remove _ = prefix from all s.auditEmitter.Emit(...) calls
- [X] T118 [C2] Update AuditEmitter mock implementations in all test files to match new interface (no error return): internal/admin/service/client_service_test.go, internal/admin/service/audit_emitter_test.go, and any other files with AuditEmitter mocks

### 11C — Actor Identity Validation (H3 — High)

- [X] T119 [P] [H3] Write handler unit tests asserting: AssignRole with empty assignedBy → 400 validation_failed with field detail, GrantPathRule with empty createdBy → 400 validation_failed with field detail in internal/admin/transport/http/handler_test.go
- [X] T120 [H3] Add non-empty validation for AssignedBy in AssignRole handler and CreatedBy in GrantPathRule handler: after decoding request, check field non-empty, return 400 with validation_failed code and field-level detail in internal/admin/transport/http/handler.go

### 11D — Propagate OTel Meter Creation Errors (H4 — High)

- [X] T121 [H4] Update NewClientService constructor signature to return (domain.ClientService, error); replace _ with err on 2 meter creation calls and return error on failure in internal/admin/service/client_service.go
- [X] T122 [H4] Update NewAuthorizationService constructor signature to return (domain.AuthorizationService, error); replace _ with err on 4 meter creation calls and return error on failure in internal/admin/service/authorization_service.go
- [X] T123 [H4] Update NewAuditEmitter constructor signature to return (domain.AuditEmitter, error); replace _ with err on 1 meter creation call and return error on failure in internal/admin/service/audit_emitter.go
- [X] T124 [H4] Update all constructor callsites in cmd/client-admin/main.go and test files to handle new error returns (main.go: add error handling matching repo pattern; tests: add require.NoError)

### 11E — RevokePathRule Active-Client Guard (H5 — High)

- [X] T125 [P] [H5] Write unit test asserting RevokePathRule called with a non-active (deleted) client returns ErrClientNotActive in internal/admin/service/client_service_test.go
- [X] T126 [H5] Add requireActiveClient(ctx, clientID) call at the start of RevokePathRule before the GetByID call in internal/admin/service/client_service.go
- [X] T127 [H5] [US2] Add system test scenario to us2_path_rules_test.go verifying that revoking a path rule from a deleted client returns 422 in tests/system/us2_path_rules_test.go

### 11F — RequestID Log Injection Protection (M9 — Medium)

- [X] T128 [P] [M9] Write middleware unit test asserting: X-Request-Id with control chars (\n, \r, \x00) gets replaced with new UUID, X-Request-Id exceeding 128 chars gets replaced, valid UUID or alphanumeric string is accepted in internal/admin/transport/http/middleware_test.go
- [X] T129 [M9] Update RequestID middleware to validate header: accept only printable ASCII (0x20-0x7E) up to 128 chars; generate new UUID for invalid inputs in internal/admin/transport/http/middleware.go

### 11G — Authorization Cache Bounded Growth (M10 — Medium)

- [X] T130 [P] [M10] Write unit tests asserting: cache Set at max capacity triggers expired-entry sweep, cache does not grow beyond maxSize, Sweep removes all expired entries in internal/admin/cache/authorization_cache_test.go
- [X] T131 [M10] Add maxSize field to AuthorizationCache; update New() to accept maxSize int parameter; in Set() sweep expired entries when at capacity; add Sweep() method in internal/admin/cache/authorization_cache.go
- [X] T132 [M10] Update cache.New() callsite in cmd/client-admin/main.go to pass maxSize from config; add CacheMaxSize config field in cmd/client-admin/config.go

### 11H — Panic Recovery Stack Trace (M11 — Medium)

- [X] T133 [P] [M11] Write unit test triggering a panic through the middleware and asserting the log output contains a stack trace field in internal/admin/transport/http/middleware_test.go
- [X] T134 [M11] Add runtime/debug import and debug.Stack() as zap.ByteString("stacktrace", ...) to PanicRecovery log output in internal/admin/transport/http/middleware.go

### 11I — Missing System Test Negative Paths (M12 — Medium)

- [X] T135 [P] [M12] [US2] Add system test US2-AC4: grant duplicate path pattern → 409 conflict error in tests/system/us2_path_rules_test.go
- [X] T136 [P] [M12] [US4] Add system test US4-AC4: assign role to non-active (deleted) client → 422 rejected in tests/system/us4_role_assignment_test.go
- [X] T137 [P] [M12] [US5] Add system test US5-AC3: delete role with active assignments → rejected with appropriate error in tests/system/us5_role_crud_test.go
- [X] T138 [P] [M12] [US6] Add system test US6-AC5: grant path rule to deleted client → 422 rejected in tests/system/us6_remove_client_test.go
- [X] T139 [P] [M12] [US7] Add system test US7-AC3: get profile for non-existent client → 404 in tests/system/us7_client_details_test.go

### 11J — Shutdown Error Exit Code (M13 — Medium)

- [X] T140 [M13] Fix run() in cmd/client-admin/main.go: track shutdown errors from srv.Shutdown and auditor.Close; return 1 if any shutdown step fails instead of returning 0

### 11K — Validation

- [X] T141 Run go mod tidy, make fmt, make lint, make test-unit, make test-system, make vulncheck — all must pass with zero errors
- [X] T142 Code cleanup: verify no TODO/FIXME left unresolved from Phase 11 changes, ensure all modified functions have accurate doc comments

**Checkpoint**: All 10 Code Review Cycle 3 findings fixed with tests. isDBError correctly classifies constraint violations (C1), AuditEmitter contract honest (C2), actor identity validated (H3), OTel errors propagated (H4), RevokePathRule consistent (H5), log injection prevented (M9), cache bounded (M10), stack traces logged (M11), test gaps filled (M12), shutdown exits correctly (M13).

---

## Phase 12: Code Review Cycle 4 Fixes — High & Medium (R1-R4, R5-R12)

**Purpose**: Fix 4 high and 8 medium findings from Code Review Cycle 4 ([AGE-120](/AGE/issues/AGE-120)). Covers trace accuracy (span error recording), memory safety (cache hard cap), production diagnosability (error logging on 503/500), test robustness (concurrent goroutine fix), error context consistency, audit trace completeness, actor field validation, HTTP semantic correctness, test gap closure, shutdown exit code consistency, and documentation staleness.

**Source**: Re-plan issue [AGE-122](/AGE/issues/AGE-122), Code Review Cycle 4 findings on [AGE-14](/AGE/issues/AGE-14#comment-7a7e3d38).

**⚠️ CRITICAL**: Phase 11 must be complete (this phase modifies code across service, transport, cache, application, and test layers; some fixes touch the same files as Phase 11).

### 12A — CheckAuthorization Span Error Recording (R1 — High)

- [X] T143 [P] [R1] Write unit tests in internal/admin/service/authorization_service_test.go asserting: when clientRepo.GetByID returns non-ErrNotFound error, span records error and sets codes.Error status; when loadRules returns error, span records error. Use tracetest.NewInMemoryExporter to verify span status and events.
- [X] T144 [R1] Add span.RecordError(err) and span.SetStatus(codes.Error, msg) on the infrastructure error path (client lookup failure) and on the loadRules error path in CheckAuthorization in internal/admin/service/authorization_service.go. Import go.opentelemetry.io/otel/codes. Non-error denial paths (ErrNotFound, not active, no matching rule) do NOT set error status.

### 12B — Cache Hard Cap Enforcement (R2 — High)

- [X] T145 [P] [R2] Write unit tests in internal/admin/cache/authorization_cache_test.go asserting: cache at maxSize with all fresh entries → Set with new key is no-op (not inserted); cache at maxSize with expired entries → Set sweeps then inserts; Set with existing key at capacity → entry updated (replacement, not growth); Len() returns current entry count.
- [X] T146 [R2] Update Set in internal/admin/cache/authorization_cache.go: after sweepExpiredLocked(), re-check len(c.entries) >= c.maxSize — if still at capacity and key not present, return without inserting (reject-on-full hard cap). Add Len() int method with RLock for test observability.

### 12C — writeServiceError Error Logging (R3 — High)

- [X] T147 [P] [R3] Write unit tests in internal/admin/transport/http/response_test.go asserting: writeServiceError with isDBError-matching error → logger receives Error-level entry with original error; fallback 500 path → logger receives Error-level entry with original error. Use zaptest observer core.
- [X] T148 [R3] Add responseLogger.Error("infrastructure error", zap.Error(err)) on the isDBError (503) path and responseLogger.Error("unhandled service error", zap.Error(err)) on the fallback 500 path in writeServiceError in internal/admin/transport/http/response.go.

### 12D — Concurrent Test Result Channel Fix (R4 — High)

- [X] T149 [R4] Fix TestUS1_RegisterClient_ConcurrentDuplicateName_Returns409Not503 in tests/system/us1_register_client_test.go: in goroutine, when http.Post returns error, still send on results channel with sentinel status code -1; after consumer loop, assert total results equals concurrency; add transport-error counter and assert it is 0.

### 12E — Consistent Error Wrapping in Service Methods (R5 — Medium)

- [X] T150 [P] [R5] Write unit tests asserting errors from repo calls in Get, RevokeRole, RevokePathRule, and loadRules are wrapped with context (use errors.Is to verify original error preserved, assert wrapper message contains descriptive prefix) in internal/admin/service/client_service_test.go and internal/admin/service/authorization_service_test.go.
- [X] T151 [R5] Wrap bare repo error returns: Get → "get client profile: %w", RevokeRole → "revoke role: %w", RevokePathRule GetByID → "get path rule: %w" and Revoke → "revoke path rule: %w" in internal/admin/service/client_service.go. Wrap loadRules → "list rules for client %s: %w" and CheckAuthorization non-ErrNotFound → "lookup client: %w" in internal/admin/service/authorization_service.go.

### 12F — Audit Span Error Recording (R6 — Medium)

- [X] T152 [P] [R6] Write unit test in internal/admin/service/audit_emitter_test.go asserting: when auditor.Write returns error, span records error and sets error status. Use tracetest.NewInMemoryExporter to verify span events and status.
- [X] T153 [R6] Add span.RecordError(err) and span.SetStatus(codes.Error, "audit write failed") in the err != nil branch of Emit in internal/admin/service/audit_emitter.go. Import go.opentelemetry.io/otel/codes.

### 12G — Actor Field Length and Character Validation (R7 — Medium)

- [X] T154 [P] [R7] Write handler unit tests in internal/admin/transport/http/handler_test.go asserting: AssignRole with assignedBy >256 chars → 400 validation_failed; AssignRole with assignedBy containing control chars → 400; GrantPathRule with createdBy >256 chars → 400; GrantPathRule with createdBy containing control chars → 400; valid strings ≤256 printable ASCII → accepted.
- [X] T155 [R7] Extract validateActorField(field, value string) helper in internal/admin/transport/http/handler.go: max 256 chars, printable ASCII (0x20-0x7E) allow-list, returns *fieldDetail on failure. Call in AssignRole (after empty check for assignedBy) and GrantPathRule (after empty check for createdBy).

### 12H — context.Canceled HTTP Semantics (R8 — Medium)

- [X] T156 [R8] Write unit test in internal/admin/transport/http/response_test.go asserting: writeServiceError with context.Canceled → 499 (not 503); writeServiceError with context.DeadlineExceeded → still 503.
- [X] T157 [R8] Remove context.Canceled from isDBError check. Add new branch in writeServiceError before isDBError: if errors.Is(err, context.Canceled) → log at Warn level and return 499 with code "client_closed_request" in internal/admin/transport/http/response.go.

### 12I — Meter Creation Failure Tests (R9 — Medium)

- [X] T158 [P] [R9] Write unit tests in internal/admin/service/constructor_error_test.go: TestNewClientService_MeterFailure, TestNewAuthorizationService_MeterFailure (all 4 meter calls), TestNewAuditEmitter_MeterFailure — inject a failingMeter test helper wrapping noop.Meter that returns error on configured call index.

### 12J — Shutdown Exit Code Test (R10 — Medium)

- [X] T159 [R10] Add test verifying shutdown exit code behavior: best-effort system test starting server, sending SIGTERM, verifying exit 0 under normal conditions; or extract shutdown sequence into testable function and unit-test directly. Mark as best-effort per plan guidance.

### 12K — OTel Shutdown Exit Code Consistency (R11 — Medium)

- [X] T160 [R11] Move OTel shutdown from deferred function into the explicit shutdown sequence in cmd/client-admin/main.go (after auditor close, before "shutdown complete" log). Set exitCode = 1 on OTel shutdown error, matching pattern for HTTP server and auditor.

### 12L — Stale Audit Emitter Comment (R12 — Medium)

- [X] T161 [R12] Update stale struct comment in internal/admin/service/audit_emitter.go: change "returns nil" wording to "Emit is void" to match the void contract established in Phase 11 (C2 fix).

### 12M — Validation

- [X] T162 Run go mod tidy, make fmt, make lint, make test-unit, make test-system, make vulncheck — all must pass with zero errors.
- [X] T163 Code cleanup: verify no TODO/FIXME left unresolved from Phase 12 changes, ensure all modified functions have accurate doc comments.

**Checkpoint**: All 12 Code Review Cycle 4 findings fixed with tests. CheckAuthorization spans accurately report errors (R1), cache enforces hard cap (R2), 503/500 paths log errors (R3), concurrent test is robust (R4), error wrapping consistent (R5), audit spans record failures (R6), actor fields validated (R7), client cancellation returns 499 (R8), meter failure tested (R9), shutdown exit code tested (R10), OTel shutdown sets exit code (R11), stale comment fixed (R12).

---

## Phase 13: Code Review Cycle 5 Fixes — Transport Layer Decoupling, Shutdown Safety & Test Quality

**Purpose**: Fix 1 critical and 5 high findings from Code Review Cycle 5 ([AGE-127](/AGE/issues/AGE-127)). Critical finding (C1) eliminates a Constitution §III violation: transport layer imports `pgconn` infrastructure types. High findings address OTel shutdown safety (H1), remaining bare error returns (H2), silent cache rejection (H3), test logger data race hazard (H4), and order-coupled meter failure tests (H5).

**Source**: Re-plan issue [AGE-129](/AGE/issues/AGE-129), Code Review Cycle 5 findings from [AGE-127](/AGE/issues/AGE-127).

**⚠️ CRITICAL**: Phase 12 must be complete (this phase modifies code across domain, infrastructure, transport, service, cache, application, and test layers; some fixes touch the same files as Phase 12).

### 13A — Transport Layer pgconn Decoupling (C1 — Critical)

- [X] T164 [C1] Add ErrInfrastructure sentinel error to internal/admin/domain/errors.go with documentation: signals database or external system failure that is NOT a domain constraint violation; callers should return 503 when this sentinel is present
- [X] T165 [P] [C1] Write unit tests for wrapInfraError in internal/admin/postgres/errors_test.go covering: non-class-23 *pgconn.PgError → wrapped with ErrInfrastructure, class-23 *pgconn.PgError → unchanged, *pgconn.ConnectError → wrapped, *net.OpError → wrapped, context.DeadlineExceeded → wrapped, generic error → unchanged
- [X] T166 [C1] Create wrapInfraError helper in internal/admin/postgres/errors.go: if err is *pgconn.PgError with class-23 code → return unchanged; if *pgconn.PgError (non-class-23), *pgconn.ConnectError, *net.OpError, or context.DeadlineExceeded → return fmt.Errorf("%w: %w", domain.ErrInfrastructure, err); otherwise return unchanged
- [X] T167 [C1] Apply wrapInfraError in dbInstrument.observe in internal/admin/postgres/instrument.go: after fn(ctx) returns non-nil error, call wrapInfraError(err) before returning to consistently classify infrastructure errors at the repo boundary
- [X] T168 [C1] Replace isDBError implementation in internal/admin/transport/http/response.go: change to errors.Is(err, domain.ErrInfrastructure); remove pgconn import ("github.com/jackc/pgx/v5/pgconn"); remove "net" and "strings" imports if no longer used by other functions in the file
- [X] T169 [C1] Update internal/admin/transport/http/response_test.go: remove pgconn import; replace pgconn-based isDBError tests with sentinel-based tests using fmt.Errorf("%w: underlying", domain.ErrInfrastructure); move class-23 exclusion tests to errors_test.go; verify context.DeadlineExceeded and net.OpError tests are covered in errors_test.go

### 13B — OTel Shutdown Bounded Context (H1 — High)

- [X] T170 [H1] Update OTel shutdown in cmd/client-admin/main.go: replace context.Background() with context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout) for bounded shutdown consistent with HTTP server shutdown pattern

### 13C — Consistent Error Wrapping in Service Methods (H2 — High)

- [X] T171 [P] [H2] Write unit tests asserting errors from Delete (GetByID error path), GrantPathRule (pathRuleRepo.Grant error path), and requireActiveClient (GetByID error path) in internal/admin/service/client_service_test.go, and Create (roleRepo.Create error path) and Delete (roleRepo.Delete error path) in internal/admin/service/role_service_test.go are wrapped with descriptive context (use errors.Is to verify original error preserved while asserting wrapper contains prefix)
- [X] T172 [H2] Wrap bare error returns in internal/admin/service/client_service.go: Delete line 116 → "delete client: %w", GrantPathRule line 224 → "grant path rule: %w", requireActiveClient line 294 → "require active client: %w"
- [X] T173 [H2] Wrap bare error returns in internal/admin/service/role_service.go: Create line 40 → "create role: %w", Delete line 64 → "delete role: %w"

### 13D — Cache Rejection Telemetry (H3 — High)

- [X] T174 [P] [H3] Write unit tests in internal/admin/cache/authorization_cache_test.go asserting: at maxSize with all fresh entries, Set with new key increments rejection counter; below capacity, Set does NOT increment counter. Use OTel metricdata.ScopeMetrics or test-observable counter.
- [X] T175 [H3] Update AuthorizationCache in internal/admin/cache/authorization_cache.go: add rejectCounter metric.Int64Counter field; update New signature to New(ttl time.Duration, maxSize int, meter metric.Meter) (*AuthorizationCache, error); create admin_authz_cache_rejections_total counter with description "Authorization cache entries rejected due to hard cap"; increment counter on hard-cap rejection path in Set; return error if meter creation fails
- [X] T176 [H3] Update callers of cache.New: cmd/client-admin/main.go pass meter and handle new error return; update all test files calling cache.New to pass noop.Meter{} and add require.NoError for error return

### 13E — Response Logger Test Isolation (H4 — High)

- [X] T177 [H4] Add package-scope var loggerMu sync.Mutex and swapResponseLogger(t *testing.T, l *zap.Logger) helper to internal/admin/transport/http/response_test.go: Lock on entry, set responseLogger, Cleanup restores previous logger and Unlock
- [X] T178 [H4] Update all four response_test.go test sites to use swapResponseLogger: TestWriteJSON_EncodingError_Logged, TestWriteServiceError_DBError_LogsAtError, TestWriteServiceError_Fallback500_LogsAtError, TestWriteServiceError_ContextCanceled_Returns499 — replace 3-line prev/assign/defer pattern with single swapResponseLogger call

### 13F — Name-Based Meter Failure Testing (H5 — High)

- [X] T179 [H5] Refactor failingMeter in internal/admin/service/constructor_error_test.go: replace failOnCall int / callCount int fields with failOnName string; update Int64Counter and Float64Histogram to match on metric name string instead of call ordinal; return errMeterCreate when name matches, delegate to noop.Meter otherwise
- [X] T180 [H5] Update all test callsites in constructor_error_test.go to use failOnName with specific metric names: admin_clients_created_total, admin_clients_deleted_total, admin_authz_decisions_total, admin_authz_duration_seconds, admin_authz_cache_hits_total, admin_authz_cache_misses_total, admin_audit_emit_total

### 13G — Validation

- [X] T181 Run go mod tidy, make fmt, make lint, make test-unit, make test-system, make vulncheck — all must pass with zero errors
- [X] T182 Code cleanup: verify no TODO/FIXME left unresolved from Phase 13 changes, ensure all modified functions have accurate doc comments

**Checkpoint**: All 6 Code Review Cycle 5 findings fixed with tests. Transport layer decoupled from pgconn via domain.ErrInfrastructure sentinel (C1), OTel shutdown bounded by timeout (H1), error wrapping consistent across all service methods (H2), cache rejection emits counter metric (H3), response logger test-safe for t.Parallel() (H4), meter failure tests resilient to constructor order changes (H5).

---

## Phase 14: PR #8 Review Comment Fixes — Compile, Deploy, Architecture, Correctness

**Purpose**: Address all 16 unresolved PR #8 review comments. These span compile blockers, deployment failures, architecture misalignment with the audit service and constitution, a behavioral race condition, version mismatches, and config/doc inaccuracies. Targeted fixes only — not a re-plan from scratch.

**Source**: GitHub PR #8 review comments (16 findings). PR was merged by mistake with all comments unresolved.

### Sub-phase 14A — Compile Blocker Fixes (#1, #2 — P0)

- [ ] T183 [P] Replace `for i := range len(id)` with `for i := 0; i < len(id); i++` in internal/admin/transport/http/middleware.go:36
- [ ] T184 [P] Replace `for i := range len(s)` with `for i := 0; i < len(s); i++` in internal/admin/domain/role.go:44
- [ ] T185 Verify `go build ./...` succeeds and `make lint` shows no related warnings after compile blocker fixes

### Sub-phase 14B — Deployment Volume Mount Fix (#3, #4, #5, #16 — P0)

- [ ] T186 Add `emptyDir` volume named `audit-data` and corresponding volumeMount at `/var/lib/agentkeeper/audit` to the container spec in deploy/kustomize/client-admin/base/deployment.yaml
- [ ] T187 Verify `kubectl apply --dry-run=client -f deploy/kustomize/client-admin/base/` succeeds with no schema errors

### Sub-phase 14C — Cobra Migration (#6 — P1, Constitution Compliance)

- [ ] T188 Add `github.com/spf13/cobra` dependency to go.mod via `go get github.com/spf13/cobra`
- [ ] T189 Rewrite cmd/client-admin/main.go: replace `flag.String("config", ...)` + `flag.Parse()` with cobra root command (`newRootCmd()`) with `--config` persistent flag; extract server logic into `runServer(cfgFile string) error`; keep `main()` as thin cobra `Execute()` wrapper
- [ ] T190 Verify `go build ./cmd/client-admin` compiles and `./client-admin --help` shows cobra usage output

### Sub-phase 14D — Config File Relocation (#7 — P1)

- [ ] T191 Move config.yaml from repository root to deploy/client-admin-config.yaml
- [ ] T192 Update viper config search paths in cmd/client-admin/main.go (or config.go): add `deploy/` directory and `/etc/agentkeeper` to search paths; ensure `--config` flag still overrides

### Sub-phase 14E — Unified Multi-Binary Dockerfile (#8, #16 — P1)

- [ ] T193 Create unified Dockerfile at repository root that builds all binaries (client-auditor + client-admin) using multi-stage build; ensure `mkdir -p /var/lib/agentkeeper/audit && chown` for writable audit directory
- [ ] T194 Remove Dockerfile.client-admin (single-binary Dockerfile) if it exists; update any CI/Makefile references to use unified Dockerfile

### Sub-phase 14F — Handler Architecture Alignment (#9 — P1)

- [ ] T195 Write updated handler unit tests reflecting consolidated Handler constructor (Handler gains Pinger/pool dependency, HealthHandler removed as separate type) in internal/admin/transport/http/handler_test.go
- [ ] T196 Consolidate HealthHandler into Handler in internal/admin/transport/http/handler.go: add pool/Pinger field to Handler struct; move health check logic into Handler method; remove separate HealthHandler type
- [ ] T197 Update NewRouter in internal/admin/transport/http/routes.go: remove `health *HealthHandler` parameter; add `middleware.RealIP` before `RequestID` middleware for consistency with audit service router
- [ ] T198 Update cmd/client-admin/main.go to construct Handler with pool/Pinger and remove separate HealthHandler creation

### Sub-phase 14G — Race Condition Fix (#10 — P1)

- [ ] T199 Write unit tests for atomic active-client guards in internal/admin/postgres/ test files: verify Assign/Grant succeed when client is active; verify Assign/Grant/Revoke/Delete return ErrClientNotActive when client is deleted
- [ ] T200 Update ClientRoleRepository.Assign in internal/admin/postgres/client_role_repo.go: change INSERT to use subquery `WHERE EXISTS (SELECT 1 FROM clients WHERE id = $1 AND status = 'active')` with ON CONFLICT DO NOTHING; disambiguate 0-row result between idempotent and not-active
- [ ] T201 Update PathRuleRepository.Grant in internal/admin/postgres/path_rule_repo.go: change INSERT to use active-client subquery; check rowsAffected == 0 and return ErrClientNotActive after ruling out unique constraint violation
- [ ] T202 Update PathRuleRepository.Revoke in internal/admin/postgres/path_rule_repo.go: add `USING clients c WHERE c.id = pr.client_id AND c.status = 'active'` JOIN to DELETE query; check rowsAffected == 0 for not-found/not-active disambiguation
- [ ] T203 Update ClientRoleRepository.Revoke in internal/admin/postgres/client_role_repo.go: same USING-JOIN pattern as PathRule revoke for atomic active-client check
- [ ] T204 Update ClientRepository.Delete in internal/admin/postgres/client_repo.go: add `AND status = 'active'` to UPDATE WHERE clause; check rowsAffected == 0 and return ErrNotFound
- [ ] T205 Add concurrent system test to tests/system/ verifying no TOCTOU race: create client, launch concurrent soft-delete + path-rule-grant, assert no path rule exists for deleted client

### Sub-phase 14H — PostgreSQL Version Update (#11, #12 — P1)

- [ ] T206 [P] Update `postgres:16-alpine` to `postgres:18-alpine` in internal/admin/postgres/testhelper_test.go
- [ ] T207 [P] Update `postgres:16-alpine` to `postgres:18-alpine` in tests/system/admin_helpers_test.go
- [ ] T208 [P] Update PostgreSQL version references from 16 to 18 in specs/002-client-admin/quickstart.md and specs/002-client-admin/data-model.md if present

### Sub-phase 14I — Pool Config Semantics Fix (#13 — P2)

- [ ] T209 Rename `MaxIdleConns int32 \`mapstructure:"max_idle_conns"\`` to `MinConns int32 \`mapstructure:"min_conns"\`` in cmd/client-admin/config.go; update setDefaults from `database.max_idle_conns` to `database.min_conns`; update connectDB to use `cfg.Database.MinConns`
- [ ] T210 Update deploy/kustomize/client-admin/base/configmap.yaml and deploy/client-admin-config.yaml (after 14D move) with renamed `min_conns` field

### Sub-phase 14J — RunMigrations Doc Fix (#14 — P2)

- [ ] T211 [P] Fix RunMigrations doc comment in internal/admin/postgres/migrate.go: change "It returns the number of applied migrations or an error" to "It returns an error if migration fails; nil when all migrations are applied successfully or no changes are needed"

### Sub-phase 14K — gen_random_uuid() Documentation (#15 — P2)

- [ ] T212 [P] Add doc comment to internal/admin/postgres/migrations/001_initial.up.sql: `-- gen_random_uuid() is a core PostgreSQL function since PG13. No pgcrypto extension is required for PG18+.`

### Sub-phase 14L — Validation

- [ ] T213 Run `go build ./...` to verify compile blockers are resolved
- [ ] T214 Run `go mod tidy` to pick up cobra dependency
- [ ] T215 Run `make fmt` and `make lint` — verify zero issues
- [ ] T216 Run `make test-unit` — all unit tests pass with PG18 containers and new repo tests
- [ ] T217 Run `make test-system` — all system tests pass with PG18 containers
- [ ] T218 Run `make vulncheck` — no new vulnerabilities
- [ ] T219 Run `docker build .` — unified Dockerfile builds successfully
- [ ] T220 Run `kubectl apply --dry-run=client` — deployment manifests validate

**Checkpoint**: All 16 PR #8 review comments addressed. Compile blockers resolved (14A), deployment volume mount added (14B), cobra CLI migration complete (14C), config relocated to /deploy (14D), unified Dockerfile builds all binaries (14E), handler architecture aligned with audit service (14F), race condition eliminated via atomic SQL (14G), PostgreSQL upgraded to 18 (14H), pool config semantics corrected (14I), docs fixed (14J, 14K). Full validation suite passes (14L).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Foundation)**: No dependencies — can start immediately
- **Phase 2 (Infrastructure)**: Depends on Phase 1 (domain types, interfaces)
- **Phase 3 (Service)**: Depends on Phase 1 (interfaces) and Phase 2 (for reference; uses mocks)
- **Phase 4 (Transport)**: Depends on Phase 3 (service interfaces)
- **Phase 5 (Application)**: Depends on Phases 1-4 (wires all layers)
- **Phase 6 (Deployment)**: Depends on Phase 5 (needs buildable binary)
- **Phase 7 (System Tests)**: Depends on Phase 5 (needs runnable service)
- **Phase 8 (Build & Quality)**: Depends on all previous phases
- **Phase 9 (OTel & Fixes)**: Depends on Phases 1-8 (modifies code across all layers)
- **Phase 10 (QR Fixes)**: Depends on Phase 9 (modifies code across all layers; some fixes touch same files as Phase 9)
- **Phase 11 (CR3 Fixes)**: Depends on Phase 10 (modifies code across all layers; fixes touch same files as Phase 9-10: response.go, client_service.go, audit_emitter.go, middleware.go, main.go, domain/service.go, cache)
- **Phase 12 (CR4 Fixes)**: Depends on Phase 11 (modifies code across service, transport, cache, application, and test layers; fixes touch same files as Phase 11: authorization_service.go, response.go, authorization_cache.go, audit_emitter.go, handler.go, main.go)
- **Phase 13 (CR5 Fixes)**: Depends on Phase 12 (modifies code across domain, infrastructure, transport, service, cache, application, and test layers; 13A touches response.go and postgres/ files, 13D touches authorization_cache.go and main.go, 13E touches response_test.go, 13F touches constructor_error_test.go)
- **Phase 14 (PR #8 Fixes)**: Depends on Phase 13 (modifies code across all layers: main.go cobra migration, config relocation, handler consolidation, repository atomic SQL, deployment manifests, Dockerfile, test images). Sub-phases 14A/14B/14H/14J/14K are independent quick fixes. 14C (cobra) must precede 14D (config paths) and 14I (config rename) since all touch main.go/config.go. 14E (Dockerfile), 14F (handler), 14G (repos) are mutually independent but all depend on compilable code (14A). 14L (validation) depends on all other sub-phases.

### User Story Dependencies

- **US1 (Register Client, P1)**: Foundational — all other stories depend on client existence
- **US2 (Path Rules, P1)**: Depends on US1 (needs active client)
- **US3 (Authorization Check, P1)**: Depends on US1 + US2 (needs client + path rules)
- **US4 (Role Assignment, P2)**: Depends on US1 + US5 (needs client + roles)
- **US5 (Role CRUD, P2)**: Independent of other stories (roles are standalone entities)
- **US6 (Remove Client, P2)**: Depends on US1 (needs client to delete)
- **US7 (Client Details, P3)**: Depends on US1, US2, US4 (needs full profile data)

### Within Each Phase

- Tests MUST be written and FAIL before implementation (Constitution §I)
- Domain types before interfaces
- Interfaces before implementations
- Unit tests before integration tests
- Core logic before cross-cutting (middleware, observability)

### Parallel Opportunities

- **Phase 1**: T002/T003, T004/T005, T006/T007 can all run in parallel (different entity files)
- **Phase 2**: T012/T013, T014/T015, T016/T017 can run in parallel (different repository files)
- **Phase 3**: T018/T019 (cache) and T020/T021 (audit) can run in parallel. Service tasks are sequential within each user story but different user stories' service tests can overlap.
- **Phase 4**: T035/T036 (middleware) parallel with handler test writing. Handler test/impl pairs for different endpoints can overlap.
- **Phase 7**: All system tests (T058-T064) can run in parallel (different test files, each self-contained)
- **Phase 10**: Test tasks T089, T093, T097, T099, T101 can all run in parallel (different files). Sub-phases 10B, 10G, 10H share response.go — sequence those implementations. Sub-phases 10A, 10C, 10D, 10E, 10F target independent files.
- **Phase 11**: Test tasks T111, T119, T125, T128, T130, T133, T135-T139 can all run in parallel (different files). Sub-phases 11A and 11B are independent. 11C and 11D-11E are independent. 11F-11H are independent (different middleware/cache/domain files). 11I system tests are all independent. 11B (AuditEmitter interface change) must complete before 11D (constructor error propagation) since both modify audit_emitter.go.
- **Phase 12**: Test tasks T143, T145, T147, T150, T152, T154, T158 can all run in parallel (different files). Sub-phases 12A (authorization_service.go) and 12B (authorization_cache.go) are independent. 12C and 12H both target response.go — sequence those (12C first). 12A must complete before 12E (both touch authorization_service.go). 12F must complete before 12L (both touch audit_emitter.go). 12K must complete before 12J (tests depend on 12K impl). 12D (test-only fix) is fully independent. 12G (handler.go) is fully independent. 12I (new test file) is fully independent.
- **Phase 13**: Test tasks T165 (postgres/errors_test.go), T171 (client_service_test.go, role_service_test.go), T174 (authorization_cache_test.go) can run in parallel (different files). 13A is sequential internally (T164→T165→T166→T167→T168→T169). 13A must complete before 13E (both touch response_test.go). 13B and 13D both touch main.go — sequence those (13B first, then 13D). 13C (service files) is independent of 13A. 13E (test-only, response_test.go) is independent of 13D. 13F (test-only, constructor_error_test.go) is fully independent. Sub-phases 13B, 13C, 13F can run in parallel with 13A.
- **Phase 14**: Sub-phases 14A (T183-T185), 14B (T186-T187), 14H (T206-T208), 14J (T211), 14K (T212) can all run in parallel (different files, no interdependencies). 14C (T188-T190) must complete before 14D (T191-T192) and 14I (T209-T210) since all touch main.go/config.go. 14E (T193-T194) is independent (Dockerfile only). 14F (T195-T198) touches handler.go, routes.go, main.go — must sequence after 14C. 14G (T199-T205) touches postgres/ repos — fully independent of 14C/14D/14F. 14L (T213-T220) depends on all other sub-phases. Recommended execution order: 14A → {14B, 14H, 14J, 14K} in parallel → 14C → {14D+14I, 14E, 14F, 14G} in parallel → 14L.

---

## Parallel Example: Phase 1 — Domain Types

```bash
# All entity types + tests can be developed in parallel:
Task T002+T003: Client entity + validation tests in internal/admin/domain/client{,_test}.go
Task T004+T005: Role entity + validation tests in internal/admin/domain/role{,_test}.go
Task T006+T007: PathRule entity + validation tests in internal/admin/domain/path_rule{,_test}.go
```

## Parallel Example: Phase 7 — System Tests

```bash
# All 7 user story system tests can be developed in parallel:
Task T058: US1 system test in tests/system/us1_register_client_test.go
Task T059: US2 system test in tests/system/us2_path_rules_test.go
Task T060: US3 system test in tests/system/us3_authorization_test.go
Task T061: US4 system test in tests/system/us4_role_assignment_test.go
Task T062: US5 system test in tests/system/us5_role_crud_test.go
Task T063: US6 system test in tests/system/us6_remove_client_test.go
Task T064: US7 system test in tests/system/us7_client_details_test.go
```

---

## Implementation Strategy

### MVP First (US1 + US2 + US3)

1. Complete Phase 1: Domain types and validation
2. Complete Phase 2: PostgreSQL repositories
3. Complete Phase 3: Service layer (focus on US1, US2, US3 tasks)
4. Complete Phase 4: Transport (focus on client + path rule + authorize endpoints)
5. Complete Phase 5: Wiring
6. **STOP and VALIDATE**: System tests for US1, US2, US3
7. The three P1 stories deliver the minimum viable authorization system

### Incremental Delivery

1. Phases 1-5 → Foundation + P1 stories → MVP authorization system
2. Add US4 + US5 (role management) → Role classification ready
3. Add US6 (remove client) → Full lifecycle management
4. Add US7 (client details) → Full profile retrieval
5. Phase 6-8 → Deployment, system tests, quality gates

### Sequential Team Strategy

With a single Software Engineer:
1. Execute phases 1-8 sequentially
2. Within each phase, work through tasks in order
3. Commit after each task or logical group
4. Each phase checkpoint validates progress

---

## Notes

- [P] tasks = different files, no dependencies on incomplete tasks
- [US*] label maps task to specific user story for traceability
- TDD order is mandatory: write failing test → implement → verify pass
- All repository tests use Testcontainers PostgreSQL (not mocks)
- All system tests use Testcontainers PostgreSQL + full HTTP stack
- Service tests use mock repositories and audit emitter
- Handler tests use mock services
- Cache invalidation must be tested explicitly on path rule mutations
- Audit emission must be verified as best-effort (log failure, don't block)
- Commit after each task with `Co-Authored-By: Paperclip <noreply@paperclip.ing>`

## Summary

| Metric | Value |
|--------|-------|
| Total tasks | 220 |
| Phase 1 (Foundation) | 9 tasks |
| Phase 2 (Infrastructure) | 8 tasks |
| Phase 3 (Service) | 16 tasks |
| Phase 4 (Transport) | 16 tasks |
| Phase 5 (Application) | 4 tasks |
| Phase 6 (Deployment) | 3 tasks |
| Phase 7 (System Tests) | 8 tasks |
| Phase 8 (Build & Quality) | 4 tasks |
| Phase 9 (OTel & Fixes) | 20 tasks |
| Phase 10 (QR Fixes) | 22 tasks |
| Phase 11 (CR3 Fixes) | 32 tasks |
| Phase 12 (CR4 Fixes) | 21 tasks |
| Phase 13 (CR5 Fixes) | 19 tasks |
| Phase 14 (PR #8 Fixes) | 38 tasks |
| User stories covered | 7 (US1-US7) |
| System tests per story | 1 each (7 total) + 5 negative-path additions + 1 race condition test |
| PR #8 comments addressed (Phase 14) | 16 findings: 4×P0 (compile, deploy), 8×P1 (arch, race, version), 4×P2 (config, docs) |
| Findings addressed (Phase 9) | F1 (critical), F2 (high), F3 (high), F4 (medium), F5 (medium), F6 (low) |
| Findings addressed (Phase 10) | C1 (critical), C2 (critical), H1 (high), H2 (high), H3 (high), H4 (high), H5 (high), H6 (high) |
| Findings addressed (Phase 11) | C1 (critical), C2 (critical), H3 (high), H4 (high), H5 (high), M9 (medium), M10 (medium), M11 (medium), M12 (medium), M13 (medium) |
| Findings addressed (Phase 12) | R1 (high), R2 (high), R3 (high), R4 (high), R5 (medium), R6 (medium), R7 (medium), R8 (medium), R9 (medium), R10 (medium), R11 (medium), R12 (medium) |
| Findings addressed (Phase 13) | C1 (critical), H1 (high), H2 (high), H3 (high), H4 (high), H5 (high) |
| Parallel phases | Phases 1, 2, 3 (partial), 4 (partial), 7, 9 (partial), 10 (partial), 11 (partial), 12 (partial), 13 (partial), 14 (partial) |
| MVP scope | US1 + US2 + US3 (P1 stories) |
