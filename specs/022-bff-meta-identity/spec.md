# Feature Specification: Operator Dashboard BFF — Meta Endpoints & Operator Identity

**Feature Branch**: `022-bff-meta-identity`

**Created**: 2026-06-22

**Status**: Draft

**Input**: GitHub issue #30 — `[dashboard-api] BFF Meta endpoints — /api/roles, /api/me + operator identity` (Parent epic #16, chunk 7.3, PRD ref FR-010–017, FR-035; acceptance AC-02)

## Overview

This feature introduces the foundation of the Operator Dashboard's backend-for-frontend (BFF): the operator-identity layer plus two metadata endpoints that the dashboard relies on. It is the first slice of the BFF and is a prerequisite for the Users, Sessions, and Audit BFF slices (#27, #28, #29), because every one of those reuses the operator-identity extraction and the downstream identity-threading defined here.

The BFF is a thin fan-out: it holds no data of its own. The meta layer exposes the role catalog (read-through to the existing client-admin role list) and the current operator's identity, and it establishes how the dashboard authenticates operators and how their identity is carried to the backend services for audit attribution.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Identify the signed-in operator (Priority: P1)

An operator opens the dashboard. The interface must be able to show who they are signed in as (their name, and email when available), sourced from the trusted identity the upstream proxy injects on each request. No login form, password prompt, or account system is presented by the dashboard.

**Why this priority**: Knowing the acting operator is the foundation of the whole dashboard — it powers the identity widget in the header and underpins actor attribution for every mutating action in the other BFF slices. Without it, nothing else can correctly record "who did it".

**Independent Test**: Issue a request for the current-operator endpoint with operator identity present on the request, and confirm it returns the operator's name (and email when supplied).

**Acceptance Scenarios**:

1. **Given** a request carrying the operator's identity, **When** the current-operator endpoint is called, **Then** it returns the operator's name and email derived from that identity.
2. **Given** a request carrying only the operator's name (no email), **When** the current-operator endpoint is called, **Then** it returns the name with an empty/absent email and still succeeds.

---

### User Story 2 - Reject unauthenticated requests in production (Priority: P1)

When the dashboard runs in production, any request that arrives without trusted operator identity must be rejected as unauthorized, so the dashboard is never usable anonymously.

**Why this priority**: Operator attribution and access both depend on identity always being present in production; an anonymous request must never reach a backend service or be attributed to a real operator.

**Independent Test**: Issue a request with no operator identity while in production mode and confirm it is rejected as unauthorized; repeat with identity present and confirm it is accepted.

**Acceptance Scenarios**:

1. **Given** production mode and a request with no operator identity, **When** any dashboard endpoint is called, **Then** the request is rejected with an unauthorized result and no downstream call is made.
2. **Given** production mode and a request with blank/whitespace-only identity values, **When** any endpoint is called, **Then** the identity is treated as absent and the request is rejected as unauthorized.

---

### User Story 3 - Local development without a proxy (Priority: P2)

A developer runs the dashboard locally where no identity-injecting proxy exists. An explicit, opt-in startup option lets them run as a synthetic named operator so the dashboard is usable on localhost, and this relaxed mode is clearly announced at startup.

**Why this priority**: Without an escape hatch the dashboard is unusable outside a proxied environment, blocking local development and demos; it must be opt-in and visible so it can never be mistaken for production behavior.

**Independent Test**: Start the service with the development-operator option set and confirm requests without a proxy-supplied identity are served as the configured synthetic operator, and that the relaxed mode was logged at startup.

**Acceptance Scenarios**:

1. **Given** the development-operator option is enabled with a name, **When** a request arrives without proxy-supplied identity, **Then** it is served as the configured synthetic operator.
2. **Given** the development-operator option is enabled, **When** the service starts, **Then** it logs that the relaxed development identity mode is active.
3. **Given** the development-operator option is disabled (default), **When** a request arrives without identity in production mode, **Then** it is rejected as unauthorized.

---

### User Story 4 - Provide the role catalog for assignment (Priority: P2)

The dashboard needs the list of assignable roles to populate the role-assignment control on the Users tab. The BFF exposes this catalog by reading through to the existing role list in the client administration service.

**Why this priority**: The role-assignment dropdown (AC-02) is a concrete dashboard capability that depends on this catalog; it is read-only and low-risk but required for the Users tab to function.

**Independent Test**: Call the roles endpoint and confirm it returns the same role catalog the client administration service exposes.

**Acceptance Scenarios**:

1. **Given** the client administration service exposes a set of roles, **When** the roles endpoint is called, **Then** it returns that same set of roles.
2. **Given** the roles endpoint is a read, **When** it is called, **Then** no audit event is emitted for the read.

---

### User Story 5 - Thread operator identity to backend services (Priority: P1)

Whenever the BFF calls a backend service on behalf of an operator, it must carry the operator's identity along so that backend services can attribute their audit events to the right operator.

**Why this priority**: Backend actor attribution (already implemented on the services) only works if the BFF forwards operator identity consistently; this is the shared mechanism every other BFF slice reuses.

**Independent Test**: Trigger any BFF-to-backend call with an operator present and confirm the operator's name and email are conveyed on the downstream request.

**Acceptance Scenarios**:

1. **Given** an authenticated operator, **When** the BFF makes a downstream call, **Then** the operator's name and email are conveyed on that downstream request in the agreed identity fields.
2. **Given** the development-operator synthetic identity, **When** the BFF makes a downstream call, **Then** the synthetic operator's name is conveyed downstream the same way a proxy-supplied identity would be.

---

### Edge Cases

- What happens when the identity input field names differ between environments? They are overridable by configuration rather than hardcoded.
- What happens when only the name is present but not the email? Identity resolves using the name alone; the email is reported as empty/absent.
- What happens when identity values are blank or whitespace-only? They are treated as absent (unauthorized in production; synthetic operator only if the development-operator option is enabled).
- What happens when the upstream role catalog is temporarily unavailable? The roles endpoint surfaces the upstream failure rather than returning a fabricated catalog.
- How is privilege handled across operators? All authenticated operators have equal privilege; there is no per-operator authorization in this version.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The dashboard BFF MUST extract the operator's identity (name, and email when present) from each incoming request using a trusted, proxy-supplied identity input.
- **FR-002**: The names of the identity input fields (the request headers carrying name and email) MUST be configurable rather than hardcoded.
- **FR-003**: In production mode, requests that arrive without a usable operator identity MUST be rejected as unauthorized, and no downstream call MUST be made for such requests.
- **FR-004**: Blank or whitespace-only identity values MUST be treated as absent.
- **FR-005**: The BFF MUST provide an opt-in development-operator option that synthesizes a named operator identity for local use when no proxy-supplied identity is present; it MUST be disabled by default and MUST be announced at startup when enabled.
- **FR-006**: The BFF MUST expose a current-operator endpoint that returns the acting operator's name and email.
- **FR-007**: The BFF MUST expose a roles endpoint that returns the assignable-role catalog by reading through to the client administration service's role list.
- **FR-008**: Read endpoints (current-operator, roles) MUST NOT emit audit events.
- **FR-009**: For every downstream call made on behalf of an operator, the BFF MUST convey the operator's name and email to the backend service using the agreed operator-identity fields.
- **FR-010**: The downstream identity-threading mechanism MUST be reusable by all other BFF slices (Users, Sessions, Audit) so attribution is consistent across the dashboard.
- **FR-011**: All authenticated operators MUST have equal privilege; the BFF MUST NOT implement per-operator authorization in this version.
- **FR-012**: The dashboard MUST NOT present any password, cookie/session login, or identity-and-access-management surface of its own; identity is supplied entirely by the upstream proxy (or the development-operator option).
- **FR-013**: When the upstream role catalog cannot be retrieved, the roles endpoint MUST surface the failure rather than returning a fabricated or partial catalog.

### Key Entities *(include if feature involves data)*

- **Operator Identity**: The acting operator's name and (optional) email, conveyed on the incoming request and held as request context for the lifetime of the request.
- **Role Catalog Entry**: An assignable role as exposed by the client administration service; used to populate the dashboard's role-assignment control.
- **Downstream Operator Attribution Fields**: The agreed identity fields the BFF sets on outgoing backend requests so services can attribute audit events to the operator.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of requests in production mode without a usable operator identity are rejected as unauthorized and result in no downstream call.
- **SC-002**: 100% of authenticated requests have the operator's name (and email when present) conveyed on every downstream backend call.
- **SC-003**: The current-operator endpoint returns the correct operator name and email for 100% of authenticated requests.
- **SC-004**: The roles endpoint returns a catalog identical to the client administration service's role list.
- **SC-005**: No audit event is emitted for any read endpoint in this feature.
- **SC-006**: With the development-operator option enabled, 100% of identity-less requests on localhost are served as the configured synthetic operator, and the relaxed mode is logged exactly once at startup.

## Assumptions

- This feature creates the first slice of a new dashboard BFF component and the shared operator-identity layer; the Users (#27), Sessions (#28), and Audit (#29) slices depend on the identity extraction and downstream-threading defined here.
- An upstream proxy injects trusted operator identity on each request in production; producing that identity (the proxy/SSO integration) is out of scope.
- The client administration service already exposes the role catalog used by the roles endpoint; no change to that service is required for this feature.
- Backend services already consume operator-identity fields and attribute audit events accordingly (delivered in the operator-identity backend work); this feature is the producer side that forwards identity.
- Identifying an operator by name and email is sufficient; no new authentication or identity store is introduced.
- "Production mode" versus relaxed local development is determined by the development-operator option being disabled (default) versus enabled.
