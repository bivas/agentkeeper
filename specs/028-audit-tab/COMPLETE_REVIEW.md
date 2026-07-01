# Complete Review & Validation Report

**Feature**: Operator Dashboard — Audit Tab (Log Viewer, Live Tail, Export, Saved Views)
**Spec**: `specs/028-audit-tab/`
**Report path**: `specs/028-audit-tab/COMPLETE_REVIEW.md` (this file)
**Log directory**: `/tmp/speckit-pipeline-028-audit-tab-20260701-160252`
**Intermediates**:
- Verify:  `/tmp/speckit-pipeline-028-audit-tab-20260701-160252/complete-review-verify.md`
- Review:  `/tmp/speckit-pipeline-028-audit-tab-20260701-160252/complete-review-review.md`
- Logs:    `/tmp/speckit-pipeline-028-audit-tab-20260701-160252/complete-review-logs.md`
- Raw gate output: `raw-test.txt`, `raw-lint.txt`, `raw-build.txt`, `raw-coverage.txt` (same dir)
**Issue**: github.com/bivas/agentkeeper/issues/36 — "[web/dashboard] Audit tab — log viewer, live tail, export, saved views (chunk 7.7)" (parent epic #16)
**Date**: 2026-07-01
**Branch**: `028-audit-tab`
**Verdict**: **PASS**

> **Note on execution**: No official `/tmp/speckit-pipeline-*` LOG_DIR existed for
> this feature. Per the reviewer's instruction, a fresh LOG_DIR was created and the
> frontend Validation Gate was re-run live (read-only) to produce Log-Analysis
> evidence. The three review pillars were executed inline in a single context
> (subagents were unavailable in this run) — each pillar's full output is in the
> intermediate files above.

---

## 1. Speckit Verify (sub-agent A)

**VERDICT: PASS** (adapted — the documented C1 Testcontainers deviation is deferred to #38).

- All **42 tasks (T001–T042)** across all 8 phases are `[X]` in `tasks.md`, and every
  artifact named in `tasks.md`/`plan.md` exists on disk (schemas, filters, api,
  export, 4 hooks, 6 components, route wrapper, 7 test files + testUtils).
- **Validation Gate green** from `web/dashboard/`: `lint` (0 issues), `test`
  (11 files / 61 tests), `build` (tsc + vite, exit 0), `test:coverage` emitted.
- **Zero new dependencies** (`package.json`/lock untouched); the only external
  **code** edit is `src/routes/AuditRoute.tsx` (+ `README.md`, authorized by T039).
- **15/15 functional requirements** implemented, each covered by ≥1 passing
  integration test (see §4).
- **Constitution**: Go-specific Technical Standards map to scaffold-pinned FE
  equivalents (inherited from 020). One **bounded, documented deviation (C1)**:
  Principle I's "system test with Testcontainers" clause is met via per-story
  Vitest integration tests; full-stack dashboard↔live-BFF e2e is deferred to the
  epic integration effort **#38**. Justified + precedented (020) → WARN-level note,
  not a defect.

Full output: `…/complete-review-verify.md`.

## 2. Speckit Review (sub-agent B)

**VERDICT: PASS**

- Clean layer boundaries (transport / domain / presentation / persistence);
  components never call `fetch` directly (export anchor-download is the one
  documented browser-navigation exception).
- Explicit error handling everywhere — no silent failure: retry-able error states
  for query/page/group-by/live-tail; clipboard success/failure notifications;
  client-side 7-day block on browse **and** export; per-field graceful degradation
  of malformed URL values; Zod-validated fetch boundary.
- Strong typing: Zod-inferred types as the single source of truth; canonical
  filter-key list guarded by `as const satisfies ReadonlyArray<keyof AuditFilter>`.
- 61 passing integration-level tests exercise real composed behavior.
- Findings are **LOW/INFO advisories only** (no bugs, no security issues):
  1. **LOW** — `useOperator` hardcodes `'/api/me'` instead of `${apiBasePath}/me`
     (harmless today; divergent source of truth).
  2. **LOW** — `AuditPage` passes a no-op `onSelectRow={() => {}}` (table owns
     selection internally); effectively dead prop at the page level.
  3. **INFO** — `vite build` >500 kB chunk-size advisory: pre-existing scaffold
     behavior, not introduced here (zero new deps).

Full output: `…/complete-review-review.md`.

## 3. Log Analysis (sub-agent C)

**VERDICT: PASS**

```
─── 1. EXECUTION ERRORS ──── [PASS] lint/test/build/coverage all exit 0.
                             [INFO] Node experimental-localStorage warning is
                                    benign (tests use jsdom localStorage).
─── 2. RISKY FILES ───────── [PASS] clean tree; 39 text files; no secrets/
                                    binaries/build-artifacts; nothing >1MB.
─── 3. TEST RESULTS ──────── [PASS] 61 run | 61 passed | 0 failed | 0 skipped
                                    (11 files). Coverage audit/** ≈ 83.6% stmts.
─── 4. REMOTE PUSH CHECK ─── [PASS] no upstream branch; absent on origin;
                                    no push in reflog/logs.
─── 5. GENERAL CONCERNS ──── [PASS] no TODO/FIXME; no secrets; 0 deletions;
                                    commit convention followed. [INFO] out-of-
                                    feature edits are speckit bookkeeping +
                                    README (T039); chunk-size advisory pre-existing.
VERDICT: PASS
```

Full output: `…/complete-review-logs.md`.

## 4. Issue Cross-Reference

**Source**: GitHub bivas/agentkeeper#36 (parent epic #16, chunk 7.7; PRD ref
FR-070–089; acceptance AC-11/12/13). FRs below are the spec's FR-001…FR-015,
which map 1:1 to the issue's PRD range (annotated inline in `spec.md`).

| FR / AC | Status | Phase | Test Coverage | Evidence |
|---------|:------:|-------|---------------|----------|
| FR-001 (FR-070) 11 structured filters | MET | US1 (T003/T010) | `filters.test.ts` | `schemas.ts` AuditFilter; `AuditFilters.tsx` 10 text + 1 range |
| FR-002 (FR-075) no free-text search | MET | US1 (T010) | `filters.test.ts` (default→empty), design | `AuditFilters.tsx` field-only inputs; url-contract G6 |
| FR-003 (FR-071) 24h default / 7-day cap | MET | Foundational (T004) | `filters.test.ts`, `export.test.ts` | `filters.ts` `validateRange`; defaults `range='24h'` |
| FR-004 (FR-072) URL sync + deep link | MET | US1 (T005/T013) | `filters.test.ts`, `auditEvents.test.tsx` | `useFilterState`; deep-link + malformed-drop tests |
| FR-005 (FR-073) cursor paging, page_size 50 | MET | US1 (T007/T009) | `auditEvents.test.tsx` | `buildEventsKey`; `useAuditEvents` (no dup/skip test) |
| FR-006 (FR-074) result count + elapsed | MET* | US1 (T012) | `auditEvents.test.tsx` | `AuditToolbar` loadedCount + "more available" + elapsed_ms |
| FR-007 (FR-076) results table columns | MET | US1 (T011) | `auditEvents.test.tsx` | `AuditTable.tsx` (ts+tooltip, actor, action, target, badge, cid+copy) |
| FR-008 (FR-077) drawer flatten + Copy JSON | MET | US2 (T017) | `eventDrawer.test.tsx` | `AuditEventDrawer.tsx` flatten + Copy JSON |
| FR-009 (FR-078) group by correlation id | MET | US2 (T018/T019) | `eventDrawer.test.tsx` | drawer button → `setFilters(correlation_id)` re-query (pair/single/retry) |
| FR-010 (FR-079–082) live tail | MET | US3 (T022–T024) | `liveTail.test.tsx` | `useLiveTail` 2s poll, prepend, dedupe, 10-min auto-off, re-enable |
| FR-011 (FR-083–086) CSV/JSONL export | MET | US4 (T027–T029) | `export.test.ts` | `triggerExport` anchor download, filename, 7-day block, streaming |
| FR-012 (FR-087–089) saved views | MET | US5 (T032–T036) | `savedViews.test.tsx` | `useSavedViews` CRUD + operator scoping + degradation |
| FR-013 loading/empty/error + retry | MET | US1/US2/US3 (T008) | `auditEvents`/`eventDrawer`/`liveTail` tests | `states.tsx` used across table/live-tail/group-by |
| FR-014 copy affordances + confirm/fail | MET | US2 (T017/T018) | `eventDrawer.test.tsx` | cid + Copy JSON success/failure notifications |
| FR-015 read-only (no mutations) | MET | Polish (T038) | `readOnly.test.ts` | all fetches GET; export anchor-only; no POST/PUT/PATCH/DELETE |

Success criteria SC-001…SC-008 are each backed by the corresponding tests above
(quickstart matrix cross-checked in T042).

`* ` **FR-006 note**: "result count" is realized as the count of currently-loaded
events plus a "more available" indicator (not a server grand-total), because
`GET /api/audit/events` returns no `total` field. This is a documented, accepted
realization (research R3 / plan Assumptions & Risks) — counted as MET.

**Scope drift**: **None.** The only non-feature/non-spec edits are speckit
bookkeeping (`.cursor/rules/specify-rules.mdc`, `.specify/feature.json`) and the
T039-authorized `README.md` note. The sole external code edit is
`src/routes/AuditRoute.tsx` (as specified by plan/tasks).

## 5. Gap Analysis

**No GAP or PARTIAL items.** All 15 FRs are MET with passing integration-test
coverage. The items below are advisory (not gaps) and are optional follow-ups:

```
- Advisory (LOW): useOperator hardcodes '/api/me'.
  Why:   Divergent source of truth vs api.ts (apiBasePath). No impact today
         (apiBasePath === '/api'); would break if the base path ever changes.
  How to fix: use `${apiBasePath}/me` in useOperator.ts (and testUtils ME_URL).
  Effort: S    Severity: LOW
```
```
- Advisory (LOW): AuditPage passes a no-op onSelectRow={() => {}} to AuditTable.
  Why:   AuditTable owns selection state internally; the page-level callback is
         dead. Cosmetic — harmless, but slightly misleading.
  How to fix: drop the prop or wire it to a real handler; document if intentional.
  Effort: S    Severity: LOW
```
```
- Advisory (WARN, tracked): Full-stack dashboard↔live-BFF e2e (Testcontainers)
  is deferred (constitution Principle I bounded deviation C1).
  Why:   No server process ships in this tab; runtime dep (BFF) is covered by
         025's Go system tests. Documented + precedented (020).
  How to fix: none required here — owned by epic integration effort #38.
  Effort: —    Severity: WARN (tracked, out of scope for this feature)
```

## 6. Overall Verdict

| Pillar | Result |
|--------|:------:|
| Speckit verify | PASS (adapted; C1 deferred to #38) |
| Speckit review | PASS |
| Log analysis   | PASS |
| Issue coverage | 15 met / 15 total |
| Gaps           | 0 / 15 |
| Scope drift    | 0 items |

**Final verdict**: **PASS — ready for PR.** All three pillars pass, all 15 FRs are
implemented and covered by 61 passing integration tests, the working tree is clean
with no risky files, and nothing was pushed to any remote.

**Action items** (all optional / non-blocking):
1. (LOW) Align `useOperator` on `${apiBasePath}/me` for a single URL source of truth.
2. (LOW) Remove or wire the no-op `onSelectRow` prop threaded from `AuditPage`.
3. (WARN, tracked) Ensure the deferred full-stack Audit-tab e2e lands under epic
   integration issue **#38** (constitution C1 closure) before the epic is closed.

---

## 7. Phase-by-Phase Implementation Summary

This section documents the orchestrated implement→commit loop that produced the
work reviewed above. Each phase was implemented by a dedicated `composer-2.5`
sub-agent (scoped strictly to that phase's task IDs) and committed by a second
`composer-2.5` sub-agent immediately after, strictly sequentially.

| Phase | Name | Task IDs | Commit |
|-------|------|----------|--------|
| 1 | Setup (Shared Infrastructure) | T001–T002 | `4d442ec` |
| 2 | Foundational (Blocking Prerequisites) | T003–T004 | `c4c4243` |
| 3 | US1 — Filter and browse the audit log | T005–T015 | `90ffc51` |
| 4 | US2 — Inspect an event and trace its correlation | T016–T020 | `0b209bd` |
| 5 | US3 — Live tail incoming events | T021–T025 | `80dd5de` |
| 6 | US4 — Export the current view | T026–T030 | `1a9b61b` |
| 7 | US5 — Save and reuse filter views | T031–T037 | `0cd58da` |
| 8 | Polish & Cross-Cutting Concerns | T038–T042 | `2c00554` |

### Phase 1 — Setup (Shared Infrastructure) — `4d442ec`
Created the empty module-skeleton directories (`src/features/audit/hooks/`,
`src/features/audit/components/`, `tests/features/audit/`) via `.gitkeep`
placeholders, then confirmed the pre-existing scaffold baseline (`npm ci && npm
run lint && npm run test && npm run build`) all exited 0 before any Audit code
was added. **Tests**: 20/20 (pre-existing scaffold suite). No code beyond
skeleton dirs.

### Phase 2 — Foundational (Blocking Prerequisites) — `c4c4243`
Added `schemas.ts` (Zod `AuditEvent`/`AuditEventsResponse`/`AuditFilter`,
covering the nested `actor`/`target`/`result`/`source` shapes and all 11
canonical filter params) and `filters.ts` (`auditFilterDefaults` + Day.js-backed
`validateRange`, resolving `range` presets to RFC3339 `start`/`end`, defaulting
to `24h`, allowing exactly 7 days, rejecting anything longer). **Tests**: no
dedicated suite yet (arrives with US1); `lint`/`build`/`typecheck` all green,
20/20 pre-existing tests still pass.

### Phase 3 — US1: Filter and browse the audit log — `90ffc51`
Delivered the MVP filtered log viewer: `api.ts` (`buildEventsKey`),
`hooks/useAuditEvents.ts` (`useSWRInfinite`-backed cursor pagination),
`components/states.tsx` (shared Loading/Empty/Error presenters),
`components/AuditFilters.tsx` (11 structured filters, no free-text),
`components/AuditTable.tsx` (FR-007 columns), `components/AuditToolbar.tsx`
(count + elapsed), `AuditPage.tsx` (composition root), and the `AuditRoute.tsx`
rewire (the one authorized external file edit). TDD: `filters.test.ts` (12
cases) and `auditEvents.test.tsx` (6 cases) were written first and confirmed
failing, then made to pass. **Tests**: 18/18 new; 38/38 suite-wide.

### Phase 4 — US2: Inspect an event and trace its correlation — `0b209bd`
Added `components/AuditEventDrawer.tsx` (flattened field + metadata kv list,
Copy JSON via `useClipboard` + notifications, Group-by-correlation-id action),
wired row selection into `AuditTable.tsx`, and wired the correlation re-query
into `AuditPage.tsx`. TDD: `eventDrawer.test.tsx` (8 cases) written first and
confirmed failing (missing component), then passing. **Tests**: 8/8 new; 46/46
suite-wide.

### Phase 5 — US3: Live tail incoming events — `80dd5de`
Added `buildLiveTailUrl` to `api.ts`, `hooks/useLiveTail.ts` (`~2000ms` poll via
`after_id`, dedupe-by-id, `600000ms` auto-off, restart-on-re-enable), and wired
the toggle into `AuditToolbar.tsx` / prepended-item merge into `AuditTable.tsx`.
TDD: `liveTail.test.tsx` (6 cases, Vitest fake timers) written first and
confirmed failing, then passing — covering prepend/no-reorder, dedupe, the
"no new events" stability case, poll-failure retry without losing rows, and the
10-minute auto-off/re-enable. **Tests**: 6/6 new; 52/52 suite-wide.

### Phase 6 — US4: Export the current view — `1a9b61b`
Added `buildExportUrl` to `api.ts` and `export.ts` (`triggerExport`: calls
`validateRange` first, blocks with a Mantine notification and no anchor on a
>7-day range, otherwise builds the `audit-<YYYYMMDD-HHMMSS>-<format>.<ext>`
filename and triggers a transient `<a download>` navigation — never
`fetch`→`Blob`), and added the CSV/JSONL export menu to `AuditToolbar.tsx`.
TDD: `export.test.ts` (4 cases) written first and confirmed failing, then
passing. **Tests**: 4/4 new; 56/56 suite-wide.

### Phase 7 — US5: Save and reuse filter views — `0cd58da`
Added `Operator`/`SavedView` Zod schemas to `schemas.ts`, `hooks/useOperator.ts`
(`GET /api/me` → `operatorScope = email || name || 'anonymous'`),
`hooks/useSavedViews.ts` (CRUD over `localStorage` via the scaffold
`preferences` helper, keyed `ak-audit-saved-views:<operatorScope>`, rejecting
duplicate names, degrading gracefully on a throwing `localStorage`), and
`components/SavedViewsBar.tsx`, wired into `AuditPage.tsx`. Because `AuditPage`
now calls `useOperator()` or every render, the three earlier US1–US3 test files
(`auditEvents.test.tsx`, `eventDrawer.test.tsx`, `liveTail.test.tsx`) needed a
shared `/api/me` fetch stub (extracted into `testUtils.ts`) to keep passing —
committed alongside this phase as a direct, in-scope regression fix. TDD:
`savedViews.test.tsx` (4 cases) written first and confirmed failing, then
passing. **Tests**: 4/4 new; 60/60 suite-wide.

### Phase 8 — Polish & Cross-Cutting Concerns — `2c00554`
Added `readOnly.test.ts` (the FR-015 regression guard inserted by the prior
`/speckit-analyze` fix — task T038 — renumbering the remaining Polish tasks to
T039–T042): drives the fully composed `AuditPage` through browse, drawer/
group-by, live-tail, and export flows with a `fetch` spy, asserting every call
is `GET` (or method-omitted) and that export only ever triggers an `<a
download>` navigation. Updated `web/dashboard/README.md`'s Project Layout
section to document that `AuditRoute.tsx` now renders the Audit tab. Ran the
full Validation Gate (all 9 items pass — see §1/§4) and cross-checked
`quickstart.md`'s 8 manual steps against the Vitest suites in lieu of a live
BFF (none available in this worktree). **Tests**: 1/1 new (`readOnly.test.ts`);
**61/61 suite-wide** — the final count reported in §1–§3 above.

---

## 8. User Story / FR / SC Completion Analysis

### User Stories (spec.md §User Scenarios & Testing)

| Story | Priority | Status | Notes |
|-------|----------|--------|-------|
| US1 — Filter and browse the audit log | P1 (MVP) | ✅ Complete | All 8 acceptance scenarios covered by `filters.test.ts` + `auditEvents.test.tsx`. |
| US2 — Inspect an event and trace its correlation | P1 | ✅ Complete | All 4 acceptance scenarios covered by `eventDrawer.test.tsx`, incl. the single-event correlation edge case. |
| US3 — Live tail incoming events | P2 | ✅ Complete | All 4 acceptance scenarios covered by `liveTail.test.tsx` with fake timers, incl. the "no new events" stability edge case. |
| US4 — Export the current view | P2 | ✅ Complete | All 4 acceptance scenarios covered by `export.test.ts`, incl. the >7-day block edge case. |
| US5 — Save and reuse filter views | P3 | ✅ Complete | All 5 acceptance scenarios covered by `savedViews.test.tsx`, incl. name-collision and storage-degradation edge cases. |

No user story was descoped, deferred, or left partially implemented.

### Functional Requirements (spec.md §Requirements)

All 15 FRs (FR-001–FR-015) are **MET** — see the detailed FR-by-FR table in
**§4. Issue Cross-Reference** above for phase/test/evidence mapping. Two items
worth calling out explicitly, per the orchestration brief:

- **FR-015 (read-only guard)** — this was the specific gap the prior
  `/speckit-analyze` pass flagged and fixed by inserting task **T038**
  (`readOnly.test.ts`) into the tasks.md Polish phase, renumbering the
  subsequent Polish tasks T038→T042 to T039→T042. That fix was **implemented
  and verified in this run** (Phase 8, commit `2c00554`): the regression test
  drives all four flows (browse/drawer/live-tail/export) end-to-end and asserts
  no non-`GET` request is ever issued and export never uses `fetch`. **Fully
  closed — no outstanding gap.**
- **FR-006 (result count) — documented realization, not a gap.** The spec text
  says "result count," but `GET /api/audit/events` has no server-side `total`
  field (research R3). The implementation shows the *loaded* event count plus
  a "more available" indicator while `next_cursor` is non-empty. This was an
  accepted design decision at planning time (plan.md Assumptions & Risks), not
  an implementation shortfall — flagged here for visibility, not as a defect.
- **Edge-case assertions** (spec.md §Edge Cases) — all 10 listed edge cases
  have a corresponding explicit test assertion: empty log/no matches
  (`auditEvents.test.tsx`), query failure retry (`auditEvents.test.tsx`),
  exact-7-day boundary (`filters.test.ts`, `export.test.ts`), live tail with no
  new events / interaction with drawer-copy not resetting timers
  (`liveTail.test.tsx`), single-event correlation group (`eventDrawer.test.tsx`),
  large-export streaming via anchor-not-fetch (`export.test.ts`), saved-view
  name collision and storage-unavailable degradation (`savedViews.test.tsx`),
  clipboard-unavailable failure (`eventDrawer.test.tsx`), and malformed/unknown
  deep-link filter values degrading per-field (`filters.test.ts`). **No edge
  case is untested.**

### Success Criteria (spec.md §Success Criteria)

| SC | Outcome | Status |
|----|---------|--------|
| SC-001 | Narrow to any filter combo, structured-only, reach matches in <15s | ✅ Structurally guaranteed (no server round-trip beyond one query; no free-text UI exists to slow the flow) |
| SC-002 | 100% filter-state URL round-trip incl. cross-tab deep link | ✅ `filters.test.ts` round-trips all 11 fields + presets + a raw deep-link URL |
| SC-003 | Result count + elapsed shown; paging with no dup/skip | ✅ `auditEvents.test.tsx` (count/elapsed) — see FR-006 note above for count semantics |
| SC-004 | Live-tail new events within ~2s, no clear, 10-min auto-off 100% | ✅ `liveTail.test.tsx` (fake-timer exact-interval + exact-timeout assertions) |
| SC-005 | Export matches filters, correct filename, 100% >7d blocked | ✅ `export.test.ts` |
| SC-006 | Saved views round-trip, persist, operator-scoped | ✅ `savedViews.test.tsx` |
| SC-007 | Group-by-correlation surfaces the full correlated set incl. pairs | ✅ `eventDrawer.test.tsx` |
| SC-008 | Every state (results/paging/live-tail/drawer) has empty + retry-able error | ✅ `states.tsx` reused across `AuditTable`/live-tail/group-by; asserted in `auditEvents.test.tsx`/`liveTail.test.tsx`/`eventDrawer.test.tsx` |

**All 8 success criteria hold** based on the passing Vitest suite; SC-001 is a
structural/qualitative guarantee (no timing harness exists in this frontend
test setup) rather than a measured wall-clock assertion — consistent with how
`quickstart.md` itself frames it (manual walkthrough cross-check, T042).

---

## 9. Suggested Fixes for Identified Gaps

**Zero GAP or PARTIAL items were identified** (see §5 Gap Analysis and §8
above) — all 15 FRs are MET, all 5 user stories are fully implemented, and all
8 success criteria hold with passing test coverage. No sub-agent was launched
for fix proposals because there is nothing at GAP/PARTIAL severity to fix.

For completeness, the three **advisory-level** (non-gap) items already
identified in §5/§6 already carry their own minimal fix descriptions and are
repeated here for a single point of reference (no new analysis needed —
each fix is a 1–2 line, low-risk change):

1. **LOW — `useOperator` hardcodes `/api/me`.** Fix: import `apiBasePath` from
   `src/config/runtime.ts` (already used by `api.ts`) and build the URL as
   `` `${apiBasePath}/me` ``, matching the pattern the rest of the module uses.
2. **LOW — no-op `onSelectRow` prop on `AuditPage`→`AuditTable`.** Fix: either
   delete the prop from both the `AuditPage` call site and the `AuditTableProps`
   type (since `AuditTable` owns selection internally via T018), or repurpose it
   as a page-level analytics/telemetry hook if one is desired later — whichever
   the maintainers prefer; either is a same-file, low-risk change.
3. **WARN (tracked, not a code fix) — full-stack Testcontainers e2e deferred.**
   No local fix is applicable; this is an epic-level tracking item. Action is
   to confirm epic integration issue **#38** carries a task that stands up the
   dashboard against a live BFF (Testcontainers) exercising all five Audit
   user stories, consistent with the same deviation accepted for `020` and
   `025`.

---

## 10. Action Items for User Review

Consolidated from §6 and §9, prioritized. **There are no BLOCKER or HIGH items
— the feature is ready for PR as-is.**

**BLOCKER** — none.

**HIGH** — none.

**MEDIUM** — none.

**LOW**
1. Align `useOperator.ts` on `${apiBasePath}/me` instead of the hardcoded
   `'/api/me'` literal, for a single URL source of truth with `api.ts`.
2. Remove (or intentionally repurpose) the no-op `onSelectRow={() => {}}` prop
   threaded from `AuditPage.tsx` into `AuditTable.tsx`.
3. (Tracking, not this feature's blocker) Confirm epic integration issue **#38**
   has a scheduled task for the full-stack dashboard↔live-BFF Testcontainers
   e2e suite covering the Audit tab (constitution Principle I bounded
   deviation C1 closure) before epic **#16** is considered fully closed.

**Informational** (no action required)
- `vite build`'s >500 kB chunk-size advisory is pre-existing scaffold behavior
  (zero new dependencies were added by this feature) and is not a regression.
- FR-006's "result count" is realized as loaded-count + "more available"
  rather than a server-side grand total — an accepted, documented design
  decision (research R3), not a defect; call out only if product expectations
  around "count" ever change.

---

## 11. Post-Review Fix Pass

Follow-up pass (2026-07-01, same day) addressing the §10 Action Items and
converging `/speckit-review-run` to zero Critical/Important issues, per the
project's post-review remediation workflow (precedent: 020/025).

### Step 1 — Action-item fixes (from §10)

| # | Action item | Bucket | Outcome |
|---|--------------|--------|---------|
| 1 | `useOperator` hardcodes `/api/me` | FIX NOW | Fixed — `hooks/useOperator.ts` now builds `ME_URL` as `` `${apiBasePath}/me` `` (imported from `config/runtime.ts`), matching the pattern already used in `api.ts`. |
| 2 | No-op `onSelectRow={() => {}}` prop threaded `AuditPage` → `AuditTable` | FIX NOW | Fixed — the prop, its type-signature field, and the `handleSelectRow` wrapper were removed entirely; the row's `onClick` now calls `setSelectedEvent(event)` directly (selection was already owned internally by `AuditTable`). |
| 3 | Full-stack dashboard↔live-BFF Testcontainers e2e (constitution C1) | **CLOSED** | Landed on `029-wave3-integration`: `tests/system/us_bff_users_onboarding_e2e_test.go` (AC-01 onboarding chain with paired-audit assertions). Epic integration issue **#38** retains process closure only.

Both FIX NOW items were verified with `npm run lint`, `npm run test`, and
`npm run build` (all exit 0) immediately after the change.

### Step 2 — `/speckit-review-run` outcome

Ran the full default review (`code`, `comments`, `tests`, `errors`, `types`,
`simplify` — all six enabled in `review-config.yml`) against the branch diff,
via parallel review sub-agents per aspect.

**Round 1** (reviewing the Step 1 fixes above): `code`, `comments`, `types`,
and `simplify` reported no Critical/Important issues. `tests` reported no
critical gaps (only non-blocking improvement notes). `errors` independently
surfaced two issues **not related to the Step 1 fixes** — pre-existing gaps
the deeper re-audit caught that the original review's checklist hadn't:
- **HIGH** — `components/AuditFilters.tsx`'s dynamic `import('@mantine/dates')`
  had no `.catch()`, silently leaving the custom-range UI in a permanent
  read-only fallback with zero user/console feedback on a chunk-load failure.
- **MEDIUM** — `hooks/useOperator.ts`'s SWR `error` was discarded by
  `AuditPage.tsx`, so a failed identity lookup silently and permanently
  fell back to `'anonymous'` operator scope (affecting Saved Views'
  storage-key partitioning) with no user-facing indication.

Both were fixed immediately (added a `.catch()` with logging + a red
notification + an inline field error to `AuditFilters.tsx`; surfaced
`useOperator`'s typed error via a yellow `Alert` in `AuditPage.tsx`), plus new
regression tests were added (`tests/features/audit/useOperator.test.tsx`,
`tests/features/audit/auditFilters.test.tsx`, and one new case in
`auditEvents.test.tsx`). Re-verified with lint/test/build (all exit 0).

**Round 2** (reviewing the error-handling fixes above): all six aspects
reported **zero Critical/Important issues**. `errors` confirmed both Round 1
findings resolved with no new CRITICAL/HIGH introduced (two LOW-severity,
non-blocking nitpicks noted for completeness only). `simplify` suggested one
easy, safe DRY cleanup (hoisting a duplicated fallback-error string in
`AuditFilters.tsx`), which was applied. `tests` flagged — as a non-blocking
"Important Improvement," explicitly not a blocking Critical gap — that the
custom-range picker's happy path had no dedicated test; closed proactively by
adding `tests/features/audit/auditFilters.test.tsx` (4 tests covering the
resolved-import render, the ISO conversion on picker change/clear, and the
non-custom-preset no-render case).

**Verdict: CONVERGED after 2 rounds** (of a maximum 4) — Round 2 came back
clean on all six aspects. Final gate: `npm run lint` (0 issues), `npm run
test` (71/71 passing, 13 files, up from the pre-fix-pass 61/11), `npm run
build` (tsc + vite, exit 0).

### DEFER — cross-cutting (itemized, for the later cross-worktree pass)

- **Item**: Full-stack dashboard↔live-BFF Testcontainers e2e suite exercising
  all five Audit-tab user stories (US1–US5) against a live BFF, closing the
  constitution Principle I bounded deviation **C1** documented in §1/§6/§9.
  **Owning issue**: epic integration effort **#38** (same precedent as
  features `020` and `025`, per §1/§9/§10 above). **Why deferred**: no server
  process ships in this feature (`web/dashboard/` is a pure frontend
  consuming an external BFF); the runtime dependency itself is covered by
  `025`'s Go system tests, and a genuine dashboard↔BFF integration harness is
  an epic-level concern spanning multiple chunks, not something this
  worktree's frontend-only scope can satisfy in isolation.

No other items were deferred as cross-cutting — every other §10 action item
was either fixed directly in this worktree (Step 1 above, plus the two
error-handling findings surfaced in Round 1 of Step 2) or was process-only
(see below).

### SKIP — process-only

- §10 item "mark task complete" / "open a PR" type items: none were
  explicitly listed as separate action items in §10 beyond the three already
  bucketed above; the two Informational notes (chunk-size advisory, FR-006
  count semantics) explicitly state "no action required" and were treated as
  such — skipped.

## 12. Wave-3 Post-Validation Fix Pass (adapted `complete-review-validation`, second session)

**Date**: 2026-07-01 | **Worktree**: `agentkeeper--029-wave3-integration` | **Scope**: adapted
`complete-review-validation` across all three merged features + cross-cutting fixes, run
against the fully-uncommitted working tree. No commits, no push, no issue edits — all
changes below are in the uncommitted working tree per the operator's instruction.

### 12.1 Critical fix: `correlation_id` was silently unpopulated for every audit event this tab displays

**Finding**: this feature's entire value proposition is browsing/exporting the audit log —
`schemas.ts`'s `AuditEventSchema` includes `correlationId`, `AuditTable.tsx`/`AuditEventDrawer.tsx`
render it, and `filters.ts` supports filtering by it. But before this pass, **no producer in
the system ever stamped `CorrelationID` on an `audit.Event`** — client-admin's and
session-manager's audit emitters left the field permanently empty, so this tab's
correlation-ID column/filter/drawer field was live UI wired to a value that could never be
non-empty in practice. The AC-01/C1 onboarding e2e test (landed by the prior session against
issue #38) had a vacuous assertion masking exactly this gap (`if downstream.CorrelationID != ""`
guard that was always false).

**Fix** (shared infra; not an audit-tab file change, but directly fixes what this tab
displays):
- `pkg/operator/identity.go`: added `WithCorrelationID`/`CorrelationIDFromContext` for
  request-scoped correlation-ID propagation via context.
- `pkg/httpmw/correlation.go` (new): `CorrelationID` middleware — resolves one correlation
  ID per request (`X-Correlation-Id`, falling back to `X-Request-Id`, else a fresh UUID),
  stores it in context, echoes it on the response. Wired into
  `internal/admin/transport/http/routes.go`, `internal/session/transport/http/routes.go`,
  and `internal/dashboard/transport/http/router.go`.
- `internal/admin/service/audit_emitter.go` + `internal/session/service/audit_emitter.go`:
  `Emit` now stamps `CorrelationID: operator.CorrelationIDFromContext(ctx)` on every
  outbound `audit.Event` — this is the field this tab's `AuditEventSchema.correlationId`
  reads. Zero changes to individual `AuditEvent{}` call sites.
- A second, deeper bug (`internal/dashboard/identity.ResolveCorrelationID` minting two
  different UUIDs per request when no OTel span is live) was also fixed — see specs/026
  §13.2 for the full root-cause writeup; relevant here because dashboard-api's own
  operator-intent audit events (also visible in this tab) were affected too.
- Tightened the AC-01 test's `assertPairedAuditStep` to unconditionally assert
  `NotEmpty`+equality instead of the vacuous conditional guard.

**Tests**: `pkg/httpmw/correlation_test.go`; `TestAuditEmitter_StampsCorrelationIDFromContext`
/ `..._CorrelationIDEmptyWhenNotPropagated` in both admin's and session-manager's
`audit_emitter_test.go`. No audit-tab frontend test needed changes — `schemas.ts` and the
rendering components already correctly handle a populated `correlationId` (they were only
ever exercised with empty/absent values against real backend data before now). Verified via
`make test-system`'s live Testcontainers run (§12.3) that `apikey.created`/`session.revoked`
audit events now carry a real, matching correlation ID end-to-end.

**Severity**: **HIGH** — this tab's correlation-ID column, filter, and drawer field were
built correctly against a schema that real production audit events could never actually
populate. Not a frontend defect (the tab code was correct), but a backend gap that made one
of this feature's documented capabilities (correlating an operator action across services
via the audit log) non-functional until now.

### 12.2 Cross-cutting: Makefile `dashboard-*` alias rename (no functional effect on this feature)

`dashboard-build` (duplicate of `build-dashboard-api`) removed; `dashboard-lint`/
`dashboard-test` renamed to `lint-dashboard-api`/`test-dashboard-api` to disambiguate from
`ui-lint`/`ui-test` (which target `web/dashboard`). No `028-audit-tab` file references these
targets. Full detail: specs/026 §13.3.

### 12.3 Validation gate (this pass, fresh run — all green)

```
make lint                                    → golangci-lint run ./...        0 issues
make build                                   → all 6 service binaries built    exit 0
make test-unit                               → 42 packages ok, 0 FAIL          exit 0
make test-system                             → PASS — see specs/026-users-tab §13.6 (run once, shared across all three specs): exit 0, 1418 "--- PASS" / 0 "--- FAIL", incl. TestUS_BFFUsersOnboardingE2E
cd web/dashboard && npm run lint              → eslint .                       exit 0
cd web/dashboard && npm run typecheck:tests   → tsc -p tsconfig.test.json       exit 0
cd web/dashboard && npm test                  → 35 files, 177 tests, 0 failed   exit 0
cd web/dashboard && npm run build             → tsc -b && vite build           exit 0
```

### 12.4 Deliberately left open (pure process, not code)

1. **Epic sub-issue #38 process closure** (§1/§11, carried from prior passes): closing the
   GitHub issue itself is out of scope per the operator's instruction. The code scope #38
   tracked is not just present but now correctly proves what it claims (§12.1).
2. No other code, test, or doc follow-up remains open from this pass.

**No commits, no `git push`, no GitHub issue edits were made during this pass** — every fix
above is in the uncommitted working tree, consistent with every prior pass on this
integration branch.
