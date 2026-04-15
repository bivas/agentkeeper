# Feature Specification: MCP Client Identity via Opaque API Key

**Feature Branch**: `007-caller-identity`
**Created**: 2026-04-15
**Status**: Draft
**Input**: MCP Client Identity via Opaque API Key — Replace per-call session management in MCP mode with a pre-bound opaque API key (`--caller-identity`) that binds the MCP server process to a single client identity at startup. Includes API key lifecycle management, ephemeral session rotation for provider isolation, comprehensive audit trail, and security-hardened key handling.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Operator Configures MCP with a Pre-Bound API Key (Priority: P1)

A platform operator deploying Agentkeeper for an AI agent configures the MCP server with an opaque API key that pre-binds it to a specific client identity. The operator places the key in the MCP configuration (as a CLI flag or environment variable). When the MCP server starts, it resolves the key to a client identity and begins serving requests — the agent never manages session lifecycle.

**Why this priority**: This is the core value proposition of the feature. Without this, every AI agent must manage the full session lifecycle (credential creation, session creation, token refresh) before accessing secrets — excessive ceremony for the single-identity MCP deployment pattern where one process serves one agent. This story eliminates that friction entirely.

**Independent Test**: Can be fully tested by starting the broker in MCP mode with a valid API key. Verify the broker resolves the key to a client identity at startup and begins accepting tool calls. Start with an invalid key and verify the broker exits with a clear error. Start without a key in MCP mode and verify the broker exits with a clear error.

**System Test Requirement**: Start session-manager (PostgreSQL-backed) and the broker using Testcontainers. Create a client and an API key for that client. Start the broker in MCP mode with the API key. Verify the broker resolves the key to the correct client identity and begins accepting MCP tool calls. Verify startup with a revoked key fails with a clear error. Verify startup without a key in MCP mode fails with a clear error message.

**Acceptance Scenarios**:

1. **Given** a valid API key bound to an active client, **When** the operator starts the broker in MCP mode with that key, **Then** the broker resolves the key to the correct client identity and starts the MCP server.
2. **Given** the key is provided via environment variable instead of CLI flag, **When** the broker starts, **Then** the broker resolves the key identically to the CLI flag method.
3. **Given** an invalid, expired, or revoked API key, **When** the operator starts the broker in MCP mode, **Then** the broker exits with a non-zero exit code and a clear error message that does not reveal whether the key was not found vs. revoked.
4. **Given** the operator omits the API key in MCP mode, **When** the broker starts, **Then** the broker exits with an error indicating the key is required in MCP mode.
5. **Given** a running broker with a valid key, **When** the key is revoked or expires while the broker is running, **Then** the broker detects the revocation during periodic re-validation and enters a degraded state, rejecting new requests with a clear error.

---

### User Story 2 - AI Agent Retrieves a Secret via Simplified MCP Tool (Priority: P1)

An AI agent connected to an MCP server configured with a pre-bound API key calls the secret retrieval tool with only a path parameter. The agent does not provide a session token or any other authentication credential — the pre-bound identity handles all authentication transparently. Authorization is still enforced per-request via client-admin.

**Why this priority**: Co-equal with US-1. This is the agent-facing half of the value proposition. Reducing the MCP tool interface to a single parameter (path) eliminates authentication ceremony for the agent, making secret access as simple as calling a function with a path.

**Independent Test**: Can be fully tested by calling the MCP tool with a valid path and verifying the secret is returned. Call with an unauthorized path and verify denial. Verify the tool schema exposes only `path` as a parameter.

**System Test Requirement**: Start the full stack (session-manager, client-admin, secret-provider, broker) using Testcontainers. Create a client with authorization for specific paths. Create an API key. Start the broker in MCP mode with the key. Call the MCP tool with only a `path` parameter for an authorized path and verify the correct secret value is returned. Call with an unauthorized path and verify denial. Verify audit events are emitted for both outcomes.

**Acceptance Scenarios**:

1. **Given** the broker is running in MCP mode with a pre-bound identity authorized for `payments/db-password`, **When** the agent calls the secret retrieval tool with `path: "payments/db-password"`, **Then** the tool returns the secret value, correlation ID, and access timestamp.
2. **Given** the broker is running with a pre-bound identity not authorized for `admin/master-key`, **When** the agent calls the tool with `path: "admin/master-key"`, **Then** the tool returns an authorization-denied error.
3. **Given** the MCP tool schema, **When** an agent inspects the available parameters, **Then** only `path` is listed — no `session_token` parameter exists.
4. **Given** the broker's pre-bound identity has been revoked (degraded state), **When** the agent calls the tool, **Then** the tool returns an error indicating the identity is no longer valid.

---

### User Story 3 - Administrator Creates and Manages API Keys (Priority: P1)

A platform administrator creates, lists, and revokes API keys for client identities to provision MCP deployments and rotate keys when needed. The plaintext key is returned exactly once at creation time and is never retrievable again. A configurable limit on active keys per client prevents unbounded key proliferation.

**Why this priority**: Co-equal with US-1. Without key lifecycle management, operators cannot provision or rotate the API keys that power the MCP identity binding. This is the administrative foundation that makes the pre-bound identity model operationally viable.

**Independent Test**: Can be fully tested by creating an API key, verifying the plaintext is returned once, listing keys and verifying only metadata is returned (no key material), revoking a key and verifying it no longer resolves. Create keys up to the per-client limit and verify the next creation is rejected.

**System Test Requirement**: Start session-manager (PostgreSQL-backed) and client-admin using Testcontainers. Create a client. Create an API key and save the plaintext. Verify the key appears in the list (metadata only, no key material). Use the key to start a broker and verify it resolves. Revoke the key. Verify the key no longer resolves. Create keys up to the configured limit and verify the next creation fails with a clear error.

**Acceptance Scenarios**:

1. **Given** a valid, active client, **When** the administrator creates an API key for that client, **Then** the system returns the plaintext key exactly once along with the key metadata (ID, client ID, prefix, creation timestamp, optional expiry).
2. **Given** a client with existing API keys, **When** the administrator lists keys for that client, **Then** the system returns metadata for each key (ID, prefix, creation time, expiry, status) but never the key material.
3. **Given** an active API key, **When** the administrator revokes it, **Then** the key is immediately invalidated and subsequent resolution attempts fail.
4. **Given** a client with the maximum allowed active keys, **When** the administrator attempts to create another key, **Then** the system rejects the request with an error indicating the per-client limit has been reached.
5. **Given** a client ID that does not exist or is inactive, **When** the administrator attempts to create an API key, **Then** the system rejects the request to prevent orphan keys.
6. **Given** an API key with an optional expiry, **When** the expiry time passes, **Then** the key is no longer valid for resolution.

---

### User Story 4 - Comprehensive Audit Trail for API Key and MCP Operations (Priority: P1)

Every API key lifecycle event and every MCP secret access produces audit events that include both the caller identity (key prefix) and the resolved client identity. This enables security auditors to trace the full chain from API key to client to secret access without ever exposing the raw key material.

**Why this priority**: Co-equal with US-1. Audit is a security and compliance requirement. Without comprehensive audit linking the caller identity to the client identity, operators cannot trace who accessed what or investigate security incidents involving API keys.

**Independent Test**: Can be fully tested by performing key lifecycle operations (create, revoke) and MCP secret accesses, then inspecting the audit output. Verify each operation produces the expected event type with the correct fields. Verify raw key material never appears in any audit event.

**System Test Requirement**: Start the full stack using Testcontainers. Create an API key and verify an `apikey.created` audit event with key ID, client ID, and key prefix (not raw key). Start the broker with the key and verify an `mcp.identity.resolved` event. Access a secret via MCP and verify a `secret.access` event with `auth_method: "caller_identity"`, key prefix, key ID, client ID, and session ID. Revoke the key and verify an `apikey.revoked` event. Start the broker with an invalid key and verify an `mcp.identity.failed` event.

**Acceptance Scenarios**:

1. **Given** an API key is created, **When** the creation completes, **Then** an `apikey.created` audit event is emitted with the key ID, client ID, and key prefix — never the raw key.
2. **Given** an API key is revoked, **When** the revocation completes, **Then** an `apikey.revoked` audit event is emitted with the key ID, client ID, and key prefix.
3. **Given** the broker starts with a valid key, **When** the key is resolved to a client identity, **Then** an `mcp.identity.resolved` audit event is emitted with the key prefix, client ID, and key ID.
4. **Given** the broker starts with an invalid key, **When** resolution fails, **Then** an `mcp.identity.failed` audit event is emitted with the key prefix only.
5. **Given** an MCP secret access succeeds, **When** the audit event is emitted, **Then** it includes `auth_method: "caller_identity"`, the key prefix, key ID, client ID, ephemeral session ID, and correlation ID.
6. **Given** any audit event related to API keys or caller identity, **When** the event is inspected, **Then** the raw key material is never present — only the key prefix and key ID appear.

---

### User Story 5 - API Key Security at Rest and in Transit (Priority: P1)

API keys are stored securely and never exposed in logs, audit events, or process listings. The system supports both a CLI flag and an environment variable for key input, mitigating process argument visibility on systems where CLI arguments are exposed (e.g., via `/proc`). Validation failures do not reveal whether a key was not found vs. revoked.

**Why this priority**: Co-equal with US-1. Security-hardened key handling is a fundamental requirement — without it, the API key model introduces more risk than it eliminates. Every other story depends on keys being stored and transmitted securely.

**Independent Test**: Can be fully tested by creating an API key, then inspecting the database to verify the raw key is not stored (only a hash). Start the broker with a key and inspect structured logs to verify the key is redacted. Attempt to resolve a non-existent key and a revoked key and verify the error messages are identical (no enumeration).

**System Test Requirement**: Start session-manager using Testcontainers. Create an API key. Query the database directly and verify the stored key is a hash, not plaintext. Start the broker with the key and capture structured logs — verify the key appears only as a redacted prefix. Attempt to resolve a non-existent key and a revoked key via the resolve endpoint and verify both return the same generic error (no enumeration).

**Acceptance Scenarios**:

1. **Given** an API key is created, **When** the system stores it, **Then** only a cryptographic hash of the key is persisted — the raw key is never stored after the creation response.
2. **Given** an API key is created, **When** the creation response is returned, **Then** the first 8 characters of the key are stored as a prefix for identification in admin interfaces, logs, and audit events.
3. **Given** the broker starts with a `--caller-identity` flag, **When** structured logs are emitted at startup, **Then** the key value is redacted (shown as the prefix followed by masking characters).
4. **Given** the environment variable alternative is used, **When** the broker reads the key, **Then** it behaves identically to the CLI flag, mitigating process argument visibility.
5. **Given** a key resolution attempt with a non-existent key, **When** the error is returned, **Then** the error message is identical to that of a revoked key — no distinction is made to prevent enumeration.
6. **Given** any system log entry, **When** inspected, **Then** the raw key material never appears.

---

### User Story 6 - Ephemeral Session Rotation for Provider Isolation (Priority: P1)

After resolving the API key to a client identity at startup, the broker creates an ephemeral, short-lived session and automatically rotates it before expiry. Each secret access request uses the current ephemeral session, providing a fresh session context to secret providers. This enables future backend providers (Vault, Bao, AWS) to issue per-request credentials, limiting the blast radius of any single session compromise.

**Why this priority**: This establishes the security architecture for provider isolation. Even with the current file-based provider (which passes the session context through for audit without using it for retrieval), the ephemeral session contract is critical for the planned multi-provider future. Without this, a static client identity would be shared across all requests indefinitely, enabling broader credential reuse at the provider level.

**Independent Test**: Can be fully tested by starting the broker with a valid key and verifying an ephemeral session is created at startup. Wait for the rotation interval and verify a new session replaces the old one. Verify secret access audit events include the current ephemeral session ID. Simulate session creation failure during rotation and verify the broker continues using the current session until it expires, then enters degraded state.

**System Test Requirement**: Start the full stack using Testcontainers with a short session TTL (e.g., 30 seconds for testing). Create a client, create an API key, start the broker. Verify an ephemeral session is created. Access a secret and verify the audit event includes the session ID. Wait for rotation and access another secret — verify the audit event includes a different session ID. Stop session-manager during rotation and verify the broker continues serving with the existing session. Wait for session expiry with session-manager still down and verify the broker enters degraded state.

**Acceptance Scenarios**:

1. **Given** the broker has resolved an API key to a client identity, **When** the broker starts, **Then** an ephemeral session is created for the resolved client with a configurable TTL.
2. **Given** an ephemeral session approaching expiry, **When** the rotation window is reached, **Then** a new session is created and atomically replaces the old one — the old session expires naturally.
3. **Given** a secret access request, **When** the request is processed, **Then** the current ephemeral session ID is included in the audit event and passed to the provider context.
4. **Given** session rotation fails (session-manager unavailable), **When** the current session has not yet expired, **Then** the broker continues serving with the existing session and logs a warning.
5. **Given** session rotation fails and the current session expires, **When** the broker can no longer serve requests with a valid session, **Then** the broker enters degraded state and rejects new requests.
6. **Given** successive secret access requests, **When** a session rotation occurs between them, **Then** the audit events reflect different session IDs, demonstrating rotation.

---

### Edge Cases

- What happens when the API key is revoked between periodic re-validations? The broker continues serving with the cached identity until the next re-validation cycle detects the revocation. This window is bounded by the configurable re-validation interval (default 60 seconds).
- What happens when session-manager is unreachable at startup? The broker cannot resolve the API key and exits with a non-zero exit code and a clear error message. It does not start in a degraded state — startup requires successful key resolution.
- What happens when multiple API keys exist for the same client? Each key independently resolves to the same client identity. Revoking one key does not affect others. The broker uses whichever key the operator configured.
- What happens when the per-client key limit is reached and the administrator tries to create a new key without revoking an old one? Creation fails with a clear error. Revoked keys do not count against the limit.
- What happens when the broker is started with a key via CLI flag on a system where `/proc` exposes process arguments? The key is visible in the process listing. The operator should use the environment variable alternative to mitigate this. The broker logs a warning if the CLI flag is used (suggesting the environment variable).
- What happens during ephemeral session rotation when the new session creation succeeds but the old session was already used for an in-flight request? The in-flight request completes with the old session context. The old session expires naturally — it is not forcibly terminated. Audit events reflect whichever session was current at request time.
- What happens when the resolve endpoint receives a high volume of requests (e.g., many brokers starting simultaneously)? Rate limiting on the resolve endpoint is deferred to a future iteration. The endpoint uses a hash-based lookup, so performance scales with database query performance.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST accept an opaque API key at MCP server startup that pre-binds the server process to a single client identity, eliminating per-call session management for the connected agent.
- **FR-002**: System MUST support providing the API key via both a CLI flag and an environment variable, with the environment variable taking precedence if both are set.
- **FR-003**: System MUST require the API key in MCP mode — omitting it MUST cause the server to exit with a clear error.
- **FR-004**: System MUST resolve the API key to a client identity at startup by calling a key resolution service, and MUST cache the resolved identity in memory for the lifetime of the process.
- **FR-005**: System MUST exit with a non-zero exit code and clear error if the API key is invalid, expired, or revoked at startup.
- **FR-006**: System MUST periodically re-validate the API key at a configurable interval (default 60 seconds) and enter a degraded state (rejecting new requests) if re-validation fails.
- **FR-007**: System MUST provide API key lifecycle management: creation (with plaintext returned once), listing (metadata only), and revocation (immediate invalidation).
- **FR-008**: System MUST enforce a configurable maximum number of active API keys per client (default 5), rejecting creation when the limit is reached.
- **FR-009**: System MUST validate that the target client exists and is active before allowing API key creation, preventing orphan keys.
- **FR-010**: System MUST support optional expiry on API keys, with keys becoming invalid after the expiry time.
- **FR-011**: System MUST simplify the MCP tool interface to accept only a `path` parameter, removing the `session_token` parameter entirely from the MCP tool schema.
- **FR-012**: System MUST create an ephemeral, short-lived session at startup after key resolution, and auto-rotate it before expiry with a configurable TTL (default 5 minutes).
- **FR-013**: System MUST pass the current ephemeral session context (client ID, session ID, correlation ID) to the provider interface for every secret access request.
- **FR-014**: System MUST continue serving requests with the current ephemeral session if rotation fails, and enter degraded state only when the current session expires without a successful rotation.
- **FR-015**: System MUST store API keys as cryptographic hashes — the raw key MUST NOT be persisted after the creation response.
- **FR-016**: System MUST store the first 8 characters of the key as a prefix for identification in admin interfaces, logs, and audit events.
- **FR-017**: System MUST redact the API key in all structured logs, showing only the prefix.
- **FR-018**: System MUST return identical error messages for non-existent and revoked keys to prevent key enumeration.
- **FR-019**: System MUST emit audit events for all API key lifecycle operations and MCP identity events: `apikey.created`, `apikey.revoked`, `mcp.identity.resolved`, `mcp.identity.failed`, `mcp.identity.revoked`.
- **FR-020**: System MUST include both the caller identity (key prefix) and client identity (client ID) in all audit events where applicable.
- **FR-021**: System MUST include the ephemeral session ID in all MCP secret access audit events.
- **FR-022**: System MUST NOT include raw key material in any audit event, log entry, or error response.
- **FR-023**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-024**: System MUST emit structured logs, metrics, and traces for the primary flow and critical failure paths.
- **FR-025**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns.

### Key Entities

- **API Key**: An opaque credential binding a pre-authenticated identity to an MCP server process. Key attributes: unique identifier, bound client identity, key prefix (first 8 characters for display), optional expiry, creation timestamp, status (active/revoked). The raw key is returned once at creation and never stored or retrievable again.
- **Caller Identity**: The resolved mapping from an API key to a client identity. Established once at MCP server startup, cached for the process lifetime, and periodically re-validated. Used as the authentication basis for all MCP tool calls.
- **Ephemeral Session**: A short-lived session created by the broker after API key resolution, automatically rotated before expiry. Provides per-rotation-window isolation for secret provider interactions. Key attributes: session ID, bound client ID, TTL, creation timestamp.
- **Session Context**: The set of identifiers passed to the secret provider for every access request: client ID, ephemeral session ID, and correlation ID. Enables providers to issue per-session credentials.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can configure an MCP server with a single API key and have the connected agent retrieve secrets using only a path parameter — no session management steps required.
- **SC-002**: 100% of API key lifecycle events and MCP secret accesses produce audit events that include both the caller identity (key prefix) and the resolved client identity, verifiable by inspecting audit output.
- **SC-003**: Raw API key material never appears in any database record (except as a hash), log entry, audit event, or error response, verifiable by inspecting storage, logs, and outputs after a complete test run.
- **SC-004**: When an API key is revoked, MCP requests using that key are rejected within one re-validation interval (default 60 seconds), verifiable by revoking a key and timing the rejection.
- **SC-005**: The ephemeral session rotates before expiry, and successive secret access audit events reflect different session IDs across rotation boundaries, verifiable by accessing secrets before and after a rotation.
- **SC-006**: The per-client key limit is enforced — attempting to create keys beyond the limit fails with a clear error, verifiable by creating keys up to and past the limit.
- **SC-007**: Key resolution error messages do not distinguish between non-existent and revoked keys, verifiable by comparing error responses for both cases.
- **SC-008**: Each user story has at least one passing end-to-end system test using Testcontainers.

## Assumptions

- Client-admin service provides authorization checks using `clientId` — it is agnostic to the authentication method (session token vs. API key). No changes to client-admin are required.
- Client-auditor service receives events via the existing shared audit package interface. No changes to client-auditor are required.
- Session-manager service currently manages sessions and credentials. API key management is a natural extension of session-manager's responsibility (key-to-client binding, credential storage).
- The existing session creation endpoint can be used by the broker to create ephemeral sessions for resolved client identities.
- Secret-provider interface will be extended to accept a session context parameter. The file-based provider passes the context through for audit without using it for retrieval.
- Hot key rotation (swapping keys without restarting the MCP server) is out of scope for this version. Operators must restart the MCP server process after key rotation.
- The resolve endpoint is internal-only (broker to session-manager). Rate limiting on this endpoint is deferred.
- API key format follows a recognizable prefix pattern (e.g., `agk_`) for easy identification in logs and configurations.
- The existing deployment infrastructure (Kustomize manifests) will be updated to support the new CLI flag and environment variable.
- Board requirement: project README must be updated with Mermaid diagrams and professional documentation as part of this feature's delivery.
