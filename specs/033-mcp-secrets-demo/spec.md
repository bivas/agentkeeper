# Feature Specification: MCP Secret Access, Audit Trail & Revocation Demo on kind

**Feature Branch**: `033-mcp-secrets-demo`

**Created**: 2026-07-05

**Status**: Draft

**Input**: GitHub issue #44 — "demo: MCP secret access, audit trail & revocation scenario on kind"

## Overview

Deliver a fully automated, narrated demo that proves the complete agentkeeper flow end-to-end on a real (kind) Kubernetes cluster: cluster bring-up, multi-secret / multi-user onboarding, MCP-based secret retrieval, path-scoped authorization (allow + deny), live audit-trail inspection through the Operator Dashboard, and access revocation with verified enforcement. It closes the loop on the Operator Dashboard work (#16) by giving a repeatable, presentable proof that onboarding, authorization, MCP secret retrieval, audit logging, and revocation all work together.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - One-command automated demo with happy-path MCP secret access (Priority: P1)

A presenter (engineer, sales engineer, or maintainer) runs a single command to bring up the full file-provider stack on kind, seed demo secrets, onboard the demo agents, and have the primary agent successfully retrieve its own secrets through the MCP interface — all narrated step-by-step with clear pass/fail output.

**Why this priority**: This is the MVP and the core value of the feature. Even on its own it demonstrates the platform's central promise — a client agent onboarded through the real caller-identity flow can retrieve secrets over MCP from a live cluster — and provides the orchestration scaffold every other story builds on.

**Independent Test**: Run the demo command on a clean machine with kind available. The stack comes up (all pods Ready, dashboard reachable), the demo secrets are seeded (encrypted at rest via the existing seeder mechanism), the two demo agents are onboarded with their path rules, and the `payments` agent successfully reads both of its secrets via an MCP secret-get call. The script exits successfully with a per-step success narration.

**Acceptance Scenarios**:

1. **Given** a machine with the required tooling and no existing demo cluster, **When** the presenter runs the demo command, **Then** the file-provider stack is brought up and the script confirms all required pods are Ready and the dashboard is reachable before continuing.
2. **Given** the stack is up, **When** the onboarding steps run, **Then** three demo secrets across two domains (`payments/db-password`, `payments/api-token`, `reporting/quarterly-report-key`) are seeded and two demo agents (`payments-agent` scoped to `payments/*`, `reporting-agent` scoped to `reporting/*`) are provisioned with session credentials and an API key each.
3. **Given** the `payments-agent` is onboarded, **When** it issues an MCP secret-get for `payments/db-password` and for `payments/api-token`, **Then** both return the decrypted secret values and the script reports each step as successful.
4. **Given** the demo has already been run once, **When** the presenter runs it again, **Then** it completes successfully again without manual cleanup (idempotent).

---

### User Story 2 - Path-scoped authorization boundary demonstration (Priority: P2)

The demo visibly proves that authorization is path-scoped: the `payments-agent` can read only `payments/*` secrets and is denied a `reporting/*` secret.

**Why this priority**: Authorization is the security guarantee that differentiates the platform; a demo that only shows success is unconvincing. Showing an explicit, verified denial builds trust with the audience.

**Independent Test**: With the `payments-agent` onboarded (scoped to `payments/*`), issue an MCP secret-get for `reporting/quarterly-report-key` and verify the call is denied rather than returning a value. The script narrates the denial as an expected outcome (success of the demo, not a failure).

**Acceptance Scenarios**:

1. **Given** the `payments-agent` scoped to `payments/*`, **When** it requests `reporting/quarterly-report-key` over MCP, **Then** the request is denied (no secret value is returned) and the script reports the expected denial as a passing step.
2. **Given** a denial occurs, **When** the presenter reviews the narrated output, **Then** it is clear that the denial is the intended demonstration of path-scoped authorization, not an error in the demo.

---

### User Story 3 - Access revocation with verified enforcement (Priority: P3)

The demo revokes the `payments-agent`'s API key and then proves enforcement by retrying the previously-successful secret retrieval and showing it is now blocked — fast enough to present live.

**Why this priority**: Revocation is the incident-response story ("we can cut off a compromised agent"). Demonstrating that a previously-working access is blocked shortly after revocation is a compelling, high-impact close to the demo.

**Independent Test**: After a successful `payments/db-password` read, revoke the `payments-agent`'s API key, wait for the revalidation window, and retry the identical MCP secret-get; verify it now fails with an identity-invalid outcome. The revoke-to-blocked transition is fast enough to show live (bounded by a demo-only shortened revalidation interval).

**Acceptance Scenarios**:

1. **Given** the `payments-agent` has successfully read `payments/db-password`, **When** its API key is revoked and the demo retries the same MCP secret-get after the revalidation window, **Then** the call fails with an identity-invalid outcome and no secret value is returned.
2. **Given** the platform is running with the demo configuration, **When** revocation occurs, **Then** the blocked state is reached within seconds (a shortened revalidation interval applied only for the demo) so the transition can be shown live.
3. **Given** the demo configuration override, **When** the demo is torn down, **Then** production defaults are unaffected (the shortened revalidation interval is scoped to the demo deployment only).

---

### User Story 4 - Live audit-trail inspection via the Operator Dashboard (Priority: P4)

Throughout the scenario, the presenter can inspect the audit trail both programmatically (for automated verification) and visually in the Dashboard's Audit view — showing the successful accesses, the denied access, the revocation event, and the subsequent blocked attempt, each correlated by ID.

**Why this priority**: The audit trail is the observability/compliance payoff and the tie-back to the Operator Dashboard (#16). It turns the demo into a story about accountability, not just access control.

**Independent Test**: After running the access, denial, and revocation steps, query the audit events through the dashboard's audit interface and confirm the corresponding events appear (successful access, denied access, revocation, blocked attempt) with correlation identifiers; and confirm the same events are viewable in the Dashboard UI's Audit tab.

**Acceptance Scenarios**:

1. **Given** the demo has performed the allowed and denied accesses, **When** the audit events are queried through the dashboard's audit interface, **Then** the successful access and denied access events are present with correlation identifiers.
2. **Given** the demo has performed the revocation and the blocked retry, **When** the audit events are queried again, **Then** the revocation event and the subsequent failed access attempt are present.
3. **Given** the demo is running, **When** the presenter opens the Dashboard UI Audit view, **Then** the same events are visible there, and the walkthrough tells the presenter where to look.

---

### User Story 5 - Presenter documentation and doc-parity (Priority: P5)

A human-readable walkthrough lets a presenter run and narrate the demo live — copy-paste commands, expected output at each step, and guidance on where to look in the Dashboard UI — and the demo's seed data stays in sync with the documented reference copy.

**Why this priority**: Documentation makes the demo repeatable by someone who did not build it, which is what turns a script into a reusable asset. It is lowest priority because the automated script delivers value first, but it is required for the feature to be "presentable."

**Independent Test**: A person unfamiliar with the feature follows the walkthrough document and successfully runs and narrates the scenario, understanding the expected output and where to look in the Dashboard at each step. The seed-data reference copy matches the deployed seed data.

**Acceptance Scenarios**:

1. **Given** the walkthrough document, **When** a new presenter follows it, **Then** they can run the full scenario and know what output to expect at each step.
2. **Given** the walkthrough document, **When** a presenter reaches the audit and revocation steps, **Then** it tells them exactly where in the Dashboard UI to point the audience.
3. **Given** demo seed entries are added, **When** the reference seed copy is compared to the deployed seed source, **Then** they contain the same demo entries (doc-parity maintained).

---

### Edge Cases

- **Stack not ready**: If any required pod fails to become Ready or the dashboard is unreachable within the bring-up window, the demo stops early with a clear diagnostic (which component and how to inspect it) rather than proceeding to steps that would fail confusingly.
- **Re-run without cleanup**: Repeated runs must not collide with prior runs (e.g., duplicate onboarding). The demo either reuses or uniquely names its fixtures so a second run succeeds.
- **Revocation not yet propagated**: If the retried access is attempted before the revalidation window elapses, the demo waits for the blocked state up to a bounded timeout before declaring the step failed.
- **Missing/failed seeding**: If a secret was not seeded, the failing secret-get produces a diagnostic that points at the seeding step rather than an opaque not-found.
- **Overall timeout**: The end-to-end run is bounded by an overall timeout so a hung step surfaces a clear failure instead of blocking a live presentation indefinitely.
- **Partial failure mid-scenario**: A failure in any step produces an actionable message (what failed, the relevant response/output, and the next diagnostic action) consistent with the existing demo-script conventions.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The demo MUST be invocable through a single command (a dedicated Make target) that runs the entire scenario end-to-end.
- **FR-002**: The demo MUST bring up the file-provider stack on kind (data store, the four core services, and the Operator Dashboard) and MUST verify that all required components are Ready and the dashboard is reachable before proceeding.
- **FR-003**: The demo MUST seed exactly three demo secrets across two domains — `payments/db-password`, `payments/api-token`, and `reporting/quarterly-report-key` — using the existing pre-seeding mechanism so secret values remain encrypted at rest (no hand-written plaintext secret files).
- **FR-004**: The demo MUST onboard two demo agents through the real onboarding flow: `payments-agent` authorized for `payments/*` and `reporting-agent` authorized for `reporting/*`, each provisioned with session credentials and an API key.
- **FR-005**: The demo MUST have the `payments-agent` retrieve both `payments/db-password` and `payments/api-token` over the MCP interface and MUST confirm each returns its secret value.
- **FR-006**: The demo MUST have the `payments-agent` attempt to retrieve `reporting/quarterly-report-key` over MCP and MUST confirm the request is denied with no secret value returned (demonstrating path-scoped authorization).
- **FR-007**: The demo MUST query the audit trail through the dashboard's audit interface and MUST confirm the successful access and denied access events are present, each carrying a correlation identifier.
- **FR-008**: The demo MUST revoke the `payments-agent`'s API key through the supported revocation operation.
- **FR-009**: The demo MUST retry the previously-successful `payments/db-password` MCP retrieval after revocation and MUST confirm it now fails with an identity-invalid outcome and returns no secret value.
- **FR-010**: The demo MUST surface the revocation event and the subsequent failed access attempt in the audit trail (queryable through the dashboard's audit interface).
- **FR-011**: The demo MUST apply a demo-only configuration that shortens the caller-identity revalidation interval (target ~5 seconds) so the revoke-to-blocked transition is fast enough to present live, and this override MUST be scoped to the demo deployment only.
- **FR-012**: The demo MUST NOT change production defaults; the shortened revalidation interval and any other demo tuning MUST live in the demo/dev deployment overlay, not in service base configuration.
- **FR-013**: The demo MUST be file-provider only; no OpenBao variant is required for this feature.
- **FR-014**: The demo MUST NOT introduce any new secret-write API on the broker; secrets MUST be inserted only via the existing pre-seeding mechanism.
- **FR-015**: The demo MUST narrate each step with clear start/success/failure output consistent with the existing demo-script conventions, including truncated response bodies and next-step hints on failure.
- **FR-016**: The demo MUST be idempotent — re-running it after a prior run MUST succeed without requiring manual cleanup.
- **FR-017**: The demo MUST enforce an overall run timeout and MUST fail fast with an actionable diagnostic if any step exceeds its bound (including waiting for the blocked state after revocation).
- **FR-018**: The MCP secret-get calls MUST be executed against the live in-cluster broker (via exec into the running broker pod) using the agent's caller identity, rather than a locally-run or mocked broker.
- **FR-019**: A human-readable walkthrough document MUST be provided that mirrors the existing demo-doc style: copy-paste commands, expected output per step, and explicit guidance on where to look in the Dashboard UI (Audit view) during the access, denial, revocation, and blocked steps.
- **FR-020**: The demo seed entries MUST be mirrored into the documentation/reference seed copy per the existing doc-parity convention, keeping both copies in sync.
- **FR-021**: The audit events surfaced by the demo (successful access, denied access, revocation, blocked attempt) MUST be inspectable both programmatically (for automated verification) and visually in the Dashboard UI Audit view.

### Key Entities *(include if feature involves data)*

- **Demo secret**: A named secret at a logical path used by the demo. Three exist across two domains: `payments/db-password`, `payments/api-token` (domain `payments`), and `reporting/quarterly-report-key` (domain `reporting`). Values are stored encrypted at rest via the pre-seeding mechanism.
- **Demo agent (client)**: An onboarded client identity used to access secrets. Two exist: `payments-agent` (authorized for `payments/*`) and `reporting-agent` (authorized for `reporting/*`). Each holds session credentials and an API key that serves as its caller identity for MCP access.
- **Path rule**: The authorization scope binding an agent to a path prefix (`payments/*`, `reporting/*`), determining which secrets the agent may retrieve.
- **Audit event**: A recorded outcome of a demo action — successful access, denied access, key revocation, and blocked (identity-invalid) access — each carrying a correlation identifier and viewable through the dashboard.
- **Demo configuration override**: Deployment-scoped settings applied only for the demo (notably the shortened revalidation interval) that tune timing for live presentation without altering production defaults.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A presenter can execute the complete scenario (bring-up through closing audit trail) with a single command and no manual intervention between steps.
- **SC-002**: 100% of the scenario steps (bring-up, seeding, onboarding, allowed access, denied access, audit inspection, revocation, blocked access, closing audit) are automatically verified, and the run reports overall success only when every step passes as expected.
- **SC-003**: The demo can be re-run immediately after a successful run and succeeds again without any manual cleanup.
- **SC-004**: The revoke-to-blocked transition is observable within approximately 5 seconds of revocation, allowing it to be presented live without an awkward pause.
- **SC-005**: Every demo step emits a clearly labeled start and pass/fail line, and any failure includes the failing step name, relevant output, and a next-step hint.
- **SC-006**: A person who did not build the feature can, using only the walkthrough document, run and narrate the full scenario — including knowing where to look in the Dashboard UI at the audit and revocation steps — on their first attempt.
- **SC-007**: Applying the demo has no effect on production configuration defaults; the shortened revalidation interval exists only in the demo/dev deployment overlay.
- **SC-008**: The documented reference seed copy and the deployed seed source contain the identical set of demo secret entries.

## Assumptions

- The demo reuses the existing file-provider aggregation bring-up (`make e2e-up` equivalent) which already composes the four core services plus the Operator Dashboard on kind; no new deployment topology is introduced.
- Automated verification of the audit trail is performed through the dashboard's audit query interface (BFF), while Dashboard UI Audit-view inspection is a human, presenter-driven step guided by the walkthrough document (the automated script does not assert against the rendered UI).
- MCP secret retrieval is driven by executing the broker in MCP mode inside the live broker pod with the agent's API key as its caller identity, over the existing stdio JSON-RPC transport.
- The demo standardizes on a single Make target name and a single orchestration script that follows the established start/success/failure narration and JSON-request helper conventions used by the existing kind demo script.
- Teardown reuses the existing cluster teardown target; the demo does not add a bespoke teardown mechanism.
- Idempotency for onboarding is achieved by uniquely naming or safely reusing demo fixtures across runs (consistent with how the existing demo script avoids collisions), while the fixed secret paths and agent identities in this spec are the presenter-facing names shown during the demo.
- No new external dependencies or new persistent data model are required; the demo composes existing services, the existing seeding mechanism, and existing audit/authorization/identity behavior.
