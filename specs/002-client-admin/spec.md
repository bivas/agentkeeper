# Feature Specification: Client Admin Service

**Feature Branch**: `002-client-admin`
**Created**: 2026-04-13
**Status**: Draft
**Input**: Client Admin Service — client registration with UUID generation, role management (full CRUD via API), client-role assignment, path authorization rules, authorization check API for secret-broker consumption, PostgreSQL-backed persistence, audit event emission, Kustomize deployment, and observability.

## User Scenarios & Testing *(mandatory)*

### User Story 1 — Register a New Client (Priority: P1)

A platform operator setting up Agentkeeper for a team of AI agents creates a new client via the admin API with a display name and optional metadata. The platform generates a unique identifier and the client becomes immediately queryable. An audit event is emitted to the client-auditor.

**Why this priority**: Without registered client identities, no other capability (role assignment, path authorization, authorization checks) can function. Client registration is the foundational identity operation that the entire platform depends on.

**Independent Test**: Can be fully tested by creating a client, retrieving it, and verifying the audit trail. Delivers the core identity backbone that all downstream stories depend on.

**System Test Requirement**: Spin up the client-admin service with a PostgreSQL container and a client-auditor container. Create a client via the admin API, retrieve it, and verify the audit event was emitted correctly.

**Acceptance Scenarios**:

1. **Given** the service is running and healthy, **When** an operator submits a valid client creation request with a display name, **Then** the system returns the created client with a system-generated UUID, active status, and timestamps.
2. **Given** the service is running, **When** an operator submits a creation request with a display name that already exists among active clients, **Then** the system rejects the request with a conflict error.
3. **Given** the service is running, **When** an operator submits a creation request with metadata, **Then** the metadata is persisted and returned when the client is retrieved.
4. **Given** a client was just created, **When** the operator queries for that client, **Then** the client is immediately available with all submitted fields.
5. **Given** a client was just created, **When** the audit log is checked, **Then** a `client.create` event exists with the client's ID and the operator's actor information.

---

### User Story 2 — Manage Path Authorization Rules (Priority: P1)

A platform operator grants or revokes access to logical secret paths for a specific client. Rules support exact paths and prefix wildcards. Each change emits an audit event.

**Why this priority**: Path authorization is the core value proposition of client-admin — without it, the secret-broker cannot enforce access control. This is a P1 co-equal with client registration because together they form the minimum viable authorization system.

**Independent Test**: Can be tested by creating a client, granting path rules, and verifying the rules are persisted and retrievable. Delivers fine-grained path-level access control.

**System Test Requirement**: Spin up client-admin with PostgreSQL. Create a client, grant exact and wildcard path rules, verify they are queryable, then revoke one and confirm it is removed. Verify audit events for each grant and revoke.

**Acceptance Scenarios**:

1. **Given** an active client exists, **When** an operator grants an exact path rule (e.g., `payments/db-password`), **Then** the rule is persisted with the client, path pattern, and an `allow` effect.
2. **Given** an active client exists, **When** an operator grants a prefix wildcard rule (e.g., `payments/*`), **Then** the rule is persisted and matches all sub-paths under that prefix.
3. **Given** a path rule exists for a client, **When** an operator revokes that rule, **Then** the rule is removed and no longer appears in the client's profile.
4. **Given** a client already has a rule for a specific path pattern, **When** an operator tries to grant the same pattern again, **Then** the system rejects the duplicate with a conflict error.
5. **Given** a soft-deleted client, **When** an operator tries to grant a path rule, **Then** the system rejects the request because the client is not active.
6. **Given** a path rule was just granted, **When** the audit log is checked, **Then** a `client.path.grant` event exists. Similarly, revocations produce a `client.path.revoke` event.

---

### User Story 3 — Check Path Authorization (Priority: P1)

The secret-broker service (or any internal consumer) calls a fast authorization API to check whether a specific client is allowed to access a given logical secret path. The response includes an allowed/denied decision with the matching rule. The authorization model is default-deny — clients have no access until explicitly granted.

**Why this priority**: This is the API that the secret-broker will consume in its hot path. Without it, the platform cannot enforce access control on secret requests. Co-equal P1 with registration and path rules.

**Independent Test**: Can be tested by creating a client, granting path rules, and calling the authorization check API with various paths. Delivers the real-time authorization decision that the secret-broker depends on.

**System Test Requirement**: Spin up client-admin with PostgreSQL. Create a client, grant path rules, then exercise the authorization check API with matching paths, non-matching paths, prefix wildcards, and a soft-deleted client. Verify all decisions are correct under the default-deny model.

**Acceptance Scenarios**:

1. **Given** a client has an exact path rule `payments/db-password`, **When** the authorization check is called for that exact path, **Then** the response is `allowed: true` with the matching rule.
2. **Given** a client has a prefix wildcard rule `payments/*`, **When** the check is called for `payments/api-key`, **Then** the response is `allowed: true`.
3. **Given** a client has no matching path rules, **When** the check is called for any path, **Then** the response is `allowed: false` (default-deny).
4. **Given** a client has status `deleted`, **When** the check is called, **Then** the response is `denied` with reason "client not active".
5. **Given** a client has both an exact rule and a prefix wildcard that could match, **When** the check is called for the exact path, **Then** the exact match takes precedence.
6. **Given** the authorization data is cached, **When** a path rule is granted or revoked, **Then** the cache is invalidated and subsequent checks reflect the updated rules within seconds.

---

### User Story 4 — Assign and Revoke Roles (Priority: P2)

A platform operator assigns one or more roles to a registered client to classify its access level. Roles can also be revoked. Duplicate assignments are idempotent. Each assignment and revocation emits an audit event.

**Why this priority**: Role assignment enriches client identity with classification data. While the initial authorization model is path-based (not role-based), roles are recorded and exposed in client profiles and audit events, preparing the platform for future role-based policies.

**Independent Test**: Can be tested by creating a client, assigning roles, verifying the assignments, and revoking one. Delivers role classification for audit visibility and future policy support.

**System Test Requirement**: Spin up client-admin with PostgreSQL. Create a client and roles, assign roles, verify idempotent re-assignment, revoke a role, and verify audit events for each operation.

**Acceptance Scenarios**:

1. **Given** an active client and an existing role, **When** an operator assigns the role to the client, **Then** the assignment is persisted and visible in the client's profile.
2. **Given** a client already has a role assigned, **When** the same role is assigned again, **Then** the operation is idempotent (no error, no duplicate).
3. **Given** a client has a role assigned, **When** the operator revokes that role, **Then** the assignment is removed.
4. **Given** a soft-deleted client, **When** an operator tries to assign a role, **Then** the request is rejected.
5. **Given** a role assignment was just made, **When** the audit log is checked, **Then** a `client.role.assign` event exists. Revocations produce a `client.role.revoke` event.

---

### User Story 5 — Manage Roles via API (Priority: P2)

A platform operator creates, lists, and deletes roles through the admin API. Seed roles (reader, writer, admin) are pre-created during setup. Additional custom roles can be created at runtime. Roles can only be deleted if no clients are currently assigned to them.

**Why this priority**: Role CRUD was expanded to full API scope by board decision (Q-4). It supports dynamic role management beyond the initial seed set, enabling operators to define custom access classifications.

**Independent Test**: Can be tested by listing seed roles, creating a custom role, listing again to confirm, and attempting to delete a role with and without assigned clients.

**System Test Requirement**: Spin up client-admin with PostgreSQL. Verify seed roles exist after migration. Create a custom role, list all roles, assign it to a client, attempt deletion (expect rejection), unassign, then delete successfully.

**Acceptance Scenarios**:

1. **Given** the service starts for the first time, **When** migrations complete, **Then** the seed roles `reader`, `writer`, and `admin` exist.
2. **Given** the service is running, **When** an operator creates a new role with a unique name, **Then** the role is persisted and appears in the role list.
3. **Given** a role with a duplicate name exists, **When** an operator tries to create another with the same name, **Then** the system rejects with a conflict error.
4. **Given** a role with no assigned clients, **When** an operator deletes it, **Then** the role is removed.
5. **Given** a role assigned to at least one client, **When** an operator tries to delete it, **Then** the system rejects the deletion to protect referential integrity.

---

### User Story 6 — Remove a Client (Priority: P2)

A platform operator decommissioning an agent soft-deletes the client. The client can no longer pass authorization checks. The client's audit history is preserved. The client record remains queryable with a `deleted` status indicator.

**Why this priority**: Client removal completes the identity lifecycle. It is essential for operational hygiene but depends on registration (US-1) being in place first.

**Independent Test**: Can be tested by creating a client, soft-deleting it, verifying authorization is denied, and confirming the client is still retrievable with deleted status.

**System Test Requirement**: Spin up client-admin with PostgreSQL. Create a client with path rules, soft-delete it, verify authorization checks return denied, verify the client is still retrievable with `deleted` status, and verify the `client.delete` audit event.

**Acceptance Scenarios**:

1. **Given** an active client, **When** the operator soft-deletes the client, **Then** the client's `deletedAt` is set and status becomes `deleted`.
2. **Given** a soft-deleted client, **When** an authorization check is performed, **Then** the result is `denied` with reason "client not active".
3. **Given** a soft-deleted client, **When** the operator retrieves the client, **Then** the client is returned with a `deleted` status indicator and preserved metadata.
4. **Given** a soft-deleted client, **When** the audit log is checked, **Then** a `client.delete` event exists.
5. **Given** a client that does not exist, **When** the operator tries to delete it, **Then** the system returns a not-found error.

---

### User Story 7 — Retrieve Client Details (Priority: P3)

A platform operator or the secret-broker service retrieves a client's full profile including metadata, roles, and active path rules. Soft-deleted clients are returned with their status indicator.

**Why this priority**: Read-only retrieval supports debugging, operational inspection, and service-to-service lookups. It is lowest priority because it does not alter system state.

**Independent Test**: Can be tested by creating a client with roles and path rules, then retrieving the full profile and verifying all fields.

**System Test Requirement**: Spin up client-admin with PostgreSQL. Create a client, assign roles, grant path rules, retrieve the full profile, and verify all associated data is present and correctly structured.

**Acceptance Scenarios**:

1. **Given** a client with roles and path rules, **When** the operator retrieves the client, **Then** the response includes the full profile with metadata, roles, and active path rules.
2. **Given** a soft-deleted client, **When** the operator retrieves it, **Then** the response includes the client with `deleted` status and all historical data intact.
3. **Given** a non-existent client ID, **When** the operator tries to retrieve it, **Then** the system returns a not-found error.

---

### Edge Cases

- What happens when the database becomes unavailable during an operation? The system fails closed — returns 503 errors and marks itself unhealthy so the orchestrator can restart the pod.
- What happens when the client-auditor is unreachable during a lifecycle operation? The admin operation succeeds (best-effort audit). The failure is logged, a metric is incremented, but the operation is not blocked.
- What happens when an authorization check is requested for a client ID that does not exist? The system returns `denied` with reason "client not found" (default-deny).
- What happens when a path rule uses a pattern with special characters outside the allowed syntax? The system rejects the request with a validation error.
- What happens when the authorization cache contains stale data? Cache entries expire after a short TTL. Path rule mutations explicitly invalidate the cache for the affected client.
- What happens when concurrent requests try to create clients with the same display name? The unique constraint at the data layer ensures only one succeeds; the other receives a conflict error.
- What happens when an operator tries to delete a seed role? Seed roles follow the same deletion rules as custom roles — deletable only if no clients are assigned.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST allow platform operators to create clients with a display name and optional metadata, returning a system-generated UUID.
- **FR-002**: System MUST enforce unique display names across active (non-deleted) clients.
- **FR-003**: System MUST support soft-deletion of clients, setting a deletion timestamp while preserving all historical data.
- **FR-004**: System MUST allow retrieval of any client's full profile including roles, path rules, and status.
- **FR-005**: System MUST support creating, listing, and deleting roles via the admin API, with seed roles pre-created during initial setup.
- **FR-006**: System MUST prevent deletion of roles that are currently assigned to any client.
- **FR-007**: System MUST allow assigning and revoking roles on active clients, with idempotent assignment behavior.
- **FR-008**: System MUST reject role assignments and path rule grants on soft-deleted clients.
- **FR-009**: System MUST allow granting and revoking path authorization rules on active clients, supporting exact path matching and prefix wildcard matching.
- **FR-010**: System MUST enforce a default-deny authorization model — clients have no access until explicitly granted via path rules.
- **FR-011**: System MUST provide an authorization check endpoint that evaluates whether a client can access a given path, returning an allowed/denied decision with the matching rule or denial reason.
- **FR-012**: System MUST prioritize exact path matches over prefix wildcard matches during authorization evaluation.
- **FR-013**: System MUST deny authorization checks for clients that are not in `active` status.
- **FR-014**: System MUST cache authorization data in memory with a short TTL and invalidate the cache when path rules are modified.
- **FR-015**: System MUST emit audit events to the client-auditor for all lifecycle operations: client create, client delete, role assign, role revoke, path grant, path revoke.
- **FR-016**: System MUST use best-effort audit emission — log failures and increment a failure metric, but never block the admin operation on audit delivery failure.
- **FR-017**: System MUST persist all data in a relational database with versioned schema migrations.
- **FR-018**: System MUST fail closed when the database is unavailable — return 503 on all endpoints and report unhealthy on the health probe.
- **FR-019**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-020**: System MUST emit structured logs, metrics, and traces for the primary flow and critical failure paths.
- **FR-021**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns.
- **FR-022**: System MUST include `suspended` as a valid client status in the data model, even though suspend/unsuspend operations are deferred.
- **FR-023**: System MUST support Kubernetes deployment via Kustomize manifests with configurable overlays.
- **FR-024**: System MUST expose a health check endpoint that verifies database connectivity.
- **FR-025**: System MUST shut down gracefully — stop accepting new requests, complete in-flight work, and close database connections cleanly.
- **FR-026**: System MUST defer admin API authentication to the service mesh layer (no built-in auth).

### Key Entities

- **Client**: A registered consumer of the secret management platform (AI agent, operator tooling, or system process). Identified by a system-generated UUID. Carries a display name, optional metadata, and a lifecycle status (active, suspended, deleted).
- **Role**: A named capability that can be assigned to clients. Pre-seeded roles (reader, writer, admin) exist out of the box; operators can create additional custom roles. Identified by UUID with a unique lowercase name.
- **ClientRole**: The assignment of a role to a client. Records who made the assignment and when. A client can have multiple roles; a role can be assigned to multiple clients.
- **PathRule**: A client-level authorization rule granting access to a logical secret path or path prefix. Supports exact match (`payments/db-password`) and prefix wildcard (`payments/*`). Only `allow` effect in the initial version; deny rules are deferred.

**Entity Relationships**:
- A Client has zero or more Roles (via ClientRole join)
- A Client has zero or more PathRules
- Authorization evaluation: exact match first, then longest prefix match, then default-deny

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Operators can register a new client and have it available for authorization checks within seconds of creation.
- **SC-002**: Authorization check decisions return within 10 milliseconds (p99) when authorization data is cached.
- **SC-003**: The system correctly enforces the default-deny model — 100% of authorization checks for clients without matching path rules return denied.
- **SC-004**: All 7 user stories have at least one passing end-to-end system test using Testcontainers with a real database instance.
- **SC-005**: Soft-deleted clients are immediately blocked from passing authorization checks with zero manual intervention.
- **SC-006**: Audit events are emitted for every lifecycle-changing operation, with failures logged and metriced but never blocking the operation.
- **SC-007**: The system recovers from database unavailability within the orchestrator's restart cycle — health probe detects the failure and the pod is restarted automatically.
- **SC-008**: Seed roles are available immediately after initial deployment without manual setup.
- **SC-009**: Cache invalidation ensures that path rule changes are reflected in authorization checks within the configured TTL window.

## Assumptions

- PostgreSQL is provided externally by the operator (cloud-hosted or self-managed). The client-admin service does not manage the database lifecycle.
- The client-auditor service (001) is deployed and available for audit event emission. If unavailable, audit failures are non-blocking (best-effort).
- Admin API authentication is handled by the service mesh or network policy layer. The client-admin service does not implement its own authentication.
- The secret-broker service will be the primary consumer of the authorization check API, but the API is not restricted to a single consumer.
- The client-admin service runs as a single replica per environment; horizontal scaling and leader election are out of scope for the initial version.
- Logical secret paths are opaque strings from client-admin's perspective — no validation against actual secret backend paths is performed.
- The `suspended` status is included in the data model for forward compatibility, but the suspend/unsuspend API endpoints are deferred to a follow-up feature.
- Role-based authorization policies (e.g., "all clients with role X can access path Y") are deferred. Only client-level path rules are evaluated in this version.
- Deny rules in path authorization are deferred. Only `allow` rules are supported initially.
- The service listens on a separate port from client-auditor to allow co-location in the same cluster without port conflicts.

## Board Decisions Reference

| # | Decision | Impact |
|---|----------|--------|
| Q-1 | Admin API auth deferred to service mesh | No built-in authentication; flag for CISO review |
| Q-2 | In-memory authorization cache with 30s TTL + explicit invalidation | Cache design is part of the implementation |
| Q-3 | `suspended` status in schema, suspend/unsuspend API deferred | Include status enum value, defer endpoints |
| Q-4 | Role CRUD via API (create, list, delete) | Expanded scope — role management endpoints are in scope |
| Q-5 | Best-effort audit emission | Log failure, increment metric, don't block operation |
| Q-6 | Fail-closed on PostgreSQL failure (503, let K8s restart) | Health probe + fail-closed error handling |
| Q-7 | Client-level path rules (role-based policies deferred) | Only client-level path rules evaluated |
