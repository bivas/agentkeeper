# Implementation Plan: Operator Dashboard — Users Tab (Client Lifecycle UI)

**Branch**: `026-users-tab` | **Date**: 2026-07-01 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/026-users-tab/spec.md`

**Source issue**: GitHub #34 (parent epic #16, chunk 7.5) — PRD ref FR-030–042; acceptance AC-01/02/03/04/05/06/07/08/10/14. Depends on #33 (scaffold, `specs/020-frontend-scaffold`), #27 (BFF Users, `specs/023-bff-users`), #30 (operator identity, `specs/022-bff-meta-identity`).

## Summary

Build the Operator Dashboard's **Users tab** — the operator-facing UI for the full client lifecycle (browse/search/filter, register, inspect a consolidated profile, manage roles & path-rules, mint & revoke secrets, review & cut off sessions, delete) — as a **pure presentation layer** inside the already-shipped SPA at `web/dashboard/` (`020-frontend-scaffold`).

The tab holds no data of its own: it reads and mutates through the already-delivered BFF endpoints `GET/POST/DELETE /api/users/*` (`023-bff-users`) and populates its role picker from `GET /api/roles` (`022-bff-meta-identity`). It reuses the scaffold's SWR+Zod fetch boundary, URL-filter-sync helper, Mantine notification surface, and React Router v7 app-shell conventions unchanged.

Technical approach in one paragraph: add a `src/features/users/` feature module (list route, detail route, sub-section components) plus **two cross-dashboard reusable UI patterns** the spec makes this tab the home of — the **typed-confirmation** gate (revoke-all / delete) and the **one-time secret-display** dialog (API keys / credentials) — placed in a shared `src/components/` so Sessions (#35) and Audit (#36) reuse them. The single **new plumbing seam** is a `src/lib/api/mutate.ts` mutation helper (the scaffold ships a **GET-only** `fetcher`); it performs POST/DELETE, parses the repo error envelope for meaningful failure notifications, and (critically) supports a **secret-safe no-log path** so freshly minted `key`/`secret` values are never logged, traced, or cached (FR-023, SC-003/SC-007). Every mutation follows one convention: `await` the mutate → success/failure Mantine notification (FR-020) → SWR `mutate()` revalidation of the affected key (FR-021). **Zero new npm dependencies** — every library required (Mantine v8, SWR v2, Zod v4, React Router v7, Day.js, `@mantine/hooks` `useClipboard`, `@tabler/icons-react`) was already installed by the scaffold.

This is a **frontend (TypeScript/React/Vite) feature, not a Go service.** The repository constitution is Go-centric; the Constitution Check below maps each principle to its frontend equivalent and records where Go-specific Technical Standards do not literally apply, consistent with the precedent set by `020-frontend-scaffold`.

## Technical Context

**Language/Version**: TypeScript ~5.9 (strict; `noUnusedLocals`/`noUnusedParameters`, `verbatimModuleSyntax`, `moduleResolution: bundler`), React 19, built with Vite 7. Node.js 22 LTS build/test runtime. ES2022 browser output.

**Primary Dependencies** (all already installed by `020-frontend-scaffold` — **no new deps**, FR/spec Assumptions "concrete stack pinned by epic #16"):
- **UI**: Mantine v8 (`@mantine/core`, `@mantine/hooks`, `@mantine/dates`, `@mantine/notifications`), `@tabler/icons-react`; Tailwind v4 (layout only).
- **Routing**: React Router v7 (`react-router-dom`) — nested routes under the existing `AppShell` outlet.
- **Data/validation**: SWR v2 (via the scaffold `useValidatedSWR` boundary), Zod v4 (per-endpoint schemas), Day.js (timestamp formatting).
- **Reused scaffold seams**: `src/lib/api/{fetcher,useValidatedSWR,errors}.ts`, `src/lib/url/filterState.ts`, `src/lib/storage/preferences.ts`, `src/config/runtime.ts`, `src/app/{AppShell,routes}.tsx`, `@mantine/notifications` surface.

**Storage**: None (client-side only). Server state lives in the SWR cache keyed by `/api/*` URL; **list filter state** is mirrored to the URL query string via the scaffold `useFilterState` helper (shareable links). No database, no server-side persistence. Raw secrets are held **only** in transient dialog component state and discarded on dismount (FR-013/FR-023).

**Testing**: Vitest 4 (`jsdom`) + `@testing-library/react` + `@testing-library/user-event` + `@testing-library/jest-dom`; coverage via `@vitest/coverage-v8`. Tests live under `web/dashboard/tests/**` mirroring `src/` (established layout). Mantine `matchMedia`/`ResizeObserver` polyfills already in `vitest.setup.ts`.

**Target Platform**: Evergreen browsers (SPA). Runtime artifact is the existing nginx OCI image from the scaffold, deployed on Kubernetes alongside the `dashboard-api` BFF; this feature ships **no new container or deploy artifact** (it adds source to the existing image).

**Project Type**: Web frontend feature added to the existing single SPA at `web/dashboard/`. Backend services are untouched (presentation-only; spec Assumptions).

**Performance Goals**: Interactive-UI targets, not a service hot path. SC-001: locate any client via search/filter and open its detail in < 15 s. Snappy table interaction on typical operator page sizes (default `pageSize=50`, max 200). No p95/throughput budget (no business logic ships here).

**Constraints**:
- **One-time secret unrecoverability** (FR-013/FR-015/FR-023, SC-003/SC-007): raw `key`/`secret` values exist only in the one-time dialog's component state, are never written to the SWR cache, `localStorage`, `console`, or a Zod-failure raw-payload log, and are gone after dismissal.
- **Typed-confirmation gates** (FR-017/FR-018/FR-019, SC-005): revoke-all confirm stays disabled until an exact word is typed; delete confirm stays disabled until the client's exact display name is typed (exact match — trailing whitespace / wrong case do not enable).
- **Acknowledgment gate** (FR-012, SC-004): the one-time dialog's dismiss control stays disabled until "I have saved this key/secret" is checked.
- **Feedback + freshness** (FR-020/FR-021, SC-006): 100% of mutations produce a notification and revalidate the affected view; no stale-success rendering.
- **Presentation-only**: no new BFF/backend calls beyond the documented `/api/users/*` + `/api/roles` surface; operator attribution is set upstream by the BFF (dashboard never sends `assignedBy`/`createdBy`).

**Scale/Scope**: One feature module (`src/features/users/`, ~1 list route + 1 detail route + 6 detail sub-sections + register dialog), 2 shared reusable-pattern components (`src/components/`), 1 new lib seam (`src/lib/api/mutate.ts`), ~12 BFF endpoints consumed, ~9 Zod schemas. No backend, no DB, no new deps, no new container.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

The constitution (`.specify/memory/constitution.md` v1.0.0) is written for the Go microservice fleet. This feature is a **TypeScript/React SPA tab**, so several **Technical Standards** clauses (Go language, `cobra`, `viper`, `zap`, `golangci-lint`, `gofmt`/`goimports`, the `make build/test/test-system/vulncheck` set) are **Go-runtime-specific and do not literally apply**; they map to the frontend toolchain the scaffold already established, and that toolchain is **pinned by parent epic #16** (not a free choice). The five **Core Principles** are technology-agnostic and DO apply — mapped below. This mirrors the accepted precedent in `specs/020-frontend-scaffold/plan.md`.

**Justified, bounded deviation (C1).** One clause of **Principle I** — "every user story MUST have a system test that exercises the story end-to-end **with Testcontainers using realistic runtime dependencies**" — cannot be met literally by a browser tab that ships no server process. It is **bounded** the same way the scaffold bounded it: each user story gets a Vitest + Testing-Library integration test driving the real components against a **stubbed `fetch`** exercising the documented BFF request/response and error shapes; the **full-stack Testcontainers suite** (dashboard image vs. live `dashboard-api` + downstream) remains owned by epic sub-issue **#38** and is out of scope here. Recorded in **Complexity Tracking**.

| Principle | Status | Frontend application / justification |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS (adapted — bounded deviation C1) | TDD holds: a Vitest/Testing-Library spec is authored before each component/hook. Per-story end-to-end equivalents (US1 list search/filter/paginate + row→detail nav; US2 register happy/validation paths; US3 detail header + sub-section empty states; US4 one-time secret reveal + ack-gate + post-dismiss unrecoverability + key revoke; US5 assign/revoke role + grant/revoke path-rule confirmations; US6 revoke-all typed gate; US7 delete typed-name gate + nav-back; US8 notify-on-success/failure + revalidate) all run against a stubbed `fetch`. **Full-stack Testcontainers = #38.** |
| **II. Simple, Production-Grade Design** | ✅ PASS | Reuses the scaffold's fetch boundary, URL-sync, notifications, router, and Mantine components as-is. Adds exactly one plumbing seam (`apiMutate` — the scaffold has no mutation path) and two reusable pattern components the spec explicitly makes this tab the home of. No new deps, no state-management library, no data layer of its own, no speculative abstraction. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Transport/validation stays in `src/lib/api/` (existing `fetcher`/`useValidatedSWR` for reads + new `apiMutate` for writes); per-endpoint Zod schemas own the wire contract in `src/features/users/schemas.ts`; typed read/write functions in `src/features/users/api.ts` are the only thing components call. Components never `fetch`, validate, or hand-build URLs. |
| **IV. Interface-Driven Composition** | ✅ PASS | Narrow, reuse-justified seams only: one generic `apiMutate<T>(url, {method, body?, schema?, sensitive?})`; two shared UI patterns (`TypedConfirmationDialog`, `OneTimeSecretDialog`) reused across the dashboard; a thin `runMutation` convention for notify+revalidate. No speculative interfaces. |
| **V. Security, Errors, and Observability** | ✅ PASS (adapted) | **Security is the headline of this feature.** One-time secrets live only in dialog state, never in SWR cache / `localStorage` / logs (the `apiMutate` `sensitive` flag suppresses raw-payload logging that the GET `fetcher` performs); the API Keys / Credentials lists render metadata only (FR-014/FR-023, SC-007); destructive actions are gated by explicit confirmation, with typed-string gates for revoke-all and delete (FR-024). **Errors are explicit**: every mutation surfaces the BFF error-envelope message as a failure notification and revalidates to true state — no silent failure (Principle V / FR-020/FR-022). **Observability (adapted)**: user-visible Mantine notifications + structured `console.error` for validation failures; the operator-intent **audit trail is emitted upstream by the BFF** (two-event trace-correlated), so no client audit is needed. In-browser OTel is not pinned by epic #16 and is deferred (as in the scaffold). |

**Result: Constitution Check PASSES.** The only deviations are (a) Go-runtime-specific Technical Standards that cannot apply to a TS SPA (mapped to the scaffold's toolchain) and (b) the bounded Principle-I Testcontainers clause (C1), substituted with per-story Testing-Library integration tests and deferred (full-stack) to #38. No Core Principle is violated.

## Project Structure

### Documentation (this feature)

```text
specs/026-users-tab/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Existing feature specification
├── research.md          # Phase 0 output — design decisions (incl. 2 spec↔BFF gap resolutions)
├── data-model.md        # Phase 1 output — client-side Zod schemas + UI state shapes
├── quickstart.md        # Phase 1 output — reviewer end-to-end validation walkthrough
├── contracts/
│   ├── bff-consumption.md    # How the tab consumes each /api/users/* + /api/roles endpoint
│   ├── ui-patterns.md        # TypedConfirmationDialog + OneTimeSecretDialog component contracts
│   └── mutation-boundary.md  # apiMutate() + runMutation() convention contract
├── checklists/
│   └── requirements.md   # Existing spec-quality checklist
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by this command)
```

### Source Code (repository root)

Additions only inside the existing SPA; backend services, `deploy/`, and the container are untouched. Existing scaffold files reused as-is except `routes.tsx` (add the detail route) and `UsersRoute.tsx` (replace the placeholder).

```text
web/dashboard/src/
├── app/
│   └── routes.tsx                       # EDIT — add child route: users/:clientId → ClientDetailRoute
├── components/                          # NEW — cross-dashboard reusable patterns (spec: reused by #35/#36)
│   ├── TypedConfirmationDialog.tsx      # typed-string gate (FR-017/FR-018/FR-019) — AC-14 pattern
│   ├── OneTimeSecretDialog.tsx          # one-time high-contrast reveal + ack gate (FR-011/012/013/015) — AC-06/08
│   ├── ConfirmDialog.tsx                # simple confirm for revoke role/path-rule/key (FR-024)
│   └── CopyableId.tsx                   # truncated/full id + copy-to-clipboard affordance (FR-004)
├── lib/
│   └── api/
│       └── mutate.ts                    # NEW — apiMutate() (POST/DELETE + error envelope + secret-safe no-log) + runMutation()
├── routes/
│   └── UsersRoute.tsx                   # (moves to feature module — see note) OR re-exports feature list route
└── features/
    └── users/                           # NEW — the Users tab feature module
        ├── schemas.ts                   # Zod: ClientSummary, ClientList, ClientDetail, RoleRef, PathRule,
        │                                #      ApiKeySummary, ApiKeyCreated, CredentialCreated, SessionsRevoked,
        │                                #      RolesCatalog, ErrorEnvelope
        ├── api.ts                       # read hooks (useClients, useClientDetail, useRoles) + mutation fns
        ├── filters.ts                   # list FilterState schema + defaults (name, status[]) for useFilterState
        ├── UsersListRoute.tsx           # US1/US2 — table + search + status filter + pagination + Register button
        ├── ClientDetailRoute.tsx        # US3/US7 — header (name, id, status badge, timestamps, Delete) + sub-sections
        └── components/
            ├── ClientTable.tsx          # US1 — columns, client-side sort, row→detail nav, empty/loading/error
            ├── RegisterClientDialog.tsx # US2 — display name + metadata rows; keeps input on error
            ├── OverviewSection.tsx      # US3 — metadata + summary
            ├── RolesSection.tsx         # US5 — list + assign (picker from /api/roles) + revoke (confirm)
            ├── PathRulesSection.tsx     # US5 — list + grant (pattern) + revoke (confirm)
            ├── ApiKeysSection.tsx       # US4 — metadata-only list + Create (one-time) + per-row Revoke
            ├── CredentialsSection.tsx   # US4 — Create (one-time); metadata only
            └── SessionsSection.tsx      # US6 — active-session summary + Revoke-All (typed gate)

web/dashboard/tests/
├── components/                          # shared-pattern tests (typed-confirm, one-time-secret, confirm, copyable)
├── lib/api/mutate.test.ts              # apiMutate happy/error-envelope + secret-safe no-log
└── features/users/                      # per-user-story integration tests (US1–US8) against stubbed fetch
```

**Structure Decision**: Introduce a **feature-module layout** (`src/features/users/`) — the first of the three tabs — so Sessions (#35) and Audit (#36) mirror it. The **two reusable interaction patterns the spec designates this tab as the home of** (typed-confirmation, one-time-secret) live in a shared `src/components/` (not inside `features/users/`) precisely because the spec says the rest of the dashboard reuses them (Principle IV: a seam introduced at a real reuse point). The one genuinely-missing piece of plumbing — a **mutation** path — is added as `src/lib/api/mutate.ts` next to the existing GET `fetcher` (Principle III: transport stays in `lib/api`). Everything else (SWR+Zod boundary, URL-sync, notifications, router, Mantine) is consumed unchanged from the scaffold.

> Note on `UsersRoute.tsx`: the scaffold route table imports `../routes/UsersRoute`. The plan keeps that import path stable by having `routes/UsersRoute.tsx` re-export the feature's `UsersListRoute` (or moving the route and updating the single import in `routes.tsx`). Tasks will pick the smaller diff; both are behavior-neutral.

## Complexity Tracking

> Two categories: (1) Go-runtime-specific **Technical Standards** that cannot apply to a TS SPA (identical mapping to `020-frontend-scaffold`), and (2) the intentional new seams this feature adds. The toolchain is pinned by epic #16.

| Item | Why needed | Simpler alternative rejected because |
|---|---|---|
| **Principle I — Testcontainers system test per story (C1)** | A browser tab ships no server/backing services to stand up | Per-story Vitest + Testing-Library integration tests against a stubbed `fetch` cover each story end-to-end; **full-stack Testcontainers deferred to #38**. Skipping story-level tests would violate Principle I outright. |
| `src/lib/api/mutate.ts` (`apiMutate`) new seam | Scaffold `fetcher` is **GET-only**; the tab is mostly mutations (register/assign/revoke/create/delete). Also needs error-envelope parsing (meaningful failure messages, FR-020) and a **secret-safe no-log** path (FR-023) the GET fetcher does not have | Reusing GET `fetcher` cannot POST/DELETE, cannot surface the BFF `{error,message}` envelope, and would risk logging raw secrets. Inlining `fetch` in components violates Principle III. |
| Two shared UI patterns in `src/components/` | Spec makes this tab the **home of** the typed-confirmation and one-time-secret patterns "the rest of the dashboard reuses" | Keeping them Users-private would force #35/#36 to re-implement security-critical dialogs — a real reuse seam, not speculation (Principle IV). |
| `src/features/users/` feature module | First tab with real business UI; establishes the per-tab structure for #35/#36 | A flat `src/` would not scale to three feature tabs; the scaffold already anticipated per-tab domain schemas being added by tab features. |
| Go Technical Standards (`cobra`/`viper`/`zap`/`golangci-lint`/`gofmt`/`make …`) | No Go source in this feature | Mapped to the scaffold-established frontend toolchain (Vite/npm scripts, ESLint 9, Prettier 3, Vitest 4) — pinned by epic #16. |

No new abstraction beyond the three intentional seams above, each justified by concrete reuse or a real capability gap.

---

## Validation Gate (Feature Completion)

Because the constitution's `make` gates are Go-specific, completion is gated on the scaffold-established frontend equivalents, run from `web/dashboard/`:

1. **Clean build + lint + type-check + tests**: `npm run lint`, `npm run build` (`tsc -b && vite build`), `npm run test`, and `npm run typecheck:tests` MUST all exit 0.
2. **Per-story integration tests (US1–US8)** MUST pass, covering: list search/filter/paginate + row→detail (US1); register happy + validation-keeps-input (US2); detail header + sub-section empty states (US3); one-time secret reveal + ack-gate + post-dismiss unrecoverability + key revoke (US4); role/path-rule assign+revoke-with-confirm (US5); revoke-all typed gate (US6); delete typed-name gate + nav-back (US7); notify+revalidate on success and failure (US8).
3. **Security assertions** MUST pass: raw `key`/`secret` never reaches the SWR cache, `localStorage`, or `console` (SC-003/SC-007); typed gates block execution until the exact string matches (SC-005); ack gate blocks dismissal until checked (SC-004).
4. **No new dependencies**: `package.json`/`package-lock.json` gain **zero** runtime deps (spec Assumptions).

These items will be reproduced as the Validation Gate section of `tasks.md`.

---

## Phase 0 — Research

See [research.md](./research.md) for the consolidated decisions. Highlights:

- **R1 — Mutation boundary**: add `apiMutate` (POST/DELETE, JSON body, error-envelope parse → `HttpError` with message) next to the GET `fetcher`; **`sensitive: true`** suppresses raw-payload logging for secret-bearing responses.
- **R2 — Notify + revalidate convention (`runMutation`)**: one wrapper: `await mutation → success/failure notification → SWR mutate()` (FR-020/021/022, SC-006).
- **R3 — One-time secret pattern**: raw value held only in dialog `useState`, high-contrast, dismiss disabled until ack checkbox, discarded on unmount; never cached/logged (FR-011/012/013/015/023).
- **R4 — Typed-confirmation pattern**: confirm disabled until exact string match (`===`, no trim/case-fold) — fixed word for revoke-all, display name for delete (FR-017/018/019).
- **R5 — List filter state**: reuse scaffold `useFilterState` with a `{ name: string; status: string[] }` schema + defaults; URL is source of truth (FR-003).
- **R6 — Pagination**: cursor-based next/prev with a client-side cursor stack (BFF returns `nextCursor`); offset supported but rejected as less scalable.
- **R7 — GAP: `activeSessionCount` absent from list payload** (spec FR-001 vs. `023` `ClientSummary`). Decision + follow-up recommendation — see research R7.
- **R8 — GAP: no `sort` query param on the list endpoint** (spec FR-002). Decision: **client-side sort of the loaded page**; document server-sort as a follow-up — see research R8.
- **R9 — Role picker**: source from `GET /api/roles` (`022`), not `/api/users/*`.
- **R10 — Copy affordance**: `@mantine/hooks` `useClipboard` (already a dep) + brief confirmation.
- **R11 — Timestamp formatting**: Day.js (already a dep).
- **R12 — Testing strategy**: Vitest + Testing-Library, stubbed `fetch`, per-story specs; MemoryRouter for routing-dependent components.

## Phase 1 — Design & Contracts

See:
- [data-model.md](./data-model.md) — the per-endpoint Zod schemas (`ClientSummary`, `ClientList`, `ClientDetail`, `RoleRef`, `PathRule`, `ApiKeySummary`, `ApiKeyCreated`, `CredentialCreated`, `SessionsRevoked`, `RolesCatalog`, `ErrorEnvelope`) and the transient UI state shapes (list `FilterState`, one-time-secret dialog state, typed-confirmation state).
- [contracts/bff-consumption.md](./contracts/bff-consumption.md) — the tab's consumption contract for each `/api/users/*` + `/api/roles` endpoint (request the tab sends, response it validates, notify+revalidate + security handling).
- [contracts/ui-patterns.md](./contracts/ui-patterns.md) — `TypedConfirmationDialog` + `OneTimeSecretDialog` + `ConfirmDialog` component contracts (props, gates, acceptance).
- [contracts/mutation-boundary.md](./contracts/mutation-boundary.md) — `apiMutate()` + `runMutation()` signatures, error-envelope handling, secret-safe no-log rule.
- [quickstart.md](./quickstart.md) — reviewer-facing end-to-end validation walkthrough mapping to SC-001…SC-008.

### Post-design Constitution Re-check

| Principle | Status after design | Notes |
|---|---|---|
| I. Test-First | ✅ | Each contract maps to a named Vitest spec authored before its module; per-story integration tests enumerated. Full-stack Testcontainers remains #38. |
| II. Simple | ✅ | Design adds exactly one lib seam + two shared patterns + one feature module; reuses all scaffold plumbing; zero new deps. |
| III. Layer Boundaries | ✅ | `lib/api` (transport: `fetcher`+`apiMutate`) / `features/users/schemas.ts` (contract) / `features/users/api.ts` (typed access) / components (presentation). No fetch/validate in components. |
| IV. Interface-Driven Composition | ✅ | Three narrow reuse-justified seams; shared patterns placed at the documented cross-dashboard reuse point. |
| V. Security/Errors/Observability | ✅ | One-time secrets never cached/logged; metadata-only lists; explicit confirmation + typed gates; error-envelope failure notifications + revalidation; upstream audit trail. |

**Constitution re-check PASSES post-design.** Ready for `/speckit-tasks` (not run here).
