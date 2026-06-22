# Feature Specification: Operator-Identity Consumption & Actor Attribution

**Feature Branch**: `019-operator-identity`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #32 — `[client-admin + session-manager] Operator-identity header consumption + actor attribution` (Parent epic #16, PRD ref FR-014/FR-107, chunk 7.1/7.3, acceptance AC-01)

## Clarifications

### Session 2026-06-21

Decisions recorded while applying the `/speckit-analyze` & `/speckit-review` remediation pass:

- **Attribution scope wording (FR-007)**: "Attribution applies to every mutating action" was too broad — some flows are genuinely non-operator (client/agent-driven `session.create`/`refresh`/`validate`, broker-driven `mcp.identity.*` resolve, the background `session.expire` sweep). FR-007 is tightened to "every **operator-attributable** mutating action", and the **Attribution Scope** table in `plan.md` is the single authoritative emit-site list (Convert vs. Keep). Spec, plan, and tasks defer to that table.
- **API-key endpoints are operator-attributable**: `apikey.created` / `apikey.revoked` (`POST`/`DELETE /v1/api-keys`) are operator-facing dashboard mutations that previously hardcoded `system`. They are converted to context-derived attribution even though they are broader than issue #32's originally enumerated sites, because leaving them would violate FR-007/SC-004 when an operator performs them. This is now reflected in the spec Assumptions so the spec scope matches the plan/tasks scope.
- **Single consistent name — `operator`**: the feature mixed the package/concept noun `operator` (package `pkg/operator`, `OperatorIdentity` middleware, `X-Agentkeeper-Operator-*` headers, branch `019-operator-identity`) with a config block keyed `identity`. To remove the mismatch, **`operator` is the one canonical name**: the per-service config block is keyed `operator` (`operator.name_header` / `operator.email_header`), its struct is `OperatorConfig` on `AppConfig.Operator`, and its env overrides are `AGENTKEEPER_OPERATOR_NAME_HEADER` / `AGENTKEEPER_OPERATOR_EMAIL_HEADER`. The Go value type stays `operator.Identity` (idiomatic, no stutter) inside `pkg/operator`; only the previously-divergent config key changed. This is aligned across `plan.md`, `tasks.md`, `data-model.md`, `research.md`, `quickstart.md`, and the contracts.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Attribute mutating actions to the acting operator (Priority: P1)

When a human operator performs a mutating action through the dashboard (creating a client, revoking a session, etc.), the resulting audit event must name that operator instead of being recorded as an anonymous system action. The client-admin and session-manager services must read the operator's identity from the incoming request and record it as the actor.

**Why this priority**: Operator-attributed audit is the backbone of accountability for the whole dashboard; without it, every mutating action is mis-attributed to "system" and the audit trail is unusable for investigations. This is the central capability.

**Independent Test**: Invoke a mutating operation on each service with operator-identity context present, then confirm the emitted audit event records actor type "operator", the operator's name, and an operator identifier.

**Acceptance Scenarios**:

1. **Given** a mutating request carrying the operator's identity, **When** the action is performed on client-admin or session-manager, **Then** the emitted audit event records the actor as an operator and includes the operator's name.
2. **Given** the operator's identity is present, **When** the event is emitted, **Then** the actor identifier reflects the operator (name or email) rather than a hardcoded value.
3. **Given** two paired events for the same operator action (a service primitive plus its dashboard-level counterpart) share a correlation, **When** both are inspected, **Then** both carry the same operator name.

---

### User Story 2 - Default to system attribution when no operator is present (Priority: P1)

When an action occurs without operator-identity context (for example an internal or automated call), the services must attribute the event to the system rather than guessing or leaving the actor blank.

**Why this priority**: A correct, unambiguous default is required so attribution is never empty or misleading; it is the necessary complement to operator attribution.

**Independent Test**: Invoke a mutating operation without operator-identity context and confirm the emitted audit event is attributed to the system.

**Acceptance Scenarios**:

1. **Given** a mutating request with no operator-identity context, **When** the action is performed, **Then** the emitted audit event is attributed to the system.
2. **Given** mixed traffic (some requests with operator identity, some without), **When** events are emitted, **Then** each event's attribution correctly reflects whether operator identity was present on its originating request.

---

### User Story 3 - Carry the operator name through to the audit record (Priority: P2)

The audit record produced by both services must include a dedicated operator/actor name so downstream consumers can display "who did it".

**Why this priority**: Today the services' audit command carries an actor id and type but no name; the name must be threaded end-to-end for FR-107 to hold. It builds on the attribution logic.

**Independent Test**: Perform an operator action and confirm the actor name is populated in the emitted event (not dropped between the service command and the audit record).

**Acceptance Scenarios**:

1. **Given** an operator action, **When** the audit event is produced, **Then** the actor name field is populated with the operator's name and preserved through to the emitted record.
2. **Given** a system action, **When** the audit event is produced, **Then** the actor name is absent or empty consistent with system attribution.

---

### Edge Cases

- What happens when only one of the operator name/email values is present? Attribution still resolves to operator using whichever identifying value is available.
- What happens when operator-identity values are blank/whitespace? They are treated as absent, and attribution defaults to system.
- How are the identity header names configured? They are overridable by configuration on each service rather than hardcoded.
- How does this interact with actions that previously hardcoded "operator" or "system"? Those literals are replaced by attribution derived from the actual request context.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Both client-admin and session-manager MUST read the operator's identity (name and email) from incoming requests and make it available to the action being performed.
- **FR-002**: The names of the identity inputs (request headers) MUST be configurable per service rather than hardcoded.
- **FR-003**: When operator identity is present, mutating actions MUST attribute their audit event to an operator, set the operator's name, and set the actor identifier from the operator's name or email.
- **FR-004**: When operator identity is absent (or effectively empty), mutating actions MUST attribute their audit event to the system by default.
- **FR-005**: The services' audit command MUST carry an actor name, and the emitters MUST map that name into the emitted audit record's actor.
- **FR-006**: Existing hardcoded actor-type values in the service layer MUST be replaced by attribution derived from request context.
- **FR-007**: Attribution MUST apply consistently to every **operator-attributable** mutating action that emits an audit event in both services. The authoritative list of operator-attributable emit sites — and the genuinely non-operator flows that intentionally retain their existing attribution (`session.create`/`session.refresh`/`session.validate`, `mcp.identity.*` resolve, and the `session.expire` sweep) — is the **Attribution Scope** table in `plan.md`.
- **FR-008**: Identity extraction MUST be applied as part of standard request handling alongside the services' existing request middleware.
- **FR-009**: The actor representation used MUST be the existing audit actor model (which already supports operator and system actor types); no change to that shared model is required.

### Key Entities *(include if feature involves data)*

- **Operator Identity**: The acting human operator's name and email, conveyed on the incoming request and held as request context for the duration of the action.
- **Audit Actor**: The actor recorded on an audit event, with a type (operator or system), an identifier, and a name.
- **Audit Command**: The internal instruction each service builds when emitting an event; it must convey actor type, actor id, and actor name.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of mutating actions performed with operator identity present produce audit events attributed to an operator with the correct operator name.
- **SC-002**: 100% of mutating actions performed without operator identity produce audit events attributed to the system.
- **SC-003**: Paired events for the same operator action carry a matching operator name across both services (verified by the cross-service acceptance check).
- **SC-004**: No emitted audit event from these services uses a hardcoded actor type that contradicts the actual request context.

## Assumptions

- The Operator Dashboard's backend-for-frontend sets the operator-identity request inputs; producing those inputs is out of scope here (covered by the BFF features #27–#30). This feature is the receive-and-attribute side.
- Identifying the operator by name and email is sufficient; no new identity/authentication system is introduced.
- The shared audit actor model already supports operator and system actor types and needs no change.
- "Mutating actions" are the existing operations in client-admin and session-manager that already emit audit events.
- The **operator-attributable** mutating actions are client-admin's client create/delete, role assign/revoke, and path-rule grant/revoke, plus session-manager's session revoke and **API-key create/revoke** (`POST`/`DELETE /v1/api-keys`). API-key create/revoke are operator-facing dashboard mutations that previously hardcoded `system`; they are in scope here (beyond issue #32's originally enumerated sites) because FR-007 and SC-004 require operator attribution wherever an operator performs the action. Genuinely client/agent/automated flows (session create/refresh/validate, MCP identity resolve, the session-expiry sweep) are not operator-attributable and keep their existing attribution. The per-site decisions are enumerated in the **Attribution Scope** table in `plan.md`.
- Default attribution when identity is absent is "system" per platform policy.
- This feature modifies the existing `client-admin` and `session-manager` services and crosses both service boundaries; it introduces no new service or datastore.
