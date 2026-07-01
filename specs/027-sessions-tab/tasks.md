# Tasks: Operator Dashboard — Sessions Tab (Grouped Live Session Observability)

**Input**: Design documents from `specs/027-sessions-tab/`
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Tests**: REQUESTED. Plan.md's Constitution Check commits to per-story Vitest + Testing-Library specs authored **before** their module (Principle I, adapted — bounded deviation C1 inherited from `020-frontend-scaffold`; full-stack Testcontainers system suite remains epic sub-issue **#38**, out of scope here).

**Organization**: Tasks are grouped by user story (US1–US8, in spec.md priority order: P1 stories first — US1, US2, US3, US8 — then P2 stories — US4, US5, US6, US7) for independent implementation and testing.

**All paths are relative to repo root.** The SPA root is `web/dashboard/` (existing, delivered by `020-frontend-scaffold`). This feature is additive-only inside it; no backend service is modified.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 / US2 / US3 / US4 / US5 / US6 / US7 / US8 (omitted for Setup, Foundational, Polish)

---

## ⚠️ Named upstream dependency (read before starting US2)

**Risk R2 (top risk, plan.md "Risks & Dependencies"):** the merged Sessions BFF
(`specs/024-bff-sessions`, issue #28) exposes **only** the grouped aggregate read
(`GET /api/sessions` → summary rows) and single-session revoke. **No delivered
`/api/*` route today returns individual sessions per client, and no delivered
contract supplies a per-session `apiKeyPrefix`.** US2 (expand → session rows)
and US6 (drawer full detail) need that data. This is a genuine gap against the
*currently merged* BFF, not an oversight — it is called out explicitly as
**T017** below (a coordination task, not a code task) and the frontend build
proceeds against the **pinned** `SessionItem` schema (data-model.md §2) per
Research R2's mitigation, so the feature stays buildable/testable now.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm the additive feature can be built with zero new dependencies and stand up its folder skeleton inside the existing scaffold.

- [X] T001 [P] Confirm no new npm dependencies are required: check `web/dashboard/package.json` already lists Mantine v8 (`@mantine/core`, `@mantine/hooks`, `@mantine/notifications`), `@tabler/icons-react`, `swr`, `zod`, `dayjs`, `react-router-dom` (all delivered by `020-frontend-scaffold`); record confirmation in the PR description (plan.md "zero new deps" constraint).
- [X] T002 Create the feature folder skeleton: `web/dashboard/src/features/sessions/{api,components,components/states,lib}/` and `web/dashboard/tests/features/sessions/`, per plan.md Project Structure.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Domain schemas, filter/key seams, and the one new shared transport seam (`apiMutate`) every user story depends on.

**⚠️ CRITICAL**: No user story work begins until this phase is complete.

- [X] T003 [P] Create `web/dashboard/src/features/sessions/api/schemas.ts` per data-model.md §1–6: `SessionStatusSchema` (`z.enum(['active','expired','revoked'])`), `ClientSessionGroupSchema`, `GroupedSessionsPageSchema`, `SessionItemSchema` (`apiKeyPrefix: z.string().nullish()`), `ClientSessionsPageSchema`, `RevokeSessionResultSchema`, `RevokeAllResultSchema`, `ErrorEnvelopeSchema`.
- [X] T004 [P] Create `web/dashboard/src/features/sessions/filters.ts` per data-model.md §7 / research R9: `FilterStateSchema` (`{ view: 'active'|'recent24h', client_id: string, status: SessionStatus[] }`) and `defaults = { view: 'active', client_id: '', status: [] }`, for use with the scaffold's `useFilterState(schema, defaults)`.
- [X] T005 [P] Create `web/dashboard/src/features/sessions/api/keys.ts` — SWR key builders `groupedSessionsKey(filters)` and `clientSessionsKey(clientId, filters)` composing `/api/sessions` query strings per research R3 (active-only → `status=active`; recent-24h → `status=active,expired,revoked&start=now-24h&end=now`, intersected with the 24h status multi-select).
- [X] T006 Extend `web/dashboard/src/lib/api/errors.ts` (EXISTING, shared scaffold module) with a typed `ApiError` (`name: 'ApiError'`, fields `status`, `code`, `message`, `details?`) per contracts/mutation-boundary.md — additive; does not change `ValidationError`/`HttpError`.
- [X] T007 Create `web/dashboard/src/lib/api/mutation.ts` (NEW shared transport seam, reusable by sibling Wave-3 tabs) — `apiMutate<T>(url, init: { method: 'POST'|'DELETE', body?: unknown }, schema?: ZodType<T>): Promise<T | void>` per contracts/mutation-boundary.md: `fetch` with the method/body; non-2xx → parse `ErrorEnvelope` into `ApiError` (T006), fallback to `HttpError` if unparseable; 2xx → `schema.parse` when given, else `void` (depends on T003, T006).
- [X] T008 [P] Create `web/dashboard/src/features/sessions/lib/time.ts` — Day.js absolute + `fromNow()` relative formatting helpers, and a countdown-to-`expiresAt` calculator consumed by a shared 1s `useInterval` tick (research R8).
- [X] T009 [P] Create `web/dashboard/src/features/sessions/lib/refreshPreference.ts` — wraps the scaffold's `getPreference`/`setPreference` (`src/lib/storage/preferences.ts`) for key `sess-refresh` (→ `ak-sess-refresh`), validating the stored value against `runtime.ts`'s `liveRefreshChoicesMs` plus `0` (Manual), falling back to `15000` (data-model.md §8 / research R4).

**Checkpoint**: Foundation ready — user stories can proceed.

---

## Phase 3: User Story 1 - See active sessions grouped by client (Priority: P1) 🎯 MVP

**Goal**: Loading `/sessions` shows one expandable summary row per client with the client's name/id, active-session count, and aggregate timing columns; an empty backend shows an explicit empty state.

**Independent Test**: Load the tab against a backend with active sessions across several clients and confirm one summary row renders per client with the 6 aggregate fields; confirm single-session and multi-session clients both render correctly (rotation column iff `sessionCount > 1`); confirm an empty backend shows "No active sessions" rather than an error or blank table.

### Tests for User Story 1 ⚠️ (write first, MUST fail)

- [X] T010 [P] [US1] Write `web/dashboard/tests/features/sessions/groupTable.test.tsx`: stub `fetch` for `GET /api/sessions` with a multi-client `GroupedSessionsPage` payload; assert one row per client showing `clientName`+`clientId`, `sessionCount`, `earliestCreatedAt`, `latestExpiresAt`, `latestActivityAt`; assert `latestRotationAt` renders only when `sessionCount > 1`; assert an empty `groups: []` response renders an explicit "No active sessions" empty state, not an error or blank table (spec US1-AS1/AS2/AS3; SC-001, SC-002).

### Implementation for User Story 1

- [X] T011 [US1] Create `web/dashboard/src/features/sessions/api/useSessionGroups.ts` — `useSessionGroups(filters)` wrapping the scaffold's `useValidatedSWR(groupedSessionsKey(filters), GroupedSessionsPageSchema, { refreshInterval })` (depends on T003, T005).
- [X] T012 [US1] Create `web/dashboard/src/features/sessions/components/states/LoadingState.tsx`, `EmptyState.tsx`, `ErrorState.tsx` — shared `Skeleton` / explicit empty-copy / `Alert` + Retry (`mutate()`) components reused by US1, US2, and US6 (FR-020).
- [X] T013 [US1] Create `web/dashboard/src/features/sessions/components/GroupRow.tsx` — renders the six group aggregates (FR-001, FR-002), `latestRotationAt` shown only when `sessionCount > 1` (FR-003).
- [X] T014 [US1] Create `web/dashboard/src/features/sessions/components/GroupTable.tsx` — renders a `GroupRow` per item from `useSessionGroups` (T011), delegating to `LoadingState`/`EmptyState`/`ErrorState` (T012) for the three non-happy-path states.
- [X] T015 [US1] Create `web/dashboard/src/features/sessions/SessionsTab.tsx` calling the scaffold's `useFilterState(FilterStateSchema, defaults)` (T004) and passing the resulting `filters` into `GroupTable` (T014) — which forwards `filters` to `useSessionGroups(filters)` (T011) — as the tab's single source of filter state; mount `GroupTable` with that wiring; replace the placeholder body of `web/dashboard/src/routes/SessionsRoute.tsx` (EXISTING) with `<SessionsTab />`.
- [X] T016 [US1] Make `groupTable.test.tsx` (T010) pass; confirm `npm run lint && npm run test && npm run build` exit 0 for the US1 slice.

**Checkpoint**: US1 fully functional and independently testable — this is the MVP.

---

## Phase 4: User Story 2 - Expand a group to inspect individual sessions (Priority: P1)

**Goal**: Expanding a client's group row reveals its individual sessions, each with a truncated copyable id, status, timing fields (created abs+rel, expires abs+countdown), and a blank-or-real API-key prefix.

**Independent Test**: Expand a group with several sessions and confirm each row shows a truncated session id with a copy affordance, status, created-at (absolute+relative), expires-at (absolute + live countdown), last-activity, and the API-key prefix (blank when not key-derived); confirm the raw id is copyable and no raw key value is ever shown.

- [X] T017 [US2] **Coordination task — cross-service, OUT OF SCOPE for code changes in this branch (Risk R2 / Research R2, BLOCKING).** Record/communicate the individual-session flat-mode read dependency with the Sessions BFF owner (`specs/024-bff-sessions`, issue #28) — e.g. a comment on #28 or a new tracking issue — requesting `GET /api/sessions?client_id={id}&group=false&status=…&start=…&end=…` → `200 { "sessions": SessionItem[], "nextCursor": "" }` including `apiKeyPrefix` (blank/absent for non-key sessions), per contracts/sessions-consumption.md §2. **Do not modify `024-bff-sessions` or any backend service from this worktree** (plan.md: "no backend service is modified by this feature"). T018–T022 below build and test the frontend against the **pinned** `SessionItem` schema (data-model.md §2) regardless of this task's resolution, per Research R2's stated mitigation — the schema is the contract until the BFF confirms/adds it.

### Tests for User Story 2 ⚠️ (write first, MUST fail)

- [X] T018 [P] [US2] Write `web/dashboard/tests/features/sessions/expansion.test.tsx`: stub `fetch` for the flat read (`GET /api/sessions?...&group=false`) with a `ClientSessionsPage` payload shaped per the pinned `SessionItem` schema; assert expanding a group renders one row per session with a truncated id + copy affordance (raw id copied via `useClipboard`), status, `createdAt` shown absolute+relative, `expiresAt` shown absolute + a live countdown, and a **blank** `apiKeyPrefix` for a session where it is null/absent (spec US2-AS1/AS2/AS3; SC-009).

### Implementation for User Story 2

- [X] T019 [US2] Create `web/dashboard/src/features/sessions/api/useClientSessions.ts` — `useClientSessions(clientId, filters)` wrapping `useValidatedSWR(clientSessionsKey(clientId, filters), ClientSessionsPageSchema, { refreshInterval })`; isolates the assumed URL/`group=false` flag from T017 in this single file so a future route change touches only this hook (depends on T003, T005).
- [X] T020 [US2] Create `web/dashboard/src/features/sessions/components/SessionRow.tsx` — `CopyButton`/`useClipboard` truncated `sessionId` (raw value copyable), status `Badge`, `createdAt` abs+rel and `expiresAt` abs + live 1s countdown (via `lib/time.ts` T008 + `useInterval`), `apiKeyPrefix` rendered as empty string when nullish/absent (FR-005, FR-006, FR-007).
- [X] T021 [US2] Add `expandedClientIds: Set<string>` state to `GroupTable.tsx`/`GroupRow.tsx` (T013/T014); expanding a `GroupRow` renders its `SessionRow`s from `useClientSessions(clientId, filters)` (T019), reusing `LoadingState`/`EmptyState`/`ErrorState` (T012) for that group's sub-list.
- [X] T022 [US2] Make `expansion.test.tsx` (T018) pass; confirm no raw secret/key value renders anywhere in the expanded rows (FR-021, SC-009).

**Checkpoint**: US1 + US2 independently functional.

---

## Phase 5: User Story 3 - Revoke sessions individually or for an entire client (Priority: P1)

**Goal**: An operator can revoke one session (explicit confirm) or all of a client's sessions (typed-confirmation gate), with a "Revoked N sessions" notification on the per-client action. This is the tab's AC-09 acceptance criterion.

**Independent Test**: Revoke a single session and confirm it requires confirmation, then that it is revoked and the view reflects the change. Trigger a per-client "revoke all" and confirm its confirm control stays disabled until the exact confirmation word is typed, then that confirming revokes all of that client's sessions and shows a notification stating how many were revoked.

### Tests for User Story 3 ⚠️ (write first, MUST fail)

- [X] T023 [P] [US3] Write `web/dashboard/tests/features/sessions/revoke.test.tsx` (happy-path section): stub `DELETE /api/sessions/{id}` and `POST /api/users/{clientId}/sessions/revoke-all` returning 200; assert single-session revoke requires an explicit confirm before the request fires (FR-011, FR-014 — **AC-09**); assert the per-client "Revoke all" confirm button stays disabled until the typed text exactly equals the client's display name (case/whitespace-sensitive — trailing space or wrong case keeps it disabled), then confirming fires the request and shows a "Revoked N sessions" notification with `N = revokedCount` (spec US3-AS1/AS2/AS3; SC-003, SC-004).

### Implementation for User Story 3

- [X] T024 [US3] Create `web/dashboard/src/features/sessions/api/useRevoke.ts` — `useRevoke.session(sessionId)` → `apiMutate('/api/sessions/{id}', { method: 'DELETE' }, RevokeSessionResultSchema)`; `useRevoke.client(clientId)` → `apiMutate('/api/users/{clientId}/sessions/revoke-all', { method: 'POST' }, RevokeAllResultSchema)`; both call SWR `mutate()` on the affected read key(s) and raise a Mantine success notification on success (revoke-all message includes `revokedCount`) per contracts/mutation-boundary.md (depends on T003, T005, T007).
- [X] T025 [US3] Create `web/dashboard/src/features/sessions/components/RevokeSessionModal.tsx` — Mantine `Modal` with an explicit confirm step for single-session revoke (FR-011, FR-014).
- [X] T026 [US3] Create `web/dashboard/src/features/sessions/components/RevokeAllModal.tsx` — Mantine `Modal` with a text input; confirm button disabled unless `typed === clientName` exactly (no trim/normalize — research R7, FR-012).
- [X] T027 [US3] Wire a "Revoke" action into `SessionRow.tsx` (T020, opens `RevokeSessionModal` → `useRevoke.session`) and a "Revoke all" action into `GroupRow.tsx` (T013, opens `RevokeAllModal` → `useRevoke.client`).
- [X] T028 [US3] Make the happy-path assertions in `revoke.test.tsx` (T023) pass.

**Checkpoint**: US1 + US2 + US3 independently functional — per-session and per-client revoke work end to end with confirmation and count reporting (AC-09 satisfied).

---

## Phase 6: User Story 8 - Immediate feedback and always-fresh data after actions (Priority: P1)

**Goal**: Every revoke (single or per-client) surfaces a success-or-failure notification and revalidates the affected view. This is a cross-cutting guarantee delivered by the same `apiMutate`/`useRevoke` seam built in US3 (Research R5 maps this decision to "US3, US8" jointly); this phase completes and proves the **failure** side and the multi-view revalidation guarantee that US3's happy-path tests did not yet cover.

**Independent Test**: Perform each mutation (revoke one, revoke all for a client) and confirm each raises a notification and refreshes the relevant data; force a failure and confirm a failure notification is shown and the view does not present a false "revoked" state.

- [X] T029 [US8] Extend `web/dashboard/tests/features/sessions/revoke.test.tsx` (T023) with a failure-path section: stub a non-2xx `ErrorEnvelope` for both `DELETE /api/sessions/{id}` and `POST .../sessions/revoke-all`; assert a failure notification shows the envelope's `message`, no stale "revoked" state is presented in the UI, and the affected view still revalidates afterward (spec US3-AS4; US8-AS1/AS2; SC-004).
- [X] T030 [US8] In `useRevoke.ts` (T024), verify (adjusting if needed) that every successful **and** failed revoke calls SWR `mutate()` on both the grouped-read key (`groupedSessionsKey`) and, when a group is expanded, the corresponding `clientSessionsKey` — so a revoke triggered from an expanded session row also refreshes its own list, not only the group summary (FR-019). Make the extended `revoke.test.tsx` (T029) pass.

**Checkpoint**: The P1 slice (US1, US2, US3, US8 — grouped view, expansion, revoke one/all, notify+revalidate) is complete and independently testable. This is the full acceptance-criterion-bearing (AC-09) increment.

---

## Phase 7: User Story 4 - Switch between active-only and recent-24h views (Priority: P2)

**Goal**: A view toggle switches between "active only" (default) and "recent (24h)", which also surfaces expired/revoked sessions with a visible status.

**Independent Test**: With the toggle on "active only", confirm only active sessions appear. Switch to "recent (24h)" and confirm expired and revoked sessions from the last 24 hours also appear with a visible status, and that switching back returns to the active-only set.

### Tests for User Story 4 ⚠️ (write first, MUST fail)

- [X] T031 [P] [US4] Write `web/dashboard/tests/features/sessions/viewToggle.test.tsx`: assert the default view is active-only and its read key sends `status=active`; switching to recent-24h sends `status=active,expired,revoked&start=<now-24h>&end=<now>` and renders expired/revoked rows with a visible status; switching back restores the active-only query and result set (spec US4-AS1/AS2/AS3; SC-006).

### Implementation for User Story 4

- [X] T032 [US4] Create `web/dashboard/src/features/sessions/components/SessionsToolbar.tsx` — Mantine `SegmentedControl` ("Active only" / "Recent (24h)") bound to `FilterState.view` (T004) via the scaffold's `useFilterState`.
- [X] T033 [US4] Wire `SessionsToolbar` (T032) into `SessionsTab.tsx` (T015); ensure `GroupRow`/`SessionRow` (T013/T020) render a visible status column/`Badge` when `view === 'recent24h'`.
- [X] T034 [US4] Make `viewToggle.test.tsx` (T031) pass.

---

## Phase 8: User Story 5 - Control refresh cadence with a remembered preference (Priority: P2)

**Goal**: A refresh-interval control (5s/15s/30s/60s/Manual, default 15s) drives SWR polling and persists the operator's choice across visits.

**Independent Test**: Confirm the tab auto-refreshes at the default cadence on first load, change the interval (including "Manual"), confirm the refresh behavior changes accordingly, then reload the tab and confirm the previously chosen interval is still selected.

### Tests for User Story 5 ⚠️ (write first, MUST fail)

- [ ] T035 [P] [US5] Write `web/dashboard/tests/features/sessions/refreshPreference.test.ts`: assert the default cadence is 15000ms on first load; selecting 5s/30s/60s/Manual changes the `refreshInterval` passed to `useSessionGroups`/`useClientSessions` (Manual → `0`, disabling polling and requiring the explicit Refresh button); assert the chosen interval is read back from `ak-sess-refresh` after a simulated reload (spec US5-AS1/AS2/AS3; SC-005).

### Implementation for User Story 5

- [ ] T036 [US5] Add a refresh-interval `Select` (`5s/15s/30s/60s/Manual`) + an explicit "Refresh" button to `SessionsToolbar.tsx` (T032), reading/writing via `refreshPreference.ts` (T009) and passing the resolved value as the `refreshInterval` option to `useSessionGroups` (T011) and any open `useClientSessions` (T019); the Refresh button calls SWR `mutate()` directly.
- [ ] T037 [US5] Make `refreshPreference.test.ts` (T035) pass.

---

## Phase 9: User Story 6 - Inspect a session in a drawer and drill into its audit trail (Priority: P2)

**Goal**: Clicking a session opens a side drawer with its full detail, a revoke control, and a control that navigates to the Audit tab pre-filtered to that session.

**Independent Test**: Click a session, confirm a drawer opens showing all of that session's fields plus a revoke control and a "view audit events for this session" control; activate the audit control and confirm it navigates to the Audit tab scoped to that session.

### Tests for User Story 6 ⚠️ (write first, MUST fail)

- [ ] T038 [P] [US6] Write `web/dashboard/tests/features/sessions/drawer.test.tsx`: clicking a `SessionRow` opens a `Drawer` showing the full `SessionItem` field set plus a Revoke control and a "View audit events" control; activating the latter (inside a `MemoryRouter`) navigates to `/audit?target_id={sessionId}&target_type=session` per contracts/audit-drilldown.md (spec US6-AS1/AS2/AS3; SC-007).

### Implementation for User Story 6

- [ ] T039 [US6] Create `web/dashboard/src/features/sessions/components/SessionDrawer.tsx` — Mantine `Drawer` rendering the full `SessionItem` detail; a Revoke control reusing `useRevoke.session` (T024) gated by `RevokeSessionModal` (T025) — this automatically extends US8's notify+revalidate guarantee (T030) to the drawer path; a "View audit events" control using `useNavigate()` to `/audit?target_id={sessionId}&target_type=session`.
- [ ] T040 [US6] Add `drawerSessionId: string | null` state to `SessionsTab.tsx` (T015); clicking a `SessionRow` (T020) opens `SessionDrawer` (T039) for that session's id.
- [ ] T041 [US6] Make `drawer.test.tsx` (T038) pass.

---

## Phase 10: User Story 7 - Filter sessions and share the view via the URL (Priority: P2)

**Goal**: A searchable client filter and (24h-view-only) status multi-select narrow the view; the current view and filters are reflected in the URL and restored on a fresh load.

**Independent Test**: Apply a client filter via a searchable client selector and confirm only that client's sessions show; in the 24h view apply a status multi-select and confirm only matching statuses show; confirm the address bar reflects the filters and view, and that opening that address in a fresh load reproduces the same filtered view.

### Tests for User Story 7 ⚠️ (write first, MUST fail)

- [ ] T042 [P] [US7] Write `web/dashboard/tests/features/sessions/filtersUrl.test.tsx`: selecting a client in the searchable filter narrows the rendered groups/sessions to that client and sets `?client_id=`; in `recent24h` view, selecting statuses in the multi-select narrows results and sets repeated `?status=`; the status control is hidden/inert in `active` view; rendering the tab at a URL with `view`, `client_id`, and `status` params restores that exact filtered state on a fresh mount (spec US7-AS1/AS2/AS3; SC-008).

### Implementation for User Story 7

- [ ] T043 [US7] Add a searchable client `Select` to `SessionsToolbar.tsx` (T032), with options derived from the currently-loaded groups (`clientId` → `clientName`, de-duplicated and sorted — research R6), bound to `FilterState.client_id`.
- [ ] T044 [US7] Add a status `MultiSelect` (`active`/`expired`/`revoked`) to `SessionsToolbar.tsx` (T032), rendered/enabled only when `FilterState.view === 'recent24h'` (hidden/inert in `active` — FR-017 edge case), bound to `FilterState.status`.
- [ ] T045 [US7] Confirm `SessionsTab.tsx` (T015) sources `view`/`client_id`/`status` exclusively from the scaffold's `useFilterState(FilterStateSchema, defaults)` (T004) — no duplicate component state — so the URL round-trips and a filter matching nothing resolves to the existing `EmptyState` (T012) rather than an error.
- [ ] T046 [US7] Make `filtersUrl.test.tsx` (T042) pass.

---

## Phase 11: Polish & Cross-Cutting Concerns

- [ ] T047 [P] Extend the persistent-error-not-masked-by-refresh assertion (Risk R6 / FR-020) in each of the following three per-story test files, adding a case where not already present: stub a persistent SWR `error` while stale `data` remains present and assert the error banner + Retry (`ErrorState`, T012) renders instead of the stale content —
  - `groupTable.test.tsx` (T010) for `GroupTable` (T014);
  - `expansion.test.tsx` (T018) for the expanded `SessionRow` list (T021);
  - `drawer.test.tsx` (T038) for `SessionDrawer` (T039).
- [ ] T048 [P] Run `npm run test:coverage` from `web/dashboard/` and confirm coverage is emitted over `src/features/sessions/**` and `src/lib/api/mutation.ts`.
- [ ] T049 Run the quickstart.md gate commands (`npm run lint`, `npm run test`, `npm run test:coverage`, `npm run build`, `npm run typecheck:tests`) and confirm all exit 0.
- [ ] T050 Execute the quickstart.md manual walkthrough steps 1, 3, 4, 5, 6, 8, 9 against a seeded BFF (live-verifiable without R2); steps 2 and 7 (session-detail data via the flat read) remain subject to the Risk R2 caveat until T017's dependency is resolved upstream.
- [ ] T051 [P] Confirm zero new npm dependencies were introduced: `git diff web/dashboard/package.json web/dashboard/package-lock.json` is empty (plan.md's zero-new-deps constraint).

---

## Validation Gate (Feature Completion)

Mirrors plan.md / quickstart.md:

1. **MVP gate** (SC-001/SC-002, AC-09): US1+US2+US3+US8 (T010–T030) pass independently — grouped view, expansion, revoke one/all with confirmation + count, notify+revalidate on success and failure.
2. **View + refresh** (SC-005/SC-006): `viewToggle.test.tsx` and `refreshPreference.test.ts` (T031–T037) pass.
3. **Drawer + audit drill-down** (SC-007, SC-009): `drawer.test.tsx` (T038–T041) passes; no raw secret ever renders.
4. **Filters + URL** (SC-008): `filtersUrl.test.tsx` (T042–T046) passes.
5. **Gate commands** (T049): `lint`, `test`, `test:coverage`, `build`, `typecheck:tests` all exit 0.
6. **Zero new deps** (T051): `package.json`/`package-lock.json` diff is empty.
7. **R2 dependency tracked, not silently assumed** (T017): the coordination task is filed/communicated with the `#28` owner before or during US2 implementation.

---

## Dependencies & Execution Order

### Phase dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup (T002's folders). T007 depends on T003 (schemas) and T006 (`ApiError`). **Blocks all user stories.**
- **US1 (Phase 3, P1)**: depends on Foundational (T003 schemas, T005 keys). MVP.
- **US2 (Phase 4, P1)**: depends on Foundational (T003, T005) and reuses US1's `GroupRow`/`GroupTable` (T013/T014) and shared states (T012). T017 (coordination) has no code dependents but should be actioned before/alongside T018–T022.
- **US3 (Phase 5, P1)**: depends on Foundational (T007 `apiMutate`) and reuses `SessionRow`/`GroupRow` (T020/T013) from US1/US2.
- **US8 (Phase 6, P1)**: depends on US3 (T024 `useRevoke`, T023 test file) — extends the same seam and test file rather than introducing new ones.
- **US4 (Phase 7, P2)**: depends on Foundational (T004 filters) and US1 (`GroupRow`/`SessionRow` for the status column).
- **US5 (Phase 8, P2)**: depends on Foundational (T009 `refreshPreference`) and US4 (`SessionsToolbar`, T032).
- **US6 (Phase 9, P2)**: depends on US3 (T024 `useRevoke.session`, T025 `RevokeSessionModal`) and US1 (`SessionRow` click target, T020).
- **US7 (Phase 10, P2)**: depends on Foundational (T004 filters) and US4 (`SessionsToolbar`, T032).
- **Polish (Phase 11)**: after the desired user stories are complete.

### User-story dependency notes

- US1, US2, US3, US8, US4, US5, US6, US7 are each independently testable per their own spec.md "Independent Test". US8 is a thin cross-cutting completion of US3's mutation seam rather than a separate component tree (per Research R5's joint "US3, US8" mapping) — its test additions live in US3's `revoke.test.tsx` file rather than a new one.
- US6's drawer reuses US3's `useRevoke.session`/`RevokeSessionModal` verbatim, so US8's notify+revalidate guarantee (T030) automatically covers the drawer's revoke path with no new implementation.
- US4, US5, US7 all extend the same `SessionsToolbar.tsx` (T032) — sequential within that file, but each has its own test file and is independently verifiable.

### Within each story

- Tests (T010, T018, T023/T029, T031, T035, T038, T042) are written and FAIL before their implementation, per the constitution's Test-First Delivery (adapted, C1).
- Foundational seams (schemas, keys, mutation) → hooks → components → wiring into `SessionsTab.tsx`.

### Parallel opportunities

- Setup: T001 ‖ T002 is sequential in practice (T002 needs no external state, but there is nothing to parallelize meaningfully); treat as sequential.
- Foundational: T003, T004, T005, T008, T009 in parallel; T006 before T007.
- US1: T010 (test) ‖ then T011, T012, T013 in parallel; then T014; then T015; then T016.
- US2: T017 (coordination, independent) ‖ T018 (test); then T019, T020 in parallel; then T021; then T022.
- US3: T023 (test) ‖ then T024; then T025, T026 in parallel; then T027; then T028.
- US8: T029 (test) then T030 (same file/seam, sequential).
- US4: T031 (test) ‖ then T032; then T033; then T034.
- US5: T035 (test) ‖ then T036; then T037.
- US6: T038 (test) ‖ then T039; then T040; then T041.
- US7: T042 (test) ‖ then T043, T044 in parallel; then T045; then T046.
- Polish: T047, T048, T051 in parallel; T049 after all stories; T050 after T049.

---

## Parallel Example: User Story 3

```bash
# Test first:
Task: "T023 [US3] revoke.test.tsx happy-path in web/dashboard/tests/features/sessions/revoke.test.tsx"

# Then implementation (some in parallel):
Task: "T024 [US3] useRevoke.ts in web/dashboard/src/features/sessions/api/useRevoke.ts"
Task: "T025 [US3] RevokeSessionModal.tsx in web/dashboard/src/features/sessions/components/RevokeSessionModal.tsx"
Task: "T026 [US3] RevokeAllModal.tsx in web/dashboard/src/features/sessions/components/RevokeAllModal.tsx"
```

---

## Implementation Strategy

### MVP first (US1 + US2 + US3 + US8, all P1)

1. Phase 1 Setup → Phase 2 Foundational.
2. Phase 3 US1 → **STOP and validate**: grouped view renders/empties correctly.
3. Phase 4 US2 → expansion works against the pinned `SessionItem` schema (T017 dependency tracked, not blocking frontend work).
4. Phase 5 US3 → revoke one / revoke all work with confirmation + count (**AC-09** satisfied here).
5. Phase 6 US8 → failure-path + multi-key revalidation proven.
6. **STOP and VALIDATE**: the full P1 slice is demoable — this is the safety-critical MVP (grouped observability + confirmed revocation).

### Incremental delivery (P2 stories)

7. Phase 7 US4 → active-only ↔ recent-24h toggle.
8. Phase 8 US5 → refresh cadence + persistence.
9. Phase 9 US6 → drawer + audit drill-down (reuses US3's revoke seam).
10. Phase 10 US7 → client/status filters + URL sharing.
11. Phase 11 Polish → coverage, gate commands, quickstart walkthrough, zero-new-deps re-confirmation.

Each story adds value without breaking previous ones.

---

## Notes

- `[P]` = different files, no incomplete-task dependency.
- `[Story]` maps each task to its user story for traceability.
- Verify each story's tests FAIL before implementing (constitution Principle I, adapted C1).
- **T017 is a coordination/tracking task, not a code task** — it must not result in edits to `specs/024-bff-sessions/` or any backend service from this worktree. The gap it names (Risk R2) is real against the currently merged BFF and is intentionally not hidden.
- Commit after each task or logical group on branch `027-sessions-tab`.
- The repo-level Testcontainers system suite covering this tab end-to-end against a live BFF remains epic sub-issue **#38**.
