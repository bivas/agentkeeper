# Contract: Frontend stack & SPA module layout

**Feature**: 011-operator-dashboard | **FRs**: FR-020..FR-029, FR-040..FR-089, FR-150..FR-155
**Project location**: `web/dashboard/`

This contract pins the SPA's dependency set, project layout, build commands, runtime conventions, and test surface. It is the source of truth for the LLD-stage stack pinning intent (FR-020..FR-022).

---

## 1. Dependency set (pinned versions)

### 1.1 Build / runtime

| Package | Version | Purpose |
|---------|---------|---------|
| `vite` | `^7.0.0` | Build + dev server (FR-022) |
| `@vitejs/plugin-react` | `^5.0.0` | React fast-refresh + SWC |
| `@tailwindcss/vite` | `^4.0.0` | Tailwind v4 plugin (no PostCSS needed) |
| `react` | `^19.0.0` | UI runtime (FR-020) |
| `react-dom` | `^19.0.0` | DOM renderer |
| `typescript` | `~5.9.0` | Type system (FR-020) |

### 1.2 UI

| Package | Version | Purpose |
|---------|---------|---------|
| `@mantine/core` | `^8.0.0` | Component library (FR-020) |
| `@mantine/hooks` | `^8.0.0` | Custom hooks |
| `@mantine/dates` | `^8.0.0` | Date pickers (audit time-range filter) |
| `@mantine/notifications` | `^8.0.0` | Toast notifications |
| `@mantine/modals` | `^8.0.0` | Confirmation modals |
| `@mantine/form` | `^8.0.0` | Form state (used in three forms; avoids a second form library) |
| `tailwindcss` | `^4.0.0` | Utility CSS (FR-020) |
| `@tailwindcss/postcss` | `^4.0.0` | PostCSS bridge for legacy editors |
| `@tabler/icons-react` | `^3.0.0` | Icon set |

### 1.3 App layer

| Package | Version | Purpose |
|---------|---------|---------|
| `react-router-dom` | `^7.0.0` | Routing (FR-025) |
| `swr` | `^2.3.0` | Data fetching with focus/reconnect revalidation (FR-027) |
| `zod` | `^4.0.0` | Runtime payload validation (FR-029) |
| `dayjs` | `^1.11.0` | Date handling (lighter than date-fns; matches Mantine v8 datepicker dep) |

### 1.4 Test / lint / format

| Package | Version | Purpose |
|---------|---------|---------|
| `vitest` | `^4.0.0` | Test runner (FR-021) |
| `@vitest/coverage-v8` | `^4.0.0` | Coverage provider |
| `jsdom` | `^25.0.0` | DOM emulation |
| `@testing-library/react` | `^16.0.0` | React component testing |
| `@testing-library/jest-dom` | `^6.0.0` | Custom matchers |
| `@testing-library/user-event` | `^14.0.0` | Realistic user events |
| `eslint` | `^9.0.0` | Linter (FR-022) |
| `typescript-eslint` | `^8.0.0` | TS-aware ESLint plugin |
| `eslint-plugin-react-hooks` | `^5.0.0` | Rules-of-hooks |
| `eslint-plugin-react-refresh` | `^0.4.0` | HMR safety |
| `prettier` | `^3.0.0` | Formatter (FR-022) |

### 1.5 PRD §3.3 visualisation / interaction packages

The PRD §3.3 (FR-020) wording is **"MUST use this exact stack"** — it
is normative for v1 unless the board explicitly waives a package via a
tracked PRD amendment. The packages below have no v1 FR caller in the
spec body (FR-030..FR-089) but are still installed up-front so the
LLD-1 cycle does not need to revisit `package.json` later and so the
PRD's "exact stack" wording is satisfied byte-for-byte. They sit idle
in v1 (no `import` statements added on first land) and the v1 build
size budget remains within the FR-022 / SC-009 envelope because Vite
tree-shakes unused exports out of the production bundle.

| Package | Version | PRD §3.3 surface (future caller) |
|---------|---------|----------------------------------|
| `framer-motion` | `^11.0.0` | Animation primitives (drawer transitions, hover affordances) |
| `recharts` | `^2.13.0` | Charts (audit-volume over time, sessions histogram) |
| `@xyflow/react` | `^12.0.0` | Flow diagrams (path-rule graph, role inheritance) |
| `dagre` | `^0.8.5` | Graph layout engine for `@xyflow/react` |
| `@dnd-kit/core` | `^6.1.0` | Drag-and-drop core (saved-view re-ordering, table column drag) |
| `@dnd-kit/sortable` | `^8.0.0` | Sortable preset for `@dnd-kit/core` |
| `@dnd-kit/utilities` | `^3.2.0` | Helper utilities for `@dnd-kit/core` |
| `react-markdown` | `^9.0.0` | Markdown renderer (audit-event detail rich text, runbook links) |
| `remark-gfm` | `^4.0.0` | GitHub-flavoured-markdown plugin for `react-markdown` |

The first feature that introduces an `import` from any of these
packages is responsible for adding the corresponding Vitest test (no
free-rider exemption — Constitution Principle I still applies). Until
then, the dependency tree carries them transitively but the bundle
ships them only when imported.

---

## 2. Project layout

```
web/dashboard/
├── .gitignore
├── .nvmrc                         # node 22
├── package.json
├── package-lock.json
├── tsconfig.json
├── tsconfig.node.json
├── vite.config.ts
├── vitest.config.ts
├── eslint.config.mjs              # ESLint 9 flat config
├── prettier.config.cjs
├── index.html
├── public/
│   └── favicon.svg
├── Dockerfile                     # multi-stage: node 22 build → nginx:alpine serve
├── nginx.conf.template
├── docker-entrypoint.sh
├── README.md
└── src/
    ├── main.tsx                   # ReactDOM.createRoot entry
    ├── App.tsx                    # router + Mantine provider
    ├── theme.ts                   # Mantine theme tokens
    ├── routes.tsx                 # React Router 7 route table
    ├── api/
    │   ├── client.ts              # SWR fetcher + Zod parse boundary
    │   ├── schemas.ts             # all Zod schemas (single file, audited)
    │   ├── users.ts               # SWR keys + mutators for /api/users/*
    │   ├── sessions.ts
    │   ├── audit.ts
    │   └── me.ts
    ├── lib/
    │   ├── url-state.ts           # URL <-> filter sync (useSearchParams wrapper)
    │   ├── saved-views.ts         # localStorage saved-view CRUD
    │   ├── prefs.ts               # localStorage UI preferences
    │   ├── time-range.ts          # time_range parsing/formatting
    │   ├── csv.ts                 # client-side CSV trigger (server emits the bytes)
    │   └── confirm.ts             # typed-confirmation hook
    ├── types/
    │   └── api.ts                 # TS types mirroring contracts/dashboard-api.md
    ├── components/
    │   ├── AppShell.tsx           # Mantine AppShell + nav
    │   ├── HeaderBar.tsx          # operator name + dev-mode badge
    │   ├── TabsNav.tsx            # Users / Sessions / Audit
    │   ├── EmptyState.tsx
    │   ├── ErrorBoundary.tsx
    │   ├── LoadingOverlay.tsx
    │   ├── TypedConfirmModal.tsx  # FR-039, FR-040
    │   ├── OneTimeSecretModal.tsx # FR-037, FR-038, FR-108
    │   └── PaginationFooter.tsx
    └── features/
        ├── users/
        │   ├── UsersPage.tsx
        │   ├── UsersTable.tsx
        │   ├── ClientDetailDrawer.tsx
        │   ├── RegisterClientModal.tsx
        │   ├── DeleteClientModal.tsx
        │   ├── AssignRoleModal.tsx
        │   ├── GrantPathRuleModal.tsx
        │   ├── CreateAPIKeyModal.tsx
        │   ├── CreateCredentialModal.tsx
        │   └── tests/...
        ├── sessions/
        │   ├── SessionsPage.tsx
        │   ├── SessionGroup.tsx
        │   ├── SessionRow.tsx
        │   └── tests/...
        └── audit/
            ├── AuditPage.tsx
            ├── AuditFilterBar.tsx
            ├── AuditTable.tsx
            ├── AuditEventDrawer.tsx
            ├── ExportButton.tsx
            ├── SavedViews.tsx
            └── tests/...
```

---

## 3. Build / dev commands

```bash
# Install
npm ci

# Dev server (proxies /api/* to dashboard-api at :8083)
npm run dev          # vite (HMR)

# Build (outputs dist/)
npm run build        # tsc -b && vite build

# Preview (locally)
npm run preview      # vite preview

# Lint / format / typecheck
npm run lint         # eslint .
npm run format       # prettier --write .
npm run typecheck    # tsc --noEmit

# Test
npm run test         # vitest run
npm run watch-test    # vitest
npm run coverage-test # vitest run --coverage
```

`Makefile` adds the three FR-156-mandated targets plus a helper
`dashboard-install` so the install step is named once and chained as
a prerequisite (`dashboard-install` is a non-FR-156 helper — it is
not exposed by FR-156 but does not violate it):

```
.PHONY: dashboard-install dashboard-build dashboard-test dashboard-lint

dashboard-install:
	cd web/dashboard && npm ci

dashboard-build: dashboard-install
	cd web/dashboard && npm run build

dashboard-test: dashboard-install
	cd web/dashboard && npm run coverage-test

dashboard-lint: dashboard-install
	cd web/dashboard && npm run lint && npm run typecheck
```

`make test` (the existing umbrella target) gains `dashboard-test` as a dependency. `make lint` gains `dashboard-lint`. The three FR-156 names (`dashboard-build`, `dashboard-lint`, `dashboard-test`) are the single canonical Make-target surface for the SPA — no `web-*` aliases.

---

## 4. Runtime conventions

### 4.1 Data fetching (SWR + Zod)

```ts
// src/api/users.ts
export const useUserList = (filters: UserFilters) =>
  useSWR(buildKey('/api/users', filters), buildFetcher(ClientListResponseSchema));
```

`buildFetcher` is a single helper that:
1. Calls `fetch(url)`.
2. On non-2xx, parses the error envelope and throws a `DashboardError` with `error` (sentinel) and `message`.
3. On 2xx, parses the body via the supplied Zod schema. Parse failure → throws `DashboardError("schema_mismatch", err.message)` and the SWR cache holds `error`.

The `DashboardError` boundary in `<ErrorBoundary>` surfaces a Mantine notification with the human-friendly message; the raw payload is logged to the browser console (FR-029).

### 4.2 URL state (FR-026, FR-072)

The Audit and Sessions tabs sync filter state to the URL via `useSearchParams`. Refresh / share-URL preserves the filter set. Out-of-band fields (saved-view dropdown selection) live in component-local state, not URL.

### 4.3 Live polling (FR-027, FR-051, FR-053, FR-079, FR-082)

The two tabs poll at different cadences and are configured
independently — there is **no shared `live_polling_interval_seconds`
field**:

- **Sessions tab** (FR-053): SWR `refreshInterval` is sourced from
  `prefs.sessions_polling_interval_seconds`. Default: **15 s**.
  Operator-selectable via the tab toolbar from
  `5 s / 15 s / 30 s / 60 s / manual`. The selection persists in
  the per-operator prefs blob (see `data-model.md` §3.2) so it is
  preserved across visits.
- **Audit tab live tail** (FR-079, FR-082): when the operator
  toggles Live Tail on, SWR `refreshInterval` is set to
  `prefs.audit_live_tail_interval_seconds`. Default: **2 s**. The
  tail auto-disables after `prefs.audit_live_tail_auto_disable_seconds`
  (default 600 s = 10 min) of continuous operation and the toggle
  flips off; the operator may re-enable it manually.

Polling is paused when the document is hidden (`visibilitychange`
listener — already SWR default).

### 4.4 One-time secret display (FR-037, FR-038, FR-108)

The `OneTimeSecretModal` component:

1. Receives the secret value as a prop ONCE (via the Create-flow handler's success path).
2. Stores it in a `useRef` (NOT `useState` — keeps it out of React's snapshot fiber pickle for replays).
3. Provides Copy + Reveal/Hide controls.
4. On `onClose`: drops the ref (`ref.current = ""`), then unmounts.

The component is structurally incapable of leaving the value in the React element tree across renders.

### 4.5 Typed confirmation (FR-039, FR-040)

The `TypedConfirmModal` requires the operator to type the target's display name (or "REVOKE ALL <client-name>") to enable the destructive button. Implemented via a controlled `<TextInput>` + a derived `disabled = typed !== expected` Boolean. Catching test asserts that a single typo keeps the button disabled.

### 4.6 Notifications (FR-150)

The notification system is `@mantine/notifications`. Wired at the App root with the standard `<Notifications />` portal. All API errors (caught by SWR or by mutator wrappers) surface a notification with:

- `title` = sentinel-derived ("Backend unavailable", "Schema mismatch", "Permission denied", etc.)
- `message` = the API error envelope `message` field, redacted to ≤200 chars.

### 4.7 Operator-attribution badge

The header (`HeaderBar.tsx`) renders the operator's display name + email + a "DEV" badge if the BFF is running in dev mode. The dev-mode badge is sourced from `GET /api/me` (the BFF includes a `mode: "dev"` field when applicable — additive optional field, schema-tolerant).

---

## 5. nginx static-asset container

### 5.1 Dockerfile (multi-stage)

```dockerfile
# Stage 1 — build
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# Stage 2 — serve
FROM nginx:alpine
COPY --from=build /app/dist /usr/share/nginx/html
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY docker-entrypoint.sh /docker-entrypoint.d/40-dashboard-envsubst.sh
RUN chmod +x /docker-entrypoint.d/40-dashboard-envsubst.sh
EXPOSE 80
```

The official `nginx:alpine` image already runs `envsubst` on `/etc/nginx/templates/*.template` files and writes them to `/etc/nginx/conf.d/`. Our `docker-entrypoint.sh` is a thin pre-flight that asserts `DASHBOARD_API_BASE_URL` is set before nginx starts.

### 5.2 nginx.conf.template

(Full contents in `research.md` §R6.)

### 5.3 Container env vars

| Var | Required | Default | Source |
|-----|----------|---------|--------|
| `DASHBOARD_API_BASE_URL` | YES | none | Kustomize ConfigMap (e.g. `http://dashboard-api:8083`) |

### 5.4 Image tag

`agentkeeper/dashboard-static:<version>`. Built by `Makefile` target `image-dashboard-static`.

---

## 6. Test surface (FR-154)

### 6.1 Coverage gate (FR-155)

`vitest.config.ts`:

```ts
test: {
  globals: true,
  environment: 'jsdom',
  coverage: {
    provider: 'v8',
    reportsDirectory: 'coverage',
    thresholds: {
      lines: 70,
      functions: 70,
      branches: 60,
      statements: 70,
    },
  },
  setupFiles: ['./src/test-setup.ts'],
}
```

70 % line / function / statement; 60 % branch (branch coverage is harder to push without contrived tests). The threshold is the floor; the catching test set in §6.2 will likely push actual coverage higher.

### 6.2 Catching tests (FR-154)

| Area | Test file | Catches |
|------|-----------|---------|
| Fetcher boundary | `src/api/client.test.ts` | Schema parse pass + parse fail; 4xx error envelope handling; 5xx; 401 routing |
| URL filter sync | `src/lib/url-state.test.ts` | Bidirectional sync; refresh-survives; corrupt URL → defaults |
| Saved views | `src/lib/saved-views.test.ts` | Save/list/apply/rename/delete; per-operator scoping; corrupt-localStorage graceful degrade |
| Time range | `src/lib/time-range.test.ts` | Parse `1h` `6h` `24h` `7d`; `from`/`to` round-trip; 7-day cap rejection |
| Typed-confirm modal | `src/components/TypedConfirmModal.test.tsx` | Disabled until exact match; typo keeps disabled; clear field re-disables |
| One-time secret | `src/components/OneTimeSecretModal.test.tsx` | Done gated on checkbox; ref dropped on close (no value in subsequent renders) |
| Sessions grouping | `src/features/sessions/SessionGroup.test.tsx` | Collapsed by client; expand toggles; "no sessions" empty state |
| Audit table | `src/features/audit/AuditTable.test.tsx` | Render rows; click row → drawer; query duration label visible |
| Pagination | `src/components/PaginationFooter.test.tsx` | Cursor advance/retreat; hide when only one page |

### 6.3 Test setup

```ts
// src/test-setup.ts
import '@testing-library/jest-dom/vitest';
import { afterEach } from 'vitest';
import { cleanup } from '@testing-library/react';
afterEach(() => cleanup());
```

---

## 7. Constitution alignment

- **Principle I (Test-First Delivery)** — every feature has at least one Vitest catching test (§6); coverage gate enforced by Vitest config.
- **Principle II (Simple Design)** — no state-management library and no second form library; URL is the canonical filter store. PRD §3.3 visualisation / interaction packages (Framer Motion, Recharts, `@xyflow/react`, dagre, `@dnd-kit/*`, `react-markdown`, `remark-gfm`) are installed up front per FR-020's "MUST use this exact stack" wording but carry no v1 import sites; Vite tree-shaking keeps the v1 bundle within the FR-022 / SC-009 envelope.
- **Principle III (Explicit Layer Boundaries)** — `api/` is the network boundary; `lib/` is pure logic; `features/` is feature-scoped; `components/` is shared dumb components. No cross-feature imports.
- **Principle IV (Interface-Driven)** — Zod schemas + TS types are the boundary contracts; SWR mocks (via Mock Service Worker if needed in v2) are interface-substitutable.
- **Principle V (Security)** — one-time secret display is structurally bounded to a `useRef`; FR-108 redaction is enforced at the BFF, not the SPA, so the SPA's only secret-handling surface is the one-time-display path.
