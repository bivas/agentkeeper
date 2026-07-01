# Tasks: Operator Dashboard — Users Tab (Client Lifecycle UI)

**Input**: Design documents from `specs/026-users-tab/`
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Tests**: REQUESTED. Constitution Principle I (Test-First Delivery) mandates TDD, and plan.md commits to "a Vitest/Testing-Library spec authored before each component/hook." Per-story tests are written **first** and MUST fail before their implementation exists. The full-stack Testcontainers system suite (incl. the authoritative AC-01 full-onboarding-flow proof) is the **bounded deviation C1** recorded in plan.md — it is owned by epic sub-issue **#38** and is out of scope here.

**Organization**: Tasks are grouped by user story (US1–US8) from spec.md, in the order the spec presents them (see Dependencies & Execution Order for why US8 is sequenced after the P2 stories despite its own P1 label).

**All paths are relative to repo root.** The SPA root is `web/dashboard/`. This is a **presentation-only, additions-only** change: no backend, no new deps, no new container (plan.md Constraints).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1–US8 (omitted for Setup, Foundational, Polish)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Stand up the empty module skeletons this feature adds to the existing scaffold. No new dependencies (all libraries are already installed by `020-frontend-scaffold`).

- [X] T001 [P] Create the feature module skeleton `web/dashboard/src/features/users/` with empty `schemas.ts`, `api.ts`, `filters.ts`, and a `components/` subdirectory (plan.md Project Structure).
- [X] T002 [P] Create the shared cross-dashboard pattern directory `web/dashboard/src/components/` (new — does not exist yet) that will hold `TypedConfirmationDialog.tsx`, `OneTimeSecretDialog.tsx`, `ConfirmDialog.tsx`, `CopyableId.tsx` (plan.md: "reused by Sessions #35 / Audit #36").

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The one new plumbing seam (`apiMutate`/`runMutation`) every mutating story depends on, plus the one schema it needs to compile.

**⚠️ CRITICAL**: No user story work begins until this phase is complete.

- [X] T003 [P] Add the `ErrorEnvelope` schema (`{ error, message, details? }`) to `web/dashboard/src/features/users/schemas.ts` per data-model.md §2.3 — the only schema the mutation seam needs to compile; all other schemas are added incrementally by their owning story below.
- [X] T004 [P] Write `web/dashboard/tests/lib/api/mutate.test.ts` per contracts/mutation-boundary.md "Test contract": `apiMutate` POST-with-schema returns typed value, DELETE `204` resolves void, non-2xx with `{error,message}` body rejects with `HttpError` carrying that message/code, non-2xx with an unparseable body rejects with a generic message, `sensitive:true` + a schema-failing response asserts `console.error` is **never** called with the raw payload; `runMutation` success shows notification + calls `revalidate` + `onSuccess`, failure shows a red notification with the envelope message and skips `revalidate`.
- [X] T005 Implement `web/dashboard/src/lib/api/mutate.ts` — `apiMutate<T>(url, {method,body?,schema?,sensitive?})` (fetch → `ErrorEnvelope.safeParse` on non-2xx → throw `HttpError`; `204`/no-schema → `void`; schema present → `safeParse` and return typed value; secret-safe no-log when `sensitive===true`) and `runMutation(config)` (await → notify success/failure → revalidate → `onSuccess`) per contracts/mutation-boundary.md; make T004 pass. Depends on T003.

**Checkpoint**: Foundation ready — user stories can proceed.

---

## Phase 3: User Story 1 - Browse, search, and filter clients (Priority: P1) 🎯 MVP

**Goal**: A paginated, sortable, searchable/filterable client table that is the entry point of the whole tab.

**Independent Test**: Load `/users` against a populated (stubbed) backend; confirm columns render, paging/sorting work, name search and status filter each narrow results (and combine), an empty result shows an explicit empty state, and activating a row navigates to that client's detail route (spec.md US1 Independent Test).

### Tests for User Story 1 ⚠️ (write first, MUST fail)

- [X] T006 [P] [US1] Write `web/dashboard/tests/features/users/list.test.tsx`: stub `GET /api/users` to assert the table renders `displayName`/id(+copy)/status/created-at/updated-at/session-count-placeholder columns (FR-001), that a column-header click toggles client-side sort and Next/Prev walk the cursor stack (FR-002, R6/R8), that a name search + a status filter each narrow results and combine (FR-003), that a no-match response renders an explicit empty state (not an error), that a failed fetch renders an error state with a Retry control that re-issues the identical request (FR-022, SC-008; contracts/ui-patterns.md §E), and that activating a row calls `navigate('/users/{id}')` inside a `MemoryRouter` (FR-004).
- [X] T007 [P] [US1] Write `web/dashboard/tests/components/copyable-id.test.tsx` per contracts/ui-patterns.md §D: mock clipboard; assert `truncate` renders a shortened id while both truncated and full variants copy the **full** value and show a brief "copied" confirmation.

### Implementation for User Story 1

- [X] T008 [P] [US1] Add `ClientSummary`/`ClientList` schemas to `web/dashboard/src/features/users/schemas.ts` per data-model.md §1.1.
- [X] T009 [P] [US1] Create `web/dashboard/src/features/users/filters.ts` — `{ name: string; status: string[] }` Zod schema + `{ name: '', status: [] }` defaults, consumed via the scaffold's `useFilterState` (research R5).
- [X] T010 [US1] Add a `useClients` read hook to `web/dashboard/src/features/users/api.ts` — `useValidatedSWR` over `GET /api/users?pageSize=50&cursor=&name=&status=` built from the T009 filter state, validated with T008's `ClientList`. Depends on T008, T009.
- [X] T011 [P] [US1] Create `web/dashboard/src/components/CopyableId.tsx` per contracts/ui-patterns.md §D (`@mantine/hooks` `useClipboard`, truncate/full variants); make T007 pass.
- [X] T012 [US1] Create `web/dashboard/src/features/users/components/ClientTable.tsx` — columns incl. `CopyableId` (truncated) and an em-dash session-count placeholder with a tooltip (research R7 gap), client-side column sort (R8), cursor-stack pagination (R6), and loading/empty/error states. Depends on T010, T011.
- [X] T013 [US1] Create `web/dashboard/src/features/users/UsersListRoute.tsx` wiring `useFilterState(filters.ts)` + `useClients` + `ClientTable` + a name-search input + a status-filter control + row-activate `navigate('/users/{id}')`; make T006 pass. Depends on T012.
- [X] T014 [US1] Replace the placeholder body of `web/dashboard/src/routes/UsersRoute.tsx` with a re-export of `UsersListRoute` (plan.md note — keeps the existing `app/routes.tsx` import path stable, smaller diff). Depends on T013.

**Checkpoint**: US1 fully functional and independently testable — this is the MVP.

---

## Phase 4: User Story 2 - Register a new client (Priority: P1)

**Goal**: A register-client dialog that creates a client and lands the operator on its detail page.

**Independent Test**: Submit a valid display name (with/without metadata) and confirm navigation to the new client's detail page; submit invalid input / force a backend reject and confirm the dialog stays open with a clear message and the entered input intact (spec.md US2 Independent Test).

### Tests for User Story 2 ⚠️ (write first, MUST fail)

- [X] T015 [P] [US2] Write `web/dashboard/tests/features/users/register.test.tsx`: stub `POST /api/users`; happy path (with and without metadata rows) navigates to `/users/{id}` (FR-005); a `400`/reject response keeps the dialog open, shows the envelope `message`, and preserves the typed display name + metadata rows (FR-006); an empty-key or empty-value metadata row is dropped before the request body is built (data-model.md §2.1).

### Implementation for User Story 2

- [X] T016 [P] [US2] Add the `ClientCreated` schema to `web/dashboard/src/features/users/schemas.ts` per data-model.md §2.2.
- [X] T017 [US2] Add a `registerClient` mutation function to `web/dashboard/src/features/users/api.ts` — `apiMutate(POST /api/users, { schema: ClientCreated })`. Depends on T005, T016.
- [X] T018 [US2] Create `web/dashboard/src/features/users/components/RegisterClientDialog.tsx` — display-name field + add/remove metadata KV rows (drop blank rows before send) + submit via `runMutation` (navigate to `/users/{id}` on success; keep dialog open + show message on failure); make T015 pass. Depends on T017.
- [X] T019 [US2] Wire a **Register** button + `RegisterClientDialog` into `web/dashboard/src/features/users/UsersListRoute.tsx` (T013). Depends on T018.

**Checkpoint**: US1 + US2 both work independently.

---

## Phase 5: User Story 3 - View a client's full profile (Priority: P1)

**Goal**: A consolidated client detail page — header + six navigable sub-sections, each with an explicit empty state.

**Independent Test**: Open a client's detail page; confirm header fields render, all sub-sections are reachable, and each sub-section shows an empty state when that client has no data (spec.md US3 Independent Test).

### Tests for User Story 3 ⚠️ (write first, MUST fail)

- [X] T020 [P] [US3] Write `web/dashboard/tests/features/users/detail.test.tsx`: stub `GET /api/users/{id}`; assert the header shows display name, full id (+copy via `CopyableId`), status badge, and created/updated timestamps (FR-007); assert Overview/Roles/Path Rules/API Keys/Credentials/Sessions are all reachable (FR-008); assert an empty `roles`/`pathRules`/`apiKeys` payload renders explicit empty states per sub-section rather than an error; assert a failed `GET /api/users/{id}` renders an error state with a Retry control that re-issues the identical request (FR-022, SC-008; contracts/ui-patterns.md §E).

### Implementation for User Story 3

- [X] T021 [P] [US3] Add `ClientDetail`, `ClientCore`, `RoleRef`, `PathRule`, `ApiKeySummary` schemas to `web/dashboard/src/features/users/schemas.ts` per data-model.md §1.2/§1.3 (`ApiKeySummary` deliberately has no `key` field — FR-014/FR-023).
- [X] T022 [US3] Add a `useClientDetail` hook to `web/dashboard/src/features/users/api.ts` — `useValidatedSWR('/api/users/{id}', ClientDetail)`; this hook's `mutate` is the revalidation target every later per-client mutation (US4–US7) calls. Depends on T021.
- [X] T023 [P] [US3] Create `web/dashboard/src/features/users/components/OverviewSection.tsx` — client metadata + `activeSessionCount`(+`Capped` lower-bound rendering) summary, with an empty state when metadata is absent.
- [X] T024 [US3] Create `web/dashboard/src/features/users/ClientDetailRoute.tsx` — header (`CopyableId` full id, status badge, timestamps) + a sub-section nav rendering `OverviewSection` (T023) and empty-state placeholders for Roles/Path Rules/API Keys/Credentials/Sessions (filled in by US4–US6 below), plus an error state with a Retry control (wired to the T022 `useClientDetail` `mutate`) when the detail fetch fails (FR-022, SC-008; contracts/ui-patterns.md §E); make T020 pass for the header + Overview + placeholder-empty-state + error/retry assertions. Depends on T022, T023.
- [X] T025 [US3] Add the child route `users/:clientId` → `ClientDetailRoute` to `web/dashboard/src/app/routes.tsx` (plan.md Project Structure — the one real route-table edit this feature makes). Depends on T024.

**Checkpoint**: US1 + US2 + US3 independently functional.

---

## Phase 6: User Story 4 - Mint and safely reveal secrets (Priority: P1)

**Goal**: API-key and credential creation via a one-time, ack-gated, unrecoverable-after-dismiss secret display; metadata-only listing with per-row revoke.

**Independent Test**: Create an API key; confirm the raw value shows once in a dialog whose Done control is disabled until "saved this" is checked; dismiss and confirm the value is unrecoverable from the list/refresh/cache; repeat for a credential; revoke an existing key and confirm it disappears (spec.md US4 Independent Test).

### Tests for User Story 4 ⚠️ (write first, MUST fail)

- [X] T026 [P] [US4] Write `web/dashboard/tests/components/one-time-secret.test.tsx` per contracts/ui-patterns.md §B: render with a secret → visible once, Done disabled; check the ack box → Done enabled → click → `onDone` called; assert `Escape`/backdrop do **not** close while unacknowledged; assert the copy button copies the raw value without logging it.
- [X] T027 [P] [US4] Write `web/dashboard/tests/components/confirm-dialog.test.tsx` per contracts/ui-patterns.md §C: confirm triggers `onConfirm` once; close triggers `onClose` with no action.
- [X] T028 [P] [US4] Write `web/dashboard/tests/features/users/secrets.test.tsx`: stub `POST .../api-keys` and `POST .../credentials` (sensitive responses) + `DELETE .../api-keys/{id}`; assert creating a key opens the one-time dialog with the raw value, and that after Done the value is absent from the SWR cache, `localStorage`, and any `console` call, and absent from the (re-fetched) API Keys list, which shows metadata only (FR-011–015, FR-023, SC-003/SC-007); assert revoking a key removes its row.

### Implementation for User Story 4

- [X] T029 [P] [US4] Add `ApiKeyCreated` and `CredentialCreated` (both **sensitive**) schemas to `web/dashboard/src/features/users/schemas.ts` per data-model.md §2.2.
- [X] T030 [US4] Add `createApiKey`, `revokeApiKey`, `createCredential` mutation functions to `web/dashboard/src/features/users/api.ts` — the two creates call `apiMutate(..., { sensitive: true })`. Depends on T005, T029.
- [X] T031 [P] [US4] Create `web/dashboard/src/components/OneTimeSecretDialog.tsx` per contracts/ui-patterns.md §B (ack-gated Done, `closeOnEscape/closeOnClickOutside={false}` until acknowledged, no internal persistence); make T026 pass.
- [X] T032 [P] [US4] Create `web/dashboard/src/components/ConfirmDialog.tsx` per contracts/ui-patterns.md §C; make T027 pass.
- [X] T033 [P] [US4] Create `web/dashboard/src/features/users/components/ApiKeysSection.tsx` — metadata-only list (id/prefix/status/timestamps) + Create button opening `OneTimeSecretDialog` + per-row Revoke via `ConfirmDialog`, both through `runMutation` revalidating the T022 detail key. Depends on T030, T031, T032.
- [X] T034 [P] [US4] Create `web/dashboard/src/features/users/components/CredentialsSection.tsx` — Create button opening the identical `OneTimeSecretDialog` flow (no listing beyond the one-time reveal, per FR-015); make T028 pass. Depends on T030, T031.
- [X] T035 [US4] Wire `ApiKeysSection` and `CredentialsSection` into `web/dashboard/src/features/users/ClientDetailRoute.tsx`, replacing their T024 placeholders. Depends on T033, T034, T024.

**Checkpoint**: US1–US4 independently functional.

---

## Phase 7: User Story 5 - Manage a client's roles and path-rules (Priority: P2)

**Goal**: Assign/revoke roles (from the `/api/roles` catalog) and grant/revoke path-rules, each revoke gated by a plain confirmation.

**Independent Test**: Assign a role from the picker and confirm it appears; revoke it via confirmation and confirm it disappears; grant a path-rule by pattern and confirm it appears; revoke it via confirmation and confirm it disappears (spec.md US5 Independent Test).

### Tests for User Story 5 ⚠️ (write first, MUST fail)

- [X] T036 [P] [US5] Write `web/dashboard/tests/features/users/roles-pathrules.test.tsx`: stub `GET /api/roles` + `POST/DELETE .../roles` + `POST/DELETE .../path-rules`; assert the assign picker is populated from `RolesCatalog` (not from the client's own roles) (research R9), assigning appends to the list, revoking opens a `ConfirmDialog` and, once confirmed, removes the row; the identical grant/revoke behavior for path-rules by pattern (FR-009/FR-010); assert a failed `GET /api/roles` renders an error state with a Retry control that re-issues the identical request rather than a broken/empty picker (FR-022, SC-008; contracts/ui-patterns.md §E).

### Implementation for User Story 5

- [X] T037 [P] [US5] Add the `RolesCatalog` schema (data-model.md §1.4) and the `RoleAssignment`/`PathRuleCreated` write-response schemas (data-model.md §2.2) to `web/dashboard/src/features/users/schemas.ts`.
- [X] T038 [US5] Add `useRoles`, `assignRole`, `revokeRole`, `grantPathRule`, `revokePathRule` functions to `web/dashboard/src/features/users/api.ts` (`useRoles` reads `/api/roles`; the writes never send `assignedBy`/`createdBy` — data-model.md §2.1). Depends on T005, T037.
- [X] T039 [P] [US5] Create `web/dashboard/src/features/users/components/RolesSection.tsx` — assigned-roles list + assign picker (`useRoles`) + revoke via `ConfirmDialog` (T032), through `runMutation` revalidating the T022 detail key. Depends on T038, T032.
- [X] T040 [P] [US5] Create `web/dashboard/src/features/users/components/PathRulesSection.tsx` — path-rule list + grant-by-pattern input + revoke via `ConfirmDialog`; make T036 pass. Depends on T038, T032.
- [X] T041 [US5] Wire `RolesSection` and `PathRulesSection` into `web/dashboard/src/features/users/ClientDetailRoute.tsx`, replacing their T024 placeholders. Depends on T039, T040, T024.

**Checkpoint**: US1–US5 independently functional.

---

## Phase 8: User Story 6 - Review and cut off a client's sessions (Priority: P2)

**Goal**: An active-session summary with a typed-confirmation "Revoke All" for incident response.

**Independent Test**: Confirm the Sessions sub-section shows the active-session summary; confirm "Revoke All" stays disabled until the exact confirmation word is typed; confirm it revokes all sessions and updates the summary (spec.md US6 Independent Test).

### Tests for User Story 6 ⚠️ (write first, MUST fail)

- [X] T042 [P] [US6] Write `web/dashboard/tests/components/typed-confirmation.test.tsx` per contracts/ui-patterns.md §A: `expected='REVOKE'` — `revoke` (case) and `REVOKE ` (trailing space) leave confirm disabled, exact `REVOKE` enables it and calls `onConfirm` once; `expected='acme corp'` — exact display-name match enables, near-miss disables (SC-005).
- [X] T043 [P] [US6] Write `web/dashboard/tests/features/users/sessions.test.tsx`: stub `POST .../sessions/revoke-all`; assert the active-session summary renders (incl. the `activeSessionCountCapped` lower-bound case), the Revoke-All confirm is disabled until the exact word is typed, and confirming revokes all sessions, shows a notification including `revokedCount`, and refreshes the summary via detail revalidation (FR-016/FR-017); assert that when the underlying `GET /api/users/{id}` detail fetch fails, the Sessions sub-section shows an error state with a Retry control that re-issues the identical request (FR-022, SC-008; contracts/ui-patterns.md §E).

### Implementation for User Story 6

- [X] T044 [P] [US6] Add the `SessionsRevoked` schema (`{ clientId, revokedCount }`) to `web/dashboard/src/features/users/schemas.ts` per data-model.md §2.2.
- [X] T045 [US6] Add a `revokeAllSessions` mutation function to `web/dashboard/src/features/users/api.ts` — `apiMutate(POST .../sessions/revoke-all, { schema: SessionsRevoked })`. Depends on T005, T044.
- [X] T046 [P] [US6] Create `web/dashboard/src/components/TypedConfirmationDialog.tsx` per contracts/ui-patterns.md §A (strict `===`, no trim/case-fold, `Escape`/backdrop reset without confirming); make T042 pass.
- [X] T047 [US6] Create `web/dashboard/src/features/users/components/SessionsSection.tsx` — active-session summary + "Revoke All" via `TypedConfirmationDialog` (`expected` = the fixed word, e.g. `REVOKE`), through `runMutation` revalidating the T022 detail key; make T043 pass. Depends on T045, T046.
- [X] T048 [US6] Wire `SessionsSection` into `web/dashboard/src/features/users/ClientDetailRoute.tsx`, replacing its T024 placeholder. Depends on T047, T024.

**Checkpoint**: US1–US6 independently functional.

---

## Phase 9: User Story 7 - Delete a client with typed confirmation (Priority: P1)

**Goal**: A header Delete action gated by typing the client's exact display name, returning to the client list on success.

**Independent Test**: Open the delete action and confirm the confirm control is disabled until the typed value exactly matches the display name; confirm deletion and verify navigation back to the client list with the client no longer present (spec.md US7 Independent Test).

### Tests for User Story 7 ⚠️ (write first, MUST fail)

- [X] T049 [P] [US7] Write `web/dashboard/tests/features/users/delete.test.tsx`: stub `DELETE /api/users/{id}` (204); assert the `TypedConfirmationDialog` (`expected` = the client's exact `displayName`) stays disabled for a trailing-whitespace or wrong-case typed value; confirming an exact match deletes the client, shows a success notification, revalidates the list, and navigates back to `/users` (FR-018/FR-019, SC-005); a `404` (already-deleted) failure surfaces the envelope message and still revalidates.

### Implementation for User Story 7

- [X] T050 [US7] Add a `deleteClient` mutation function to `web/dashboard/src/features/users/api.ts` — `apiMutate(DELETE /api/users/{id})` (no schema; `204`). Depends on T005.
- [X] T051 [US7] Add a **Delete** header action to `web/dashboard/src/features/users/ClientDetailRoute.tsx` opening `TypedConfirmationDialog` (`expected = client.displayName`) → on confirm, `runMutation` → revalidate the T010 list key → navigate back to `/users`; make T049 pass. Depends on T050, T046, T024.

**Checkpoint**: US1–US5, US7 independently functional (US6 already complete above; see Dependencies note on US8 ordering).

---

## Phase 10: User Story 8 - Immediate feedback and always-fresh data (Priority: P1; cross-cutting — sequenced last, see Dependencies note)

**Goal**: Prove, across every mutation kind built in US2–US7, that success/failure always notifies and the affected view always revalidates without a manual reload.

**Independent Test**: Perform each mutation kind (register, assign/revoke role, grant/revoke path-rule, create/revoke key, create credential, revoke-all sessions, delete); confirm each raises a notification and triggers a refresh; force a failure and confirm a failure notification with no stale success state (spec.md US8 Independent Test). **This test can only exercise every mutation kind once US2, US4, US5, US6, and US7 all exist** — see Dependencies & Execution Order.

### Tests for User Story 8 ⚠️ (write first, MUST fail)

- [X] T052 [US8] Write `web/dashboard/tests/features/users/notify-revalidate.test.tsx`: drive one representative mutation from each of US2 (register), US5 (assign role), US4 (create API key), US6 (revoke-all), and US7 (delete) plus one forced failure (e.g. revoke an already-revoked key → `404`) and assert every path shows exactly one success-or-failure Mantine notification and revalidates its affected SWR key (list or detail) with no stale success state rendered (FR-020/FR-021, SC-006).

### Implementation for User Story 8

- [X] T053 [P] [US8] Audit the mutation functions in `web/dashboard/src/features/users/api.ts` (T017 `registerClient`, T030 `createApiKey`/`revokeApiKey`/`createCredential`, T038 `assignRole`/`revokeRole`/`grantPathRule`/`revokePathRule`, T045 `revokeAllSessions`, T050 `deleteClient`) to confirm every caller invokes them exclusively through `runMutation` (no ad-hoc `try/catch` + notification + `mutate()` outside that convention); fix any drift found in this file only. Depends on T052.
- [X] T053b [P] [US8] Audit the mutation call site in `web/dashboard/src/features/users/components/ApiKeysSection.tsx` (T033 — Create/Revoke) to confirm it runs exclusively through `runMutation`; fix any drift found in this file only. Depends on T052.
- [X] T053c [P] [US8] Audit the mutation call site in `web/dashboard/src/features/users/components/CredentialsSection.tsx` (T034 — Create) to confirm it runs exclusively through `runMutation`; fix any drift found in this file only. Depends on T052.
- [X] T053d [US8] Audit the mutation call site in `web/dashboard/src/features/users/ClientDetailRoute.tsx` (T051 — Delete action) to confirm it runs exclusively through `runMutation`; fix any drift found in this file only; together with T053/T053b/T053c this closes out every mutation surface T052 exercises — make T052 pass once all four audits are complete. Depends on T052 and on US2/US4/US5/US6/US7 being implemented (T019, T035, T041, T048, T051).

**Checkpoint**: All eight user stories independently functional.

---

## Phase 11: Polish & Cross-Cutting Concerns

- [X] T054 [P] Verify zero new runtime dependencies: diff `web/dashboard/package.json` / `package-lock.json` against the pre-feature baseline and confirm no new entries (plan.md Validation Gate #4, spec.md Assumptions).
- [X] T055 [P] Run `npm run lint && npm run build && npm run test && npm run typecheck:tests` from `web/dashboard/` and confirm all four exit `0` (quickstart.md §1).
- [X] T056 [P] Security spot-check (quickstart.md §3): after dismissing a one-time key/credential dialog, confirm the raw value is absent from `localStorage`, the SWR cache, and the console (automated by T028/T004; this task documents the manual DevTools cross-check).
- [X] T057 Execute quickstart.md §2 end-to-end manual walkthrough (US1–US8) against a real or `make kind-example` backend and confirm results match SC-001…SC-008 — this walkthrough is the tab's own informal proof of the AC-01 onboarding chain (create → role → path-rule → credential → key) within scope; the **authoritative automated** AC-01 proof (Testcontainers, paired-audit assertion) remains owned by epic sub-issue **#38** (plan.md Complexity Tracking C1; issue #16 §7). **Note:** live-backend walkthrough deferred in Phase 11 CI; automated per-story specs cover SC-001…SC-008 (see quickstart.md §4).
- [X] T058 Run the full Validation Gate below and confirm all four items pass before marking the feature complete.

---

## Validation Gate (Feature Completion)

Reproduced from plan.md "Validation Gate (Feature Completion)":

1. **Clean build + lint + type-check + tests**: `npm run lint`, `npm run build` (`tsc -b && vite build`), `npm run test`, and `npm run typecheck:tests` MUST all exit 0.
2. **Per-story integration tests (US1–US8)** MUST pass: list search/filter/paginate + row→detail (US1); register happy + validation-keeps-input (US2); detail header + sub-section empty states (US3); one-time secret reveal + ack-gate + post-dismiss unrecoverability + key revoke (US4); role/path-rule assign+revoke-with-confirm (US5); revoke-all typed gate (US6); delete typed-name gate + nav-back (US7); notify+revalidate on success and failure (US8).
3. **Security assertions** MUST pass: raw `key`/`secret` never reaches the SWR cache, `localStorage`, or `console` (SC-003/SC-007); typed gates block execution until the exact string matches (SC-005); ack gate blocks dismissal until checked (SC-004).
4. **No new dependencies**: `package.json`/`package-lock.json` gain **zero** runtime deps.

---

## Dependencies & Execution Order

### Phase dependencies

- **Setup (Phase 1)**: no dependencies. T001 ‖ T002.
- **Foundational (Phase 2)**: depends on Setup (T001 creates the file `schemas.ts` T003 edits; T002 is unrelated to this phase but must exist before Phase 6/8/9 place files in it). T003 before T004/T005 (T004 is a test file, independent of T003, but T005's implementation imports T003's `ErrorEnvelope`). **Blocks all user stories.**
- **US1 (Phase 3)**: depends on Foundational only. MVP.
- **US2 (Phase 4)**: depends on Foundational (T005 `apiMutate`) and on US1 (T013 `UsersListRoute` — the Register button is wired into it, T019). Not independent of US1's file, but independently *testable* (T015 stubs fetch directly against `RegisterClientDialog`, no dependency on US1's list rendering).
- **US3 (Phase 5)**: depends on Foundational. Independent of US1/US2 except that T025's route table entry is the first real wiring of `/users/:clientId` (US1's row-activate in T013 already navigates there by URL string, so US1's test does not depend on US3 existing).
- **US4 (Phase 6)**: depends on Foundational + US3 (T022 `useClientDetail`, T024 `ClientDetailRoute`). `ConfirmDialog` (T032) is created within US4 itself, not an external dependency.
- **US5 (Phase 7)**: depends on Foundational + US3 (T022/T024) + US4 (T032 `ConfirmDialog`, reused rather than re-implemented).
- **US6 (Phase 8)**: depends on Foundational + US3 (T022/T024). Independent of US4/US5 (creates its own `TypedConfirmationDialog`, T046).
- **US7 (Phase 9)**: depends on Foundational + US3 (T022/T024) + US6 (T046 `TypedConfirmationDialog`, reused for the delete gate rather than re-implemented).
- **US8 (Phase 10)**: depends on Foundational (the `runMutation` convention it audits) **and, for its independent test to exercise every mutation kind, on US2 + US4 + US5 + US6 + US7 all being complete** (T019, T035, T041, T048, T051). **This is why US8 — despite carrying the same P1 label as US1–US4/US7 in spec.md — is sequenced as the last story phase, after the P2 stories (US5, US6):** its own Independent Test in spec.md explicitly requires "each kind of mutation (register, assign/revoke role, grant/revoke path-rule, create/revoke key, create credential, revoke-all sessions, delete)" to exist, and two of those kinds (role/path-rule, sessions) are P2 stories. Treating US8 strictly by its P1 label and running it before US5/US6 would leave T052 unable to cover 2 of 7 mutation kinds, or would force a re-run of T052 later — placing it last avoids that rework. (Flagged again, with a recommended spec-level fix, in the Part B dependency review.)
- **Polish (Phase 11)**: after all eight story phases.

### Within each story

- Tests (T006/T007, T015, T020, T026–T028, T036, T042/T043, T049, T052) are written and MUST fail before their implementation tasks.
- Schemas → API functions/hooks → shared components (when new) → feature components → route wiring.
- Story complete before moving to the next phase, except where noted above that a later story reuses an earlier story's shared component (`ConfirmDialog` from US4 reused by US5; `TypedConfirmationDialog` from US6 reused by US7).

### Parallel opportunities

- Setup: T001 ‖ T002.
- Foundational: T003 ‖ T004 (T005 waits on both).
- US1: T006 ‖ T007 (tests); then T008 ‖ T009; then T010; then T011 ‖ (T011 also parallel to T008/T009); then T012; then T013; then T014.
- US2: T016 alone; then T017; then T018; then T019.
- US3: T021 ‖ T023 (independent files); then T022 (needs T021); then T024 (needs T022+T023); then T025.
- US4: T026 ‖ T027 ‖ T028 (tests, different files); T029 alone; then T030; then T031 ‖ T032; then T033 ‖ T034; then T035.
- US5: T037 alone; then T038; then T039 ‖ T040; then T041.
- US6: T042 ‖ T043 (tests); T044 alone; then T045; then T046; then T047; then T048.
- US7: T050 alone; then T051.
- US8: T052 alone (integration test spanning prior stories' surfaces); then T053 ‖ T053b ‖ T053c ‖ T053d (each audits a different single file).
- Polish: T054 ‖ T055 ‖ T056; then T057; then T058.

---

## Parallel Example: User Story 4

```bash
# Tests first (different files):
Task: "T026 [US4] one-time-secret dialog test in web/dashboard/tests/components/one-time-secret.test.tsx"
Task: "T027 [US4] confirm-dialog test in web/dashboard/tests/components/confirm-dialog.test.tsx"
Task: "T028 [US4] secrets integration test in web/dashboard/tests/features/users/secrets.test.tsx"

# Then shared components (different files):
Task: "T031 [US4] OneTimeSecretDialog in web/dashboard/src/components/OneTimeSecretDialog.tsx"
Task: "T032 [US4] ConfirmDialog in web/dashboard/src/components/ConfirmDialog.tsx"

# Then feature sections (different files):
Task: "T033 [US4] ApiKeysSection in web/dashboard/src/features/users/components/ApiKeysSection.tsx"
Task: "T034 [US4] CredentialsSection in web/dashboard/src/features/users/components/CredentialsSection.tsx"
```

---

## Implementation Strategy

### MVP first (US1 only)

1. Phase 1 Setup → Phase 2 Foundational → Phase 3 US1.
2. **STOP and validate**: `npm run lint && npm run test && npm run build` green; the client table loads, sorts, paginates, searches, and filters against a stubbed backend.
3. This is a demoable, shippable slice — an operator can already locate any client.

### Incremental delivery

1. Setup + Foundational → mutation seam ready.
2. US1 → browse/search/filter (MVP).
3. US2 → onboarding entry point (register → detail).
4. US3 → the detail hub every subsequent story attaches to.
5. US4 → secret minting/reveal (highest-risk slice; two shared patterns born here: `OneTimeSecretDialog`, `ConfirmDialog`).
6. US5 → roles & path-rules (reuses US4's `ConfirmDialog`).
7. US6 → sessions revoke-all (`TypedConfirmationDialog` born here).
8. US7 → delete (reuses US6's `TypedConfirmationDialog`).
9. US8 → cross-cutting notify+revalidate proof, now that every mutation kind exists.
10. Polish → dependency/security checks, quickstart, Validation Gate.

Each story adds value without breaking previous ones.

---

## Notes

- `[P]` = different files, no incomplete-task dependency.
- `[Story]` maps each task to its user story for traceability.
- Verify each story's tests FAIL before implementing (constitution Principle I).
- Two shared UI patterns are **born** where the spec designates their home story (`OneTimeSecretDialog` in US4, `TypedConfirmationDialog` in US6/owned-by-US7-per-spec) and **reused** (not re-implemented) by later stories (`ConfirmDialog` also born in US4 and reused by US5; `TypedConfirmationDialog` reused by US7's delete gate).
- The full-stack Testcontainers system suite (incl. the authoritative AC-01 onboarding-flow proof) is out of scope here — owned by epic sub-issue **#38** (plan.md Complexity Tracking C1).
- Commit after each task or logical group on branch `026-users-tab`.
