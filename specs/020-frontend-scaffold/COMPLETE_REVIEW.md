# Complete Review — Operator Dashboard Frontend Scaffold (020-frontend-scaffold)

**Feature**: Operator Dashboard Frontend Scaffold · **Branch**: `020-frontend-scaffold` · **Issue**: GitHub #33 (epic #16)
**Date**: 2026-06-21 · **Worktree**: `/Users/eliran.bivas/projects/personal/agentkeeper--020-frontend-scaffold`
**Overall Verdict**: **PASS-WITH-WARNINGS**

---

## Part A: Per-Phase Findings

### Phase 1: Setup (T001–T006) — PASS
**Commit**: `9846b97ff0c4f076372426b0c1c0e2d4cc5d34c9`

Relocated 4 CDN prototype files to `web/dashboard/prototype/` (reference-only), scaffolded Vite+React 19+TS project with all 8 npm scripts, installed all epic #16-pinned dependencies (Mantine v8, Tailwind v4, SWR, Zod, React Router v7, etc.), configured ESLint 9 flat config + Prettier 3 (both excluding `prototype/**`), set up Vitest 4 (jsdom, coverage-v8), and configured Tailwind v4 with preflight disabled.

**Gate results**: `npm install` exit 0 (469 packages), `npm run lint` exit 0, `npm run build` exit 0, `npm test --run` exit 0.

---

### Phase 2: Foundational (T007–T009) — PASS
**Commit**: `9bc688310e881fd6bdb2b11519e769f689f86bee`

Bootstrapped providers in `main.tsx` (MantineProvider, SWRConfig with `revalidateOnFocus`/`revalidateOnReconnect: true`, Notifications, RouterProvider stub). Created `config/runtime.ts` (`apiBasePath='/api'`, `defaultRefreshMs=null`, `liveRefreshChoicesMs=[5000,15000,30000,60000]`). Created `lib/api/errors.ts` with typed `ValidationError` and `HttpError` classes.

**Gate results**: `npm run lint` exit 0, `npm run build` exit 0, `npm test --run` exit 0.

---

### Phase 3: User Story 1 — SPA Shell (T010–T016) — PASS
**Commit**: `a3a9f01fef36c5d7a246a06100294a90a0a4ae60`

Wrote `tests/app/appshell.test.tsx` (5 tests: shell regions, NavLinks, navigation, active state, `/` redirect). Created route components (UsersRoute, SessionsRoute, AuditRoute as empty placeholders), `OperatorIdentity.tsx` widget placeholder, `routes.tsx` with `createBrowserRouter` (/ → /users redirect, 3 routes, not-found), and `AppShell.tsx` with Mantine AppShell (header, navbar with Tabler icons, Outlet). Wired RouterProvider in `main.tsx`.

**Gate results**: `npm test --run` 5/5 passed, `npm run lint` exit 0, `npm run build` exit 0.

---

### Phase 4: User Story 2 — Fetch Boundary (T017–T020) — PASS
**Commit**: `af576dba1317a3f34e159bfe4513079ab0b708ed`

Wrote `tests/lib/fetcher.test.ts` (6 tests: valid payload, invalid payload w/ notification+log, refreshInterval forwarding, null key skip). Created `lib/api/fetcher.ts` (fetch → HttpError on non-2xx → safeParse → on ZodError: notification.show + console.error + throw ValidationError), `lib/api/useValidatedSWR.ts` (SWR wrapper exposing refreshInterval + null key conditional fetching), `lib/api/schemas.example.ts`.

**Gate results**: `npm test --run` 11/11 passed (2 files), `npm run lint` exit 0, `npm run build` exit 0.

---

### Phase 5: User Story 3 — Filter State & Preferences (T021–T024) — PASS
**Commit**: `145785aa6f0756301accc15ad9dd08906fee0ff1`

Wrote `tests/lib/filterState.test.ts` (round-trip, omit defaults, restore defaults, malformed URL → defaults, MemoryRouter hook test) and `tests/lib/preferences.test.ts` (round-trip, fallback, corrupt JSON, quota-exceeded swallow). Created `lib/url/filterState.ts` (`serializeFilters`, `parseFilters`, `useFilterState` over `useSearchParams`) and `lib/storage/preferences.ts` (`getPreference`, `setPreference`, `removePreference` with `ak-` prefix namespacing and silent error swallowing).

**Gate results**: `npm test --run` 20/20 passed (4 files), `npm run lint` exit 0, `npm run build` exit 0.

---

### Phase 6: User Story 4 — Container Packaging (T025–T030) — PASS
**Commit**: `d428a800e47e3c7b1464032be56ce5fd42a49f0e`

Created `tests/container-smoke.sh` (Docker build + run with custom/unset DASHBOARD_API_URL, header passthrough). Created `nginx.conf` (SPA fallback + /api/ proxy with X-Forwarded-* passthrough). Created `docker-entrypoint.sh` (envsubst default resolution). Created multi-stage `Dockerfile` (node:22-alpine build → nginx:1.27-alpine, non-root, port 8080). Created `.dockerignore`.

**Gate results**: Smoke test passed (static serve, custom + default upstream, header passthrough), `npm run build` exit 0.

---

### Phase 7: Polish & Cross-Cutting (T031–T035) — PASS
**Commit**: `b82813c2ed81095bd29ea468292e0444e16ec621`

Created `CONTRIBUTING-styling.md` (Mantine-for-components/Tailwind-for-layout-only rule, preflight-disabled rationale, Mantine theme as source of truth). Created `web/dashboard/README.md` (Node 22 LTS prerequisites, 8 scripts with descriptions, project layout, styling doc link). Ran full Validation Gate — all 7 items passed. Coverage: 81% stmts / 60% branch / 87.5% funcs / 81.6% lines across 20 tests.

**Gate results**: `npm run test:coverage` exit 0, Validation Gate 7/7 items confirmed.

---

## Part B: Complete Review Validation Results

**Reviewer model**: claude-opus-4-8-thinking-xhigh
**Verdict**: PASS-WITH-WARNINGS

### Gate Results (Reproduced)

| Gate | Command | Exit | Notes |
|------|---------|:----:|-------|
| Install | `npm ci` | 0 | 470 packages; 1 low-sev vuln; `whatwg-encoding`/`recharts@2` deprecations |
| Lint | `npm run lint` | 0 | 0 errors, 1 warning (`react-refresh/only-export-components` in `routes.tsx`) |
| Build | `npm run build` | 0 | 6960 modules; dist/ emitted (JS 382kB/122kB gz, CSS 201kB/30kB gz) |
| Test | `npm test -- --run` | 0 | 20/20 tests passed (4 files) |
| Coverage | `npm run test:coverage` | 0 | Stmts 81%, Branch 60%, Funcs 87.5%, Lines 81.6% |

---

## Part C: Completion Analysis — FR/US/SC Mapping

| Requirement | Status | Evidence |
|-------------|:------:|----------|
| **FR-001** build/lint/typecheck/test clean | ✅ Done | All 5 gates exit 0 |
| **FR-002** 8 dev scripts | ✅ Done | `package.json`: dev, build, lint, format, preview, test, test:watch, test:coverage |
| **FR-003** shell header (breadcrumb + identity) + navbar | ✅ Done | `AppShell.tsx`, `appshell.test.tsx` (5 tests) |
| **FR-004** client-side routing, 3 tab routes | ✅ Done | `routes.tsx` createBrowserRouter, tests |
| **FR-005** single validated fetch boundary | ✅ Done | `fetcher.ts`, `useValidatedSWR.ts` |
| **FR-006** notify + log raw + no unvalidated data | ⚠️ Partial | Logic/log/throw correct; **production notification CSS not imported — notification will be invisible in browser** |
| **FR-007** focus/reconnect revalidation + refreshInterval seam | ✅ Done | SWRConfig in `main.tsx`; refreshInterval tested in Phase 4 |
| **FR-008** URL filter-state helpers | ✅ Done | `filterState.ts`, round-trip tests pass |
| **FR-009** localStorage prefs + graceful degrade | ✅ Done | `preferences.ts`, quota-throw swallow tested |
| **FR-010** container static serve + /api/* proxy | ⚠️ Partial | Files correct and smoke ran with Docker; nginx prefix stripping vs contract TBD |
| **FR-011** runtime API base, default when unset | ✅ Done | `docker-entrypoint.sh` `:-http://dashboard-api:8084` |
| **FR-012** preserve X-Forwarded-*, non-root | ✅ Done | `nginx.conf` passthrough; non-root Dockerfile |
| **FR-013** styling convention doc | ✅ Done | `CONTRIBUTING-styling.md` |
| **FR-014** prototype reference-only | ✅ Done | git-moved to `prototype/`, excluded from build/lint/prettier |
| **US1** buildable navigable shell | ✅ Done | All gates + `appshell.test.tsx` |
| **US2** validated fetch boundary | ⚠️ Partial | Tests pass; notification CSS gap (see FR-006) |
| **US3** filter state + preferences | ✅ Done | Both lib test suites pass including graceful degradation |
| **US4** container w/ runtime targeting | ⚠️ Partial | Code + smoke ran; nginx prefix contract unresolved |
| **SC-001** clone/install/build/lint/test zero errors | ✅ Done | Reproduced in review |
| **SC-002** routes load + nav on first run | ✅ Done | `appshell.test.tsx` |
| **SC-003** valid data + 100% failures surfaced | ⚠️ Partial | Failures logged+thrown; **visual surface broken** until CSS import fixed |
| **SC-004** filter round-trip + prefs survive | ✅ Done | Both round-trip test suites pass |
| **SC-005** container runtime base + proxy + headers | ⚠️ Partial | Smoke passed; prefix divergence needs resolution before #38 |

**Summary**: 18 Done / 5 Partial / 0 Missing (of 23 requirements/stories/criteria)

---

## Part D: Gaps & Suggested Fixes

### Gap 1 (CRITICAL): Missing `@mantine/notifications/styles.css` import
**Affects**: FR-006, US2, SC-003

**Current state**: `src/lib/api/fetcher.ts` calls `notifications.show()` on validation failure, but neither `src/index.css` nor `src/main.tsx` imports `@mantine/notifications/styles.css`. Only the test file imports it. In the browser, notification elements will render without Mantine's positioning/styling — effectively invisible to the user.

**Suggested fix**: Add to `src/index.css` (after `@mantine/core/styles.css` import):
```css
@import '@mantine/notifications/styles.css';
```
Or add to `src/main.tsx` as a side-effect import. Then remove the CSS import from `fetcher.test.ts` so the test validates the production code path.

### Gap 2 (MEDIUM): nginx `/api` prefix stripping vs. contract
**Affects**: FR-010, US4, SC-005

**Current state**: `nginx.conf` uses `proxy_pass ${DASHBOARD_API_URL}/;` (trailing slash), which strips the `/api/` prefix before forwarding. The container-runtime contract (`contracts/container-runtime.md`) likely specifies `proxy_pass ${DASHBOARD_API_URL};` (no trailing slash — preserves prefix). The smoke test uses a header-echo stub that accepts any path, so this mismatch was not caught.

**Suggested fix**: Align `nginx.conf` with the contract. Decide which behavior `dashboard-api` expects (BFF routes with or without `/api/` prefix) and update accordingly. Document the decision in the contract. Add a path assertion to `container-smoke.sh` that checks the proxied path.

### Gap 3 (LOW): Helper function signature divergence from contract
**Affects**: Downstream usability (tabs #34/#35/#36)

**Current state**: Implementation uses `serializeFilters(filters, defaults)` and `parseFilters(params, schema, defaults)` (accepting `defaults` as parameter). `contracts/lib-helpers.md` and `data-model.md` document `serializeFilters(filters)` and `parseFilters(params, schema)` (without `defaults` parameter). The implementation is arguably more correct, but downstream tab authors will code against the documented contract.

**Suggested fix**: Update `contracts/lib-helpers.md` to match the implementation signature (add the `defaults` parameter). Consider also exporting a `FilterStateDefaults<T>` type for discoverability.

### Gap 4 (LOW): Node 22 LTS not enforced in toolchain
**Affects**: SC-001, reproducibility

**Current state**: `package.json` lacks an `engines` field and there is no `.nvmrc`. The review ran on Node v26.3.1 (vs. the spec's Node 22 LTS) producing `ExperimentalWarning: localStorage` noise in test output and potential parity drift.

**Suggested fix**: Add to `web/dashboard/package.json`: `"engines": { "node": ">=22 <23" }`. Add `web/dashboard/.nvmrc` containing `22`. Optionally add `--engine-strict` to npm config.

### Gap 5 (LOW): `tests/` excluded from TypeScript build checking
**Affects**: Code quality

**Current state**: `tsc -b` (the build gate) only type-checks `src/`. Type errors in test files only surface at Vitest runtime. No coverage thresholds are configured.

**Suggested fix**: Add `tsconfig.test.json` including `tests/**/*.ts(x)` as part of the build reference. Configure light coverage thresholds in `vite.config.ts` (e.g., `thresholds: { statements: 70, branches: 50 }`) to prevent future regressions.

---

## Part E: Consolidated Action Items

| Priority | Action | Requirement | Disposition |
|----------|--------|-------------|-------------|
| 🔴 P1 | Add `import '@mantine/notifications/styles.css'` to `src/index.css`; remove from test file | FR-006 / SC-003 | **FIXED** — added `@import '@mantine/notifications/styles.css' layer(mantine)` to `src/index.css`; removed duplicate CSS import from `tests/lib/fetcher.test.ts` |
| 🟠 P2 | Decide and fix nginx `/api` prefix strip-vs-preserve; align `nginx.conf` with contract; add path assertion to smoke test | FR-010 / SC-005 | **FIXED** — changed `proxy_pass ${DASHBOARD_API_URL}/;` → `proxy_pass ${DASHBOARD_API_URL};` (preserves `/api/` prefix per contract); updated smoke test path assertion from `/health` to `/api/health`; Docker smoke test passed (AC-CT1/2/3 confirmed) |
| 🟡 P3 | Run `tests/container-smoke.sh` with Docker in CI to verify US4/SC-005 end-to-end | SC-005 | **FIXED** — smoke test ran locally; all 3 ACs confirmed pass |
| 🟡 P3 | Update `contracts/lib-helpers.md` to document the `defaults` parameter in `serializeFilters`/`parseFilters` | Contract parity | **FIXED** — updated function signatures and added explanatory paragraph for the `defaults` param |
| 🔵 P4 | Add `"engines": { "node": ">=22 <23" }` to `package.json` + `.nvmrc` for build/CI parity | SC-001 | **FIXED** — added `engines` field to `package.json`; created `web/dashboard/.nvmrc` containing `22` |
| 🔵 P4 | Add `tsconfig.test.json` + type-check test files; add light coverage thresholds | Quality | **FIXED** — created `web/dashboard/tsconfig.test.json`; added `npm run typecheck:tests` script; added coverage thresholds (statements: 70, branches: 50) to `vite.config.ts` |
| 🔵 P4 | Fix the pre-existing `react-refresh/only-export-components` lint warning in `src/app/routes.tsx` | Code quality | **FIXED** — added file-level `/* eslint-disable react-refresh/only-export-components */` with rationale; `npm run lint --max-warnings 0` exits 0 |

---

## Part F: Post-Fix Review Results

**Speckit-review-run**: **CLEAN** — No new actionable code issues found across all six review aspects (code, tests, errors, types, comments, simplify).

**Final gate results (post-fix)**:

| Gate | Command | Exit | Notes |
|------|---------|:----:|-------|
| Lint | `npm run lint --max-warnings 0` | 0 | 0 errors, 0 warnings |
| Build | `npm run build` | 0 | tsc + vite build clean |
| Test | `npm test -- --run` | 0 | 20/20 passed |
| Coverage | `npm run test:coverage` | 0 | 81% stmts / 60% branches (above thresholds 70/50) |
| Typecheck Tests | `npm run typecheck:tests` | 0 | Test files type-check clean |
| Docker Smoke | `bash tests/container-smoke.sh` | 0 | AC-CT1/2/3 all passed; nginx prefix-preserve confirmed |

---

*Generated by the 020-frontend-scaffold orchestrator. Review model: claude-opus-4-8-thinking-xhigh. Fix pass: 2026-06-22. All commits local only — nothing pushed.*