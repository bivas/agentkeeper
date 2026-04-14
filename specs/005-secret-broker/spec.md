# Feature Specification: Secret Broker API

**Feature Branch**: `005-secret-broker`
**Created**: 2026-04-14
**Status**: Draft
**Input**: Secret Broker API — Shared core service with HTTP and MCP transport for authorization-first secret access orchestration. Central entry point connecting session validation, path authorization, provider retrieval, and audit into a unified brokered flow.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Retrieve a Secret via HTTP (Priority: P1)

An AI agent or HTTP client with a valid session requests a secret by its logical path through the broker's HTTP endpoint. The broker validates the session, checks authorization against the client-admin service, retrieves the secret from the configured provider, and returns the value. The client never interacts with the secret backend directly.

**Why this priority**: This is the primary value proposition of the broker — a single, unified HTTP entry point for secret access. Without this, clients must interact with backend storage systems directly, defeating the platform's brokered access model. Every other capability (MCP, health, audit) builds on this core flow.

**Independent Test**: Can be fully tested by starting the broker with a mocked or real session-manager, client-admin, and file-based secret provider. Send an HTTP request with a valid session token and secret path. Verify the correct secret value is returned. Delivers value as the minimum viable secret access flow.

**System Test Requirement**: Start the broker alongside session-manager (PostgreSQL-backed), client-admin, and a file-based secret provider using Testcontainers. Create a client session, configure authorization rules permitting the client to access a specific path, store a secret at that path, then request it via the broker's HTTP endpoint. Verify the correct secret value is returned with a success status. Verify that the response does not expose backend storage details. Verify an audit event is emitted for the successful access.

**Acceptance Scenarios**:

1. **Given** a client with a valid session and authorization for path `payments/db-password`, **When** the client sends an HTTP request to the broker with its session token and the path `payments/db-password`, **Then** the broker returns the secret value.
2. **Given** a client with a valid session and authorization, **When** the client requests a secret that exists in the provider, **Then** the response contains only the secret value and metadata — no backend storage paths, provider type details, or internal identifiers are exposed to the client.
3. **Given** a secret whose raw size exceeds 1 MiB, **When** the client requests that secret, **Then** the broker returns an error indicating the secret exceeds the maximum allowed size, without attempting to return partial content.

---

### User Story 2 - Session Validation Before Any Operation (Priority: P1)

Every secret request must be validated against an active session before any authorization check or provider retrieval occurs. If the session is invalid, expired, or revoked, the broker rejects the request immediately. If the session-manager is unreachable, the broker fails closed — denying the request rather than allowing unauthenticated access.

**Why this priority**: Co-equal with US-1. Session validation is the first gate in the access flow. Without it, the broker cannot identify the requesting client, making authorization meaningless. Fail-closed behavior ensures that infrastructure failures never degrade to unauthenticated access.

**Independent Test**: Can be fully tested by sending requests with valid, expired, revoked, and forged session tokens. Verify that only valid sessions proceed to the authorization step. Verify that session-manager unavailability results in denial.

**System Test Requirement**: Start the broker with a real session-manager. Create a valid session. Request a secret with the valid token and verify the request proceeds. Expire the session, repeat the request, and verify immediate rejection. Simulate session-manager unavailability (stop the container) and verify the broker denies the request with an appropriate error. Verify `secret.access.unauthenticated` audit events for all rejected requests.

**Acceptance Scenarios**:

1. **Given** a request with a valid, active session token, **When** the broker receives the request, **Then** the broker extracts the client identity from the session and proceeds to authorization.
2. **Given** a request with an expired session token, **When** the broker receives the request, **Then** the broker returns an authentication error without performing any authorization or provider access.
3. **Given** a request with a revoked session token, **When** the broker receives the request, **Then** the broker returns an authentication error.
4. **Given** a request with a syntactically valid but non-existent session token, **When** the broker receives the request, **Then** the broker returns an authentication error.
5. **Given** the session-manager is unreachable, **When** the broker receives any request, **Then** the broker denies the request (fail closed) and emits an error audit event.

---

### User Story 3 - Authorization Enforcement Before Provider Access (Priority: P1)

The broker always checks authorization with the client-admin service before attempting to retrieve any secret from the provider. If the client is not authorized for the requested path, the broker denies the request immediately — no provider I/O occurs. If client-admin is unreachable, the broker fails closed. The broker never caches authorization results; caching is the responsibility of client-admin (30-second TTL with explicit invalidation).

**Why this priority**: Co-equal with US-1. The default-deny authorization model is a core security guarantee. Without authorization-first enforcement, unauthorized clients could trigger provider access, violating the platform's security posture. The ordering guarantee (always authorize before retrieve) is a fundamental invariant.

**Independent Test**: Can be fully tested by configuring authorization rules, then sending requests for paths the client is authorized and unauthorized to access. Verify that denied requests never trigger provider retrieval. Verify that client-admin unavailability results in denial.

**System Test Requirement**: Start the broker with client-admin and a file-based provider. Configure authorization rules allowing access to `payments/db-password` but not `admin/master-key`. Request `payments/db-password` and verify success. Request `admin/master-key` and verify denial without any provider I/O. Stop client-admin and verify the broker denies all requests. Verify `secret.access.denied` audit events for denied requests.

**Acceptance Scenarios**:

1. **Given** a client authorized for path `payments/db-password`, **When** the client requests that path, **Then** the broker calls client-admin's authorization check, receives "allowed", and proceeds to provider retrieval.
2. **Given** a client not authorized for path `admin/master-key`, **When** the client requests that path, **Then** the broker calls client-admin, receives "denied", and immediately returns an authorization error — no provider call is made.
3. **Given** client-admin is unreachable, **When** the broker receives any request, **Then** the broker denies the request (fail closed) and emits an audit event with an error result.
4. **Given** a client whose authorization was recently revoked in client-admin, **When** the client requests a previously authorized path, **Then** the broker's next call to client-admin reflects the revocation (the broker does not cache authorization results).

---

### User Story 4 - Comprehensive Audit Trail (Priority: P1)

Every step of the secret access flow is audited. Successful retrievals, authorization denials, session validation failures, and provider errors each produce distinct audit events. Audit events include a correlation ID linking the session, client identity, and request trace. Audit emission is best-effort — failures are logged and counted but never block the client response.

**Why this priority**: Co-equal with US-1. Audit is a security and compliance requirement. Without comprehensive audit, operators cannot trace who accessed what, when access was denied, or when infrastructure errors occurred. The best-effort model ensures audit failures do not degrade the primary access flow.

**Independent Test**: Can be fully tested by performing successful and failed access attempts and verifying the correct audit events are emitted for each outcome. Simulate audit subsystem failure and verify the client response is unaffected.

**System Test Requirement**: Start the broker with all dependencies and an audit output directory. Perform a successful secret retrieval and verify a `secret.access` audit event with client ID, path, and correlation ID. Perform an unauthorized request and verify a `secret.access.denied` event. Send a request with an invalid session and verify a `secret.access.unauthenticated` event. Trigger a provider error and verify a `secret.access.error` event that does not contain the secret value or internal backend paths. Verify all events include correlation IDs linking session, client, and request trace.

**Acceptance Scenarios**:

1. **Given** a successful secret retrieval, **When** the operation completes, **Then** a `secret.access` audit event is emitted with the client ID, secret path, provider type, and timestamp.
2. **Given** an authorization denial, **When** the operation completes, **Then** a `secret.access.denied` audit event is emitted with the denial reason from client-admin.
3. **Given** a session validation failure, **When** the operation completes, **Then** a `secret.access.unauthenticated` audit event is emitted.
4. **Given** a provider error during retrieval, **When** the operation completes, **Then** a `secret.access.error` audit event is emitted without leaking the secret value or backend storage paths.
5. **Given** an audit subsystem failure (e.g., disk full), **When** the broker attempts to emit an audit event, **Then** the failure is logged and an audit failure metric is incremented, but the client response is not delayed or altered.
6. **Given** any audit event, **When** it is emitted, **Then** it includes a correlation ID linking the session token, client identity, and request trace.

---

### User Story 5 - Retrieve a Secret via MCP Tool (Priority: P2)

An AI agent operating in an MCP-enabled environment calls the `agentkeeper_secret_get` tool to retrieve a secret by logical path. The MCP tool delegates to the same core service as the HTTP endpoint — identical session validation, authorization, and audit behavior. MCP-specific errors (protocol errors, malformed tool calls) are distinguished from broker-level errors.

**Why this priority**: Important for AI agent ecosystems that use MCP natively, but secondary to the HTTP endpoint. The shared core service means MCP adds minimal incremental scope — it is a thin transport adapter over the same orchestration logic.

**Independent Test**: Can be fully tested by calling the MCP tool with valid and invalid parameters. Verify the same authorization and audit behavior as the HTTP path. Verify MCP protocol errors are reported separately from broker-level errors.

**System Test Requirement**: Start the broker with MCP enabled and all dependencies. Call `agentkeeper_secret_get` with a valid session token and authorized path. Verify the correct secret value is returned in the MCP tool response. Call with an unauthorized path and verify denial. Call with an invalid session token and verify authentication failure. Verify audit events match the HTTP path's behavior. Send a malformed MCP tool call and verify a distinct MCP protocol error.

**Acceptance Scenarios**:

1. **Given** an MCP-connected client with a valid session and authorization, **When** the client calls `agentkeeper_secret_get` with a secret path, **Then** the tool returns the secret value.
2. **Given** an MCP-connected client with valid session but no authorization for the requested path, **When** the client calls `agentkeeper_secret_get`, **Then** the tool returns a structured authorization-denied error.
3. **Given** an MCP-connected client with an invalid session, **When** the client calls `agentkeeper_secret_get`, **Then** the tool returns a structured authentication error.
4. **Given** a malformed MCP tool call (missing required parameters), **When** the broker receives the call, **Then** the broker returns an MCP protocol error distinct from broker-level errors.
5. **Given** an MCP secret access (success or failure), **When** the operation completes, **Then** audit events are emitted identically to the HTTP path.

---

### User Story 6 - Provider Selection and Retrieval (Priority: P2)

The broker selects and calls the configured secret provider based on startup configuration. Initially, only the file-based provider is supported. Provider errors (file not found, decryption failure, I/O error) are mapped to generic error codes that do not expose backend details. The provider can be swapped (e.g., to OpenBao or AWS) without changing client behavior.

**Why this priority**: Important for operator flexibility and future extensibility, but the initial release uses only the file-based provider. The abstraction boundary is critical for ensuring clients are insulated from backend changes.

**Independent Test**: Can be fully tested by configuring the broker with a file-based provider, requesting secrets, and verifying correct retrieval. Trigger provider errors (missing file, corrupted encryption) and verify error responses do not leak backend information.

**System Test Requirement**: Start the broker with a file-based provider. Store secrets at known paths. Request each secret via the broker and verify correct values. Remove a secret file and verify a "not found" error without file path details. Corrupt a secret file and verify a generic error. Verify provider error messages to the client contain only broker-level error codes, not filesystem paths or decryption details.

**Acceptance Scenarios**:

1. **Given** the broker is configured with a file-based provider, **When** the broker starts, **Then** the provider is initialized using the startup configuration.
2. **Given** a successful authorization, **When** the broker calls the provider to retrieve a secret, **Then** the secret value is returned to the client.
3. **Given** a provider error (file not found), **When** the broker receives the error, **Then** the broker returns a generic "secret not found" error to the client without exposing the file path or provider type.
4. **Given** a provider error (decryption failure or I/O error), **When** the broker receives the error, **Then** the broker returns a generic "internal error" to the client while logging the full error detail for operators.
5. **Given** the provider is changed from file-based to a different backend, **When** clients request secrets, **Then** client behavior and response format are unchanged.

---

### User Story 7 - Health and Readiness Monitoring (Priority: P3)

The broker exposes a health endpoint that verifies all critical dependencies: session-manager reachability, client-admin reachability, provider health, and audit subsystem availability. Unhealthy dependencies cause the broker to report unhealthy, enabling Kubernetes to restart unhealthy pods automatically.

**Why this priority**: Required for production deployment but not part of the core secret access flow. Health checks enable automated recovery and operational visibility.

**Independent Test**: Can be fully tested by starting the broker with all dependencies healthy and verifying the health endpoint returns healthy. Stop each dependency individually and verify the health endpoint reports unhealthy with a structured reason identifying the failing dependency.

**System Test Requirement**: Start the broker with all dependencies via Testcontainers. Verify the health endpoint returns healthy status. Stop the session-manager container and verify the health endpoint reports unhealthy, identifying session-manager as the failing dependency. Restart session-manager and verify the health endpoint recovers. Repeat for client-admin and the secret provider.

**Acceptance Scenarios**:

1. **Given** all dependencies (session-manager, client-admin, provider, audit) are healthy, **When** the health endpoint is called, **Then** the broker reports overall healthy status.
2. **Given** the session-manager is unreachable, **When** the health endpoint is called, **Then** the broker reports unhealthy with a reason identifying session-manager.
3. **Given** client-admin is unreachable, **When** the health endpoint is called, **Then** the broker reports unhealthy with a reason identifying client-admin.
4. **Given** the provider reports unhealthy, **When** the health endpoint is called, **Then** the broker reports unhealthy with a reason identifying the provider.
5. **Given** a previously unhealthy dependency recovers, **When** the health endpoint is called again, **Then** the broker reports healthy.

---

### User Story 8 - Deployment Manifests (Priority: P3)

A platform operator deploys the secret-broker using Kustomize manifests consistent with the existing Agentkeeper deployment pattern. The deployment runs as a non-root user with a read-only root filesystem, all capabilities dropped, and health probes configured. Service dependencies (session-manager URL, client-admin URL, provider configuration) are configurable via manifests.

**Why this priority**: Required for production deployment but independent of the application logic. Can be developed and tested separately from the core broker service.

**Independent Test**: Can be validated by applying the Kustomize manifests to a local Kubernetes cluster and verifying the deployment creates the expected resources (Deployment, Service, ConfigMap, NetworkPolicy) with correct security settings.

**System Test Requirement**: Render the Kustomize manifests and verify they produce valid Kubernetes resources. Verify the Deployment specifies non-root user, read-only root filesystem, all capabilities dropped, and health probe configuration pointing to the broker's health endpoint. Verify the ConfigMap contains all required configuration keys. Verify the NetworkPolicy restricts ingress/egress appropriately.

**Acceptance Scenarios**:

1. **Given** the Kustomize base manifests, **When** applied to a Kubernetes cluster, **Then** a Deployment, Service, ConfigMap, and NetworkPolicy are created.
2. **Given** the Deployment manifest, **When** inspected, **Then** the container runs as a non-root user with a read-only root filesystem and all Linux capabilities dropped.
3. **Given** the Deployment manifest, **When** inspected, **Then** liveness and readiness probes are configured to call the broker's health endpoint.
4. **Given** the ConfigMap, **When** inspected, **Then** all service dependency URLs (session-manager, client-admin) and provider configuration are present and configurable.
5. **Given** an operator who needs to change the provider backend URL, **When** the ConfigMap is updated and the deployment is restarted, **Then** the broker uses the new configuration without code changes.

---

### Edge Cases

- What happens when the session token is syntactically valid but has been revoked mid-request (race condition between session validation and revocation)? The broker relies on the session-manager's current state; if the session was valid at validation time, the request proceeds. Revocations take effect on the next request.
- What happens when client-admin returns an unexpected response (e.g., malformed JSON, HTTP 500)? The broker treats any non-success response from client-admin as a deny (fail closed) and emits an error audit event.
- What happens when the provider returns a secret larger than 1 MiB? The broker rejects the response and returns a size-exceeded error to the client, never transmitting partial secret data.
- What happens when multiple transports (HTTP and MCP) receive requests for the same secret simultaneously? Both requests are processed independently through the same core service. No locking or deduplication occurs — each request follows the full validation/authorization/retrieval/audit flow.
- What happens when the audit output directory is full or inaccessible? Audit emission fails, the failure is logged and the `broker.audit.emit.failures` metric is incremented. The client response is returned normally (best-effort audit).
- What happens when the broker receives a request with no session token at all? The broker returns an authentication error immediately without contacting the session-manager.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide a unified entry point for secret access that validates sessions, checks authorization, retrieves secrets, and emits audit events in a fixed ordering: session validation → authorization → provider retrieval → audit.
- **FR-002**: System MUST validate every request against an active session before any authorization or provider access occurs.
- **FR-003**: System MUST check authorization with the client-admin service for every request and MUST NOT cache authorization results in the broker.
- **FR-004**: System MUST deny all requests when session-manager or client-admin is unreachable (fail-closed behavior).
- **FR-005**: System MUST support secret retrieval via both an HTTP endpoint and an MCP tool, using a shared core service layer for identical behavior.
- **FR-006**: System MUST map all provider errors to generic broker-level error codes and MUST NOT expose backend storage details, file paths, or provider type information in client-facing error responses.
- **FR-007**: System MUST emit distinct audit events for each access outcome: success (`secret.access`), authorization denial (`secret.access.denied`), session failure (`secret.access.unauthenticated`), and provider error (`secret.access.error`).
- **FR-008**: System MUST include a correlation ID in every audit event linking the session token, client identity, and request trace.
- **FR-009**: System MUST follow a best-effort audit emission pattern: audit failures are logged and counted but MUST NOT block or delay client responses.
- **FR-010**: System MUST reject secrets exceeding 1 MiB with a clear size-exceeded error.
- **FR-011**: System MUST expose a health endpoint verifying session-manager reachability, client-admin reachability, provider health, and audit subsystem availability.
- **FR-012**: System MUST use a categorized error model distinguishing authentication failures, authorization failures, secret-not-found, internal errors, dependency unavailability, and service unavailability — each with fixed client-facing messages.
- **FR-013**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-014**: System MUST emit structured logs, metrics, and traces for the primary flow and critical failure paths.
- **FR-015**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns.
- **FR-016**: System MUST provide Kustomize deployment manifests following the established Agentkeeper pattern (non-root user, read-only filesystem, dropped capabilities, health probes).
- **FR-017**: System MUST select the configured secret provider at startup based on configuration (initially file-based only) and MUST support provider replacement without client-facing changes.
- **FR-018**: System MUST run on port `:8082` consistent with the approved port scheme (secret-provider `:8080`, client-admin `:8081`, secret-broker `:8082`, session-manager `:8083`, client-auditor `:8085`).

### Key Entities

- **Access Request**: A normalized request for a secret, containing the session token (for identity resolution) and the logical secret path. Transport-independent — both HTTP and MCP produce the same request structure.
- **Access Response**: The result of a secret access attempt, containing the secret value on success or a categorized error on failure. Includes metadata (access timestamp, correlation ID) but never backend details.
- **Broker Error**: A categorized error with a fixed client-facing message. Six categories: authentication failure (invalid/expired session), authorization failure (access denied), secret not found, internal error (provider failure), dependency unavailable (session-manager or client-admin unreachable), and service unavailable (broker itself unhealthy).
- **Audit Event**: A structured record of an access attempt, including the event type, client identity, secret path, result, correlation ID, and timestamp. Four event types: `secret.access`, `secret.access.denied`, `secret.access.unauthenticated`, `secret.access.error`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A client with a valid session and authorization can retrieve a secret through the broker in a single request, receiving the correct value without any knowledge of the backend storage system.
- **SC-002**: 100% of secret access attempts (success and failure) produce an audit event with a correlation ID, verifiable by inspecting the audit output after a test run.
- **SC-003**: Unauthorized requests are denied without triggering any provider retrieval, verifiable by checking that no provider-level activity occurs for denied requests.
- **SC-004**: When any critical dependency (session-manager, client-admin) is unavailable, 100% of requests are denied (fail closed) — zero requests succeed during dependency outage.
- **SC-005**: Error responses to clients never contain backend storage paths, provider type details, or internal identifiers, verifiable by inspecting all error response bodies.
- **SC-006**: The MCP tool and HTTP endpoint produce identical authorization, audit, and error behavior for the same access request, verifiable by running the same test scenarios through both transports and comparing outcomes.
- **SC-007**: The health endpoint correctly reports unhealthy status within one health check interval of a dependency becoming unavailable, verifiable by stopping a dependency and polling the health endpoint.
- **SC-008**: Each user story has at least one passing end-to-end system test using Testcontainers.

## Assumptions

- Session-manager (GH #2) exposes a session validation endpoint that accepts a session token and returns the associated client identity (client ID). The broker consumes this as an external service.
- Client-admin (GH #4) exposes an authorization check endpoint that accepts a client ID and secret path and returns an allow/deny decision. Client-admin is responsible for caching authorization results with a 30-second TTL.
- Secret-provider (GH #5) provides a provider interface for secret retrieval, health checking, and initialization. The file-based implementation supports optional AES-256-GCM encryption.
- Client-auditor (GH #3) provides a shared audit package for emitting structured audit events to append-only files.
- The broker operates as a single-replica service initially. Multi-replica horizontal scaling is out of scope.
- The broker does not cache secrets — every request goes through the full flow to the provider.
- Batch secret retrieval (multiple paths in one request) is deferred to a future release.
- mTLS between services is deferred to the service mesh layer, consistent with existing Agentkeeper service-to-service communication.
- The MCP transport uses stdio initially. HTTP-based MCP transport (SSE/Streamable HTTP) is deferred.
- Secret write/delete operations are not exposed through the broker. The broker is read-only; write operations use the provider library directly.
