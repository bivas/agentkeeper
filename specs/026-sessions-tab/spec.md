# Feature Specification: Operator Dashboard — Sessions Tab (Grouped Live Session Observability)

**Feature Branch**: `026-sessions-tab`

**Created**: 2026-07-01

**Status**: Draft

**Input**: GitHub issue #35 — `[web/dashboard] Sessions tab — grouped live session observability (chunk 7.6)` (Parent epic #16, chunk 7.6, PRD ref FR-050–059; acceptance AC-09). Depends on #33 (frontend scaffold, merged as `specs/020-frontend-scaffold`) and #28 (BFF Sessions endpoints, merged as `specs/024-bff-sessions`). Runs in parallel with the other Wave-3 tabs #34 (Users) and #36 (Audit).

## Overview

This feature builds the Operator Dashboard's **Sessions tab** — the operator-facing interface for live session observability. It answers "who is currently connected, since when, and until when?" and gives operators a fast way to cut sessions off during an incident. The default view groups active sessions by the client that owns them, so an operator sees one row per client with an at-a-glance summary and can expand any group to inspect the individual sessions underneath it.

The tab is built for both routine monitoring and incident response. Operators can switch between an "active only" view and a "recent (last 24 hours)" view that also surfaces expired and revoked sessions; keep the data fresh with a configurable auto-refresh cadence that remembers each operator's preference; revoke a single session or every session for a client (each destructive action gated by a typed confirmation); open a session in a detail drawer; and jump straight from a session into the Audit tab filtered to that session's events. Client and status filters, plus the current view, are reflected in the page's address so a particular view can be shared or deep-linked.

This tab is a pure presentation layer over the Sessions backend-for-frontend (BFF): it holds no data of its own, reads the client-grouped session data and mutates session state through the already-delivered session endpoints, and relies on the operator-identity foundation for attribution of the revoke actions it triggers. Those upstream contracts are treated as available dependencies, not open questions. It never displays raw secret material — an API key is only ever surfaced as its non-secret prefix.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See active sessions grouped by client (Priority: P1)

An operator opens the Sessions tab and immediately sees the currently active sessions grouped by the client that owns them. Each group is a single summary row that tells the operator, without expanding anything, which client it is, how many sessions it has, and the key timing facts across those sessions.

**Why this priority**: The grouped overview is the entry point of the whole tab and the minimum viable slice — it is the first thing an operator needs during monitoring or an incident, and every other action on the tab starts from a group or a session within it.

**Independent Test**: Load the Sessions tab against a backend with active sessions across several clients and confirm one summary row renders per client with the client's name and identifier, its active-session count, and the aggregated timing columns; confirm a client with a single active session and a client with many both render correctly, and that an empty backend shows an explicit "no active sessions" empty state rather than an error.

**Acceptance Scenarios**:

1. **Given** active sessions exist across multiple clients, **When** the Sessions tab loads, **Then** it shows one group row per client with the client's display name and identifier, the count of active sessions, the earliest created-at, the latest expires-at, and the latest last-activity across that client's sessions.
2. **Given** a client whose group holds more than one session, **When** its group row renders, **Then** it also shows the latest rotation timestamp across those sessions.
3. **Given** no active sessions exist, **When** the tab loads, **Then** an explicit empty state is shown instead of an error or a blank table.

---

### User Story 2 - Expand a group to inspect individual sessions (Priority: P1)

An operator expands a client's group row to reveal the individual sessions inside it, each with its own identity, lifecycle status, and timing details, so they can pinpoint a specific session to act on.

**Why this priority**: Grouped summaries locate the client, but every targeted action (revoke one, open the drawer, drill into audit) needs the individual session; without expansion the tab cannot support per-session work.

**Independent Test**: Expand a group with several sessions and confirm each session row shows a truncated session identifier with a copy affordance, the session status, created-at (absolute and relative), expires-at (absolute plus a live countdown), last-activity, and the API-key prefix (shown blank when the session was not derived from an API key). Confirm the raw session identifier can be copied and no raw key value is ever shown.

**Acceptance Scenarios**:

1. **Given** a client group with one or more sessions, **When** the operator expands it, **Then** each individual session is listed with a truncated session identifier (with a copy affordance), status, created-at, expires-at, last-activity, and the session's API-key prefix.
2. **Given** an individual session row, **When** it renders, **Then** created-at is shown both absolutely and relatively and expires-at is shown absolutely with a live countdown to expiry.
3. **Given** a session that was not derived from an API key, **When** its row renders, **Then** the API-key prefix field is blank rather than showing a placeholder secret.

---

### User Story 3 - Revoke sessions individually or for an entire client (Priority: P1)

An operator revokes a single misbehaving session, or — during an incident — every session belonging to a client in one action. Both are destructive and require an explicit confirmation; the per-client "revoke all" additionally requires the operator to type an exact confirmation word before it is enabled, and reports how many sessions were revoked.

**Why this priority**: Cutting off sessions is the tab's primary safety action and the acceptance criterion (AC-09) this feature owns; it must be reliable and hard to trigger by accident.

**Independent Test**: Revoke a single session and confirm it requires confirmation, then that the session is revoked and the view reflects the change. Trigger a per-client "revoke all" and confirm its confirm control stays disabled until the exact confirmation word is typed, then that confirming revokes all of that client's sessions and shows a notification stating how many were revoked.

**Acceptance Scenarios**:

1. **Given** an individual session, **When** the operator revokes it, **Then** an explicit confirmation is required and, once confirmed, that session is revoked and the view updates to reflect it.
2. **Given** a client group, **When** the operator chooses "Revoke all", **Then** the confirm control stays disabled until the operator types the exact required confirmation word.
3. **Given** the typed confirmation matches, **When** the operator confirms the per-client revoke, **Then** all of that client's sessions are revoked and a notification reports the number of sessions revoked (e.g., "Revoked N sessions").
4. **Given** a revoke action that the backend rejects, **When** it fails, **Then** a failure notification with a meaningful message is shown and no stale "revoked" state is presented.

---

### User Story 4 - Switch between active-only and recent-24h views (Priority: P2)

An operator toggles between the default "active only" view and a "recent (last 24 hours)" view that also includes sessions that have expired or been revoked in that window, with their status made visible, so they can review recent session history — not just what is live right now.

**Why this priority**: Reviewing recently ended sessions is important for investigations and post-incident review, but it layers on top of the core live view rather than being the entry point.

**Independent Test**: With the toggle on "active only", confirm only active sessions appear. Switch to "recent (24h)" and confirm expired and revoked sessions from the last 24 hours also appear with a visible status, and that switching back returns to the active-only set.

**Acceptance Scenarios**:

1. **Given** the tab, **When** it first loads, **Then** the view is "active only" by default and shows only active sessions.
2. **Given** the "recent (24h)" view, **When** it is selected, **Then** sessions that are active, expired, or revoked within the last 24 hours are shown, each with a visible status.
3. **Given** either view, **When** the operator switches to the other, **Then** the displayed session set updates to match the selected view.

---

### User Story 5 - Control refresh cadence with a remembered preference (Priority: P2)

An operator sets how often the session data auto-refreshes — choosing from a small set of intervals or turning auto-refresh off entirely — and the tab remembers that choice for next time so they don't have to reset it every visit.

**Why this priority**: Live freshness is central to observability, but a sensible default (auto-refresh every 15 seconds) already delivers the core value; per-operator tuning and persistence are a usability enhancement on top.

**Independent Test**: Confirm the tab auto-refreshes at the default cadence on first load, change the interval (including selecting "Manual"), confirm the refresh behavior changes accordingly, then reload the tab and confirm the previously chosen interval is still selected.

**Acceptance Scenarios**:

1. **Given** the tab on first use, **When** it loads, **Then** the refresh interval defaults to 15 seconds and the data refreshes on that cadence.
2. **Given** the refresh-interval control, **When** the operator selects a different interval (5s, 15s, 30s, 60s) or "Manual", **Then** the auto-refresh behavior changes to match, with "Manual" disabling auto-refresh so data only updates on an explicit refresh.
3. **Given** a chosen interval, **When** the operator leaves and returns to the tab (including after a reload), **Then** the previously chosen interval is still in effect.

---

### User Story 6 - Inspect a session in a drawer and drill into its audit trail (Priority: P2)

An operator clicks a session to open a side drawer showing that session's full detail, from which they can revoke it or jump directly to the Audit tab pre-filtered to that session's events.

**Why this priority**: A focused detail view and a one-click path to "what did this session do?" greatly speed up investigation, but they build on the list and revoke stories that must exist first.

**Independent Test**: Click a session, confirm a drawer opens showing all of that session's fields plus a revoke control and a "view audit events for this session" control; activate the audit control and confirm it navigates to the Audit tab scoped to that session.

**Acceptance Scenarios**:

1. **Given** a session, **When** the operator clicks it, **Then** a side drawer opens showing that session's full set of fields.
2. **Given** the session drawer, **When** it is open, **Then** it offers a control to revoke that session (subject to the same confirmation as elsewhere) and a control to view audit events for that session.
3. **Given** the drawer's "view audit events" control, **When** the operator activates it, **Then** the operator is taken to the Audit tab filtered to that session as the target (target identifier and a session target type).

---

### User Story 7 - Filter sessions and share the view via the URL (Priority: P2)

An operator narrows the sessions to a particular client and, in the 24-hour view, to particular statuses, and the current filters and view are reflected in the page address so the exact view can be bookmarked or shared with a colleague who opens it in the same state.

**Why this priority**: Filtering and shareable deep links make the tab usable at scale and collaborative during incidents, but they refine an already-working view rather than being the core slice.

**Independent Test**: Apply a client filter via a searchable client selector and confirm only that client's sessions show; in the 24h view apply a status multi-select and confirm only matching statuses show; confirm the address bar reflects the filters and view, and that opening that address in a fresh load reproduces the same filtered view.

**Acceptance Scenarios**:

1. **Given** the session view, **When** the operator selects a client from a searchable client filter, **Then** only that client's sessions (or group) are shown.
2. **Given** the "recent (24h)" view, **When** the operator selects one or more statuses in the status filter, **Then** only sessions with those statuses are shown; the status filter is available only in the 24h view.
3. **Given** any combination of view and filters, **When** it is applied, **Then** the page address reflects that state, and **When** that address is opened fresh, **Then** the same view and filters are restored.

---

### User Story 8 - Immediate feedback and always-fresh data after actions (Priority: P1)

After any session-mutating action (revoking one session or all of a client's sessions), the operator sees an immediate success-or-failure notification and the affected view refreshes so it reflects the real backend state without a manual reload.

**Why this priority**: Trustworthy feedback and revalidation is a cross-cutting guarantee the revoke stories depend on; without it operators cannot be sure a session was actually cut off.

**Independent Test**: Perform each mutation (revoke one, revoke all for a client) and confirm each raises a notification and refreshes the relevant data; force a failure and confirm a failure notification is shown and the view does not present a false "revoked" state.

**Acceptance Scenarios**:

1. **Given** any successful revoke, **When** it completes, **Then** a success notification is shown and the affected view's data is re-fetched so it matches the backend.
2. **Given** any failed revoke, **When** it fails, **Then** a failure notification with a meaningful message is shown and no stale success state is presented.

---

### Edge Cases

- **Empty / no matches**: The tab shows an explicit empty state (not an error) when there are no active sessions, when the 24h window holds no sessions, or when the current filters match nothing.
- **Expiry during viewing**: A session's expires-at countdown reaches zero while the operator is looking at it; on the next refresh the session leaves the active-only view (and, in the 24h view, reflects its expired status) rather than appearing to still be active.
- **Revoke of an already-ended session**: If a session is revoked or expires underneath the operator (e.g., they revoke a session another operator just revoked, or a client's "revoke all" finds zero remaining), the action surfaces the true outcome via notification and the view revalidates to the real state rather than showing a misleading result.
- **Typed-confirmation mismatch**: For the per-client "revoke all", any mismatch (including trailing whitespace or wrong case) leaves the confirm control disabled.
- **Non-key sessions**: Sessions not derived from an API key show a blank API-key prefix, never a placeholder or partial secret.
- **Status filter outside the 24h view**: The status multi-select is only meaningful when expired/revoked sessions can appear, so it is unavailable (or inert) in the active-only view.
- **Copy affordance**: The truncated session identifier offers a copy-to-clipboard affordance with a brief confirmation; the raw identifier is available to copy even though it is displayed truncated.
- **Backend load/error**: If the session data (or a drawer's detail) fails to load, the operator sees a clear error with a retry affordance rather than a silent blank; auto-refresh does not mask a persistent load failure.
- **Deep link to a stale view**: Opening a shared address whose filtered client or status no longer has matching sessions resolves to a valid empty state for those filters rather than an error.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001** (FR-050): The Sessions tab MUST, by default, present active sessions grouped by the owning client, showing one group row per client.
- **FR-002** (FR-050): Each group row MUST show the client's display name and identifier, the count of that client's active sessions, the earliest created-at, the latest expires-at, and the latest last-activity across those sessions.
- **FR-003** (FR-050): When a group contains more than one session, its group row MUST additionally show the latest rotation timestamp across that client's sessions.
- **FR-004** (FR-051): Each group row MUST be expandable to reveal its individual sessions as rows.
- **FR-005** (FR-051): Each individual session row MUST show a truncated session identifier with a copy affordance, the session's status, created-at, expires-at, last-activity, and the session's API-key prefix.
- **FR-006** (FR-051): Each session row MUST show created-at both as an absolute value and relative to now, and MUST show expires-at as an absolute value with a live countdown to expiry.
- **FR-007** (FR-051): For sessions not derived from an API key, the API-key prefix MUST be shown blank (never a placeholder or partial secret).
- **FR-008** (FR-052): The tab MUST provide a view toggle between "active only" (the default, showing only active sessions) and "recent (24h)" (additionally showing sessions expired or revoked within the last 24 hours, with a visible status column).
- **FR-009** (FR-053): The tab MUST provide a refresh-interval control offering 5s, 15s, 30s, 60s, and "Manual", defaulting to 15s, where "Manual" disables auto-refresh so data updates only on an explicit refresh.
- **FR-010** (FR-053): The chosen refresh interval MUST be persisted per operator so it is restored on the operator's later visits and reloads.
- **FR-011** (FR-054, AC-09): The tab MUST allow revoking an individual session, gated by an explicit confirmation, after which that session is revoked.
- **FR-012** (FR-055): The tab MUST allow revoking all of a client's sessions from that client's group, gated by a typed confirmation that keeps the confirm control disabled until the operator types the exact required confirmation word.
- **FR-013** (FR-055): On a successful per-client revoke-all, the tab MUST show a notification reporting the number of sessions revoked (e.g., "Revoked N sessions").
- **FR-014** (FR-054, FR-055): Every session-revoking action (per-session and per-client) MUST require an explicit confirmation step before it takes effect.
- **FR-015** (FR-056): Clicking a session MUST open a side drawer showing that session's full set of fields, including a control to revoke the session (subject to the same confirmation) and a control to view audit events for that session.
- **FR-016** (FR-057): The drawer's "view audit events" control MUST navigate the operator to the Audit tab pre-filtered to that session, carrying the session's identifier as the target and a session target type.
- **FR-017** (FR-058): The tab MUST provide a searchable client filter that narrows the view to a single client, and — only in the "recent (24h)" view — a status multi-select filter that narrows the view to selected statuses.
- **FR-018** (FR-059): The current view (active-only vs 24h) and active filters MUST be reflected in the page address, and opening that address fresh MUST restore the same view and filters.
- **FR-019** (FR-054, FR-055): Every successful session-mutating action MUST show a success notification and trigger a re-fetch/revalidation of the affected view so the displayed data matches the real backend state without a manual reload; every failed action MUST show a failure notification with a meaningful message and MUST NOT present a false "revoked" state.
- **FR-020**: The tab MUST present consistent loading, empty, and error states across the grouped view, the expanded session rows, and the drawer, with a retry affordance when a load fails; auto-refresh MUST NOT hide a persistent load failure.
- **FR-021**: The tab MUST NOT display, log, or retain raw API-key or other secret values anywhere; API keys are surfaced only as their non-secret prefix.

### Key Entities *(include if feature involves data)*

- **Session**: A single client session — its identifier, owning client, status (active/expired/revoked), created-at, expires-at, last-activity, rotation timestamp, and originating API-key prefix (if any). The core unit acted upon.
- **Client Session Group**: The aggregation of one client's sessions shown as a summary row — client name and identifier, active-session count, and the earliest/latest timing values across the group; expandable into its individual sessions.
- **Session Status**: The lifecycle state of a session (active, expired, revoked) that determines whether it appears in the active-only view and how it is labeled in the 24h view and status filter.
- **View Mode**: The selected scope of the tab — "active only" (default) or "recent (24h)" — which governs which sessions appear and whether the status filter is available.
- **Refresh Preference**: The operator's chosen auto-refresh interval (or "Manual"), persisted per operator across visits.
- **Session Drawer**: The transient side-panel presentation of one session's full detail, offering revoke and audit-drill-down actions.
- **Typed Confirmation**: The gate requiring the operator to type an exact confirmation word before the per-client "revoke all" is enabled.
- **Audit Drill-Down Link**: The navigation from a session to the Audit tab scoped to that session (session identifier as target, session target type).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can, on opening the tab, see every client with active sessions as a grouped summary and identify the client with the most active sessions without expanding any group.
- **SC-002**: An operator can locate and open a specific client's individual sessions in under 15 seconds using the grouped view and the client filter.
- **SC-003**: An operator can revoke a single session and, separately, all of a client's sessions; 100% of these actions require confirmation, and the per-client action cannot proceed until the exact confirmation word is typed.
- **SC-004**: After any revoke, 100% of the time a success-or-failure notification is shown and the affected view refreshes to match the backend without a manual reload; a successful per-client revoke reports the count of sessions revoked.
- **SC-005**: The tab refreshes on the default 15-second cadence out of the box, and a changed refresh interval (including "Manual") is still in effect after the operator reloads the tab in 100% of attempts.
- **SC-006**: In the "recent (24h)" view, sessions that expired or were revoked within the last 24 hours are visible with their status, while the default view shows only active sessions.
- **SC-007**: From any session an operator can reach that session's audit events in the Audit tab in a single action, with the Audit tab arriving pre-filtered to that session.
- **SC-008**: A filtered/deep-linked view can be shared such that opening its address reproduces the same view and filters in 100% of attempts.
- **SC-009**: 0 raw API-key or secret values are ever displayed on the tab; API keys appear only as their non-secret prefix, and non-key sessions show a blank prefix.

## Assumptions

- **Upstream contracts are available (not open questions)**: The Sessions BFF endpoints (#28, merged as `specs/024-bff-sessions`) provide the client-grouped session read data and the per-session and per-client revoke operations this tab consumes. The frontend scaffold (#33, merged as `specs/020-frontend-scaffold`) provides the app shell, routing, the validated data-fetch/auto-refresh boundary, the notification surface, and the URL/preference-persistence helpers this tab builds on. The operator-identity foundation attributes the revoke actions this tab triggers. These are treated as delivered dependencies, not work in this feature.
- **This is a presentation layer only**: The tab holds no data of its own; all persistence, session-state changes, audit emission, and the operator-action audit trail happen in the BFF and backend services and are out of scope here.
- **Concrete stack and route names (pinned by epic #16, not this spec)**: The production SPA stack — React + TypeScript + Vite, Mantine components (including the side Drawer), Tailwind for layout, SWR for data fetching/auto-refresh with a per-tab refresh interval, Zod validation at the fetch boundary, client-side routing, and `localStorage` for the persisted refresh preference — is fixed by the parent epic and delivered by the scaffold. Concrete realizations named in the issue body (the `/sessions` route, the `/audit?target_id=<uuid>&target_type=session` drill-down address, the specific revoke endpoints, and a `localStorage` key such as `ak-sess-refresh`) are implementations of the technology-agnostic terms used here and are settled during planning.
- **Per-client revoke endpoint shape**: Issue #35's body names the per-client revoke as `DELETE /api/users/{clientId}/sessions`, while epic #16 §2 (FR-055) names it `DELETE /api/sessions/by-client/{clientId}`. This spec is intentionally endpoint-agnostic — it requires the behavior ("revoke all of a client's sessions behind a typed confirmation, reporting the count") — and leaves the exact route to be reconciled against the delivered BFF (#28) during planning.
- **Session fields and statuses**: The session fields shown (identifier, status, created-at, expires-at, last-activity, rotation timestamp, API-key prefix) and the status set (active, expired, revoked) are those exposed by the Sessions BFF; the "recent (24h)" window is a rolling 24 hours ending at the current time.
- **"Users" vs "Client" terminology**: The domain entity owning sessions is the **client**; sessions are grouped by client identifier. The dashboard's separate management tab is labeled "Users", but this Sessions tab consistently refers to the owning entity as the client (consistent with the epic and the BFF).
- **FR range mapping (from epic #16, not this spec)**: Issue #35 cites PRD range FR-050–059. The issue body and epic §2 map FR-050 (grouped view), FR-051 (expand to individual sessions), FR-052 (active/24h toggle), FR-053 (polling + persistence), FR-054/AC-09 (per-session revoke), FR-055 (per-client revoke-all with typed confirm), FR-056 (session drawer), FR-057 (audit drill-down), and FR-058/FR-059 (filters + URL-sync). Consistent notification/revalidation behavior and consistent loading/empty/error states (FR-019, FR-020) and the no-raw-secret guarantee (FR-021) are informed-default requirements that keep the cited range fully addressed; they derive from the epic's cross-cutting conventions and do not change the feature's intent.
- **Parallel Wave-3 siblings are not dependencies**: The Users tab (#34) and Audit tab (#36) are authored concurrently in separate branches. This spec does not depend on their branches; the only interaction is the drill-down navigation into the Audit tab, which is expressed as a target-scoped address that the Audit tab is expected to honor.
- **Design reference**: The `web/dashboard/` HTML prototype (`pages/sessions.jsx`, #39) is the visual/interaction reference for this tab, not the shipping artifact; the shipping tab is this production SPA tab.
- **Standard web UX defaults**: Loading indicators, keyboard-dismissable drawers/dialogs (except where the typed-confirmation gate intentionally restricts the per-client revoke), accessible focus handling, live countdown updates, and responsive table behavior follow standard modern-web expectations unless the issue specifies otherwise.
