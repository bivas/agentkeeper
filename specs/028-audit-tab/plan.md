# Implementation Plan: Operator Dashboard — Audit Tab (Log Viewer, Live Tail, Export, Saved Views)

**Branch**: `028-audit-tab` | **Date**: 2026-07-01 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/028-audit-tab/spec.md`

**Source issue**: GitHub #36 (parent epic #16, chunk 7.7) — PRD ref FR-070–089; acceptance AC-11/12/13. Depends on #33 (frontend scaffold, merged as `specs/020-frontend-scaffold`) and #29 (BFF Audit endpoints, merged as `specs/025-bff-audit`). Runs in parallel with the Users tab (#34) and Sessions tab (#35).

## Summary

Build the Operator Dashboard's **Audit tab** — the operator-facing investigation surface over the audit log — **inside the already-shipped SPA scaffold** (`web/dashboard/`, feature 020). The tab is a pure presentation layer: it holds no data of its own and reads through the already-delivered **BFF audit endpoints** (feature 025): `GET /api/audit/events` (11 structured filters, cursor pagination, `after_id` live-tail cursor, `elapsed_ms`) and `GET /api/audit/events/export` (streaming CSV/JSONL).

Technical approach (see [research.md](./research.md)): a self-contained **`src/features/audit/` module** wired into the existing `AuditRoute` placeholder. It reuses the scaffold's three seams verbatim — the **validated fetch boundary** (`src/lib/api/fetcher.ts` + `useValidatedSWR`), the **URL filter-state sync** helper (`src/lib/url/filterState.ts`), and the **localStorage preference** helper (`src/lib/storage/preferences.ts`) — plus already-installed libraries (Mantine v8 `Drawer`/`Table`/dates, SWR incl. `useSWRInfinite`, Zod v4 schemas at the boundary, Day.js for time math, `@mantine/hooks` `useClipboard`, `@mantine/notifications`). **No new dependencies** are added; all realizations named in the spec's Assumptions (the two `/api/audit/*` routes, the `after_id` cursor, `(timestamp DESC, id DESC)` ordering, `localStorage` keyed by operator identity, Mantine notifications) are pinned by the scaffold + BFF and are settled here.

Six capabilities map to the five user stories: (US1) filtered, cursor-paged results table with full URL round-trip and a 24h-default / 7-day-cap time range; (US2) event drawer with flattened key/value + metadata, Copy-JSON, and group-by-correlation-id; (US3) forward `after_id` live tail (~2s poll, prepend, dedupe-by-id, 10-minute auto-off); (US4) streaming CSV/JSONL export via native anchor-download with a client-side 7-day block and the `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` filename; (US5) operator-scoped, browser-local saved views (save/apply/rename/delete).

This is a **frontend (TypeScript/React/Vite) feature, not a Go service.** The repository constitution is Go-centric; the Constitution Check below maps each principle to its frontend equivalent and records the one bounded, precedent-following deviation (the Testcontainers system-test clause), exactly as feature 020 did.

## Technical Context

**Language/Version**: TypeScript ~5.9 (strict), React 19; Node.js 22 LTS build/test runtime; ES2022 browser bundle. (Pinned by the scaffold — not a free choice.)

**Primary Dependencies** (all already installed by the scaffold — **zero new deps**, spec Assumptions "Concrete stack"):
- **UI**: Mantine v8 (`@mantine/core` `Drawer`, `Table`/`ScrollArea`, `Badge`, `Tooltip`, `Menu`, `Select`, `TextInput`, `Loader`; `@mantine/dates` for the time-range control; `@mantine/hooks` `useClipboard`; `@mantine/notifications` for confirmations/errors), `@tabler/icons-react`. Tailwind v4 for **layout only** (per `CONTRIBUTING-styling.md`).
- **Data/validation**: SWR (`useSWR` via the scaffold's `useValidatedSWR`; `useSWRInfinite` from `swr/infinite` for cursor pagination), Zod v4 (schemas at the fetch boundary), Day.js (time-range math, filename timestamp).
- **Routing / URL**: React Router v7 `useSearchParams` (via the scaffold `useFilterState` helper).
- **Tooling**: ESLint 9 + Prettier 3; Vitest 4 + jsdom + Testing Library + user-event + jest-dom + `@vitest/coverage-v8`.

**Storage**: No database, no server-side persistence. Client-side only — **URL query string** for shareable filter state; **`localStorage`** (namespaced `ak-*`, operator-scoped) for saved views. All audit data lives in `client-auditor` and is read via the BFF.

**Testing**: Vitest 4 (jsdom) + Testing Library + user-event; `vitest.setup.ts` already polyfills `matchMedia`/`ResizeObserver` (Mantine). Network is stubbed at `fetch`; SWR cache is reset per test. Per-user-story component/integration specs (see Constitution Check for the Testcontainers deviation).

**Target Platform**: Evergreen browsers (SPA). Served by the scaffold's nginx image, same-origin `/api/*` proxied to `dashboard-api:8084`. No new runtime artifact — the tab ships inside the existing dashboard image.

**Project Type**: Web frontend (single-page application). Additions live under `web/dashboard/src/features/audit/`; the only edit outside that folder is replacing the empty `src/routes/AuditRoute.tsx` placeholder. Backend services and sibling tabs (#34/#35) are untouched.

**Performance Goals**: Not a compute hot path. Targets follow the spec success criteria: reach a filtered view in <15s (SC-001); live-tail new events surface within ~2s (SC-004); paging advances a page (50 events) per request with no dup/skip (SC-003); export streams (no client-side buffering of the full set) so very large exports start immediately (US4 / SC-005). No new p95/throughput budget beyond the BFF's.

**Constraints**:
- **Read-only** (FR-015): only `GET /api/audit/*`; the sole writes are to the operator's own `localStorage`.
- **Structured-filter only** (FR-002): exactly 11 field filters, **no** free-text/full-text input.
- **7-day cap enforced client-side** (FR-003/FR-011): ranges > 7 days are blocked before any query or export; the BFF `window_too_large` relay is a backstop, not the primary gate.
- **Streaming export** (FR-011): export uses native browser download (anchor `href` navigation), never a `fetch → Blob` buffer, to preserve backend streaming and honor the client filename.
- **No silent failure** (constitution V / FR-013/FR-014): validation failures, load failures, and clipboard failures all surface a Mantine notification and/or a retry-able error state; unvalidated responses are never rendered (scaffold boundary).
- **Deep-link robustness** (FR-004): unknown/malformed URL filter values degrade gracefully (ignored per-field) instead of crashing.

**Scale/Scope**: One feature module: ~5 Zod schemas, 4 hooks (`useAuditEvents` infinite, `useLiveTail`, `useOperator`, `useSavedViews`), ~6 components (Filters, Table, EventDrawer, Toolbar, SavedViewsBar, shared state views), 1 export helper, 1 filters/time-range helper. Fixed page size 50; 11 filters; 2 export formats; live-tail interval 2s / auto-off 10 min. One placeholder file edited; no backend, no DB, no new deps.

**Upstream dependencies (provided, not built here)**:
- **Scaffold #33 (020)** — `AppShell`/router with the `/audit` route, `useValidatedSWR` + `fetcher` (SWR+Zod boundary), `useFilterState`/`serializeFilters`/`parseFilters` (URL sync), `getPreference`/`setPreference`/`removePreference` (localStorage), `@mantine/notifications` surface, `src/config/runtime.ts` (`apiBasePath='/api'`, `liveRefreshChoicesMs`), nginx `/api/*` proxy.
- **BFF audit #29 (025)** — `GET /api/audit/events` and `GET /api/audit/events/export` (thin fan-out to `client-auditor` 016/017). Canonical param/response shapes are consumed as-is (see [contracts/audit-api-consumption.md](./contracts/audit-api-consumption.md)).
- **BFF meta/identity #30 (022)** — `GET /api/me` → `{ name, email }`, used to scope saved views per operator (spec Assumptions "Operator identity for scoping").

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design. Constitution v1.0.0.*

The constitution (`.specify/memory/constitution.md` v1.0.0) targets the Go microservice fleet. This feature is a **TypeScript/React SPA tab**, so several **Technical Standards** clauses (Go language, `cobra`, `viper`, `zap`, `golangci-lint`, `gofmt`/`goimports`, the `make build/test/test-system/vulncheck` set) are **Go-runtime-specific and do not literally apply**; they are mapped to the scaffold's frontend-toolchain equivalents, which are **pinned by epic #16 and delivered by feature 020** (not free choices). The five **Core Principles** are technology-agnostic and DO apply. This mirrors the accepted framing of the merged scaffold plan (`specs/020-frontend-scaffold/plan.md`).

**Justified, bounded deviation (C1) — same as 020.** One clause of **Principle I** ("every user story MUST have a system test that exercises the story end-to-end **with Testcontainers using realistic runtime dependencies**") assumes a Go/JVM server process with real backing services. This tab ships **no server process**; its runtime dependency is the BFF, which is exercised by 025's own Go system tests. The bounded frontend equivalent is: **per-user-story Vitest + Testing-Library integration tests** driving the tab against stubbed BFF responses (valid, empty, error, paged, live-tail, export-trigger, saved-views round-trip). The **full-stack** dashboard-against-live-BFF integration suite remains owned by the epic's integration effort (#38 / epic #16 wave), out of scope here. Recorded in **Complexity Tracking**.

| Principle | Status | Application to this feature |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS (adapted — bounded deviation C1) | TDD holds: a Vitest spec is authored before each unit it covers — filter↔URL round-trip incl. bad-value degradation (US1), cursor pagination no-dup/no-skip (US1), event-drawer flatten + Copy-JSON + group-by-cid (US2), live-tail prepend/dedupe/auto-off with fake timers (US3), export filename + 7-day block + streaming-anchor trigger (US4), saved-views CRUD + operator scoping + storage degradation (US5), and shared loading/empty/error states (FR-013). **Bounded deviation (C1):** the Testcontainers "realistic runtime dependencies" mechanism is replaced by fetch-stubbed integration tests per story; full-stack e2e deferred to the epic integration effort. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Simplest shippable design: one feature module reusing the three existing seams + already-installed libs. No new dependency, no state-management framework, no custom router, no client-side data store, no re-implemented fetch/validation. `useSWRInfinite` (already in `swr`) is used for cursor paging instead of hand-rolling a pager. Production-grade: strict TS, Zod-validated boundary, explicit error/empty/retry states, read-only guarantee. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Clear seams preserved: **transport** = the shared `fetcher`/`useValidatedSWR` (+ `useSWRInfinite` reusing that fetcher) — components never call `fetch` directly (export's anchor-download is the one deliberate, documented exception, as it is a browser navigation, not a data read); **domain** = `features/audit/schemas.ts` (Zod) + `filters.ts` (time-range resolution/validation); **presentation** = `features/audit/components/*`; **persistence** = the `preferences` helper for saved views. Business rules (7-day cap, cursor chaining, dedupe) live in hooks/helpers, not in JSX. |
| **IV. Interface-Driven Composition** | ✅ PASS | Narrow, reuse-justified seams only: `useAuditEvents`, `useLiveTail`, `useOperator`, `useSavedViews` hooks + a `triggerExport` helper are the tab's public surface; each wraps one concern. No speculative abstraction — schemas/hooks are specific to this tab; the generic plumbing stays in `src/lib`. |
| **V. Security, Errors, and Observability** | ✅ PASS (adapted) | **Security**: read-only over `/api/audit/*`; operator identity from `/api/me` is used only to namespace local storage (never trusted for authz — the BFF/mesh owns that); no secrets in the bundle; saved views never leave the browser. **Errors**: no silent failure — Zod failures notify + log + surface as SWR error (scaffold boundary); query/page/tail failures render a retry-able error state; clipboard-unavailable surfaces a clear failure; the 7-day cap blocks with a message (never a silent no-op). **Observability**: browser-side structured `console` + user-visible Mantine notifications; the BFF/auditor emit the spans/metrics for the request path. In-browser OTel/RUM is **not** pinned by epic #16 and adding it now would be speculative (Principle II) — deferred, consistent with 020. |

**Result: Constitution Check PASSES (initial).** The only deviations are (a) Go-runtime-specific Technical Standards that cannot apply to a TS SPA and (b) the single bounded Principle-I Testcontainers clause substituted with per-story fetch-stubbed integration tests and deferred (full-stack) to the epic integration effort — the precedent set and accepted by feature 020. See **Complexity Tracking**.

## Project Structure

### Documentation (this feature)

```text
specs/028-audit-tab/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Feature specification (input)
├── research.md          # Phase 0 — design decisions (R1–R12)
├── data-model.md        # Phase 1 — client-side type/state shapes + Zod mapping
├── quickstart.md        # Phase 1 — reviewer validation walkthrough (→ SC-001…008)
├── contracts/
│   ├── audit-api-consumption.md   # what this tab sends/expects from /api/audit/* (client view)
│   └── url-contract.md            # the 11-filter ↔ URL query-param deep-link contract this tab exposes
├── checklists/
│   └── requirements.md            # (pre-existing) spec quality checklist
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by this command)
```

### Source Code (repository root)

Additions live under `web/dashboard/src/features/audit/`. The **only** file changed outside that module is the empty `src/routes/AuditRoute.tsx` placeholder (now renders the tab). Sibling tabs (#34/#35), `src/lib/*`, `src/app/*`, and all backend services are untouched.

```text
web/dashboard/
├── src/
│   ├── routes/
│   │   └── AuditRoute.tsx                 # MODIFIED — renders <AuditPage/> (was an empty placeholder)
│   └── features/
│       └── audit/                         # NEW — self-contained Audit tab module
│           ├── AuditPage.tsx              # composes filters + toolbar + saved-views + table + drawer; owns states
│           ├── schemas.ts                 # Zod: AuditEvent, AuditEventsResponse, Operator (/api/me), AuditFilter, SavedView
│           ├── filters.ts                 # AuditFilter defaults; time-range presets ↔ start/end (RFC3339); 7-day validation
│           ├── api.ts                     # buildEventsKey(filters,cursor|after_id); buildExportUrl(filters,format)
│           ├── export.ts                  # triggerExport(filters,format): 7-day guard + audit-<ts>-<fmt>.<ext> anchor download
│           ├── hooks/
│           │   ├── useAuditEvents.ts      # useSWRInfinite over the shared validated fetcher (cursor paging, count/elapsed)
│           │   ├── useLiveTail.ts         # forward after_id poller: ~2s, prepend, dedupe-by-id, 10-min auto-off
│           │   ├── useOperator.ts         # GET /api/me via useValidatedSWR (saved-view scope key)
│           │   └── useSavedViews.ts       # operator-scoped localStorage CRUD via preferences helper
│           └── components/
│               ├── AuditFilters.tsx       # 11 structured filters incl. Mantine time-range; no free-text (FR-002)
│               ├── AuditTable.tsx         # results columns, relative-time tooltip, result badge, copy-cid
│               ├── AuditEventDrawer.tsx   # Mantine Drawer: flattened kv + metadata, Copy JSON, Group-by-correlation-id
│               ├── AuditToolbar.tsx       # result count + elapsed_ms, live-tail toggle, export (CSV/JSONL) menu
│               ├── SavedViewsBar.tsx      # save / apply / rename / delete named views
│               └── states.tsx             # shared Loading / Empty / Error(retry) presenters (FR-013)
└── tests/
    └── features/audit/                    # NEW — per-user-story Vitest specs (mirrors tests/ layout from 020)
        ├── filters.test.ts               # US1: 11-filter ↔ URL round-trip; 24h default; 7-day reject; bad-value degrade
        ├── auditEvents.test.tsx          # US1: table columns; cursor paging no dup/skip; count+elapsed; empty/error states
        ├── eventDrawer.test.tsx          # US2: flatten + metadata; Copy JSON; group-by-cid re-query
        ├── liveTail.test.tsx             # US3: prepend + dedupe; filters preserved; 10-min auto-off + re-enable (fake timers)
        ├── export.test.ts                # US4: filename pattern; 7-day block; anchor-download trigger for both formats
        └── savedViews.test.tsx           # US5: CRUD round-trip; operator scoping; storage-unavailable degradation
```

**Structure Decision**: The tab is a **self-contained feature module** at `web/dashboard/src/features/audit/`, wired in through the existing `src/routes/AuditRoute.tsx` route entry (which becomes a thin wrapper rendering `<AuditPage/>`). This keeps the scaffold's router table (`src/app/routes.tsx`) and the three shared `src/lib` seams **unchanged**, and it stays fully isolated from the concurrently-authored Users (#34) and Sessions (#35) tabs — the only cross-tab coupling is the **URL deep-link contract** ([contracts/url-contract.md](./contracts/url-contract.md)), which those tabs target without any code dependency. Tests follow feature 020's `tests/` layout (grouped per user story). The `features/` directory is a new, additive convention that does not conflict with anything the scaffold shipped.

## Complexity Tracking

> The only "violations" are (1) Go-runtime-specific **Technical Standards** that cannot apply to a TypeScript SPA and (2) the **bounded deviation (C1)** from the Testcontainers system-test clause of **Core Principle I** — the exact precedent accepted for feature 020. The toolchain is pinned by epic #16 and delivered by the scaffold, so these are inherited constraints, not free choices.

| Constitution clause | Why it does not apply literally here | Frontend equivalent adopted (scaffold/epic-pinned) |
|---|---|---|
| **Principle I — per-story system test "with Testcontainers using realistic runtime dependencies"** (C1, bounded deviation) | This tab ships no server process; its runtime dependency (the BFF) is covered by 025's Go system tests. A Testcontainers harness has no server to stand up at this layer. | Per-user-story **Vitest + Testing-Library integration tests** against stubbed BFF responses (valid/empty/error/paged/live-tail/export/saved-views). **Full-stack** dashboard↔live-BFF e2e deferred to the epic integration effort (#38 / epic #16 wave). |
| Language = Go; `cobra` CLI; `viper` config | Browser SPA, not a Go service/CLI | TypeScript ~5.9 + React 19 + Vite 7; config = `src/config/runtime.ts` + nginx runtime injection (scaffold) |
| `zap` structured logging; OpenTelemetry client in every service | No Go process; in-browser OTel not pinned by #16 → adding it now is speculative (Principle II) | Structured `console` logging + Mantine user notifications; BFF/auditor own the request-path spans/metrics; browser RUM deferred |
| `golangci-lint`, `gofmt`/`goimports` | No Go source | ESLint 9 (flat) + Prettier 3 (scaffold) |
| Go `testing` + `testify` | No Go test binary | Vitest 4 + Testing Library + jsdom (scaffold) |
| `make build/test/test-system/lint/fmt/vulncheck/all` | Project builds with Vite/npm | npm scripts `build/lint/format/test/test:coverage` (scaffold); repo `make dashboard-*` wiring owned by epic sub-issues |

No new abstraction beyond the four tab-specific hooks + one export helper, each justified by a single concern; the generic plumbing (validated fetch, URL sync, preferences) is reused unchanged from `src/lib`.

## Phase 0 — Research

See [research.md](./research.md) for the twelve consolidated decisions. Highlights:

- **R1 — Module placement**: self-contained `src/features/audit/`; `AuditRoute.tsx` becomes the thin route entry. No change to router/lib.
- **R2 — Cursor pagination**: `useSWRInfinite` (already in `swr`) reusing the shared validated `fetcher`; backward walk with `cursor`, stop on empty `next_cursor`; accumulate pages ("Load more"), 50/page.
- **R3 — Result count semantics**: the query response has **no server-side total**; show the loaded-event count plus a "more available" indicator while `next_cursor` is non-empty (assumption/risk — see below).
- **R4 — Time-range model**: URL `range` preset (default `24h`) + optional custom `start`/`end`; resolved to RFC3339 at query time; 7-day cap enforced client-side (Day.js) for both browse and export.
- **R5 — URL filter sync**: scaffold `useFilterState` + an `AuditFilter` Zod schema; deep links from other tabs just work; malformed values degrade per-field (safeParse).
- **R6 — Live tail**: forward `after_id` chaining seeded from the current `next_cursor` (per 016 contract), ~2s `setInterval`, prepend, **dedupe-by-id** backstop, 10-min `setTimeout` auto-off; filters preserved; drawer/copy don't reset the window.
- **R7 — Export**: native anchor-`href` download (streams from BFF, no client buffering) with client filename `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>` and a client-side 7-day block.
- **R8 — Event drawer**: Mantine `Drawer`; flatten nested actor/target/result/source + metadata into a kv list; Copy JSON via `useClipboard`; Group-by-correlation-id sets the `correlation_id` filter.
- **R9 — Saved views**: `localStorage` via the scaffold `preferences` helper, key scoped by operator identity from `/api/me`; CRUD; name-collision → reject with a clear message; graceful degradation.
- **R10 — Clipboard**: `@mantine/hooks` `useClipboard` + notifications for success/failure (FR-014).
- **R11 — States**: loading/empty/error(retry) via SWR `isLoading`/`error`/`mutate`; client cap prevents `window_too_large`, other backend errors → generic retry-able error.
- **R12 — Testing**: Vitest + Testing Library per story; fetch stubbed; SWR cache reset per test; fake timers for live tail; the Principle-I Testcontainers deviation mirrors 020.

## Phase 1 — Design & Contracts

See:
- [data-model.md](./data-model.md) — client-side shapes (`AuditEvent`, `AuditEventsResponse`, `AuditFilter`/`TimeRange`, `SavedView`, `Operator`, `LiveTailState`, `ExportRequest`) + Zod mapping and the deferred/derived notes (no server total count).
- [contracts/audit-api-consumption.md](./contracts/audit-api-consumption.md) — the exact `/api/audit/events` + `/api/audit/events/export` requests this tab issues and the responses/errors it relies on (client-side view of 025's contract).
- [contracts/url-contract.md](./contracts/url-contract.md) — the 11-filter ↔ URL query-parameter deep-link contract this tab **exposes** (round-trip, presets, cross-tab targeting, graceful degradation).
- [quickstart.md](./quickstart.md) — reviewer walkthrough mapping runnable checks to SC-001…SC-008.
- Agent context — `.cursor/rules/specify-rules.mdc` SPECKIT block updated to reference this plan.

### Post-design Constitution re-check

| Principle | Status after design | Notes |
|---|---|---|
| I. Test-First | ✅ | Each contract/hook/component has a named Vitest spec authored before it; per-story integration tests defined. Full-stack Testcontainers remains the epic integration effort (C1). |
| II. Simple | ✅ | Design adds one feature module, four hooks, one export helper — zero new deps; reuses all three scaffold seams and `useSWRInfinite`. |
| III. Layer Boundaries | ✅ | Transport (shared fetcher/SWR) / domain (schemas + filters) / presentation (components) / persistence (preferences) seams are explicit; export's anchor-download is the one documented browser-navigation exception. |
| IV. Interface-Driven | ✅ | Four narrow, reuse-justified hooks + one helper; no speculative abstraction; generic plumbing untouched. |
| V. Security/Errors/Observability | ✅ | Read-only; identity used only for local scoping; explicit notify+log+retry on every failure path; 7-day cap never silent; browser OTel deferred (documented). |

**Constitution re-check PASSES post-design. Ready for `/speckit-tasks`.**

### Assumptions & Risks (flagged for tasks/implementation)

- **No server-side total count (R3)**: `GET /api/audit/events` returns `items` + `next_cursor` + `elapsed_ms` but **no grand total**. FR-006's "result count" is therefore realized as the count of currently-loaded events with a "+ more" affordance while `next_cursor` is non-empty — not a server total. If a true total is later required, it needs a BFF/auditor change (out of scope). **Risk: low; documented.**
- **Live-tail seed ambiguity (R6)**: the 016 contract says to seed the forward `after_id` from a first backward query's `next_cursor` (which marks the *oldest* page item). To guarantee "prepend each new event exactly once, no reordering" regardless of exact seed semantics, the tab treats **dedupe-by-id** as the correctness guarantee and the cursor chain as the transport. **Risk: low; backstopped.**
- **`<a download>` filename override (R7)** works only for same-origin responses; `/api/*` is same-origin via the nginx proxy, so the `audit-<ts>-<format>.<ext>` name applies. **Risk: low.**
- **Operator-scope key (R9)**: saved views are keyed by the `/api/me` identity (`email` when present, else `name`). If `/api/me` is briefly unavailable, saved views are held under a neutral fallback scope and reconcile once identity resolves; they never leak across operators because the key always includes the resolved identity. **Risk: low.**
