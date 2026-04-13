# Feature Specification: Session Manager

**Feature Branch**: `003-session-manager`
**Created**: 2026-04-14
**Status**: Draft
**Input**: Session lifecycle management service — token issuance, validation (hot-path), refresh, revocation, auto-expiry. Persistence with optional caching. Audit integration via shared audit package.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Client Session Authentication (Priority: P1)

A registered client (AI agent, operator tool, or system process) presents its credentials to the session-manager and receives an opaque session token. This token serves as the client's proof of identity for all subsequent interactions with the secrets platform. Without this capability, no client can access secrets.

**Why this priority**: This is the foundational capability — every other user story depends on session tokens existing. No validation, refresh, or revocation is possible without session creation.

**Independent Test**: Can be fully tested by registering a client credential, calling the session creation endpoint, and verifying a token is returned with correct metadata. Delivers value as the minimum viable authentication flow.

**System Test Requirement**: Start a session-manager instance with a database. Provision a client credential. Call the session creation endpoint with valid credentials and verify the response contains a session token, session ID, and expiry time. Repeat with invalid credentials and verify 401 rejection. Repeat with a suspended client and verify 422 rejection. Verify audit events are emitted for both success and failure cases.

**Acceptance Scenarios**:

1. **Given** a registered active client with valid credentials, **When** the client requests a new session, **Then** the system returns a session token, session ID, and expiry time.
2. **Given** invalid credentials, **When** the client requests a new session, **Then** the system returns a 401 rejection with no token issued.
3. **Given** a soft-deleted or suspended client, **When** the client requests a new session, **Then** the system returns a 422 rejection indicating the client is not active.
4. **Given** a successful session creation, **When** the audit log is inspected, **Then** a session-create event exists with the client ID and session ID.
5. **Given** a failed authentication attempt, **When** the audit log is inspected, **Then** a session-create-denied event exists with the client ID.

---

### User Story 2 - Session Validation (Hot-Path) (Priority: P1)

The secret-broker service calls the session-manager to validate a client's bearer token on every secret access request. The session-manager returns the canonical client identity, assigned roles, session status, and remaining TTL. This is the hot-path — it must be fast and resilient, with optional caching for sub-10ms response times.

**Why this priority**: Co-equal with US-1. The secret-broker cannot authorize any request without session validation. This is the most frequently called endpoint and directly gates the platform's core value proposition.

**Independent Test**: Can be fully tested by creating a session, then calling the validation endpoint with the issued token and verifying the response includes client ID, roles, session status, and expiry. Also testable with expired, revoked, and nonexistent tokens.

**System Test Requirement**: Start session-manager with a database (and optionally a cache). Create a session. Validate the token and verify response fields. Wait for or simulate expiry and verify validation returns "session expired". Revoke the session and verify validation returns "session revoked". Test with a fabricated token and verify "session not found". When cache is enabled, verify cache hit on repeated validation. When cache is unavailable, verify graceful degradation to database-only lookups.

**Acceptance Scenarios**:

1. **Given** an active session token, **When** validation is called, **Then** the response includes client ID, roles, session status, expiry time, and remaining TTL.
2. **Given** an expired session token, **When** validation is called, **Then** the response is `valid: false` with reason "session expired".
3. **Given** a revoked session token, **When** validation is called, **Then** the response is `valid: false` with reason "session revoked".
4. **Given** a nonexistent token, **When** validation is called, **Then** the response is `valid: false` with reason "session not found".
5. **Given** an active session and cache enabled, **When** validation is called repeatedly, **Then** subsequent calls are served from cache with sub-10ms p99 response times.
6. **Given** a cache outage, **When** validation is called, **Then** the system degrades gracefully to database-only lookups without returning errors.

---

### User Story 3 - Session Refresh (Priority: P2)

A client with an active session refreshes it before expiry to continue accessing secrets without interruption during long-running workflows. The session's expiry is extended by the configured TTL.

**Why this priority**: Important for operational continuity but not required for the core create-validate loop. Clients can work around the absence of refresh by creating new sessions.

**Independent Test**: Can be fully tested by creating a session, calling the refresh endpoint before expiry, and verifying the expiry time is extended. Also testable with expired and revoked sessions to verify rejection.

**System Test Requirement**: Start session-manager with a database. Create a session. Call the refresh endpoint and verify the new expiry is later than the original. Simulate session expiry and verify refresh returns 410 Gone. Revoke a session and verify refresh returns 410 Gone. Verify a session-refresh audit event is emitted on success.

**Acceptance Scenarios**:

1. **Given** an active session, **When** the client calls the refresh endpoint, **Then** the session expiry is extended by the configured TTL.
2. **Given** an expired session, **When** the client attempts to refresh, **Then** the system returns 410 Gone.
3. **Given** a revoked session, **When** the client attempts to refresh, **Then** the system returns 410 Gone.
4. **Given** a successful refresh, **When** the audit log is inspected, **Then** a session-refresh event exists.

---

### User Story 4 - Operator Session Revocation (Priority: P2)

A platform operator responding to a security incident or client decommission revokes all active sessions for a specific client. Revoked sessions are immediately invalid — the client is blocked from accessing secrets even if their session tokens have not expired.

**Why this priority**: Critical for security incident response and client lifecycle management. However, it is an operator-initiated action rather than a client-facing flow, making it secondary to the core create-validate loop.

**Independent Test**: Can be fully tested by creating multiple sessions for a client, revoking all sessions, and verifying each token is subsequently invalid. Also verifiable that cache entries are invalidated when cache is enabled.

**System Test Requirement**: Start session-manager with a database (and optionally cache). Create multiple sessions for a single client. Call the revocation endpoint. Validate each previously-active token and verify all return "session revoked". When cache is enabled, verify cache entries are evicted. Verify a session-revoke audit event exists for each revoked session.

**Acceptance Scenarios**:

1. **Given** a client with multiple active sessions, **When** the operator calls the revocation endpoint, **Then** all active sessions for that client are revoked.
2. **Given** revoked sessions, **When** the secret-broker validates any of those tokens, **Then** the response is `valid: false` with reason "session revoked".
3. **Given** revoked sessions with cache enabled, **When** revocation occurs, **Then** the cache entries for all affected sessions are invalidated.
4. **Given** a successful revocation, **When** the audit log is inspected, **Then** a session-revoke event exists for each revoked session.

---

### User Story 5 - Automatic Session Expiry (Priority: P3)

Sessions expire automatically after a configurable time-to-live (default: 1 hour). A background process periodically sweeps for expired sessions and updates their status. This prevents stale credentials from persisting indefinitely.

**Why this priority**: Essential for security hygiene but is a background concern. The validation endpoint already rejects expired tokens in real time — the sweep is for data consistency and audit completeness.

**Independent Test**: Can be fully tested by creating a session with a short TTL, waiting for expiry, and verifying validation rejects the token. Also verifiable that the background sweep updates session status in the database and emits audit events.

**System Test Requirement**: Start session-manager with a short TTL and sweep interval. Create a session. Wait for expiry. Validate and verify rejection. Trigger or wait for the sweep and verify the session status is updated to "expired" in the database. Verify a session-expire audit event exists.

**Acceptance Scenarios**:

1. **Given** a session whose expiry time has passed, **When** validation is called, **Then** the response is `valid: false` with reason "session expired".
2. **Given** expired sessions in the database, **When** the background sweep runs, **Then** their status is updated to "expired".
3. **Given** the default configuration, **Then** the session TTL is 1 hour.
4. **Given** expired sessions, **When** the audit log is inspected, **Then** session-expire events exist.

---

### User Story 6 - Session Status Retrieval (Priority: P3)

A platform operator investigating an issue or auditing access looks up a session's current status and metadata. This is a diagnostic and audit tool, not part of the hot-path.

**Why this priority**: Valuable for operational diagnostics but does not gate any other functionality. The system is fully functional without it.

**Independent Test**: Can be fully tested by creating a session, retrieving its status, and verifying the response includes all expected metadata. Also testable with revoked sessions and nonexistent session IDs.

**System Test Requirement**: Start session-manager with a database. Create a session. Retrieve its status and verify the response includes session ID, client ID, status, creation time, expiry time, and last activity time. Revoke the session, retrieve again, and verify the response shows "revoked" status with a revokedAt timestamp. Attempt to retrieve a nonexistent session ID and verify 404.

**Acceptance Scenarios**:

1. **Given** an active session, **When** the operator retrieves it, **Then** the response includes session ID, client ID, status, creation time, expiry time, and last activity time.
2. **Given** a revoked session, **When** the operator retrieves it, **Then** the response includes "revoked" status and a revokedAt timestamp.
3. **Given** a nonexistent session ID, **When** the operator retrieves it, **Then** the system returns 404.

---

### Edge Cases

- What happens when the database is unreachable during session creation? System returns a 503 and emits a failure metric.
- What happens when a client's credentials are revoked between session creation and the next validation? Validation still checks session status — a revoked credential does not retroactively revoke existing sessions (the operator must explicitly revoke sessions).
- What happens when the cache and database disagree on session status (e.g., session revoked in DB but still cached as active)? Revocation must invalidate the cache; stale cache entries are bounded by cache TTL.
- What happens when the background sweep overlaps with a concurrent refresh on the same session? The refresh should win if the session has not yet expired; the sweep should only transition sessions that are already past expiry.
- What happens when a client is soft-deleted in the client registry? Cross-service integration should trigger session revocation for that client (async or sync call from the client registry).
- What happens during graceful shutdown while in-flight requests are being processed? The service drains in-flight requests within a configurable timeout before shutting down.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST accept client credentials and issue an opaque session token upon successful authentication.
- **FR-002**: System MUST validate session tokens and return the canonical client identity, assigned roles, session status, and remaining TTL.
- **FR-003**: System MUST allow active sessions to be refreshed, extending the expiry by the configured TTL.
- **FR-004**: System MUST allow an operator to revoke all active sessions for a specific client in a single operation.
- **FR-005**: System MUST automatically expire sessions after the configured TTL (default: 1 hour, configurable up to 24 hours).
- **FR-006**: System MUST run a background sweep to mark expired sessions in the database and emit audit events.
- **FR-007**: System MUST allow an operator to retrieve a session's current status and metadata by session ID.
- **FR-008**: System MUST never store raw session tokens — only cryptographic hashes of tokens are persisted.
- **FR-009**: System MUST emit audit events for session creation (success and denial), refresh, revocation, and expiry.
- **FR-010**: System MUST validate audit events for denied requests only by default, with successful-validation auditing configurable.
- **FR-011**: System MUST support an optional write-through cache for session validation, with graceful degradation when the cache is unavailable.
- **FR-012**: System MUST resolve client status and roles by calling the client registry service over the network (service isolation).
- **FR-013**: System MUST handle cross-service session revocation when a client is soft-deleted in the client registry.
- **FR-014**: System MUST authenticate clients using a shared-secret model, behind a pluggable interface to allow future authentication methods.
- **FR-015**: System MUST NOT impose a maximum concurrent session limit per client (unlimited initially, configurable limit deferred).
- **FR-016**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-017**: System MUST emit structured logs, metrics, and traces for the primary flow and critical failure paths.
- **FR-018**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns.
- **FR-019**: System MUST expose a health check endpoint that verifies database connectivity (and cache connectivity when cache is enabled).
- **FR-020**: System MUST shut down gracefully, draining in-flight requests before closing connections.

### Key Entities

- **Session**: A time-bounded authenticated context linking a client identity to a bearer token. Has a unique ID, references a client, tracks status (active/expired/revoked), creation time, expiry time, and last activity time. Status transitions: active → expired, active → revoked (no other transitions).
- **ClientCredential**: A stored authentication credential for a client. Owned by the session-manager. Contains a hashed secret (never plaintext), status (active/revoked), and usage tracking. One client may have one or more credentials.
- **Client** (external reference): A registered identity managed by the client registry service. Session-manager references client IDs and resolves client status and roles via the client registry, but does not own client lifecycle.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Clients can authenticate and receive a session token in a single request-response cycle.
- **SC-002**: Session validation with caching enabled responds in under 10ms at the 99th percentile.
- **SC-003**: Session validation without caching responds in under 50ms at the 99th percentile.
- **SC-004**: Revoking all sessions for a client takes effect immediately — subsequent validation calls for revoked tokens return invalid within one request.
- **SC-005**: The system continues to validate sessions when the cache is unavailable, with degraded but functional performance.
- **SC-006**: All session lifecycle events (create, create-denied, refresh, revoke, expire) produce corresponding audit trail entries.
- **SC-007**: The system correctly rejects authentication attempts from suspended or soft-deleted clients.
- **SC-008**: Each user story has at least one passing end-to-end system test using Testcontainers.

## Assumptions

- Clients are pre-registered in the client registry (client-admin service) before they can authenticate with the session-manager.
- The client registry service is reachable over the network and provides client status and role resolution.
- The shared audit package (pkg/audit) is available and follows the same conventions established by the client-auditor service.
- The database is operator-provided and available at startup.
- The optional cache layer is operator-provided; the system functions correctly without it.
- TLS termination and network-level security are handled by the deployment infrastructure (service mesh), not by the session-manager itself.
- Rate limiting is handled externally (API gateway or service mesh), not by the session-manager.
- Admin API authentication is deferred to the service mesh, consistent with the client-admin service.
- JWT issuance for backend credential assertion is a separate concern handled by a different component.
- OAuth/OIDC federated identity flows are out of scope.
- Client credential rotation is deferred to a future iteration.
- Multi-tenancy is out of scope — one Agentkeeper instance per tenant.
