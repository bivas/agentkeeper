# Implementation Plan: Operator Dashboard Frontend Scaffold

**Branch**: `020-frontend-scaffold` | **Date**: 2026-06-21 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `specs/020-frontend-scaffold/spec.md`
**Source issue**: GitHub #33 (parent epic #16, chunk 7.4) — PRD ref FR-002/003/013/020–029

## Summary

Stand up the **production** Operator Dashboard SPA at `web/dashboard/` as an empty-but-shippable foundation that every later tab (Users #34, Sessions #35, Audit #36) builds inside. The deliverable is a Vite 7 + React 19 + TypeScript ~5.9 project that:

1. **Builds, lints, type-checks, and tests clean as an empty shell** with the full developer script set (US1 / FR-001, FR-002).
2. Renders a **Mantine `AppShell`** — header (breadcrumb + operator-identity widget) and navbar (Users / Sessions / Audit `NavLink`s) — with **React Router v7** client-side routing and three empty tab routes (US1 / FR-003, FR-004).
3. Defines the **single SWR + Zod data-fetch boundary** every tab reuses: validate every `dashboard-api` response, surface validation failures as a Mantine notification + raw-payload console log, never pass unvalidated data to components, with `revalidateOnFocus`/`revalidateOnReconnect` on and a per-hook `refreshInterval` seam for live data (US2 / FR-005, FR-006, FR-007).
4. Ships reusable **lib helpers**: URL filter-state ↔ query-param sync, and `localStorage` operator-preference persistence with graceful degradation (US3 / FR-008, FR-009).
5. Packages a **container** (`Dockerfile` + `nginx.conf` + `docker-entrypoint.sh`) that serves the static build and reverse-proxies `/api/*` to a **runtime-configurable** backend address (default `http://dashboard-api:8084`), preserving forwarded-identity headers (US4 / FR-010, FR-011, FR-012).
6. Commits the **styling-convention doc** ("Mantine for components, Tailwind v4 for layout only") and treats the existing CDN prototype files as reference-only (FR-013, FR-014).

This is a **frontend (TypeScript/React/Vite) feature, not a Go service.** The repository constitution is Go-centric; the Constitution Check below maps each principle to its frontend equivalent and explicitly records where Go-specific Technical Standards do not apply, with the toolchain justification pinned by the parent epic #16.

## Technical Context

**Language/Version**: TypeScript ~5.9 (strict), React 19, targeting Node.js 22 LTS as the build/test runtime. Output is ES2022 browser bundles.

**Primary Dependencies** (all pinned by epic #16 §6 — selection is out of scope, FR-014 / spec Assumptions):
- **Build**: Vite 7, `@vitejs/plugin-react`, `@tailwindcss/vite` (Tailwind CSS v4).
- **UI**: Mantine v8 (`@mantine/core`, `@mantine/hooks`, `@mantine/dates`, `@mantine/notifications`), `@tabler/icons-react`, Tailwind CSS v4 (layout only).
- **Routing**: React Router v7 (chosen over TanStack Router — see research R2).
- **Data/validation**: SWR, Zod v4, Day.js.
- **Reserved for later tabs** (installed by the scaffold so tab features add zero deps): Framer Motion, Recharts, `@xyflow/react` + dagre, `@dnd-kit/{core,sortable,utilities}`, react-markdown + remark-gfm.
- **Tooling**: ESLint 9 (flat config; `typescript-eslint`, `eslint-plugin-react-hooks`, `eslint-plugin-react-refresh`), Prettier 3, Vitest 4 + jsdom + `@testing-library/react` + `@testing-library/jest-dom` + `@testing-library/user-event`, `@vitest/coverage-v8`.

**Storage**: No database and no server-side storage. Client-side state only — browser `localStorage` for operator preferences (saved views, polling preference) and URL query parameters for shareable filter state.

**Testing**: Vitest 4 (`jsdom` environment) + Testing Library + jest-dom + user-event; coverage via `@vitest/coverage-v8`. Mantine requires `matchMedia`/`ResizeObserver` polyfills in the test setup file.

**Target Platform**: Evergreen browsers (SPA). Runtime artifact is an OCI container image (nginx) deployed on Kubernetes alongside the `dashboard-api` BFF.

**Project Type**: Web frontend (single-page application). New project rooted at `web/dashboard/`; backend services are untouched (spec Assumptions).

**Performance Goals**: Scaffold-level, not a hot path. Targets: clean cold install + `build` + `lint` + `test` on the empty shell with zero errors (SC-001); first-run navigation across all three routes works (SC-002); Vite dev server start with HMR for developer iteration. No specific p95/throughput budget (no business logic ships here).

**Constraints**:
- **Runtime configurability** (FR-011): API base address set at container start via env (default applied when unset) — **no rebuild**. The SPA only ever calls same-origin `/api/*`; nginx owns the upstream.
- **Header fidelity** (FR-012): nginx preserves inbound `X-Forwarded-*` / operator-identity headers and MUST NOT fabricate them.
- **Styling boundary** (FR-013): Mantine owns component styling; Tailwind owns layout only (Tailwind preflight disabled to avoid clobbering Mantine base styles — research R5).
- **No silent failure** (FR-006): a response that fails Zod validation is never rendered; it produces a notification + a logged raw payload and surfaces as an SWR error.
- **Prototype is reference-only** (FR-014): the existing `web/dashboard/*.{html,jsx,js,css}` CDN files are the visual reference (#39), not the shipping artifact.

**Scale/Scope**: One SPA project; 3 empty tab routes; 1 AppShell layout; 1 SWR+Zod fetch boundary module; 2 lib helper modules (URL-sync, localStorage); 1 runtime config seam; container packaging (3 files: Dockerfile, nginx.conf, docker-entrypoint.sh); 1 convention doc; ESLint/Prettier/Vitest configs; ~8 npm scripts. No backend, no DB, no domain schemas (those ship with the tab features).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

The constitution (`/.specify/memory/constitution.md` v1.0.0) is written for the Go microservice fleet. This feature is the **TypeScript/React SPA scaffold**, so several **Technical Standards** clauses (Go language, `cobra`, `viper`, `zap`, `golangci-lint`, `gofmt`/`goimports`, the `make build`/`make test`/`make vulncheck` target set) are **Go-runtime-specific and do not literally apply**. They are mapped to their frontend-toolchain equivalents below; the toolchain itself is **pinned by parent epic #16** and is therefore not a free design choice (spec Assumptions). The five **Core Principles** are technology-agnostic and DO apply — mapped here.

**Justified, bounded deviation (C1).** One clause of a Core Principle does not literally apply to a browser SPA: **Principle I's** "every user story MUST have a system test that exercises the story end-to-end **with Testcontainers using realistic runtime dependencies**." Testcontainers is a Go/JVM-style harness for spinning up real backing services around a server process; this scaffold ships no server process and no backing services (no DB, no BFF — those are separate features). The deviation is **bounded** as follows, and is keep-the-frontend-approach by design (it is a documentation/clarity fix, not a redesign):

- **Frontend toolchain equivalents** replace the Go gate set: per-story Vitest + Testing-Library tests (US1 shell/routing, US2 fetch boundary, US3 helpers) plus, for the **container story (US4)**, a `docker build` + `docker run` + `curl` **smoke test** that exercises static serve + `/api/*` proxy + `X-Forwarded-*` header passthrough end-to-end against the running image (`tests/container-smoke.sh`, T025/T030).
- The **repo-level full-stack Testcontainers integration suite** (the dashboard image exercised against the live `dashboard-api` BFF + downstream backends) is **deferred to epic sub-issue #38** and is explicitly out of scope for this scaffold.

This deviation is recorded as a row in **Complexity Tracking** below. No Core Principle is violated — only the Go-specific *mechanism* of one clause is substituted with the frontend equivalent for the container story and deferred (for the full stack) to #38.

| Principle | Status | Frontend application / justification |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS (adapted — **justified, bounded deviation C1**) | TDD holds: Vitest unit/component tests are authored before the module they cover for every user story (fetch-boundary validation, URL-sync round-trip, localStorage round-trip, AppShell route rendering). **Bounded deviation (C1, see callout above + Complexity Tracking):** the constitution's "system test with Testcontainers using realistic runtime dependencies" assumes a Go service with real backing dependencies. For a TS SPA the per-story end-to-end equivalents are: (US1) a build+lint+test gate on the empty shell; (US2) a Testing-Library integration test driving the SWR+Zod fetcher against stubbed valid/invalid payloads; (US3) round-trip helper tests; (US4) a **container build + `docker run` + `curl` smoke test** proving static serve + `/api/*` proxy + `X-Forwarded-*` header passthrough — this is the frontend equivalent that covers the container story end-to-end. The **repo-level full-stack Testcontainers integration suite** that exercises the dashboard against the live BFF + backends is owned by epic sub-issue **#38** and is explicitly out of scope for this scaffold. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Simplest shippable foundation: stock Vite scaffold + the epic-pinned libs, one fetch boundary, two thin helper modules, one nginx container. No state-management framework, no custom router, no design-system wrapper, no SSR. Production-grade: strict TS, ESLint+Prettier gate, validated data boundary, non-root container, runtime config. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Clear seams: **transport** = `src/lib/api/` (SWR fetcher + Zod parse), **domain/config** = Zod schemas + `src/config` runtime-base resolution, **presentation** = `src/app` shell + `src/routes/*` tabs, **infra** = container (nginx proxy). No fetch/validation logic embedded in components; tabs consume the boundary via hooks only. |
| **IV. Interface-Driven Composition** | ✅ PASS | Narrow seams introduced only where reuse demands: a single generic `useValidatedSWR<T>(key, schema, opts)` hook, a `urlFilterState` helper, and a `preferences` (localStorage) helper. No speculative abstraction — domain schemas/services for Users/Sessions/Audit are deferred to their tab features. |
| **V. Security, Errors, and Observability** | ✅ PASS (adapted) | Security: nginx preserves (never fabricates) forwarded-identity headers (FR-012); non-root runtime; no secrets in the image; runtime-injected upstream. Errors: Zod failures are explicit — notification + raw-payload log + SWR error state; no silent render of unvalidated data (FR-006); localStorage failures degrade gracefully without breaking the app. **Go-specific deviation:** OpenTelemetry client instrumentation is mandated "in every service"; an in-browser OTel tracer is **not pinned by epic #16** and adding one now would be speculative (Principle II). Observability for the scaffold is structured `console` logging of validation failures + Mantine user-visible notifications; backend/BFF spans cover the request path. A browser RUM/OTel decision is deferred to a future feature. |

**Result: Constitution Check PASSES.** The deviations are (a) Go-runtime-specific Technical Standards that cannot apply to a TS SPA and (b) one bounded clause of Principle I (Testcontainers system test) substituted with a container smoke test for US4 and deferred (full-stack) to **#38** — the **justified, bounded deviation (C1)** documented above. Each is mapped to a frontend equivalent and recorded in **Complexity Tracking**. No principle is violated.

## Project Structure

### Documentation (this feature)

```text
specs/020-frontend-scaffold/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Existing feature specification
├── research.md          # Phase 0 output — 12 design decisions
├── data-model.md        # Phase 1 output — client-side type/state shapes
├── quickstart.md        # Phase 1 output — reviewer end-to-end walkthrough
├── contracts/
│   ├── dev-scripts.md          # package.json script contract (8 scripts)
│   ├── app-shell.md            # AppShell + router + 3-route contract
│   ├── fetch-boundary.md       # SWR + Zod fetcher contract
│   ├── lib-helpers.md          # URL filter-sync + localStorage helper contracts
│   ├── container-runtime.md    # Dockerfile + nginx + entrypoint contract
│   └── styling-convention.md   # Mantine-vs-Tailwind rule (FR-013/FR-024)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by this command)
```

### Source Code (repository root)

Additions only; backend services and existing `deploy/` are untouched. The CDN prototype is relocated under `prototype/` (reference-only) so the Vite project can own the `web/dashboard/` root (research R1).

```text
web/dashboard/                               # NEW — production SPA root
├── package.json                             # deps + 8 scripts (FR-002/FR-029)
├── package-lock.json                        # npm lockfile (reproducible installs)
├── tsconfig.json / tsconfig.app.json / tsconfig.node.json
├── vite.config.ts                           # react + @tailwindcss/vite + Vitest config
├── vitest.setup.ts                          # jsdom polyfills (matchMedia, ResizeObserver) + jest-dom
├── eslint.config.js                         # ESLint 9 flat config
├── .prettierrc.json / .prettierignore
├── .dockerignore
├── index.html                               # Vite entry
├── Dockerfile                               # multi-stage node build → nginx runtime (FR-010)
├── nginx.conf                               # static serve + /api/* proxy + header passthrough (FR-012)
├── docker-entrypoint.sh                     # runtime API-base injection (FR-011)
├── CONTRIBUTING-styling.md                  # Mantine-vs-Tailwind convention (FR-013/FR-024)
├── public/
├── src/
│   ├── main.tsx                             # MantineProvider + Notifications + Router bootstrap
│   ├── index.css                            # Tailwind v4 import (preflight off) + Mantine layers
│   ├── app/
│   │   ├── AppShell.tsx                     # header (breadcrumb + operator identity) + navbar (FR-003)
│   │   ├── routes.tsx                       # route table: /users /sessions /audit (FR-004)
│   │   └── OperatorIdentity.tsx             # header identity widget (placeholder)
│   ├── routes/
│   │   ├── UsersRoute.tsx                    # empty placeholder
│   │   ├── SessionsRoute.tsx                 # empty placeholder
│   │   └── AuditRoute.tsx                    # empty placeholder
│   ├── config/
│   │   └── runtime.ts                        # API base ('/api') + per-view refresh defaults
│   └── lib/
│       ├── api/
│       │   ├── fetcher.ts                    # fetch + Zod parse + notify-on-failure (FR-005/006)
│       │   ├── useValidatedSWR.ts            # SWR hook seam w/ refreshInterval (FR-007)
│       │   └── errors.ts                     # ValidationError type
│       ├── url/
│       │   └── filterState.ts                # filter ↔ query-param sync (FR-008)
│       └── storage/
│           └── preferences.ts                # localStorage helpers, graceful degrade (FR-009)
├── tests/                                    # OR co-located *.test.tsx — see research R9
│   ├── app/appshell.test.tsx                 # US1: shell + 3-route navigation
│   ├── lib/fetcher.test.ts                   # US2: valid → data; invalid → notify+log+error
│   ├── lib/filterState.test.ts               # US3: URL round-trip
│   └── lib/preferences.test.ts               # US3: storage round-trip + degrade
└── prototype/                                # MOVED — reference-only CDN files (FR-014, #39)
    ├── AgentKeeper Console.html
    ├── app.jsx
    ├── data.js
    └── styles.css
```

**Structure Decision**: The production SPA owns `web/dashboard/` (issue #33 wording) with a conventional Vite layout (`src/` feature folders + co-located/`tests/` Vitest specs). The four existing CDN prototype files are **relocated into `web/dashboard/prototype/`** — they remain in-repo as the visual reference (#39) but are excluded from the Vite build, ESLint, and Prettier so they cannot be mistaken for or break the shipping artifact (FR-014). `src/lib/` is split into `api/` (transport), `url/` and `storage/` (cross-cutting helpers) to make the Principle III layer seams explicit. Container files (`Dockerfile`, `nginx.conf`, `docker-entrypoint.sh`) live at the project root so the image build context is `web/dashboard/`. Repo-level Kustomize wiring and the `make dashboard-*` targets are owned by epic sub-issues #37/#38 and are out of scope here.

## Complexity Tracking

> The "violations" are (1) Go-runtime-specific **Technical Standards** that cannot apply to a TypeScript SPA, and (2) the **justified, bounded deviation (C1)** from the Testcontainers-system-test clause of **Core Principle I**. The feature toolchain is pinned by parent epic #16, so these are constraints, not free choices.

| Constitution clause | Why it does not apply literally here | Frontend equivalent adopted (epic #16-pinned) |
|---|---|---|
| **Principle I — system test "with Testcontainers using realistic runtime dependencies" per story** (C1, bounded deviation) | This scaffold ships no server process and no backing services (no DB/BFF — separate features), so a Testcontainers harness has nothing realistic to stand up at this layer | **Container story (US4)** covered end-to-end by a `docker build` + `docker run` + `curl` smoke test (static serve + `/api/*` proxy + `X-Forwarded-*` passthrough; T025/T030). Other stories use Vitest + Testing-Library. **Full-stack Testcontainers integration suite deferred to epic sub-issue #38.** |
| Language = Go; `cobra` CLI; `viper` config | This is a browser SPA, not a Go service or CLI | TypeScript ~5.9 + React 19 + Vite 7; config = Vite env + nginx runtime injection |
| `zap` structured logging; OpenTelemetry client in every service | No Go process; in-browser OTel not pinned by #16 — adding it now is speculative (Principle II) | Structured `console` logging of validation failures + Mantine user notifications; backend spans cover the request path; browser RUM deferred |
| `golangci-lint`, `gofmt`/`goimports` | No Go source in this project | ESLint 9 (flat) + Prettier 3 (FR-022) |
| Go `testing` + `testify` | No Go test binary | Vitest 4 + Testing Library + jsdom (FR-021) |
| `make build/test/test-system/lint/fmt/vulncheck/all` targets | This project builds with Vite/npm, not `make` | npm scripts `dev/build/lint/format/preview/test/test:watch/test:coverage` (FR-029); repo `make dashboard-{build,lint,test}` wiring = **#38** |

No new abstraction beyond the three intentional seams (validated-SWR hook, URL-filter helper, preferences helper), each justified by reuse across all later tabs.

---

## Validation Gate (Feature Completion)

Because the constitution's `make` gates are Go-specific, this feature's completion is gated on the frontend equivalents, run from `web/dashboard/`:

1. **Clean install + empty-shell gate** (SC-001, FR-001): `npm ci` then `npm run lint`, `npm run test`, and `npm run build` (which runs `tsc -b && vite build`) MUST all exit 0 on the empty shell.
2. **Script completeness** (FR-002/FR-029, AC US1#3): all eight scripts (`dev`, `build`, `lint`, `format`, `preview`, `test`, `test:watch`, `test:coverage`) MUST be present and runnable.
3. **Shell + routing** (SC-002, FR-003/FR-004): `appshell.test.tsx` MUST prove the shell renders (header breadcrumb + operator-identity region, navbar) and navigation across `/users`, `/sessions`, `/audit` works.
4. **Fetch boundary** (SC-003, FR-005/006/007): `fetcher.test.ts` MUST prove valid payloads reach the component, invalid payloads trigger a notification + raw-payload log + SWR error (never rendered), and the `refreshInterval` seam is exposed.
5. **Helpers** (SC-004, FR-008/009): URL filter-state and localStorage preference round-trip tests MUST pass, including graceful degradation when storage is unavailable.
6. **Container** (SC-005, FR-010/011/012): `docker build` then `docker run` with a custom API-base env MUST serve the static app and proxy `/api/*` to the configured upstream (no rebuild), preserving `X-Forwarded-*` headers; with the env unset, the default upstream MUST be used.
7. **Convention doc** (FR-013/FR-024): `CONTRIBUTING-styling.md` MUST state the Mantine-for-components / Tailwind-for-layout-only rule.

These seven items will be reproduced as the Validation Gate section of `tasks.md`.

---

## Phase 0 — Research

See [research.md](./research.md) for the twelve consolidated decisions. Highlights:

- **R1 — Project location & prototype coexistence**: Vite app at `web/dashboard/`; relocate the four CDN files to `web/dashboard/prototype/` (reference-only, excluded from build/lint).
- **R2 — Router**: React Router v7 (declarative, smallest footprint for a 3-tab shell) over TanStack Router.
- **R3 — Fetch+validation boundary**: SWR global config (`revalidateOnFocus`/`revalidateOnReconnect` on) + a `useValidatedSWR<T>(key, schema, { refreshInterval? })` hook whose fetcher Zod-parses every response; on `ZodError` → Mantine notification + `console.error(rawPayload)` → throw so SWR exposes `error`.
- **R4 — Validation library**: Zod v4 (epic-pinned).
- **R5 — Styling boundary**: Mantine components + Tailwind v4 via `@tailwindcss/vite`, **preflight disabled**, layered after Mantine; convention doc enforces "layout-only" Tailwind.
- **R6 — Runtime API base injection**: app calls same-origin `/api/*`; nginx proxies to `$DASHBOARD_API_URL` (default `http://dashboard-api:8084`) templated by `docker-entrypoint.sh` (`envsubst`). No build-time bake.
- **R7 — localStorage helpers**: typed JSON get/set, namespaced `ak-*` keys, try/catch graceful degradation (quota/unavailable/private-mode).
- **R8 — URL filter-state sync**: helper over React Router `useSearchParams`; serialize a typed filter object ↔ query params, round-trip safe.
- **R9 — Test strategy/layout**: Vitest + jsdom + Testing Library; `vitest.setup.ts` polyfills `matchMedia`/`ResizeObserver`; per-story specs.
- **R10 — Runtime & package manager**: Node 22 LTS + npm (lockfile committed).
- **R11 — Container**: multi-stage `node:22-alpine` build → `nginx:1.27-alpine` runtime; non-root; listens on 8080.
- **R12 — Notifications**: `@mantine/notifications` as the user-visible validation-failure surface.

## Phase 1 — Design & Contracts

See:
- [data-model.md](./data-model.md) — client-side shapes: `RuntimeConfig`, `NavRoute`, `ValidatedFetchResult`/`ValidationError`, `FilterState`, `OperatorPreference`, plus the deferred domain-schema note.
- [contracts/dev-scripts.md](./contracts/dev-scripts.md) — the eight npm scripts, exact commands, expected exit behavior.
- [contracts/app-shell.md](./contracts/app-shell.md) — AppShell regions, route table, navigation behavior.
- [contracts/fetch-boundary.md](./contracts/fetch-boundary.md) — `fetcher`/`useValidatedSWR` signatures, validation+notify+log+error contract, refresh seam.
- [contracts/lib-helpers.md](./contracts/lib-helpers.md) — URL filter-state sync + localStorage preference helper APIs.
- [contracts/container-runtime.md](./contracts/container-runtime.md) — Dockerfile/nginx/entrypoint env contract, default, proxy + header passthrough.
- [contracts/styling-convention.md](./contracts/styling-convention.md) — the Mantine-vs-Tailwind rule the shipped `CONTRIBUTING-styling.md` must state.
- [quickstart.md](./quickstart.md) — reviewer-facing end-to-end walkthrough mapping to SC-001…SC-005.
- Agent context — `.cursor/rules/specify-rules.mdc` SPECKIT block updated to reference this plan.

### Post-design Constitution Re-check

| Principle | Status after design | Notes |
|---|---|---|
| I. Test-First | ✅ | Each contract has a named Vitest spec authored before its module; US4 has a container smoke step. Full-stack Testcontainers remains #38. |
| II. Simple | ✅ | Design adds exactly the epic-pinned libs, one fetch hook, two helpers, one nginx image, one convention doc. No extra frameworks. |
| III. Layer Boundaries | ✅ | `lib/api` (transport) / `config` + Zod schemas (domain/config) / `app` + `routes` (presentation) / container (infra) seams are explicit; components never fetch/validate directly. |
| IV. Interface-Driven Composition | ✅ | Three narrow, reuse-justified seams; domain schemas deferred to tab features (no speculation). |
| V. Security/Errors/Observability | ✅ | Header passthrough, non-root image, runtime config; explicit Zod-failure handling (notify+log+error, no silent render); graceful storage degradation. Browser OTel deferred (documented). |

**Constitution re-check PASSES post-design.** Ready for `/speckit-tasks`.
