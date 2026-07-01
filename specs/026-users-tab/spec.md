# Feature Specification: Operator Dashboard — Users Tab (Client Lifecycle UI)

**Feature Branch**: `026-users-tab`

**Created**: 2026-07-01

**Status**: Draft

**Input**: GitHub issue #34 — `[web/dashboard] Users tab — client lifecycle UI (chunk 7.5)` (Parent epic #16, chunk 7.5, PRD ref FR-030–042; acceptance AC-01, AC-02, AC-03, AC-04, AC-05, AC-06, AC-07, AC-08, AC-10, AC-14). Depends on #33 (frontend scaffold, merged as `specs/020-frontend-scaffold`), #27 (BFF Users endpoints, merged as `specs/023-bff-users`), #30 (operator identity, merged as `specs/022-bff-meta-identity`).

## Overview

This feature builds the Operator Dashboard's **Users tab** — the operator-facing interface for the full client lifecycle. An operator can find any client, onboard a new one, inspect a single consolidated profile, manage that client's roles and path-rules, mint and revoke its API keys and credentials, review and cut off its sessions, and delete it — all from one tab.

The tab is the home of two reusable interaction patterns that the rest of the dashboard reuses: the **typed-confirmation** pattern that gates destructive actions behind typing an exact confirmation string, and the **one-time secret-display** pattern that shows freshly minted secret material exactly once and makes it unrecoverable from the interface afterward. Every mutating action gives the operator immediate confirmation feedback and refreshes the on-screen data so the view never drifts from the real state.

This tab is a pure presentation layer over the Users backend-for-frontend (BFF): it holds no data of its own, reads and mutates through the already-delivered `/api/users/*` endpoints, populates its role picker from the meta roles endpoint, and relies on the operator-identity foundation for attribution. Those upstream contracts are treated as available dependencies, not open questions.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Browse, search, and filter clients (Priority: P1)

An operator opens the Users tab and sees a table of clients. They can page through it, sort it, search by name, and narrow it to a single status to quickly locate the client they need, then open that client's detail page.

**Why this priority**: The list is the entry point of the entire tab; no other client action is reachable without first finding the client. It is the minimum viable slice.

**Independent Test**: Load the Users tab against a populated backend and confirm the table renders the expected columns, that paging/sorting work, that a name search and a status filter each narrow the results correctly, and that selecting a row opens the matching client's detail page.

**Acceptance Scenarios**:

1. **Given** clients exist, **When** the Users tab loads, **Then** a paginated table lists each client with display name, identifier (shown truncated with a copy affordance), status, created-at, updated-at, and active-session count.
2. **Given** the client table, **When** the operator sorts by a supported column or moves between pages, **Then** the displayed rows reorder/advance accordingly.
3. **Given** a free-text name search term, **When** it is applied, **Then** only clients whose name matches are shown; an empty result renders an explicit "no clients" empty state rather than an error.
4. **Given** an exact status filter, **When** it is applied, **Then** only clients in that status are shown, and the filter combines with an active name search.
5. **Given** a client row, **When** the operator activates it, **Then** the client's detail page opens for that client's identifier.

---

### User Story 2 - Register a new client (Priority: P1)

An operator onboards a new client by opening a register-client dialog, entering a display name and optional metadata key/value pairs, and submitting. On success the operator lands directly on the new client's detail page.

**Why this priority**: Onboarding is a core lifecycle operation and the starting point of the canonical end-to-end flow (create → assign role → grant path-rule → add credential → mint API key) that the tab must support.

**Independent Test**: Open the register dialog, submit a valid display name (with and without metadata), and confirm a successful creation navigates to the new client's detail page and that a validation error keeps the dialog open with a clear message.

**Acceptance Scenarios**:

1. **Given** the register-client dialog, **When** the operator submits a valid display name, **Then** the client is created and the operator is navigated to the new client's detail page.
2. **Given** the register-client dialog, **When** the operator adds one or more metadata key/value pairs, **Then** those pairs are included in the creation request.
3. **Given** the register-client dialog, **When** required input is missing or the backend rejects the request, **Then** the dialog stays open and surfaces the error without losing entered input.

---

### User Story 3 - View a client's full profile (Priority: P1)

An operator selects a client and sees one consolidated detail page: a header with the client's name, full identifier (with copy affordance), status badge, and timestamps, plus sub-sections for Overview, Roles, Path Rules, API Keys, Credentials, and Sessions.

**Why this priority**: The detail page is the hub from which every per-client management action is performed; without it none of the management stories are reachable.

**Independent Test**: Open a client's detail page and confirm the header fields render, the sub-sections are present and navigable, and each sub-section shows that client's data (or an empty state when there is none).

**Acceptance Scenarios**:

1. **Given** a client, **When** its detail page loads, **Then** the header shows display name, full identifier with a copy affordance, a status badge, and created-at/updated-at timestamps.
2. **Given** the detail page, **When** it renders, **Then** the Overview, Roles, Path Rules, API Keys, Credentials, and Sessions sub-sections are all reachable.
3. **Given** a client with no roles, path-rules, keys, credentials, or sessions, **When** the corresponding sub-section is viewed, **Then** it shows an explicit empty state rather than an error.

---

### User Story 4 - Mint and safely reveal secrets (Priority: P1)

An operator creates an API key or a credential for a client. The freshly minted secret is shown exactly once in a high-contrast dialog; the operator must confirm they have saved it before the dialog can be dismissed, and once dismissed the raw secret is no longer retrievable anywhere in the interface. Existing API keys are listed as metadata only and can be revoked per row.

**Why this priority**: Secret handling is the highest-risk part of the lifecycle. A leaked or re-displayable key/credential would be a serious security failure, so the one-time-display and unrecoverability guarantees are critical. This story owns the one-time secret-display pattern (AC-06, AC-08) reused across the dashboard.

**Independent Test**: Create an API key and confirm the raw value appears once in a dialog whose dismiss control is disabled until the "saved this" acknowledgment is checked; dismiss it and confirm the raw value cannot be recovered from the list, from a refresh, or from any cached view. Repeat for credentials. Revoke an existing API key and confirm it disappears from the metadata list.

**Acceptance Scenarios**:

1. **Given** a client, **When** the operator creates an API key, **Then** the raw key value is displayed exactly once in a dedicated high-contrast dialog.
2. **Given** the one-time key dialog, **When** it is open, **Then** its dismiss/"Done" control is disabled until the operator checks an explicit "I have saved this key" acknowledgment.
3. **Given** the one-time key dialog, **When** the operator dismisses it, **Then** the raw key value is discarded from the interface and cannot be retrieved again from the list, a refresh, or any cached data.
4. **Given** a client, **When** the operator creates a credential, **Then** the same one-time high-contrast display, acknowledgment gate, and post-dismiss unrecoverability apply.
5. **Given** an API key exists, **When** the API Keys sub-section is viewed, **Then** only non-secret metadata (such as identifier/prefix, label, timestamps) is shown — never the raw key — and each row offers a Revoke action.
6. **Given** an existing API key, **When** it is revoked, **Then** it is removed and the list reflects the change.

---

### User Story 5 - Manage a client's roles and path-rules (Priority: P2)

An operator assigns roles to a client (choosing from the available roles) and revokes them, and grants path-rules (by entering a path pattern) and revokes them, each revocation confirmed before it takes effect.

**Why this priority**: Roles and path-rules govern what a client is allowed to do. Managing them is essential to the lifecycle but builds on the detail page, so it ranks below the entry-point and profile stories.

**Independent Test**: On a client's detail page, assign a role from the available-roles picker and confirm it appears; revoke it via a confirmation dialog and confirm it disappears. Grant a path-rule by entering a pattern and confirm it appears; revoke it via confirmation and confirm it disappears.

**Acceptance Scenarios**:

1. **Given** a client and the set of available roles, **When** the operator assigns a role, **Then** it is added to the client's role list.
2. **Given** a role assigned to a client, **When** the operator revokes it, **Then** a confirmation is required and, once confirmed, the role is removed from the list.
3. **Given** a client, **When** the operator grants a path-rule by entering a pattern, **Then** it is added to the client's path-rule list.
4. **Given** a path-rule on a client, **When** the operator revokes it, **Then** a confirmation is required and, once confirmed, the rule is removed from the list.

---

### User Story 6 - Review and cut off a client's sessions (Priority: P2)

An operator views a summary of a client's currently active sessions and, when responding to an incident, revokes all of them in one action gated by a typed confirmation.

**Why this priority**: A fast "cut this client off now" control matters for incident response, but it is a targeted safety action layered on the detail page rather than a primary lifecycle step.

**Independent Test**: On a client with active sessions, confirm the Sessions sub-section shows the active-session summary, that "Revoke All" requires typing the exact confirmation word before it is enabled, and that confirming revokes the sessions and updates the summary.

**Acceptance Scenarios**:

1. **Given** a client with active sessions, **When** the Sessions sub-section is viewed, **Then** a summary of the active sessions is shown.
2. **Given** the Sessions sub-section, **When** the operator chooses "Revoke All", **Then** the confirm control stays disabled until the operator types the exact required confirmation word.
3. **Given** the typed confirmation matches, **When** the operator confirms, **Then** all active sessions for the client are revoked and the summary updates to reflect the result.

---

### User Story 7 - Delete a client with typed confirmation (Priority: P1)

An operator deletes a client from a header action on the detail page. Because deletion is irreversible, the operator must type the client's exact display name to enable the confirm control; on success they are returned to the client list. This story owns the typed-confirmation pattern (AC-14) reused across the dashboard.

**Why this priority**: Deletion is destructive and irreversible, and it is the canonical example of the typed-confirmation pattern that the whole dashboard depends on, so it is treated as a critical slice.

**Independent Test**: On a client's detail page, open the delete action and confirm the confirm control is disabled until the typed value exactly matches the client's display name; confirm deletion and verify navigation back to the client list with the client no longer present.

**Acceptance Scenarios**:

1. **Given** a client's detail page, **When** the operator opens the delete action, **Then** a confirmation dialog requires typing the client's exact display name.
2. **Given** the delete dialog, **When** the typed value does not exactly match the display name, **Then** the confirm control remains disabled.
3. **Given** an exact display-name match, **When** the operator confirms, **Then** the client is deleted and the operator is navigated back to the client list.

---

### User Story 8 - Immediate feedback and always-fresh data (Priority: P1)

After any mutating action anywhere in the tab, the operator sees an immediate success-or-failure notification and the affected view refreshes so it reflects the real backend state without a manual reload.

**Why this priority**: Consistent feedback and revalidation is a cross-cutting guarantee every other story depends on; without it operators cannot trust what they see after acting. Despite carrying the same P1 label as the tab's other foundational stories, this story's own Independent Test below can only exercise "each kind of mutation" once the P2 stories' mutation surfaces — role/path-rule management (US5) and session revocation (US6) — already exist, so in practice this story is implemented and verified last, after US5 and US6, rather than in strict label order (see tasks.md Dependencies & Execution Order).

**Independent Test**: Perform each kind of mutation (register, assign/revoke role, grant/revoke path-rule, create/revoke key, create credential, revoke-all sessions, delete) and confirm each raises a notification and triggers a refresh of the relevant data; force a failure and confirm a failure notification is shown.

**Acceptance Scenarios**:

1. **Given** any successful mutation, **When** it completes, **Then** a success notification is shown and the affected view's data is re-fetched.
2. **Given** any failed mutation, **When** it fails, **Then** a failure notification with a meaningful message is shown and no stale success state is presented.

---

### Edge Cases

- **Empty list / no search matches**: The client table shows an explicit empty state (not an error) when no clients exist or a search/filter matches nothing.
- **Secret dialog interrupted**: If the operator navigates away or reloads while a one-time secret dialog is open, the raw secret is not recoverable afterward — it exists only for the life of that dialog.
- **Copy affordance**: Truncated identifiers (list rows) and the full identifier (detail header) both offer a copy-to-clipboard affordance with a brief confirmation.
- **Typed-confirmation mismatch**: For both revoke-all-sessions and delete-client, any mismatch (including trailing whitespace or wrong case for the delete display-name match) leaves the confirm control disabled.
- **Mutation on stale data**: If a mutation targets an entity that changed underneath the operator (e.g., already-revoked key, already-deleted client), the failure is surfaced as a notification and the view revalidates to the true state.
- **Metadata entry**: Registering a client with no metadata is valid; empty/incomplete metadata rows are ignored or blocked rather than sent as blanks.
- **Backend load/error while opening detail**: If a client's detail or a sub-section fails to load, the operator sees a clear error/retry affordance rather than a silent blank.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001** (FR-030): The Users tab MUST present a paginated client table showing, per client: display name, identifier (truncated with a copy affordance), status, created-at, updated-at, and active-session count.
- **FR-002** (FR-030): The client table MUST support sorting by its supported columns and MUST support pagination across the full client set. *(R8 resolved: server-side `sortBy`/`sortDir` on `GET /api/users` — see `internal/admin/postgres/client_repo.go`, `users_handler.go`, `web/dashboard/src/features/users/api.ts`.)*
- **FR-003** (FR-031): The tab MUST provide a free-text client-name search and an exact status filter, which MUST be combinable, and MUST render an explicit empty state when no clients match.
- **FR-004** (FR-033): Activating a client row MUST navigate to that client's detail page, and identifier copy affordances MUST copy the full identifier to the clipboard with a brief confirmation.
- **FR-005** (FR-032): The tab MUST provide a register-client dialog accepting a display name and optional metadata key/value pairs; on successful creation it MUST navigate to the new client's detail page.
- **FR-006** (FR-032): The register-client dialog MUST keep the operator's input and surface a clear error when input is invalid or the backend rejects the request, without navigating away.
- **FR-007** (FR-034): The client detail page MUST show a header with display name, full identifier (with copy affordance), status badge, and created-at/updated-at timestamps.
- **FR-008** (FR-034): The client detail page MUST provide navigable sub-sections for Overview, Roles, Path Rules, API Keys, Credentials, and Sessions, each with an explicit empty state.
- **FR-009** (FR-035): The Roles sub-section MUST list a client's assigned roles, allow assigning a role chosen from the set of available roles, and allow revoking an assigned role behind a confirmation.
- **FR-010** (FR-036): The Path Rules sub-section MUST list a client's path-rules, allow granting a path-rule by entering a path pattern, and allow revoking a path-rule behind a confirmation.
- **FR-011** (FR-037, AC-06): Creating an API key MUST display the raw key value exactly once in a dedicated high-contrast dialog.
- **FR-012** (FR-037, AC-06): The one-time API-key dialog's dismiss/"Done" control MUST remain disabled until the operator explicitly acknowledges (via a "I have saved this key" checkbox) that they have saved the key.
- **FR-013** (FR-037, AC-06): On dismissing the one-time key dialog, the raw key value MUST be discarded from the interface and MUST NOT be retrievable again from any list, refresh, or cached data.
- **FR-014** (FR-037): The API Keys sub-section MUST list only non-secret key metadata (never the raw key) and MUST offer a per-row Revoke action.
- **FR-015** (FR-038, AC-08): Creating a credential MUST use the same one-time high-contrast display, the same "saved this" acknowledgment gate, and the same post-dismiss unrecoverability as API keys.
- **FR-016** (FR-039, AC-10): The Sessions sub-section MUST show a summary of the client's active sessions and MUST offer a "Revoke All" action.
- **FR-017** (FR-039, AC-10): The "Revoke All" action MUST keep its confirm control disabled until the operator types the exact required confirmation word, after which confirming revokes all of the client's active sessions.
- **FR-018** (FR-040, AC-14): The client detail header MUST provide a Delete action that opens a typed-confirmation dialog requiring the operator to type the client's exact display name.
- **FR-019** (FR-040, AC-14): The delete confirm control MUST remain disabled until the typed value exactly matches the display name; on successful deletion the operator MUST be navigated back to the client list.
- **FR-020** (FR-041): Every mutating action in the tab (register, role assign/revoke, path-rule grant/revoke, API-key create/revoke, credential create, revoke-all-sessions, delete) MUST show a success-or-failure notification.
- **FR-021** (FR-041): Every mutating action MUST trigger a re-fetch/revalidation of the affected view so the displayed data reflects the true backend state without a manual reload.
- **FR-022** (FR-042): The tab MUST present consistent loading, empty, and error states across the list, detail, and every sub-section, with a retry affordance when a load fails.
- **FR-023**: The tab MUST NOT display, log, or retain raw API-key or credential values anywhere other than the single one-time display dialog.
- **FR-024**: All destructive actions (revoke role, revoke path-rule, revoke API key, revoke-all-sessions, delete client) MUST require an explicit confirmation step before they take effect.

## Acceptance Criteria

Issue #34 cites parent-epic (#16) PRD acceptance criteria AC-01, AC-02, AC-03, AC-04, AC-05, AC-06, AC-07, AC-08, AC-10, AC-14. The original PRD's full AC text is not reproduced anywhere in this repo and is not recoverable from it (see Assumptions); the definitions below make each cited AC concrete and testable by grounding it in this spec's own Functional Requirements, User Stories, and Acceptance Scenarios. AC-06, AC-08, AC-10, and AC-14 were already effectively defined this way (via their owning story's Acceptance Scenarios and the inline FR annotations above); AC-02 is formalized here (previously only implicit in research.md R9 and contracts/bff-consumption.md); AC-03, AC-04, AC-05, and AC-07 are newly authored from existing FR content to close the coverage gap.

- **AC-01** — Full onboarding flow: an operator can create a client, assign it a role, grant it a path-rule, add a credential, and mint an API key — end to end within the tab, without leaving it (FR-005, FR-009, FR-010, FR-011–FR-015; US2/US4/US5 Acceptance Scenarios; SC-002).
- **AC-02** — Role catalog for assignment: the role-assignment picker on a client's Roles sub-section is populated from the dashboard-wide available-roles catalog — not from the client's own already-assigned roles — and faithfully mirrors that catalog (FR-009; US5 Acceptance Scenario 1).
- **AC-03** — Consolidated detail page: a client's detail page shows a header (display name, full identifier with copy affordance, status badge, created/updated timestamps) plus the six navigable sub-sections (Overview, Roles, Path Rules, API Keys, Credentials, Sessions), each rendering an explicit empty state when that client has no data for it (FR-007, FR-008; US3 Acceptance Scenarios 1–3).
- **AC-04** — Role management: an operator can assign a role to a client from the set of available roles and can revoke an assigned role behind a confirmation step, with the client's role list reflecting the change immediately (FR-009; US5 Acceptance Scenarios 1–2).
- **AC-05** — Path-rule management: an operator can grant a client a path-rule by entering a path pattern and can revoke a path-rule behind a confirmation step, with the client's path-rule list reflecting the change immediately (FR-010; US5 Acceptance Scenarios 3–4).
- **AC-06** — One-time secret display (API keys): creating an API key displays its raw value exactly once in a dedicated high-contrast dialog gated by a "saved this key" acknowledgment; after dismissal the raw value is unrecoverable from any list, refresh, or cached view (FR-011–FR-013, FR-023; US4 Acceptance Scenarios 1–3; SC-003, SC-004).
- **AC-07** — Consistent revalidation after mutation: after any mutating action completes (success or failure), the affected view is re-fetched/revalidated so it reflects the true backend state without a manual reload, and a failure never leaves a stale success state on screen (FR-020, FR-021; US8 Acceptance Scenarios 1–2; SC-006).
- **AC-08** — One-time secret display (credentials): creating a credential uses the identical one-time high-contrast display, acknowledgment gate, and post-dismiss unrecoverability as API keys (FR-015; US4 Acceptance Scenario 4; SC-003, SC-004).
- **AC-10** — Typed-confirmation session revocation: the Sessions sub-section's "Revoke All" action keeps its confirm control disabled until the operator types the exact required confirmation word, and once confirmed revokes all of the client's active sessions and updates the summary (FR-016, FR-017; US6 Acceptance Scenarios 1–3; SC-005).
- **AC-14** — Typed-confirmation client deletion: the client detail header's Delete action requires typing the client's exact display name before the confirm control is enabled; on an exact match, confirming deletes the client and returns the operator to the client list (FR-018, FR-019; US7 Acceptance Scenarios 1–3; SC-005).

### Key Entities *(include if feature involves data)*

- **Client**: The managed entity shown in the tab — display name, identifier, status, timestamps, active-session count, and optional metadata. ("User" is the tab/route label; "Client" is the underlying entity — the same managed thing.)
- **Role Assignment**: A role granted to a client, chosen from the set of available roles.
- **Path Rule**: An access rule (a path pattern) granted to a client.
- **API Key**: A client credential whose raw value is revealed once at creation; afterward only non-secret metadata (identifier/prefix, label, timestamps) is shown.
- **Credential**: A client secret whose raw value is revealed once at creation and never again.
- **Session Summary**: The count/summary of a client's currently active sessions, and the revoke-all action over them.
- **One-Time Secret Display**: The transient, dialog-scoped presentation of freshly minted secret material, gated by an acknowledgment and unrecoverable after dismissal.
- **Typed Confirmation**: The gate that requires typing an exact string (a fixed word for revoke-all; the client's display name for delete) before a destructive action is enabled.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can locate any specific client from a large list using name search and/or status filter and open its detail page in under 15 seconds.
- **SC-002**: An operator can complete the full onboarding flow for one client — create, assign a role, grant a path-rule, add a credential, and mint an API key — end to end within the tab without leaving it (AC-01).
- **SC-003**: 100% of freshly minted API keys and credentials are shown exactly once; after the one-time dialog is dismissed, 0% are recoverable from the list, a refresh, or any cached view.
- **SC-004**: The one-time secret dialog cannot be dismissed until the "saved this" acknowledgment is checked in 100% of attempts.
- **SC-005**: Revoke-all-sessions and delete-client cannot be executed unless the exact required text is typed, in 100% of attempts.
- **SC-006**: 100% of mutating actions produce a success-or-failure notification and refresh the affected view so it matches the backend without a manual reload.
- **SC-007**: The API Keys and Credentials sub-sections display 0 raw secret values (metadata only) at all times outside the one-time creation dialog.
- **SC-008**: Every list, detail, and sub-section renders a clear empty state when there is no data and a retry-able error state when a load fails, rather than a blank or silent failure.

## Assumptions

- **Upstream contracts are available (not open questions)**: The Users BFF `/api/users/*` endpoints (#27, merged as `specs/023-bff-users`), the available-roles source used to populate the role picker, and the operator-identity extraction/attribution foundation (#30, merged as `specs/022-bff-meta-identity`) already exist and are the data and mutation surface this tab consumes. The frontend scaffold (#33, merged as `specs/020-frontend-scaffold`) provides the app shell, routing, the validated data-fetch/refresh boundary, notification surface, and URL/preference helpers this tab builds on.
- **This is a presentation layer only**: The tab holds no data of its own; all persistence, audit emission, and the two-event operator-action audit trail happen in the BFF and backend services and are out of scope here. Operator attribution is handled upstream via forwarded identity.
- **"Users" vs "Client" terminology**: The operator-facing tab/route namespace is "Users"; the domain entity is the **client**. They refer to the same managed thing; the naming difference is presentational and intentionally not renamed (consistent with `specs/023-bff-users`).
- **FR range mapping (from epic #16, not this spec)**: Issue #34 cites PRD range FR-030–042. The issue body explicitly ties FR-030/031 (list), FR-032 (register), FR-034 (detail), FR-035 (roles), FR-036 (path-rules), FR-037/AC-06 (API keys), FR-038/AC-08 (credentials), FR-039/AC-10 (sessions), FR-040/AC-14 (delete), and FR-041 (notifications + revalidation). FR-033 (list-row navigation and identifier copy affordances) and FR-042 (consistent loading/empty/error states with retry) are not separately enumerated in the issue body; they are covered here by informed-default requirements (FR-004 and FR-022) to keep the cited range fully addressed. These derive from epic #16 and do not change the spec's intent.
- **Acceptance-criteria text is re-derived, not sourced from the PRD**: Issue #34 (and plan.md) cite AC-01/02/03/04/05/06/07/08/10/14 by number only. The parent epic issue #16's own footnote states the full AC text lives in the original PRD document, which is outside this repo and not recoverable here. The "Acceptance Criteria" section above therefore re-derives each cited AC as a concrete, testable criterion authored from this spec's existing Functional Requirements and Acceptance Scenarios (matching the depth already implicit for AC-06/08/10/14), rather than reproducing unavailable source text. This keeps the cited range fully mapped and verifiable without asserting knowledge of PRD wording this repo does not have.
- **Concrete stack (pinned by epic #16, not this spec)**: The production SPA stack — React + TypeScript + Vite, Mantine components, Tailwind for layout, SWR for data fetching/revalidation, Zod validation at the fetch boundary, and client-side routing — is fixed by the parent epic and delivered by the scaffold. This spec is written in technology-agnostic user-value terms; the concrete "Mantine notification", "SWR revalidate", "`agk_…` key prefix", and `/users/{clientId}` route names from the issue body are realizations of the abstract terms used here and are settled during planning.
- **Design reference**: The `web/dashboard/` HTML prototype (`pages/clients.jsx`, #39) is the visual/interaction reference for this tab, not the shipping artifact; the shipping tab is this production SPA tab.
- **Standard web UX defaults**: Loading indicators, keyboard-dismissable dialogs (except where the one-time-secret and typed-confirmation gates intentionally restrict dismissal), accessible focus handling, and responsive table behavior follow standard modern-web expectations unless the issue specifies otherwise.
