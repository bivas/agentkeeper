# Tasks: MCP Client Identity via Opaque API Key

**Input**: Design documents from `/specs/007-caller-identity/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Tests are REQUIRED. Every user story MUST include unit or contract tests written
first and at least one Testcontainers-based system test.

**Organization**: Tasks follow the LLD's 12-phase TDD implementation order, grouped into
user-story-oriented phases for independent testing. All 6 user stories are P1 (co-equal);
phase ordering follows technical dependency, not priority.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

---

## Phase 1: Setup

**Purpose**: Database migration and shared configuration for API key support

- [x] T001 Create migration file with api_keys table, partial index on client_id (active only), and index on key_hash per data-model.md schema in `internal/session/postgres/migrations/002_api_keys.up.sql`
- [x] T002 [P] Create down migration with DROP TABLE api_keys in `internal/session/postgres/migrations/002_api_keys.down.sql`

---

## Phase 2: Foundational — Domain Types, Interfaces, and Value Types

**Purpose**: Define all domain types, interfaces, and errors that ALL user stories depend on. MUST complete before any implementation work.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Session-Manager Domain (LLD Phase 1)

- [x] T003 [P] Define APIKeyStatus type (string enum: active, revoked) with constants in `internal/session/domain/apikey.go`
- [x] T004 [P] Define APIKey entity struct (ID, ClientID, KeyHash, KeyPrefix, Status, CreatedAt, ExpiresAt, RevokedAt, LastValidatedAt) in `internal/session/domain/apikey.go`
- [x] T005 Define APIKey.Validate() method with all validation rules (non-zero IDs, hash length 64, prefix length 8, valid status, expiry after creation) in `internal/session/domain/apikey.go`
- [x] T006 [P] Write unit tests for APIKey.Validate() — valid key, zero client ID, wrong hash length, wrong prefix length, invalid status, expiry before creation — in `internal/session/domain/apikey_test.go`
- [x] T007 [P] Define ResolvedIdentity struct (ClientID, ClientStatus, KeyID, KeyPrefix) in `internal/session/domain/apikey.go`
- [x] T008 [P] Define APIKeyService interface (Create, List, Revoke, Resolve) in `internal/session/domain/apikey_service.go`
- [x] T009 [P] Define APIKeyRepository interface (Create, GetByKeyHash, ListByClientID, Revoke, CountActiveByClientID, UpdateLastValidated) in `internal/session/domain/apikey_service.go`
- [x] T010 [P] Add domain errors ErrKeyLimitReached, ErrKeyNotFound, ErrKeyRevoked to `internal/session/domain/errors.go`

### pkg/secret — SessionContext (LLD Phase 5)

- [x] T011 [P] Write unit tests for SessionContext context round-trip (store → retrieve → fields match; empty context → zero value, false) in `pkg/secret/session_context_test.go`
- [x] T012 [P] Implement SessionContext struct (ClientID, SessionID, CorrelationID), unexported contextKey type, WithSessionContext(), SessionContextFromContext() in `pkg/secret/session_context.go`

### Broker Domain Types (LLD Phase 6)

- [x] T013 [P] Define CallerIdentity struct (ClientID, KeyID, KeyPrefix, ResolvedAt) in `internal/broker/domain/identity.go`
- [x] T014 [P] Define IdentitySource interface (CurrentSession, CallerIdentity, Close) in `internal/broker/domain/identity.go`
- [x] T015 [P] Add ErrCategoryIdentityInvalid error category to `internal/broker/domain/errors.go`
- [x] T016 Write unit tests for new error category mapping (identity_invalid → 503) in `internal/broker/domain/errors_test.go`
- [x] T017 Add identity_invalid → HTTP 503 mapping in broker domain errors in `internal/broker/domain/errors.go`

**Checkpoint**: All domain types, interfaces, and value types defined. Implementation phases can begin.

---

## Phase 3: US3 — Administrator Creates and Manages API Keys (Priority: P1) 🎯

**Goal**: Platform administrators can create, list, and revoke API keys. Plaintext returned once at creation. Per-client limit enforced. Resolve endpoint maps keys to client identities with identical errors for not-found/revoked/expired (FR-018).

**Independent Test**: Create an API key → verify plaintext returned once. List → metadata only, no key material. Revoke → key no longer resolves. Hit per-client limit → creation rejected. Resolve non-existent and revoked keys → identical error responses.

### Tests for US3 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T018 [P] [US3] Write unit tests for APIKeyRepository with Testcontainers PostgreSQL — Create persists key retrievable by hash, GetByKeyHash returns key for existing and ErrKeyNotFound for missing, ListByClientID returns all keys for client and empty for unknown, Revoke sets status and revoked_at, CountActiveByClientID correct count excluding revoked, UpdateLastValidated updates timestamp, expired key returned (service checks expiry) — in `internal/session/postgres/apikey_repo_test.go`
- [x] T019 [P] [US3] Write unit tests for APIKeyService with mock repo, registry client, and audit emitter — create happy path (registry active → count < limit → key generated → SHA-256 hash → prefix → repo.Create → audit → plaintext returned), create with expiry, client not found, client inactive, limit reached, list delegates to repo, revoke happy path + audit, revoke not found, revoke already revoked, resolve happy path (prefix → SHA-256 → GetByKeyHash → check active → check not expired → registry.GetClient → update last_validated_at → audit → return), resolve not found, resolve revoked, resolve expired — same error for all three (FR-018), resolve client inactive, prefix correctness (chars 4-12 of agk_ key), SHA-256 hash determinism — in `internal/session/service/apikey_service_test.go`
- [x] T020 [P] [US3] Write unit tests for API key HTTP handlers with mock APIKeyService — POST /v1/api-keys: valid → 201 with key, missing client_id → 400, client not found → 404, client inactive → 422, limit reached → 409; GET /v1/api-keys: valid client_id → 200 with key list, missing client_id → 400; DELETE /v1/api-keys/{keyId}: valid → 204, not found → 404, already revoked → 409; POST /v1/api-keys/resolve: valid key → 200 with resolved identity, missing key → 400, not found/revoked/expired → 404 identical (FR-018); verify no key material in list responses — in `internal/session/transport/http/apikey_handler_test.go`

### Implementation for US3

- [x] T021 [US3] Implement APIKeyRepository PostgreSQL — Create, GetByKeyHash, ListByClientID, Revoke, CountActiveByClientID, UpdateLastValidated with proper SQL queries and error mapping — in `internal/session/postgres/apikey_repo.go`
- [x] T022 [US3] Implement APIKeyService — constructor (repo, registryClient, auditEmitter, maxKeysPerClient, logger, tracer, meter); Create: validate client → check limit → generate 32 random bytes → hex encode → prepend agk_ → extract prefix (chars 4-12) → SHA-256 hash hex body → persist → audit apikey.created → return plaintext; List: delegate to repo; Revoke: load key → check not already revoked → repo.Revoke → audit apikey.revoked; Resolve: strip agk_ → SHA-256 hash → GetByKeyHash → check active → check not expired → registry.GetClient → update last_validated_at → audit → return ResolvedIdentity — in `internal/session/service/apikey_service.go`
- [x] T023 [US3] Implement HTTP handlers CreateAPIKey, ListAPIKeys, RevokeAPIKey, ResolveAPIKey per contracts/session-manager-api-keys.md — in `internal/session/transport/http/apikey_handler.go`
- [x] T024 [US3] Register API key routes (POST /v1/api-keys, GET /v1/api-keys, DELETE /v1/api-keys/{keyId}, POST /v1/api-keys/resolve) in `internal/session/transport/http/routes.go`

**Checkpoint**: API key CRUD and resolve fully functional. US3 independently testable via HTTP endpoints. US5 security (SHA-256 storage, error uniformity) baked into implementation.

---

## Phase 4: US1 — Operator Configures MCP with Pre-Bound API Key (Priority: P1)

**Goal**: Broker resolves an API key at startup, caches the identity in memory, and starts the MCP server. Periodic re-validation detects revoked keys and enters degraded state.

**Independent Test**: Start broker in MCP mode with valid key → resolves identity and begins serving. Invalid key → exits with non-zero code. No key in MCP mode → exits with error. Revoke key while running → broker enters degraded state within re-validation interval. All error messages identical for not-found/revoked (FR-018).

### Tests for US1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T025 [P] [US1] Write unit tests for session client extensions (CreateSession, ResolveKey) with httptest — happy path returns session/resolved identity, session-manager unavailable → error, invalid key → error, timeout → error — in `internal/broker/client/session/client_test.go`
- [x] T026 [P] [US1] Write unit tests for callerIdentitySource — construction resolves key + creates ephemeral session + starts re-validation; CurrentSession returns correct SessionContext (ClientID, SessionID, CorrelationID); CallerIdentity returns cached CallerIdentity; re-validation success → no state change; re-validation failure (key revoked) → degraded → CurrentSession returns error; recovery from degraded when re-validation succeeds; Close stops goroutines cleanly — in `internal/broker/identity/caller_test.go`

### Implementation for US1

- [x] T027 [US1] Implement session client extensions — CreateSession(): POST /v1/sessions with client credentials → return session + token; ResolveKey(): POST /v1/api-keys/resolve with raw key → return ResolvedIdentity — in `internal/broker/client/session/client.go`
- [x] T028 [US1] Implement callerIdentitySource — NewCallerIdentitySource(rawKey, sessionClient, credentialSecret, cfg, logger, tracer, meter): resolve key → create ephemeral session → start background goroutines for re-validation; CurrentSession(): RLock → read current → RUnlock; CallerIdentity(): return cached immutable identity; Close(): cancel context → wait for goroutines — in `internal/broker/identity/caller.go`
- [x] T029 [US1] Add --caller-identity cobra flag and AGENTKEEPER_CALLER_IDENTITY env var support (env takes precedence per FR-002) in `cmd/secret-broker/main.go`
- [x] T030 [US1] Add identity config section defaults (revalidation_interval: 60s, session_ttl: 5m, session_rotation_threshold: 0.8) to viper in `cmd/secret-broker/config.go`
- [x] T031 [US1] Wire identity source into broker startup — MCP mode: require caller identity (exit if missing per FR-003), resolve key, create identity source, pass to broker service and MCP transport; HTTP mode: identity source nil, existing flow unchanged — in `cmd/secret-broker/main.go`
- [x] T032 [US1] Log warning when CLI flag used (not env var) about /proc argument visibility, suggesting AGENTKEEPER_CALLER_IDENTITY env var — in `cmd/secret-broker/main.go`

**Checkpoint**: Broker starts in MCP mode with caller identity. Key resolution, re-validation, and degraded state functional.

---

## Phase 5: US2 — AI Agent Retrieves Secret via Simplified MCP Tool (Priority: P1)

**Goal**: MCP tool schema has only `path` parameter — `session_token` removed entirely (breaking change per board directive). Agent calls tool with path only. Identity source provides authentication transparently.

**Independent Test**: Call MCP tool with valid path → secret returned. Unauthorized path → denial. Tool schema inspection shows only `path` parameter, no `session_token`.

### Tests for US2 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T033 [P] [US2] Write unit tests for simplified MCP tool — valid path → success (no session_token required), missing path → JSON-RPC -32602, session_token NOT in tool schema, identity_invalid from service → tool error with correct category — in `internal/broker/transport/mcp/server_test.go`
- [x] T034 [P] [US2] Write unit tests for identity-aware broker access — MCP mode with identity: uses identity source's session (no external HTTP token validation), MCP mode with degraded identity → identity_invalid error, HTTP mode unchanged (per-request token validation), SessionContext populated in context.Context for provider calls — in `internal/broker/service/broker_test.go`

### Implementation for US2

- [x] T035 [US2] Update MCP tool schema: remove session_token parameter, keep only path. Update tool description per contracts/mcp-tool.md. Update handler to build AccessRequest using identity source's CurrentSession() instead of token — in `internal/broker/transport/mcp/server.go`
- [x] T036 [US2] Update broker service access flow — MCP mode with identity: skip external session validation, use identity source's SessionContext directly. Pass SessionContext via secret.WithSessionContext(ctx, sc) before provider call. Emit audit with auth_method: "caller_identity" — in `internal/broker/service/broker.go`
- [x] T037 [US2] Update AccessRequest in broker domain — make SessionToken optional for MCP identity mode — in `internal/broker/domain/request.go`

**Checkpoint**: Agent calls MCP tool with only path. Identity-aware access flow operational. SessionContext passed to providers.

---

## Phase 6: US6 — Ephemeral Session Rotation for Provider Isolation (Priority: P1)

**Goal**: Broker creates ephemeral short-lived session after key resolution and auto-rotates at 80% TTL. Each request gets current session context. Rotation failure handled gracefully — continue with current session until expiry, then degrade.

**Independent Test**: Start broker → ephemeral session created. Wait for rotation interval → new session replaces old. Audit events show different session IDs across rotation boundary. Rotation failure → continue serving. Session expiry without successful rotation → degraded state.

### Tests for US6 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [x] T038 [P] [US6] Write unit tests for sessionRotator — rotation triggers at 80% TTL threshold, rotation failure continues with current session and logs warning, rotation failure + session expiry → degraded state, concurrent CurrentSession() calls during rotation are thread-safe, Close stops goroutine cleanly — in `internal/broker/identity/session_rotator_test.go`

### Implementation for US6

- [x] T039 [US6] Implement sessionRotator — background goroutine with ticker at TTL * rotationThreshold; on tick: create new session via session client → WLock → swap current session → WUnlock; on failure: log warning + keep current session; on expiry with no valid session: set degraded flag — in `internal/broker/identity/session_rotator.go`

**Checkpoint**: Ephemeral sessions rotate transparently. Degraded state on rotation failure + expiry. US6 independently verifiable.

---

## Phase 7: US4 + US5 — Audit Trail and Security Verification (Priority: P1)

**Goal**: US4: Every API key lifecycle event and MCP secret access produces audit events with caller identity (key prefix) and client identity (client ID). Raw key never appears. US5: Keys stored as SHA-256 hashes. Key redacted in all logs. Error responses identical for not-found and revoked.

**Independent Test**: US4: Perform lifecycle operations → inspect audit → all 5 event types present with correct fields, no raw key. US5: Create key → DB has only hash. Logs show redacted key. Non-existent and revoked key errors identical.

> These stories are cross-cutting concerns implemented within US1, US2, US3, and US6. This phase captures explicit verification tests and any additional audit/security wiring.

### Tests for US4 + US5 ⚠️

- [x] T040 [P] [US4] Extend APIKeyService unit tests verifying audit event emission for apikey.created and apikey.revoked events with correct fields (key_id, client_id, key_prefix — never raw key) — in `internal/session/service/apikey_service_test.go`
- [x] T041 [P] [US4] Extend broker service unit tests verifying MCP access audit events include auth_method: "caller_identity", key_prefix, key_id, session_id, correlation_id — in `internal/broker/service/broker_test.go`
- [x] T042 [P] [US5] Extend APIKeyService unit tests verifying SHA-256 hash storage (not plaintext), prefix extraction correctness (chars 4-12 of agk_ prefixed key), and resolve error uniformity (same error for not-found, revoked, expired per FR-018) — in `internal/session/service/apikey_service_test.go`
- [x] T043 [P] [US5] Extend identity source unit tests verifying key redaction in zap log fields — structured logs show prefix + masking characters, never raw key material — in `internal/broker/identity/caller_test.go`

### Implementation for US4 + US5

- [x] T044 [US4] Ensure audit event emission in identity source: mcp.identity.resolved on successful startup resolution, mcp.identity.failed on failed resolution, mcp.identity.revoked when re-validation detects key revocation — in `internal/broker/identity/caller.go`
- [x] T045 [US4] Ensure MCP access audit events include auth_method, key_prefix, key_id, session_id metadata in context — in `internal/broker/service/broker.go`
- [x] T046 [US5] Ensure key is redacted in all zap log fields throughout identity source (prefix + masking pattern, never raw key) — in `internal/broker/identity/caller.go`

**Checkpoint**: All audit events emit with correct fields. No raw key in any output. Error uniformity verified. US4 and US5 independently testable.

---

## Phase 8: System Tests (LLD Phase 11)

**Purpose**: End-to-end Testcontainers tests per user story. Validates full stack integration across all services.

- [x] T047 [P] Create shared API key test helpers (key creation, client setup, broker MCP startup with identity) in `tests/system/apikey_helpers_test.go`
- [x] T048 [P] Extend broker test helpers for identity-aware broker environment (MCP mode with caller identity) in `tests/system/broker_helpers_test.go`
- [x] T049 [P] [US1] Write system test: start session-manager + client-admin + secret-provider + broker; create client → create API key → start broker MCP with key → verify identity resolves; start with invalid key → verify exit error; start without key in MCP mode → verify exit error; start with revoked key → verify exit error; all error messages identical (FR-018) — in `tests/system/us1_identity_mcp_test.go`
- [x] T050 [P] [US2] Write system test: full stack with broker MCP → call agentkeeper_secret_get with only path → verify correct secret returned; verify tool schema has no session_token parameter; call with unauthorized path → verify denial; revoke identity key → verify broker enters degraded state → tool returns identity_invalid — in `tests/system/us2_identity_simplified_test.go`
- [x] T051 [P] [US3] Write system test: create API key → verify plaintext returned once; list keys → metadata only (no key material); use key to resolve → verify correct client; revoke key → verify no longer resolves; create keys up to limit (5) → verify next creation fails; verify revoked keys don't count against limit; test optional expiry — in `tests/system/us3_identity_admin_test.go`
- [x] T052 [P] [US4] Write system test: create key → verify apikey.created audit event (key prefix, no raw key); start broker → verify mcp.identity.resolved event; access secret → verify secret.access event with auth_method "caller_identity", key_prefix, key_id, client_id, session_id; revoke key → verify apikey.revoked event; start with invalid key → verify mcp.identity.failed event; verify no raw key in any event — in `tests/system/us4_identity_audit_test.go`
- [x] T053 [P] [US5] Write system test: create key → query DB directly → verify only hash stored (not plaintext); start broker → capture structured logs → verify key redacted (prefix + masking); resolve non-existent key → capture error; resolve revoked key → capture error; compare errors → must be identical (SC-007) — in `tests/system/us5_identity_security_test.go`
- [x] T054 [P] [US6] Write system test: short session TTL (10s for test) → create key → start broker; access secret → record session ID from audit; wait for rotation; access again → record new session ID; verify different session IDs (SC-005); stop session-manager during rotation → verify broker continues with existing session; wait for session expiry with session-manager down → verify degraded state — in `tests/system/us6_identity_rotation_test.go`

**Checkpoint**: All 6 user stories have end-to-end system tests (SC-008). Full stack integration validated.

---

## Phase 9: Polish & Cross-Cutting Concerns (LLD Phase 12)

**Purpose**: Build validation, Kustomize updates, README documentation with Mermaid diagrams (board requirement)

- [x] T055 [P] Update Makefile if needed for new test patterns in `Makefile`
- [x] T056 [P] Update session-manager Kustomize configmap with api_keys.max_per_client in `deploy/kustomize/session-manager/`
- [x] T057 [P] Update broker Kustomize configmap with identity config section (revalidation_interval, session_ttl, session_rotation_threshold) in `deploy/kustomize/secret-broker/`
- [x] T058 [P] Update broker Kustomize deployment with AGENTKEEPER_CALLER_IDENTITY Secret ref in `deploy/kustomize/secret-broker/`
- [x] T059 Update project README with Mermaid diagrams: API key lifecycle (create → resolve → use → revoke), MCP mode startup flow (key resolution → session creation → serve), ephemeral session rotation timeline, updated architecture overview showing caller identity flow — in `README.md`
- [x] T060 Run `make fmt` — verify zero formatting issues
- [x] T061 Run `make lint` — verify zero lint issues
- [x] T062 Run `make test-unit` — verify all unit tests pass
- [x] T063 Run `make test-system` — verify all system tests pass
- [x] T064 Run `make vulncheck` — verify zero vulnerabilities
- [x] T065 Cross-reference implementation against all 25 functional requirements (FR-001 through FR-025) and all 8 success criteria (SC-001 through SC-008)
- [x] T066 Run quickstart.md validation — follow quickstart guide end-to-end

---

## Phase 10: Code Review Remediation (G1, G2, G3)

**Purpose**: Fix observability gaps identified during code review ([AGE-259](/AGE/issues/AGE-259)). G3 (task tracking) resolved by marking T047–T054 complete above.

### G1 — Missing `apikey_active_count` gauge metric

Plan.md Observability Design specifies `apikey_active_count` (Gauge, updated on create/revoke) but the metric was never registered or emitted in `APIKeyServiceImpl`.

- [x] T067 [P] [G1] Add `Int64UpDownCounter` field `activeCount` to `APIKeyServiceImpl`, register as `apikey_active_count` in `NewAPIKeyService`, increment (+1) after successful `Create`, decrement (−1) after successful `Revoke` — in `internal/session/service/apikey_service.go`
- [x] T068 [P] [G1] Extend `APIKeyService` unit tests to verify `apikey_active_count` increments on create and decrements on revoke — in `internal/session/service/apikey_service_test.go`

### G2 — Missing 3 structured log events

Plan.md Observability Design specifies three structured log events that were never emitted.

- [x] T069 [P] [G2] Add `identity.revalidation.success` Debug-level log in `revalidate()` when re-validation succeeds and identity is NOT recovering from degraded state (i.e., normal healthy re-validation) — in `internal/broker/identity/caller.go`
- [x] T070 [P] [G2] Add `identity.session.created` Info-level log after the initial ephemeral session is created in `NewCallerIdentitySource` (separate from the existing `identity.startup.resolved` log which covers key resolution, not session creation) — in `internal/broker/identity/caller.go`
- [x] T071 [P] [G2] Add `broker.access.caller_identity` Info-level log in `Access()` when `req.IdentityMode` is true, including `correlation_id`, `client_id`, `key_prefix`, `session_id` fields from identity metadata context — in `internal/broker/service/broker.go`
- [x] T072 [P] [G2] Extend identity source and broker unit tests to verify the 3 new log events are emitted at correct levels — in `internal/broker/identity/caller_test.go` and `internal/broker/service/broker_test.go`

### Validation

- [x] T073 Run `make fmt` — verify zero formatting issues
- [x] T074 Run `make lint` — verify zero lint issues
- [x] T075 Run `make test-unit` — verify all unit tests pass (including new assertions)

**Checkpoint**: All code review R1 findings addressed. Observability design fully implemented.

---

## Phase 11: Code Review R2 Remediation (7 Findings)

**Purpose**: Fix 7 findings from Code Reviewer R2 ([AGE-262](/AGE/issues/AGE-262)). R1 findings confirmed resolved; these are new findings. All must be fixed per zero-tolerance policy.

### R2-H1 — Resolve() collapses infrastructure errors to ErrKeyNotFound (High)

`repo.GetByKeyHash` returns `domain.ErrKeyNotFound` for missing rows but wraps DB/infrastructure failures differently. `Resolve()` blanket-maps all errors to `ErrKeyNotFound`, hiding 500-class failures as 404s.

- [x] T076 [R2-H1] In `Resolve()`, after `s.repo.GetByKeyHash` returns an error, check `errors.Is(err, domain.ErrKeyNotFound)` — only that case returns `domain.ErrKeyNotFound`. All other errors (infrastructure/DB failures) propagate unchanged, allowing the transport layer to map them to HTTP 500 — in `internal/session/service/apikey_service.go`
- [x] T077 [P] [R2-H1] Add unit test: mock `repo.GetByKeyHash` to return a non-ErrKeyNotFound error (e.g., `errors.New("connection refused")`) → verify `Resolve()` returns the infrastructure error, NOT `ErrKeyNotFound` — in `internal/session/service/apikey_service_test.go`
- [x] T078 [P] [R2-H1] Add unit test: mock `repo.GetByKeyHash` to return `domain.ErrKeyNotFound` → verify `Resolve()` still returns `domain.ErrKeyNotFound` (FR-018 preserved) — in `internal/session/service/apikey_service_test.go`

### R2-M1 — US4 failed identity audit test never triggers mcp.identity.failed (Medium)

`TestUS4_IdentityFailed_AuditEvent` calls `setupBrokerIdentityMCPTestEnv` which creates a valid environment, so the `mcp.identity.failed` event is never emitted.

- [x] T079 [R2-M1] Rewrite `TestUS4_IdentityFailed_AuditEvent` to attempt `CallerIdentitySource` creation with an invalid API key against a running session-manager, then assert: (1) creation fails, (2) `mcp.identity.failed` audit event exists in the audit directory, (3) event contains `key_prefix` field, (4) event does not contain raw key material — in `tests/system/us4_identity_audit_test.go`

### R2-M2 — US5 system test missing log capture / redaction assertions (Medium)

SC-003 requires "log capture shows redaction, no raw key anywhere" but no US5 test verifies structured log output.

- [x] T080 [R2-M2] Add `TestUS5_KeyRedactedInLogs` system test: start the broker with a known API key while capturing structured log output to a buffer, then assert: (1) key prefix appears in at least one log entry, (2) the full raw key (post-`agk_` hex body) never appears in any log entry — in `tests/system/us5_identity_security_test.go`

### R2-M3 — US2 system test missing audit event assertions (Medium)

US2 system tests verify functional behavior but have no audit event assertions for authorized or unauthorized access.

- [x] T081 [R2-M3] Add `TestUS2_AuditEvent_AuthorizedAccess` system test: call MCP tool with a valid path → wait → read audit events → assert `secret.access` event exists with `auth_method` = `"caller_identity"`, non-empty `key_prefix`, `key_id`, `client_id`, `session_id` — in `tests/system/us2_identity_simplified_test.go`
- [x] T082 [P] [R2-M3] Add `TestUS2_AuditEvent_UnauthorizedAccess` system test: call MCP tool with an unauthorized path → wait → read audit events → assert denial audit event exists with identity fields — in `tests/system/us2_identity_simplified_test.go`

### R2-L1 — json.Marshal errors discarded in MCP server (Low)

Five `json.Marshal` calls in `server.go` discard errors with `data, _ := json.Marshal(...)`.

- [x] T083 [R2-L1] Replace all 5 `data, _ := json.Marshal(...)` calls with proper error handling: if marshal fails, log the error and return a static fallback JSON error string so the client always receives a valid response — in `internal/broker/transport/mcp/server.go`
- [x] T084 [P] [R2-L1] Add unit test: verify that if json.Marshal were to fail (e.g., via a type with an un-marshalable field injected through a test seam), the handler returns a valid error response rather than empty content — in `internal/broker/transport/mcp/server_test.go`

### R2-L2 — OTel metric registration errors discarded (Low)

`caller.go` lines 116 and 119 assign OTel metric registration errors to `_`.

- [x] T085 [R2-L2] Replace `_ =` assignments with error variables; log registration failures at Warn level using the existing `logger`. Continue operation since metrics are non-critical — in `internal/broker/identity/caller.go`

### R2-L3 — Background goroutines lack recover() (Low)

`revalidationLoop` (caller.go) and `rotationLoop` (session_rotator.go) have no `recover()` — a panic kills the process.

- [x] T086 [R2-L3] Add `defer func() { if r := recover(); r != nil { logger.Error("panic in revalidation loop", ...) } }()` at the top of `revalidationLoop` — log at Error level with the recovered value, then mark identity as degraded — in `internal/broker/identity/caller.go`
- [x] T087 [P] [R2-L3] Add `defer func() { if r := recover(); r != nil { logger.Error("panic in rotation loop", ...) } }()` at the top of `rotationLoop` — log at Error level with the recovered value, then mark session as degraded — in `internal/broker/identity/session_rotator.go`
- [x] T088 [P] [R2-L3] Add unit tests: verify that a panic in the revalidation/rotation tick function is caught by recover, logged, and results in degraded state rather than process crash — in `internal/broker/identity/caller_test.go` and `internal/broker/identity/session_rotator_test.go`

### Validation

- [x] T089 Run `make fmt` — verify zero formatting issues
- [x] T090 Run `make lint` — verify zero lint issues
- [x] T091 Run `make test-unit` — verify all unit tests pass (including new R2 assertions)
- [x] T092 Run `make test-system` — verify all system tests pass (including new R2 tests)

**Checkpoint**: All 7 code review R2 findings addressed. Zero findings at any severity.

---

## Phase 12: Quality Review QR1 Remediation

**Purpose**: Fix 3 quality review findings (2 Critical, 1 High) before PR submission

**Dependencies**: Phase 11 complete (all code review findings resolved)

### QR1-C1+C2 — Git History Correction (Critical)

Fix 10 commits with message violations: 5 missing `Co-Authored-By` trailer (C1) and 5 with invalid format (C2). Combined into a single `git filter-branch` pass.

- [x] T093 [QR1-C1+C2] Execute `git filter-branch --msg-filter` on the full branch (`main..HEAD`) with a shell script that applies all corrections in one pass: (1) replace `plan(` → `docs(` and `spec(` → `docs(` in subject lines for commits using invalid types, (2) insert `#ai-powered` tag after `): ` in subjects where missing, (3) append `Co-Authored-By: Paperclip <noreply@paperclip.ing>` to commit bodies that lack it. Force-push the rewritten branch afterward.

**Affected commits (C1 — missing trailer):** `ebeddbc` (phase 11), `7181742` (org refactor), `418d4de` (cto fix), `e85cf82` (review-pipeline fix), `dc5e1e7` (github-syncer fix)

**Affected commits (C2 — format violations):**
- Missing `#ai-powered` tag: `1a71958` (R2 re-plan), `8396cbd` (R1 re-plan), `08ec3cc` (task generation)
- Invalid type `plan` → `docs`: `71d27a3` (LLD)
- Invalid type `spec` → `docs`: `ff7f1c8` (spec)

### QR1-H1 — Credential Secret Configuration (High)

`cmd/secret-broker/main.go:157` passes `""` as credential secret. Add proper configuration.

- [x] T094 [QR1-H1] Add `CredentialSecret string` field with mapstructure tag `credential_secret` to `IdentityConfig` struct in `cmd/secret-broker/config.go`. No viper default needed (empty string default is correct — MCP startup validates non-empty).
- [x] T095 [QR1-H1] In `cmd/secret-broker/main.go` MCP startup path: (1) replace the `""` literal on the `NewCallerIdentitySource` call with `cfg.Identity.CredentialSecret`, (2) add validation before the `NewCallerIdentitySource` call — if `cfg.Identity.CredentialSecret == ""` return `fmt.Errorf("identity.credential_secret is required in MCP mode (set AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET env var or identity.credential_secret config key)")`.
- [x] T096 [P] [QR1-H1] Add unit test in `cmd/secret-broker/config_test.go`: set env var `AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET=test-secret-value`, call `loadConfig`, assert `cfg.Identity.CredentialSecret == "test-secret-value"`.
- [x] T097 [P] [QR1-H1] Verify system tests still pass unchanged — test helpers in `tests/system/broker_helpers_test.go` already provision real credentials via the session-manager API, so no test code changes are needed.

### Validation

- [x] T098 Run `make fmt` — verify zero formatting issues
- [x] T099 Run `make lint` — verify zero lint issues
- [x] T100 Run `make test-unit` — verify all unit tests pass (including new config test T096)
- [x] T101 Run `make test-system` — verify all system tests pass

**Checkpoint**: All 3 quality review QR1 findings addressed. Zero findings at any severity.

---

## Phase 13: Quality Review QR2 Remediation (C1)

**Purpose**: Fix 3 commit messages missing `#ai-powered` tag in subject line

**Dependencies**: Phase 12 complete

### QR2-C1 — Missing #ai-powered Tag in 3 Commits (Critical)

QR2 ([AGE-270](/AGE/issues/AGE-270)) found 3 commits still missing the mandatory `#ai-powered` tag after the Phase 12 filter-branch (T093): `0bed90c` (re-plan commit, never processed), `5044ea5` (LLD docs, type fixed but tag missed), `f0962ec` (spec docs, type fixed but tag missed).

- [ ] T102 [QR2-C1] Execute `git filter-branch --msg-filter` on the full branch (`main..HEAD`) to insert `#ai-powered ` after `): ` in commit subjects where the tag is absent. Co-Authored-By trailers are already correct — no body changes needed. Force-push the rewritten branch afterward.

### Validation

- [ ] T103 Verify all commit messages on the branch match the convention: `{type}({scope}): #ai-powered {description}` — run `git log --format="%h %s" main..HEAD` and confirm zero lines without `#ai-powered`
- [ ] T104 Verify all commits have the `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer — run `git log --format="%h %b" main..HEAD` and confirm zero commits without the trailer
- [ ] T105 Run `make fmt` — verify zero formatting issues
- [ ] T106 Run `make lint` — verify zero lint issues
- [ ] T107 Run `make test-unit` — verify all unit tests pass
- [ ] T108 Run `make test-system` — verify all system tests pass

**Checkpoint**: All QR2 findings addressed. All commit messages compliant. Branch ready for PR submission.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Setup (Phase 1) for migration files — BLOCKS all user stories
- **US3 (Phase 3)**: Depends on Foundational (Phase 2) — Repository needs migration; Service needs domain types and interfaces
- **US1 (Phase 4)**: Depends on US3 (Phase 3) — Broker needs session-manager resolve endpoint operational
- **US2 (Phase 5)**: Depends on US1 (Phase 4) — Simplified tool needs identity source wired into broker
- **US6 (Phase 6)**: Depends on US1 (Phase 4) — Session rotation is part of identity source lifecycle
- **US4+US5 (Phase 7)**: Depends on US3 (Phase 3) and US1 (Phase 4) — Audit and security verification across all components
- **System Tests (Phase 8)**: Depends on ALL implementation phases (3–7) — Full stack required
- **Polish (Phase 9)**: Depends on System Tests (Phase 8) — All tests must pass before quality gate
- **R1 Remediation (Phase 10)**: Depends on Phase 9 — fix code review R1 findings
- **R2 Remediation (Phase 11)**: Depends on Phase 10 — fix code review R2 findings
- **QR1 Remediation (Phase 12)**: Depends on Phase 11 — fix quality review QR1 findings (git history + credential secret)
- **QR2 Remediation (Phase 13)**: Depends on Phase 12 — fix 3 remaining commit messages missing `#ai-powered` tag

### User Story Dependencies

- **US3 (API Key Admin)**: Can start after Foundational — no dependencies on other stories. First to implement because it provides the API key infrastructure all other stories need.
- **US1 (MCP Identity)**: Depends on US3 — Broker resolves keys via session-manager's resolve endpoint.
- **US2 (Simplified Tool)**: Depends on US1 — MCP tool uses identity source's session context.
- **US6 (Session Rotation)**: Can start in parallel with US2 after US1 completes — session rotation is part of identity source but independently testable.
- **US4 (Audit Trail)**: Cross-cutting — verification tasks can run after US3 + US1 complete.
- **US5 (Key Security)**: Cross-cutting — security properties baked into US3 implementation, verified independently.

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Domain types before repositories
- Repositories before services
- Services before transport/handlers
- Core implementation before integration
- Audit and security verified per story

### Parallel Opportunities

**Phase 1**: T001 and T002 can run in parallel (different files)
**Phase 2**: T003–T010 (session-manager domain), T011–T012 (pkg/secret), T013–T015 (broker domain) can all run in parallel across packages
**Phase 3**: T018, T019, T020 (tests) can run in parallel; T021–T024 (implementation) are sequential within the session-manager package
**Phase 4**: T025, T026 (tests) can run in parallel; T029–T032 (config/wiring) are partially parallel
**Phase 5**: T033, T034 (tests) can run in parallel; T035–T037 (implementation) can run in parallel (different files)
**Phase 6**: T038 (test) → T039 (implementation) sequential
**Phase 7**: T040–T043 (verification tests) can all run in parallel; T044–T046 (wiring) can run in parallel
**Phase 8**: All system tests T049–T054 can run in parallel (independent test files)
**Phase 9**: T055–T058 (config/deploy) can run in parallel; T060–T064 (validation) sequential

**Cross-phase parallelism**:
- Phase 5 (US2) and Phase 6 (US6) can run in parallel after Phase 4 (US1) completes
- Phase 7 (US4+US5 verification) can start after Phases 3+4 complete, overlapping with Phases 5–6

---

## Parallel Example: Phase 2 Foundational

```bash
# All domain type files are independent — can run in parallel:
Task: "Define APIKeyStatus and APIKey in internal/session/domain/apikey.go"
Task: "Define SessionContext in pkg/secret/session_context.go"
Task: "Define CallerIdentity in internal/broker/domain/identity.go"
Task: "Add errors to internal/session/domain/errors.go"
Task: "Add errors to internal/broker/domain/errors.go"
```

## Parallel Example: Phase 8 System Tests

```bash
# All system test files are independent — can run in parallel:
Task: "US1 system test in tests/system/us1_identity_mcp_test.go"
Task: "US2 system test in tests/system/us2_identity_simplified_test.go"
Task: "US3 system test in tests/system/us3_identity_admin_test.go"
Task: "US4 system test in tests/system/us4_identity_audit_test.go"
Task: "US5 system test in tests/system/us5_identity_security_test.go"
Task: "US6 system test in tests/system/us6_identity_rotation_test.go"
```

---

## Implementation Strategy

### Dependency-Driven Order (All Stories P1)

All 6 user stories are P1 (co-equal priority). Implementation order is driven by technical dependency:

1. Complete Phase 1: Setup + Phase 2: Foundational → Domain types ready
2. Complete Phase 3: US3 (API Key Admin) → Key CRUD and resolve operational
3. Complete Phase 4: US1 (MCP Identity) → Broker resolves keys at startup
4. Complete Phase 5: US2 + Phase 6: US6 in parallel → MCP tool simplified, rotation active
5. Complete Phase 7: US4+US5 (Audit & Security verification) → Cross-cutting validated
6. Complete Phase 8: System Tests → End-to-end confidence
7. Complete Phase 9: Polish → README with Mermaid diagrams, make targets, Kustomize

### MVP Scope

US3 (API Key Admin) + US1 (MCP Identity) + US2 (Simplified Tool) form the minimal viable feature: an operator creates a key, starts the broker with it, and agents retrieve secrets with only a path parameter.

### Incremental Delivery

Each phase is a complete increment:
- After Phase 3: API key management available via HTTP
- After Phase 4: Broker starts with caller identity
- After Phase 5: Agents use simplified MCP tool
- After Phase 6: Session rotation active
- After Phase 7: Audit and security verified
- After Phase 8: Full test coverage
- After Phase 9: Documentation and deployment ready

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- Verify tests fail before implementing
- Include observability work in each user story, not only as final polish
- Ensure each story has at least one system test using Testcontainers (Phase 8)
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
- LLD phases 1–12 are fully covered by tasks T001–T066
- Code review R1 remediation: T067–T075, R2 remediation: T076–T092
- Quality review QR1 remediation: T093–T101, QR2 remediation: T102–T108
- All 25 functional requirements (FR-001 through FR-025) are covered
- All 8 success criteria (SC-001 through SC-008) are covered
- Board requirement: Mermaid diagrams in README captured in T059
