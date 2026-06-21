# Research: Operator Dashboard Frontend Scaffold

**Feature**: 020-frontend-scaffold
**Date**: 2026-06-21

The SPA stack is **pinned by parent epic #16 §6** (React 19, TypeScript ~5.9, Vite 7, Mantine v8, Tailwind v4, SWR, Zod v4, React Router v7, ESLint 9, Prettier 3, Vitest 4, etc.). Selecting alternative libraries is **out of scope** (spec Assumptions). Research therefore resolves *how* to wire the pinned stack and the open implementation choices that the epic leaves to planning, not *which* libraries to use.

---

## R1 — Project location & CDN-prototype coexistence

**Decision**: Root the Vite project directly at `web/dashboard/`. Relocate the four existing CDN files (`AgentKeeper Console.html`, `app.jsx`, `data.js`, `styles.css`) into a new `web/dashboard/prototype/` subdirectory and exclude that directory from the Vite build, ESLint, and Prettier.

**Rationale**: Issue #33 says "stand up the production SPA project in `web/dashboard/`". A Vite project needs to own its root (`index.html`, `package.json`, `vite.config.ts`). Leaving loose `app.jsx`/`data.js` at the root would (a) risk ESLint flat-config picking them up and failing the lint gate, and (b) blur the FR-014 line between reference prototype and shipping artifact. Moving them one level into `prototype/` keeps the visual reference in-repo (still owned by #39) while making it structurally impossible to mistake for the build output.

**Alternatives considered**:
- *Keep prototype at root, ignore via tooling config* — rejected: fragile (every tool needs an ignore entry) and visually confusing.
- *Delete the prototype files* — rejected: they are the #39-tracked visual reference and FR-014 keeps them as a reference.
- *Nest the Vite app in `web/dashboard/app/`* — rejected: contradicts issue wording and complicates the container build context.

---

## R2 — Router: React Router v7 vs TanStack Router

**Decision**: React Router v7, used in declarative (component) mode with a `createBrowserRouter` route table.

**Rationale**: Epic #16 explicitly allows "React Router v7 (or TanStack Router)". For an empty 3-tab shell, React Router v7 is the smaller, more ubiquitous choice; its `useSearchParams` hook also directly backs the URL filter-state helper (R8), avoiding a second URL abstraction. TanStack Router's typed-route/loader strengths are unnecessary for empty placeholder routes and would add API surface the tabs don't yet need.

**Alternatives considered**:
- *TanStack Router* — viable but heavier API for no current benefit; defer unless a tab later needs typed search params + loaders.

---

## R3 — Data-fetch + validation boundary (SWR + Zod)

**Decision**: A single transport module `src/lib/api/`:
- A global `<SWRConfig>` with `revalidateOnFocus: true` and `revalidateOnReconnect: true` (FR-007).
- A `fetcher(url, schema)` that does `fetch` → `res.json()` → `schema.parse(json)`. On a `ZodError`: (1) raise a Mantine notification (FR-006), (2) `console.error` the **raw** payload + the Zod issues for diagnosis, (3) throw a typed `ValidationError` so SWR populates `error` and the component never receives unvalidated data.
- A `useValidatedSWR<T>(key, schema, options?)` hook exposing a per-call `refreshInterval` seam (FR-007) for Sessions/Audit live data; default no polling.

**Rationale**: One boundary = one place to guarantee FR-005/FR-006/FR-007 for every tab. Parsing at the fetcher (not in components) keeps Principle III's transport/presentation seam clean and guarantees components only ever see `z.infer<typeof schema>` typed data.

**Alternatives considered**:
- *TanStack Query* — not the epic-pinned choice (SWR is); rejected.
- *Validate inside each component/hook* — rejected: duplicates validation, invites divergence and silent-render bugs (violates FR-006).
- *`safeParse` + render fallback* — rejected for the boundary default: FR-006 requires a notification + log, so we surface as an error rather than silently degrade.

---

## R4 — Validation library

**Decision**: Zod v4 (epic-pinned). Each later tab defines its response schemas; the scaffold ships only the generic `useValidatedSWR<T>` plumbing plus a tiny example/health schema used by the boundary tests.

**Rationale**: Pinned by #16; integrates cleanly as the parse step in R3.

---

## R5 — Styling boundary: Mantine components + Tailwind layout-only

**Decision**: Mantine v8 provides all components and component styling. Tailwind v4 (via `@tailwindcss/vite`) provides layout utilities only. Disable Tailwind's **preflight/base reset** so it does not clobber Mantine's base styles, and order the CSS layers so Mantine wins style conflicts. Ship `CONTRIBUTING-styling.md` stating the rule (FR-013/FR-024).

**Rationale**: Tailwind preflight aggressively resets element styles and would fight Mantine's design tokens. Restricting Tailwind to layout (flex/grid/spacing) and disabling its reset gives utility-class layout ergonomics without two competing component-style systems — exactly the FR-013 convention.

**Alternatives considered**:
- *Tailwind with preflight on* — rejected: visual regressions against Mantine.
- *Mantine-only (no Tailwind)* — rejected: epic pins Tailwind v4 for layout ergonomics.
- *Tailwind for components too* — rejected: violates FR-013 and duplicates Mantine.

---

## R6 — Runtime API base-URL injection (no rebuild)

**Decision**: The SPA always calls **same-origin** `/api/*` (the SWR base path is `/api`). The container's `nginx.conf` reverse-proxies `location /api/ { proxy_pass $DASHBOARD_API_URL; }`. `docker-entrypoint.sh` resolves `DASHBOARD_API_URL` (default `http://dashboard-api:8084` when unset) and renders the nginx config at startup via `envsubst` before launching nginx. nginx forwards inbound `X-Forwarded-*` / operator-identity headers unchanged and does not synthesize them (FR-012).

**Rationale**: Same-origin `/api/*` + nginx upstream is the simplest way to satisfy FR-011 (runtime target, no rebuild) and FR-012 (header fidelity) without shipping environment knowledge into the JS bundle. Switching environments is a pod env change, not an image rebuild.

**Alternatives considered**:
- *Build-time `VITE_API_URL`* — rejected: baking the URL requires a rebuild per environment (violates FR-011).
- *Runtime `window.__ENV__` injected JS config* — rejected: adds a bootstrap file + a CORS surface; unnecessary because same-origin `/api` + proxy already removes the need for an absolute URL in the browser.

---

## R7 — localStorage operator-preference helpers

**Decision**: A `src/lib/storage/preferences.ts` module exposing typed `getPreference<T>(key, fallback)` / `setPreference<T>(key, value)` / `removePreference(key)` over JSON-serialized values, with namespaced keys (`ak-*`, e.g. `ak-sess-refresh`, `ak-saved-views`). All access is wrapped in try/catch: read/parse failures return the fallback; write failures (quota exceeded, `localStorage` unavailable in private mode) are caught and logged, never thrown (FR-009 graceful degradation; edge case "storage unavailable or full").

**Rationale**: A single guarded helper guarantees every tab persists preferences the same safe way and that storage faults never break the UI.

**Alternatives considered**:
- *Raw `localStorage` in components* — rejected: unguarded, easy to crash on quota/private-mode; duplicative.
- *IndexedDB* — rejected: overkill for small key/value preferences.

---

## R8 — URL filter-state ↔ query-param sync

**Decision**: A `src/lib/url/filterState.ts` helper layered on React Router `useSearchParams`: `serializeFilters(filters) → URLSearchParams` and `parseFilters(searchParams, schema) → filters`, plus a `useFilterState(schema, defaults)` hook returning `[filters, setFilters]` that reads from and writes to the URL. Empty/default values are omitted from the query string to keep shareable links clean; reading an absent param yields the default (round-trip fidelity per FR-008 / AC US3#1).

**Rationale**: Building on `useSearchParams` reuses the router's single source of URL truth (R2) and makes filter state shareable/bookmarkable by construction.

**Alternatives considered**:
- *Hand-rolled `history.pushState`* — rejected: re-implements what the router already owns; risks desync.
- *Store filters only in component state* — rejected: not shareable (violates FR-008).

---

## R9 — Test strategy & layout

**Decision**: Vitest 4 with `environment: 'jsdom'`, Testing Library + jest-dom + user-event. A `vitest.setup.ts` polyfills `window.matchMedia` and `ResizeObserver` (both required by Mantine in jsdom) and imports `@testing-library/jest-dom`. Coverage via `@vitest/coverage-v8`. Tests live under `web/dashboard/tests/` mirroring `src/` (co-location is acceptable; the contracts name the canonical files). Per-story specs: AppShell+routing (US1), fetch boundary valid/invalid (US2), URL-sync + storage round-trips (US3).

**Rationale**: jsdom + Testing Library is the epic-pinned stack and the standard for Mantine/React component testing; the polyfills are mandatory or Mantine throws in jsdom.

**Alternatives considered**:
- *Playwright/Cypress E2E for US1–US3* — rejected for the scaffold: heavier and overlaps the repo-level Testcontainers suite (#38); the container smoke (R11/US4) covers the real-serve path.

---

## R10 — Runtime version & package manager

**Decision**: Node.js 22 LTS as the build/test runtime; npm as the package manager with a committed `package-lock.json`.

**Rationale**: Node 22 is the current LTS aligned with Vite 7 / Vitest 4 support. The repo has no pre-existing JS package manager to match, so npm (the default, lockfile-reproducible, zero extra tooling) is the simplest choice satisfying SC-001's "clone, install, run" path.

**Alternatives considered**:
- *pnpm / yarn* — viable but add a tool dependency with no current benefit; rejected for simplicity (Principle II).

---

## R11 — Container image

**Decision**: Multi-stage `Dockerfile`: stage 1 `node:22-alpine` runs `npm ci && npm run build`; stage 2 `nginx:1.27-alpine` copies `dist/` to the web root plus `nginx.conf` + `docker-entrypoint.sh`. Run as non-root, listen on container port 8080, healthcheck on `/`.

**Rationale**: Multi-stage keeps the runtime image small (no Node/toolchain). Alpine nginx is the standard static-serve + reverse-proxy base. Non-root + 8080 matches hardened K8s deployment norms.

**Alternatives considered**:
- *Single-stage Node serving via `vite preview`* — rejected: `vite preview` is a dev/preview server, not a production static server, and gives no reverse-proxy.
- *Caddy/Traefik* — rejected: nginx is the conventional, well-understood choice and the epic references `nginx.conf` explicitly.

---

## R12 — User-visible validation-failure surface

**Decision**: `@mantine/notifications` (with `<Notifications />` mounted in `main.tsx`) is the channel for FR-006 user-visible validation-failure alerts; the raw payload goes to `console.error` for diagnosis.

**Rationale**: Mantine is already the component library; its notifications system is the idiomatic, accessible toast surface, avoiding a second notification dependency.

**Alternatives considered**:
- *Custom toast component* — rejected: reinvents Mantine notifications.
- *Only console logging* — rejected: FR-006 requires a **user-visible** notification, not just a log.

---

## Resolved unknowns

All Technical Context items are resolved; **no `NEEDS CLARIFICATION` remain**. The library set is epic-pinned; the wiring decisions above (R1–R12) cover project layout, routing, the validated fetch boundary, styling boundary, runtime config, helpers, testing, runtime/packaging, and the notification surface.
