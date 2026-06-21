# Tasks: Operator Dashboard Frontend Scaffold

**Input**: Design documents from `specs/020-frontend-scaffold/`
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Tests**: REQUESTED. The constitution (Principle I — Test-First Delivery) mandates TDD. Per-story Vitest tests are written **before** their implementation and MUST fail first. The full-stack Testcontainers system suite is owned by epic sub-issue **#38** and is out of scope here (see plan.md Constitution Check).

**Organization**: Tasks are grouped by user story (US1–US4) for independent implementation and testing.

**All paths are relative to repo root.** The SPA root is `web/dashboard/`.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 / US2 / US3 / US4 (omitted for Setup, Foundational, Polish)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Stand up the Vite project skeleton and tooling so every later phase has a buildable base.

- [X] T001 Relocate the four CDN prototype files (`AgentKeeper Console.html`, `app.jsx`, `data.js`, `styles.css`) into `web/dashboard/prototype/` (reference-only, FR-014; research R1) and add a one-line `web/dashboard/prototype/README.md` noting they are the #39 visual reference, not the shipping artifact.
- [X] T002 **Standard one-shot scaffold step** (atomic; not split — the conventional Vite config-file set is created together by the `npm create vite@latest` template, so splitting would only add churn and risk a partial/non-buildable tree). Scaffold the Vite + React 19 + TypeScript ~5.9 project at `web/dashboard/`: create `package.json` with the eight scripts from `contracts/dev-scripts.md` (`dev`, `build`=`tsc -b && vite build`, `lint`, `format`, `preview`, `test`, `test:watch`, `test:coverage`), `index.html`, `tsconfig.json` + `tsconfig.app.json` + `tsconfig.node.json` (strict), `vite.config.ts`, and a minimal `src/main.tsx` placeholder.
- [X] T003 [P] Install the epic #16-pinned dependencies into `web/dashboard/package.json` and commit `package-lock.json`: Mantine v8 (`@mantine/core`, `@mantine/hooks`, `@mantine/dates`, `@mantine/notifications`), `@tabler/icons-react`, Tailwind v4 + `@tailwindcss/vite`, `react-router-dom` v7, `swr`, `zod` v4, `dayjs`, plus reserved-for-tabs libs (`framer-motion`, `recharts`, `@xyflow/react`, `dagre`, `@dnd-kit/core` + `/sortable` + `/utilities`, `react-markdown`, `remark-gfm`).
- [X] T004 [P] Configure ESLint 9 flat config (`web/dashboard/eslint.config.js`) with `typescript-eslint`, `eslint-plugin-react-hooks`, `eslint-plugin-react-refresh`, and Prettier 3 (`web/dashboard/.prettierrc.json` + `.prettierignore`); both MUST exclude `prototype/**` (research R1).
- [X] T005 [P] Configure Vitest 4 in `web/dashboard/vite.config.ts` (`environment: 'jsdom'`, `@vitest/coverage-v8`) and create `web/dashboard/vitest.setup.ts` polyfilling `window.matchMedia` + `ResizeObserver` and importing `@testing-library/jest-dom` (research R9).
- [X] T006 [P] Configure Tailwind v4 via `@tailwindcss/vite` in `vite.config.ts` and create `web/dashboard/src/index.css` importing Tailwind with **preflight/base reset disabled** plus Mantine core styles, ordering CSS layers so Mantine wins conflicts (research R5).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: App bootstrap + shared transport/config seams every user story depends on.

**⚠️ CRITICAL**: No user story work begins until this phase is complete.

- [X] T007 Bootstrap providers in `web/dashboard/src/main.tsx`: mount `MantineProvider` (theme), `@mantine/notifications` `<Notifications />`, and a root `<SWRConfig>` with `revalidateOnFocus: true` + `revalidateOnReconnect: true` (FR-007; `contracts/fetch-boundary.md`), and a `RouterProvider` mount point; import `src/index.css`.
- [X] T008 [P] Create `web/dashboard/src/config/runtime.ts` per `data-model.md` §1: `apiBasePath` constant `'/api'` (must start with `/`), `defaultRefreshMs` (`null`), `liveRefreshChoicesMs` (`[5000,15000,30000,60000]`).
- [X] T009 [P] Create `web/dashboard/src/lib/api/errors.ts` per `data-model.md` §3: typed `ValidationError` (`name`, `message`, `url`, `issues`, `rawPayload`) and `HttpError` (`status`, `url`).

**Checkpoint**: Foundation ready — user stories can proceed.

---

## Phase 3: User Story 1 - A buildable, navigable SPA shell (Priority: P1) 🎯 MVP

**Goal**: An empty-but-shippable SPA that builds/lints/tests clean and presents the Mantine AppShell with header (breadcrumb + operator-identity) and navbar routing across three empty tab routes.

**Independent Test**: `npm ci && npm run lint && npm run test && npm run build` exit 0 on the empty shell; loading the app shows the shell and navigation between `/users`, `/sessions`, `/audit` works (`contracts/app-shell.md`).

### Tests for User Story 1 ⚠️ (write first, MUST fail)

- [X] T010 [P] [US1] Write `web/dashboard/tests/app/appshell.test.tsx` asserting the shell renders header (breadcrumb + operator-identity region) + navbar with three NavLinks, and that user-event clicks navigate between the three routes within the persistent shell with breadcrumb/active-link updates (AC US1#2; `contracts/app-shell.md` AC-AS1/AS3).

### Implementation for User Story 1

- [X] T011 [P] [US1] Create empty placeholder route components `web/dashboard/src/routes/UsersRoute.tsx`, `SessionsRoute.tsx`, `AuditRoute.tsx`.
- [X] T012 [P] [US1] Create `web/dashboard/src/app/OperatorIdentity.tsx` — header operator-identity widget placeholder (real `/api/me` wiring deferred to #30/#34).
- [X] T013 [US1] Create `web/dashboard/src/app/routes.tsx` — `createBrowserRouter` table: `/` → redirect `/users`, the three routes, and a `*` not-found rendered inside the shell (FR-004; `contracts/app-shell.md`).
- [X] T014 [US1] Create `web/dashboard/src/app/AppShell.tsx` — Mantine `AppShell` with `Header` (breadcrumb from active route + `OperatorIdentity`), `Navbar` (Users/Sessions/Audit `NavLink`s with `@tabler/icons-react` icons, active marking), and `Main` rendering `<Outlet />` (FR-003).
- [X] T015 [US1] Wire `RouterProvider` to `routes.tsx` in `web/dashboard/src/main.tsx`; make `appshell.test.tsx` pass.
- [X] T016 [US1] Verify the empty-shell gate: all eight scripts present and `npm run lint`, `npm run test`, `npm run build` exit 0 (FR-001/FR-002; SC-001; `contracts/dev-scripts.md` AC-DS1/2/3).

**Checkpoint**: US1 fully functional and independently testable — this is the MVP.

---

## Phase 4: User Story 2 - A validated data-fetching boundary (Priority: P1)

**Goal**: The single SWR + Zod fetch boundary every tab reuses — validates every response, surfaces failures via notification + raw-payload log, never renders unvalidated data, with global focus/reconnect revalidation and a per-hook refresh seam.

**Independent Test**: Point the fetch hook at stubbed valid/invalid payloads — valid data reaches the component; invalid data triggers a notification + logged payload + SWR error (`contracts/fetch-boundary.md`).

### Tests for User Story 2 ⚠️ (write first, MUST fail)

- [X] T017 [P] [US2] Write `web/dashboard/tests/lib/fetcher.test.ts`: stub `fetch` → valid payload returns parsed typed data; invalid payload invokes a Mantine notification, `console.error(rawPayload, issues)`, rejects with `ValidationError` and yields no `data`; assert `useValidatedSWR` forwards `refreshInterval` to SWR (AC US2#1/#2/#3; `contracts/fetch-boundary.md` AC-FB1/2/3).

### Implementation for User Story 2

- [X] T018 [US2] Create `web/dashboard/src/lib/api/fetcher.ts` — `fetcher<T>(url, schema)`: `fetch` → non-2xx throws `HttpError` → `res.json()` → `schema.parse`; on `ZodError` raise a Mantine notification + `console.error` the raw payload + throw `ValidationError` (FR-005/FR-006).
- [X] T019 [US2] Create `web/dashboard/src/lib/api/useValidatedSWR.ts` — `useValidatedSWR<T>(key, schema, options?)` wrapping `useSWR(key, url => fetcher(url, schema), options)`, exposing the `refreshInterval` seam and `key === null` conditional fetching (FR-007; `data-model.md` §3).
- [X] T020 [US2] Add a minimal example/health Zod schema (e.g. `web/dashboard/src/lib/api/schemas.example.ts`) used by `fetcher.test.ts` and as the reference pattern for tab schemas; make `fetcher.test.ts` pass.

**Checkpoint**: US1 + US2 both work independently.

---

## Phase 5: User Story 3 - Shareable filter state and operator preferences (Priority: P2)

**Goal**: Reusable helpers to mirror filter state into the URL (shareable links) and persist operator preferences in `localStorage` with graceful degradation.

**Independent Test**: Round-trip filter state through serialize→parse and a preference through set→get; confirm fidelity and that a throwing `localStorage` degrades gracefully (`contracts/lib-helpers.md`).

> **Test isolation note (D1)**: `useFilterState` (T023) depends on React Router `useSearchParams`, i.e. on the Router context that US1 mounts at runtime (T007/T013). To keep US3 **independently testable**, US3 hook tests render the unit wrapped in `MemoryRouter` rather than relying on the full app shell. The pure `serializeFilters`/`parseFilters` functions require no Router.

### Tests for User Story 3 ⚠️ (write first, MUST fail)

- [X] T021 [P] [US3] Write `web/dashboard/tests/lib/filterState.test.ts`: assert `parseFilters(serializeFilters(f), schema)` equals `f` for non-default fields, defaults are omitted from the query string and restored on parse, and a malformed URL yields defaults (AC US3#1; `contracts/lib-helpers.md` AC-URL1/2). **US3 test isolation (D1):** the pure `serializeFilters`/`parseFilters` functions need no Router, but any test that renders the `useFilterState` hook MUST wrap it in `MemoryRouter` (it uses React Router `useSearchParams`) to supply Router context — so US3 stays independently testable without depending on US1's app bootstrap (T007/T013).
- [X] T022 [P] [US3] Write `web/dashboard/tests/lib/preferences.test.ts`: assert set→get round-trip; a missing/corrupt key returns the fallback; a `localStorage.setItem` that throws is swallowed (app unaffected) (AC US3#2; `contracts/lib-helpers.md` AC-PREF1/2).

### Implementation for User Story 3

- [X] T023 [P] [US3] Create `web/dashboard/src/lib/url/filterState.ts` — `serializeFilters`, `parseFilters(params, schema)`, and `useFilterState(schema, defaults)` over React Router `useSearchParams`, omitting default/empty values (FR-008; research R8); make `filterState.test.ts` pass.
- [X] T024 [P] [US3] Create `web/dashboard/src/lib/storage/preferences.ts` — `getPreference<T>(key, fallback)`, `setPreference<T>(key, value)` (try/catch, never throws), `removePreference(key)` with `ak-*` namespaced JSON keys (FR-009; research R7); make `preferences.test.ts` pass.

**Checkpoint**: US1 + US2 + US3 independently functional.

---

## Phase 6: User Story 4 - Container-deployable with runtime API targeting (Priority: P2)

**Goal**: An nginx container that serves the static build and reverse-proxies `/api/*` to a runtime-configurable backend (default applied when unset), preserving forwarded-identity headers.

**Independent Test**: `docker build` then `docker run` with a custom `DASHBOARD_API_URL` — static app served, `/api/*` proxied to that upstream without rebuild, `X-Forwarded-*` preserved (`contracts/container-runtime.md`).

### Tests for User Story 4 ⚠️ (write first)

- [X] T025 [US4] Write `web/dashboard/tests/container-smoke.sh` (executable) encoding the `contracts/container-runtime.md` smoke: build the image, run with a custom + with an unset `DASHBOARD_API_URL`, assert static serve at `/`, `/api/*` proxy target, and `X-Forwarded-*` passthrough via a header-echo stub (AC-CT1/2/3).

### Implementation for User Story 4

- [X] T026 [P] [US4] Create `web/dashboard/nginx.conf` — `location / { try_files $uri /index.html; }` static + SPA fallback; `location /api/ { proxy_pass $DASHBOARD_API_URL; }`; `proxy_set_header` pass-through that preserves inbound `X-Forwarded-*`/operator-identity headers and never fabricates them (FR-010/FR-012).
- [X] T027 [P] [US4] Create `web/dashboard/docker-entrypoint.sh` — resolve `DASHBOARD_API_URL` (default `http://dashboard-api:8084` when unset), render `nginx.conf` via `envsubst` at start, then `exec nginx` (FR-011; research R6).
- [X] T028 [US4] Create `web/dashboard/Dockerfile` — stage 1 `node:22-alpine` `npm ci && npm run build`; stage 2 `nginx:1.27-alpine` copying `dist/` + `nginx.conf` + entrypoint; non-root, listen 8080, `ENTRYPOINT` = entrypoint (FR-010; research R11).
- [X] T029 [P] [US4] Create `web/dashboard/.dockerignore` excluding `node_modules`, `dist`, `prototype`, tests, and dotfiles from the build context.
- [X] T030 [US4] Run `tests/container-smoke.sh` and confirm AC-CT1/2/3 pass (static serve, runtime proxy target without rebuild, header passthrough; default upstream when env unset).

**Checkpoint**: All four user stories independently functional.

---

## Phase 7: Polish & Cross-Cutting Concerns

- [X] T031 [P] Create `web/dashboard/CONTRIBUTING-styling.md` per `contracts/styling-convention.md` — Mantine-for-components / Tailwind-for-layout-only rule + preflight-disabled + Mantine-theme-as-source-of-truth notes (FR-013/FR-024; AC-SC1/2).
- [X] T032 [P] Add `web/dashboard/README.md` — prerequisites (Node 22 + npm), the eight scripts, project layout, and a link to `CONTRIBUTING-styling.md` (supports SC-001 "a new contributor can clone, install, and run").
- [X] T033 Run `npm run test:coverage` and confirm coverage is emitted (v8) with the scaffold suites passing.
- [X] T034 Execute `quickstart.md` end-to-end (§1–§6) and confirm every step matches expectations (SC-001…SC-005).
- [X] T035 Run the full Validation Gate (below) and confirm all seven items pass before marking the feature complete.

---

## Validation Gate (Feature Completion)

Frontend equivalents of the constitution's Go `make` gates (run from `web/dashboard/`) — mirrors plan.md:

1. **Empty-shell gate** (SC-001/FR-001): `npm ci` then `npm run lint && npm run test && npm run build` exit 0.
2. **Script completeness** (FR-002/FR-029): all eight scripts present and runnable.
3. **Shell + routing** (SC-002/FR-003/FR-004): `appshell.test.tsx` proves shell + 3-route navigation.
4. **Fetch boundary** (SC-003/FR-005/006/007): `fetcher.test.ts` proves valid→data, invalid→notify+log+error (never rendered), refresh seam exposed.
5. **Helpers** (SC-004/FR-008/009): URL filter-state + preference round-trips pass, incl. storage-unavailable degradation.
6. **Container** (SC-005/FR-010/011/012): `docker build` + `docker run` with custom `DASHBOARD_API_URL` serves static + proxies `/api/*` without rebuild, default applied when unset, `X-Forwarded-*` preserved.
7. **Convention doc** (FR-013/FR-024): `CONTRIBUTING-styling.md` states the Mantine-vs-Tailwind rule.

---

## Dependencies & Execution Order

### Phase dependencies
- **Setup (P1)**: no dependencies. T001 independent; T002 before T003–T006; T003–T006 [P] after T002.
- **Foundational (P2)**: depends on Setup. T007 depends on T002/T003/T006; T008–T009 [P] after T002. **Blocks all user stories.**
- **US1 (P3)**: depends on Foundational. MVP.
- **US2 (P4)**: depends on Foundational (uses T007 SWRConfig, T008 config, T009 errors). Independent of US1.
- **US3 (P5)**: depends on Foundational; `useFilterState` needs Router context. At runtime that comes from T007/T013, but US3 **tests** supply it via `MemoryRouter` (D1), so US3 stays independently testable and is Independent of US2.
- **US4 (P6)**: depends on a buildable app (US1 build output) for the image; otherwise independent.
- **Polish (P7)**: after the desired user stories.

### User-story dependency notes
- US1, US2, US3, US4 are each independently testable. US4's container build consumes US1's `npm run build` output but needs no US2/US3 code.

### Within each story
- Tests (T010, T017, T021/T022, T025) are written and FAIL before their implementation.
- Foundational seams → models/config → services/hooks → UI/integration.

### Parallel opportunities
- Setup: T003, T004, T005, T006 in parallel after T002.
- Foundational: T008, T009 in parallel.
- US1: T010 (test) ‖ then T011, T012 in parallel.
- US3: T021 ‖ T022; then T023 ‖ T024.
- US4: T026 ‖ T027 ‖ T029; then T028; then T030.
- Polish: T031 ‖ T032.

---

## Parallel Example: User Story 3

```bash
# Tests first (different files):
Task: "T021 [US3] filterState round-trip test in web/dashboard/tests/lib/filterState.test.ts"
Task: "T022 [US3] preferences round-trip + degrade test in web/dashboard/tests/lib/preferences.test.ts"

# Then implementations (different files):
Task: "T023 [US3] filterState helper in web/dashboard/src/lib/url/filterState.ts"
Task: "T024 [US3] preferences helper in web/dashboard/src/lib/storage/preferences.ts"
```

---

## Implementation Strategy

### MVP first (US1 only)
1. Phase 1 Setup → Phase 2 Foundational → Phase 3 US1.
2. **STOP and validate**: empty-shell build/lint/test green + navigation works.
3. This is a demoable, shippable shell.

### Incremental delivery
1. Setup + Foundational → foundation ready.
2. US1 → empty navigable shell (MVP).
3. US2 → validated fetch boundary (unblocks all tabs' data work).
4. US3 → URL-sync + preference helpers.
5. US4 → container with runtime API targeting.
6. Polish → convention doc, README, coverage, quickstart, validation gate.

Each story adds value without breaking previous ones.

---

## Notes

- `[P]` = different files, no incomplete-task dependency.
- `[Story]` maps each task to its user story for traceability.
- Verify each story's tests FAIL before implementing (constitution Principle I).
- Domain schemas for Users/Sessions/Audit are **out of scope** (tabs #34/#35/#36); the scaffold ships only generic plumbing.
- The repo-level Testcontainers system suite + `make dashboard-*` targets are owned by **#38**.
- Commit after each task or logical group on branch `020-frontend-scaffold`.
