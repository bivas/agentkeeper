# Contract: Sessions Tab UI & Interaction Behavior

**Feature**: `027-sessions-tab` — mounted at the existing `/sessions` route
(scaffold app-shell). This is the presentation contract mapped to every user
story / functional requirement / acceptance scenario. Components consume the
feature hooks only (never `fetch`/`parse` directly). Mantine owns components;
Tailwind is layout-only (scaffold styling convention).

---

## A. Grouped view (US1 / FR-001, FR-002, FR-003)

- One **expandable summary row per client** (`GroupRow`), driven by
  `useSessionGroups()` (grouped read, R3).
- Each row shows: `clientName` + `clientId`, `sessionCount`, `earliestCreatedAt`,
  `latestExpiresAt`, `latestActivityAt` (absolute + relative), and
  `latestRotationAt` **only when `sessionCount > 1`** (FR-003).
- Empty backend → explicit **"No active sessions"** empty state (not an error /
  not a blank table) — FR-020, US1-AS3.

**AC**: AS1 one row per client with the 6 aggregates; AS2 rotation shown for
multi-session groups; AS3 empty state. `SC-001` (identify the busiest client
without expanding), `SC-002` (locate a client's sessions < 15s via group + filter).

## B. Expand → individual sessions (US2 / FR-004…FR-007)

- Expanding a `GroupRow` toggles `expandedClientIds` and renders `SessionRow`s
  from `useClientSessions(clientId)` (assumed flat read — Risk R2).
- Each `SessionRow` shows: **truncated `sessionId`** with a `CopyButton` (raw id
  copyable, brief "Copied" confirmation — edge case "copy affordance");
  `status` `Badge`; `createdAt` **absolute + relative**; `expiresAt` **absolute +
  live 1s countdown** (R8); `lastActivityAt`; `apiKeyPrefix` (**blank** when the
  session isn't key-derived — FR-007, never a placeholder/secret).

**AC**: AS1 fields incl. copy + prefix; AS2 created abs+rel & expires abs+countdown;
AS3 blank prefix for non-key sessions. `SC-009` (0 raw secrets).

## C. Revoke one / revoke all (US3 / US8 / FR-011…FR-014, FR-019)

- **Revoke one** (`SessionRow` + drawer): opens `RevokeSessionModal` (explicit
  confirm, FR-011/FR-014) → `useRevoke.session(id)` → success notification +
  revalidation (FR-019).
- **Revoke all** (`GroupRow` "Revoke all"): opens `RevokeAllModal` with a
  **typed-confirmation** field; confirm button **disabled until the typed text
  equals the client display name exactly** (case/whitespace-sensitive — R7,
  FR-012, edge case "typed-confirmation mismatch") → `useRevoke.client(clientId)`
  → **"Revoked N sessions"** notification (FR-013) + revalidation.
- Every mutation: success **or** failure notification (FR-019); failure shows the
  envelope message and never a stale "revoked" state (edge cases: already-ended
  session, revoke-all finds zero).

**AC**: AS1 single revoke needs confirm + updates; AS2 confirm disabled until exact
word; AS3 revoke-all reports count; AS4 failure notification, no stale state.
`SC-003` (100% confirmed; typed gate), `SC-004` (100% notify + revalidate).

## D. View toggle (US4 / FR-008)

- `SegmentedControl`: **Active only** (default) ↔ **Recent (24h)**, bound to
  `FilterState.view` (URL-synced). Mapping per Research R3.
- 24h view surfaces expired/revoked sessions with a visible `status` column/badge.

**AC**: AS1 default active-only; AS2 24h shows active/expired/revoked with status;
AS3 switching updates the set. `SC-006`.

## E. Refresh cadence + persistence (US5 / FR-009, FR-010)

- `Select` of `5s / 15s / 30s / 60s / Manual`, default **15s**, bound to SWR
  `refreshInterval`; **Manual** = `0` (no polling) + an explicit **Refresh**
  button (`mutate()`). Persisted to `localStorage` `ak-sess-refresh` (R4), restored
  on revisit/reload.

**AC**: AS1 default 15s cadence; AS2 changing interval / Manual changes behavior;
AS3 chosen interval restored after reload. `SC-005`.

## F. Session drawer + audit drill-down (US6 / FR-015, FR-016)

- Clicking a session opens `SessionDrawer` (Mantine `Drawer`) showing the full
  `SessionItem` field set, a **Revoke** control (same confirm as C), and a
  **"View audit events"** control → navigates to the Audit tab pre-filtered to the
  session (see [`audit-drilldown.md`](./audit-drilldown.md)).

**AC**: AS1 drawer with full fields; AS2 revoke + view-audit controls; AS3 navigates
to Audit scoped to the session. `SC-007`.

## G. Filters + URL sharing (US7 / FR-017, FR-018)

- **Client filter**: searchable `Select` (options from loaded groups — R6) → sets
  `client_id`, narrows the view.
- **Status filter**: `MultiSelect` of `active/expired/revoked`, **rendered/active
  only in the 24h view** (hidden/inert in active-only — FR-017, edge case).
- `view` + `client_id` + `status` are mirrored to the URL via `useFilterState`
  (R9); opening a shared URL restores the exact state; a no-match filter → valid
  empty state (edge cases).

**AC**: AS1 client filter narrows; AS2 status multi-select only in 24h; AS3 URL
reflects & restores state. `SC-008`.

## H. Loading / empty / error states + no-secrets (FR-020, FR-021)

- Consistent **loading** (`Skeleton`), **empty** (explicit copy), and **error**
  (`Alert` + **Retry** = `mutate()`) states across the grouped view, expanded
  rows, and drawer.
- Auto-refresh **must not mask** a persistent load failure: while SWR `error` is
  set, show a persistent error banner + retry even if stale data is present
  (Risk R6).
- **No raw secret** is ever displayed, logged, or retained — only `apiKeyPrefix`
  (FR-021 / SC-009).

---

## Per-story test files (`tests/features/sessions/`)

| Story | File | Asserts |
|---|---|---|
| US1 | `groupTable.test.tsx` | one row per client, 6 aggregates, rotation iff count>1, empty state |
| US2 | `expansion.test.tsx` | expand → rows; copy id; created abs+rel; expires countdown; blank prefix |
| US3/US8 | `revoke.test.tsx` | confirm gates; typed-word enable/disable; revoke one/all; "Revoked N"; failure path, no stale state |
| US4 | `viewToggle.test.tsx` | active-only default; 24h shows expired/revoked with status; query mapping |
| US5 | `refreshPreference.test.ts` | default 15s; persist + restore; Manual disables polling |
| US6 | `drawer.test.tsx` | drawer fields; revoke control; audit drill-down navigation target |
| US7 | `filtersUrl.test.tsx` | client/status filters; status only in 24h; URL round-trip |
