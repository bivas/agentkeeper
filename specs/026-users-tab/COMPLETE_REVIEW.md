# Complete Review & Validation Report

**Feature**: Operator Dashboard — Users Tab (Client Lifecycle UI)
**Spec**: `specs/026-users-tab/`
**Report path**: `specs/026-users-tab/COMPLETE_REVIEW.md` (this file)
**Log directory**: `/tmp/speckit-pipeline-026-users-tab-20260701-161616`
**Intermediates**:
- Verify:  `/tmp/speckit-pipeline-026-users-tab-20260701-161616/complete-review-verify.md`
- Review:  `/tmp/speckit-pipeline-026-users-tab-20260701-161616/complete-review-review.md`
- Logs:    `/tmp/speckit-pipeline-026-users-tab-20260701-161616/complete-review-logs.md`
- Live gate run: `/tmp/speckit-pipeline-026-users-tab-20260701-161616/live-validation-run.log`
**Issue**: [github.com/bivas/agentkeeper#34](https://github.com/bivas/agentkeeper/issues/34) — "[web/dashboard] Users tab — client lifecycle UI (chunk 7.5)" (parent epic [#16](https://github.com/bivas/agentkeeper/issues/16))
**Date**: 2026-07-01
**Branch**: `026-users-tab`
**Verdict**: **PASS** (with 1 documented, by-design PARTIAL item + advisories — none blocking; see §13 for the wave-3 post-validation pass)

> **§13 update note**: a further post-validation pass on `029-wave3-integration` (below,
> §13) found and fixed a real N+1/all-or-nothing regression in §12's FR-001 fix, plus a
> correlation-ID propagation gap underpinning AC-01's "authoritative proof" claim. Both
> are now fixed and covered by new tests. Full history is preserved in
> `COMPLETE_REVIEW.previous.md` (this file, pre-§13).

> **Methodology note.** This feature was produced by ad-hoc sub-agent orchestration (paired implement/commit Task invocations per phase), not the `speckit-pipeline` script, so there was no pre-existing `/tmp/speckit-pipeline-*` log directory. A fresh `LOG_DIR` was created for this review, and the three review pillars (verify / review / log-analysis) were executed directly and **read-only** (no code edits, no `git push`, no GitHub issue edits). The log-analysis pillar used `git log` on branch `026-users-tab` (11 feat commits) plus a fresh live `npm run lint && npm run build && npm run test && npm run typecheck:tests` from `web/dashboard/` as its primary evidence.

---

## 1. Speckit Verify (sub-agent A)

**VERDICT: PASS** — full output: `/tmp/speckit-pipeline-026-users-tab-20260701-161616/complete-review-verify.md`

The feature's own Validation Gate (plan.md / tasks.md) was executed live from `web/dashboard/`:

| Gate item | Result |
|---|:--:|
| `npm run lint` exit 0 | ✅ (0 errors, 1 warning) |
| `npm run build` (`tsc -b && vite build`) exit 0 | ✅ |
| `npm run test` exit 0 | ✅ **79/79 tests, 17 files** |
| `npm run typecheck:tests` exit 0 | ✅ |
| Per-story integration tests US1–US8 | ✅ |
| Security assertions (no secret in cache/localStorage/console; typed & ack gates) | ✅ |
| Zero new dependencies | ✅ (`package.json`/lock unchanged vs merge-base) |

All 58 tasks (T001–T058) across all 11 phases are `[X]` and trace to a committed file and a test. Constitution check (frontend-adapted) passes; the only deviations are the two documented, by-design deferrals (R7, C1); **R8 (server-side sort) was resolved in wave-3 integration** (see §12).

## 2. Speckit Review (sub-agent B)

**VERDICT: PASS** — full output: `/tmp/speckit-pipeline-026-users-tab-20260701-161616/complete-review-review.md`

- **Code quality / layer boundaries**: ✅ — every mutation routes through `runMutation`; every read through a typed `api.ts` hook; no `fetch` in components (Principle III upheld). US8 audit (T053–T053d) holds — no notify/revalidate drift.
- **Error handling**: ✅ — `apiMutate` parses the error envelope → `HttpError`, generic fallback on unparseable body; every read surface has an explicit error + Retry (re-issues identical request); `404`-already-gone paths revalidate to true state.
- **Types**: ✅ — Zod schemas are the single source of client types; `ApiKeySummary` omits `key`; sensitive creates always `sensitive: true`.
- **Tests**: ✅ — strong security specs (cache + `localStorage` + `console` scanned for the raw secret post-dismiss); typed/ack gates unit-tested; Phase 11 fixed the `list.test.tsx` pagination race with `waitFor()`.
- **Advisories (LOW, non-blocking)**: (1) lint `exhaustive-deps` warning at `UsersListRoute.tsx:33`; (2) vite chunk-size advisory (main JS 617 kB); (3) `RegisterClientDialog` sends un-trimmed metadata values (filters blanks only); (4) `quickstart.md` §3 heading duplicated. Plus one cosmetic contract-naming mismatch (`onMutated` vs `revalidate`) — behavior-identical.

## 3. Log Analysis (sub-agent C)

**VERDICT: PASS** — full output: `/tmp/speckit-pipeline-026-users-tab-20260701-161616/complete-review-logs.md`

```
─── 1. EXECUTION ERRORS ──────────────────────────
  [PASS] No unresolved errors (lint/build/test/typecheck all exit 0)
  [INFO] 1 dev-time error resolved: list.test.tsx pagination race fixed in
         Phase 11 (70cb79a) via waitFor(); no flake on re-run (79/79).
─── 2. RISKY FILES ───────────────────────────────
  [PASS] Working tree clean; no secrets/binaries/artifacts; 0 dep changes;
         largest added files are docs/tests (<35 KB), none >1 MB.
─── 3. TEST RESULTS SUMMARY ─────────────────────
  [PASS] vitest (all): 17 files | 79 run | 79 passed | 0 failed | 0 skipped
─── 4. REMOTE PUSH CHECK ────────────────────────
  [PASS] No upstream configured; no remote branch 026-users-tab; no reflog
         push entries; no push performed. Branch was never pushed.
─── 5. GENERAL CONCERNS ─────────────────────────
  [WARN] 3 LOW/non-blocking: lint exhaustive-deps warning; vite chunk-size
         advisory; quickstart.md §3 heading duplicated.
  [PASS] No TODO/FIXME/HACK, no hardcoded secrets, no deletions,
         commit convention consistent, no out-of-scope changes.
  VERDICT: PASS
```

## 4. Issue Cross-Reference

**Source**: GitHub `bivas/agentkeeper#34` — Users tab / client lifecycle UI (chunk 7.5); parent epic `#16` (PRD ref FR-030–042; acceptance AC-01/02/03/04/05/06/07/08/10/14). Full PRD AC text is not in-repo; the spec re-derives each cited AC from its FRs/user stories (spec.md §Acceptance Criteria, §Assumptions).

### Functional Requirements (from spec.md / issue #34 "Build" + "Done when")

| FR / AC | Status | Phase | Test Coverage | Evidence |
|---------|:------:|-------|---------------|----------|
| FR-001: paginated list — name, id(+copy), status, created, updated, **active-session count** | **PARTIAL** | 3 | `list.test.tsx` | Column set present + tested; active-session-count value is a deliberate em-dash placeholder (`ClientTable.tsx` L173–177) per **R7** — authoritative count on detail. See Gap Analysis. |
| FR-002: sort supported columns + paginate full set | MET | 3 | `list.test.tsx` | Server-side `sortBy`/`sortDir` on `GET /api/users` with column-header refetch (`api.ts`, `ClientTable.tsx`, `UsersListRoute.tsx`); offset paging when sorted (**R8 resolved** — `internal/admin/postgres/client_repo.go`, `users_handler.go`). |
| FR-003: name search + status filter, combinable, empty state | MET | 3 | `list.test.tsx` | `UsersListRoute` + `filters.ts`; empty-state asserted |
| FR-004: row→detail nav + copy full id w/ confirmation | MET | 3 | `list.test.tsx`, `copyable-id.test.tsx` | `CopyableId` copies full value; row `onRowActivate` navigates |
| FR-005: register dialog (name + metadata) → navigate to detail | MET | 4 | `register.test.tsx` | `RegisterClientDialog` + `registerClient` |
| FR-006: keep input + surface error on reject, no nav away | MET | 4 | `register.test.tsx` | `runMutation` failure branch keeps dialog open |
| FR-007: detail header (name, full id+copy, status badge, timestamps) | MET | 5 | `detail.test.tsx` | `ClientDetailRoute` header |
| FR-008: 6 navigable sub-sections, each empty state | MET | 5 | `detail.test.tsx` | Mantine `Tabs` — Overview/Roles/PathRules/ApiKeys/Credentials/Sessions |
| FR-009: roles list + assign (from catalog) + revoke behind confirm | MET | 7 | `roles-pathrules.test.tsx` | `RolesSection` + `useRoles` + `ConfirmDialog` |
| FR-010: path-rules list + grant by pattern + revoke behind confirm | MET | 7 | `roles-pathrules.test.tsx` | `PathRulesSection` + `ConfirmDialog` |
| FR-011: API key raw shown once in high-contrast dialog | MET | 6 | `secrets.test.tsx`, `one-time-secret.test.tsx` | `OneTimeSecretDialog` |
| FR-012: Done disabled until "I have saved this key" ack | MET | 6 | `one-time-secret.test.tsx` | ack checkbox gates Done |
| FR-013: on dismiss raw discarded, unrecoverable (list/refresh/cache) | MET | 6 | `secrets.test.tsx` | cache/localStorage/console scans assert absence |
| FR-014: API Keys list metadata only + per-row Revoke | MET | 6 | `secrets.test.tsx` | `ApiKeySummary` has no `key`; `ApiKeysSection` revoke |
| FR-015: credential uses identical one-time pattern | MET | 6 | `secrets.test.tsx` | `CredentialsSection` + `OneTimeSecretDialog` |
| FR-016: Sessions summary + Revoke All | MET | 8 | `sessions.test.tsx` | `SessionsSection` |
| FR-017: Revoke All confirm disabled until exact word typed | MET | 8 | `sessions.test.tsx`, `typed-confirmation.test.tsx` | `TypedConfirmationDialog` (`REVOKE`) |
| FR-018: Delete opens typed-confirmation requiring exact display name | MET | 9 | `delete.test.tsx` | `ClientDetailRoute` delete + `TypedConfirmationDialog` |
| FR-019: delete confirm disabled until exact match; nav back to list | MET | 9 | `delete.test.tsx` | strict `===`; navigate `/users` on success |
| FR-020: every mutation → success/failure notification | MET | 10 | `notify-revalidate.test.tsx`, `mutate.test.ts` | `runMutation` notify |
| FR-021: every mutation → revalidate affected view | MET | 10 | `notify-revalidate.test.tsx` | `runMutation` revalidate |
| FR-022: consistent loading/empty/error states + retry | MET | 3/5/7/8 | `list`, `detail`, `roles-pathrules`, `sessions` | error+Retry re-issues identical request (§E contract) |
| FR-023: never display/log/retain raw secret outside one-time dialog | MET | 6 | `secrets.test.tsx`, `mutate.test.ts` | `apiMutate` `sensitive` no-log; metadata-only lists |
| FR-024: all destructive actions require confirmation | MET | 6/7/8/9 | `confirm-dialog`, `typed-confirmation` tests | `ConfirmDialog` (revoke role/rule/key) + typed gates |
| AC-01: full onboarding flow end-to-end within tab | **MET** | 4–9 | `register` + `roles-pathrules` + `secrets` + `tests/system/us_bff_users_onboarding_e2e_test.go` | Per-step Vitest coverage plus the authoritative single-flow Testcontainers paired-audit proof landed on epic integration branch `029-wave3-integration` (FR-153 / #38 closure of bounded deviation C1). |
| AC-02: role picker from catalog (not client's own roles) | MET | 7 | `roles-pathrules.test.tsx` | `RolesSection` sources `useRoles()` |
| AC-03: consolidated detail page (header + 6 sub-sections + empty states) | MET | 5 | `detail.test.tsx` | `ClientDetailRoute` |
| AC-04: role assign + revoke behind confirmation | MET | 7 | `roles-pathrules.test.tsx` | — |
| AC-05: path-rule grant + revoke behind confirmation | MET | 7 | `roles-pathrules.test.tsx` | — |
| AC-06: one-time secret display (API keys) | MET | 6 | `secrets.test.tsx`, `one-time-secret.test.tsx` | — |
| AC-07: consistent revalidation after mutation | MET | 10 | `notify-revalidate.test.tsx` | — |
| AC-08: one-time secret display (credentials) | MET | 6 | `secrets.test.tsx` | — |
| AC-10: typed-confirmation session revocation | MET | 8 | `sessions.test.tsx`, `typed-confirmation.test.tsx` | — |
| AC-14: typed-confirmation client deletion | MET | 9 | `delete.test.tsx` | — |

**Coverage totals**: 34 items (24 FR + 10 AC) → **32 MET · 2 PARTIAL · 0 GAP · 0 OUT-OF-SCOPE**.

**Scope drift**: **None.** All modified/added files map to a task: `mutate.ts`/`errors.ts` (Phase 2), feature module + shared components (Phases 3–10), `app/routes.tsx` detail route (T025), `routes/UsersRoute.tsx` re-export (T014), `.specify/feature.json` (speckit metadata). No unrelated packages, no backend/deploy changes (presentation-only respected).

## 5. Gap Analysis

Both items below are **documented, by-design deferrals** — not defects. No `GAP` (unimplemented / contradicting) items exist.

- **FR-001: active-session count in the list table**
  - Why it is a gap (PARTIAL): the list column renders an em-dash placeholder (`ClientTable.tsx` L173–177), not a live count, because the upstream `023-bff-users` `ClientSummary` list projection omits `activeSessionCount` (it exists only on the expensive `ClientDetail`). This is explicitly decided in `research.md` R7 and `data-model.md` §1.1; the authoritative count is shown on the detail page's Overview/Sessions sub-sections.
  - How to fix: file the recommended follow-up BFF enhancement to add `activeSessionCount` to the `GET /api/users` list projection (it already computes it for detail), then swap the placeholder for the live value in `ClientTable`. No dashboard-side blocker.
  - Effort estimate: **S** (frontend swap) / **M** (incl. BFF projection change — different repo area)
  - Severity: **LOW** (documented, detail page covers the operator need; avoids an N+1 fan-out)

- **AC-01: authoritative end-to-end onboarding-flow proof**
  - **CLOSED (2026-07-01, `029-wave3-integration`)**: `tests/system/us_bff_users_onboarding_e2e_test.go` drives create → assign role → grant path-rule → create credential → create API key through the live BFF stack (Postgres + client-admin + session-manager + dashboard-api) and asserts paired operator-intent + downstream service audit events with matching `correlation_id` at each emitting step. Bounded deviation C1 is satisfied; epic sub-issue **#38** owns process closure.
  - Effort estimate: **L** (belongs to #38, full-stack harness)
  - Severity: **LOW** (tracked; per-story integration specs already exercise every step)

**Advisory (non-gap) follow-ups** (from the review pillar, all LOW / non-blocking):
1. Clear the `react-hooks/exhaustive-deps` lint warning at `UsersListRoute.tsx:33` (extract `filters.status.join('|')` to a named variable).
2. Fix the duplicated "## 3. Security spot-checks" heading in `quickstart.md`.
3. Trim metadata values (not just filter blanks) in `RegisterClientDialog.buildMetadata`.
4. (Optional) address the dashboard-wide vite chunk-size advisory via code-splitting.

## 6. Overall Verdict

| Pillar | Result |
|--------|:------:|
| Speckit verify | PASS |
| Speckit review | PASS (4 LOW advisories) |
| Log analysis   | PASS (3 LOW concerns) |
| Issue coverage | 32 met / 34 total (2 PARTIAL, both by-design) |
| Gaps           | 0 GAP / 2 PARTIAL |
| Scope drift    | 0 items |
| Risky files    | 0 |
| Unauthorized push | none (branch never pushed) |

**Final verdict**: **PASS — ready for PR.** All three pillars pass, all four validation-gate commands exit 0 (79/79 tests), there are **0 GAP items**, **0 risky files**, and **no push to remote**. The two PARTIAL items are documented, by-design deferrals (R7 placeholder count; AC-01 full-stack proof owned by #38), and the remaining findings are LOW-severity advisories.

**Action items**:
1. Open a PR for `026-users-tab` (no blockers).
2. File the recommended BFF follow-up for `activeSessionCount` in the list projection (FR-001 / R7). ~~R8 `sort` param~~ **resolved** in wave-3 integration (§12).
3. Confirm epic sub-issue **#38** will carry the authoritative full-stack AC-01 onboarding-flow test.
4. Opportunistic cleanup: clear the `exhaustive-deps` lint warning and the duplicated `quickstart.md` heading.

---

## 7. Phase-by-Phase Implementation Summary

This section is written directly by the orchestrator (not a sub-agent) from first-hand visibility into all 11 phase implement→commit cycles run in this session. Every phase used a `composer-2.5` "implement" sub-agent followed by a `composer-2.5` "commit" sub-agent, run strictly sequentially, with the orchestrator verifying results between phases.

| Phase | Name | Task IDs | What was implemented | Test results | Commit |
|---|---|---|---|---|---|
| 1 | Setup (Shared Infrastructure) | T001–T002 | `web/dashboard/src/features/users/` skeleton (`schemas.ts`, `api.ts`, `filters.ts`, `components/`); shared `web/dashboard/src/components/` directory; ran `npm install` (no lockfile drift) | No code yet — `npm run lint`/`build` sanity-checked ✅ | `37ba3a7` |
| 2 | Foundational (Blocking Prerequisites) | T003–T005 | `ErrorEnvelope` schema; `apiMutate`/`runMutation` mutation seam (`src/lib/api/mutate.ts`); extended `HttpError` with optional `code` | `mutate.test.ts` 8/8 ✅ | `9ef2d18` |
| 3 | US1 — Browse, search, and filter clients | T006–T014 | `ClientSummary`/`ClientList` schemas; `filters.ts`; `useClients` hook; `CopyableId`; `ClientTable` (sort, cursor pagination, empty/error+Retry); `UsersListRoute`; `UsersRoute` re-export | `list.test.tsx` + `copyable-id.test.tsx` 11/11 ✅ (full suite 39/39) | `c3f6fbd` |
| 4 | US2 — Register a new client | T015–T019 | `ClientCore`/`ClientCreated` schemas; `registerClient`; `RegisterClientDialog` (metadata KV rows, blank-row filtering); Register button wired into `UsersListRoute` | `register.test.tsx` 4/4 ✅ (full suite 43/43) | `198fadd` |
| 5 | US3 — View a client's full profile | T020–T025 | `ClientDetail`/`RoleRef`/`PathRule`/`ApiKeySummary` schemas; `useClientDetail`; `OverviewSection`; `ClientDetailRoute` (header + 6-tab nav + error/Retry); `users/:clientId` route | `detail.test.tsx` 6/6 ✅ (full suite 49/49) | `83d5ec5` |
| 6 | US4 — Mint and safely reveal secrets | T026–T035 | `ApiKeyCreated`/`CredentialCreated` (sensitive) schemas; `createApiKey`/`revokeApiKey`/`createCredential`; `OneTimeSecretDialog`; `ConfirmDialog`; `ApiKeysSection`; `CredentialsSection`; wired into detail route | 10/10 ✅ (full suite 59/59) | `77b14bc` |
| 7 | US5 — Manage a client's roles and path-rules | T036–T041 | `RolesCatalog`/`RoleAssignment`/`PathRuleCreated` schemas; `useRoles`/`assignRole`/`revokeRole`/`grantPathRule`/`revokePathRule`; `RolesSection`; `PathRulesSection` (reusing `ConfirmDialog`) | `roles-pathrules.test.tsx` 5/5 ✅ (full suite 64/64) | `96f88ad` |
| 8 | US6 — Review and cut off a client's sessions | T042–T048 | `SessionsRevoked` schema; `revokeAllSessions`; `TypedConfirmationDialog` (strict `===` gate); `SessionsSection` (active-session summary + Revoke All) | `typed-confirmation.test.tsx` + `sessions.test.tsx` 6/6 ✅ (full suite 70/70) | `af81ba0` |
| 9 | US7 — Delete a client with typed confirmation | T049–T051 | `deleteClient`; `revalidateClientsList` (cross-route SWR list revalidation via `useSWRConfig().mutate`); Delete header action reusing `TypedConfirmationDialog` (`expected = displayName`) | `delete.test.tsx` 3/3 ✅ (full suite 73/73, with one flake later root-caused and fixed in Phase 11) | `1ca697a` |
| 10 | US8 — Immediate feedback and always-fresh data | T052–T053d | `notify-revalidate.test.tsx` exercising register/assign-role/create-key/revoke-all/delete + one forced 404 failure; audited all mutation call sites for `runMutation` compliance; fixed one real drift (`ApiKeysSection` didn't revalidate the detail key on a failed revoke) | `notify-revalidate.test.tsx` 6/6 ✅ (full suite 79/79) | `d4c4238` |
| 11 | Polish & Cross-Cutting Concerns | T054–T058 | Verified zero new dependencies (empty diff vs. pre-feature baseline); ran full validation gate; documented the security spot-check and the deferred live-backend walkthrough in `quickstart.md` §3/§4; fixed `tsc -b` typing (`ScopedMutator`/`Cache`); **root-caused and fixed the intermittent `list.test.tsx` pagination-race flake** (SWR's revisited-key revalidation fetch could be dispatched in a microtask *after* the preceding `waitFor`'s DOM assertion had already resolved from cached data — fixed by wrapping the final fetch-sequence assertion in its own `waitFor`) | Full suite 79/79, confirmed stable across 6 consecutive full-suite runs post-fix (vs. 3-of-4 failing before it) | `70cb79a` |

No phase halted; no blocker was reported by any implement sub-agent across all 11 phases.

## 8. User Story / FR / SC Completion Analysis

### User Stories (US1–US8)

| Story | Status | Implemented in Phase | Notes |
|---|:---:|---|---|
| US1 — Browse, search, and filter clients | ✅ Complete | 3 | Table, sort, cursor pagination, search+filter (combinable), empty/error states, row→detail nav all implemented and tested. |
| US2 — Register a new client | ✅ Complete | 4 | Happy path (with/without metadata) + validation-keeps-input path both tested. |
| US3 — View a client's full profile | ✅ Complete | 5 | Header + 6 sub-sections (Overview/Roles/Path Rules/API Keys/Credentials/Sessions), each with an empty state. |
| US4 — Mint and safely reveal secrets | ✅ Complete | 6 | One-time reveal, ack-gate, post-dismiss unrecoverability (cache/localStorage/console-scanned), metadata-only listing, per-row revoke — all tested. Highest-risk slice; no security assertion failed. |
| US5 — Manage a client's roles and path-rules | ✅ Complete | 7 | Catalog-sourced role picker (AC-02), assign/revoke + grant/revoke behind `ConfirmDialog`. |
| US6 — Review and cut off a client's sessions | ✅ Complete | 8 | Active-session summary + typed (`REVOKE`) Revoke-All gate. |
| US7 — Delete a client with typed confirmation | ✅ Complete | 9 | Typed-display-name gate (strict match, reused `TypedConfirmationDialog`), nav back to list on success. |
| US8 — Immediate feedback and always-fresh data | ✅ Complete | 10 | Cross-cutting audit across every mutation kind from US2/US4/US5/US6/US7; one real drift found and fixed (`ApiKeysSection` revoke-failure revalidation). |

**No gaps at the user-story level.** All eight stories are independently functional and covered by their own integration test, matching each story's spec.md "Independent Test" criterion.

### Functional Requirements / Acceptance Criteria (FR-001–024, AC-01–14)

See §4 "Issue Cross-Reference" above for the full FR/AC table (32 MET / 2 PARTIAL / 0 GAP). Both PARTIAL items are cross-referenced to the phase where they were (deliberately, not accidentally) left partial:
- **FR-001** (active-session count in the list) — partial in **Phase 3** (US1); the list column is a placeholder by design (research.md R7) because the upstream BFF list projection doesn't carry the field. The *detail*-page count (Phase 5, US3 `OverviewSection`, and Phase 8 `SessionsSection`) is fully live and correct — so the operator-facing capability exists, just not in the list's own column.
- **AC-01** (full onboarding-flow proof) — every constituent step is complete (Phases 4/6/7: register, role, path-rule, credential, key), but the single authoritative full-stack proof is out of scope for this feature per plan.md's bounded deviation C1, owned by epic sub-issue #38.

### Success Criteria (SC-001–008, spec.md)

| SC | Status | Evidence |
|---|:---:|---|
| SC-001 — locate a client via search/filter + open detail in <15s | ✅ Met (functionally) | `list.test.tsx` proves search/filter narrow correctly and row-activate navigates; the <15s wall-clock target is a UX/perf claim not machine-verifiable by a stubbed-fetch unit test — informally validated by the (deferred) T057 manual walkthrough only. |
| SC-002 — full onboarding flow (create→role→path-rule→credential→key) within the tab | ✅ Met (per-step); see AC-01 note above for the single-flow authoritative proof caveat | `register.test.tsx`, `roles-pathrules.test.tsx`, `secrets.test.tsx` |
| SC-003 — 100% of minted secrets shown once; 0% recoverable after dismiss | ✅ Met | `secrets.test.tsx` scans SWR cache/localStorage/console post-dismiss |
| SC-004 — one-time dialog cannot be dismissed without the ack checkbox, 100% of attempts | ✅ Met | `one-time-secret.test.tsx` |
| SC-005 — revoke-all/delete cannot execute without exact typed text, 100% of attempts | ✅ Met | `typed-confirmation.test.tsx`, `sessions.test.tsx`, `delete.test.tsx` |
| SC-006 — 100% of mutations notify + revalidate | ✅ Met | `notify-revalidate.test.tsx` (Phase 10 audit, one drift found and fixed) |
| SC-007 — API Keys/Credentials show 0 raw secrets outside the one-time dialog | ✅ Met | `secrets.test.tsx`; `ApiKeySummary` schema has no `key` field |
| SC-008 — every list/detail/sub-section has an explicit empty state + retry-able error state | ✅ Met | `list.test.tsx`, `detail.test.tsx`, `roles-pathrules.test.tsx`, `sessions.test.tsx` (error+Retry re-issues the identical request per contracts/ui-patterns.md §E) |

**No SC-level gap.** SC-001 and SC-002 carry the same caveat already captured above (the manual, live-backend walkthrough that would give the most literal proof of the wall-clock/end-to-end claims was deferred per T057 — automated per-story coverage stands in for it, consistent with plan.md's bounded deviation C1).

## 9. Suggested Fixes for Identified Gaps

Both items from §5/§8 are PARTIAL (not GAP) — documented, by-design deferrals rather than defects. A dedicated `claude-sonnet-5-thinking-high` sub-agent (read-only) analyzed both and proposed the following minimal fixes (not implemented — analysis only, per this step's instructions):

### Gap 1 — FR-001: active-session count in the client list table

**Files to touch**:
- *Out of this repo's frontend scope* (conceptual, BFF `023-bff-users`): the `GET /api/users` list handler/projection needs `activeSessionCount` (and ideally `activeSessionCountCapped`, mirroring `ClientDetail`) added via a single batch-friendly aggregation query keyed by the page's client IDs — not a per-row fan-out call.
- `web/dashboard/src/features/users/schemas.ts` — add `activeSessionCount`/`activeSessionCountCapped` to the `ClientSummary` Zod schema once the field exists upstream.
- `web/dashboard/src/features/users/components/ClientTable.tsx` (L173–177) — swap the em-dash/tooltip placeholder for the live value (`${count}+` when capped), mirroring the existing detail-page rendering pattern.
- `specs/026-users-tab/research.md` R7 / `data-model.md` §1.1 — update once resolved.

**Approach**: Two decoupled, sequential sides. The BFF-side batch aggregation is the actual unblocking work; the frontend swap is a pure schema-plus-render change with zero new plumbing, since the placeholder in R7 was explicitly designed as a drop-in replacement point.

**Effort estimate**: **S** for the frontend-only swap once the field exists; **M** for the BFF projection change itself (a performance-sensitive, non-N+1 aggregation query, response contract update, and new contract/unit tests in that service).

### Gap 2 — AC-01: authoritative end-to-end onboarding-flow proof

**Files to touch**: *Out of this repo's frontend scope* — a new Testcontainers-go system-test suite owned by the BFF service (natural owner, since it's the component making the real backend calls and emitting the audit trail; the frontend SPA ships no server process to stand up such a harness around). No source change is needed inside `026-users-tab` itself.

**Approach**: The proof needs to spin up the BFF plus its real downstream dependencies via Testcontainers-go, drive the real HTTP sequence (create → role → path-rule → credential → key) through the BFF's endpoints (not the browser UI), and assert both business-level state-threading between steps and the two-event, trace-correlated paired-audit trail across the whole chain — the hardest and most distinguishing part, since it requires inspecting audit-sink output across multiple emitting services.

**Effort estimate**: **L** — materially larger than any single-story test in this feature (multi-service orchestration, dependent call sequencing, cross-service audit assertions), which is exactly why plan.md correctly scoped it out to epic sub-issue #38 rather than folding it into this feature. **Interim step already taken**: per-story stubbed-fetch integration tests (Phases 4/6/7) plus the (deferred-but-documented) manual T057 walkthrough are the only mitigations available from inside a frontend-only feature; nothing further can close this gap from `web/dashboard/` — it must wait on #38's dedicated multi-service harness.

## 10. Action Items for User Review

Consolidated and prioritized across Step 2 (implementation), Step 3 (complete-review-validation), and Step 9 (fix recommendations above). **No BLOCKER or HIGH items** — the feature is ready for PR.

| Priority | Item | Source | Owner / Next step |
|---|---|---|---|
| — | **No Step-2 halts.** All 11 phases (T001–T058) completed with no blocker reported by any implement sub-agent. | Step 2 | N/A |
| MEDIUM | File the BFF follow-up to add `activeSessionCount` (batch-aggregated) to the `GET /api/users` list projection, then swap the `ClientTable` placeholder for the live value (FR-001 / research.md R7). | §5, §9 Gap 1 | BFF team (`023-bff-users` area) for the backend change; frontend swap is a same-day follow-up once the field lands. |
| MEDIUM | Ensure epic sub-issue **#38** carries the authoritative full-stack, Testcontainers-backed, paired-audit-asserting AC-01 onboarding-flow proof before the epic (#16) is closed. | §5, §9 Gap 2 | Epic owner / whoever picks up #38. |
| LOW | ~~File the `sort` query-param follow-up for `GET /api/users` (research.md R8)~~ **Resolved** — `sortBy`/`sortDir` implemented end-to-end (§12). | §5 action items | Done in `029-wave3-integration`. |
| LOW | Clear the `react-hooks/exhaustive-deps` lint warning at `UsersListRoute.tsx:33` (extract `filters.status.join('|')` to a named variable). | §2, §5 | Any contributor — trivial, 1-line change. |
| LOW | Fix the duplicated "## 3. Security spot-checks" heading in `quickstart.md`. | §2, §5 | Any contributor — doc-only fix. |
| LOW | Trim (not just filter-blank) metadata values in `RegisterClientDialog`'s `buildMetadata`. | §2 | Any contributor — small UX polish. |
| LOW | (Optional) Address the dashboard-wide Vite chunk-size advisory (main JS bundle 617 kB) via code-splitting/dynamic imports. | §2, §3 | Frontend team, dashboard-wide (not specific to this feature). |
| LOW | (Process, not code) Consider making T057's manual `quickstart.md` §2 walkthrough a recurring release-checklist item until epic sub-issue #38 ships the automated AC-01 proof, so the informal check doesn't bit-rot. | §9 Gap 2 | Release process owner. |

---

## 11. Post-Review Fix Pass

**Date**: 2026-07-01 | **Worktree**: `agentkeeper--026-users-tab` (branch `026-users-tab`, no push) | **Scope**: address the §10 action items, then converge `/speckit-review-run` to zero new Critical/Important issues.

Each §10 action item was re-derived from the file (not just trusted from a prior hint list) and classified into exactly one bucket: **FIX NOW** (real code/test/doc change, entirely within this worktree), **DEFER — cross-cutting** (needs a different repo/service area or is owned by a different tracked issue), or **SKIP — process only** (no code content).

### 11.1 FIX NOW — implemented in this pass

1. **Lint warning** (`react-hooks/exhaustive-deps` at `UsersListRoute.tsx:33`) — extracted `filters.status.join('|')` into a named `statusKey` variable referenced in the `useEffect` deps array. `npm run lint` now exits 0 with **zero** warnings (previously 1).
2. **`quickstart.md` doc duplication** — removed the verbatim-duplicated second "## 3. Security spot-checks (SC-003 / SC-007)" heading/section; the document now has one copy, no dangling references.
3. **Metadata trimming** (`RegisterClientDialog.buildMetadata`) — reordered to `trim()` each key/value *before* filtering blanks (previously filtered on trimmed values but sent the **untrimmed** originals to the API — a real, if minor, data-correctness bug). Added test coverage:
   - `trims leading/trailing whitespace from metadata keys and values before sending`
   - `drops metadata rows that are whitespace-only after trimming`
   - `drops a row whose key is whitespace-only even when its value is not (and vice versa)` (closes a round-1 review gap)
   - `collapses rows whose keys collide only after trimming, keeping the last value` (closes a round-1 review gap; documents the last-write-wins semantics `Object.fromEntries` already implied)
4. **Vite chunk-size advisory** (main JS bundle 617 kB, tripping the default 500 kB Rollup warning) — added `build.rollupOptions.output.manualChunks` in `vite.config.ts` splitting stable vendor code into `vendor-react`, `vendor-mantine`, `vendor-icons` chunks. Result: no chunk-size warning; largest chunk is now `vendor-mantine` at 232.65 kB (app chunk 289.10 kB). Pure build-config change — no route-level `Suspense`/lazy-loading was introduced, so no risk to existing synchronous route-render test assertions.

All four validation-gate commands were re-run after these changes and after each review-driven fix: `npm run lint` (0 errors/warnings), `npm run build` (`tsc -b && vite build`, exit 0, no chunk-size warning), `npm run test` (**83/83** passed, up from 79/79 — 4 net new tests), `npm run typecheck:tests` (exit 0).

### 11.2 Step 2 — `/speckit-review-run` outcome

Ran the full default review (`code`, `comments`, `tests`, `errors`, `types`, `simplify` — all enabled per `.specify/extensions/review/review-config.yml`) via parallel sub-agents, using `.specify/extensions/review/scripts/bash/detect-changed-files.sh --json` for changed-file detection (branch `026-users-tab` vs. `main`, merge-base + uncommitted changes — 40+ files, i.e. the whole feature).

**Round 1** (full 6-agent review of the whole feature, with emphasis on the 5 items above):
- `code`, `comments`, `errors`, `types`: **zero** Critical/Important issues. (`errors` noted 2 pre-existing MEDIUM, non-regression observations in `mutate.ts` — missing debug-log context on JSON-parse failure and on the generic `runMutation` catch — both predate this pass and are below the Critical/Important bar; not actioned.)
- `tests`: flagged 2 **Important** (6/10 criticality) coverage gaps specific to the new `buildMetadata` trim logic — (a) no test for a row where only one of key/value is whitespace-only, (b) no test for two rows whose keys collide only after trimming. The `types` agent independently flagged the same collision edge case as a low-severity, untested behavior surface.
- `simplify`: no further simplification opportunities in the 5 changed files.

**Fix**: added the 2 test cases listed in §11.1 item 3 to close both round-1 gaps.

**Round 2** (scoped re-review of the fix: `code`, `tests`, `simplify` against the 2 new test cases and `buildMetadata`): **zero** Critical/Important issues from all three agents. `tests` confirmed both gaps fully closed and found no further hole in the trim-before-filter area (one purely stylistic, non-blocking observation: the asymmetric-whitespace test could be split into two cases for a clearer failure signal — not actioned, matches existing file conventions).

**Verdict: converged after 2 of the allotted 4 rounds**, with zero outstanding Critical/Important issues.

### 11.3 DEFER — cross-cutting (carry forward to a later cross-worktree pass)

1. **FR-001 — active-session count in the client list table.** The list column is (and remains) an em-dash placeholder because the upstream `023-bff-users` `GET /api/users` list projection doesn't carry `activeSessionCount` (only `ClientDetail` does). **Owner: `023-bff-users`** — needs a batch-aggregated backend projection change; the frontend swap (`ClientTable.tsx` + `schemas.ts`) is a same-day follow-up once that field exists. Not touched in this pass.
2. **AC-01 — authoritative full-stack onboarding-flow proof.** Every constituent step (register → role → path-rule → credential → key) is implemented and integration-tested per-story, but the single contiguous full-stack proof (Testcontainers + two-event paired-audit assertion across services) is out of scope for a frontend-only feature. **Owner: epic sub-issue #38** (plan.md Complexity Tracking C1). Not touched in this pass.
3. **R8 — `sort` query-param for `GET /api/users`.** **RESOLVED** in wave-3 integration (§12): `sortBy`/`sortDir` on `GET /api/users` → client-admin `ListClientsQuery` → `client_repo.go` OFFSET sort branch.

### 11.4 SKIP — process only (no code content, not actioned)

1. "Open a PR for `026-users-tab`" — pure GitHub-workflow step, no code change.
2. "(Process, not code) Consider making T057's manual `quickstart.md` §2 walkthrough a recurring release-checklist item until #38 ships" — a release-process suggestion with no code/doc change of its own beyond what already exists in `quickstart.md` §4.

## 12. Wave-3 Integration Cross-Cutting Fix Pass

**Date**: 2026-07-01 | **Worktree**: `agentkeeper--029-wave3-integration` (branch `029-wave3-integration`, an integration branch combining #34/#35/#36) | **Scope**: resolve the §11.3 deferral item 1 (FR-001).

**FR-001 — active-session count in the client list table: RESOLVED.** Commit `a20d760`.

- `internal/dashboard/domain/users.go`: added `ActiveSessionCount`/`ActiveSessionCountCapped` to `ClientSummary`.
- `internal/dashboard/service/users_service.go`: `UsersService.ListClients` now fans out `session.CountActiveSessions` per row (via `errgroup`, bounded by page size) after fetching the page from `client-admin`, mirroring the existing `GetClientDetail` pattern, and populates the new fields via `projectClientSummary`.
- `web/dashboard/src/features/users/schemas.ts`: `ClientSummary` (list schema) now requires `activeSessionCount`/`activeSessionCountCapped`.
- `web/dashboard/src/features/users/components/ClientTable.tsx`: the "Sessions" column's em-dash/tooltip placeholder was replaced with a live "Active sessions" column rendering the count (`${count}+` when capped), matching the existing detail-page convention.
- Backend tests extended in `users_service_test.go`/`users_handler_test.go` (including the capped-count edge case and an error-propagation case); frontend test extended in `tests/features/users/list.test.tsx` (plus fixture fixes in `delete.test.tsx` for the now-required fields).
- Verified green: `go build ./... && go test ./internal/dashboard/...` and the `web/dashboard` gate (`lint`, `build`, `test` 175/175, `typecheck:tests` — one pre-existing, unrelated failure in `tests/features/audit/export.test.ts` confirmed present before this change too).

The companion **R8** (`sort` query-param) deferral was **resolved** in the same wave-3 pass (§12 — server-side sort).

### R8 — server-side sort for `GET /api/users`: RESOLVED

- `internal/admin/domain/sort.go` + `ListClientsQuery.SortBy`/`SortDir`: allow-listed columns (`display_name`, `status`, `created_at`, `updated_at`); invalid values ignored.
- `internal/admin/postgres/client_repo.go`: non-default sort forces OFFSET branch with dynamic `ORDER BY <column> <dir>, id <dir>`; default `created_at ASC` keyset path unchanged.
- `internal/dashboard/transport/http/users_handler.go` + `upstream/admin/client.go`: `sortBy`/`sortDir` query params parsed and forwarded.
- `web/dashboard/src/features/users/`: column headers update SWR key; offset paging when sorted.
- Tests: `sort_test.go`, `client_repo_test.go` sort cases, `users_handler_test.go`, `list.test.tsx`.

## 13. Wave-3 Post-Validation Fix Pass (adapted `complete-review-validation`, second session)

**Date**: 2026-07-01 | **Worktree**: `agentkeeper--029-wave3-integration` | **Scope**: adapted
`complete-review-validation` across all three merged features + cross-cutting fixes,
run against the fully-uncommitted working tree (R8, AC-01/C1, and F5 landed by three
prior parallel sub-agents; this pass reviewed *that* landed code for regressions and
closed every remaining code-related open item). No commits, no push, no issue edits —
all changes below are in the uncommitted working tree per the operator's instruction.

### 13.1 Critical issue found and fixed: N+1 / all-or-nothing failure in §12's FR-001 fix

**Finding** (via `speckit-review-run` sub-agent + direct code reading): §12's `ListClients`
fan-out fixed the *data* gap (FR-001) but introduced a **fail-closed, unbounded fan-out**:
`errgroup.WithContext` cancelled every in-flight `CountActiveSessions` call the instant
any single client's count lookup failed, and `g.Wait()` then failed the **entire page**
(`TestListClients_ActiveSessionCountErrorPropagates` explicitly asserted this fail-closed
contract). Since `CountActiveSessions` pages a multi-window session-manager query per
client, one slow/unhealthy downstream client could take the whole Users list offline —
worse than the em-dash placeholder it replaced.

**Fix** (`internal/dashboard/service/users_service.go`):
- Bounded the fan-out with `errgroup.SetLimit(maxListActiveSessionCountConcurrency)` (10)
  so a full page never bursts more than 10 concurrent requests at session-manager.
- Changed per-row error handling from fail-closed to graceful degradation: a failing
  row's count now defaults to `0`/uncapped and is recorded via a new
  `dashboard_active_session_count_errors_total` OTel counter, instead of aborting the
  whole page — mirroring how `internal/dashboard/sessions.Service.attachNames` already
  degrades a failed name-resolution fan-out to a fallback rather than erroring the read.
- Dropped the `errgroup.WithContext` cancel-on-first-error semantics entirely (row
  goroutines never return an error now), so one client's failure no longer collaterally
  cancels *other* in-flight, otherwise-healthy lookups.

**Tests**: renamed/rewrote `TestListClients_ActiveSessionCountErrorPropagates` →
`TestListClients_ActiveSessionCountErrorDegradesRowInsteadOfFailingPage` (asserts the
page still returns, degraded row = 0/uncapped) and added
`TestListClients_ActiveSessionCountErrorIsolatedPerRow` (asserts a sibling row's real
count is unaffected by another row's failure). Both pass; `go test -race` clean.

**Severity**: was **HIGH** (a single unhealthy client could 5xx the entire Users list).

### 13.2 Issue found and fixed: AC-01's correlation-ID assertion was vacuous

**Finding**: `tests/system/us_bff_users_onboarding_e2e_test.go`'s `assertPairedAuditStep`
(the test §4/§12 cite as the AC-01 "authoritative proof") gated its correlation-ID
equality check behind `if downstream.CorrelationID != ""` — but neither client-admin nor
session-manager ever stamped `CorrelationID` on their audit events, so the condition was
always false and the assertion never actually ran. The test *claimed* to prove
operator-intent ↔ downstream audit linkage but didn't.

**Fix, part 1 — real downstream propagation (not a test-only patch)**:
- `pkg/operator/identity.go`: added `WithCorrelationID`/`CorrelationIDFromContext` (same
  package that already carries operator identity through request context).
- `pkg/httpmw/correlation.go` (new): `CorrelationID` middleware — reads `X-Correlation-Id`
  (dashboard-api already sends this via `identity.InjectDownstream`; see
  `internal/dashboard/identity/downstream.go`), falling back to `X-Request-Id` (the header
  `internal/dashboard/sessions.SessionRevokerClient` already forwards for the Sessions-tab
  revoke flow, predating `X-Correlation-Id` — see specs/027 §13), then generating a fresh
  UUID if both are absent/invalid. Stores the resolved ID in context, echoes it on the
  response. Wired into `internal/admin/transport/http/routes.go`,
  `internal/session/transport/http/routes.go`, **and** `internal/dashboard/transport/http/router.go`
  (see part 2 below — dashboard-api itself needed it, not just its two downstreams).
- `internal/admin/service/audit_emitter.go` + `internal/session/service/audit_emitter.go`:
  `Emit` now stamps `CorrelationID: operator.CorrelationIDFromContext(ctx)` on the outbound
  `audit.Event` — zero changes needed to the ~19 individual `AuditEvent{}` call sites in
  `client_service.go`/`session_service.go`/`apikey_service.go`, since ctx already flows
  end-to-end (the same ctx `auditActorFromContext(ctx)` already relies on).

**Fix, part 2 — a second, deeper bug the first fix exposed**: with part 1 alone, the live
Testcontainers run (`make test-system`) still failed — `intent.CorrelationID` and
`downstream.CorrelationID` were both non-empty UUIDs but **different from each other**.
Root cause: `internal/dashboard/identity.ResolveCorrelationID(ctx)` returns the active OTel
trace ID *or a fresh `uuid.New()` when no span is present* — and it was called **twice**
per request (once in `users_service.go` for dashboard-api's own operator-intent audit event,
once inside `InjectDownstream` for the outbound header), each call independently minting a
new random UUID when the test environment's tracer has no live span. Fixed by resolving the
correlation ID **once** per request: added `httpmw.CorrelationID` to dashboard-api's own
router (`internal/dashboard/transport/http/router.go`) and changed `ResolveCorrelationID` to
read `operator.CorrelationIDFromContext(ctx)` first (falling back to trace-ID-or-fresh-UUID
only for callers that bypass the middleware, e.g. existing unit tests with a bare context) —
so every call site within one request now agrees on the same value regardless of whether
tracing is configured.

**Fix, part 3 — the test itself**: tightened `assertPairedAuditStep` in
`us_bff_users_onboarding_e2e_test.go` — removed the `if downstream.CorrelationID != ""` guard,
now unconditionally asserts `NotEmpty` + equality, so the check can never be silently skipped
again.

**Tests**: added `pkg/httpmw/correlation_test.go` (generate / propagate `X-Correlation-Id` /
fall back to `X-Request-Id` / prefer `X-Correlation-Id` over `X-Request-Id` when both present /
reject oversized) and `TestAuditEmitter_StampsCorrelationIDFromContext` /
`..._CorrelationIDEmptyWhenNotPropagated` in both `internal/admin/service/audit_emitter_test.go`
and `internal/session/service/audit_emitter_test.go`. All pass, and both previously-failing
live Testcontainers tests (`TestUS_BFFUsersOnboardingE2E` here, `TestUS2_BFFSessionRevoke` in
specs/027) now pass — verified by re-running `make test-system` end-to-end (§13.6).

**Severity**: was **HIGH**, not MEDIUM as first assessed — this wasn't just a vacuous test
assertion; the *system itself* mints two different, uncorrelated IDs for one operator action
whenever tracing isn't configured with a live exporter (true of the default/test
configuration), which would have undermined real incident-investigation correlation in
production, not only the test's "authoritative proof" claim.

### 13.3 Cross-cutting: Makefile `dashboard-*` alias ambiguity/duplication

**Finding**: `dashboard-build` was a pure duplicate alias of `build-dashboard-api` (zero
callers anywhere in the repo), and `dashboard-lint`/`dashboard-test` were unreferenced,
ambiguously-named scoped subsets — easily confused with `ui-lint`/`ui-test`, which target
the **frontend** `web/dashboard`, whereas `dashboard-lint`/`dashboard-test` actually target
the **Go** `internal/dashboard/...` package.

**Fix**: removed `dashboard-build` (redundant); renamed `dashboard-lint` →
`lint-dashboard-api` and `dashboard-test` → `test-dashboard-api`, matching the existing
`build-dashboard-api` naming convention, with a comment clarifying scope and that they are
non-gating convenience subsets. Verified via `make -n lint-dashboard-api test-dashboard-api
build-dashboard-api` and confirmed zero references to the old names anywhere in the repo
(docs, CI, scripts) before renaming.

### 13.4 Frontend: exported page-size constant + offset-pagination test gap

**Finding**: `CLIENT_LIST_PAGE_SIZE` (`web/dashboard/src/features/users/api.ts`) was
module-private while `UsersListRoute.tsx` independently hardcoded the same value (`50`) for
its offset-stack increment — a silent-drift risk if the page size ever changes. Separately,
`list.test.tsx`'s only sort/offset-mode coverage exercised the *first* page; there was no
test walking Next/Previous through the offset stack once sorted, nor a test confirming a
filter change resets the offset stack back to page one (mirroring the existing cursor-stack
reset test, which only covered the unsorted/cursor path).

**Fix**: exported `CLIENT_LIST_PAGE_SIZE` from `api.ts`; `UsersListRoute.tsx` now imports
and uses it instead of the literal `50`. Added two tests to `list.test.tsx`: "walks the
offset stack with Next and Previous pagination once a column sort is applied" and "resets
the offset stack back to page one when filters change while sorted."

### 13.5 Validation gate (this pass, fresh run — all green)

```
make lint                                    → golangci-lint run ./...        0 issues
make build                                   → all 6 service binaries built    exit 0
make test-unit                               → 42 packages ok, 0 FAIL          exit 0
make test-system                             → see §13.6 below
cd web/dashboard && npm run lint              → eslint .                       exit 0
cd web/dashboard && npm run typecheck:tests   → tsc -p tsconfig.test.json       exit 0
cd web/dashboard && npm test                  → 35 files, 177 tests, 0 failed   exit 0
cd web/dashboard && npm run build             → tsc -b && vite build           exit 0
```

### 13.6 `make test-system` (Testcontainers, run once near the end) — PASS

Ran once, after every fix in §13.1–13.4 (and after the deeper correlation-ID root-cause fix
in §13.2 part 2). Full run against real PostgreSQL + client-auditor Testcontainers:

```
make test-system   → exit code 0
1418 "--- PASS" lines, 0 "--- FAIL" lines, 0 panics
TestUS2_BFFSessionRevoke                    --- PASS (3.66s)
TestUS2_BFFSessionRevoke_DownstreamFailure  --- PASS (3.97s)
TestUS_BFFUsersOnboardingE2E                --- PASS (4.37s)   ← AC-01/C1 authoritative proof,
                                                                   now with a real (non-vacuous)
                                                                   correlation-ID assertion
```

Both tests that were failing mid-pass (§13.2) due to the correlation-ID bugs now pass
cleanly, and no other system test regressed.

### 13.7 Deliberately left open (pure process, not code)

1. **FR-001 upstream framing**: the `023-bff-users` "owner" framing in §11.3/§12 is now
   stale prose (the fan-out lives in `internal/dashboard/service/users_service.go`, already
   fixed in §13.1) — no action needed, noted for the reader.
2. **Epic sub-issue #38 process closure** (§1/§4/§9/§10, carried from prior passes): closing
   the GitHub issue itself is explicitly out of scope for this pass per the operator's
   instruction ("Do NOT edit/close any GitHub issue"). The code scope #38 tracked (the
   authoritative onboarding e2e test) is not just present but now *correctly* asserts what
   it claims (§13.2).
3. No other code, test, or doc follow-up remains open from this pass.

**No commits, no `git push`, no GitHub issue edits were made during this pass** — every
fix above is in the uncommitted working tree, consistent with every prior pass on this
integration branch.
