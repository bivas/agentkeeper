# Tasks: Operator Dashboard — Audit Tab (Log Viewer, Live Tail, Export, Saved Views)

**Input**: Design documents from `specs/028-audit-tab/`
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Tests**: REQUESTED. The constitution (Principle I — Test-First Delivery) mandates TDD. Per-story Vitest + Testing-Library specs are written **before** their implementation and MUST fail first. The full-stack Testcontainers system suite is the bounded deviation **C1** (plan.md Constitution Check) and is owned by the epic integration effort (#38); out of scope here.

**Organization**: Tasks are grouped by user story (US1–US5, priority order P1/P1/P2/P2/P3) for independent implementation and testing.

**All paths are relative to repo root.** The SPA root is `web/dashboard/`. The only file edited outside `web/dashboard/src/features/audit/` and `web/dashboard/tests/features/audit/` is `web/dashboard/src/routes/AuditRoute.tsx` (T014).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 / US2 / US3 / US4 / US5 (omitted for Setup, Foundational, Polish)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm the existing scaffold is a clean, buildable base and stub the new module's directory layout before any Audit-specific code lands. No new dependencies are added (plan.md — zero new deps); no project re-initialization is needed since the scaffold (`020-frontend-scaffold`) already exists.

- [X] T001 [P] Create the empty module skeleton directories `web/dashboard/src/features/audit/hooks/`, `web/dashboard/src/features/audit/components/`, and `web/dashboard/tests/features/audit/` (no logic yet) so subsequent tasks have a stable target.
- [X] T002 Confirm baseline from `web/dashboard/`: `npm ci && npm run lint && npm run test && npm run build` all exit 0 on the pre-existing scaffold before any Audit tab code is added (regression guard; no code change in this task).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The domain shapes every one of the five user stories imports — the event/response wire schema and the 11-filter/time-range model (incl. the 7-day cap validator used by both browsing and export).

**⚠️ CRITICAL**: No user story work begins until this phase is complete.

- [X] T003 [P] Create `AuditEvent`, `AuditEventsResponse`, and `AuditFilter` Zod schemas in `web/dashboard/src/features/audit/schemas.ts` per `data-model.md` §1–3: nested `actor{id,type,name,roles?}` / `target{id,type,name}.partial().optional()` / `result{status,reason?}` / `source{service,instance?}` / `metadata: record<string,unknown>`; `AuditEventsResponse{items,next_cursor,elapsed_ms}` (no `total` field, research R3); `AuditFilter` covering all 11 canonical param names (`actor_type, actor_id, actor_name, action, target_type, target_id, target_name, result_status, correlation_id, source_service`) plus `range/start/end` — matching `contracts/url-contract.md` §1 1:1.
- [X] T004 Create `AuditFilter` defaults (all fields `''`, `range='24h'`) and `validateRange(filter): {start,end} | {error}` in `web/dashboard/src/features/audit/filters.ts` per `data-model.md` §4 (Day.js): resolves `range ∈ {1h,6h,24h,7d,custom}` to RFC3339 `start`/`end` (`custom` uses stored `start`/`end`), defaults to `24h` when `range` is absent, allows exactly 7 days, rejects `end-start > 7d` with a clear error message. Depends on T003 (imports `AuditFilter`).

**Checkpoint**: Foundation ready — user stories can proceed.

---

## Phase 3: User Story 1 - Filter and browse the audit log (Priority: P1) 🎯 MVP

**Goal**: An operator can narrow the audit log with all 11 structured filters (AND-combined), page through results in stable order, see the result count + `elapsed_ms`, and have the full filter state round-trip through the URL.

**Independent Test**: Load `/audit` against a populated (or stubbed) backend and confirm the table renders the FR-007 columns, each of the 11 filters narrows correctly and combines, the time range defaults to 24h and rejects >7d, count + elapsed time are shown, paging advances with no dup/skip, and the URL reproduces the identical view on reload/share (`quickstart.md` steps 2–4).

### Tests for User Story 1 ⚠️ (write first, MUST fail)

- [X] T005 [P] [US1] Write `web/dashboard/tests/features/audit/filters.test.ts`: assert `parseFilters(serializeFilters(f)) === f` for all 11 fields + each `range` preset and `custom`; the default-view URL is `/audit` with no query string; an unknown query param and a per-field malformed value are dropped without crashing (remaining valid fields still apply); a pre-formed cross-tab deep-link URL (e.g. `/audit?target_type=session&target_id=<id>`, arriving directly — not built via `serializeFilters`) is parsed by `parseFilters` alone and pre-applies that filter on load, including the `correlation_id`-only deep-link form (`contracts/url-contract.md` §4 G3); a `custom` range of exactly 7 days (`end-start === 7d`) is accepted by `validateRange` and queried (spec Edge Cases "Range boundary"), while a `custom` range where `end-start > 7d` is rejected by `validateRange` with a message and is not queried (AC US1#2,3,6,8; FR-001–004; SC-001/002; `contracts/url-contract.md` §4 G1/G2/G3/G4/G5/G6).
- [X] T006 [P] [US1] Write `web/dashboard/tests/features/audit/auditEvents.test.tsx`: stub `global.fetch` for `GET /api/audit/events`; assert the table renders the FR-007 columns (absolute timestamp + relative-time tooltip, actor type+name, action, target, result-status badge, truncated correlation id + copy affordance); setting multiple filters produces a request with only the non-empty canonical params (AND semantics); backward paging sends the prior page's `next_cursor` as `cursor` and accumulates without duplicating/skipping events, stopping when `next_cursor === ""`; `elapsed_ms` + loaded-event count render per response; `{items:[]}` renders an explicit empty state (not an error); any non-2xx renders a retry-able error state whose retry calls `mutate()` (AC US1#1,2,4,5,7; FR-005–007/013; SC-003/008; `contracts/audit-api-consumption.md` §4).

### Implementation for User Story 1

- [X] T007 [P] [US1] Implement `buildEventsKey(filters, cursor?)` in `web/dashboard/src/features/audit/api.ts`: resolves `filters` via `validateRange`, then builds the `/api/audit/events` query string with `start`,`end`, the non-empty field filters (canonical names), fixed `page_size=50`, and `cursor` when provided (`contracts/audit-api-consumption.md` §1). Depends on T003, T004 (same as T010 — both depend only on already-complete Foundational tasks).
- [X] T008 [P] [US1] Create `web/dashboard/src/features/audit/components/states.tsx` — shared presenter components with explicit prop signatures: `Loading(props?: { label?: string })`, `Empty(props?: { message?: string })`, `Error(props: { message: string; onRetry(): void })` (FR-013).
- [X] T009 [US1] Implement `useAuditEvents(filters)` in `web/dashboard/src/features/audit/hooks/useAuditEvents.ts`: `useSWRInfinite` over the shared validated `fetcher(url, AuditEventsResponseSchema)` and `buildEventsKey`, accumulating pages and halting `getKey` when the latest page's `next_cursor === ""`; exposes `{ items, loadedCount, elapsedMs, hasMore, isLoading, error, loadMore, mutate }` (research R2). Depends on T003, T007.
- [X] T010 [P] [US1] Create `web/dashboard/src/features/audit/components/AuditFilters.tsx` — `AuditFilters(props: { filters: AuditFilter; onChange(next: AuditFilter): void })`; the 11 structured filter controls (Mantine `TextInput`/`Select` for the 10 exact-match fields, `@mantine/dates` range control for `range`/custom `start`/`end`) wired to the scaffold `useFilterState(AuditFilterSchema, defaults)`; contains **no** free-text/full-text input (FR-001/002). Depends on T003, T004.
- [X] T011 [P] [US1] Create `web/dashboard/src/features/audit/components/AuditTable.tsx` — `AuditTable(props: { items: AuditEvent[]; isLoading: boolean; error?: Error; hasMore: boolean; onLoadMore(): void; onSelectRow(event: AuditEvent): void; onGroupByCorrelation?(correlationId: string): void; livePrependedItems?: AuditEvent[] })` (`onGroupByCorrelation` is unused until T018 wires the drawer and `livePrependedItems` until T024 wires live tail; both declared now so US2/US3 need no signature change); renders the FR-007 columns from `useAuditEvents().items`, using `states.tsx` for the loading/empty/error(retry) branches, and a "Load more" affordance while `hasMore` is true. Depends on T008, T009 (parallel with T012 — both depend only on the already-complete T009).
- [X] T012 [P] [US1] Create `web/dashboard/src/features/audit/components/AuditToolbar.tsx` (initial slice) — `AuditToolbar(props: { loadedCount: number; hasMore: boolean; elapsedMs: number })`; displays `loadedCount` (+ "more available" while `hasMore`) and `elapsedMs` from `useAuditEvents` (FR-006). Depends on T009 (parallel with T011 — both depend only on the already-complete T009).
- [X] T013 [US1] Create `web/dashboard/src/features/audit/AuditPage.tsx` — owns `AuditFilter` state via `useFilterState`, composes `AuditFilters` + `AuditToolbar` + `AuditTable`, and passes the resolved filters into `useAuditEvents`. Depends on T010, T011, T012.
- [X] T014 [US1] Replace the placeholder body of `web/dashboard/src/routes/AuditRoute.tsx` with a thin wrapper rendering `<AuditPage/>` — the only file edited outside `src/features/audit/`. Depends on T013.
- [X] T015 [US1] Run `filters.test.ts` (T005) and `auditEvents.test.tsx` (T006); confirm both pass against T007–T014.

**Checkpoint**: US1 fully functional and independently testable — this is the MVP.

---

## Phase 4: User Story 2 - Inspect an event and trace its correlation (Priority: P1)

**Goal**: Selecting a row opens a drawer with every event field + metadata as key/value pairs, "Copy JSON" copies the full event, and "Group by correlation ID" re-queries the log to surface the correlated set (including the two-event operator-action pair).

**Independent Test**: Open an event's drawer and confirm all fields + metadata render, "Copy JSON" places valid JSON on the clipboard with a confirmation, and "Group by correlation ID" sets `correlation_id` and surfaces the correlated events (`quickstart.md` step 5).

### Tests for User Story 2 ⚠️ (write first, MUST fail)

- [X] T016 [P] [US2] Write `web/dashboard/tests/features/audit/eventDrawer.test.tsx`: selecting a table row opens a drawer showing every `AuditEvent` field flattened (nested `actor`/`target`/`result`/`source` as dotted keys) plus each `metadata` entry as a key/value list; "Copy JSON" calls `useClipboard().copy(JSON.stringify(event, null, 2))` and shows a success notification, and shows a failure notification when the clipboard write rejects; "Group by correlation ID" sets the `correlation_id` filter and triggers a re-query that surfaces the two-event operator-action pair for a stubbed correlated response, and — for a correlation id with only one matching event — returns just that single event rather than erroring (spec Edge Cases "Correlation ID with a single event"); a failed "Group by correlation ID" re-query (non-2xx) surfaces the same shared retry-able `states.tsx` `Error` state used by the table (FR-013), and retrying re-issues the grouped query; the correlation-id copy affordance works from both the table cell and the drawer (AC US2#1-4; FR-007–009/013/014; SC-007/008; `contracts/audit-api-consumption.md` checklist).

### Implementation for User Story 2

- [X] T017 [US2] Create `web/dashboard/src/features/audit/components/AuditEventDrawer.tsx` — `AuditEventDrawer(props: { event: AuditEvent | null; onClose(): void; onGroupByCorrelation(correlationId: string): void })`; Mantine `Drawer` (right side, keyboard-dismissable, open when `event !== null`) flattening the selected `AuditEvent` (incl. nested objects as dotted keys) + `metadata` into a kv list; a "Copy JSON" action (`@mantine/hooks` `useClipboard` + `@mantine/notifications`); a "Group by correlation ID" action invoking `onGroupByCorrelation` with `event.correlationId` (FR-008/009). Depends on T003, T004, T009.
- [X] T018 [US2] Add row-selection state to `web/dashboard/src/features/audit/components/AuditTable.tsx` — a local `useState<AuditEvent | null>` set via the `onSelectRow` prop from T011's signature — plus the correlation-id copy affordance; renders `AuditEventDrawer` for the selected event, passing it as `event`, clearing selection via `onClose`, and forwarding `onGroupByCorrelation` up through an `AuditTable` callback prop so `AuditPage` (T019) can re-query. Depends on T011, T017.
- [X] T019 [US2] Wire `onGroupByCorrelation` in `web/dashboard/src/features/audit/AuditPage.tsx` to call `setFilters({ ...filters, correlation_id: id })` (single-action URL update + re-query). Depends on T013, T018.
- [X] T020 [US2] Run `eventDrawer.test.tsx` (T016); confirm it passes against T017–T019.

**Checkpoint**: US1 + US2 both work independently.

---

## Phase 5: User Story 3 - Live tail incoming events (Priority: P2)

**Goal**: Enabling live tail polls for newer events (~2s) with the active filters in effect, prepends them without clearing/reordering existing rows, and auto-disables after 10 minutes (re-enable restarts the window).

**Independent Test**: Enable live tail on a filtered view, stub a newer event on the next poll, and confirm it prepends without disturbing existing rows or filters; advance fake timers 10 minutes and confirm auto-off; re-enable and confirm the window restarts (`quickstart.md` step 6).

### Tests for User Story 3 ⚠️ (write first, MUST fail)

- [X] T021 [P] [US3] Write `web/dashboard/tests/features/audit/liveTail.test.tsx` using Vitest fake timers: enabling live tail issues a `GET /api/audit/events?...&after_id=<marker>` poll on a ~2000ms interval carrying the current `AuditFilter`; newly returned (oldest-first) events are prepended without clearing or reordering existing rows; an id already shown is not re-prepended (dedupe backstop); a poll that returns `{items: [], next_cursor: <same marker>}` leaves the shown rows and their order completely unchanged — no re-render/re-order/flicker (spec Edge Cases "Live tail with no new events"); a poll that fails (non-2xx or network error) surfaces the shared retry-able `states.tsx` `Error` state without clearing already-shown rows or stopping the interval, and the next successful poll clears the error and resumes prepending (FR-013); after 600000ms (10 min) the tail auto-disables; calling enable again restarts both the interval and the 10-minute window; opening the drawer / Copy JSON (T017) does not reset either timer (AC US3#1-4; FR-010/013; SC-004/008; `data-model.md` §6).

### Implementation for User Story 3

- [X] T022 [P] [US3] Add a live-tail query builder to `web/dashboard/src/features/audit/api.ts` — `buildLiveTailUrl(filters, afterId)`: same resolved `start`/`end` + field filters as `buildEventsKey`, plus `after_id` instead of `cursor`/`page_size` semantics for the forward poll (`contracts/audit-api-consumption.md` §1). Depends on T007 (already complete by US3 — like T007/T010/T027, no incomplete-task dependency).
- [X] T023 [US3] Implement `useLiveTail(filters, seedCursor)` in `web/dashboard/src/features/audit/hooks/useLiveTail.ts`: state `{enabled, marker, seenIds: Set<string>, startedAt}`; `setInterval` (~2000ms) fetches via `buildLiveTailUrl` + the shared validated `fetcher`, prepends only ids not in `seenIds`, advances `marker` to the response's `next_cursor`; `setTimeout` (600000ms) auto-disables; `enable()` seeds `marker` from `seedCursor`, resets `startedAt`, and (re)starts both timers; `disable()` clears both timers (research R6). Depends on T003, T022.
- [X] T024 [US3] Add the live-tail toggle to `web/dashboard/src/features/audit/components/AuditToolbar.tsx`; wire its prepended events into `AuditTable`'s shown-event list — `AuditTable` (T011) accepts an additional optional `livePrependedItems?: AuditEvent[]` prop, merged ahead of `useAuditEvents().items` for display, so the live-tail hook's state never touches `useAuditEvents`' own pagination state (FR-010). Depends on T011, T012, T023.
- [X] T025 [US3] Run `liveTail.test.tsx` (T021); confirm it passes against T022–T024.

**Checkpoint**: US1 + US2 + US3 independently functional.

---

## Phase 6: User Story 4 - Export the current view (Priority: P2)

**Goal**: Exporting the current view as CSV or JSONL streams a download honoring the active filters, named `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>`; a range beyond 7 days blocks the export client-side with no download.

**Independent Test**: Apply filters, trigger a CSV export and a JSONL export, and confirm each triggers an anchor-download navigation to the correct URL/filename; set a >7-day range and confirm the export is blocked with an error and no navigation occurs (`quickstart.md` step 7).

### Tests for User Story 4 ⚠️ (write first, MUST fail)

- [X] T026 [P] [US4] Write `web/dashboard/tests/features/audit/export.test.ts`: `triggerExport(filters, 'csv')` and `triggerExport(filters, 'jsonl')` build `GET /api/audit/events/export?format=<fmt>&<resolved start/end + non-empty field filters>` (no `cursor`/`after_id`/`page_size`) and trigger a transient `<a href download="audit-<YYYYMMDD-HHMMSS>-csv.csv">` / `-jsonl.jsonl` navigation (never `fetch`→`Blob`); a range where `end-start > 7d` blocks with a notification, and no anchor/navigation is created (AC US4#1-4; FR-011; SC-005; `contracts/audit-api-consumption.md` §2/§4).

### Implementation for User Story 4

- [X] T027 [P] [US4] Implement `buildExportUrl(filters, format)` in `web/dashboard/src/features/audit/api.ts`: `format ∈ 'csv'|'jsonl'`; same resolved `start`/`end` + non-empty field filters as `buildEventsKey`, omitting `cursor`/`after_id`/`page_size`. Depends on T004, T007 (already complete by US4 — like T007/T010/T022, no incomplete-task dependency).
- [X] T028 [US4] Implement `triggerExport(filters, format)` in `web/dashboard/src/features/audit/export.ts`: calls `validateRange` first — on `{error}` shows a Mantine error notification and returns with **no** download; otherwise builds the Day.js filename `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` and triggers a transient `<a href={buildExportUrl(...)} download="...">` click/navigation (FR-011; research R7). Depends on T004, T027.
- [X] T029 [US4] Add a CSV/JSONL export menu to `web/dashboard/src/features/audit/components/AuditToolbar.tsx` calling `triggerExport` with `AuditPage`'s current filters. Depends on T012, T028.
- [X] T030 [US4] Run `export.test.ts` (T026); confirm it passes against T027–T029.

**Checkpoint**: US1–US4 independently functional.

---

## Phase 7: User Story 5 - Save and reuse filter views (Priority: P3)

**Goal**: Operators save the active filter combination under a name, then apply/rename/delete it; saved views persist per-operator in `localStorage` only, never on the server.

**Independent Test**: Save the current filters under a name, reload, apply the saved view (filters + URL restored), rename it, delete it — persisting for the same operator across reloads and not appearing for a different operator identity (`quickstart.md` step 8).

### Tests for User Story 5 ⚠️ (write first, MUST fail)

- [X] T031 [P] [US5] Write `web/dashboard/tests/features/audit/savedViews.test.tsx`: `useSavedViews(operatorScope)` save→apply→rename→delete round-trips through the `preferences` helper under `ak-audit-saved-views:<operatorScope>`; saving under an existing name is rejected with a clear message (no silent overwrite/duplicate); a different `operatorScope` (simulating a different `/api/me` identity) does not see another scope's views; a `localStorage` that throws degrades gracefully (no crash, view list empty) (AC US5#1-5; FR-012; SC-006; `data-model.md` §5/§7).

### Implementation for User Story 5

- [X] T032 [P] [US5] Add `Operator` (`{name, email}`, `GET /api/me` response) and `SavedView` (`{id, name, filters: AuditFilter}`) Zod schemas to `web/dashboard/src/features/audit/schemas.ts` per `data-model.md` §5/§7.
- [X] T033 [US5] Implement `useOperator()` in `web/dashboard/src/features/audit/hooks/useOperator.ts` — `useValidatedSWR('/api/me', OperatorSchema)`; derives `operatorScope = email || name || 'anonymous'` (used only for local-storage namespacing, never for authz). Depends on T032.
- [X] T034 [US5] Implement `useSavedViews(operatorScope)` in `web/dashboard/src/features/audit/hooks/useSavedViews.ts` — CRUD (`save(name, filters)`, `apply(id)`, `rename(id, name)`, `delete(id)`) backed by `getPreference`/`setPreference`/`removePreference` (`ak-audit-saved-views:<operatorScope>`, JSON array of `SavedView`); `save` rejects with a message when `name` already exists in the current scope's list. Depends on T004, T032, T033.
- [X] T035 [US5] Create `web/dashboard/src/features/audit/components/SavedViewsBar.tsx` — save/apply/rename/delete UI driven by `useSavedViews`, calling an `onApply(filters)` callback on apply. Depends on T034.
- [X] T036 [US5] Wire `SavedViewsBar` into `web/dashboard/src/features/audit/AuditPage.tsx`: `useOperator()` supplies `operatorScope`; `onApply` calls the page's `setFilters` (single-action URL update). Depends on T013, T033, T035.
- [X] T037 [US5] Run `savedViews.test.tsx` (T031); confirm it passes against T032–T036.

**Checkpoint**: All five user stories independently functional.

---

## Phase 8: Polish & Cross-Cutting Concerns

- [X] T038 [P] Write `web/dashboard/tests/features/audit/readOnly.test.ts`: a regression guard for FR-015 ("the tab MUST be read-only... MUST NOT create, modify, or delete audit events"). Renders the fully composed `AuditPage` (T014) with a `global.fetch` spy and drives the browse (T007), drawer/group-by-correlation (T017–T019), live-tail (T022–T024), and export (T027–T029) flows end to end; asserts every captured `fetch` call across the whole scenario uses method `GET` (or omits `method`, which defaults to `GET`) and that no `POST`/`PUT`/`PATCH`/`DELETE` request is ever issued; also asserts the export flow only ever triggers an `<a download>` navigation (inherently `GET`), never a `fetch`. Depends on T014, T019, T024, T029 (exercises the fully composed page across all four flows).
- [X] T039 [P] Update the "Project layout" section of `web/dashboard/README.md` to note that `src/routes/AuditRoute.tsx` now renders the Audit tab (`src/features/audit/`) rather than being a placeholder.
- [X] T040 [P] Run `npm run test:coverage` from `web/dashboard/` and confirm v8 coverage is emitted for `src/features/audit/**` alongside the existing scaffold suites.
- [X] T041 Run the full Validation Gate (below) and confirm all items pass.
- [X] T042 Execute the `quickstart.md` manual walkthrough (steps 1–8) — against a live BFF if available, otherwise cross-check each step against the passing Vitest suites — and confirm the Success-Criteria Validation Matrix (SC-001…SC-008) holds.

---

## Validation Gate (Feature Completion)

Frontend equivalents of the constitution's Go `make` gates (run from `web/dashboard/`) — mirrors plan.md / quickstart.md:

1. **Build/lint/test** (quickstart.md Gate): `npm run lint && npm run test && npm run build` exit 0 with the Audit tab present.
2. **US1 — filtered browse** (FR-001–007/013; SC-001–003/008): `filters.test.ts` + `auditEvents.test.tsx` pass.
3. **US2 — inspect/correlate** (FR-008/009/014; SC-007): `eventDrawer.test.tsx` passes.
4. **US3 — live tail** (FR-010; SC-004): `liveTail.test.tsx` passes (fake timers; prepend/dedupe/auto-off/re-enable).
5. **US4 — export** (FR-011; SC-005): `export.test.ts` passes (filename pattern, 7-day block, anchor-download trigger).
6. **US5 — saved views** (FR-012; SC-006): `savedViews.test.tsx` passes (CRUD, operator scoping, storage-unavailable degradation).
7. **No new dependencies**: `web/dashboard/package.json`/`package-lock.json` are unchanged by this feature (plan.md).
8. **Single external route edit**: `git diff` outside `web/dashboard/src/features/audit/` and `web/dashboard/tests/features/audit/` touches only `web/dashboard/src/routes/AuditRoute.tsx`.
9. **Read-only guarantee** (FR-015): `readOnly.test.ts` passes — no non-`GET` request is issued anywhere across the browse/drawer/live-tail/export flows.

---

## Dependencies & Execution Order

### Phase dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup. T004 depends on T003 (imports `AuditFilter`). **Blocks all user stories.**
- **US1 (Phase 3)**: depends on Foundational. MVP.
- **US2 (Phase 4)**: depends on Foundational + US1 (`AuditTable`/`AuditPage`/`useAuditEvents` from T009/T011/T013 — the drawer is opened from a table row and re-queries via the page's filter state). Not independent of US1's code, but independently *testable* per its own spec (drawer/copy/group-by behavior isolated in `eventDrawer.test.tsx`).
- **US3 (Phase 5)**: depends on Foundational + US1 (`useAuditEvents`'s cursor/`AuditToolbar` from T009/T012). Independent of US2.
- **US4 (Phase 6)**: depends on Foundational + US1's `AuditToolbar` (T012) as the export entry point. Independent of US2/US3.
- **US5 (Phase 7)**: depends on Foundational + US1's `AuditPage` (T013, for `setFilters`). Independent of US2/US3/US4.
- **Polish (Phase 8)**: after the desired user stories.

> **Note on "independent" per story**: every story is *independently testable* against its own spec (each has a dedicated Vitest file exercising only that story's behavior with stubbed responses), matching the Independent Test in each phase header. Stories US2–US5 do, however, share the single `AuditPage`/`AuditTable`/`AuditToolbar` composition root established in US1 (there is one tab, not five parallel UIs) — this mirrors the 020 scaffold's own US1 "shell" precedent and is called out here explicitly since the tasks-template's default assumption (fully code-independent stories) does not hold for a single-page composed UI.

### Within each story

- Tests (T005/T006, T016, T021, T026, T031) are written and FAIL before their implementation.
- Foundational schemas → API/query builders → hooks → components → page wiring → make tests pass.

### Parallel opportunities

- Setup: T001 ‖ T002.
- Foundational: T003 alone (T004 depends on it).
- US1: T005 ‖ T006 (tests); then T007 ‖ T008 ‖ T010 (different files, all depend only on the already-complete Foundational phase); T011 ‖ T012 (both depend only on the already-complete T009).
- US2: T016 (test) alone; implementation T017→T018→T019 is sequential (each depends on the previous file).
- US3: T021 (test) alone; T022 [P] (depends only on the already-complete T007) before T023; T024 after T023.
- US4: T026 (test) alone; T027 [P] (depends only on the already-complete T004/T007) before T028; T029 after T028.
- US5: T031 (test) ‖ T032 (schema, independent of the test file); then T033 after T032; T034 after T032/T033; T035 after T034; T036 after T035.
- Polish: T038 ‖ T039 ‖ T040.

---

## Parallel Example: User Story 1

```bash
# Tests first (different files):
Task: "T005 [US1] filters round-trip + 7-day-cap test in web/dashboard/tests/features/audit/filters.test.ts"
Task: "T006 [US1] table/paging/count/empty/error test in web/dashboard/tests/features/audit/auditEvents.test.tsx"

# Then, once T009 (useAuditEvents) is done, these two components in parallel:
Task: "T011 [US1] results table in web/dashboard/src/features/audit/components/AuditTable.tsx"
Task: "T012 [US1] toolbar count/elapsed slice in web/dashboard/src/features/audit/components/AuditToolbar.tsx"
```

---

## Implementation Strategy

### MVP first (US1 only)

1. Phase 1 Setup → Phase 2 Foundational → Phase 3 US1.
2. **STOP and validate**: `filters.test.ts` + `auditEvents.test.tsx` green; manual `quickstart.md` steps 2–4.
3. This is a demoable, shippable filtered log viewer — the MVP.

### Incremental delivery

1. Setup + Foundational → domain schemas + 7-day-cap validator ready.
2. US1 → filtered, paginated log viewer with URL round-trip (MVP).
3. US2 → event drawer + Copy JSON + group-by-correlation-id.
4. US3 → live tail (~2s poll, prepend, 10-min auto-off).
5. US4 → CSV/JSONL streaming export with the 7-day export block.
6. US5 → operator-scoped saved views (save/apply/rename/delete).
7. Polish → read-only regression guard, README note, coverage, validation gate, quickstart sign-off.

Each story adds value without breaking previous ones; all five compose into the single `/audit` route.

---

## Notes

- `[P]` = different files, no incomplete-task dependency.
- `[Story]` maps each task to its user story for traceability.
- Verify each story's tests FAIL before implementing (constitution Principle I).
- No new npm dependencies are introduced anywhere in this feature (plan.md — zero new deps; all libraries are already installed by `020-frontend-scaffold`).
- The Sessions tab (#35) is expected to target this tab's URL contract (`contracts/url-contract.md`) with `target_type`/`target_id` params — no code coupling, so no task here depends on that sibling feature.
- Commit after each task or logical group on branch `028-audit-tab`.
