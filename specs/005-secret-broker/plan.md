# Implementation Plan: Secret Broker API

**Branch**: `005-secret-broker` | **Date**: 2026-04-14 | **Spec**: `specs/005-secret-broker/spec.md`
**Input**: Feature specification from `specs/005-secret-broker/spec.md`

## Summary

Build the secret-broker service: a Go microservice providing a unified entry
point for authorization-first secret access orchestration. The broker validates
sessions via the session-manager, checks authorization via client-admin,
retrieves secrets via the `pkg/secret` provider library, and emits audit events
via `pkg/audit` — all in a strict, fail-closed pipeline. Two transports expose
the same core service: an HTTP endpoint (`POST /v1/secrets/access`) and an MCP
stdio tool (`agentkeeper_secret_get`). The design follows the same layered
architecture established by services 001–004.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod; latest stable per constitution)
**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (correlation IDs), mark3labs/mcp-go (MCP server), pkg/audit (audit emission), pkg/secret (provider library)
**Storage**: None — the broker is stateless. State resides in upstream services and the provider filesystem.
**Testing**: Go `testing` + testify for unit tests; Testcontainers with PostgreSQL (for session-manager and client-admin) for system tests
**Target Platform**: Linux containers on Kubernetes
**Project Type**: Go microservice (`cmd/secret-broker`) consuming `pkg/audit` and `pkg/secret` libraries, calling session-manager and client-admin over HTTP
**Performance Goals**: End-to-end secret access latency dominated by upstream calls; broker overhead < 5ms
**Constraints**: Single replica initially; no secret caching; no authorization caching (client-admin owns caching with 30s TTL); fail-closed on any dependency failure
**Scale/Scope**: Single service, ~25 Go source files, 2 HTTP endpoints + 1 MCP tool, 8 user stories, 18 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (§III)**: ✅ PASS. Four distinct layers:
  - **Domain**: `internal/broker/domain/` — request/response types, error categories, service interfaces (`BrokerService`, `SessionValidator`, `AuthorizationChecker`, `AuditEmitter`)
  - **Infrastructure**: `internal/broker/client/session/` — session-manager HTTP client; `internal/broker/client/admin/` — client-admin HTTP client; `internal/broker/service/audit_emitter.go` — audit adapter wrapping `pkg/audit`
  - **Transport**: `internal/broker/transport/http/` — HTTP handlers, routing, middleware; `internal/broker/transport/mcp/` — MCP stdio tool handler
  - **Application**: `cmd/secret-broker/` — wiring, config loading, lifecycle, mode selection
  Business rules (pipeline ordering, fail-closed logic, size limits, error mapping) live in the service layer, never in handlers or HTTP clients.

- **Simplest design (§II)**: ✅ PASS. No database. No caching. No message queue. The
  broker is a stateless orchestrator: it validates, authorizes, retrieves, audits,
  and returns. HTTP clients follow the established pattern from
  `internal/session/registry/client.go`. The MCP transport uses `mcp-go` to avoid
  reimplementing JSON-RPC. Provider access uses the existing `pkg/secret` library
  directly (Go import, no network hop for provider calls).

- **Interface seams at meaningful boundaries (§IV)**: ✅ PASS. Interfaces at:
  - `BrokerService` — testability: mock in handler tests; substitution boundary
  - `SessionValidator` — testability: mock session-manager in service tests; substitution: swap HTTP client for in-process call
  - `AuthorizationChecker` — testability: mock client-admin in service tests
  - `AuditEmitter` — testability: mock audit in service tests; decouples from `pkg/audit`
  - `secret.SecretProvider` (from `pkg/secret`) — already defined, consumed as-is
  No other interfaces introduced speculatively.

- **Security, errors, observability (§V)**: ✅ PASS.
  - Auth deferred to service mesh (consistent with all services)
  - Session validation required for every request (FR-002) — fail-closed (FR-004)
  - Authorization required before any provider access (FR-003) — fail-closed (FR-004)
  - No authorization caching in broker (FR-003) — client-admin owns caching
  - Error responses never expose backend details, file paths, or provider type (FR-006)
  - Fixed client-facing error messages per category (FR-012)
  - All errors handled explicitly — no silent drops (FR-013)
  - Best-effort audit with metrics on emission failure (FR-009)
  - Structured logging via zap (FR-014)
  - OTel metrics and traces on all endpoints and upstream calls (FR-014)

- **TDD execution order (§I)**: ✅ PASS. Plan follows test-first order:
  1. Domain types and interfaces (unit tests first)
  2. HTTP clients for session-manager and client-admin (unit tests with httptest)
  3. Broker service orchestration (unit tests with mock interfaces)
  4. HTTP handlers (unit tests with mock BrokerService)
  5. MCP tool handler (unit tests with mock BrokerService)
  6. System tests per user story (Testcontainers)

- **Required toolchain (constitution Technical Standards)**: ⚠️ REMEDIATED (Phase 12, C1).
  Originally used stdlib `flag` — violated constitution mandate for `cobra`.
  Phase 12 refactors to cobra, matching session-manager and client-admin.
  All other mandated tools included: viper, zap, OpenTelemetry, testing +
  testify, golangci-lint, gofmt, goimports. All required make targets planned.

## Project Structure

### Documentation (this feature)

```text
specs/005-secret-broker/
├── plan.md              # This file
├── research.md          # Phase 0 output — technology decisions
├── data-model.md        # Phase 1 output — entity definitions
├── quickstart.md        # Phase 1 output — build and usage guide
├── contracts/
│   ├── http-api.md      # Phase 1 output — HTTP endpoint contract
│   └── mcp-tool.md      # Phase 1 output — MCP tool contract
└── tasks.md             # Phase 2 output (created by /speckit-tasks)
```

### Source Code (repository root)

```text
go.mod                                    # Add: github.com/mark3labs/mcp-go
go.sum

cmd/
└── secret-broker/
    ├── main.go                           # Entry point: config → services → server → lifecycle
    ├── config.go                         # Viper-based config loading
    └── otel.go                           # OTel provider setup (same pattern as session-manager)

internal/
└── broker/
    ├── domain/
    │   ├── request.go                    # AccessRequest, AccessResponse types
    │   ├── errors.go                     # BrokerError, ErrorCategory, sentinel errors
    │   ├── session.go                    # SessionInfo, SessionValidator interface
    │   ├── authorization.go              # AuthorizationResult, AuthorizationChecker interface
    │   ├── audit.go                      # BrokerAuditEvent, AuditEmitter interface
    │   ├── health.go                     # HealthReport, HealthDetail types
    │   └── service.go                    # BrokerService interface
    ├── service/
    │   ├── broker.go                     # BrokerService implementation (orchestration)
    │   ├── broker_test.go                # BrokerService unit tests (mock all dependencies)
    │   ├── audit_emitter.go              # AuditEmitter adapter wrapping pkg/audit.Auditor
    │   └── audit_emitter_test.go         # AuditEmitter unit tests
    ├── client/
    │   ├── session/
    │   │   ├── client.go                 # SessionValidator HTTP client for session-manager
    │   │   └── client_test.go            # SessionValidator unit tests (httptest)
    │   └── admin/
    │       ├── client.go                 # AuthorizationChecker HTTP client for client-admin
    │       └── client_test.go            # AuthorizationChecker unit tests (httptest)
    └── transport/
        ├── http/
        │   ├── handler.go                # Secret access handler
        │   ├── handler_test.go           # Handler unit tests (mock BrokerService)
        │   ├── health.go                 # Health endpoint handler
        │   ├── health_test.go            # Health handler unit tests
        │   ├── middleware.go             # Correlation ID, logging, metrics, panic recovery
        │   ├── middleware_test.go         # Middleware unit tests
        │   ├── response.go               # Shared response helpers
        │   └── routes.go                 # Router setup with chi
        └── mcp/
            ├── server.go                 # MCP stdio server with agentkeeper_secret_get tool
            └── server_test.go            # MCP server unit tests

deploy/
└── kustomize/
    └── secret-broker/
        └── base/
            ├── kustomization.yaml
            ├── deployment.yaml
            ├── service.yaml
            ├── configmap.yaml
            └── networkpolicy.yaml

tests/
└── system/
    ├── broker_helpers_test.go            # Shared test helpers for broker system tests
    ├── us1_broker_http_test.go           # US-1: HTTP secret retrieval
    ├── us2_broker_session_test.go        # US-2: Session validation (fail-closed)
    ├── us3_broker_authz_test.go          # US-3: Authorization enforcement (fail-closed)
    ├── us4_broker_audit_test.go          # US-4: Comprehensive audit trail
    ├── us5_broker_mcp_test.go            # US-5: MCP tool retrieval
    ├── us6_broker_provider_test.go       # US-6: Provider selection and errors
    ├── us7_broker_health_test.go         # US-7: Health probes
    └── us8_broker_deploy_test.go         # US-8: Kustomize manifest validation
```

**Structure Decision**: Microservice layout following the established pattern.
`internal/broker/` mirrors the `internal/admin/` and `internal/session/`
structure with domain, service, client (instead of postgres/registry), and
transport layers. The broker has no database — HTTP clients to upstream
services replace the repository layer. The `pkg/secret.SecretProvider` is
consumed directly as a Go dependency.

## Requirement Traceability

| Req    | Component                               | Design Element                                                  |
|--------|-----------------------------------------|-----------------------------------------------------------------|
| FR-001 | `service/broker.go`                     | `Access()` orchestrates validate → authorize → retrieve → audit |
| FR-002 | `service/broker.go`                     | Session validation as first step; fail if invalid               |
| FR-003 | `service/broker.go`                     | Authorization check before provider call; no caching            |
| FR-004 | `client/session/`, `client/admin/`      | HTTP errors → `ErrSessionManagerUnavailable` / `ErrClientAdminUnavailable` → deny |
| FR-005 | `transport/http/`, `transport/mcp/`     | Both transports produce same `AccessRequest`, call same `BrokerService.Access()` |
| FR-006 | `domain/errors.go`, `transport/http/`   | `BrokerError` has fixed messages; handlers never serialize `.Cause` |
| FR-007 | `service/broker.go`, `domain/audit.go`  | 4 event types emitted at each exit point in the pipeline        |
| FR-008 | `transport/http/middleware.go`, `transport/mcp/server.go` | UUID correlation ID generated per request, threaded through context |
| FR-009 | `service/audit_emitter.go`              | `Emit()` wraps `audit.Write()`, logs + metrics on failure, never blocks |
| FR-010 | `service/broker.go`                     | Size check after `provider.Get()`, before response              |
| FR-011 | `service/broker.go`, `transport/http/health.go` | `Health()` checks session-manager, client-admin, provider, audit |
| FR-012 | `domain/errors.go`                      | 6 error categories with fixed client messages                   |
| FR-013 | All files                               | No silenced errors; constitution §V enforced                    |
| FR-014 | `transport/http/middleware.go`, `service/broker.go`, `client/` | zap logs + OTel spans/metrics on all operations |
| FR-015 | Architecture                            | Domain/service/transport/infrastructure layers clearly separated |
| FR-016 | `deploy/kustomize/secret-broker/`       | Deployment, Service, ConfigMap following established pattern     |
| FR-017 | `cmd/secret-broker/config.go`           | `provider.type` config key; initially only `"file"` supported   |
| FR-018 | `cmd/secret-broker/config.go`           | Default server address `:8082`                                  |

## Board Decision Compliance

| Decision | Requirement | Implementation |
|----------|-------------|----------------|
| Port scheme | FR-018 | Default `:8082`; session-manager at `:8083`, client-admin at `:8081` in config defaults |
| No auth | (consistent) | No auth middleware. Service mesh handles authentication. |
| Fail-closed | FR-004 | Both HTTP clients treat connection errors, timeouts, and 5xx as deny |
| No authz cache | FR-003 | Broker delegates to client-admin every request; client-admin owns 30s TTL cache |
| Best-effort audit | FR-009 | AuditEmitter logs + metrics on failure; never blocks response |
| MCP stdio | FR-005 | `--mode=mcp` flag for stdio transport; HTTP-SSE deferred |

## User Story Coverage

| Story | Description                          | Unit Tests                                              | System Test                                                   |
|-------|--------------------------------------|---------------------------------------------------------|---------------------------------------------------------------|
| US-1  | HTTP secret retrieval                | Handler tests, service access flow, error mapping       | TC: full stack → HTTP request → correct secret value          |
| US-2  | Session validation (fail-closed)     | Session client tests, service denial paths              | TC: valid/expired/revoked token, session-manager down         |
| US-3  | Authorization enforcement            | Admin client tests, service deny-before-retrieve        | TC: authorized/unauthorized, client-admin down, no provider I/O on deny |
| US-4  | Comprehensive audit trail            | Audit emitter tests, 4 event types, correlation IDs     | TC: success/denied/unauth/error → verify audit files          |
| US-5  | MCP tool retrieval                   | MCP server tests with mock BrokerService                | TC: MCP tool call → same behavior as HTTP                     |
| US-6  | Provider selection and errors        | Service error mapping, size limit, not-found handling   | TC: provider errors → generic error responses, no leaks       |
| US-7  | Health probes                        | Health handler tests, dependency checks                 | TC: stop each dependency → verify unhealthy                   |
| US-8  | Kustomize deployment manifests       | N/A (manifest validation)                               | TC: render manifests → verify resources and security settings |

## Implementation Order (TDD)

The implementation follows test-first order per Constitution §I. Each phase
writes failing tests first, then implementation to make them pass.

### Phase 1: Foundation — Domain Types and Interfaces

1. Define `AccessRequest` type (session token, secret path, correlation ID)
2. Define `AccessResponse` type (value, correlation ID, accessed-at timestamp)
3. Define `ErrorCategory` constants and `BrokerError` type with fixed messages
4. Define sentinel errors:
   - `ErrSessionManagerUnavailable` — session-manager HTTP call failed
   - `ErrClientAdminUnavailable` — client-admin HTTP call failed
5. Define `SessionInfo` type (valid bool, client ID, denial reason)
6. Define `SessionValidator` interface: `Validate(ctx, token) (*SessionInfo, error)`
7. Define `AuthorizationResult` type (allowed bool, denial reason)
8. Define `AuthorizationChecker` interface: `CheckAuthorization(ctx, clientID, path) (*AuthorizationResult, error)`
9. Define `BrokerAuditEvent` type (event type, correlation ID, client ID, path, provider type, result, reason, metadata)
10. Define `AuditEmitter` interface: `Emit(ctx, BrokerAuditEvent)`
11. Define `HealthReport` and `HealthDetail` types
12. Define `BrokerService` interface: `Access(ctx, AccessRequest) (*AccessResponse, error)`, `Health(ctx) HealthReport`
13. Write unit tests for `BrokerError` construction and category-to-HTTP-status mapping
14. Write unit tests for `AccessRequest` validation (empty token, empty path)

### Phase 2: Infrastructure — Session Validator HTTP Client

1. Write unit tests for `SessionValidator` HTTP client using `httptest`:
   - Valid session → returns `SessionInfo{Valid: true, ClientID: "..."}`
   - Invalid session → returns `SessionInfo{Valid: false, Reason: "..."}`
   - Expired session → returns `SessionInfo{Valid: false, Reason: "session expired"}`
   - Session-manager returns 5xx → `ErrSessionManagerUnavailable`
   - Session-manager connection refused → `ErrSessionManagerUnavailable`
   - Session-manager timeout → `ErrSessionManagerUnavailable`
   - Malformed JSON response → `ErrSessionManagerUnavailable`
   - OTel span created with attributes
   - Call duration histogram recorded
2. Implement `client/session/client.go`:
   - Constructor: `NewClient(baseURL, timeout, logger, tracer, meter)`
   - `Validate()`: POST to `/v1/sessions/validate` with `{"token": "..."}`,
     parse 200 response, map errors to sentinel

### Phase 3: Infrastructure — Authorization Checker HTTP Client

1. Write unit tests for `AuthorizationChecker` HTTP client using `httptest`:
   - Authorized → returns `AuthorizationResult{Allowed: true}`
   - Denied (no matching rule) → returns `AuthorizationResult{Allowed: false, Reason: "..."}`
   - Denied (client not active) → returns `AuthorizationResult{Allowed: false, Reason: "..."}`
   - Client-admin returns 5xx → `ErrClientAdminUnavailable`
   - Client-admin connection refused → `ErrClientAdminUnavailable`
   - Client-admin timeout → `ErrClientAdminUnavailable`
   - Malformed JSON response → `ErrClientAdminUnavailable`
   - OTel span and metrics recorded
2. Implement `client/admin/client.go`:
   - Constructor: `NewClient(baseURL, timeout, logger, tracer, meter)`
   - `CheckAuthorization()`: POST to `/v1/authorize` with `{"clientId": "...", "path": "..."}`,
     parse 200 response, map errors to sentinel

### Phase 4: Infrastructure — Audit Emitter

1. Write unit tests for `AuditEmitter` adapter:
   - Successful emit → `audit.Write()` called with correct event fields
   - Failed emit → error logged at warn level, metric incremented, no panic
   - Event type mapping: broker event types → `audit.Event` action field
   - Correlation ID → event metadata
   - Transport type (http/mcp) → event metadata
2. Implement `service/audit_emitter.go`:
   - Constructor: `NewAuditEmitter(auditor, logger, meter)`
   - `Emit()`: construct `audit.Event`, call `auditor.Write()`, handle error

### Phase 5: Core — Broker Service

1. Write unit tests for `BrokerService.Access()` with mock interfaces:
   - **Happy path**: valid session → authorized → provider returns value → audit emitted → response returned
   - **Missing token**: empty session token → 401 BrokerError, `secret.access.unauthenticated` audit
   - **Invalid session**: validator returns invalid → 401 BrokerError, `secret.access.unauthenticated` audit
   - **Session-manager unavailable**: validator returns `ErrSessionManagerUnavailable` → 401 BrokerError (fail-closed), audit
   - **Authorization denied**: checker returns denied → 403 BrokerError, `secret.access.denied` audit, provider NOT called
   - **Client-admin unavailable**: checker returns `ErrClientAdminUnavailable` → 403 BrokerError (fail-closed), audit
   - **Secret not found**: provider returns `secret.ErrNotFound` → 404 BrokerError, `secret.access.error` audit
   - **Provider error (decryption)**: → 500 BrokerError, `secret.access.error` audit
   - **Provider error (format)**: → 500 BrokerError, `secret.access.error` audit
   - **Size exceeded**: provider returns >1 MiB → 413 BrokerError, `secret.access.error` audit
   - **Audit failure**: audit emit fails → response still returned correctly
   - **Pipeline ordering**: verify session checked before authorize, authorize before provider
   - **Provider not called on denial**: verify provider.Get() not called when authz denied
   - **Correlation ID propagated**: verify correlation ID in all audit events
   - **OTel span and metrics**: verify broker access span and duration histogram
2. Implement `service/broker.go`:
   - Constructor: `NewBrokerService(validator, checker, provider, emitter, logger, tracer, meter)`
   - `Access()`: validate request → validate session → check authorization → get secret → check size → emit audit → return response
   - Error mapping: upstream errors → `BrokerError` categories
3. Write unit tests for `BrokerService.Health()`:
   - All healthy → overall healthy
   - Session-manager unhealthy → overall unhealthy, reason includes "session-manager"
   - Client-admin unhealthy → overall unhealthy
   - Provider unhealthy → overall unhealthy
   - Audit unhealthy → overall unhealthy
4. Implement `Health()`:
   - Concurrent checks to session-manager `/healthz`, client-admin `/healthz`, `provider.Health()`, `auditor.Health()`
   - 2s timeout per check

### Phase 6: Transport — HTTP Handlers and Routing

1. Write unit tests for HTTP access handler with mock `BrokerService`:
   - Valid request → 200 with JSON response (base64-encoded value, correlation ID)
   - Missing Authorization header → 401
   - Malformed Authorization header (not "Bearer ...") → 401
   - Missing body → 400
   - Empty path in body → 400 with validation details
   - Service returns authentication error → 401 JSON response
   - Service returns authorization error → 403 JSON response
   - Service returns not-found error → 404 JSON response
   - Service returns size-exceeded error → 413 JSON response
   - Service returns internal error → 500 JSON response
   - Service returns dependency error → 503 JSON response
   - Correlation ID in response header and body
2. Implement `transport/http/handler.go`:
   - `SecretAccess(w, r)`: extract bearer token, decode body, build `AccessRequest`, call `BrokerService.Access()`, write response
3. Write unit tests for health handler:
   - All healthy → 200 JSON
   - Any unhealthy → 503 JSON with per-dependency status
4. Implement `transport/http/health.go`:
   - `HealthCheck(w, r)`: call `BrokerService.Health()`, write JSON
5. Write unit tests for middleware:
   - Correlation ID generated when no `X-Request-Id` header
   - Client-provided `X-Request-Id` propagated
   - Correlation ID added to response header
   - Request logging with method, path, status, duration
   - Panic recovery returns 500
6. Implement `transport/http/middleware.go`:
   - `CorrelationID` middleware
   - `RequestLogger` middleware
   - `PanicRecovery` middleware
7. Implement `transport/http/routes.go`:
   - `NewRouter(brokerService, logger)` returning `chi.Router`
   - `POST /v1/secrets/access` → handler
   - `GET /healthz` → health
   - `GET /readyz` → health
8. Implement `transport/http/response.go`:
   - `writeJSON()`, `writeError()`, `writeBrokerError()` helpers

### Phase 7: Transport — MCP Server

1. Write unit tests for MCP tool handler with mock `BrokerService`:
   - Valid tool call → successful result with JSON text content
   - Missing session_token → MCP error (invalid params)
   - Missing path → MCP error (invalid params)
   - Service returns auth error → tool result with `isError: true`
   - Service returns authz error → tool result with `isError: true`
   - Service returns not-found → tool result with `isError: true`
   - Audit events identical to HTTP path
2. Implement `transport/mcp/server.go`:
   - `NewMCPServer(brokerService, logger)` returning configured MCP server
   - Register `agentkeeper_secret_get` tool with schema
   - Tool handler: extract params → build `AccessRequest` → call `BrokerService.Access()` → format result

### Phase 8: Application — Config, Wiring, and Lifecycle

1. Implement `cmd/secret-broker/config.go`:
   - `AppConfig` struct with session_manager, client_admin, provider, audit, server, log, otel sections
   - `loadConfig(path)` with viper, `AGENTKEEPER_` prefix, YAML + env overlay
   - Defaults: session-manager URL `http://localhost:8083`, client-admin URL `http://localhost:8081`, provider base dir, server `:8082`
2. Implement `cmd/secret-broker/otel.go`:
   - `setupOTel(cfg)` returning meter/tracer providers (same pattern as session-manager)
3. Implement `cmd/secret-broker/main.go`:
   - ~~Parse `--config` and `--mode` flags using stdlib `flag`~~ (SUPERSEDED by Phase 12, C1)
   - Parse `--config` and `--mode` flags using `cobra.Command`
   - Load config → setup logging → setup OTel → create auditor → create provider → create HTTP clients → create BrokerService
   - If mode=http: create router → start HTTP server → signal handling → graceful shutdown
   - If mode=mcp: create MCP server → start stdio loop → signal handling

### Phase 9: Deployment — Kubernetes Manifests

1. Create `deploy/kustomize/secret-broker/base/kustomization.yaml`
2. Create `deploy/kustomize/secret-broker/base/deployment.yaml`:
   - Non-root user (65534), read-only root filesystem, all capabilities dropped
   - Health probes on `/healthz`
   - Volume mounts: config, audit, secrets (PVC), encryption key (Secret)
3. Create `deploy/kustomize/secret-broker/base/service.yaml`:
   - Port 8082
4. Create `deploy/kustomize/secret-broker/base/configmap.yaml`:
   - All configuration keys with sensible defaults (session-manager URL, client-admin URL, provider config)
5. Create `deploy/kustomize/secret-broker/base/networkpolicy.yaml`:
   - Ingress: allow TCP on port 8082 only
   - Egress: allow TCP to session-manager (8083) and client-admin (8081) ports, plus DNS
6. Update `Dockerfile`:
   - Add `secret-broker` build stage
   - Add `secret-broker` runtime stage with EXPOSE 8082
7. Update `Makefile`:
   - Add `BROKER_BINARY`, `BROKER_CMD` variables
   - Add `build-broker`, `docker-build-broker` targets
   - Update `build` and `docker-build` to include broker

### Phase 10: System Tests

1. **US-1 system test** (`us1_broker_http_test.go`):
   Start broker, session-manager (PostgreSQL), client-admin (PostgreSQL),
   file-based provider. Create a client, provision credentials, create a
   session, configure path rules permitting `payments/db-password`, store a
   secret at that path. Send HTTP request to broker with session token and
   path. Verify correct secret value returned. Verify response contains no
   backend storage details. Verify a `secret.access` audit event is emitted
   with the correct client ID, path, and correlation ID.

2. **US-2 system test** (`us2_broker_session_test.go`):
   Same full-stack setup. Test with: valid session → success, expired session
   → 401, revoked session → 401, non-existent token → 401. Stop
   session-manager container → verify all requests return error (fail-closed).
   Verify `secret.access.unauthenticated` audit events for all failures.

3. **US-3 system test** (`us3_broker_authz_test.go`):
   Same setup. Test with: authorized path → success, unauthorized path → 403.
   Verify no provider I/O occurs for denied requests (check audit events —
   no `secret.access` event, only `secret.access.denied`). Stop client-admin
   → verify all requests denied. Verify revoked authorization reflected
   immediately (no broker-side caching).

4. **US-4 system test** (`us4_broker_audit_test.go`):
   Same setup. Perform: successful retrieval → verify `secret.access` event.
   Unauthorized request → verify `secret.access.denied` event. Invalid
   session → verify `secret.access.unauthenticated` event. Provider error
   → verify `secret.access.error` event (no secret value or backend paths
   in event). Verify all events include correlation IDs linking session,
   client, and request trace.

5. **US-5 system test** (`us5_broker_mcp_test.go`):
   Start broker in MCP mode with all dependencies. Execute the same
   scenario matrix as US-1/US-2/US-3 through the MCP tool:
   - Valid params → verify correct secret value (same as US-1 HTTP)
   - Invalid session → verify auth error (same as US-2 HTTP)
   - Unauthorized path → verify authz error (same as US-3 HTTP)
   - Compare audit events against HTTP equivalents for parity (SC-006)
   Send malformed tool call (missing params) → verify distinct MCP
   protocol error (JSON-RPC -32602, not a broker error).

6. **US-6 system test** (`us6_broker_provider_test.go`):
   Same HTTP setup. Store secrets, request each via broker → verify correct
   values. Remove a secret file → verify `secret_not_found` error without
   file path details. Corrupt a secret file → verify `internal_error`
   without backend details. Verify error responses contain only fixed
   broker-level messages.

7. **US-7 system test** (`us7_broker_health_test.go`):
   Start with all dependencies healthy → verify `/healthz` returns healthy.
   Stop session-manager → verify unhealthy identifying session-manager.
   Restart session-manager → verify recovery to healthy. Stop client-admin
   → verify unhealthy identifying client-admin. Restart client-admin →
   verify recovery. Make provider base dir inaccessible → verify unhealthy
   identifying provider. Restore provider dir → verify recovery. Verify
   each transition occurs within one health check poll interval.

8. **US-8 system test** (`us8_broker_deploy_test.go`):
   Render Kustomize manifests → verify Deployment, Service, ConfigMap,
   and NetworkPolicy resources are created. Verify Deployment: non-root user
   (65534), read-only root filesystem, all capabilities dropped, health
   probes on `/healthz`. Verify ConfigMap contains all required
   configuration keys (session-manager URL, client-admin URL, provider
   config). Verify NetworkPolicy restricts ingress to port 8082 and
   egress to session-manager and client-admin ports.

### Phase 11: Build and Quality

1. Update `Makefile` with broker targets
2. Update `Dockerfile` with broker build/runtime stages
3. Verify all make targets pass: `make fmt`, `make lint`, `make test-unit`,
   `make test-system`, `make vulncheck`
4. Cross-reference implementation against all 18 functional requirements
5. Cross-reference implementation against all 8 success criteria

## Observability Design

### Structured Logs (zap)

| Event Name | Level | When |
|------------|-------|------|
| `broker.access.success` | Info | Secret retrieved successfully |
| `broker.access.denied` | Info | Authorization denied |
| `broker.access.unauthenticated` | Info | Session validation failed |
| `broker.access.error` | Error | Provider error during retrieval |
| `broker.access.size_exceeded` | Warn | Secret exceeds 1 MiB |
| `broker.session.validate` | Debug | Session validation call |
| `broker.session.unavailable` | Error | Session-manager unreachable |
| `broker.authz.check` | Debug | Authorization check call |
| `broker.authz.unavailable` | Error | Client-admin unreachable |
| `broker.audit.emit_failed` | Warn | Audit event emission failed |
| `broker.health.check` | Debug | Health check performed |
| `broker.health.dependency_down` | Warn | Dependency reported unhealthy |
| `broker.mcp.tool_call` | Info | MCP tool call received |
| `broker.mcp.protocol_error` | Warn | Malformed MCP tool call |

### Metrics (OpenTelemetry)

| Metric Name | Type | Labels |
|-------------|------|--------|
| `broker_access_total` | Counter | result (success/denied/unauthenticated/error/size_exceeded), transport (http/mcp) |
| `broker_access_duration_seconds` | Histogram | transport (http/mcp) |
| `broker_session_validate_total` | Counter | result (valid/invalid/unavailable) |
| `broker_session_validate_duration_seconds` | Histogram | — |
| `broker_authz_check_total` | Counter | result (allowed/denied/unavailable) |
| `broker_authz_check_duration_seconds` | Histogram | — |
| `broker_provider_get_total` | Counter | result (success/not_found/error) |
| `broker_provider_get_duration_seconds` | Histogram | — |
| `broker_audit_emit_total` | Counter | status (success/failure) |
| `broker_health_check_total` | Counter | result (healthy/unhealthy) |

### Trace Spans (OpenTelemetry)

| Span Name | Parent | Attributes |
|-----------|--------|------------|
| `broker.access` | HTTP/MCP request | transport, correlation_id, secret_path, result |
| `broker.session.validate` | `broker.access` | — |
| `broker.authz.check` | `broker.access` | client_id, path |
| `broker.provider.get` | `broker.access` | provider_name, secret_path |
| `broker.audit.emit` | `broker.access` | event_type |
| `broker.health` | HTTP request | — |

## Edge Case Coverage

| Edge Case (from spec) | Design Decision | Test Coverage |
|------------------------|----------------|---------------|
| Session revoked mid-request (race) | Broker relies on session-manager's current state at validation time. If valid at validation, request proceeds. Revocation takes effect on the next request. No additional synchronization. | US-2 system test covers revoked token denial. The race is inherent and accepted per spec. |
| Client-admin unexpected response (malformed JSON, 5xx) | HTTP client treats any non-200 as deny (fail-closed). Malformed JSON → `ErrClientAdminUnavailable`. `secret.access.denied` audit event emitted with error reason. | Phase 3 unit tests: malformed JSON, 5xx responses. US-3 system test: stop client-admin. |
| Secret > 1 MiB | Size check in `BrokerService.Access()` after provider returns. Reject with `size_exceeded` error. No partial content. | Phase 5 unit test. US-1 system test can include oversized secret scenario. |
| Concurrent HTTP + MCP requests | Both transports are stateless and share the same `BrokerService`. No locking or deduplication — each request follows the full pipeline independently. The `BrokerService` is safe for concurrent use (no shared mutable state). | Phase 5 unit test can exercise concurrent `Access()` calls. US-5 system test runs alongside HTTP. |
| Audit directory full/inaccessible | Best-effort audit: `AuditEmitter.Emit()` logs failure, increments `broker_audit_emit_total{status=failure}` metric, returns without blocking. Client response unaffected. | Phase 4 unit test with failing auditor. Phase 5 unit test verifies response returned despite audit failure. |
| Request with no session token | Transport layer detects missing `Authorization` header (HTTP) or missing `session_token` param (MCP). Returns 401 immediately without contacting session-manager. `secret.access.unauthenticated` audit event. | Phase 5 unit test (empty token). Phase 6 unit test (missing header). |

## Cross-Transport Parity (SC-006)

To verify MCP and HTTP produce identical behavior, the US-5 system test
executes the same scenario matrix as US-1, US-2, and US-3 through the MCP
tool and compares:
- Same authorization outcomes (allow/deny)
- Same error categories and messages
- Same audit event types and correlation ID structure
- Same behavior when dependencies are unavailable

This paired execution ensures transport parity per SC-006.

### Phase 12: Remediation — Code Review Findings

**Trigger**: Code Review (AGE-223) found 1 Critical + 6 Medium findings.
All must be resolved before PR submission.

#### C1 (Critical): Refactor CLI from `flag` to `cobra`

Constitution § Technical Standards mandates `cobra` for CLI and flag parsing.
`session-manager` and `client-admin` both use cobra; secret-broker uses stdlib `flag`.

**Changes**:
1. Replace `flag.String("config", ...)` / `flag.String("mode", ...)` / `flag.Parse()`
   in `cmd/secret-broker/main.go` with a `cobra.Command`-based entrypoint.
2. Pattern: match `cmd/session-manager/main.go` — package-level `cfgFile` var,
   `newRootCmd()` returning `*cobra.Command` with `RunE`, `cobra.Command.Flags()`
   for `--config` and `--mode`.
3. Remove `"flag"` import. Add `"github.com/spf13/cobra"` import.
4. `run(configPath, mode)` function remains unchanged — only the entrypoint wiring
   changes.

**Verification**: `go build ./cmd/secret-broker` succeeds. `secret-broker --help`
shows cobra-style help. `--config` and `--mode` flags work as before. All existing
unit and system tests continue to pass.

#### M1: Extend US-5 system test for error-path transport parity (SC-006)

The current US-5 system test only covers the success path through MCP. SC-006
requires identical behavior for error paths across HTTP and MCP.

**Changes**:
1. Add MCP-transport error path test cases to `tests/system/us5_broker_mcp_test.go`:
   - Invalid session token → 401-equivalent MCP error with `isError: true`,
     `authentication_failed` category
   - Unauthorized path → 403-equivalent MCP error with `authorization_denied`
   - Non-existent secret → 404-equivalent MCP error with `secret_not_found`
   - Secret >1 MiB → 413-equivalent MCP error with `size_exceeded`
   - Dependency unavailable (stop session-manager) → 503-equivalent MCP error
     with `dependency_unavailable`
2. For each error case, compare the MCP tool result error structure against
   the HTTP response to verify parity.

**Verification**: US-5 system test covers both success and error paths. Error
categories and messages match HTTP transport for identical scenarios.

#### M2: Return JSON-RPC -32602 for malformed MCP tool calls

The spec (US-5, acceptance scenario 4) requires malformed MCP tool calls to
return a distinct MCP protocol error (JSON-RPC -32602 "Invalid params"), not
a tool-level error result.

**Changes**:
1. In `internal/broker/transport/mcp/server.go`, when `args` is nil or when
   `session_token`/`path` is missing, return `nil, &mcp.McpError{Code: -32602, ...}`
   instead of `mcp.NewToolResultError(...)`.
2. Update unit tests in `server_test.go` to verify that missing params produce
   a JSON-RPC error (not a tool result with `isError: true`).

**Verification**: Malformed MCP calls return JSON-RPC -32602. Valid calls with
broker-level errors still return tool results with `isError: true`. Unit tests
updated and passing.

#### M3: Add audit-unhealthy system test for US-7

The health endpoint is spec'd to check audit subsystem availability (FR-011,
US-7 acceptance scenario 4 is implied by the generic "provider reports unhealthy"
pattern). No system test exists for audit-subsystem-down → unhealthy `/healthz`.

**Changes**:
1. In `tests/system/us7_broker_health_test.go`, add a test case that makes the
   audit output directory inaccessible (e.g., `os.Chmod(dir, 0000)`) or removes
   it, then polls `/healthz` and verifies unhealthy response identifying the
   audit subsystem.
2. Restore the directory and verify recovery to healthy.

**Verification**: US-7 system test now covers session-manager, client-admin,
provider, and audit subsystem health transitions.

#### M4: Add peer-scoped `from` selector to NetworkPolicy ingress

The current ingress rule allows TCP 8082 from any pod in the namespace. Per
Kubernetes security best practices, ingress should be scoped to known callers.

**Changes**:
1. In `deploy/kustomize/secret-broker/base/networkpolicy.yaml`, add a `from`
   block with a `podSelector` to the ingress rule. The selector should match
   pods that are expected to call the broker (e.g., label `role: broker-client`
   or a namespace-wide label for internal services).
2. Update US-8 system test assertion to verify the ingress rule includes a
   `from` selector.

**Verification**: `kustomize build` renders the updated NetworkPolicy with
peer-scoped ingress. US-8 system test verifies the `from` block exists.

#### M5: Assert audit event emission in US-1 system test

The US-1 system test verifies the access response but does not verify that a
`secret.access` audit event was emitted for the successful retrieval, despite
the system test requirement calling for this verification.

**Changes**:
1. In `tests/system/us1_broker_http_test.go`, after the successful HTTP access
   request, read the audit output directory and verify a `secret.access` audit
   event exists with the correct client ID, secret path, and correlation ID.
2. Reuse the audit event reading helper from `broker_helpers_test.go`.

**Verification**: US-1 system test now asserts both the access response AND the
emitted audit event.

#### M6: Handle OTel metric registration errors explicitly (FR-013)

`NewBrokerService()` and `NewAuditEmitter()` silently ignore `meter.Float64Histogram()`
and `meter.Int64Counter()` errors. Per FR-013 and constitution §V, all errors
must be handled explicitly.

**Changes**:
1. In `internal/broker/service/broker.go` `NewBrokerService()`: log a warning
   via the provided `logger` when any OTel metric registration fails. The metric
   field remains nil (graceful degradation) but the failure is no longer silent.
2. In `internal/broker/service/audit_emitter.go` `NewAuditEmitter()`: same
   pattern — log a warning on counter registration failure.
3. Update unit tests to verify that when meter returns errors, a warning is
   logged (using a zap observer).

**Verification**: OTel registration failures are logged at warn level. All unit
tests pass. `make lint` clean.

### Phase 13: Remediation — Code Review Round 2 Finding (AGE-226)

**Trigger**: Code Review Round 2 (AGE-226) found 1 Medium finding.
Must be resolved before PR submission.

#### M1 (Medium): Provider `Health()` uses `os.Stat()` — does not detect permission-based inaccessibility

`FileProvider.health()` in `pkg/secret/file_provider.go` uses `os.Stat(p.baseDir)`
to verify the base directory is accessible. However, the `stat()` syscall succeeds
even when the directory has been made inaccessible via `os.Chmod(dir, 0o000)`
because stat only requires execute permission on the parent directory, not
read+execute on the target directory itself. This causes 2 US-7 system tests to
fail: `TestUS7_HealthEndpoint_ProviderBaseDirInaccessible` and
`TestUS7_HealthEndpoint_RecoveryAfterRestart`.

**Note**: This fix is in the shared `pkg/secret` library (004-secret-provider),
not broker-specific code. The broker's health delegation logic is correct.

**Changes**:
1. In `pkg/secret/file_provider.go` `health()` method (line 418): replace
   `os.Stat(p.baseDir)` with `os.Open(p.baseDir)` + `dir.Close()`. The `Open`
   syscall requires read+execute permissions on the directory, which correctly
   detects `0o000` permission restrictions that `Stat` misses.
2. Unit test: add or update test in `pkg/secret/file_provider_test.go` verifying
   that `Health()` returns unhealthy when the base directory has `0o000` permissions
   and recovers when permissions are restored.
3. Verify the 2 failing US-7 system tests now pass.

**Verification**: `make test-unit` and `make test-system` pass. The health check
correctly detects permission-based inaccessibility.

## Complexity Tracking

No constitution violations requiring justification. The design uses the
simplest approach for each concern:
- Stateless orchestrator — no database, no caching, no message queue
- HTTP clients following established `registry/client.go` pattern
- Direct `pkg/secret.SecretProvider` import — no network hop for provider
- Fixed error messages — no dynamic error text generation
- Mode flag for transport selection — no framework overhead
- `mcp-go` library for MCP — avoids reimplementing JSON-RPC
- Single `BrokerService` interface — no speculative abstractions

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ TDD order explicit in each phase. Each user story has
  both unit tests and a dedicated system test. The implementation order
  (domain → clients → service → transports → system tests) ensures test-first
  discipline.

- **§II Simple Design**: ✅ No unnecessary abstractions. Stateless service with
  no database, caching, or message queue. HTTP clients follow the proven pattern.
  MCP transport uses an established library. The 1 MiB size check is a simple
  `len()` comparison, not a streaming solution.

- **§III Layer Boundaries**: ✅ Domain (types/interfaces), Service (orchestration),
  Infrastructure (HTTP clients, audit adapter), Transport (HTTP handlers, MCP
  server), Application (config, wiring) clearly separated. Business rules never
  appear in handlers or HTTP clients.

- **§IV Interface-Driven**: ✅ Four interfaces at meaningful seams: `BrokerService`,
  `SessionValidator`, `AuthorizationChecker`, `AuditEmitter`. Plus the existing
  `SecretProvider` from `pkg/secret`. Each exists for testability or substitution.
  No speculative interfaces.

- **§V Security/Errors/Observability**: ✅ Fail-closed on dependency failure. No
  authorization caching. Fixed error messages never expose backend details. All
  errors explicit — no silent drops. Best-effort audit with metrics. Full OTel
  instrumentation (10 metrics, 6 trace spans, 14 log events).
