# Implementation Plan: Operator Dashboard — Sessions Tab (Grouped Live Session Observability)

**Branch**: `027-sessions-tab` | **Date**: 2026-07-01 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `specs/027-sessions-tab/spec.md`
**Source issue**: GitHub #35 (parent epic #16, chunk 7.6) — PRD ref FR-050…059; acceptance AC-09
**Depends on**: #33 (frontend scaffold — merged `specs/020-frontend-scaffold`), #28 (Sessions BFF — merged `specs/024-bff-sessions`), #27 (Users BFF — merged `specs/023-bff-users`, supplies the per-client revoke-all route)

## Summary

Build the **Sessions tab** of the Operator Dashboard SPA inside the already-shipped scaffold at `web/dashboard/` (Vite 7 / React 19 / TypeScript ~5.9 / Mantine v8 / Tailwind v4 layout-only / SWR / Zod v4 / React Router v7 / Vitest 4). This is a **pure presentation layer** over the merged BFF: it holds no data of its own, reads the client-grouped session data and mutates session state through the delivered `/api/*` endpoints, and relies on the operator-identity foundation (forwarded headers at the nginx boundary) for attribution of the revokes it triggers.

The tab renders active sessions **grouped by owning client** (one expandable summary row per client), lets an operator expand a group to inspect individual sessions, revoke one session or all of a client's sessions (each gated by confirmation; per-client revoke behind a typed-confirmation word), toggle between an "active only" and a "recent (24h)" view, tune and persist an auto-refresh cadence, open a session in a side drawer, drill from a session into the Audit tab pre-filtered to that session, and reflect view + filters in the URL for shareable deep links. It never displays raw secret material — an API key surfaces only as its non-secret prefix.

**Technical approach**: reuse the scaffold's three seams verbatim — `useValidatedSWR<T>(key, schema, { refreshInterval })` for reads + polling, `useFilterState(schema, defaults)` for URL filter/view sync, and `get/setPreference` (localStorage `ak-*`) for the persisted refresh interval. Add exactly one new shared transport seam — a **mutation helper** (`src/lib/api/mutation.ts`) — because the scaffold's `fetcher` is read-only and both revoke actions need a validated, error-enveloped `POST`/`DELETE` that revalidates via SWR `mutate`. The feature ships its own Zod schemas (`ClientSessionGroup`, `SessionItem`, revoke responses) and a `src/features/sessions/` component tree mounted at the existing `/sessions` route. No new npm dependencies (all UI primitives — table, `Drawer`, `Modal`, `Select`, `MultiSelect`, `SegmentedControl`, `CopyButton`, notifications, Day.js — are already installed by the scaffold).

**Two contract reconciliations surfaced by this plan (see Research R1 / Risks):**
1. **Per-client revoke-all route.** The spec left this open (issue #35 said `DELETE /api/users/{clientId}/sessions`; epic §2 said `DELETE /api/sessions/by-client/{clientId}`). The **delivered** public route is **`POST /api/users/{clientId}/sessions/revoke-all`** → `{ clientId, revokedCount }` (Users BFF `023`). The tab uses that; the count drives the "Revoked N sessions" notification (FR-013).
2. **Individual-session read + API-key prefix (BLOCKING DEPENDENCY).** The merged Sessions BFF (`024`) exposes only the **grouped aggregate** read (`GET /api/sessions` → summary rows) and single-session revoke — it does **not** expose a per-client *individual-session* listing, and no delivered contract supplies the per-session **`apiKeyPrefix`** (FR-005/FR-007) or a per-session rotation timestamp. US2 (expand → sessions) and US6 (drawer full detail) require that data. This plan pins the exact `SessionItem` shape the tab needs and the recommended BFF surface (a `group=false` flat mode of `GET /api/sessions`), and treats it as a named upstream dependency to reconcile with the `#28` owner — the same reconciliation precedent the spec set for the revoke route.

## Technical Context

**Language/Version**: TypeScript ~5.9 (strict), React 19. Build/test runtime Node.js 22 LTS. ES2022 browser bundles. (Pinned by epic #16 / delivered by scaffold #33 — not a free choice here.)

**Primary Dependencies** (all already installed by the scaffold — this feature adds **zero** new deps):
- **UI**: Mantine v8 (`@mantine/core` — `Table`/accordion rows, `Drawer`, `Modal`, `Select`, `MultiSelect`, `SegmentedControl`, `CopyButton`, `Badge`, `Alert`, `Skeleton`; `@mantine/hooks` — `useClipboard`, `useInterval`; `@mantine/notifications`), `@tabler/icons-react`, Tailwind v4 (layout only).
- **Data/validation**: SWR (`useValidatedSWR` + `mutate`), Zod v4, Day.js (relative time + live countdown).
- **Routing**: React Router v7 (`useNavigate`/`Link`/`useSearchParams` via the scaffold's `useFilterState`).
- **Testing**: Vitest 4 + jsdom + Testing Library + jest-dom + user-event; `@vitest/coverage-v8`.

**Storage**: None server-side. Client-side only — **URL query string** for view + filters (shareable) and **`localStorage`** (`ak-sess-refresh`) for the persisted refresh interval. All session data lives in the BFF/backend.

**Testing**: Vitest 4 (`jsdom`) + Testing Library, mirroring the scaffold's `web/dashboard/tests/**` layout and its `MantineProvider` + `MemoryRouter`/`createMemoryRouter` + `SWRConfig(provider: () => new Map())` wrappers, and `fetch` stubbing (as in `tests/lib/fetcher.test.ts`). One test file per user story.

**Target Platform**: Evergreen browsers (SPA). Runtime artifact is the existing nginx container image from #33 (this feature adds no container/deploy surface). Same-origin calls to `/api/*` are proxied by nginx to `dashboard-api`.

**Project Type**: Web frontend (single-page application). Additive change inside the existing `web/dashboard/` project; no backend service is modified by this feature.

**Performance Goals**: Interactive dashboard, not a hot path. Grouped list + expansions render smoothly with auto-refresh at the default **15s** cadence; live expiry countdowns tick at 1s without re-fetching; revoke round-trips revalidate the affected view without a full reload. No p95/throughput budget (I/O is bounded by the BFF).

**Constraints**:
- **No raw secrets** (FR-021): only `apiKeyPrefix` is ever displayed/logged; non-key sessions show a **blank** prefix — never a placeholder or partial secret.
- **No silent failure** (constitution V; FR-019/FR-020): every read failure surfaces (SWR `error` + retry affordance, persistent under auto-refresh); every mutation surfaces a success/failure notification and never presents a stale "revoked" state.
- **Styling boundary** (scaffold FR-013): Mantine owns components; Tailwind is layout-only.
- **Presentation-only**: no business logic, persistence, or audit emission in the tab; the BFF owns fan-out + operator-intent audit.
- **Zero new deps** (epic #16 / scaffold Assumption): tab features add schemas + components only.

**Scale/Scope**: One route (`/sessions`) already registered; ~1 feature folder (`src/features/sessions/`) with a grouped table + expandable session rows + a detail drawer + two confirm dialogs + a toolbar (view toggle, refresh-interval control, client filter, status multi-select); 1 new shared mutation seam (`src/lib/api/mutation.ts`); ~2–3 feature hooks (`useSessionGroups`, `useClientSessions`, `useRevoke`); domain Zod schemas. 8 user stories, 21 FRs, 9 SCs.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

The constitution (`.specify/memory/constitution.md` v1.0.0) targets the Go microservice fleet. This feature is a **TypeScript/React SPA tab**, so the Go-specific **Technical Standards** (Go, `cobra`, `viper`, `zap`, `golangci-lint`, `gofmt`/`goimports`, the `make build/test/test-system/vulncheck` target set) **do not literally apply** and are mapped to the epic-#16-pinned frontend toolchain the scaffold (#33) already established. The five **Core Principles** are technology-agnostic and DO apply. This mapping is identical in spirit to the accepted `020-frontend-scaffold` Constitution Check (its **justified, bounded deviation C1** on the Testcontainers clause carries forward).

| Principle | Status | Application to this feature |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS (adapted — bounded deviation C1 inherited from #33) | TDD holds via Vitest + Testing Library: a per-user-story spec is authored before its module (grouped table US1, expansion US2, revoke flows US3/US8, view toggle US4, refresh persistence US5, drawer + audit drill-down US6, filters/URL US7). **Bounded deviation (C1):** the constitution's "system test with Testcontainers using realistic runtime dependencies per story" assumes a Go service with real backing dependencies; a browser tab has no server process to stand up. The per-story end-to-end equivalent is a Testing-Library integration test driving the real components + the SWR/Zod boundary + the mutation seam against **stubbed `fetch`** responses shaped by the delivered BFF contracts. The **repo-level full-stack Testcontainers suite** (dashboard image against the live BFF + backends) remains owned by epic sub-issue **#38** and is out of scope here (same boundary #33 drew). Recorded in Complexity Tracking. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Reuses the scaffold's existing seams unchanged; adds exactly **one** new shared abstraction (a mutation helper) justified by a concrete need — the read-only `fetcher` cannot express the revoke `POST`/`DELETE` + revalidation both revoke stories require. No state-management library, no data-grid dependency, no bespoke polling engine (SWR `refreshInterval`), no new deps. Production-grade: strict TS, explicit loading/empty/error states, typed error envelopes, graceful storage degradation. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Transport stays in `src/lib/api/` (`useValidatedSWR`, new `mutation.ts`) and `src/features/sessions/api/` (keys + schemas + feature hooks); presentation in `src/features/sessions/components/`. Components never call `fetch` or `schema.parse` directly (they consume hooks) — the scaffold's Principle-III rule. Domain shapes (`SessionItem`, `ClientSessionGroup`) are Zod schemas at the fetch boundary, not embedded in components. |
| **IV. Interface-Driven Composition** | ✅ PASS | The one new seam (`apiMutate(url, { method, body? }, schema?)`) is a narrow, reuse-justified boundary (both revokes; available to sibling Wave-3 tabs) introduced at the transport seam — not speculative. Feature hooks (`useSessionGroups`, `useClientSessions`, `useRevoke`) wrap the generic seams so components depend on intent, not transport. No other new abstractions. |
| **V. Security, Errors, and Observability** | ✅ PASS (adapted) | **Security:** no raw secret ever rendered/logged (FR-021) — only `apiKeyPrefix`, blank for non-key sessions; destructive actions gated by confirmation, per-client revoke behind an exact typed-confirmation word (case/whitespace-sensitive); operator attribution is enforced downstream by the BFF via forwarded identity headers (the tab sends none). **Errors:** no silent failure — Zod validation failures use the scaffold's notify+log+error path; mutation failures parse the platform error envelope into a meaningful failure notification and never present a false "revoked" state (FR-019); persistent read failures show a retry affordance and are not masked by auto-refresh (FR-020). **Observability (Go-specific deviation):** in-browser OTel is not pinned by epic #16 (adding it now is speculative, Principle II); observability for the tab is structured `console` logging of validation failures + user-visible notifications, with BFF spans covering the request path (identical to #33's accepted position). |

**Result: Constitution Check PASSES.** Deviations are (a) Go-runtime-specific Technical Standards that cannot apply to a TS SPA (mapped to the epic-pinned toolchain) and (b) the inherited bounded C1 deviation on the Testcontainers clause of Principle I. Both are recorded in Complexity Tracking; no Core Principle is violated.

## Project Structure

### Documentation (this feature)

```text
specs/027-sessions-tab/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Existing feature specification
├── research.md          # Phase 0 output — design decisions + contract reconciliations
├── data-model.md        # Phase 1 output — client-side Zod schemas / view state shapes
├── quickstart.md        # Phase 1 output — reviewer end-to-end validation walkthrough
├── contracts/
│   ├── sessions-consumption.md   # exact BFF /api/* endpoints the tab consumes (+ assumed flat read)
│   ├── mutation-boundary.md      # new shared SWR mutation seam (validated POST/DELETE + revalidate)
│   ├── ui-behavior.md            # tab interaction contract mapped to US/FR/AC
│   └── audit-drilldown.md        # cross-tab navigation contract to the Audit tab
├── checklists/
│   └── requirements.md  # Existing spec-quality checklist
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by this command)
```

### Source Code (repository root)

Additive only, inside the existing SPA. Backend services, container, and deploy surface are untouched. New paths are marked `NEW`; the `/sessions` route and all `src/lib/*` + `src/config/*` seams already exist (#33).

```text
web/dashboard/
├── src/
│   ├── config/
│   │   └── runtime.ts                     # EXISTING — apiBasePath '/api', liveRefreshChoicesMs [5k,15k,30k,60k]
│   ├── lib/
│   │   ├── api/
│   │   │   ├── fetcher.ts                  # EXISTING — read-only GET + Zod parse + notify
│   │   │   ├── useValidatedSWR.ts          # EXISTING — SWR read hook (refreshInterval seam)
│   │   │   ├── errors.ts                   # EXISTING — ValidationError / HttpError
│   │   │   └── mutation.ts                 # NEW — apiMutate(): POST/DELETE + error-envelope + optional Zod parse
│   │   ├── url/filterState.ts              # EXISTING — useFilterState / serialize / parse
│   │   └── storage/preferences.ts          # EXISTING — get/set/removePreference (ak-*)
│   ├── routes/
│   │   └── SessionsRoute.tsx               # EXISTING placeholder → mounts <SessionsTab/>
│   └── features/
│       └── sessions/                        # NEW — the whole tab
│           ├── SessionsTab.tsx              # page: toolbar + grouped table + drawer, wires URL/refresh state
│           ├── api/
│           │   ├── schemas.ts               # Zod: ClientSessionGroup, GroupedSessionsPage, SessionItem, revoke responses, error envelope
│           │   ├── keys.ts                  # SWR key builders (query-string composition for view/filters)
│           │   ├── useSessionGroups.ts      # grouped read (GET /api/sessions) + refreshInterval
│           │   ├── useClientSessions.ts     # per-client individual sessions (expand/drawer) — see Risk R2
│           │   └── useRevoke.ts             # revoke one / revoke-all via apiMutate + mutate() revalidation
│           ├── components/
│           │   ├── SessionsToolbar.tsx      # view SegmentedControl, refresh Select, client Select, status MultiSelect
│           │   ├── GroupTable.tsx           # grouped summary rows (one per client)
│           │   ├── GroupRow.tsx             # summary cells + expand toggle + "Revoke all"
│           │   ├── SessionRow.tsx           # individual session cells (copy id, countdown, prefix, revoke)
│           │   ├── SessionDrawer.tsx        # full detail + revoke + "View audit events"
│           │   ├── RevokeSessionModal.tsx   # single-session confirm
│           │   ├── RevokeAllModal.tsx       # typed-confirmation gate + count reporting
│           │   └── states/                  # LoadingState / EmptyState / ErrorState (retry)
│           ├── lib/
│           │   ├── time.ts                  # Day.js relative + live countdown helpers
│           │   └── refreshPreference.ts     # ak-sess-refresh get/set (wraps preferences.ts)
│           └── filters.ts                    # FilterState schema + defaults for useFilterState
└── tests/
    └── features/sessions/                    # NEW — one spec per user story (US1…US8)
        ├── groupTable.test.tsx               # US1 grouped summary rendering + empty state
        ├── expansion.test.tsx                # US2 expand → session rows (copy id, countdown, blank prefix)
        ├── revoke.test.tsx                   # US3/US8 confirm gates, revoke one/all, count, failure path
        ├── viewToggle.test.tsx               # US4 active-only ↔ recent-24h
        ├── refreshPreference.test.ts         # US5 default 15s + persisted interval restore
        ├── drawer.test.tsx                   # US6 drawer fields + audit drill-down navigation
        └── filtersUrl.test.tsx               # US7 client/status filters ↔ URL round-trip
```

**Structure Decision**: A self-contained `src/features/sessions/` folder (api / components / lib) mounted at the existing `/sessions` route keeps the Principle-III seams explicit and matches the scaffold's `src/`-feature layout, while the parallel Wave-3 tabs (#34 Users, #36 Audit) own their own `src/features/*` folders with **no shared code** beyond the scaffold's `src/lib/*` + `src/config/*` (avoids cross-branch coupling). The single genuinely-shared addition — the mutation seam — lives in `src/lib/api/mutation.ts` alongside the existing `fetcher.ts` because it is transport, not sessions-specific, and both revoke actions plus sibling tabs need it. Tests mirror `tests/features/sessions/` per the scaffold's `tests/**` convention, one file per story for independent testability (constitution I).

## Risks & Dependencies

| # | Risk / Dependency | Impact | Mitigation / Plan |
|---|---|---|---|
| **R2 (top)** | **No delivered `/api/*` route returns individual sessions per client, and no delivered contract supplies per-session `apiKeyPrefix`.** The merged Sessions BFF (`024`) exposes only the grouped aggregate read + single revoke. US2 (expand), US6 (drawer), FR-005/006/007 need per-session rows incl. `apiKeyPrefix`. | Blocks the expand + drawer detail + prefix requirements against the *currently merged* BFF. | Plan pins the exact `SessionItem` shape (data-model §2) and the **recommended BFF surface**: a flat mode of the existing endpoint — `GET /api/sessions?client_id={id}&group=false&status=…&start=…&end=…` → `{ sessions: SessionItem[], nextCursor }` — including `apiKeyPrefix` (blank/absent for non-key sessions). Treat as a named upstream dependency to reconcile with the `#28` owner (same precedent the spec set for the revoke route). The tab is fully buildable/testable against the schema with stubbed `fetch`; the schema **is** the contract until the BFF confirms/adds it. See Research R2. |
| R3 | Per-session **`apiKeyPrefix`** requires linking a session to its originating API key; today `keyPrefix` exists only on the client's api-keys (Users BFF `GET /api/users/{clientId}`), not on the session record. | Prefix column may be blank until the join exists downstream. | Design treats `apiKeyPrefix` as optional/nullable → **blank** when absent (satisfies FR-007 for non-key sessions and degrades safely). Flagged for the `#28`/session-manager owner. |
| R4 | Grouped read has **no dedicated per-session rotation timestamp**; the BFF surfaces group-level `latestRotationAt = max(lastActivityAt)` (024 Assumption A1). | Group-level rotation (FR-003) is satisfied by the proxy; there is no per-session rotation to show (spec FR-005 does not require one). | Show `latestRotationAt` on group rows only when `sessionCount > 1` (FR-003); no per-session rotation column. No action needed beyond documenting. |
| R5 | **Client filter options** source. A "searchable client filter" implies a roster; the Sessions read only returns clients that currently have matching sessions. | Filter might not list clients with zero sessions in the window. | Default: derive client options (`clientId` → `clientName`) from the loaded groups (simple, no new dependency, sufficient to narrow the current view). Alternative (if a full roster is required): reuse `GET /api/users` (023). Decision recorded in Research R6. |
| R6 | Auto-refresh could mask a persistent backend failure (FR-020). | Operator might trust stale data. | SWR keeps `error` populated across refreshes while showing last-good `data`; the tab renders a persistent error banner + retry when `error` is set, even with data present. |

## Complexity Tracking

> "Violations" are (1) Go-runtime-specific Technical Standards that cannot apply to a TS SPA, and (2) the inherited **bounded deviation C1** from the Testcontainers clause of Principle I. The toolchain is pinned by epic #16 and delivered by #33 — constraints, not free choices.

| Constitution clause | Why it does not apply literally here | Frontend equivalent adopted (epic #16-pinned, via #33) |
|---|---|---|
| **Principle I — per-story system test "with Testcontainers using realistic runtime dependencies"** (C1, inherited) | A browser tab ships no server process / backing services to stand up at this layer | Per-story Vitest + Testing-Library integration tests drive real components + the SWR/Zod boundary + the mutation seam against **stubbed `fetch`** responses shaped by the delivered BFF contracts. Full-stack Testcontainers suite remains **#38**. |
| Language = Go; `cobra`; `viper`; `zap`; OTel client in every service | Browser SPA, not a Go service/CLI | TypeScript ~5.9 + React 19 + Vite 7; config = `runtime.ts` + nginx runtime injection (#33); browser OTel deferred (not pinned by #16) |
| `golangci-lint`, `gofmt`/`goimports`; Go `testing` + `testify` | No Go source | ESLint 9 (flat) + Prettier 3; Vitest 4 + Testing Library |
| `make build/test/test-system/lint/fmt/vulncheck/all` | Project builds with Vite/npm | scaffold npm scripts (`build`, `lint`, `format`, `test`, `test:coverage`, `typecheck:tests`); repo `make dashboard-*` wiring owned by #38 |

The single new abstraction beyond the scaffold's three seams — the `apiMutate` mutation helper — is justified by the concrete need of both revoke stories (the existing `fetcher` is GET-only) and is reused across them; no other new abstraction is introduced (Principle II/IV).

---

## Phase 0 — Research

See [research.md](./research.md). Highlights (all NEEDS CLARIFICATION resolved):

- **R1 — Per-client revoke route reconciliation** → `POST /api/users/{clientId}/sessions/revoke-all` → `{ clientId, revokedCount }` (Users BFF 023). Resolves the spec's open route question.
- **R2 — Individual-session read + `apiKeyPrefix` gap** → recommend `GET /api/sessions?...&group=false` → `{ sessions: SessionItem[], nextCursor }`; pin `SessionItem` schema; flag as upstream dependency (top Risk).
- **R3 — View → query mapping** → active-only = `status=active`; recent-24h = `status=active&status=expired&status=revoked&start=now-24h&end=now` (BFF window ≤ 7d honored).
- **R4 — Polling + persistence** → SWR `refreshInterval` from `liveRefreshChoicesMs` + "Manual" (0); default 15s; persist to `localStorage` `ak-sess-refresh` via `preferences.ts`.
- **R5 — Mutation seam** → new `apiMutate` (POST/DELETE, error-envelope parse, optional Zod parse) + SWR `mutate` revalidation; notifications on success/failure.
- **R6 — Client filter source** → derive from loaded groups (alt: `GET /api/users`).
- **R7 — Typed confirmation word** → exact match of the client's display name (case/whitespace-sensitive) for per-client revoke-all.
- **R8 — Live countdown / relative time** → Day.js + a 1s `useInterval` tick (no re-fetch).
- **R9 — URL/filter sync** → reuse `useFilterState` with a Sessions `FilterState` schema (`view`, `client_id`, `status[]`); status only in 24h view.
- **R10 — Confirmation dialogs** → Mantine `Modal` from `@mantine/core` (no `@mantine/modals` dep).
- **R11 — Test strategy** → per-story Vitest specs with stubbed `fetch`, mirroring scaffold wrappers.

## Phase 1 — Design & Contracts

See:
- [data-model.md](./data-model.md) — client-side Zod schemas (`ClientSessionGroup`, `GroupedSessionsPage`, `SessionItem`, `RevokeSessionResult`, `RevokeAllResult`, platform `ErrorEnvelope`) and view/filter/preference state shapes.
- [contracts/sessions-consumption.md](./contracts/sessions-consumption.md) — the exact BFF `/api/*` endpoints the tab consumes (grouped read, single revoke, per-client revoke-all) + the assumed flat individual-session read (R2), with request/response shapes and status handling.
- [contracts/mutation-boundary.md](./contracts/mutation-boundary.md) — the new `apiMutate` transport seam + revalidation contract.
- [contracts/ui-behavior.md](./contracts/ui-behavior.md) — the tab interaction contract mapped to every US/FR/AC (grouping, expansion, revoke flows + confirmations, view toggle, refresh persistence, drawer, filters/URL, states, no-secrets).
- [contracts/audit-drilldown.md](./contracts/audit-drilldown.md) — the cross-tab navigation contract into the Audit tab (`/audit?target_id=<uuid>&target_type=session`).
- [quickstart.md](./quickstart.md) — reviewer-facing validation walkthrough mapping to SC-001…SC-009.
- Agent context — `.cursor/rules/specify-rules.mdc` SPECKIT block updated to reference this plan.

### Post-design Constitution Re-check

| Principle | Status after design | Notes |
|---|---|---|
| I. Test-First | ✅ | Each contract has a named per-story Vitest spec authored before its module; full-stack Testcontainers remains #38 (C1). |
| II. Simple | ✅ | Reuses all three scaffold seams; adds exactly one justified transport seam (`apiMutate`); zero new deps. |
| III. Layer Boundaries | ✅ | Transport in `src/lib/api` + `features/sessions/api`; presentation in `features/sessions/components`; components consume hooks only. |
| IV. Interface-Driven | ✅ | One narrow, reuse-justified mutation seam; feature hooks wrap generic seams; no speculation. |
| V. Security/Errors/Observability | ✅ | No raw secrets; confirmation + typed-confirmation gates; downstream operator attribution; explicit read/mutation error surfacing + retry; validation notify+log. Browser OTel deferred (documented). |

**Constitution re-check PASSES post-design.** Ready for `/speckit-tasks`.
