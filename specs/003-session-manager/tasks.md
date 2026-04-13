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

- [ ] T001 Create directory structure: `internal/session/{domain,postgres/migrations,service,cache,registry}`, `internal/session/transport/http`, `cmd/session-manager`, `deploy/kustomize/session-manager/base`, `tests/system`
- [ ] T002 Update go.mod with new dependencies: `golang.org/x/crypto` (bcrypt), ensure `pgx/v5`, `pgxpool`, `golang-migrate/v4`, `chi/v5`, `viper`, `zap`, `google/uuid`, `testify`, `testcontainers-go` are present; run `go mod tidy`
- [ ] T003 [P] Update Makefile with `build-session`, `docker-build-session`, and session-manager-specific test targets matching existing patterns for client-auditor and client-admin

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Domain types, validation, interfaces, PostgreSQL schema, and repository implementations that ALL user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Domain Types and Validation

- [ ] T004 [P] Define `Session` entity, `SessionStatus` enum (`active`, `expired`, `revoked`), and validation rules (clientID non-zero UUID, tokenHash 64 hex chars, expiresAt after createdAt, valid status) in `internal/session/domain/session.go`; include unit tests in `internal/session/domain/session_test.go`
- [ ] T005 [P] Define `ClientCredential` entity, `CredentialStatus` enum (`active`, `revoked`), and validation rules (clientID non-zero UUID, secretHash non-empty, valid status) in `internal/session/domain/credential.go`; include unit tests in `internal/session/domain/credential_test.go`
- [ ] T006 [P] Define domain error types (`ErrNotFound`, `ErrConflict`, `ErrSessionExpired`, `ErrSessionRevoked`, `ErrUnauthorized`, `ErrClientNotActive`, `ErrInfrastructure`) and `ValidationError`/`FieldError` in `internal/session/domain/errors.go`
- [ ] T007 [P] Define repository interfaces `SessionRepository` and `CredentialRepository` with all method signatures per plan in `internal/session/domain/repository.go`
- [ ] T008 [P] Define service/component interfaces `SessionService`, `Authenticator`, `ClientRegistryClient`, `SessionCache`, `AuditEmitter` in `internal/session/domain/service.go`

### PostgreSQL Infrastructure

- [ ] T009 Create migration SQL files `internal/session/postgres/migrations/001_initial.up.sql` (sessions + client_credentials tables with indexes per data-model.md) and `internal/session/postgres/migrations/001_initial.down.sql`
- [ ] T010 [P] Implement shared DB instrumentation helper (OTel metrics/traces for DB operations) in `internal/session/postgres/instrument.go`
- [ ] T011 [P] Implement infrastructure error wrapping (pgx error → domain error mapping) in `internal/session/postgres/errors.go`
- [ ] T012 Implement migration runner using golang-migrate with embedded SQL (same pattern as admin) in `internal/session/postgres/migrate.go`

### Repository Implementations

- [ ] T013 Write `SessionRepository` tests using Testcontainers PostgreSQL covering Create, GetByID, GetByTokenHash, UpdateLastActivity, RefreshExpiry, RevokeByClient, SweepExpired in `internal/session/postgres/session_repo_test.go`
- [ ] T014 Implement `SessionRepository` PostgreSQL (all 7 methods: Create, GetByID, GetByTokenHash, UpdateLastActivity, RefreshExpiry, RevokeByClient, SweepExpired) in `internal/session/postgres/session_repo.go`
- [ ] T015 Write `CredentialRepository` tests using Testcontainers PostgreSQL covering Create, GetActiveByClientID, UpdateLastUsed in `internal/session/postgres/credential_repo_test.go`
- [ ] T016 Implement `CredentialRepository` PostgreSQL (Create, GetActiveByClientID, UpdateLastUsed) in `internal/session/postgres/credential_repo.go`

### Transport Helpers

- [ ] T017 Implement shared response/error helpers (`writeJSON`, `writeServiceError` mapping domain errors to HTTP status codes per contracts) in `internal/session/transport/http/response.go`

**Checkpoint**: Foundation ready — domain types, repositories, migrations, and response helpers are complete. User story implementation can now begin.

---

## Phase 3: User Story 1 — Client Session Authentication (Priority: P1) 🎯 MVP

**Goal**: A registered client presents credentials, authenticates against bcrypt-hashed secrets, resolves client status via client-admin, and receives an opaque session token.

**Independent Test**: Provision a credential, call POST /v1/sessions with valid/invalid credentials, verify token issuance, 401 rejection, 422 for inactive client, and audit events.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T018 [P] [US1] Write unit tests for `ClientRegistryClient` using httptest server (active client, suspended client, deleted client, network failure, 5xx response) in `internal/session/registry/client_test.go`
- [ ] T019 [P] [US1] Write unit tests for `Authenticator` (valid secret matches bcrypt hash, invalid secret, no active credentials for client, revoked credential skipped) in `internal/session/service/authenticator_test.go`
- [ ] T020 [P] [US1] Write unit tests for `AuditEmitter` (success emission, failure with best-effort logging, metric increment) in `internal/session/service/audit_emitter_test.go`
- [ ] T021 [P] [US1] Write unit tests for `SessionService.Create` with mock repos, authenticator, registry client, audit emitter (authenticate → resolve client → generate token → hash → persist → audit → return token) in `internal/session/service/session_service_test.go`
- [ ] T022 [P] [US1] Write unit tests for POST /v1/sessions handler and POST /v1/credentials handler with mock session service (valid request, invalid JSON, validation errors, 401, 422) in `internal/session/transport/http/handler_test.go`
- [ ] T023 [P] [US1] Create shared system test helpers (Testcontainers PostgreSQL setup, test server startup, HTTP client helpers, mock client-admin httptest server, credential provisioning helper) in `tests/system/session_helpers_test.go`
- [ ] T024 [US1] Write US-1 system test: provision credential → POST /sessions with valid creds → verify 201 + token + sessionId + expiry; POST with invalid creds → verify 401; POST with suspended client → verify 422; verify audit events in `tests/system/us1_session_create_test.go`

### Implementation for User Story 1

- [ ] T025 [P] [US1] Implement `ClientRegistryClient` HTTP client (GetClient with OTel span, timeout, error mapping to ErrClientNotActive/ErrInfrastructure) in `internal/session/registry/client.go`
- [ ] T026 [P] [US1] Implement bcrypt-based `Authenticator` (compare hash against active credentials from CredentialRepository, update last_used_at on match) in `internal/session/service/authenticator.go`
- [ ] T027 [P] [US1] Implement `AuditEmitter` wrapping `pkg/audit.Auditor` with best-effort emission, failure logging, and metrics in `internal/session/service/audit_emitter.go`
- [ ] T028 [US1] Implement `SessionService.Create` method (authenticate → resolve client via registry → generate 32-byte token via crypto/rand → SHA-256 hash → persist session → emit audit → return token) in `internal/session/service/session_service.go`
- [ ] T029 [US1] Implement POST /v1/sessions handler (parse request, call service.Create, return 201 with token/sessionId/expiresAt or error) in `internal/session/transport/http/handler.go`
- [ ] T030 [US1] Implement POST /v1/credentials handler (parse request, generate secret, bcrypt hash, persist via CredentialRepository, return 201 with plaintext secret shown once) in `internal/session/transport/http/handler.go`
- [ ] T031 [US1] Wire router with POST /v1/sessions and POST /v1/credentials routes in `internal/session/transport/http/routes.go`

**Checkpoint**: US-1 complete — clients can authenticate and receive session tokens. POST /credentials provisions secrets. Audit trail operational.

---

## Phase 4: User Story 2 — Session Validation (Priority: P1)

**Goal**: The secret-broker calls POST /v1/sessions/validate with a bearer token and receives canonical client identity, roles, status, and remaining TTL. Optional cache provides sub-10ms p99.

**Independent Test**: Create a session, validate the token (valid), revoke the session, validate again (invalid), test with expired/unknown tokens. With cache: verify cache hit. Without cache: verify graceful degradation.

### Tests for User Story 2 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T032 [P] [US2] Write unit tests for `SessionCache` (store entry, retrieve active entry, TTL expiry eviction, per-client invalidation, disabled-mode passthrough) in `internal/session/cache/session_cache_test.go`
- [ ] T033 [P] [US2] Write unit tests for `SessionService.Validate` with mock repos and cache (hash token → cache hit returns result, cache miss → DB lookup → check status/expiry → return result, expired token, revoked token, unknown token) in `internal/session/service/session_service_test.go`
- [ ] T034 [P] [US2] Write unit tests for POST /v1/sessions/validate handler with mock service (valid token → 200 with valid:true, expired → 200 valid:false, revoked → 200 valid:false, unknown → 200 valid:false) in `internal/session/transport/http/handler_test.go`
- [ ] T035 [US2] Write US-2 system test: create session → validate (valid, check fields) → revoke → validate (revoked) → validate unknown token → validate expired token; with cache enabled: verify cache hit on repeated validation; with cache unavailable: verify graceful degradation in `tests/system/us2_session_validate_test.go`

### Implementation for User Story 2

- [ ] T036 [P] [US2] Implement `SessionCache` (map + RWMutex, configurable TTL, store/retrieve/invalidate per client, lazy eviction on read, disabled mode returns miss) in `internal/session/cache/session_cache.go`
- [ ] T037 [US2] Implement `SessionService.Validate` method (SHA-256 hash token → cache check → DB fallback via GetByTokenHash → check status and expiry → update lastActivityAt → populate cache on miss → return ValidationResult with clientID, roles, status, remainingTTL) in `internal/session/service/session_service.go`
- [ ] T038 [US2] Implement POST /v1/sessions/validate handler (parse request, call service.Validate, return 200 with valid/invalid response per contract) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: US-1 + US-2 complete — the core create-validate loop works. Secret-broker can authenticate clients and validate tokens.

---

## Phase 5: User Story 3 — Session Refresh (Priority: P2)

**Goal**: A client refreshes an active session before expiry, extending it by the configured TTL.

**Independent Test**: Create a session, call refresh, verify new expiry is later. Try refreshing expired/revoked sessions and verify 410 Gone.

### Tests for User Story 3 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T039 [P] [US3] Write unit tests for `SessionService.Refresh` with mock repos (active session → extend expiry → update cache → emit audit, expired session → ErrSessionExpired, revoked session → ErrSessionRevoked, not found → ErrNotFound) in `internal/session/service/session_service_test.go`
- [ ] T040 [P] [US3] Write unit tests for POST /v1/sessions/{sessionId}/refresh handler with mock service (200 with new expiry, 410 Gone, 404 Not Found) in `internal/session/transport/http/handler_test.go`
- [ ] T041 [US3] Write US-3 system test: create session → refresh → verify new expiresAt > original → expire session → attempt refresh → verify 410 → verify audit event in `tests/system/us3_session_refresh_test.go`

### Implementation for User Story 3

- [ ] T042 [US3] Implement `SessionService.Refresh` method (get session by ID → check active status → extend expiresAt by configured TTL → update via repo → update cache → emit session.refresh audit) in `internal/session/service/session_service.go`
- [ ] T043 [US3] Implement POST /v1/sessions/{sessionId}/refresh handler (parse sessionId from URL, call service.Refresh, return 200/410/404 per contract) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: US-3 complete — clients can extend active sessions to maintain long-running workflows.

---

## Phase 6: User Story 4 — Operator Session Revocation (Priority: P2)

**Goal**: An operator revokes all active sessions for a client in a single operation. Revoked sessions are immediately invalid.

**Independent Test**: Create multiple sessions for a client, revoke all, validate each token and verify all return invalid. Verify cache entries invalidated.

### Tests for User Story 4 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T044 [P] [US4] Write unit tests for `SessionService.RevokeByClient` with mock repos and cache (revoke all active → invalidate cache → emit audit per session, no active sessions → revokedCount 0) in `internal/session/service/session_service_test.go`
- [ ] T045 [P] [US4] Write unit tests for DELETE /v1/sessions/by-client/{clientId} handler with mock service (200 with revokedCount, 200 with count 0) in `internal/session/transport/http/handler_test.go`
- [ ] T046 [US4] Write US-4 system test: create 3 sessions for one client → DELETE /sessions/by-client/{clientId} → validate each token (all revoked) → verify revokedCount=3 → verify audit events per session; with cache: verify cache entries evicted in `tests/system/us4_session_revoke_test.go`

### Implementation for User Story 4

- [ ] T047 [US4] Implement `SessionService.RevokeByClient` method (call repo.RevokeByClient → invalidate cache for client → emit session.revoke audit per revoked session → return count) in `internal/session/service/session_service.go`
- [ ] T048 [US4] Implement DELETE /v1/sessions/by-client/{clientId} handler (parse clientId from URL, call service.RevokeByClient, return 200 with clientId and revokedCount) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: US-4 complete — operators can immediately invalidate all sessions for a compromised or decommissioned client.

---

## Phase 7: User Story 5 — Automatic Session Expiry (Priority: P3)

**Goal**: Sessions expire after the configured TTL. A background sweep marks expired sessions and emits audit events for data consistency.

**Independent Test**: Create a session with short TTL, wait for expiry, validate (rejected), trigger sweep, verify DB status updated to expired, verify audit events.

### Tests for User Story 5 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T049 [P] [US5] Write unit tests for `SessionService.SweepExpired` with mock repos (query expired sessions → mark expired → emit audit per session, no expired → noop) in `internal/session/service/session_service_test.go`
- [ ] T050 [US5] Write US-5 system test: create session with short TTL (e.g. 2s) → wait for expiry → validate (expired) → trigger sweep → verify session status='expired' in DB → verify session-expire audit events in `tests/system/us5_session_expiry_test.go`

### Implementation for User Story 5

- [ ] T051 [US5] Implement `SessionService.SweepExpired` method (call repo.SweepExpired → for each expired session ID emit session.expire audit → return expired count and log summary) in `internal/session/service/session_service.go`

**Checkpoint**: US-5 complete — expired sessions are cleaned up and audited. Validation already rejects expired tokens in real-time (from US-2); sweep ensures data consistency.

---

## Phase 8: User Story 6 — Session Status Retrieval (Priority: P3)

**Goal**: An operator retrieves a session's current status and metadata for diagnostics and audit.

**Independent Test**: Create a session, GET its status (active), revoke it, GET again (revoked with revokedAt), GET nonexistent ID (404).

### Tests for User Story 6 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T052 [P] [US6] Write unit tests for `SessionService.Get` with mock repos (active session → return metadata, revoked session → return with revokedAt, not found → ErrNotFound) in `internal/session/service/session_service_test.go`
- [ ] T053 [P] [US6] Write unit tests for GET /v1/sessions/{sessionId} handler with mock service (200 active, 200 revoked, 404 not found) in `internal/session/transport/http/handler_test.go`
- [ ] T054 [US6] Write US-6 system test: create session → GET /sessions/{id} (active, verify all fields) → revoke → GET again (revoked, verify revokedAt) → GET nonexistent → verify 404 in `tests/system/us6_session_status_test.go`

### Implementation for User Story 6

- [ ] T055 [US6] Implement `SessionService.Get` method (call repo.GetByID → return session metadata or ErrNotFound) in `internal/session/service/session_service.go`
- [ ] T056 [US6] Implement GET /v1/sessions/{sessionId} handler (parse sessionId, call service.Get, return 200 with full session metadata or 404) and wire route in `internal/session/transport/http/handler.go` and `routes.go`

**Checkpoint**: All 6 user stories independently functional and testable.

---

## Phase 9: Application Wiring & Deployment

**Purpose**: Wire all components in main.go, add config/OTel/middleware/health, create deployment manifests

- [ ] T057 [P] Define configuration struct (database, session, cache, client_registry, audit, server, log, otel sections) and implement viper-based config loading with `AGENTKEEPER_` env prefix in `cmd/session-manager/config.go`
- [ ] T058 [P] Implement OTel provider setup (MeterProvider + TracerProvider, stdout or OTLP exporter) in `cmd/session-manager/otel.go`
- [ ] T059 [P] Implement request middleware (otelhttp instrumentation, request ID propagation, panic recovery, request logging via zap) in `internal/session/transport/http/middleware.go`; include unit tests in `internal/session/transport/http/middleware_test.go`
- [ ] T060 [P] Implement health handler (GET /healthz with DB ping + optional cache status) in `internal/session/transport/http/health.go`; include unit tests in `internal/session/transport/http/health_test.go`
- [ ] T061 Implement `main.go` wiring: config → logger → OTel → pgxpool → migrate → repos → audit → cache (if enabled) → authenticator → registry client → session service → handler → health handler → router with middleware → http.Server → background sweep goroutine (ticker + context cancellation) → signal handling → graceful shutdown (stop sweep → stop server → close auditor → close OTel → close DB pool) in `cmd/session-manager/main.go`
- [ ] T062 [P] Create `Dockerfile.session-manager` (multi-stage build: Go builder → scratch/distroless runtime)
- [ ] T063 [P] Create Kustomize base manifests (`deploy/kustomize/session-manager/base/kustomization.yaml`, `deployment.yaml`, `service.yaml`, `configmap.yaml`)

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: Quality validation, cross-reference verification, developer workflow

- [ ] T064 Verify all make targets pass: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`
- [ ] T065 Cross-reference implementation against all 20 functional requirements (FR-001 through FR-020) from spec.md — verify each has corresponding code
- [ ] T066 Cross-reference implementation against all 8 success criteria (SC-001 through SC-008) from spec.md — verify each is satisfied
- [ ] T067 Validate quickstart.md instructions: build, configure, run, and test commands execute successfully
- [ ] T068 [P] Verify structured logging covers all log events from plan observability design (10 log events)
- [ ] T069 [P] Verify OTel metrics and traces cover all items from plan observability design (12 metrics, 8 trace spans)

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

### User Story Dependencies

- **US-1 (P1)**: Foundation only — first story to implement (MVP)
- **US-2 (P1)**: Foundation + session service Create method from US-1 (validation needs sessions to exist)
- **US-3 (P2)**: Foundation + session service from US-1 (refresh operates on existing sessions)
- **US-4 (P2)**: Foundation + session service from US-1 (revocation operates on existing sessions)
- **US-5 (P3)**: Foundation + session service from US-1 (sweep operates on existing sessions)
- **US-6 (P3)**: Foundation only — read-only query, independent of other stories

### Recommended Execution Order

Sequential (single developer): Phase 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10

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
| Total tasks | 69 |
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
| Parallel tasks ([P]) | 37 |
| User stories covered | 6/6 |
| System tests | 6 (one per US) |
| Functional requirements traced | 20/20 |

## Notes

- [P] tasks = different files, no dependencies — can run in parallel
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable
- Verify tests fail before implementing
- Observability (logging, metrics, traces) is included in each user story's service/handler implementation
- Each story has at least one Testcontainers-based system test
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
