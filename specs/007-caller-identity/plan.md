# Implementation Plan: MCP Client Identity via Opaque API Key

**Branch**: `007-caller-identity` | **Date**: 2026-04-15 | **Spec**: `specs/007-caller-identity/spec.md`
**Input**: Feature specification from `specs/007-caller-identity/spec.md`

## Summary

Replace per-call session management in MCP mode with a pre-bound opaque API
key (`--caller-identity`) that binds the MCP server process to a single
client identity at startup. This feature spans three services: session-manager
gains an `api_keys` table with CRUD + resolve endpoints, the secret-broker
gains an identity source with ephemeral session rotation and a simplified MCP
tool (only `path` parameter), and `pkg/secret` gains a `SessionContext` type
carried via `context.Context`. The design follows the layered architecture
established by services 001–005 and all constitution principles.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod; latest stable per constitution)
**Primary Dependencies**: chi (HTTP router), cobra (CLI), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission), golang.org/x/crypto (bcrypt — existing, not used for API keys), mcp-go (MCP server)
**Storage**: PostgreSQL 16+ — new `api_keys` table in session-manager's database
**Testing**: Go `testing` + testify for unit tests; Testcontainers with PostgreSQL for system tests
**Target Platform**: Linux containers on Kubernetes
**Project Type**: Cross-service feature touching Go microservices (session-manager, secret-broker) and shared library (pkg/secret)
**Performance Goals**: Key resolution < 10ms (SHA-256 indexed lookup); ephemeral session rotation transparent to request latency
**Constraints**: No backward compatibility for MCP tool (board directive); max 5 keys/client configurable; key material never stored, logged, or audited in raw form
**Scale/Scope**: ~30 new Go source files across 3 packages, 4 new HTTP endpoints, 1 modified MCP tool, 6 user stories, 25 functional requirements, 8 success criteria

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (§III)**: ✅ PASS. Each service maintains four
  distinct layers:
  - **Session-manager**: Domain (`internal/session/domain/apikey.go`) →
    Service (`service/apikey_service.go`) → Infrastructure (`postgres/apikey_repo.go`,
    migration `002_api_keys`) → Transport (`transport/http/apikey_handler.go`)
  - **Broker**: Domain (`internal/broker/domain/identity.go`) →
    Identity source (`internal/broker/identity/caller.go`) →
    Transport (`transport/mcp/server.go` modified) →
    Application (`cmd/secret-broker/main.go` extended)
  - **pkg/secret**: `SessionContext` type with context key. No layer change —
    a pure value type addition.
  Business rules (key hashing, prefix extraction, limit enforcement, session
  rotation) live in service layers, never in handlers or infrastructure.

- **Simplest design (§II)**: ✅ PASS.
  - API key storage uses SHA-256 (same as session tokens), not bcrypt — faster
    indexed lookup for high-entropy keys (see `research.md` R1).
  - Ephemeral session rotation uses a single goroutine with `sync.RWMutex` —
    no channel pipelines or complex state machines (see `research.md` R3).
  - SessionContext passed via `context.Context` — no interface signature changes
    to `SecretProvider.Get()`. The file provider extracts it for audit.
  - No new microservice — API key endpoints added to existing session-manager.
  - No caching of resolved identities in broker — re-validation handles freshness.

- **Interface seams at meaningful boundaries (§IV)**: ✅ PASS. Interfaces at:
  - `APIKeyService` — testability: mock in handler and system tests
  - `APIKeyRepository` — testability: mock in service tests
  - `IdentitySource` — testability: mock in broker service tests; substitution:
    swap for different identity mechanisms in the future
  - Existing interfaces (`BrokerService`, `SessionValidator`, `AuthorizationChecker`,
    `AuditEmitter`, `SecretProvider`) consumed as-is, no modifications.

- **Security, errors, observability (§V)**: ✅ PASS.
  - API keys stored as SHA-256 hashes — raw key returned once, never persisted (FR-015)
  - Key prefix (8 chars) for identification in logs, audit, admin UI (FR-016)
  - Key redacted in all structured logs (FR-017)
  - Identical error for non-existent and revoked keys — no enumeration (FR-018)
  - Raw key material never in any audit event (FR-022)
  - All errors handled explicitly — no silent drops (FR-023)
  - New audit events: `apikey.created`, `apikey.revoked`, `mcp.identity.resolved`,
    `mcp.identity.failed`, `mcp.identity.revoked` (FR-019)
  - OTel metrics and traces on all new endpoints and identity operations (FR-024)
  - CLI flag warning for `/proc` exposure mitigation

- **TDD execution order (§I)**: ✅ PASS. Plan follows test-first order:
  1. Domain types and interfaces (unit tests first)
  2. Repository implementation (unit tests with test DB)
  3. Service business logic (unit tests with mock repos)
  4. HTTP handlers (unit tests with mock services)
  5. Broker identity source (unit tests with mock session client)
  6. MCP tool modification (unit tests with mock broker service)
  7. System tests per user story (Testcontainers)

- **Required toolchain (constitution Technical Standards)**: ✅ PASS.
  All mandated tools: cobra (CLI), viper (config), zap (logging), OpenTelemetry
  (metrics/traces), testing + testify, golangci-lint, gofmt, goimports. All
  required make targets covered.

## Project Structure

### Documentation (this feature)

```text
specs/007-caller-identity/
├── plan.md                                # This file
├── research.md                            # Phase 0 output — technology decisions
├── data-model.md                          # Phase 1 output — entity definitions
├── quickstart.md                          # Phase 1 output — build and usage guide
├── contracts/
│   ├── session-manager-api-keys.md        # Phase 1 output — API key CRUD + resolve
│   ├── mcp-tool.md                        # Phase 1 output — updated MCP tool contract
│   └── broker-identity.md                 # Phase 1 output — CLI and config contract
└── tasks.md                               # Phase 2 output (created by /speckit-tasks)
```

### Source Code (repository root)

```text
internal/
├── session/
│   ├── domain/
│   │   ├── apikey.go                      # APIKey entity, APIKeyStatus, validation
│   │   ├── apikey_test.go                 # APIKey validation unit tests
│   │   ├── apikey_service.go              # APIKeyService, APIKeyRepository interfaces
│   │   └── errors.go                      # + ErrKeyLimitReached, ErrKeyNotFound, ErrKeyRevoked
│   ├── service/
│   │   ├── apikey_service.go              # APIKeyService implementation
│   │   └── apikey_service_test.go         # APIKeyService unit tests (mock repo, registry, audit)
│   ├── postgres/
│   │   ├── apikey_repo.go                 # APIKeyRepository PostgreSQL implementation
│   │   ├── apikey_repo_test.go            # Repo unit tests (Testcontainers)
│   │   └── migrations/
│   │       ├── 002_api_keys.up.sql        # api_keys table + indexes
│   │       └── 002_api_keys.down.sql      # DROP TABLE api_keys
│   └── transport/
│       └── http/
│           ├── apikey_handler.go          # HTTP handlers for API key CRUD + resolve
│           ├── apikey_handler_test.go      # Handler unit tests (mock service)
│           └── routes.go                  # + API key routes registration
│
├── broker/
│   ├── domain/
│   │   ├── identity.go                    # CallerIdentity, IdentitySource interface
│   │   ├── request.go                     # AccessRequest modified (SessionToken optional)
│   │   └── errors.go                      # + ErrCategoryIdentityInvalid
│   ├── identity/
│   │   ├── caller.go                      # callerIdentitySource implementation
│   │   ├── caller_test.go                 # Identity source unit tests
│   │   ├── session_rotator.go             # Ephemeral session rotation goroutine
│   │   └── session_rotator_test.go        # Session rotation unit tests
│   ├── client/
│   │   └── session/
│   │       └── client.go                  # + CreateSession(), ResolveKey() methods
│   ├── service/
│   │   ├── broker.go                      # + identity-aware access flow for MCP mode
│   │   └── broker_test.go                 # + identity-aware access tests
│   └── transport/
│       └── mcp/
│           ├── server.go                  # Simplified tool: only path parameter
│           └── server_test.go             # Updated MCP tool tests

cmd/
└── secret-broker/
    ├── main.go                            # + --caller-identity flag, identity source wiring
    └── config.go                          # + identity config section

pkg/
└── secret/
    ├── session_context.go                 # SessionContext type, context key, helpers
    └── session_context_test.go            # SessionContext context round-trip tests

tests/
└── system/
    ├── apikey_helpers_test.go             # Shared API key test helpers
    ├── us1_identity_mcp_test.go           # US-1: MCP with pre-bound API key
    ├── us2_identity_simplified_test.go    # US-2: Simplified MCP tool (path only)
    ├── us3_identity_admin_test.go         # US-3: API key CRUD lifecycle
    ├── us4_identity_audit_test.go         # US-4: Comprehensive audit trail
    ├── us5_identity_security_test.go      # US-5: Key security at rest and in transit
    ├── us6_identity_rotation_test.go      # US-6: Ephemeral session rotation
    └── broker_helpers_test.go             # + extended for identity-aware broker env
```

**Structure Decision**: Cross-service feature following the established pattern.
Session-manager gains new domain entities, repository, service, and transport
files within the existing package structure. The broker gains a new `identity/`
package for the caller identity source — a meaningful seam between key
resolution/session management and the access flow. `pkg/secret` gains a pure
value type. No new microservices or external dependencies.

## Requirement Traceability

| Req    | Component                                            | Design Element                                                              |
|--------|------------------------------------------------------|-----------------------------------------------------------------------------|
| FR-001 | `broker/identity/caller.go`                          | Resolves API key at startup, caches identity in memory                      |
| FR-002 | `cmd/secret-broker/main.go`                          | `--caller-identity` flag + `AGENTKEEPER_CALLER_IDENTITY` env; env wins      |
| FR-003 | `cmd/secret-broker/main.go`                          | MCP mode requires identity; exits with error if missing                     |
| FR-004 | `broker/identity/caller.go`                          | Resolve at startup → cache → periodic re-validation                        |
| FR-005 | `cmd/secret-broker/main.go`                          | Resolve failure at startup → `os.Exit(1)` with clear error                 |
| FR-006 | `broker/identity/caller.go`                          | Background ticker at configurable interval; degraded state on failure       |
| FR-007 | `session/service/apikey_service.go`, `transport/http` | Create (plaintext once), List (metadata only), Revoke (immediate)          |
| FR-008 | `session/service/apikey_service.go`                  | `CountActiveByClientID()` check before create; configurable limit          |
| FR-009 | `session/service/apikey_service.go`                  | Registry client check before create; reject if client inactive             |
| FR-010 | `session/service/apikey_service.go`, `domain/apikey.go`| Optional `expires_at`; resolve checks expiry                             |
| FR-011 | `broker/transport/mcp/server.go`                     | Tool schema has only `path`; no `session_token`                            |
| FR-012 | `broker/identity/session_rotator.go`                 | Ephemeral session creation + rotation at 80% TTL                           |
| FR-013 | `broker/service/broker.go`, `pkg/secret/session_context.go` | SessionContext in context.Context for every provider call            |
| FR-014 | `broker/identity/session_rotator.go`                 | Continue with current session on rotation failure; degrade on expiry        |
| FR-015 | `session/service/apikey_service.go`                  | SHA-256 hash stored; raw key returned once at create                       |
| FR-016 | `session/service/apikey_service.go`, `domain/apikey.go` | First 8 hex chars stored as `key_prefix`                                |
| FR-017 | `broker/identity/caller.go`                          | Redacted key in all zap log fields                                         |
| FR-018 | `session/service/apikey_service.go`                  | Resolve returns same error for not-found, revoked, expired                 |
| FR-019 | `session/service/apikey_service.go`, `broker/identity/caller.go` | 5 new audit event types emitted at correct lifecycle points    |
| FR-020 | `broker/service/broker.go`                           | Audit events include key prefix + client ID                                |
| FR-021 | `broker/service/broker.go`                           | Ephemeral session ID in all MCP access audit events                        |
| FR-022 | All audit emitters                                   | Raw key never appears; only prefix and key ID                              |
| FR-023 | All new code                                         | All errors handled explicitly per constitution §V                          |
| FR-024 | All new code                                         | OTel metrics, traces, and zap logs on all new operations                   |
| FR-025 | Architecture                                         | Domain/service/transport/infrastructure layers clearly separated           |

## Board Decision Compliance

| Decision                          | Requirement | Implementation                                                           |
|-----------------------------------|-------------|--------------------------------------------------------------------------|
| `--caller-identity` naming        | FR-001/002  | CLI flag `--caller-identity`, env var `AGENTKEEPER_CALLER_IDENTITY`      |
| No backward compat for MCP tool   | FR-011      | `session_token` param removed; only `path` remains                       |
| Max 5 keys/client configurable    | FR-008      | `api_keys.max_per_client` config (default 5)                             |
| Audit tracks both identities      | FR-020      | Key prefix + key ID + client ID in all audit events                      |
| Ephemeral session rotation        | FR-012      | Session rotator with configurable TTL (default 5m)                       |
| README with Mermaid diagrams      | Delivery    | Phase 12 includes README update                                          |

## User Story Coverage

| Story | Description                              | Unit Tests                                                    | System Test                                                              |
|-------|------------------------------------------|---------------------------------------------------------------|--------------------------------------------------------------------------|
| US-1  | MCP with pre-bound API key               | Identity source tests, MCP handler tests                      | TC: create client + key → start broker MCP → verify identity resolves    |
| US-2  | Simplified MCP tool (path only)          | MCP tool tests (no session_token), broker access with identity| TC: call tool with only path → verify correct secret returned            |
| US-3  | API key CRUD lifecycle                   | Service tests, handler tests, repo tests                      | TC: create/list/revoke keys, verify limits, verify resolve after revoke  |
| US-4  | Comprehensive audit trail                | Audit event emission tests for all 5 event types              | TC: full lifecycle → verify all audit events with correct fields         |
| US-5  | Key security at rest and in transit      | SHA-256 storage tests, redaction tests, error uniformity tests| TC: verify DB stores hash not key, logs redacted, errors identical       |
| US-6  | Ephemeral session rotation               | Session rotator tests, degraded state tests                   | TC: short TTL → verify rotation → verify different session IDs in audit  |

## Implementation Order (TDD)

The implementation follows test-first order per Constitution §I. Each phase
writes failing tests first, then implementation to make them pass.

### Phase 1: Session-Manager — API Key Domain Types

1. Define `APIKeyStatus` type (string enum: `active`, `revoked`) with constants
2. Define `APIKey` entity struct: ID, ClientID, KeyHash, KeyPrefix, Status,
   CreatedAt, ExpiresAt, RevokedAt, LastValidatedAt
3. Define `APIKey.Validate()` method — check non-zero ID, non-zero ClientID,
   key hash length 64, prefix length 8, valid status, expiry after creation
4. Define `ResolvedIdentity` struct: ClientID, ClientStatus, KeyID, KeyPrefix
5. Define `APIKeyService` interface: `Create`, `List`, `Revoke`, `Resolve`
6. Define `APIKeyRepository` interface: `Create`, `GetByKeyHash`, `ListByClientID`,
   `Revoke`, `CountActiveByClientID`, `UpdateLastValidated`
7. Add domain errors: `ErrKeyLimitReached`, `ErrKeyNotFound`, `ErrKeyRevoked`
8. Write unit tests for `APIKey.Validate()`:
   - Valid API key → no error
   - Zero client ID → validation error
   - Wrong key hash length → validation error
   - Wrong prefix length → validation error
   - Invalid status → validation error
   - ExpiresAt before CreatedAt → validation error

### Phase 2: Session-Manager — API Key Repository

1. Create migration `002_api_keys.up.sql` and `002_api_keys.down.sql`
2. Write unit tests for `APIKeyRepository` with Testcontainers PostgreSQL:
   - `Create()` → persists key, retrievable by hash
   - `GetByKeyHash()` → returns key for existing hash, `ErrKeyNotFound` for missing
   - `ListByClientID()` → returns all keys for client, empty for unknown client
   - `Revoke()` → sets status to revoked and revoked_at, returns error for missing
   - `CountActiveByClientID()` → correct count, excludes revoked
   - `UpdateLastValidated()` → updates timestamp
   - Expired key: `GetByKeyHash()` returns the key (service layer checks expiry)
3. Implement `postgres/apikey_repo.go`

### Phase 3: Session-Manager — API Key Service

1. Write unit tests for `APIKeyService` with mock repo, registry client, and audit emitter:
   - **Create happy path**: registry returns active client → count < limit → key generated
     → SHA-256 hash stored → prefix extracted → repo.Create called → audit emitted →
     plaintext key returned
   - **Create with expiry**: optional expires_at set → persisted correctly
   - **Create client not found**: registry returns error → `ErrNotFound`
   - **Create client inactive**: registry returns non-active → `ErrClientNotActive`
   - **Create limit reached**: count >= max → `ErrKeyLimitReached`
   - **List**: repo.ListByClientID called → keys returned (no key material)
   - **Revoke happy path**: repo.Revoke called → audit emitted
   - **Revoke not found**: repo returns error → `ErrKeyNotFound`
   - **Revoke already revoked**: repo returns key with revoked status → `ErrKeyRevoked`
   - **Resolve happy path**: extract prefix → SHA-256 hash → repo.GetByKeyHash →
     check status active → check not expired → registry.GetClient → return ResolvedIdentity →
     update last_validated_at → audit emitted
   - **Resolve not found**: repo returns `ErrKeyNotFound` → same error (FR-018)
   - **Resolve revoked**: key status revoked → same error as not-found (FR-018)
   - **Resolve expired**: key past expires_at → same error as not-found (FR-018)
   - **Resolve client inactive**: registry returns inactive → error
   - Key prefix correctness: verify first 8 hex chars after `agk_` prefix
   - SHA-256 hash correctness: verify deterministic hash
2. Implement `service/apikey_service.go`:
   - Constructor: `NewAPIKeyService(repo, registryClient, auditEmitter, maxKeysPerClient, logger, tracer, meter)`
   - `Create()`: validate client → check limit → generate 32 random bytes → hex encode
     → prepend `agk_` → extract prefix (chars 4–12) → SHA-256 hash hex body → persist → audit → return
   - `List()`: delegate to repo
   - `Revoke()`: load key → check not already revoked → repo.Revoke → audit
   - `Resolve()`: strip `agk_` prefix → SHA-256 hash → repo.GetByKeyHash → check active
     → check not expired → registry.GetClient → update last_validated_at → audit → return

### Phase 4: Session-Manager — API Key HTTP Transport

1. Write unit tests for API key handlers with mock `APIKeyService`:
   - **POST /v1/api-keys**: valid request → 201 with key; missing client_id → 400;
     client not found → 404; client inactive → 422; limit reached → 409
   - **GET /v1/api-keys**: with client_id → 200 with key list; missing client_id → 400
   - **DELETE /v1/api-keys/{keyId}**: valid → 204; not found → 404; already revoked → 409
   - **POST /v1/api-keys/resolve**: valid key → 200 with resolved identity;
     missing key → 400; not found/revoked/expired → 404 (identical response for all)
   - Verify no key material in list responses
   - Verify resolve error uniformity (FR-018)
2. Implement `transport/http/apikey_handler.go`:
   - `CreateAPIKey(w, r)`, `ListAPIKeys(w, r)`, `RevokeAPIKey(w, r)`, `ResolveAPIKey(w, r)`
3. Update `transport/http/routes.go` to register new routes

### Phase 5: pkg/secret — SessionContext

1. Write unit tests for `SessionContext` context round-trip:
   - Store SessionContext in context → retrieve → fields match
   - Empty context → returns zero SessionContext, false
2. Implement `pkg/secret/session_context.go`:
   - `SessionContext` struct: ClientID, SessionID, CorrelationID
   - `contextKey` type (unexported)
   - `WithSessionContext(ctx, sc) context.Context`
   - `SessionContextFromContext(ctx) (SessionContext, bool)`

### Phase 6: Broker — Identity Domain Types

1. Define `CallerIdentity` struct: ClientID, KeyID, KeyPrefix, ResolvedAt
2. Define `IdentitySource` interface: `CurrentSession() (secret.SessionContext, error)`,
   `CallerIdentity() CallerIdentity`, `Close() error`
3. Add `ErrCategoryIdentityInvalid` error category to broker domain errors
4. Add `identity_invalid` to the error category → HTTP status mapping (503)
5. Write unit tests for new error category mapping

### Phase 7: Broker — Session Client Extensions

1. Write unit tests for new session client methods with `httptest`:
   - `CreateSession(ctx, clientID, secret)` → calls POST `/v1/sessions` → returns session + token
   - `ResolveKey(ctx, rawKey)` → calls POST `/v1/api-keys/resolve` → returns `ResolvedIdentity`
   - Error cases: session-manager unavailable, invalid key, timeout
2. Implement extensions to `client/session/client.go`:
   - `CreateSession()`: POST to `/v1/sessions` with client credentials
   - `ResolveKey()`: POST to `/v1/api-keys/resolve` with raw key

### Phase 8: Broker — Identity Source

1. Write unit tests for `callerIdentitySource`:
   - **Construction**: resolves key → creates ephemeral session → starts re-validation
   - **CurrentSession()**: returns current SessionContext with correct fields
   - **CallerIdentity()**: returns cached CallerIdentity
   - **Re-validation success**: key still valid → no state change
   - **Re-validation failure (key revoked)**: degraded state → CurrentSession returns error
   - **Recovery from degraded**: re-validation succeeds after failure → recovers
   - **Close()**: stops goroutines cleanly
2. Write unit tests for `sessionRotator`:
   - **Rotation at threshold**: rotates session at 80% TTL
   - **Rotation failure**: continues with current session, logs warning
   - **Rotation failure + expiry**: enters degraded state
   - **Concurrent access**: multiple `CurrentSession()` calls during rotation → safe
   - **Close**: stops rotation goroutine
3. Implement `identity/caller.go`:
   - `NewCallerIdentitySource(rawKey, sessionClient, credentialSecret, cfg, logger, tracer, meter)` → error
   - Startup: resolve key → create session → start background goroutines
   - `CurrentSession()`: RLock → read current session → RUnlock → return
   - `CallerIdentity()`: return cached identity (immutable after construction)
   - `Close()`: cancel context → wait for goroutines
4. Implement `identity/session_rotator.go`:
   - Background goroutine with ticker at `TTL * rotationThreshold`
   - On tick: create new session → WLock → swap → WUnlock
   - On failure: log warning, keep current session
   - On expiry with no valid session: set degraded flag

### Phase 9: Broker — MCP Tool Simplification and Access Flow

1. Write unit tests for simplified MCP tool:
   - Valid `path` → success (no session_token required)
   - Missing `path` → JSON-RPC -32602
   - `session_token` parameter NOT in tool schema
   - Service returns `identity_invalid` → tool error with correct category
   - Audit events include `auth_method: "caller_identity"`, key prefix, session ID
2. Update `transport/mcp/server.go`:
   - Remove `session_token` from tool schema
   - Tool handler receives `path` only
   - Build `AccessRequest` using identity source's `CurrentSession()` instead of token
   - New: inject `auth_method`, `key_prefix`, `key_id`, `session_id` into context metadata
3. Write unit tests for identity-aware broker access:
   - MCP mode with identity: no session validation via HTTP → uses identity's session
   - MCP mode with degraded identity → `identity_invalid` error
   - HTTP mode: unchanged behavior (per-request token validation)
   - SessionContext populated in context for provider calls
4. Update `service/broker.go`:
   - In MCP mode, the access flow skips external session validation and uses the
     identity source's session context directly
   - Pass `SessionContext` via `secret.WithSessionContext(ctx, sc)` before provider call
   - Emit audit events with key prefix, key ID, session ID, and `auth_method: "caller_identity"`

### Phase 10: Broker — Configuration and Wiring

1. Add `--caller-identity` flag to cobra command
2. Add `AGENTKEEPER_CALLER_IDENTITY` env var support (env takes precedence)
3. Add `identity` section to viper config defaults
4. Update `run()` in `main.go`:
   - MCP mode: require caller identity, resolve key, create identity source
   - Wire identity source into broker service
   - Pass identity source to MCP transport
   - HTTP mode: identity source is nil (existing flow unchanged)
5. Log warning when CLI flag used (not env var) about `/proc` exposure
6. Update Kustomize configmap with new config keys
7. Update Kustomize deployment with `AGENTKEEPER_CALLER_IDENTITY` env from Secret

### Phase 11: System Tests

1. **US-1 system test** (`us1_identity_mcp_test.go`):
   Start session-manager (PostgreSQL), client-admin (PostgreSQL), secret-provider,
   broker in MCP mode. Create client → create API key → start broker with key →
   verify broker resolves identity. Start with invalid key → verify exit error.
   Start without key in MCP mode → verify exit error. Start with revoked key →
   verify exit error. All error messages identical (FR-018).

2. **US-2 system test** (`us2_identity_simplified_test.go`):
   Full stack with broker in MCP mode. Call `agentkeeper_secret_get` with only
   `path` → verify correct secret returned. Verify tool schema has no
   `session_token` parameter. Call with unauthorized path → verify denial.
   Revoke identity key → verify broker enters degraded state and rejects calls.

3. **US-3 system test** (`us3_identity_admin_test.go`):
   Start session-manager. Create client. Create API key → verify plaintext returned
   once. List keys → verify metadata only (no key material). Use key to resolve →
   verify correct client. Revoke key → verify no longer resolves. Create keys up
   to limit (5) → verify next creation fails. Verify revoked keys don't count
   against limit. Test optional expiry.

4. **US-4 system test** (`us4_identity_audit_test.go`):
   Full stack. Create key → verify `apikey.created` event (key prefix, no raw key).
   Start broker → verify `mcp.identity.resolved` event. Access secret → verify
   `secret.access` event with `auth_method`, key prefix, key ID, client ID,
   session ID. Revoke key → verify `apikey.revoked` event. Start with invalid key
   → verify `mcp.identity.failed` event. Verify no raw key in any event.

5. **US-5 system test** (`us5_identity_security_test.go`):
   Start session-manager. Create key → query DB directly → verify only hash
   stored. Start broker with key → capture structured logs → verify key redacted
   (prefix + masking). Resolve non-existent key → capture error. Resolve revoked
   key → capture error. Compare errors → must be identical (SC-007).

6. **US-6 system test** (`us6_identity_rotation_test.go`):
   Full stack with short session TTL (e.g., 10s for test). Create key → start
   broker. Access secret → record session ID from audit. Wait for rotation.
   Access again → record new session ID. Verify different session IDs (SC-005).
   Stop session-manager during rotation → verify broker continues with existing
   session. Wait for session expiry with session-manager down → verify degraded
   state.

### Phase 12: Build, Quality, and Documentation

1. Update `Makefile` if needed for new test patterns
2. Update session-manager Kustomize configmap with `api_keys.max_per_client`
3. Update broker Kustomize configmap with identity config section
4. Update broker Kustomize deployment with `AGENTKEEPER_CALLER_IDENTITY` Secret ref
5. Update project README with:
   - Mermaid diagram: API key lifecycle (create → resolve → use → revoke)
   - Mermaid diagram: MCP mode startup flow (key resolution → session creation → serve)
   - Mermaid diagram: Ephemeral session rotation timeline
   - Updated architecture overview showing caller identity flow
6. Verify all make targets pass:
   - `make fmt` — zero formatting issues
   - `make lint` — zero lint issues
   - `make test-unit` — all unit tests pass
   - `make test-system` — all system tests pass
   - `make vulncheck` — zero vulnerabilities
7. Cross-reference implementation against all 25 functional requirements
8. Cross-reference implementation against all 8 success criteria

## Observability Design

### Structured Logs (zap)

| Event Name                       | Level | When                                              |
|----------------------------------|-------|----------------------------------------------------|
| `apikey.created`                 | Info  | API key created for client                         |
| `apikey.revoked`                 | Info  | API key revoked                                    |
| `apikey.resolve.success`         | Info  | Key resolved to client identity                    |
| `apikey.resolve.failed`          | Warn  | Key resolution failed (not found/revoked/expired)  |
| `identity.startup.resolved`      | Info  | Broker resolved caller identity at startup         |
| `identity.startup.failed`        | Error | Broker failed to resolve identity at startup       |
| `identity.revalidation.success`  | Debug | Periodic re-validation succeeded                   |
| `identity.revalidation.failed`   | Warn  | Re-validation failed — entering degraded state     |
| `identity.revalidation.recovered`| Info  | Re-validation recovered from degraded state        |
| `identity.session.created`       | Info  | Ephemeral session created                          |
| `identity.session.rotated`       | Info  | Ephemeral session rotated                          |
| `identity.session.rotation_failed`| Warn | Session rotation failed — using existing session   |
| `identity.session.expired`       | Error | Session expired — entering degraded state          |
| `identity.cli_flag_warning`      | Warn  | Key provided via CLI flag (suggest env var)         |
| `broker.access.caller_identity`  | Info  | MCP access using caller identity auth method       |

### Metrics (OpenTelemetry)

| Metric Name                              | Type      | Labels                                |
|------------------------------------------|-----------|---------------------------------------|
| `apikey_operations_total`                | Counter   | operation (create/revoke/resolve/list), result (success/error) |
| `apikey_resolve_duration_seconds`        | Histogram | —                                     |
| `apikey_active_count`                    | Gauge     | (updated on create/revoke)            |
| `identity_revalidation_total`            | Counter   | result (success/failed)               |
| `identity_session_rotation_total`        | Counter   | result (success/failed)               |
| `identity_degraded_state`                | Gauge     | (1 = degraded, 0 = healthy)           |

### Trace Spans (OpenTelemetry)

| Span Name                  | Parent           | Attributes                                |
|----------------------------|------------------|-------------------------------------------|
| `apikey.create`            | HTTP request     | client_id, key_prefix                     |
| `apikey.resolve`           | HTTP request     | key_prefix (from raw key)                 |
| `apikey.revoke`            | HTTP request     | key_id, key_prefix                        |
| `identity.resolve`         | startup          | key_prefix                                |
| `identity.revalidate`      | background       | key_prefix, result                        |
| `identity.session.create`  | startup/rotation | client_id, session_id                     |
| `broker.access`            | MCP request      | + auth_method, key_prefix, session_id     |

### Audit Events

| Event Type               | When                           | Key Fields                                          |
|--------------------------|--------------------------------|-----------------------------------------------------|
| `apikey.created`         | API key created                | key_id, client_id, key_prefix (never raw key)       |
| `apikey.revoked`         | API key revoked                | key_id, client_id, key_prefix                       |
| `mcp.identity.resolved`  | Broker resolves key at startup | key_prefix, client_id, key_id                       |
| `mcp.identity.failed`    | Broker fails to resolve key    | key_prefix only (no client_id — unknown)            |
| `mcp.identity.revoked`   | Re-validation detects revocation| key_prefix, client_id, key_id                      |
| `secret.access`          | MCP secret access (success)    | + auth_method, key_prefix, key_id, session_id       |

## Edge Case Coverage

| Edge Case (from spec)                              | Design Decision                                                                                         | Test Coverage |
|----------------------------------------------------|---------------------------------------------------------------------------------------------------------|---------------|
| Key revoked between re-validations                 | Broker serves with cached identity until next re-validation cycle (bounded by interval, default 60s)    | US-1 system test: revoke key → verify rejection within interval |
| Session-manager unreachable at startup             | Broker exits with non-zero code and clear error. No degraded startup — resolution is mandatory.         | US-1 system test: start without session-manager |
| Multiple keys for same client                      | Each key independently resolves to same client. Revoking one doesn't affect others.                     | US-3 system test: create multiple keys, revoke one, verify others work |
| Per-client key limit reached                       | Creation fails with clear error. Revoked keys don't count against limit.                                | US-3 system test: create up to limit, revoke one, create another |
| CLI flag /proc exposure                            | Broker logs warning suggesting env var alternative. No enforcement — operator's responsibility.          | US-5 system test: verify warning in logs when CLI flag used |
| In-flight request during session rotation          | Request completes with old session. Old session expires naturally. Audit reflects request-time session.  | US-6 system test: concurrent access during rotation |
| Resolve endpoint high volume                       | Rate limiting deferred (per spec). SHA-256 indexed lookup — performance scales with DB.                 | No specific test (deferred) |

## Cross-Reference: Spec Success Criteria

| SC    | Verification Method                                                                               |
|-------|---------------------------------------------------------------------------------------------------|
| SC-001| US-2 system test: operator starts MCP with key → agent retrieves secret with only path parameter  |
| SC-002| US-4 system test: 100% of lifecycle events produce audit events with key prefix + client ID       |
| SC-003| US-5 system test: DB query shows hash, log capture shows redaction, no raw key anywhere           |
| SC-004| US-1 system test: revoke key → measure time to rejection ≤ re-validation interval                 |
| SC-005| US-6 system test: access before and after rotation → different session IDs in audit               |
| SC-006| US-3 system test: create keys to limit → verify rejection error                                   |
| SC-007| US-5 system test: compare error responses for non-existent vs revoked keys → identical            |
| SC-008| All 6 US-* system test files provide end-to-end Testcontainers coverage per user story            |

## Quality Review QR2 Remediation

Quality Reviewer QR2 ([AGE-270](/AGE/issues/AGE-270)) confirmed QR1-H1
(credential secret) resolved, but found 1 remaining Critical finding:
3 commits still missing the `#ai-powered` tag in their subject line.

### QR2-C1: Missing #ai-powered Tag in 3 Commits (Critical)

**Problem:** 3 commits on the feature branch are missing the mandatory
`#ai-powered` tag in their subject line after the QR1 filter-branch pass
(Phase 12, T093):

1. `0bed90c` — `fix(007-caller-identity): re-plan tasks.md + plan.md for 3
   quality review QR1 findings` — Phase 12 re-plan commit, created after the
   T093 filter-branch and never processed
2. `5044ea5` — `docs(007-caller-identity): add LLD for MCP client identity via
   opaque API key` — type was fixed `plan` → `docs` by T093 filter, but the
   `#ai-powered` tag was not inserted
3. `f0962ec` — `docs(007-caller-identity): add feature specification for MCP
   client identity via opaque API key` — type was fixed `spec` → `docs` by T093
   filter, but the `#ai-powered` tag was not inserted

**Root cause:** The QR1 filter-branch script (T093) correctly fixed commit types
(`plan(` → `docs(`, `spec(` → `docs(`) and appended missing `Co-Authored-By`
trailers, but the `#ai-powered` tag insertion logic failed for commits whose
type was rewritten (the rewrite changed the subject before the tag insertion
pattern matched). Commit `0bed90c` was created after the filter-branch and was
never processed at all.

**Fix:** Single `git filter-branch --msg-filter` pass on `main..HEAD` to insert
`#ai-powered ` after `): ` in commit subjects where the tag is absent.
Co-Authored-By trailers are already correct — no body changes needed. This is a
targeted rewrite affecting only the 3 commit messages; all other commits already
have the tag and will pass through unchanged (though hashes change due to parent
chain updates). Force-push required afterward.

**Risk:** Same as QR1-C1+C2 — force push required. No other agents should have
pending work on this branch. Coordinate with Task Owner before executing.

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ TDD order explicit in each phase. Each user story has
  both unit tests and a dedicated system test. Implementation phases are
  ordered: domain → repo → service → transport → identity → system tests.

- **§II Simple Design**: ✅ No unnecessary abstractions. SHA-256 for key hashing
  (not bcrypt — justified in research.md R1). Single goroutine for session
  rotation (not channels/workers — justified in research.md R3). SessionContext
  via context.Context (not interface changes — simplest approach). No new
  microservice — API key endpoints in existing session-manager.

- **§III Layer Boundaries**: ✅ Session-manager: domain/service/infrastructure/transport.
  Broker: domain/identity/service/transport/application. pkg/secret: pure value type.
  Business rules in service layers only.

- **§IV Interface-Driven**: ✅ Three new interfaces at meaningful seams:
  `APIKeyService`, `APIKeyRepository`, `IdentitySource`. Each exists for
  testability or substitution. No speculative interfaces.

- **§V Security/Errors/Observability**: ✅ SHA-256 hashing, key redaction,
  error uniformity (FR-018), explicit error handling, 5 new audit events,
  15 new log events, 6 new metrics, 7 new trace spans. No silent failures.

## Code Review R2 Remediation

Code Reviewer R2 confirmed R1 findings resolved but identified 7 new findings
(1 High, 3 Medium, 3 Low). All must be fixed per the zero-tolerance policy.

### R2-H1: Resolve() Error Propagation (High)

**Problem:** `Resolve()` in `apikey_service.go` collapses ALL `repo.GetByKeyHash`
errors (including infrastructure/DB failures) into `domain.ErrKeyNotFound`.
FR-018 requires identical errors for key states (not-found/revoked/expired), but
infrastructure errors must propagate as 500 not 404.

**Root cause:** The `GetByKeyHash` repository method returns `domain.ErrKeyNotFound`
for missing rows, but wraps infrastructure errors differently (e.g.,
`fmt.Errorf("select api key by hash: %w", err)`). The service blanket-maps all
errors to `ErrKeyNotFound`.

**Fix:** In `Resolve()`, after `repo.GetByKeyHash` returns an error, check
`errors.Is(err, domain.ErrKeyNotFound)` — only that case returns `ErrKeyNotFound`.
All other errors propagate unchanged (infrastructure errors → 500 at transport).

### R2-M1: US4 Failed Identity Audit Event Test (Medium)

**Problem:** `TestUS4_IdentityFailed_AuditEvent` never triggers a failed
identity resolution. It calls `setupBrokerIdentityMCPTestEnv` which creates a
valid environment, so `mcp.identity.failed` is never emitted.

**Fix:** Attempt to create a `CallerIdentitySource` with an invalid API key
(or against a session-manager that will reject the key). Assert the
`mcp.identity.failed` audit event is present in the audit directory with correct
fields (key_prefix, no raw key material).

### R2-M2: US5 Missing Log Capture / Redaction Assertions (Medium)

**Problem:** US5 system test has no log capture or redaction assertions.
SC-003 requires "log capture shows redaction, no raw key anywhere" but the
existing tests only verify DB hash storage and error uniformity.

**Fix:** Add a system test that starts the broker with a known API key,
captures structured log output (via a zap test observer or log file), and
verifies: (1) key prefix appears in log fields, (2) raw key material never
appears in any log entry.

### R2-M3: US2 Missing Audit Event Assertions (Medium)

**Problem:** US2 system tests verify functional behavior but have no audit
event assertions for authorized or unauthorized access.

**Fix:** Add audit event assertions to existing US2 tests. After successful
secret access, verify `secret.access` event exists with `auth_method:
"caller_identity"` and expected identity fields. After unauthorized path
denial, verify the corresponding denial audit event.

### R2-L1: Discarded json.Marshal Errors in MCP Server (Low)

**Problem:** Five `json.Marshal` calls in `server.go` (lines 67, 80, 114,
126, 138) discard errors with `data, _ := json.Marshal(...)`.

**Fix:** Handle marshal errors — log the marshal failure and return a static
fallback error string. This ensures infrastructure failures in JSON encoding
are visible in observability and the client still receives a valid response.

### R2-L2: Discarded OTel Metric Registration Errors (Low)

**Problem:** `caller.go` lines 116 and 119 assign OTel metric registration
errors to `_`. If registration fails, the metrics silently won't work.

**Fix:** Log registration errors at Warn level. Continue operation since
metrics are non-critical, but log the failure so operators can diagnose
missing metrics in dashboards.

### R2-L3: Missing recover() in Background Goroutines (Low)

**Problem:** `revalidationLoop` (caller.go) and `rotationLoop`
(session_rotator.go) have no `recover()` — a panic in either goroutine
kills the process.

**Fix:** Add `defer func() { if r := recover()... }` at the top of both
loop functions. Log the panic at Error level with stack trace, then mark
the identity source as degraded rather than crashing the process.

## Quality Review QR1 Remediation

Quality Reviewer QR1 found 3 findings (2 Critical, 1 High). All must be
fixed per the zero-tolerance policy before PR submission.

### QR1-C1: Missing Co-Authored-By Trailer (Critical)

**Problem:** 5 commits on the feature branch are missing the mandatory
`Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer. Commits:
`ebeddbc`, `7181742`, `418d4de`, `e85cf82`, `dc5e1e7`.

**Root cause:** These commits were created before the Co-Authored-By
policy was enforced on this branch. The Software Engineer omitted the
trailer from early implementation phases.

**Fix:** Use `git filter-branch --msg-filter` to append the trailer to
all commits on the branch that lack it. A single filter pass handles all
5 commits. Match on absence of `Co-Authored-By: Paperclip` in the
message body and append the trailer line when missing.

### QR1-C2: Invalid Commit Message Format (Critical)

**Problem:** 5 commits violate the commit message convention — either
missing the `#ai-powered` tag or using an invalid conventional commit
type (`plan`, `spec`). Commits: `1a71958`, `8396cbd`, `08ec3cc`,
`71d27a3`, `ff7f1c8`.

**Root cause:** Early pipeline commits (spec generation, plan generation,
task generation) used non-standard types `spec(...)` and `plan(...)`
instead of `docs(...)`. Some re-plan commits omitted the `#ai-powered`
tag.

**Fix:** Use the same `git filter-branch --msg-filter` pass (combined
with C1) to:
1. Replace `plan(` with `docs(` and `spec(` with `docs(` in subject lines
2. Insert `#ai-powered` tag after `): ` where missing on conventional
   commit subjects

### QR1-C1+C2: Combined Rebase Strategy

Both C1 and C2 require commit message rewriting across the entire branch.
A single `git filter-branch --msg-filter` invocation handles both in one
atomic pass:

1. For each commit, read the message
2. Fix the subject line: replace invalid types, ensure `#ai-powered` tag
3. Fix the body: ensure `Co-Authored-By: Paperclip <noreply@paperclip.ing>`
   trailer is present
4. Output the corrected message

This rewrites all 20 branch commits (even unchanged commits get new
hashes due to parent chain updates). The backup ref is at
`refs/original/refs/heads/007-caller-identity`.

**Risk:** Force push required after filter-branch. No other agents should
have pending work on this branch. Coordinate with Task Owner before
executing.

### QR1-H1: Empty Credential Secret in MCP Startup (High)

**Problem:** `cmd/secret-broker/main.go:157` passes empty string `""` as
the `credentialSecret` parameter to `NewCallerIdentitySource`. In
production, session-manager rejects empty secrets during session creation,
so the broker would fail to start in MCP mode. System tests pass only
because test helpers (`broker_helpers_test.go`) provision real credentials
and pass them through the test environment.

**Root cause:** The credential secret configuration was omitted from the
identity config struct. The `credentialSecret` parameter was left as a
placeholder empty string during initial implementation (Phase 4, T031).

**Fix:**
1. Add `CredentialSecret string` field to `IdentityConfig` in
   `cmd/secret-broker/config.go` with mapstructure tag
   `credential_secret`
2. Viper's `AutomaticEnv()` with prefix `AGENTKEEPER` and key replacer
   `"." → "_"` means `identity.credential_secret` automatically maps to
   env var `AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET` — no extra binding
   needed
3. In `main.go` MCP startup, replace the `""` literal with
   `cfg.Identity.CredentialSecret`
4. Add startup validation: if MCP mode and credential secret is empty,
   exit with a clear error message (similar to the existing caller
   identity validation)
5. No test helper changes needed — system tests already pass real
   credentials through the session-manager API directly
