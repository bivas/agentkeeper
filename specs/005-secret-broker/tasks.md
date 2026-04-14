# Tasks: Secret Broker API

**Input**: Design documents from `/specs/005-secret-broker/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/http-api.md, contracts/mcp-tool.md, quickstart.md

**Tests**: Tests are REQUIRED. Every user story MUST include unit or contract tests written
first and at least one Testcontainers-based system test.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Service binary**: `cmd/secret-broker/` (main.go, config.go, otel.go)
- **Domain layer**: `internal/broker/domain/` (types, interfaces, errors)
- **Service layer**: `internal/broker/service/` (broker orchestration, audit emitter adapter)
- **Infrastructure clients**: `internal/broker/client/session/`, `internal/broker/client/admin/`
- **HTTP transport**: `internal/broker/transport/http/` (handler, health, middleware, routes, response)
- **MCP transport**: `internal/broker/transport/mcp/` (server)
- **System tests**: `tests/system/` (broker_helpers_test.go, us*_broker_*_test.go)
- **Deployment**: `deploy/kustomize/secret-broker/base/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project structure, go.mod update, directory scaffolding

- [X] T001 Create `cmd/secret-broker/`, `internal/broker/domain/`, `internal/broker/service/`, `internal/broker/client/session/`, `internal/broker/client/admin/`, `internal/broker/transport/http/`, `internal/broker/transport/mcp/` directory structure per implementation plan
- [X] T002 Add `github.com/mark3labs/mcp-go` dependency to `go.mod` per research decision R-1

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Domain types, service interfaces, sentinel errors, HTTP clients for session-manager and client-admin, audit emitter adapter — all shared infrastructure that MUST be complete before ANY user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Domain Types and Interfaces

- [X] T003 [P] Define `AccessRequest` struct (SessionToken, SecretPath, CorrelationID) with `Validate()` method (reject empty token, empty path) in `internal/broker/domain/request.go`
- [X] T004 [P] Define `AccessResponse` struct (Value []byte, CorrelationID, AccessedAt time.Time) in `internal/broker/domain/request.go`
- [X] T005 [P] Define `ErrorCategory` constants (`authentication_failed`, `authorization_denied`, `secret_not_found`, `internal_error`, `dependency_unavailable`, `size_exceeded`) and `BrokerError` struct (Category, Message, Cause) with `Error()` method and category-to-HTTP-status mapping in `internal/broker/domain/errors.go`
- [X] T006 [P] Define sentinel errors `ErrSessionManagerUnavailable` and `ErrClientAdminUnavailable` in `internal/broker/domain/errors.go`
- [X] T007 [P] Define `SessionInfo` struct (Valid bool, ClientID, Reason) and `SessionValidator` interface with `Validate(ctx, token) (*SessionInfo, error)` in `internal/broker/domain/session.go`
- [X] T008 [P] Define `AuthorizationResult` struct (Allowed bool, Reason) and `AuthorizationChecker` interface with `CheckAuthorization(ctx, clientID, path) (*AuthorizationResult, error)` in `internal/broker/domain/authorization.go`
- [X] T009 [P] Define `BrokerAuditEvent` struct (EventType, CorrelationID, ClientID, SecretPath, ProviderType, Result, Reason, Metadata) and `AuditEmitter` interface with `Emit(ctx, BrokerAuditEvent)` in `internal/broker/domain/audit.go`
- [X] T010 [P] Define `HealthReport` struct (Healthy bool, SessionManager/ClientAdmin/Provider/Audit HealthDetail) and `HealthDetail` struct (Healthy bool, Reason) in `internal/broker/domain/health.go`
- [X] T011 [P] Define `BrokerService` interface with `Access(ctx, AccessRequest) (*AccessResponse, error)` and `Health(ctx) HealthReport` in `internal/broker/domain/service.go`

### Domain Unit Tests

- [X] T012 Write failing unit tests for `BrokerError` construction, `Error()` string, and `CategoryToHTTPStatus()` mapping (authentication→401, authorization→403, not_found→404, internal→500, dependency→503, size_exceeded→413) in `internal/broker/domain/errors_test.go`
- [X] T013 [P] Write failing unit tests for `AccessRequest.Validate()` (empty token→error, empty path→error, valid request→nil) in `internal/broker/domain/request_test.go`
- [X] T014 Make domain unit tests pass — implement `CategoryToHTTPStatus()` and `AccessRequest.Validate()` in `internal/broker/domain/errors.go` and `internal/broker/domain/request.go`

### Session Validator HTTP Client

- [X] T015 Write failing unit tests for `SessionValidator` HTTP client using `httptest` — valid session → `SessionInfo{Valid: true, ClientID: "..."}`, invalid session → `SessionInfo{Valid: false, Reason: "..."}`, expired session → `SessionInfo{Valid: false, Reason: "session expired"}`, session-manager 5xx → `ErrSessionManagerUnavailable`, connection refused → `ErrSessionManagerUnavailable`, timeout → `ErrSessionManagerUnavailable`, malformed JSON → `ErrSessionManagerUnavailable`, OTel span created, duration histogram recorded — in `internal/broker/client/session/client_test.go`
- [X] T016 Implement `SessionValidator` HTTP client — constructor `NewClient(baseURL, timeout, logger, tracer, meter)`, `Validate()` method: POST to `/v1/sessions/validate` with `{"token": "..."}`, parse 200 response, map all non-success responses to `ErrSessionManagerUnavailable`, create OTel span `broker.session.validate`, record histogram — in `internal/broker/client/session/client.go`

### Authorization Checker HTTP Client

- [X] T017 Write failing unit tests for `AuthorizationChecker` HTTP client using `httptest` — authorized → `AuthorizationResult{Allowed: true}`, denied (no rule) → `AuthorizationResult{Allowed: false, Reason: "..."}`, denied (inactive client) → `AuthorizationResult{Allowed: false, Reason: "..."}`, client-admin 5xx → `ErrClientAdminUnavailable`, connection refused → `ErrClientAdminUnavailable`, timeout → `ErrClientAdminUnavailable`, malformed JSON → `ErrClientAdminUnavailable`, OTel span and metrics recorded — in `internal/broker/client/admin/client_test.go`
- [X] T018 Implement `AuthorizationChecker` HTTP client — constructor `NewClient(baseURL, timeout, logger, tracer, meter)`, `CheckAuthorization()` method: POST to `/v1/authorize` with `{"clientId": "...", "path": "..."}`, parse 200 response, map all non-success to `ErrClientAdminUnavailable`, OTel span `broker.authz.check`, histogram — in `internal/broker/client/admin/client.go`

### Audit Emitter Adapter

- [X] T019 Write failing unit tests for `AuditEmitter` adapter — successful emit → `audit.Write()` called with correct event fields, failed emit → warn logged + `broker_audit_emit_total{status=failure}` metric incremented + no panic, event type mapping (broker event types → `audit.Event` action field), correlation ID → event metadata, transport type (http/mcp) → event metadata — in `internal/broker/service/audit_emitter_test.go`
- [X] T020 Implement `AuditEmitter` adapter wrapping `pkg/audit.Auditor` — constructor `NewAuditEmitter(auditor, logger, meter)`, `Emit()` method: construct `audit.Event`, call `auditor.Write()`, log + count failures, never panic or return error — in `internal/broker/service/audit_emitter.go`

**Checkpoint**: Foundation ready — domain types, interfaces, sentinel errors, HTTP clients (session-manager + client-admin), and audit emitter adapter are implemented and tested. User story implementation can now begin.

---

## Phase 3: User Story 1 — Retrieve a Secret via HTTP (Priority: P1) 🎯 MVP

**Goal**: A client with a valid session and authorization retrieves a secret through the broker's HTTP endpoint in a single request. The broker validates session, checks authorization, retrieves from provider, emits audit, and returns the value.

**Independent Test**: Start the broker with session-manager, client-admin, and file-based provider via Testcontainers. Create a client session, configure authorization, store a secret, request it via HTTP. Verify correct value returned, no backend details exposed, audit event emitted.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T021 [P] [US1] Write failing unit tests for `BrokerService.Access()` — happy path (valid session → authorized → provider returns value → audit emitted → response with correct value and correlation ID), missing token (empty session token → authentication BrokerError + `secret.access.unauthenticated` audit), invalid session (validator returns invalid → authentication BrokerError + audit), session-manager unavailable (validator returns `ErrSessionManagerUnavailable` → dependency_unavailable BrokerError + audit), authorization denied (checker returns denied → authorization BrokerError + `secret.access.denied` audit + provider NOT called), client-admin unavailable (checker returns `ErrClientAdminUnavailable` → dependency_unavailable BrokerError + audit), secret not found (provider returns `secret.ErrNotFound` → not_found BrokerError + `secret.access.error` audit), provider decryption error (→ internal BrokerError + audit), size exceeded (provider returns >1 MiB → size_exceeded BrokerError + audit), audit failure (emit fails → response still returned correctly), pipeline ordering verification (session checked before authorize, authorize before provider), correlation ID propagated to all audit events, OTel span `broker.access` and duration histogram — in `internal/broker/service/broker_test.go`
- [X] T022 [P] [US1] Write failing unit tests for HTTP access handler with mock `BrokerService` — valid request → 200 JSON (base64 value, correlationId, accessedAt), missing Authorization header → 401, malformed Authorization (not "Bearer ...") → 401, missing request body → 400, empty path in body → 400 with validation details, service returns authentication error → 401 JSON, service returns authorization error → 403 JSON, service returns not-found → 404 JSON, service returns size-exceeded → 413 JSON, service returns internal error → 500 JSON, service returns dependency error → 503 JSON, correlation ID in response header `X-Correlation-Id` and body — in `internal/broker/transport/http/handler_test.go`
- [X] T023 [P] [US1] Write failing unit tests for HTTP middleware — correlation ID generated when no `X-Request-Id` header, client-provided `X-Request-Id` propagated, correlation ID added to response `X-Correlation-Id` header, request logging (method, path, status, duration), panic recovery returns 500 — in `internal/broker/transport/http/middleware_test.go`
- [X] T024 [P] [US1] Create shared broker system test helpers — Testcontainers setup for session-manager (PostgreSQL), client-admin (PostgreSQL), file-based provider directory, audit output directory, broker binary build and startup, HTTP client helpers, session creation helper, authorization rule configuration helper, secret file writing helper, audit event reading helper — in `tests/system/broker_helpers_test.go`
- [X] T025 [P] [US1] Write failing US-1 system test: start full stack (broker + session-manager + client-admin + file-based provider via Testcontainers) → create client → provision credentials → create session → configure path rules permitting `payments/db-password` → store secret → send HTTP POST to `/v1/secrets/access` with session token and path → verify correct secret value returned → verify response contains no backend storage details → verify `secret.access` audit event emitted with correct client ID, path, and correlation ID → test secret >1 MiB returns 413 size_exceeded error — in `tests/system/us1_broker_http_test.go`

### Implementation for User Story 1

- [X] T026 [US1] Implement `BrokerService` — constructor `NewBrokerService(validator, checker, provider, emitter, logger, tracer, meter)`, `Access()` method: validate request → validate session (fail-closed on error) → check authorization (fail-closed on error) → get secret from provider → check size ≤1 MiB → emit audit event → return `AccessResponse` with base64 value and correlation ID; error mapping: `ErrSessionManagerUnavailable` → dependency_unavailable, `ErrClientAdminUnavailable` → dependency_unavailable, `secret.ErrNotFound` → not_found, provider errors → internal_error — in `internal/broker/service/broker.go`
- [X] T027 [US1] Implement HTTP access handler `SecretAccess(w, r)` — extract bearer token from `Authorization` header, decode JSON body `{"path": "..."}`, build `AccessRequest` with correlation ID from context, call `BrokerService.Access()`, on success write 200 JSON `{"value": base64, "correlationId": "...", "accessedAt": "..."}`, on `BrokerError` write appropriate HTTP status with `{"error": "...", "message": "...", "correlationId": "..."}` — in `internal/broker/transport/http/handler.go`
- [X] T028 [US1] Implement HTTP middleware — `CorrelationID` middleware (generate UUID if no `X-Request-Id`, propagate to context and response header), `RequestLogger` middleware (zap structured log with method, path, status, duration), `PanicRecovery` middleware (recover panics, log, return 500) — in `internal/broker/transport/http/middleware.go`
- [X] T029 [US1] Implement response helpers — `writeJSON(w, status, data)`, `writeError(w, code, message, correlationID)`, `writeBrokerError(w, err, correlationID)` mapping `BrokerError.Category` to HTTP status — in `internal/broker/transport/http/response.go`
- [X] T030 [US1] Implement HTTP router — `NewRouter(brokerService, logger)` returning `chi.Router` with `POST /v1/secrets/access` → `SecretAccess` handler, middleware stack (CorrelationID, RequestLogger, PanicRecovery) — in `internal/broker/transport/http/routes.go`
- [X] T031 [US1] Implement Viper-based config loading — `AppConfig` struct with session_manager (base_url, timeout), client_admin (base_url, timeout), provider (type, base_dir, encryption_key_file), audit (output_dir, max_file_size, rotate_day_boundary, fsync_per_event, drain_timeout), server (address, read/write/idle/shutdown timeouts), log (level, encoding), otel (enabled, service_name, exporters) sections; `loadConfig(path)` with `AGENTKEEPER_` env prefix; defaults: session-manager `http://localhost:8083`, client-admin `http://localhost:8081`, server `:8082` — in `cmd/secret-broker/config.go`
- [X] T032 [US1] Implement OTel provider setup — `setupOTel(cfg)` returning meter/tracer providers, following same pattern as session-manager's `cmd/session-manager/otel.go` — in `cmd/secret-broker/otel.go`
- [X] T033 [US1] Implement `main.go` entry point (HTTP mode) — parse `--config` and `--mode` flags, load config → setup zap logger → setup OTel → create `pkg/audit.Auditor` → create `pkg/secret.FileProvider` → create session HTTP client → create admin HTTP client → create `AuditEmitter` adapter → create `BrokerService` → create HTTP router → start HTTP server → signal handling (SIGINT/SIGTERM) → graceful shutdown — in `cmd/secret-broker/main.go`

**Checkpoint**: US-1 complete — a client with valid session and authorization can retrieve a secret via HTTP. System test passes end-to-end with Testcontainers. All audit events emitted. MVP access flow operational.

---

## Phase 4: User Story 2 — Session Validation Before Any Operation (Priority: P1)

**Goal**: Verify that every request is validated against an active session before any authorization or provider access occurs. Invalid, expired, revoked tokens are rejected immediately. Session-manager unavailability results in fail-closed denial.

**Independent Test**: Send requests with valid, expired, revoked, and forged session tokens. Verify only valid sessions proceed. Verify session-manager unavailability results in denial.

### Tests for User Story 2 ⚠️

- [X] T034 [P] [US2] Write failing US-2 system test: full-stack setup → create valid session → request secret with valid token → verify success → expire session → request with expired token → verify immediate 401 rejection → revoke session → request with revoked token → verify 401 → request with non-existent token → verify 401 → stop session-manager container → request → verify denial (fail-closed) → verify `secret.access.unauthenticated` audit events for all rejected requests — in `tests/system/us2_broker_session_test.go`

**Checkpoint**: US-2 complete — session validation gate verified end-to-end. Fail-closed behavior on session-manager unavailability confirmed.

---

## Phase 5: User Story 3 — Authorization Enforcement Before Provider Access (Priority: P1)

**Goal**: Verify that the broker always checks authorization before attempting provider retrieval. Unauthorized requests never trigger provider I/O. Client-admin unavailability results in fail-closed denial. No authorization caching in the broker.

**Independent Test**: Configure authorization rules, send requests for authorized and unauthorized paths. Verify denied requests produce no provider activity. Verify client-admin unavailability results in denial.

### Tests for User Story 3 ⚠️

- [X] T035 [P] [US3] Write failing US-3 system test: full-stack setup → configure rules allowing `payments/db-password` but not `admin/master-key` → request `payments/db-password` → verify 200 success → request `admin/master-key` → verify 403 denial → verify no `secret.access` audit event for denied request (only `secret.access.denied`) confirming no provider I/O → stop client-admin container → request → verify denial (fail-closed) → revoke authorization rule → request previously authorized path → verify 403 (no broker-side caching) → verify `secret.access.denied` audit events — in `tests/system/us3_broker_authz_test.go`

**Checkpoint**: US-3 complete — authorization enforcement verified end-to-end. Default-deny, fail-closed, and no-cache behaviors confirmed.

---

## Phase 6: User Story 4 — Comprehensive Audit Trail (Priority: P1)

**Goal**: Verify that every step of the access flow produces the correct audit event with correlation IDs. Audit emission is best-effort and never blocks client responses.

**Independent Test**: Perform successful and failed access attempts and verify correct audit events for each outcome. Simulate audit failure and verify client response is unaffected.

### Tests for User Story 4 ⚠️

- [X] T036 [P] [US4] Write failing US-4 system test: full-stack setup → successful secret retrieval → verify `secret.access` audit event with client ID, path, provider type, correlation ID, timestamp → unauthorized request → verify `secret.access.denied` event with denial reason → invalid session request → verify `secret.access.unauthenticated` event → trigger provider error (remove secret file) → verify `secret.access.error` event without secret value or backend paths in event → verify all events include correlation IDs linking session, client, and request trace — in `tests/system/us4_broker_audit_test.go`

**Checkpoint**: US-4 complete — all 4 audit event types verified with correlation IDs. Best-effort audit emission confirmed.

---

## Phase 7: User Story 5 — Retrieve a Secret via MCP Tool (Priority: P2)

**Goal**: An AI agent calls the `agentkeeper_secret_get` MCP tool to retrieve a secret. The MCP tool delegates to the same core `BrokerService` as HTTP — identical session validation, authorization, and audit behavior. MCP protocol errors are distinct from broker errors.

**Independent Test**: Call the MCP tool with valid/invalid parameters. Verify same authorization and audit behavior as HTTP. Verify MCP protocol errors reported separately.

### Tests for User Story 5 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T037 [P] [US5] Write failing unit tests for MCP tool handler with mock `BrokerService` — valid tool call → successful result with JSON text content containing base64 value/correlationId/accessedAt, missing session_token → MCP error (invalid params, JSON-RPC -32602), missing path → MCP error (invalid params), service returns auth error → tool result with `isError: true` and authentication_failed error, service returns authz error → tool result with `isError: true` and authorization_denied, service returns not-found → tool result with `isError: true`, audit events identical to HTTP path — in `internal/broker/transport/mcp/server_test.go`
- [X] T038 [P] [US5] Write failing US-5 system test: start broker in MCP mode with all dependencies → execute same scenario matrix as US-1/US-2/US-3 through MCP tool (valid params → correct secret value, invalid session → auth error, unauthorized path → authz error) → compare audit events against HTTP equivalents for transport parity (SC-006) → send malformed tool call (missing params) → verify distinct MCP protocol error (JSON-RPC -32602, not a broker error) — in `tests/system/us5_broker_mcp_test.go`

### Implementation for User Story 5

- [X] T039 [US5] Implement MCP stdio server — `NewMCPServer(brokerService, logger)` returning configured mcp-go server with server info (name `"agentkeeper-secret-broker"`), register `agentkeeper_secret_get` tool with input schema (session_token string required, path string required), tool handler: extract params → generate correlation ID → build `AccessRequest` → call `BrokerService.Access()` → on success format JSON text result → on BrokerError format error text result with `isError: true` → on missing params return MCP protocol error — in `internal/broker/transport/mcp/server.go`
- [X] T040 [US5] Update `cmd/secret-broker/main.go` to add MCP mode — when `--mode=mcp`: create MCP server → start stdio loop → signal handling; keep HTTP mode as default — in `cmd/secret-broker/main.go`

**Checkpoint**: US-5 complete — MCP tool retrieval works with identical authorization, audit, and error behavior as HTTP. Transport parity verified (SC-006).

---

## Phase 8: User Story 6 — Provider Selection and Retrieval (Priority: P2)

**Goal**: Verify that the broker correctly selects the configured provider, retrieves secrets, and maps provider errors to generic broker-level error codes without exposing backend details.

**Independent Test**: Configure broker with file-based provider, request secrets, verify correct retrieval. Trigger provider errors and verify error responses contain only broker-level codes.

### Tests for User Story 6 ⚠️

- [X] T041 [P] [US6] Write failing US-6 system test: full-stack HTTP setup → store secrets at known paths → request each via broker → verify correct values → remove a secret file → request → verify `secret_not_found` error without file path details → corrupt a secret file → request → verify `internal_error` without backend details → verify all error messages contain only fixed broker-level messages (no filesystem paths, no decryption details, no provider type) — in `tests/system/us6_broker_provider_test.go`

**Checkpoint**: US-6 complete — provider error mapping verified. Client-facing errors contain only fixed broker-level messages.

---

## Phase 9: User Story 7 — Health and Readiness Monitoring (Priority: P3)

**Goal**: The broker exposes a health endpoint that verifies all critical dependencies: session-manager reachability, client-admin reachability, provider health, and audit subsystem availability.

**Independent Test**: Start broker with all dependencies healthy, verify healthy. Stop each dependency individually and verify unhealthy with structured reason.

### Tests for User Story 7 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T042 [P] [US7] Write failing unit tests for `BrokerService.Health()` with mock interfaces — all healthy → overall healthy, session-manager unhealthy → overall unhealthy with reason, client-admin unhealthy → overall unhealthy, provider unhealthy → overall unhealthy, audit unhealthy → overall unhealthy, concurrent health checks complete within timeout — in `internal/broker/service/broker_test.go`
- [X] T043 [P] [US7] Write failing unit tests for health HTTP handler with mock `BrokerService` — all healthy → 200 JSON with per-dependency status, any unhealthy → 503 JSON with per-dependency status identifying failing dependency — in `internal/broker/transport/http/health_test.go`
- [X] T044 [P] [US7] Write failing US-7 system test: full-stack setup → verify `/healthz` returns 200 healthy → stop session-manager container → verify `/healthz` returns 503 unhealthy identifying session-manager → restart session-manager → verify recovery to healthy → stop client-admin → verify unhealthy identifying client-admin → restart client-admin → verify recovery → make provider base dir inaccessible → verify unhealthy identifying provider → restore → verify recovery — in `tests/system/us7_broker_health_test.go`

### Implementation for User Story 7

- [X] T045 [US7] Implement `BrokerService.Health()` — concurrent checks to session-manager `/healthz`, client-admin `/healthz`, `provider.Health()`, audit health; 2s timeout per check; aggregate into `HealthReport`; record `broker_health_check_total` metric — in `internal/broker/service/broker.go`
- [X] T046 [US7] Implement health HTTP handler `HealthCheck(w, r)` — call `BrokerService.Health()`, write 200 JSON if healthy or 503 JSON if unhealthy with per-dependency status — in `internal/broker/transport/http/health.go`
- [X] T047 [US7] Update HTTP router to add `GET /healthz` and `GET /readyz` → `HealthCheck` handler — in `internal/broker/transport/http/routes.go`

**Checkpoint**: US-7 complete — health endpoint verifies all dependencies. Unhealthy dependencies correctly reported. Kubernetes probes configured.

---

## Phase 10: User Story 8 — Deployment Manifests (Priority: P3)

**Goal**: Kustomize manifests for deploying secret-broker following established Agentkeeper pattern with security hardening.

**Independent Test**: Render manifests and verify expected Kubernetes resources with correct security settings.

### Tests for User Story 8 ⚠️

- [X] T048 [P] [US8] Write failing US-8 system test: render Kustomize manifests → verify Deployment, Service, ConfigMap, NetworkPolicy resources created → verify Deployment specifies non-root user (65534), read-only root filesystem, all capabilities dropped, health probes on `/healthz` → verify ConfigMap contains all required config keys (session-manager URL, client-admin URL, provider config) → verify NetworkPolicy restricts ingress to port 8082 and egress to session-manager (8083) and client-admin (8081) ports + DNS — in `tests/system/us8_broker_deploy_test.go`

### Implementation for User Story 8

- [X] T049 [P] [US8] Create `deploy/kustomize/secret-broker/base/kustomization.yaml` referencing deployment, service, configmap, networkpolicy resources
- [X] T050 [P] [US8] Create `deploy/kustomize/secret-broker/base/deployment.yaml` — non-root user (65534), read-only root filesystem, all Linux capabilities dropped, liveness/readiness probes on `/healthz`, volume mounts for config, audit dir, secrets dir (PVC), encryption key (Secret), container port 8082
- [X] T051 [P] [US8] Create `deploy/kustomize/secret-broker/base/service.yaml` — ClusterIP service exposing port 8082
- [X] T052 [P] [US8] Create `deploy/kustomize/secret-broker/base/configmap.yaml` — all configuration keys (session_manager.base_url, client_admin.base_url, provider.type, provider.base_dir, provider.encryption_key_file, audit.output_dir, server.address, log.level, otel settings)
- [X] T053 [P] [US8] Create `deploy/kustomize/secret-broker/base/networkpolicy.yaml` — ingress allow TCP on port 8082 only, egress allow TCP to session-manager (8083) and client-admin (8081) + DNS
- [X] T054 [US8] Update `Dockerfile` — add `secret-broker` build stage and runtime stage with `EXPOSE 8082`
- [X] T055 [US8] Update `Makefile` — add `BROKER_BINARY`, `BROKER_CMD` variables, `build-broker` and `docker-build-broker` targets, update aggregate `build` and `docker-build` targets to include broker

**Checkpoint**: US-8 complete — deployment manifests render valid Kubernetes resources with security hardening. Dockerfile and Makefile updated.

---

## Phase 11: Polish & Cross-Cutting Concerns

**Purpose**: Quality validation, requirement cross-reference, developer workflow verification

- [X] T056 [P] Verify `make fmt` passes with no formatting changes
- [X] T057 [P] Verify `make lint` passes with no warnings for `internal/broker/...` and `cmd/secret-broker/...`
- [X] T058 Verify `make test-unit` passes including all broker unit tests
- [X] T059 Verify `make test-system` passes including all `tests/system/us*_broker_*` system tests
- [X] T060 [P] Verify `make vulncheck` passes
- [X] T061 Cross-reference implementation against all 18 functional requirements (FR-001 through FR-018 from spec.md) — verify each has corresponding code and test coverage
- [X] T062 Cross-reference implementation against all 8 success criteria (SC-001 through SC-008 from spec.md) — verify each is satisfied
- [X] T063 Run quickstart.md validation — ensure all code examples in `specs/005-secret-broker/quickstart.md` are accurate and representative

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion — BLOCKS all user stories
- **US-1 (Phase 3)**: Depends on Foundational (Phase 2) — first user story (MVP)
- **US-2 (Phase 4)**: Depends on US-1 (Phase 3) — needs broker service + HTTP stack for end-to-end test
- **US-3 (Phase 5)**: Depends on US-1 (Phase 3) — needs broker service + HTTP stack for end-to-end test
- **US-4 (Phase 6)**: Depends on US-1 (Phase 3) — needs full pipeline for audit verification
- **US-5 (Phase 7)**: Depends on US-1 (Phase 3) — needs `BrokerService` for MCP handler; can parallel with US-2/US-3/US-4
- **US-6 (Phase 8)**: Depends on US-1 (Phase 3) — needs broker service for provider error mapping tests
- **US-7 (Phase 9)**: Depends on US-1 (Phase 3) — adds health logic to broker service and HTTP transport
- **US-8 (Phase 10)**: Depends on US-7 (Phase 9) — deployment manifests reference health probes; also depends on Makefile/Dockerfile targets
- **Polish (Phase 11)**: Depends on all user stories being complete
- **Remediation (Phase 12)**: Depends on Phase 11 (all original phases complete). Addresses code review findings from AGE-223.
- **Remediation Round 2 (Phase 13)**: Depends on Phase 12. Addresses code review round 2 finding from AGE-226.

### User Story Dependencies

- **US-1 (P1)**: Foundation only — first story to implement (MVP access flow)
- **US-2 (P1)**: Foundation + US-1 — session validation system test
- **US-3 (P1)**: Foundation + US-1 — authorization enforcement system test
- **US-4 (P1)**: Foundation + US-1 — audit trail system test
- **US-5 (P2)**: Foundation + US-1 — MCP transport addition
- **US-6 (P2)**: Foundation + US-1 — provider error mapping system test
- **US-7 (P3)**: Foundation + US-1 — health endpoint addition
- **US-8 (P3)**: Foundation + US-7 — deployment manifests + build targets

### Recommended Execution Order

Sequential (single developer): Phase 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 → 11 → 12 → 13

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Unit tests before system tests
- Story complete before moving to next priority

### Parallel Opportunities

- **Phase 2**: T003–T011 (all domain types) can run in parallel — different files
- **Phase 2**: T012–T013 (domain tests) can run in parallel
- **Phase 2**: T015, T017, T019 (client/emitter tests) can run in parallel — different directories
- **Phase 3**: T021–T025 (all US-1 tests) can run in parallel — different files
- **Phase 3**: T027–T030 (handler, middleware, response, routes) can run in parallel — different files
- **Cross-phase**: US-5 (Phase 7) can start in parallel with US-2/US-3/US-4 after US-1 completes
- **Cross-phase**: US-6 (Phase 8) can start in parallel with US-2/US-3/US-4 after US-1 completes
- **Phase 10**: T048–T053 (manifests) can run in parallel — different files
- **Phase 11**: T056, T057, T060 (checks) can run in parallel — independent verifications

---

## Parallel Example: Foundational Phase

```bash
# Launch all domain type definitions together:
Task T003: "Define AccessRequest struct in internal/broker/domain/request.go"
Task T005: "Define BrokerError and ErrorCategory in internal/broker/domain/errors.go"
Task T007: "Define SessionInfo and SessionValidator in internal/broker/domain/session.go"
Task T008: "Define AuthorizationResult and AuthorizationChecker in internal/broker/domain/authorization.go"
Task T009: "Define BrokerAuditEvent and AuditEmitter in internal/broker/domain/audit.go"
Task T010: "Define HealthReport and HealthDetail in internal/broker/domain/health.go"
Task T011: "Define BrokerService interface in internal/broker/domain/service.go"

# After domain types, launch client tests together:
Task T015: "Write failing session client tests in internal/broker/client/session/client_test.go"
Task T017: "Write failing admin client tests in internal/broker/client/admin/client_test.go"
Task T019: "Write failing audit emitter tests in internal/broker/service/audit_emitter_test.go"
```

## Parallel Example: User Story 1

```bash
# Launch all US-1 tests in parallel:
Task T021: "Write failing BrokerService.Access() unit tests in internal/broker/service/broker_test.go"
Task T022: "Write failing HTTP handler unit tests in internal/broker/transport/http/handler_test.go"
Task T023: "Write failing middleware unit tests in internal/broker/transport/http/middleware_test.go"
Task T024: "Create system test helpers in tests/system/broker_helpers_test.go"
Task T025: "Write failing US-1 system test in tests/system/us1_broker_http_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (project structure, mcp-go dependency)
2. Complete Phase 2: Foundational (domain, clients, audit emitter)
3. Complete Phase 3: User Story 1 (broker service, HTTP transport, wiring, system test)
4. **STOP and VALIDATE**: `make test-unit && make test-system`
5. Deploy/demo if ready — minimum viable secret access flow

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US-1 → Test independently → MVP! (HTTP access flow works)
3. Add US-2 + US-3 + US-4 → Verify session/authz/audit gates → Core P1 stories validated
4. Add US-5 → MCP transport works → Dual-transport operational
5. Add US-6 → Provider error mapping verified → Error safety confirmed
6. Add US-7 → Health monitoring works → Production-ready
7. Add US-8 → Deployment manifests ready → Fully deployable
8. Each story adds value without breaking previous stories

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: US-1 (HTTP access flow — MVP)
3. After US-1 completes:
   - Developer A: US-2 + US-3 + US-4 (P1 system tests)
   - Developer B: US-5 (MCP transport — independent of P1 system tests)
   - Developer C: US-6 (provider error mapping — independent)
4. After US-5 and all P1 stories complete:
   - Developer A: US-7 (health endpoint)
   - Developer B: US-8 (deployment + build targets)
5. Polish phase runs after all stories complete

---

## Phase 12: Remediation — Code Review Findings (AGE-223)

**Purpose**: Address 1 Critical + 6 Medium findings from Code Review before PR submission.
**Trigger**: Code Review issue [AGE-223](/AGE/issues/AGE-223). All findings at Medium or above block PR.
**Depends on**: Phase 11 (all original phases complete)

### C1 (Critical): Refactor CLI from `flag` to `cobra`

- [X] T064 [C1] Refactor `cmd/secret-broker/main.go` from stdlib `flag` to `cobra.Command` — replace `flag.String("config", ...)` / `flag.String("mode", ...)` / `flag.Parse()` with a `newRootCmd() *cobra.Command` pattern matching `cmd/session-manager/main.go`; add `--config` and `--mode` as cobra flags; `main()` calls `newRootCmd().Execute()`; remove `"flag"` import, add `"github.com/spf13/cobra"` import; keep `run(configPath, mode)` function unchanged
- [X] T065 [C1] Verify cobra migration — `go build ./cmd/secret-broker` succeeds, `secret-broker --help` shows cobra-style help with both `--config` and `--mode` flags, existing system tests pass without modification

### M6: Handle OTel metric registration errors (FR-013)

- [X] T066 [P] [M6] Fix silent OTel registration errors in `internal/broker/service/broker.go` `NewBrokerService()` — when `meter.Float64Histogram()` or `meter.Int64Counter()` returns an error, log a warning via the provided `logger` with the metric name and error; metric field remains nil for graceful degradation
- [X] T067 [P] [M6] Fix silent OTel registration error in `internal/broker/service/audit_emitter.go` `NewAuditEmitter()` — when `meter.Int64Counter()` returns an error, log a warning via the provided `logger`; `emitCount` remains nil for graceful degradation
- [X] T068 [M6] Update unit tests for `NewBrokerService()` and `NewAuditEmitter()` — add test cases using a zap observer to verify that when the meter returns registration errors, warnings are logged with the metric name and error detail

### M2: Return JSON-RPC -32602 for malformed MCP tool calls

- [X] T069 [M2] Fix `internal/broker/transport/mcp/server.go` — when `args` is nil, `session_token` is missing, or `path` is missing, return `nil, &mcp.McpError{Code: -32602, Message: "Invalid params: ..."}` instead of `mcp.NewToolResultError(...)` so the MCP protocol layer returns a JSON-RPC error, not a tool result
- [X] T070 [M2] Update unit tests in `internal/broker/transport/mcp/server_test.go` — verify that missing/nil args produce a non-nil error (JSON-RPC -32602) with nil result, not a tool result with `isError: true`

### M4: Add peer-scoped ingress to NetworkPolicy

- [X] T071 [P] [M4] Fix `deploy/kustomize/secret-broker/base/networkpolicy.yaml` — add a `from` block with `podSelector` (e.g., `matchLabels: {role: broker-client}`) to the ingress rule so that ingress on port 8082 is scoped to known callers rather than any pod in the namespace
- [X] T072 [P] [M4] Update US-8 system test `tests/system/us8_broker_deploy_test.go` — add assertion that the rendered NetworkPolicy ingress rule contains a `from` selector with a `podSelector`

### M5: Assert audit event in US-1 system test

- [X] T073 [M5] Extend `tests/system/us1_broker_http_test.go` — after the successful HTTP access request, read the audit output directory using the audit event reading helper from `broker_helpers_test.go` and assert a `secret.access` audit event exists with the correct client ID, secret path, and correlation ID

### M1: Extend US-5 system test for error-path parity (SC-006)

- [X] T074 [M1] Extend `tests/system/us5_broker_mcp_test.go` with error-path parity tests — add MCP tool calls for: invalid session (expect `authentication_failed` isError), unauthorized path (expect `authorization_denied` isError), non-existent secret (expect `secret_not_found` isError), secret >1 MiB (expect `size_exceeded` isError), dependency unavailable with session-manager stopped (expect `dependency_unavailable` isError); compare each MCP error category and message against the HTTP transport response for the same scenario

### M3: Add audit-unhealthy system test for US-7

- [X] T075 [M3] Extend `tests/system/us7_broker_health_test.go` — add a test case that makes the audit output directory inaccessible (e.g., `os.Chmod(dir, 0o000)`), polls `/healthz`, and verifies unhealthy response identifying the audit subsystem; restore the directory and verify recovery to healthy

### Remediation Checkpoint

- [X] T076 Verify `make fmt` passes with no formatting changes after all remediation
- [X] T077 Verify `make lint` passes with no warnings after all remediation
- [X] T078 Verify `make test-unit` passes including updated/new unit tests
- [X] T079 Verify `make test-system` passes including extended system tests
- [X] T080 Cross-reference all 7 findings (C1 + M1–M6) against implementation — confirm each has corresponding fix and test coverage

---

## Phase 13: Remediation — Code Review Round 2 Finding (AGE-226)

**Purpose**: Address 1 Medium finding from Code Review Round 2 before PR submission.
**Trigger**: Code Review Round 2 issue [AGE-226](/AGE/issues/AGE-226). Finding at Medium blocks PR.
**Depends on**: Phase 12 (all prior remediation complete)

### M1 (Medium): Fix `Health()` permission detection in `pkg/secret/file_provider.go`

- [ ] T081 [M1] Fix `pkg/secret/file_provider.go` `health()` method — replace `os.Stat(p.baseDir)` with `os.Open(p.baseDir)` + `dir.Close()` so that permission-based inaccessibility (e.g., `os.Chmod(dir, 0o000)`) is correctly detected; `os.Open` requires read+execute on the directory, unlike `os.Stat` which only requires execute on the parent
- [ ] T082 [M1] Add unit test in `pkg/secret/file_provider_test.go` — verify `Health()` returns unhealthy when base directory has `0o000` permissions and recovers when permissions are restored to `0o755`
- [ ] T083 [M1] Verify US-7 system tests pass — confirm `TestUS7_HealthEndpoint_ProviderBaseDirInaccessible` and `TestUS7_HealthEndpoint_RecoveryAfterRestart` in `tests/system/us7_broker_health_test.go` now pass

### Remediation Round 2 Checkpoint

- [ ] T084 Verify `make fmt` passes with no formatting changes after remediation
- [ ] T085 Verify `make lint` passes with no warnings after remediation
- [ ] T086 Verify `make test-unit` passes including new unit test
- [ ] T087 Verify `make test-system` passes including previously-failing US-7 tests

---

## Summary

| Metric | Count |
|--------|-------|
| Total tasks | 87 |
| Phase 1 (Setup) | 2 |
| Phase 2 (Foundational) | 18 |
| Phase 3 (US-1 MVP) | 13 |
| Phase 4 (US-2) | 1 |
| Phase 5 (US-3) | 1 |
| Phase 6 (US-4) | 1 |
| Phase 7 (US-5) | 4 |
| Phase 8 (US-6) | 1 |
| Phase 9 (US-7) | 6 |
| Phase 10 (US-8) | 8 |
| Phase 11 (Polish) | 8 |
| Phase 12 (Remediation) | 17 |
| Phase 13 (Remediation Round 2) | 7 |
| Parallel tasks ([P]) | 37 |
| User stories covered | 8/8 |
| System tests | 8 (one per user story) |
| Functional requirements traced | 18/18 (FR-001–FR-018) |
| Success criteria traced | 8/8 (SC-001–SC-008) |
| Code review findings addressed | 7/7 (C1 + M1–M6) + 1/1 (Round 2 M1) |

## Notes

- [P] tasks = different files, no dependencies — can run in parallel
- [Story] label maps task to specific user story for traceability
- Each user story is independently testable with its own system test
- US-1 is the heavyweight phase — it builds the broker service core, HTTP transport, config, wiring, and the first system test
- US-2/US-3/US-4 are primarily system test phases — the broker service unit tests in Phase 3 already cover all their scenarios at the unit level
- US-5 adds the MCP transport adapter over the same BrokerService — can run in parallel with US-2/3/4
- US-7 adds health logic — deferred from US-1 because health probes are not needed for the MVP access flow
- US-8 deployment manifests depend on US-7 because health probes reference `/healthz`
- System tests use Testcontainers with PostgreSQL (for session-manager and client-admin) and real filesystem (for provider and audit)
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
