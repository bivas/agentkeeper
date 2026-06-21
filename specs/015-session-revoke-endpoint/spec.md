# Feature Specification: Per-Session Revocation

**Feature Branch**: `015-session-revoke-endpoint`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #24 — `[session-manager] DELETE /v1/sessions/{sessionId} — per-session revocation` (Parent epic #16, PRD ref FR-122, chunk 7.1, acceptance AC-09)

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Revoke a single suspicious session (Priority: P1)

An operator sees one suspicious session in the dashboard and needs to sever just that connection. Today the only option revokes every session for a client, forcing all of that client's other sessions to re-authenticate. The session-manager must allow revoking exactly one session by its identifier.

**Why this priority**: Per-session revocation is the core capability — without it operators cannot contain a single compromised session without collateral disruption. This is the entire point of the feature.

**Independent Test**: Create a session, revoke it by its identifier, then confirm the session is no longer valid while other sessions for the same client remain active.

**Acceptance Scenarios**:

1. **Given** an active session, **When** the operator revokes it by its identifier, **Then** the session becomes invalid and any later validation of it fails.
2. **Given** a client with several active sessions, **When** the operator revokes one of them, **Then** only that session is revoked and the client's other sessions remain active.
3. **Given** a session identifier that does not exist, **When** the operator attempts to revoke it, **Then** the request returns a not-found result and no other session is affected.
4. **Given** a session that has already been revoked, **When** the operator revokes it again, **Then** the system responds without error and the session remains revoked (idempotent outcome).

---

### User Story 2 - Attribute the revocation to the acting operator (Priority: P1)

When an operator revokes a session, the platform must record who did it so the audit trail names the responsible operator rather than an anonymous system action.

**Why this priority**: Accurate actor attribution is mandatory for a security-sensitive action; AC-09 requires the revocation to produce an auditable, operator-attributed event. It is inseparable from the revoke action itself.

**Independent Test**: Revoke a session while supplying operator-identity context, then confirm an audit event is emitted that targets the revoked session and names the acting operator.

**Acceptance Scenarios**:

1. **Given** a revoke request carrying operator-identity context, **When** the session is revoked, **Then** an audit event is emitted whose target is the revoked session and whose actor is the named operator.
2. **Given** a revoke request without operator-identity context, **When** the session is revoked, **Then** an audit event is still emitted, attributed to the system per platform default.
3. **Given** any emitted revocation event, **When** it is inspected, **Then** its target type identifies a session and its target identifier equals the revoked session's identifier.

---

### Edge Cases

- What happens when the session identifier is malformed? The request is rejected with a clear client error and no event for a non-existent target.
- What happens when revocation of an existing session fails downstream? The failure is surfaced explicitly (no silent success) and the outcome is reflected in the audit result.
- How does the system behave under repeated revoke calls for the same session? It is idempotent — the session stays revoked and no error is returned for the repeat.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST expose an endpoint that revokes a single session identified by its session identifier.
- **FR-002**: Revoking a session MUST invalidate only that session and leave all other sessions, including others belonging to the same client, unaffected.
- **FR-003**: After revocation, any subsequent validation of the revoked session MUST fail.
- **FR-004**: Revoking a session MUST emit an audit event whose target type identifies a session and whose target identifier equals the revoked session's identifier.
- **FR-005**: The system MUST attribute the audit event to the acting operator when operator-identity context is present, and to the system by default when it is absent (per FR-107).
- **FR-006**: Revoking a non-existent session MUST return a not-found result without affecting any other session.
- **FR-007**: Revoking an already-revoked session MUST succeed without error and leave the session revoked (idempotent outcome).
- **FR-008**: The system MUST reject a malformed session identifier with a clear client error.
- **FR-009**: A failure to complete revocation MUST be surfaced explicitly and reflected in the audit outcome; silent failure is prohibited.
- **FR-010**: The endpoint MUST reuse the service's standard request handling (request identification, request logging, panic recovery, and telemetry) consistent with other session-manager routes.

### Key Entities *(include if feature involves data)*

- **Session**: A client's authenticated session identified by a unique session identifier, with a lifecycle state that includes a revoked state.
- **Audit Event**: A record of the revocation, carrying a target (the session), an actor (operator or system), and a result outcome.
- **Operator Identity**: The acting human operator's name/email conveyed as request context, used for actor attribution.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can revoke a single session and confirm it is no longer valid, while the client's other sessions remain valid.
- **SC-002**: Every successful or attempted revocation produces exactly one audit event targeting the correct session.
- **SC-003**: When operator identity is provided, 100% of revocation events name the acting operator; when absent, they are attributed to the system.
- **SC-004**: Revoking a non-existent session returns a not-found result and revoking an already-revoked session returns success, with no unintended side effects.

## Assumptions

- The Operator Dashboard (and its backend-for-frontend) is the primary consumer; "operator" denotes a human operator acting through that dashboard.
- Operator identity is conveyed to the service as request context (consistent with the platform's operator-identity mechanism); the mechanism for populating it is covered by the cross-cutting operator-identity feature (#32).
- Revocation reuses the existing session lifecycle and storage; this feature adds the per-session revoke route and its audit emission, not a new datastore.
- Authentication/authorization for this action follows the same model already applied to session-manager mutating routes.
- This feature adds a route to the existing `session-manager` service.
