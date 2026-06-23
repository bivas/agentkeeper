# Feature Specification: Operator Dashboard BFF — Users Endpoints

**Feature Branch**: `023-bff-users`

**Created**: 2026-06-22

**Status**: Draft

**Input**: GitHub issue #27 — `[dashboard-api] BFF Users endpoints — /api/users/*` (Parent epic #16, chunk 7.3, PRD ref FR-001–008, FR-030–041, FR-100–108; acceptance AC-01–AC-08, AC-10, AC-14)

## Overview

This feature adds the Users slice of the Operator Dashboard's backend-for-frontend (BFF). It powers the dashboard's Users tab — the full client lifecycle: list and search clients, create and delete clients, manage their roles and path-rules, mint and revoke API keys and credentials, and revoke all of a client's sessions.

The BFF is a thin fan-out: it holds no data of its own. It composes responses from the existing client administration and session management services. Every mutating action records a two-event audit trail (an operator-intent event linked to the underlying service event) so the audit log shows both "what the operator asked for" and "what the system did", and secret material returned during key/credential creation is shown once and never logged.

This slice depends on the BFF meta/identity foundation (#30) for operator-identity extraction and downstream identity-threading.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Browse and find clients (Priority: P1)

An operator opens the Users tab and sees a list of clients. They can page through the list, filter by status, and search by name to quickly find a specific client.

**Why this priority**: The list is the entry point of the Users tab; nothing else in the tab is reachable without it.

**Independent Test**: Request the clients list with paging, a status filter, and a name search and confirm the returned set matches the client administration service's list for those criteria.

**Acceptance Scenarios**:

1. **Given** clients exist, **When** the list endpoint is called, **Then** it returns a paged set of clients sourced from the client administration service.
2. **Given** a status filter and/or a name search term, **When** the list endpoint is called, **Then** only matching clients are returned.
3. **Given** the list endpoint is a read, **When** it is called, **Then** no audit event is emitted.

---

### User Story 2 - View a client's full profile (Priority: P1)

An operator selects a client and sees a single consolidated view: the client's details, its assigned roles, its path-rules, its API keys, and how many sessions it currently has active.

**Why this priority**: The composite detail view is the hub from which every client management action is performed; it must aggregate data that today lives across two services into one response.

**Independent Test**: Request a client's detail and confirm the response contains the client, its roles, its path-rules, its API keys, and an active-session count, each consistent with the underlying services.

**Acceptance Scenarios**:

1. **Given** a client with roles, path-rules, API keys, and active sessions, **When** the client-detail endpoint is called, **Then** the response composes the client record, its roles, its path-rules, its API keys, and the active-session count.
2. **Given** a client with no roles/path-rules/keys/sessions, **When** the detail endpoint is called, **Then** the corresponding collections are empty and the active-session count is zero.
3. **Given** the detail endpoint is a read, **When** it is called, **Then** no audit event is emitted.

---

### User Story 3 - Create and delete clients (Priority: P1)

An operator can onboard a new client and, when needed, delete a client. Each action is attributed to the operator and recorded as a paired audit trail.

**Why this priority**: Create/delete are the core lifecycle operations and the canonical examples of the two-event audit pattern.

**Independent Test**: Create a client and confirm both an operator-intent event and the underlying creation event are recorded and linked; delete a client and confirm the same paired-audit behavior.

**Acceptance Scenarios**:

1. **Given** valid client details, **When** the create endpoint is called, **Then** the client is created via the client administration service and a paired audit trail (operator-intent linked to the service event) is recorded.
2. **Given** an existing client, **When** the delete endpoint is called, **Then** the client is deleted and a paired audit trail is recorded.
3. **Given** a downstream failure during create or delete, **When** the action is attempted, **Then** an operator-intent event is still recorded with a result reflecting the real (failed) outcome.

---

### User Story 4 - Manage roles and path-rules (Priority: P2)

An operator can assign and revoke roles on a client, and grant and revoke path-rules. Each change is operator-attributed and paired-audited.

**Why this priority**: Roles and path-rules govern what a client can do; managing them is essential to the lifecycle, building on the detail view.

**Independent Test**: Assign then revoke a role, and grant then revoke a path-rule, confirming each emits a correctly-verbed paired audit trail.

**Acceptance Scenarios**:

1. **Given** a client and a role, **When** the role is assigned then revoked, **Then** each action is applied via the client administration service and recorded as a paired audit trail with the matching verb.
2. **Given** a client and a path-rule, **When** the rule is granted then revoked, **Then** each action is applied and recorded as a paired audit trail with the matching verb.

---

### User Story 5 - Mint and revoke secrets safely (Priority: P1)

An operator can create an API key or a credential for a client and is shown the secret value exactly once; they can also revoke an API key. The raw secret is never written to logs, traces, or the audit record.

**Why this priority**: Secret handling is the highest-risk part of the lifecycle; a leak of key/credential material would be a serious security failure, so the one-time-display and redaction guarantees are critical.

**Independent Test**: Create an API key and a credential and confirm the secret is returned once in the response while logs/traces/audit contain only non-secret identifiers; revoke an API key and confirm the paired audit trail.

**Acceptance Scenarios**:

1. **Given** a client, **When** an API key is created, **Then** the raw key value is returned exactly once and the audit record contains only the key's identifier/prefix — never the raw key.
2. **Given** a client, **When** a credential is created, **Then** the secret value is returned exactly once and the audit record contains only the credential's identifier — never the raw secret.
3. **Given** any API key or credential creation, **When** it is processed, **Then** the request and response bodies are not written to logs or traces.
4. **Given** an existing API key, **When** it is revoked, **Then** the revocation is applied and recorded as a paired audit trail.

---

### User Story 6 - Revoke all of a client's sessions (Priority: P2)

An operator can revoke every active session for a client in one action and is told how many sessions were revoked.

**Why this priority**: A fast "cut off this client now" control is important for incident response; it builds on the lifecycle but is a distinct safety action.

**Independent Test**: Revoke all sessions for a client with active sessions and confirm the count returned matches the number revoked and a paired audit trail is recorded.

**Acceptance Scenarios**:

1. **Given** a client with active sessions, **When** revoke-all-sessions is called, **Then** all are revoked via the session management service, the revoked count is returned, and a paired audit trail is recorded.
2. **Given** a client with no active sessions, **When** revoke-all-sessions is called, **Then** a zero count is returned and the action still records its operator-intent event.

---

### Edge Cases

- What happens when a mutation's downstream service fails? The operator-intent audit event is still recorded, with a result status reflecting the real outcome.
- What happens to the raw secret after the one-time response? It is never persisted to logs, traces, or audit; only non-secret identifiers (key id/prefix, credential id) are retained.
- What happens when a composite detail sub-fetch (roles, path-rules, keys, session count) fails while others succeed? The detail response **fails closed**: it surfaces the failure (`502 upstream_error` / `503 upstream_unavailable`, naming the failing upstream) rather than silently returning a partial profile. *(Resolved in planning — fail-closed per research R6.)*
- What happens when listing with a search term that matches nothing? An empty page is returned (not an error).
- What happens when a read endpoint is called? No audit event is emitted for reads.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The BFF MUST expose a clients list with paging, a status filter, and a name substring search, sourced from the client administration service.
- **FR-002**: The BFF MUST expose client creation and client deletion that fan out to the client administration service.
- **FR-003**: The BFF MUST expose a composite client-detail response combining the client record, its roles, its path-rules, its API keys, and its active-session count.
- **FR-004**: The BFF MUST expose role assignment and role revocation for a client.
- **FR-005**: The BFF MUST expose path-rule grant and path-rule revocation for a client.
- **FR-006**: The BFF MUST expose API-key creation and API-key revocation for a client via the session management service.
- **FR-007**: The BFF MUST expose credential creation for a client via the session management service.
- **FR-008**: The BFF MUST expose revoke-all-sessions for a client and return the number of sessions revoked.
- **FR-009**: API-key creation MUST return the raw key value exactly once; credential creation MUST return the secret value exactly once.
- **FR-010**: Every mutating action MUST record a two-event audit trail: a BFF operator-intent event linked by a shared correlation to the underlying service event.
- **FR-011**: The operator-intent event MUST use the action-specific verb (client create/delete, role assign/revoke, path-rule grant/revoke, API-key create/revoke, credential create, sessions revoke-all).
- **FR-012**: The operator-intent event MUST be recorded even when the downstream action fails, with a result status reflecting the real outcome.
- **FR-013**: API-key and credential creation MUST NOT write request or response bodies to logs or traces; the operator-intent audit record MUST contain only non-secret identifiers (key id/prefix, credential id) and never the raw secret.
- **FR-014**: Read endpoints (list, detail) MUST NOT emit audit events.
- **FR-015**: Every mutating action MUST be attributed to the acting operator, and the operator's identity MUST be conveyed to the backend services on each downstream call.

### Key Entities *(include if feature involves data)*

- **Client (User)**: The managed entity — its identity, status, and metadata as exposed by the client administration service.
- **Role Assignment**: A role granted to a client.
- **Path-Rule**: An access rule granted to a client.
- **API Key**: A client credential whose raw value is shown once at creation; only its identifier/prefix is retained afterwards.
- **Credential**: A client secret whose value is shown once at creation; only its identifier is retained afterwards.
- **Composite Client Detail**: The aggregated view combining client, roles, path-rules, API keys, and active-session count.
- **Operator-Intent Audit Event**: The BFF-side record of what the operator asked to do, linked by correlation to the underlying service event.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of mutating actions record both an operator-intent event and a linked underlying service event sharing one correlation — the request's **W3C trace ID** (the durable shared value, since downstream emitters do not yet stamp a `CorrelationID` field; see research R3). The operator-intent event's `CorrelationID` is set to that trace ID, and the same trace context is propagated to the downstream call so both events live under one trace.
- **SC-002**: 100% of mutating actions that fail downstream still record an operator-intent event with a result status reflecting the failure.
- **SC-003**: 0 raw API-key or credential values appear in logs, traces, or audit records across all key/credential operations.
- **SC-004**: Raw secret values are returned in exactly one response (at creation) and never again.
- **SC-005**: The composite client-detail response includes all five parts (client, roles, path-rules, API keys, active-session count) for 100% of existing clients.
- **SC-006**: 0 audit events are emitted for read endpoints.
- **SC-007**: The clients list returns results consistent with the client administration service for all combinations of paging, status filter, and name search.

## Assumptions

- This slice depends on the BFF meta/identity foundation (#30) for operator-identity extraction and the downstream identity-threading used to attribute backend audit events.
- The BFF is a thin fan-out and stores no data; all persistence remains in the client administration and session management services.
- The downstream endpoints exist (the clients list was delivered in Wave 1; create/delete, roles, path-rules, API keys, credentials, and revoke-by-client already exist on the services).
- The two-event audit pattern (operator-intent linked by correlation to the service event) is the agreed approach for operator-attributable mutations across the dashboard.
- Showing key/credential secrets exactly once at creation, with redaction everywhere else, is the required handling for secret material.
- Backend services already attribute audit events from forwarded operator identity; this slice forwards that identity and adds the operator-intent events.
- **Active-session count derivation (no downstream count endpoint)**: the session management service's list endpoint requires a bounded time range (start/end, capped at 7 days, applied to session creation time) and exposes no count endpoint. The composite detail's `activeSessionCount` is therefore derived by summing a client's active sessions across consecutive ≤7-day creation-time windows back to a configurable lookback horizon. This preserves the "active session count" meaning of SC-005; when the bound is reached (a per-window page cap or sessions older than the horizon) the count is returned as a documented lower bound with a `capped` indicator rather than a silent undercount (see research R8). No change to the metric's intent.
- **Glossary — `/api/users/*` vs "client"**: the operator-facing route namespace is `users` (the dashboard's "Users" tab), while the domain entity managed by the client administration service is the **client**. "User" (the route/tab label) and "Client" (the entity) refer to the same managed thing throughout this spec; the namespace difference is presentational only and intentionally **not** renamed.
