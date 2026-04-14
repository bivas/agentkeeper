# Tasks: Session Manager

**Input**: Design documents from `/specs/003-session-manager/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/http-api.md

**Tests**: Tests are REQUIRED. Every user story MUST include unit or contract tests written
first and at least one Testcontainers-based system test.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Go microservice**: `internal/session/` for domain/infra/transport, `cmd/session-manager/` for application wiring
- **System tests**: `tests/system/`
- **Migrations**: `internal/session/postgres/migrations/`
- **Deployment**: `deploy/kustomize/session-manager/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization, directory structure, dependency management

- [X] T001 Create directory structure: `internal/session/{domain,postgres/migrations,service,cache,registry}`, `internal/session/transport/http`, `cmd/session-manager`, `deploy/kustomize/session-manager/base`, `tests/system`
- [X] T002 Update go.mod with new dependencies: `golang.org/x/crypto` (bcrypt), ensure `pgx/v5`, `pgxpool`, `golang-migrate/v4`, `chi/v5`, `viper`, `zap`, `google/uuid`, `testify`, `testcontainers-go` are present; run `go mod tidy`
- [X] T003 [P] Update Makefile with `build-session`, `docker-build-session`, and session-manager-specific test targets matching existing patterns for client-auditor and client-admin

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Domain types, validation, interfaces, PostgreSQL schema, and repository implementations that ALL user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Domain Types and Validation

- [X] T004 [P] Define `Session` entity, `SessionStatus` enum (`active`, `expired`, `revoked`), and validation rules (clientID non-zero UUID, tokenHash 64 hex chars, expiresAt after createdAt, valid status) in `internal/session/domain/session.go`; include unit tests in `internal/session/domain/session_test.go`
- [X] T005 [P] Define `ClientCredential` entity, `CredentialStatus` enum (`active`, `revoked`), and validation rules (clientID non-zero UUID, secretHash non-empty, valid status) in `internal/session/domain/credential.go`; include unit tests in `internal/session/domain/credential_test.go`
- [X] T006 [P] Define domain error types (`ErrNotFound`, `ErrConflict`, `ErrSessionExpired`, `ErrSessionRevoked`, `ErrUnauthorized`, `ErrClientNotActive`, `ErrInfrastructure`) and `ValidationError`/`FieldError` in `internal/session/domain/errors.go`
- [X] T007 [P] Define repository interfaces `SessionRepository` and `CredentialRepository` with all method signatures per plan in `internal/session/domain/repository.go`
- [X] T008 [P] Define service/component interfaces `SessionService`, `Authenticator`, `ClientRegistryClient`, `SessionCache`, `AuditEmitter` in `internal/session/domain/service.go`

### PostgreSQL Infrastructure

- [X] T009 Create migration SQL files `internal/session/postgres/migrations/001_initial.up.sql` (sessions + client_credentials tables with indexes per data-model.md) and `internal/session/postgres/migrations/001_initial.down.sql`
- [X] T010 [P] Implement shared DB instrumentation helper (OTel metrics/traces for DB operations) in `internal/session/postgres/instrument.go`
- [X] T011 [P] Implement infrastructure error wrapping (pgx error → domain error mapping) in `internal/session/postgres/errors.go`
- [X] T012 Implement migration runner using golang-migrate with embedded SQL (same pattern as admin) in `internal/session/postgres/migrate.go`

### Repository Implementations

- [X] T013 Write `SessionRepository` tests using Testcontainers PostgreSQL covering Create, GetByID, GetByTokenHash, UpdateLastActivity, RefreshExpiry, RevokeByClient, SweepExpired in `internal/session/postgres/session_repo_test.go`
- [X] T014 Implement `SessionRepository` PostgreSQL (all 7 methods: Create, GetByID, GetByTokenHash, UpdateLastActivity, RefreshExpiry, RevokeByClient, SweepExpired) in `internal/session/postgres/session_repo.go`
- [X] T015 Write `CredentialRepository` tests using Testcontainers PostgreSQL covering Create, GetActiveByClientID, UpdateLastUsed in `internal/session/postgres/credential_repo_test.go`
- [X] T016 Implement `CredentialRepository` PostgreSQL (Create, GetActiveByClientID, UpdateLastUsed) in `internal/session/postgres/credential_repo.go`

### Transport Helpers

- [X] T017 Implement shared response/error helpers (`writeJSON`, `writeServiceError` mapping domain errors to HTTP status codes per contracts) in `internal/session/transport/http/response.go`

**Checkpoint**: Foundation ready — domain types, repositories, migrations, and response helpers are complete. User story implementation can now begin.

---

## Phase 3: User Story 1 — Client Session Authentication (Priority: P1) 🎯 MVP

**Goal**: A registered client presents credentials, authenticates against bcrypt-hashed secrets, resolves client status via client-admin, and receives an opaque session token.

**Independent Test**: Provision a credential, call POST /v1/sessions with valid/invalid credentials, verify token issuance, 401 rejection, 422 for inactive client, and audit events.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T018 [P] [US1] Write unit tests for `ClientRegistryClient` using httptest server (active client, suspended client, deleted client, network failure, 5xx response) in `internal/session/registry/client_test.go`
- [X] T019 [P] [US1] Write unit tests for `Authenticator` (valid secret matches bcrypt hash, invalid secret, no active credentials for client, revoked credential skipped) in `internal/session/service/authenticator_test.go`
- [X] T020 [P] [US1] Write unit tests for `AuditEmitter` (success emission, failure with best-effort logging, metric increment) in `internal/session/service/audit_emitter_test.go`
- [X] T021 [P] [US1] Write unit tests for `SessionService.Create` with mock repos, authenticator, registry client, audit emitter (authenticate → resolve client → generate token → hash → persist → audit → return token) in `internal/session/service/session_service_test.go`
- [X] T022 [P] [US1] Write unit tests for POST /v1/sessions handler and POST /v1/credentials handler with mock session service (valid request, invalid JSON, validation errors, 401, 422) in `internal/session/transport/http/handler_test.go`
- [X] T023 [P] [US1] Create shared system test helpers (Testcontainers PostgreSQL setup, test server startup, HTTP client helpers, mock client-admin httptest server, credential provisioning helper) in `tests/system/session_helpers_test.go`
- [X] T024 [US1] Write US-1 system test: provision credential → POST /sessions with valid creds → verify 201 + token + sessionId + expiry; POST with invalid creds → verify 401; POST with suspended client → verify 422; verify audit events in `tests/system/us1_session_create_test.go`

### Implementation for User Story 1

- [X] T025 [P] [US1] Implement `ClientRegistryClient` HTTP client (GetClient with OTel span, timeout, error mapping to ErrClientNotActive/ErrInfrastructure) in `internal/session/registry/client.go`
- [X] T026 [P] [US1] Implement bcrypt-based `Authenticator` (compare hash against active credentials from CredentialRepository, update last_used_at on match) in `internal/session/service/authenticator.go`
- [X] T027 [P] [US1] Implement `AuditEmitter` wrapping `pkg/audit.Auditor` with best-effort emission, failure logging, and metrics in `internal/session/service/audit_emitter.go`
- [X] T028 [US1] Implement `SessionService.Create` method (authenticate → resolve client via registry → generate 32-byte token via crypto/rand → SHA-256 hash → persist session → emit audit → return token) in `internal/session/service/session_service.go`
- [X] T029 [US1] Implement POST /v1/sessions handler (parse request, call service.Create, return 201 with token/sessionId/expiresAt or error) in `internal/session/transport/http/handler.go`
- [X] T030 [US1] Implement POST /v1/credentials handler (parse request, generate secret, bcrypt hash, persist via CredentialRepository, return 201 with plaintext secret shown once) in `internal/session/transport/http/handler.go`
- [X] T031 [US1] Wire router with POST /v1/sessions and POST /v1/credentials routes in `internal/session/transport/http/routes.go`

**Checkpoint**: US-1 complete — clients can authenticate and receive session tokens. POST /credentials provisions secrets. Audit trail operational.

---

## Phase 4: User Story 2 — Session Validation (Priority: P1)

**Goal**: The secret-broker calls POST /v1/sessions/validate with a bearer token and receives canonical client identity, roles, status, and remaining TTL. Optional cache provides sub-10ms p99.

**Independent Test**: Create a session, validate the token (valid), revoke the session, validate again (invalid), test with expired/unknown tokens. With cache: verify cache hit. Without cache: verify graceful degradation.

### Tests for User Story 2 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T032 [P] [US2] Write unit tests for `SessionCache` (store entry, retrieve active entry, TTL expiry eviction, per-client invalidation, disabled-mode passthrough) in `internal/session/cache/session_cache_test.go`
- [X] T033 [P] [US2] Write unit tests for `SessionService.Validate` with mock repos and cache (hash token → cache hit returns result, cache miss → DB lookup → check status/expiry → return result, expired token, revoked token, unknown token) in `internal/session/service/session_service_test.go`
- [X] T034 [P] [US2] Write unit tests for POST /v1/sessions/validate handler with mock service (valid token → 200 with valid:true, expired → 200 valid:false, revoked → 200 valid:false, unknown → 200 valid:false) in `internal/session/transport/http/handler_test.go`
- [X] T035 [US2] Write US-2 system test: create session → validate (valid, check fields) → revoke → validate (revoked) → validate unknown token → validate expired token; with cache enabled: verify cache hit on repeated validation; with cache unavailable: verify graceful degradation in `tests/system/us2_session_validate_test.go`

### Implementation for User Story 2

- [X] T036 [P] [US2] Implement `SessionCache` (map + RWMutex, configurable TTL, store/retrieve/invalidate per client, lazy eviction on read, disabled mode returns miss) in `internal/session/cache/session_cache.go`
- [X] T037 [US2] Implement `SessionService.Validate` method (SHA-256 hash token → cache check → DB fallback via GetByTokenHash → check status and expiry → update lastActivityAt → populate cache on miss → return ValidationResult with clientID, roles, status, remainingTTL) in `internal/session/service/session_service.go`
- [X] T038 [US2] Implement POST /v1/sessions/validate handler (parse request, call service.Validate, return 200 with valid/invalid response per contract) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: US-1 + US-2 complete — the core create-validate loop works. Secret-broker can authenticate clients and validate tokens.

---

## Phase 5: User Story 3 — Session Refresh (Priority: P2)

**Goal**: A client refreshes an active session before expiry, extending it by the configured TTL.

**Independent Test**: Create a session, call refresh, verify new expiry is later. Try refreshing expired/revoked sessions and verify 410 Gone.

### Tests for User Story 3 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T039 [P] [US3] Write unit tests for `SessionService.Refresh` with mock repos (active session → extend expiry → update cache → emit audit, expired session → ErrSessionExpired, revoked session → ErrSessionRevoked, not found → ErrNotFound) in `internal/session/service/session_service_test.go`
- [X] T040 [P] [US3] Write unit tests for POST /v1/sessions/{sessionId}/refresh handler with mock service (200 with new expiry, 410 Gone, 404 Not Found) in `internal/session/transport/http/handler_test.go`
- [X] T041 [US3] Write US-3 system test: create session → refresh → verify new expiresAt > original → expire session → attempt refresh → verify 410 → verify audit event in `tests/system/us3_session_refresh_test.go`

### Implementation for User Story 3

- [X] T042 [US3] Implement `SessionService.Refresh` method (get session by ID → check active status → extend expiresAt by configured TTL → update via repo → update cache → emit session.refresh audit) in `internal/session/service/session_service.go`
- [X] T043 [US3] Implement POST /v1/sessions/{sessionId}/refresh handler (parse sessionId from URL, call service.Refresh, return 200/410/404 per contract) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: US-3 complete — clients can extend active sessions to maintain long-running workflows.

---

## Phase 6: User Story 4 — Operator Session Revocation (Priority: P2)

**Goal**: An operator revokes all active sessions for a client in a single operation. Revoked sessions are immediately invalid.

**Independent Test**: Create multiple sessions for a client, revoke all, validate each token and verify all return invalid. Verify cache entries invalidated.

### Tests for User Story 4 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T044 [P] [US4] Write unit tests for `SessionService.RevokeByClient` with mock repos and cache (revoke all active → invalidate cache → emit audit per session, no active sessions → revokedCount 0) in `internal/session/service/session_service_test.go`
- [X] T045 [P] [US4] Write unit tests for DELETE /v1/sessions/by-client/{clientId} handler with mock service (200 with revokedCount, 200 with count 0) in `internal/session/transport/http/handler_test.go`
- [X] T046 [US4] Write US-4 system test: create 3 sessions for one client → DELETE /sessions/by-client/{clientId} → validate each token (all revoked) → verify revokedCount=3 → verify audit events per session; with cache: verify cache entries evicted in `tests/system/us4_session_revoke_test.go`

### Implementation for User Story 4

- [X] T047 [US4] Implement `SessionService.RevokeByClient` method (call repo.RevokeByClient → invalidate cache for client → emit session.revoke audit per revoked session → return count) in `internal/session/service/session_service.go`
- [X] T048 [US4] Implement DELETE /v1/sessions/by-client/{clientId} handler (parse clientId from URL, call service.RevokeByClient, return 200 with clientId and revokedCount) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: US-4 complete — operators can immediately invalidate all sessions for a compromised or decommissioned client.

---

## Phase 7: User Story 5 — Automatic Session Expiry (Priority: P3)

**Goal**: Sessions expire after the configured TTL. A background sweep marks expired sessions and emits audit events for data consistency.

**Independent Test**: Create a session with short TTL, wait for expiry, validate (rejected), trigger sweep, verify DB status updated to expired, verify audit events.

### Tests for User Story 5 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T049 [P] [US5] Write unit tests for `SessionService.SweepExpired` with mock repos (query expired sessions → mark expired → emit audit per session, no expired → noop) in `internal/session/service/session_service_test.go`
- [X] T050 [US5] Write US-5 system test: create session with short TTL (e.g. 2s) → wait for expiry → validate (expired) → trigger sweep → verify session status='expired' in DB → verify session-expire audit events in `tests/system/us5_session_expiry_test.go`

### Implementation for User Story 5

- [X] T051 [US5] Implement `SessionService.SweepExpired` method (call repo.SweepExpired → for each expired session ID emit session.expire audit → return expired count and log summary) in `internal/session/service/session_service.go`

**Checkpoint**: US-5 complete — expired sessions are cleaned up and audited. Validation already rejects expired tokens in real-time (from US-2); sweep ensures data consistency.

---

## Phase 8: User Story 6 — Session Status Retrieval (Priority: P3)

**Goal**: An operator retrieves a session's current status and metadata for diagnostics and audit.

**Independent Test**: Create a session, GET its status (active), revoke it, GET again (revoked with revokedAt), GET nonexistent ID (404).

### Tests for User Story 6 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T052 [P] [US6] Write unit tests for `SessionService.Get` with mock repos (active session → return metadata, revoked session → return with revokedAt, not found → ErrNotFound) in `internal/session/service/session_service_test.go`
- [X] T053 [P] [US6] Write unit tests for GET /v1/sessions/{sessionId} handler with mock service (200 active, 200 revoked, 404 not found) in `internal/session/transport/http/handler_test.go`
- [X] T054 [US6] Write US-6 system test: create session → GET /sessions/{id} (active, verify all fields) → revoke → GET again (revoked, verify revokedAt) → GET nonexistent → verify 404 in `tests/system/us6_session_status_test.go`

### Implementation for User Story 6

- [X] T055 [US6] Implement `SessionService.Get` method (call repo.GetByID → return session metadata or ErrNotFound) in `internal/session/service/session_service.go`
- [X] T056 [US6] Implement GET /v1/sessions/{sessionId} handler (parse sessionId, call service.Get, return 200 with full session metadata or 404) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: All 6 user stories independently functional and testable.

---

## Phase 9: Application Wiring & Deployment

**Purpose**: Wire all components in main.go, add config/OTel/middleware/health, create deployment manifests

- [X] T057 [P] Define configuration struct (database, session, cache, client_registry, audit, server, log, otel sections) and implement viper-based config loading with `AGENTKEEPER_` env prefix in `cmd/session-manager/config.go`
- [X] T058 [P] Implement OTel provider setup (MeterProvider + TracerProvider, stdout or OTLP exporter) in `cmd/session-manager/otel.go`
- [X] T059 [P] Implement request middleware (otelhttp instrumentation, request ID propagation, panic recovery, request logging via zap) in `internal/session/transport/http/middleware.go`; include unit tests in `internal/session/transport/http/middleware_test.go`
- [X] T060 [P] Implement health handler (GET /healthz with DB ping + optional cache status) in `internal/session/transport/http/health.go`; include unit tests in `internal/session/transport/http/health_test.go`
- [X] T061 Implement `main.go` wiring: config → logger → OTel → pgxpool → migrate → repos → audit → cache (if enabled) → authenticator → registry client → session service → handler → health handler → router with middleware → http.Server → background sweep goroutine (ticker + context cancellation) → signal handling → graceful shutdown (stop sweep → stop server → close auditor → close OTel → close DB pool) in `cmd/session-manager/main.go`
- [X] T062 [P] Create `Dockerfile.session-manager` (multi-stage build: Go builder → scratch/distroless runtime)
- [X] T063 [P] Create Kustomize base manifests (`deploy/kustomize/session-manager/base/kustomization.yaml`, `deployment.yaml`, `service.yaml`, `configmap.yaml`)

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: Quality validation, cross-reference verification, developer workflow

- [X] T064 Verify all make targets pass: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`
- [X] T065 Cross-reference implementation against all 20 functional requirements (FR-001 through FR-020) from spec.md — verify each has corresponding code
- [X] T066 Cross-reference implementation against all 8 success criteria (SC-001 through SC-008) from spec.md — verify each is satisfied
- [X] T067 Validate quickstart.md instructions: build, configure, run, and test commands execute successfully
- [X] T068 [P] Verify structured logging covers all log events from plan observability design (10 log events)
- [X] T069 [P] Verify OTel metrics and traces cover all items from plan observability design (12 metrics, 8 trace spans)

---

## Phase 11: Code Review Remediation — Critical & Security (R-001, R-002, R-005, R-006, R-008)

**Purpose**: Fix critical bugs and security issues identified in code review findings AGE-166.

**⚠️ CRITICAL**: These are security-sensitive fixes. Each fix must include regression tests that prove the bug existed and is now resolved.

### Sentinel Error Comparison Fixes (R-001, R-002, R-005)

- [X] T070 [P] Write regression tests for wrapped sentinel error handling: (1) mock `registry.GetClient` returning `fmt.Errorf("lookup: %w", domain.ErrInfrastructure)` in `Create` → verify error propagates without false `session.create-denied` audit; (2) mock `sessions.GetByTokenHash` returning `fmt.Errorf("pg: %w", domain.ErrNotFound)` in `Validate` → verify not-found handling; (3) mock `registry.GetClient` returning wrapped `ErrInfrastructure` in `evaluateSession` → verify error propagates (not nil-role fallthrough) in `internal/session/service/session_service_test.go`
- [X] T071 [P] Fix R-001: Replace `err != domain.ErrInfrastructure` with `!errors.Is(err, domain.ErrInfrastructure)` at `session_service.go:161` in `Create` method; add `"errors"` import if needed
- [X] T072 [P] Fix R-005: Replace `err == domain.ErrNotFound` with `errors.Is(err, domain.ErrNotFound)` at `session_service.go:302` in `Validate` method
- [X] T073 [P] Fix R-002: Replace `err == domain.ErrInfrastructure` with `errors.Is(err, domain.ErrInfrastructure)` at `session_service.go:409` in `evaluateSession` method

### Cache TOCTOU Race Fix (R-006)

- [X] T074 Write concurrent regression test exercising Store-during-eviction race: goroutine A calls `Get` with an expired entry, goroutine B calls `Store` with a fresh entry for same tokenHash between RUnlock and Lock, verify fresh entry is NOT deleted in `internal/session/cache/session_cache_test.go`
- [X] T075 Fix R-006: Refactor `SessionCache.Get` to re-read the entry after acquiring the write lock for TTL eviction and only delete if the entry's `LoadedAt` matches the stale value in `internal/session/cache/session_cache.go`

### Missing Domain Validation (R-008)

- [X] T076 Write unit test verifying `SessionService.Create` rejects a session that would fail domain validation (e.g., mock token generation to produce invalid hash format) in `internal/session/service/session_service_test.go`
- [X] T077 Fix R-008: Add `session.Validate()` call before `s.sessions.Create(ctx, session)` in `SessionService.Create`; return validation error on failure in `internal/session/service/session_service.go`

**Checkpoint**: All critical security and correctness bugs (R-001, R-002, R-005, R-006, R-008) fixed. All existing + new tests pass.

---

## Phase 12: Code Review Remediation — Constitution Compliance & Error Handling (R-003, R-004, R-007, R-009)

**Purpose**: Fix constitution compliance violations and error handling gaps identified in code review findings AGE-166.

### Silent Error Suppression Fix (R-003)

- [X] T078 [P] Fix R-003a: Replace `_ = s.sessions.UpdateLastActivity(...)` with warn-level logging at `session_service.go:365` (`evaluateCacheEntry`) and `session_service.go:415` (`evaluateSession`); log error with `zap.String("session_id", ...)` context in `internal/session/service/session_service.go`
- [X] T079 [P] Fix R-003b: Replace `_ = a.creds.UpdateLastUsed(...)` with warn-level logging at `authenticator.go:34`; add `*zap.Logger` dependency to authenticator struct and update `NewAuthenticator` constructor in `internal/session/service/authenticator.go`; update all `NewAuthenticator` call sites (`cmd/session-manager/main.go`, test files)

### Business Logic Extraction (R-004)

- [X] T080 Add `CredentialService` interface with `CreateCredential(ctx context.Context, clientID uuid.UUID) (*ClientCredential, string, error)` method to `internal/session/domain/service.go`
- [X] T081 Write unit tests for `CredentialService.CreateCredential` covering: valid creation returns credential + plaintext secret, bcrypt hash is stored, invalid clientID returns validation error in `internal/session/service/credential_service_test.go`
- [X] T082 Implement `CredentialServiceImpl` in `internal/session/service/credential_service.go`: crypto/rand secret generation → bcrypt hash → domain entity construction → repo persist → return credential + plaintext secret
- [X] T083 Refactor `handler.go CreateCredential` to delegate to `CredentialService.CreateCredential`; update `Handler` struct to accept `CredentialService` instead of `CredentialRepository`; update `NewHandler` constructor and all call sites (main.go, handler tests)

### Missing Error Mapping (R-007)

- [X] T084 [P] Write unit test in `internal/session/transport/http/response_test.go` verifying `writeServiceError` maps `context.DeadlineExceeded` to HTTP 504 and maps wrapped `context.DeadlineExceeded` to HTTP 504
- [X] T085 [P] Fix R-007: Add `errors.Is(err, context.DeadlineExceeded)` check in `writeServiceError` mapping to HTTP 504 Gateway Timeout, placed before the `context.Canceled` check in `internal/session/transport/http/response.go`

### Misleading Log Key Fix (R-009)

- [X] T086 [P] Fix R-009: Change `"session.sweep.completed"` to `"session.sweep.failed"` in the error branch at `cmd/session-manager/main.go:169`

### Quality Gate

- [X] T087 Verify all make targets pass after remediation: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`

**Checkpoint**: All 9 code review findings (R-001 through R-009) remediated. Constitution §III and §V compliance restored. All tests pass.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion — BLOCKS all user stories
- **US-1 (Phase 3)**: Depends on Foundational (Phase 2) — no dependencies on other stories
- **US-2 (Phase 4)**: Depends on Foundational (Phase 2) — can parallel with US-1 but tests use session creation from US-1 service
- **US-3 (Phase 5)**: Depends on Foundational (Phase 2) — can start after Phase 2; uses session service from US-1
- **US-4 (Phase 6)**: Depends on Foundational (Phase 2) — can start after Phase 2; uses session service from US-1
- **US-5 (Phase 7)**: Depends on Foundational (Phase 2) — can start after Phase 2
- **US-6 (Phase 8)**: Depends on Foundational (Phase 2) — can start after Phase 2
- **Wiring & Deployment (Phase 9)**: Depends on all user stories being complete (needs all handlers/services wired)
- **Polish (Phase 10)**: Depends on Phase 9 (full application must be buildable and runnable)
- **Critical Remediation (Phase 11)**: Depends on Phase 10 — fixes security/correctness bugs from code review
- **Constitution Remediation (Phase 12)**: Depends on Phase 11 — Phase 11 sentinel error fixes must land first since R-003 changes touch overlapping lines in session_service.go

### User Story Dependencies

- **US-1 (P1)**: Foundation only — first story to implement (MVP)
- **US-2 (P1)**: Foundation + session service Create method from US-1 (validation needs sessions to exist)
- **US-3 (P2)**: Foundation + session service from US-1 (refresh operates on existing sessions)
- **US-4 (P2)**: Foundation + session service from US-1 (revocation operates on existing sessions)
- **US-5 (P3)**: Foundation + session service from US-1 (sweep operates on existing sessions)
- **US-6 (P3)**: Foundation only — read-only query, independent of other stories

### Recommended Execution Order

Sequential (single developer): Phase 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 → 11 → 12

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Service methods before transport handlers
- Unit tests before system tests (system tests validate the full stack)

### Parallel Opportunities

- **Phase 2**: T004–T008 (domain types/interfaces) are all parallel — different files
- **Phase 2**: T010–T011 (instrument.go, errors.go) are parallel — different files
- **Phase 2**: T013+T015 (repo tests) can parallel after T009 (migrations)
- **Phase 3 (US-1)**: T018–T022 (all unit tests) are parallel — different test files
- **Phase 3 (US-1)**: T025–T027 (registry, authenticator, audit emitter) are parallel — different files
- **Phase 4 (US-2)**: T032–T034 (all tests) are parallel
- **Phase 9**: T057–T060 + T062–T063 are all parallel — independent files
- **Phase 11**: T070 (regression tests) parallel with T074 (cache race test) — different files; T071–T073 (sentinel fixes) are all parallel — same file, different methods
- **Phase 12**: T078+T079 (silent error fixes) parallel — different files; T084+T085+T086 parallel — different files

---

## Parallel Example: User Story 1

```bash
# Write all US-1 unit tests in parallel (different files):
Task T018: "ClientRegistryClient tests in registry/client_test.go"
Task T019: "Authenticator tests in service/authenticator_test.go"
Task T020: "AuditEmitter tests in service/audit_emitter_test.go"
Task T021: "SessionService.Create tests in service/session_service_test.go"
Task T022: "Handler tests in transport/http/handler_test.go"

# Implement infrastructure components in parallel (different files):
Task T025: "ClientRegistryClient in registry/client.go"
Task T026: "Authenticator in service/authenticator.go"
Task T027: "AuditEmitter in service/audit_emitter.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL — blocks all stories)
3. Complete Phase 3: User Story 1 (client authentication + credential provisioning)
4. **STOP and VALIDATE**: Run US-1 system test independently
5. Deploy/demo if ready — minimum viable authentication flow

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US-1 → Test independently → MVP authentication flow
3. Add US-2 → Test independently → Core create-validate loop complete
4. Add US-3 + US-4 → Test independently → Full session lifecycle management
5. Add US-5 + US-6 → Test independently → Background maintenance + diagnostics
6. Wire application + deploy → Production-ready service
7. Each story adds value without breaking previous stories

---

## Summary

| Metric | Count |
|--------|-------|
| Total tasks | 87 |
| Phase 1 (Setup) | 3 |
| Phase 2 (Foundational) | 14 |
| Phase 3 (US-1) | 14 |
| Phase 4 (US-2) | 7 |
| Phase 5 (US-3) | 5 |
| Phase 6 (US-4) | 5 |
| Phase 7 (US-5) | 3 |
| Phase 8 (US-6) | 5 |
| Phase 9 (Wiring) | 7 |
| Phase 10 (Polish) | 6 |
| Phase 11 (Critical Remediation) | 8 |
| Phase 12 (Constitution Remediation) | 10 |
| Parallel tasks ([P]) | 47 |
| User stories covered | 6/6 |
| System tests | 6 (one per US) |
| Functional requirements traced | 20/20 |
| Code review findings addressed | 9/9 (R-001–R-009) |

## Notes

- [P] tasks = different files, no dependencies — can run in parallel
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable
- Verify tests fail before implementing
- Observability (logging, metrics, traces) is included in each user story's service/handler implementation
- Each story has at least one Testcontainers-based system test
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
