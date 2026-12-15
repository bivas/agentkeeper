# Agent B — Current Frontend Inventory (`web/dashboard/`)

Scope: precise inventory of what exists **today** in the real dashboard implementation, to inform the gap analysis against the mockup at `examples/mockup/` (7 pages: Overview, Clients, Environments, Roles, Secrets, Providers, Audit log, + client detail drill-in). This document does not re-derive the mockup spec or backend contracts — see the sibling agent reports for those.

---

## 1. Tech stack (verified from config files)

Source: `package.json`, `vite.config.ts`, `tsconfig*.json`, `eslint.config.js`.

| Concern | Choice | Version |
|---|---|---|
| UI runtime | React | `19.1.0` |
| Build tool | Vite | `7.0.0` (`@vitejs/plugin-react`) |
| Language | TypeScript | `~5.9.0`, project-references split (`tsconfig.app.json` for app, `tsconfig.node.json` for Vite config, `tsconfig.test.json` for tests) |
| Router | `react-router-dom` | `7.6.1` — `createBrowserRouter` / `RouterProvider`, data-router style |
| Data fetching | `swr` | `2.3.3` — `useSWR` + `useSWRInfinite`, no react-query anywhere |
| Validation | `zod` | `4.0.5` — every API response and URL-derived filter state is parsed through a Zod schema (`safeParse`), not just typed |
| Component library | `@mantine/core` `8.0.0`, plus `@mantine/dates`, `@mantine/hooks`, `@mantine/notifications` | Mantine owns **all** component look-and-feel per `CONTRIBUTING-styling.md` |
| Utility CSS | `tailwindcss` `4.1.8` (`@tailwindcss/vite`) | **Layout only** — flex/grid/spacing; Tailwind preflight/base is explicitly disabled so it can't clobber Mantine (see §6) |
| Icons | `@tabler/icons-react` `3.31.0` | |
| Dates | `dayjs` `1.11.13` (+ `relativeTime` plugin) | |
| Drag/graph libs present but **unused by any current feature**: `@dnd-kit/*`, `@xyflow/react`, `dagre`, `framer-motion`, `react-markdown`, `remark-gfm`, `recharts` | Declared as dependencies but no current `src/` file imports them (checked — likely pre-installed for future features like flow diagrams, markdown rendering, or drag-reordering; **available but not wired**) |
| Testing | `vitest` `4.0.0` + `@testing-library/react` `16.3.0` + `jsdom` `26.1.0`, coverage via `@vitest/coverage-v8` (thresholds: 70% statements / 50% branches) | |
| Lint/format | ESLint `9.28.0` flat config (`typescript-eslint`, `eslint-plugin-react-hooks`, `eslint-plugin-react-refresh`) + Prettier `3.5.3` | `prototype/` is excluded from lint |
| Node engine | `>=22 <23` | pinned via `.nvmrc` + `package.json engines` |
| Container | `Dockerfile` + `nginx.conf` + `docker-entrypoint.sh` — static build served by nginx, with `/api/*` reverse-proxied to `DASHBOARD_API_URL` (default `http://dashboard-api:8084`), forwarding `X-Forwarded-*` headers | Verified by `tests/container-smoke.sh` |

**One-liner:** React 19 + TypeScript SPA on Vite 7, `react-router-dom` v7 data router, SWR v2 + Zod-validated fetch boundary, Mantine v8 for all component styling with Tailwind v4 reserved for layout-only utility classes, Vitest + Testing Library for tests.

---

## 2. App shell (`src/main.tsx`, `src/app/*`)

- **`src/main.tsx`** — bootstraps `MantineProvider` (empty `createTheme({})` — no custom theme tokens yet) → `SWRConfig` (`revalidateOnFocus: true`, `revalidateOnReconnect: true`) → `Notifications` (top-right toast) → `RouterProvider`.
- **`src/app/routes.tsx`** — single `createBrowserRouter` with one layout route (`AppShell`) and children:
  - `index` → redirects to `/users`
  - `users` → `UsersRoute` (list)
  - `users/:clientId` → `ClientDetailRoute` (detail, tabs)
  - `sessions` → `SessionsRoute`
  - `audit` → `AuditRoute`
  - `*` → inline `NotFoundRoute` (`<div>Page not found</div>`)
  - Exports `appRoutes` (array, used directly by tests via `createMemoryRouter`) separately from `router` (used by `main.tsx`) — a deliberate pattern for route-level testing without a full app render.
- **`src/app/AppShell.tsx`** — Mantine `AppShell` primitive: fixed 60px header + 240px-wide navbar (`breakpoint: 'sm'`), `padding="md"` main content area.
  - **Nav**: flat 3-item array (`Users` / `Sessions` / `Audit`) each with a Tabler icon, rendered as `NavLink` + `react-router` `Link`; active state via exact `pathname` match (no nested/active-prefix logic).
  - **Header**: a `data-testid="breadcrumb"` text label (looked up from a static `ROUTE_LABELS` map keyed by exact pathname — not a real breadcrumb trail) plus `OperatorIdentity` on the right.
  - No topbar search, no environment/tenant switcher, no theme/density/accent controls, no global date-range picker — all "chrome" is exactly these two elements.
- **`src/app/OperatorIdentity.tsx`** — a 3-line stub: `<div data-testid="operator-identity">Operator</div>`. It does not call `/api/me` (that's done separately inside the audit feature's `useOperator` hook, scoped only to Audit's saved views). There is no global "who am I" identity/session concept wired into the shell.

### Shell vs. mockup shell (framing only — see design-system agent for exact tokens)

The mockup (`examples/mockup/app.jsx`, `components.jsx`, `tweaks-panel.jsx`) has a **persistent left `Sidebar`** with 7 nav entries (Overview/Clients/Environments/Roles/Secrets/Providers/Audit), a `Topbar`, and a live `TweaksPanel` (theme/density/accent) that mutates CSS custom properties on `documentElement`. The real shell has:
- 3 nav entries only (Users, Sessions, Audit) vs. mockup's 7 — **4 entire nav destinations missing** (Overview, Environments, Roles-as-a-page, Secrets-as-a-page, Providers — note Roles/Secrets currently exist only as *tabs inside* client detail, not top-level pages).
- No tweaks/theming panel, no theme or density switching, no accent color — the shell has zero visual customization surface.
- No environment/tenant scoping concept anywhere in the shell (mockup implies an "Environments" page as a first-class nav item).
- Breadcrumb is a single static label, not a real trail (mockup likely supports drill-in breadcrumbs, e.g. Clients → client name).

---

## 3. Feature modules (`src/features/`)

Three feature directories exist: `audit/`, `sessions/`, `users/`. Each follows the same internal shape: a page/route component at the top, `api.ts`/`api/` for SWR hooks + mutations, `schemas.ts` for Zod contracts, `filters.ts` for URL-state schema/defaults, `components/` for presentational pieces, and (for audit) `hooks/` for cross-cutting stateful logic.

### 3.1 `features/users/` (mockup's "Clients" + client detail)

Routed at `/users` and `/users/:clientId` (`src/routes/UsersRoute.tsx` is a 1-line re-export; `ClientDetailRoute` is used directly in `routes.tsx`).

- **`UsersListRoute.tsx`** — full list page:
  - Filter bar: name search (text input) + status checkboxes (`active`/`suspended`/`deleted`), synced to the URL via `useFilterState` (`ClientListFilterSchema` in `filters.ts`).
  - **Dual pagination modes**: cursor-based by default; switches to **offset-based** pagination automatically once a column sort is applied (`sort !== null`), because the backend's sort endpoint doesn't support cursor pagination — tracked via a `cursorStack`/`offsetStack` for "Previous page" support (no direct backend prev-cursor).
  - Column sort via `ClientTable` header buttons (`displayName`, `status`, `createdAt`, `updatedAt`) — one-column-at-a-time, asc/desc toggle.
  - "Register" button opens `RegisterClientDialog` (create-client modal with dynamic key/value metadata rows; on success, closes the dialog and **navigates to the new client's detail page**).
  - Row click → `navigate('/users/:clientId')`.
- **`ClientDetailRoute.tsx`** — tabbed detail page (Mantine `Tabs`, `keepMounted={false}`):
  - Header: display name, `CopyableId` for the client UUID, status badge, created/updated timestamps, and a page-level **Delete** button (`TypedConfirmationDialog` — must type the exact display name to confirm; handles 404-on-delete race by revalidating the list).
  - Tabs: **Overview**, **Roles**, **Path Rules**, **API Keys**, **Credentials**, **Sessions** — each backed by its own section component and its own error/empty/loading states (all data comes from one combined `useClientDetail` SWR call plus a couple of tab-local SWR calls, e.g. roles catalog).
  - `OverviewSection.tsx` — active session count + a metadata key/value table (empty state if none).
  - `RolesSection.tsx` — assign-role `<select>` (from a separate `/api/roles` catalog fetch) + assigned-roles table with per-row Revoke (`ConfirmDialog`).
  - `PathRulesSection.tsx` (not fully read but same shape as Roles per `api.ts`: `grantPathRule`/`revokePathRule`) — pattern-based grant/revoke.
  - `ApiKeysSection.tsx` — Create API key (shows the raw key exactly once via `OneTimeSecretDialog`, includes prefix + expiry meta) + table with per-row Revoke (`ConfirmDialog`).
  - `CredentialsSection.tsx` — Create credential (one-time secret dialog); no listing/table exists yet — only ever shows "No credentials for this client" as static empty state (list endpoint for existing credentials isn't wired here).
  - `SessionsSection.tsx` — active session count + "Revoke All" (typed confirmation, must type the literal word `REVOKE`).
  - Every mutation goes through `runMutation` (toast + revalidate + optional `onSuccess` callback), giving consistent success/error UX for every write action across the whole app.
- **`api.ts`** — full CRUD/action surface already implemented: `useClients` (list), `registerClient`, `useClientDetail`, `createApiKey`, `revokeApiKey`, `createCredential`, `useRoles` (catalog), `assignRole`, `revokeRole`, `grantPathRule`, `revokePathRule`, `revokeAllSessions`, `deleteClient`, plus `revalidateClientsList` (a targeted SWR cache-bust across all `/api/users?...` list-cache keys after a mutation from the detail page).
- **`schemas.ts`** — `ClientSummary`, `ClientList`, `ClientCore`/`ClientCreated`, `RoleRef`/`RolesCatalog`/`RoleAssignment`, `PathRule`/`PathRuleCreated`, `ApiKeySummary`/`ApiKeyCreated`, `CredentialCreated`, `SessionsRevoked`, `ClientDetail` (the combined detail payload), `ErrorEnvelope` (the shared backend error shape, re-exported by `lib/api/mutate.ts`).
- **`filters.ts`** — `ClientListFilterSchema` (`name: string`, `status: ClientStatus[]` with array-coercion preprocessing so a single query param value still parses as an array).

### 3.2 `features/sessions/` (mockup doesn't have a dedicated top-level "Sessions" page — it's folded into Clients in the mockup's nav, per the prompt's framing; here it's its own route)

Routed at `/sessions` via `SessionsRoute.tsx` (1-line wrapper around `SessionsTab.tsx`).

- **`SessionsTab.tsx`** — page shell: toolbar + grouped table + a shared session detail drawer.
- **`components/SessionsToolbar.tsx`** — view toggle (`SegmentedControl`: "Active only" / "Recent (24h)"), client filter (`Select`, options derived client-side from the currently loaded groups — not a separate client-search endpoint), status multi-select (only shown in "Recent" view), refresh-interval `Select` (5s/15s/30s/60s/Manual, persisted via `lib/storage/preferences` through `lib/refreshPreference.ts`), and a manual Refresh button that force-revalidates every SWR key prefixed with `/api/sessions`.
- **`components/GroupTable.tsx`** / **`GroupRow.tsx`** — clients are grouped server-side (`useSessionGroups`) into one row per client showing session count, earliest-created, latest-expires, latest-activity, latest-rotation (rotation column hidden unless `sessionCount > 1`), and a per-group "Revoke all" action. Rows expand (chevron toggle) to reveal `ClientSessionList` (individual sessions for that client, lazily fetched only when expanded).
- **`components/SessionDrawer.tsx`** — right-side drawer with full session detail: session ID (copy button), client ID, status badge, created/expires/last-activity with both absolute + live relative time (1s tick via `useInterval`, `lib/time.ts`), API key prefix, revoked-at (if applicable), a "View audit events" deep-link (navigates to `/audit?target_id=...&target_type=session` — **cross-feature navigation that already exists**), and a Revoke button opening `RevokeSessionModal`.
- **`components/RevokeSessionModal.tsx`** / **`RevokeAllModal.tsx`** — typed-confirmation-style modals (`RevokeAllModal` requires typing the exact client name) that call **`useRevoke.ts`**, which uses the **older** `lib/api/mutation.ts` helper (see §4 — this is the one inconsistency in an otherwise-unified mutation pattern).
- **`api/schemas.ts`** — `SessionStatus` enum (`active`/`expired`/`revoked`), `ClientSessionGroup`, `GroupedSessionsPage`, `SessionItem`, `ClientSessionsPage`, `RevokeSessionResult`, `RevokeAllResult`.
- **`filters.ts`** — `view` (`active`/`recent24h`), `client_id`, `status[]`.
- **`lib/time.ts`** — shared absolute/relative/countdown formatting + a `bucketedNowMs` helper to keep derived SWR cache keys stable within a time bucket.
- **`lib/refreshPreference.ts`** — persisted refresh-interval preference (localStorage-backed).

### 3.3 `features/audit/` (mockup's "Audit log" — this is the most fully-built feature and a strong template for new pages)

Routed at `/audit` via `AuditRoute.tsx` (1-line wrapper around `AuditPage.tsx`, default export).

- **`AuditPage.tsx`** — orchestrates: URL-synced filters (`AuditFilterSchema`), an "identity" banner if `/api/me` fails (non-blocking — the page still works, just warns saved views may be mis-scoped), a filter grid, a saved-views bar, a range-validation error banner, a toolbar (count/elapsed-time/live-tail toggle/export menu), and the results table.
- **`hooks/useAuditEvents.ts`** — `useSWRInfinite`-based cursor pagination (`page_size=50`), frozen against a `validateRange`-resolved absolute start/end so the window doesn't silently drift while paging; exposes `loadMore`, `hasMore`, `elapsedMs` (server-reported query time), `seedCursor` (hand-off point for live tail).
- **`hooks/useLiveTail.ts`** — polls every 2s (`LIVE_TAIL_POLL_MS`) for events *after* a marker cursor, auto-disables after 10 minutes (`LIVE_TAIL_AUTO_OFF_MS`), de-dupes by ID, prepends new items, independent error/retry state from the main paginated list — a fully-featured live-tail implementation.
- **`hooks/useSavedViews.ts`** — localStorage-backed (via `lib/storage/preferences`), namespaced by `operatorScope` (email/name from `/api/me`, else `'anonymous'`); supports save/apply/rename/delete with duplicate-name guards.
- **`hooks/useOperator.ts`** — thin `/api/me` SWR wrapper producing `operatorScope`.
- **`filters.ts`** — 10 text filter fields (actor/target/action/result/correlation/source), a `RangePreset` enum (`1h`/`6h`/`24h`/`7d`/`custom`), and `validateRange()` — resolves presets to absolute ISO timestamps, enforces `start < end` and a 7-day max window, and rejects malformed custom ranges with user-facing errors.
- **`api.ts`** — pure URL-builders (`buildEventsKey`, `buildLiveTailUrl`, `buildExportUrl`) — no fetching logic itself, kept separate so hooks and the export module share identical query-param construction.
- **`export.ts`** — client-side triggered file download (`<a download>` synthesized and clicked) for CSV/JSONL, reusing the same filter/range validation as the live views so exports can't silently apply a different window than what's on screen.
- **`components/AuditFilters.tsx`** — a filter grid; the custom-range date pickers are **lazy-loaded** (`import('@mantine/dates')` inside a `useEffect`) with a graceful text-input fallback + error toast if the chunk fails to load — a deliberate code-splitting pattern worth reusing for any other Mantine-dates usage.
- **`components/AuditTable.tsx`** — merges live-tail-prepended items with paginated items, empty/loading/error states (`./states.tsx`), row click opens `AuditEventDrawer`, has a "group by correlation ID" affordance (sets `correlation_id` filter and clears the drawer), correlation-ID copy-to-clipboard cell.
- **`components/AuditEventDrawer.tsx`** — flattens the entire event (including arbitrary `metadata.*` keys) into a label/value list, "Copy JSON" and "Group by correlation ID" actions.
- **`components/AuditToolbar.tsx`** — count + elapsed ms + live-tail `Switch` + CSV/JSONL export `Menu`.
- **`components/SavedViewsBar.tsx`** — save-current-view input, one button per saved view (click to apply), per-view kebab menu (Rename via modal / Delete), duplicate-name error toasts.
- **`schemas.ts`** — `AuditEventSchema` (actor/target/result/source sub-schemas, optional `correlationId`/`metadata`), `AuditEventsResponseSchema`, `RangePresetSchema`, `AuditFilterSchema`, `OperatorSchema`, `SavedViewSchema`.

**Takeaway for new pages:** the audit module is the best reference implementation in the codebase for URL-synced filters + Zod-validated SWR + saved views + export + live polling. It's meaningfully more mature than the users/sessions modules (e.g. it has a proper `hooks/` subfolder and `components/states.tsx` for shared empty/loading/error rendering, patterns not yet replicated in `users/`).

---

## 4. Shared building blocks

### 4.1 `src/components/` — reusable dialogs

| Component | Purpose | Reusable for new pages? |
|---|---|---|
| `ConfirmDialog.tsx` | Generic confirm/cancel modal, `destructive` styling flag, `onConfirm` may be async (shows a loading state on the confirm button) | Yes — use for any "Revoke role / Delete environment / Remove provider"-style low-risk destructive action |
| `TypedConfirmationDialog.tsx` | Same but requires typing an exact expected string before the confirm button enables (used for client delete, revoke-all) | Yes — for high-risk actions (e.g. mockup's "delete environment", "rotate root secret") |
| `OneTimeSecretDialog.tsx` | Shows a secret exactly once, requires an explicit "I have saved this" checkbox before it can be dismissed, has copy-to-clipboard | Yes — directly reusable for any new secret-creation flow (mockup's Secrets page, Providers credentials) |
| `CopyableId.tsx` | Inline ID with copy button + optional truncation (`abcd1234…wxyz`) | Yes — used already in Users/Sessions; should be the standard for every UUID/ID shown anywhere |

### 4.2 `src/lib/api/` — the fetch/mutate boundary

- **`fetcher.ts`** — the canonical GET fetcher: `fetch` → `HttpError` on non-2xx → Zod `safeParse` → `ValidationError` (with a toast) on schema mismatch. **Every** `useValidatedSWR` call goes through this.
- **`useValidatedSWR.ts`** — thin `useSWR` wrapper that pins the fetcher + schema together; this is the idiom every new read-hook should follow (`useValidatedSWR(url, Schema, options?)`).
- **`mutate.ts`** — the **current/richer** write-side helper: `apiMutate(url, { method, body?, schema?, sensitive? })` (parses the backend's `ErrorEnvelope` on failure into a message-carrying `HttpError`; `sensitive` suppresses raw-payload console logging for secret-bearing responses) plus `runMutation({ action, run, revalidate?, successMessage?, onSuccess? })` which standardizes the toast + revalidate + callback pattern used by nearly every mutation in `users/` and (partially) `sessions/`. **This is the pattern new pages should adopt.**
- **`mutation.ts`** — an **older, parallel** write helper (`apiMutate(url, init, schema?)` — different signature, throws `ApiError` instead of `HttpError`) used by exactly one call site: `features/sessions/api/useRevoke.ts`. This is dead-code-adjacent duplication; a new page should use `mutate.ts`, not `mutation.ts` (flagging this as tech debt, not a template to copy).
- **`errors.ts`** — `ErrorEnvelopeSchema`/`ErrorEnvelope` (shared backend error shape), `ValidationError`, `HttpError`, `ApiError` (only used by the legacy `mutation.ts` path).
- **`schemas.example.ts`** — present but not inspected in depth; appears to be a documentation/reference schema file, not shipped code (worth checking before reuse).

### 4.3 `src/lib/storage/preferences.ts`

Namespaced (`ak-` prefix) `localStorage` get/set/remove with JSON parse/stringify and defensive try/catch (falls back silently, logs a warning on write failure). Used today for audit saved-views and the sessions refresh-interval. **Directly reusable** for any new per-operator UI preference (e.g. a future Overview dashboard's widget layout, or Providers page's default provider filter).

### 4.4 `src/lib/url/filterState.ts`

`useFilterState(schema, defaults)` — the single URL-state primitive used by all three features (Users, Sessions, Audit). Serializes only non-default values into `URLSearchParams` (arrays via repeated keys), parses back through the Zod schema per-field so malformed/stale query params fail safe to defaults rather than crashing. **This is the pattern every new filterable page (Environments, Roles, Secrets, Providers) should reuse as-is** — it's schema-driven and page-agnostic already.

### 4.5 `src/config/runtime.ts`

Three constants: `apiBasePath = '/api'`, `defaultRefreshMs = null`, `liveRefreshChoicesMs = [5000, 15000, 30000, 60000]`. Minimal — no feature flags, no environment/tenant config, no runtime-injected API base override visible here (the Docker/nginx layer handles the actual `/api` proxy target at the infra level, per `Dockerfile`/`nginx.conf`/`docker-entrypoint.sh`, not in this file).

---

## 5. Relationship to `web/dashboard/prototype/` and `examples/mockup/`

- `web/dashboard/prototype/` is explicitly called out as **reference-only**: `prototype/README.md` states *"Reference-only visual prototype for GitHub issue #39 — not the shipping dashboard artifact."* The dashboard's own `README.md` confirms: *"Prototype HTML/JSX files live under `prototype/` for visual reference only — they are not part of the shipping build."*
- It is **not wired into the Vite build** (no imports from `src/` reference anything under `prototype/`) and is **explicitly excluded from ESLint** (`eslint.config.js`: `ignores: ['dist/', 'coverage/', 'prototype/**']`).
- **`prototype/` and `examples/mockup/` are near-duplicates but not identical.** A `diff -rq` shows every shared file differs in content (all `.jsx`/`.css`/the console `.html`), and there are structural differences:
  - `examples/mockup/` has `.thumbnail` and an `uploads/` directory (not present in `prototype/`).
  - `prototype/pages/` has a `sessions.jsx` page that **does not exist** in `examples/mockup/pages/` — i.e. the prototype had a dedicated Sessions page concept that was apparently dropped/merged in the newer mockup.
  - `prototype/` has its own `README.md` (not present in `examples/mockup/`).
  - This suggests `prototype/` is an **earlier iteration** of the same visual concept that `examples/mockup/` supersedes — teams evolving parity should treat `examples/mockup/` as the authoritative target, not `prototype/`, but `prototype/` may still contain useful historical context (e.g. why a standalone Sessions page was considered and where it went in the newer design).

---

## 6. Styling approach (current state only — see design-system agent for the mockup's token system)

- **`src/index.css`** is 7 lines total:
  ```css
  @layer theme, base, components, utilities, mantine;
  @import 'tailwindcss/theme.css' layer(theme);
  @import 'tailwindcss/utilities.css' layer(utilities);
  @import '@mantine/core/styles.css' layer(mantine);
  @import '@mantine/notifications/styles.css' layer(mantine);
  ```
  No custom CSS variables, no custom classes, no dark-mode block, no design tokens defined at the app level — everything is either a Mantine component prop/theme value or a Tailwind utility class.
- **Documented convention** (`CONTRIBUTING-styling.md`): *"Mantine for component styling; Tailwind for layout only."* Tailwind's preflight/base layer is deliberately **not imported** so it can't reset/clobber Mantine's own base styles; CSS layer ordering (`theme, base, components, utilities, mantine`) ensures Mantine wins conflicts.
- In practice: components use Mantine props (`gap`, `c="dimmed"`, `fw={500}`, `size="sm"`, color props like `color="red"`) for all "what does it look like" decisions, and a handful of raw Tailwind utility classes (e.g. `className="flex items-center gap-1"` in `AuditTable.tsx`'s `CorrelationIdCell`, `className="flex flex-col gap-4"` in the table wrapper) purely for flex/grid layout — exactly matching the documented convention with no violations spotted in the files read.
- **`MantineProvider theme={createTheme({})}`** in `main.tsx` is an **empty theme** — no custom color palette, spacing scale, radius, or typography overrides. All current UI is essentially **Mantine's stock default look** (light mode only, default blue-ish primary color, default fonts).
- **No dark mode, no density switch, no accent color** exist anywhere in the current app — this is the single biggest visual-system gap versus the mockup's `tweaks-panel.jsx` (theme/density/accent) and its `styles.css` (`oklch()`-based accent presets, `data-theme`/`data-density` attribute-driven theming). Building mockup parity will require either (a) populating the empty Mantine theme with real tokens + wiring a dark-mode/density mechanism, or (b) a larger styling-architecture decision — this is explicitly a design-system-agent concern, flagged here only as "current state = essentially unstyled/default Mantine."

---

## 7. Test suite conventions (`web/dashboard/tests/`)

Directory mirrors `src/` under `tests/` (not co-located `*.test.tsx` next to source):

```
tests/
  app/appshell.test.tsx            — full-router integration test of AppShell nav/breadcrumb/active-state
  components/*.test.tsx            — one file per shared dialog component
  features/audit/*.test.tsx|.ts    — 9 files: one per hook/behavior (events, filters, drawer, export, filters(pure), liveTail, readOnly, savedViews, useOperator) + a shared testUtils.ts
  features/sessions/*.test.tsx|.ts — 8 files: drawer, expansion, filtersUrl, groupTable, keys, refreshPreference, revoke, viewToggle
  features/users/*.test.tsx        — 8 files: delete, detail, list, notify-revalidate, register, roles-pathrules, secrets, sessions
  lib/*.test.ts                    — mutate, fetcher, filterState, mutation, preferences
  container-smoke.sh               — separate bash-based Docker smoke test (not a Vitest file) for the nginx/proxy container contract
```

Conventions observed:
- **Integration-style over unit-style**: most tests render the actual page/route component via `render()` + `createMemoryRouter`/`RouterProvider` + a real `MantineProvider` (and `Notifications` when toasts matter) rather than shallow-rendering; assertions use Testing Library queries (`getByRole`, `getByTestId`, `within(...)`) and `@testing-library/user-event` for interactions, not snapshot tests.
- **`fetch` is mocked directly** (`vi.mocked(fetch)`) rather than mocking the SWR hooks — tests exercise the real `fetcher`/`apiMutate`/`useValidatedSWR` stack end-to-end against a stubbed network layer. Audit tests build this out into a shared `testUtils.ts` (`installAuditFetchStub`, `jsonResponse`, `getFetchUrl`, `EVENTS_URL` constant).
- **`vi.mock('@mantine/hooks', ...)`** pattern to stub `useClipboard` deterministically (avoids real clipboard API in jsdom) — reused across multiple audit tests.
- **SWR test isolation**: tests wrap renders in `<SWRConfig value={{ provider: () => new Map(), dedupingInterval: 0 }}>` to get a fresh cache per test and disable request deduping/caching across test cases.
- **`data-testid` used sparingly and consistently** for state markers that don't have a natural accessible role/text (e.g. `breadcrumb`, `operator-identity`, `*-empty-state`, `*-error-state`, `client-active-session-count`) — new pages should follow the same `<feature>-<state>-state` naming convention for empty/error states so tests can target them predictably.
- **`vitest.setup.ts`** provides global jsdom shims every test file gets for free: `matchMedia`, `ResizeObserver`, and an in-memory `localStorage` polyfill (only installed if `localStorage` is undefined in the jsdom environment) — new tests don't need to re-mock these.
- Coverage gate (`vite.config.ts`): 70% statements / 50% branches, v8 provider, `passWithNoTests: true` (so a new feature with only partial test coverage won't hard-fail CI on an empty suite during early scaffolding, but the repo-wide threshold still applies at the full-suite level).
- `container-smoke.sh` is a separate, non-Vitest Docker-based check (skips gracefully if Docker isn't available) validating the *deployed* nginx container's static serving + `/api/*` proxy + `X-Forwarded-*` header passthrough — orthogonal to the unit/integration suite and not something new pages need to touch unless they change server/proxy behavior.

---

## 8. Summary: what a new mockup page should reuse vs. build

**Reuse as-is (no changes needed):**
- `lib/url/filterState.ts` (URL-synced filters)
- `lib/api/fetcher.ts` + `useValidatedSWR.ts` (validated GET)
- `lib/api/mutate.ts`'s `apiMutate` + `runMutation` (validated mutation + toast + revalidate) — **not** `lib/api/mutation.ts`, which is legacy
- `lib/storage/preferences.ts` (persisted UI prefs)
- `components/ConfirmDialog.tsx`, `TypedConfirmationDialog.tsx`, `OneTimeSecretDialog.tsx`, `CopyableId.tsx`
- Test conventions: mirrored `tests/features/<name>/` directory, `fetch`-level mocking, `SWRConfig` isolation wrapper, `<feature>-<state>-state` test-id naming

**Must be built from scratch for every missing mockup page (Overview, Environments, Roles-as-top-level-page, Secrets-as-top-level-page, Providers):**
- The route itself (`app/routes.tsx` entry + nav item in `AppShell.tsx`)
- The entire feature module (`api.ts`/`schemas.ts`/`filters.ts`/page component/`components/`) — none of these 5 pages have any code today; "Roles" and "Secrets" currently only exist as **tabs within the Users/client-detail feature**, scoped to a single client, not as standalone cross-client pages the mockup depicts
- Any visuals the mockup implies beyond Mantine's stock look (theme/density/accent, custom charts/graphs — note `recharts`/`@xyflow/react`/`dagre` are already installed as dependencies but unused, suggesting they were pre-provisioned for an Overview dashboard or an Environments/topology-style page)

**Partially reusable, needs generalizing:**
- `AppShell.tsx`'s nav array/route-label map is a flat, hardcoded 3-entry structure — extending to 7 entries is trivial, but there's no support for a breadcrumb trail (e.g. "Clients / Acme Corp") which the mockup's client-drill-in pattern likely needs.
- The `users/` feature's tab-based detail pattern (`ClientDetailRoute.tsx`) is a reasonable template for other detail drill-ins (e.g. an Environment or Provider detail page), but its Roles/Path-Rules/API-Keys/Credentials tabs are **client-scoped**, not directly reusable for the mockup's apparently-global Roles/Secrets pages without rearchitecting them as top-level, cross-client resources.
