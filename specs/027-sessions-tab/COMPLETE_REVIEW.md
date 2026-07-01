# Complete Review & Validation Report

**Feature**: Operator Dashboard — Sessions Tab (Grouped Live Session Observability)
**Spec**: `specs/027-sessions-tab/`
**Report path**: `specs/027-sessions-tab/COMPLETE_REVIEW.md` (this file)
**Log directory**: `/tmp/speckit-pipeline-027-sessions-tab-20260701-155834`
**Intermediates**:
- Verify:  `/tmp/speckit-pipeline-027-sessions-tab-20260701-155834/complete-review-verify.md`
- Review:  `/tmp/speckit-pipeline-027-sessions-tab-20260701-155834/complete-review-review.md`
- Logs:    `/tmp/speckit-pipeline-027-sessions-tab-20260701-155834/complete-review-logs.md`
- Gate logs: `…/gate-lint.txt`, `…/gate-typecheck.txt`, `…/gate-test.txt`, `…/gate-build.txt`
**Issue**: https://github.com/bivas/agentkeeper/issues/35 (`bivas/agentkeeper#35`; parent epic #16, chunk 7.6; PRD FR-050–059; AC-09)
**Date**: 2026-07-01
**Branch**: `027-sessions-tab`
**Verdict**: **PASS** (was **WARN** at initial review §1–§10; all findings F1–F5 fixed in
§11, the R2 upstream dependency resolved in §12, and the correlation-ID/coverage findings
from the wave-3 adapted validation pass closed in §13 — see §13 for the final state)

> **Run note.** No official `/tmp/speckit-pipeline-*` directory existed (the 11 phases
> were committed directly on the branch, not via the pipeline script). Per the operator's
> instruction a fresh `LOG_DIR` was created and used. This environment could not spawn
> background sub-agents, so the three pillars (verify / review / log-analysis) were run
> **inline by the reviewer**, read-only — no file edits (beyond this report + the three
> LOG_DIR intermediates), no `git push`, no issue edits, no commits.

---

## 1. Speckit Verify (sub-agent A)

**Verdict: WARN.** Full output: `…/complete-review-verify.md`.

- All **51 tasks (T001–T051)** are `[X]` and map to the 11 phase commits
  (`c83aa40` Phase 1 … `8b8c852` Phase 11). T017 is correctly a coordination-only
  task (no backend/`024` edits from this worktree).
- Gates re-run live, all green: `lint` 0, `typecheck:tests` 0, `test:coverage` 0
  (49/49), `build` 0. Zero new deps (`package.json` diff empty; lockfile delta =
  `engines` metadata only).
- Constitution I–V honored (adapted to the epic-#16 frontend toolchain, bounded
  deviation C1 inherited from `020-frontend-scaffold`), with **one non-blocking
  Principle-III exception** (shared `mutation.ts` importing a feature schema).
- Route/word reconciliations are documented and correctly implemented
  (`POST …/sessions/revoke-all` per R1; typed word = client display name per R7).
- **Why WARN, not PASS**: (1) a recent-24h SWR key-stability defect that deviates
  from FR-009/FR-019 at runtime but is masked by clock-frozen tests; (2) the real,
  OUT-OF-SCOPE upstream #28 data dependency (individual sessions + `apiKeyPrefix`).

## 2. Speckit Review (sub-agent B)

**Verdict: WARN.** Full output: `…/complete-review-review.md`.

High code quality — strict TS, clean `api`/`components`/`lib` layering, hooks-only
components, Zod at the boundary, correct confirmation gates, strong accessibility,
and exemplary FR-021 secret hygiene. Findings:

| # | Sev | Finding |
|---|-----|---------|
| F1 | MEDIUM | Recent-24h SWR key embeds a live `dayjs()` window (`keys.ts:32-36`) → key churns every render at runtime: breaks Manual/interval polling **and** revoke revalidation targeting *in the 24h view*. Masked by `vi.setSystemTime` in tests. |
| F2 | LOW-MED | `lib/api/mutation.ts:4` imports `ErrorEnvelopeSchema` from `features/sessions` — a shared transport module depending on a feature (Principle III/IV inversion). Move the platform envelope into `lib/api/`. |
| F3 | LOW | `SessionDrawer` shows a captured `SessionItem` snapshot; after an in-drawer revoke the drawer keeps stale status until re-opened (list still revalidates). UX nit, not a spec violation. |
| F4 | INFO | `mutation.ts` error/fallback branches uncovered (68% stmts). |
| F5 | INFO | ~~Single 647.89 kB JS bundle (>500 kB warning) — pre-existing scaffold trait.~~ **RESOLVED/VERIFIED** (2026-07-01, wave-3 integration): `026-users-tab` added `manualChunks` vendor-splitting in `web/dashboard/vite.config.ts`; `npm run build` now emits four JS chunks with no Vite >500 kB warning — `vendor-icons` 3.73 kB, `vendor-react` 90.69 kB, `index` 327.70 kB, `vendor-mantine` 375.80 kB (gzip: 1.31 / 30.73 / 98.90 / 110.64 kB). |

## 3. Log Analysis (sub-agent C)

**Verdict: PASS.** Full output: `…/complete-review-logs.md`.

```
─── 1. EXECUTION ERRORS ─  [PASS] lint/typecheck/test/build all exit 0; no unresolved errors.
─── 2. RISKY FILES ──────  [PASS] clean tree; nothing staged; no secrets/binaries/artifacts;
                                   no deletions or renames; no file >1MB.
─── 3. TEST RESULTS ─────  [PASS] 49 run | 49 passed | 0 failed | 0 skipped (11 files).
                                   Coverage: stmts 90.86% / branch 78.94% / funcs 89.62% /
                                   lines 91.71% over features/sessions/** + lib/api/mutation.ts.
                                   Full-stack Testcontainers = epic #38 (out of scope, C1).
─── 4. REMOTE PUSH ──────  [PASS] branch has NO upstream; nothing pushed to origin.
─── 5. GENERAL CONCERNS ─  [WARN] 3 non-blocking: F1 key churn, F2 layer inversion, bundle size.
                                   No TODO/FIXME, no hardcoded secrets, commit convention OK,
                                   zero new deps (lockfile delta = engines only).
VERDICT: PASS
```

## 4. Issue Cross-Reference

**Source**: GitHub `bivas/agentkeeper#35` — "[web/dashboard] Sessions tab — grouped
live session observability (chunk 7.6)" (epic #16; PRD FR-050–059; AC-09). FR wording
below is from `spec.md` (which maps to the PRD FR-050–059 range).

| FR / AC | Status | Phase | Test Coverage | Evidence |
|---------|:------:|-------|---------------|----------|
| FR-001 grouped default view, one row per client | MET | 3 (US1) | `groupTable.test.tsx` | `GroupTable.tsx`, `GroupRow.tsx` |
| FR-002 group columns (name+id, count, earliest/latest…) | MET | 3 | `groupTable.test.tsx` | `GroupRow.tsx:43-92` |
| FR-003 `latestRotationAt` only when count>1 | MET | 3 | `groupTable.test.tsx` | `GroupRow.tsx:40,80` |
| FR-004 group expandable → session rows | MET¹ | 4 (US2) | `expansion.test.tsx` | `GroupTable.tsx:20-32`, `ClientSessionList.tsx` |
| FR-005 session row fields (trunc id+copy, status, times, prefix) | MET¹ | 4 | `expansion.test.tsx` | `SessionRow.tsx` |
| FR-006 created abs+rel; expires abs+countdown | MET | 4 | `expansion.test.tsx` | `SessionRow.tsx`, `lib/time.ts` |
| FR-007 blank `apiKeyPrefix` for non-key sessions | MET | 4 | `expansion.test.tsx` (blank assert) | `SessionRow.tsx:69,119` |
| FR-008 view toggle active / recent-24h + status column | MET | 7 (US4) | `viewToggle.test.tsx` | `SessionsToolbar.tsx`, `keys.ts` |
| FR-009 interval 5/15/30/60/Manual, default 15, Manual disables | MET² | 8 (US5) | `refreshPreference.test.ts` | `SessionsToolbar.tsx`, `refreshPreference.ts` |
| FR-010 persist interval per operator, restore on reload | MET | 8 | `refreshPreference.test.ts` (`ak-sess-refresh`) | `refreshPreference.ts` |
| FR-011 revoke individual gated by explicit confirm (AC-09) | MET | 5 (US3) | `revoke.test.tsx` | `RevokeSessionModal.tsx`, `useRevoke.ts` |
| FR-012 revoke-all typed confirm; disabled until exact word | MET | 5 | `revoke.test.tsx` (disabled/enabled) | `RevokeAllModal.tsx:26` |
| FR-013 "Revoked N sessions" notification | MET | 5 | `revoke.test.tsx` | `useRevoke.ts:61-64` |
| FR-014 every revoke requires explicit confirmation | MET | 5 | `revoke.test.tsx` | both revoke modals |
| FR-015 click → drawer full fields + revoke + view-audit | MET¹ | 9 (US6) | `drawer.test.tsx` | `SessionDrawer.tsx` |
| FR-016 view-audit → `/audit?target_id=…&target_type=session` | MET | 9 | `drawer.test.tsx` (URL assert) | `SessionDrawer.tsx:82-88` |
| FR-017 searchable client filter + 24h-only status multi-select | MET | 10 (US7) | `filtersUrl.test.tsx` | `SessionsToolbar.tsx:54-73` |
| FR-018 view+filters in URL; restore on fresh load | MET | 10 | `filtersUrl.test.tsx` (round-trip) | `filters.ts`, `useFilterState` |
| FR-019 success/failure notify + revalidate; no false revoked | MET² | 5/6 (US3/US8) | `revoke.test.tsx` (failure path) | `useRevoke.ts` |
| FR-020 consistent loading/empty/error + retry; refresh no-mask | MET | 3/11 | `groupTable`/`expansion`/`drawer` tests (T047) | `components/states/*` |
| FR-021 never display/log/retain raw secrets; prefix-only | MET | all | `expansion.test.tsx`, SC-009 | `SessionRow`/`SessionDrawer` (`?? ''`), `schemas.ts` |
| **AC-09** per-session revoke (owned criterion) | MET | 5 | `revoke.test.tsx` | `RevokeSessionModal` + `useRevoke.session` |

¹ **MET at the frontend layer**, built & tested against the **pinned `SessionItem`
schema** with stubbed `fetch`. The live per-client *individual-session* read and the
per-session `apiKeyPrefix` field are **not yet exposed by the merged Sessions BFF (#28)**
— see the OUT-OF-SCOPE upstream dependency below. This is a deliberate,
already-documented deferral (Risk R2 / Research R2 / T017), **not** a gap in this feature.

² **MET, with a runtime caveat**: correct in the active/default view; in the
**recent-24h** view finding **F1** (time-derived SWR key) currently undermines the
"Manual disables auto-refresh" guarantee (FR-009) and the revoke revalidation
targeting (FR-019). Tests pass because they freeze the clock. See Gap Analysis.

**Coverage**: 21 / 21 FRs implemented at the frontend layer (+ AC-09). 0 GAP, 0 PARTIAL.

**Scope drift**: None material. One extra component beyond the plan's file list —
`components/ClientSessionList.tsx` — is a reasonable decomposition (it isolates the
per-group flat-read SWR list; plan had folded this into `GroupTable`/`SessionRow`).
It maps directly to FR-004/US2. **Recommended action: KEEP** (improves the layer
boundary, no behavioral drift).

## 5. Gap Analysis

**No `GAP` items and no `PARTIAL` items** against the FR set. The items below are (a)
an explicitly deferred upstream dependency (OUT-OF-SCOPE, not a gap) and (b) two
runtime/code-quality defects that the WARN verdict is based on.

### OUT-OF-SCOPE (deferred upstream — must resolve for full production readiness)

```
- R2 / FR-005·FR-007·FR-004·FR-015: individual per-client sessions + per-session `apiKeyPrefix`
  Classification:   OUT-OF-SCOPE — explicitly deferred to Sessions BFF #28 / specs/024-bff-sessions
  Why (not a gap):  The merged BFF exposes only the grouped aggregate read + single-session
                    revoke. Planning deliberately pinned the `SessionItem` schema (data-model §2)
                    and built/tested US2 & US6 against stubbed `fetch` shaped to it (Research R2
                    mitigation). Tracked as coordination task T017 (not a code task).
  Real-world impact: US2 "expand → sessions" and US6 "session drawer detail" (incl. the
                    non-secret API-key prefix) will not show live data until #28 adds the
                    flat read `GET /api/sessions?client_id={id}&group=false` → { sessions[], nextCursor }
                    including `apiKeyPrefix` (blank/absent for non-key sessions).
  How to close:     Resolve T017 with the #28 owner (comment on #28 or a tracking issue);
                    the tab already isolates the URL/flag in `useClientSessions`/`keys.ts`
                    so confirming/adjusting the route touches one place. No frontend rework
                    expected if the BFF matches the pinned schema.
  Effort estimate:  M (backend #28 work, not this branch)
  Severity:         HIGH for end-to-end US2/US6 value; not a blocker for this presentation-only branch
```

### Defects (basis for WARN — fixable in this branch)

```
- F1 / FR-009 (Manual) + FR-019 (revalidation), recent-24h view only
  Why it is a defect: web/dashboard/src/features/sessions/api/keys.ts:32-36 bakes a live
                      `dayjs()` start/end window into the SWR key, which is recomputed every
                      render → the recent-24h key churns at runtime. Effects: (a) auto-refresh
                      cadence (incl. Manual=0) is no longer honored in the 24h view; (b)
                      `useRevoke.revalidate()` rebuilds the key with a fresh `now` that won't
                      match the mounted hook, so a revoke in the 24h view may not revalidate
                      the shown data. Missed by tests because every suite freezes time via
                      `vi.setSystemTime(FAKE_NOW_MS)`. Active/default view is unaffected.
  How to fix:         Stabilize the key — snap `now` to a coarse bucket (floor to the minute or
                      to the refresh interval) in the key builder, OR compute start/end outside
                      the SWR key and pass them through the fetcher. Add a test that advances the
                      real/faked clock a few seconds and asserts the SWR key (and thus request
                      count / mutate target) is stable across renders in the 24h view.
                      File(s): keys.ts; test: viewToggle.test.tsx / revoke.test.tsx.
  Effort estimate:    S
  Severity:           MEDIUM

- F2 / Principle III–IV (layer boundary), architectural cleanliness
  Why it is a defect: web/dashboard/src/lib/api/mutation.ts:4 imports `ErrorEnvelopeSchema` from
                      `../../features/sessions/api/schemas`. `mutation.ts` is the shared transport
                      seam intended for reuse by sibling Wave-3 tabs; importing a feature schema
                      inverts the dependency (a `lib/` module depending on a feature).
  How to fix:         Move `ErrorEnvelopeSchema` (a platform error shape per data-model §6) into
                      `src/lib/api/` (e.g. beside errors.ts); optionally re-export from the feature.
                      File(s): new/updated src/lib/api/*.ts, mutation.ts, schemas.ts.
  Effort estimate:    S
  Severity:           LOW-MEDIUM
```

### Advisory (no action required to ship)

```
- F3 drawer snapshot staleness (LOW) — optionally close drawer on revoke or derive
  the drawer session from live data by id.
- F4 mutation.ts error-branch coverage 68% (INFO) — add fallback/validation-path tests.
- ~~F5 647.89 kB bundle (INFO) — pre-existing scaffold trait; route-level code-splitting owned elsewhere.~~ **RESOLVED/VERIFIED** — `manualChunks` in `web/dashboard/vite.config.ts` (`026-users-tab`); build produces split vendor/app chunks (largest: `vendor-mantine` 375.80 kB, `index` 327.70 kB) with no >500 kB warning.
```

### Note on issue-text vs. implemented behavior (informational, not gaps)
- Issue #35 "Done when" says "Per-session + per-client revoke (typed confirm on all)".
  The refined spec (FR-011/FR-014 explicit confirm for per-session; FR-012 typed-word
  gate for per-client only) is what shipped. This is a documented spec refinement, MET.
- Per-client route and confirmation word differ from the literal issue/epic wording
  (`DELETE /api/users/{clientId}/sessions` / word `revoke`); both were deliberately
  reconciled against the delivered BFF (R1: `POST …/sessions/revoke-all`; R7: word =
  client display name). Correct and documented.

## 6. Overall Verdict

| Pillar | Result |
|--------|:------:|
| Speckit verify | WARN |
| Speckit review | WARN |
| Log analysis   | PASS |
| Issue coverage | 21 / 21 FRs met (frontend) + AC-09 |
| Gaps           | 0 GAP · 0 PARTIAL |
| Scope drift    | 0 (1 justified extra component — KEEP) |
| Risky files    | 0 |
| Remote push    | none (no upstream configured) |

**Final verdict**: **WARN — review concerns; no blocking gaps.** The branch is
complete (51/51 tasks), all gate commands are green (lint + typecheck + 49/49 tests +
build), zero new dependencies, clean working tree, and nothing pushed. All 21 FRs +
AC-09 are implemented at the presentation layer and covered by per-story tests. WARN
(not PASS) reflects two fixable concerns plus one real upstream dependency.

**Action items** (recommended order):
1. **Fix F1** — stabilize the recent-24h SWR key (floor/bucket the time window) so
   FR-009 "Manual" and FR-019 revalidation hold at runtime in the 24h view; add a
   clock-advancing test so it can't regress. (S, MEDIUM)
2. **Fix F2** — relocate `ErrorEnvelopeSchema` into `src/lib/api/` to restore the
   transport/feature layer boundary before sibling tabs reuse `apiMutate`. (S)
3. **Track/resolve R2 (T017)** with the Sessions BFF #28 owner — the flat
   individual-session read + per-session `apiKeyPrefix`. Required for US2/US6 to show
   live production data; not a blocker for merging this presentation-only branch. (M, upstream)
4. (Optional) F3–F4 advisories: drawer-on-revoke UX, mutation.ts error-branch tests.
   ~~F5 bundle code-splitting~~ — **RESOLVED/VERIFIED** via `manualChunks` in `vite.config.ts` (`026-users-tab`).

---

## 7. Phase-by-Phase Implementation Summary

All 11 phases were implemented strictly sequentially (implement sub-agent → evaluate → commit sub-agent), each scoped to exactly the task IDs below, with `npm run lint && npm run test && npm run build` (and later `typecheck:tests` / `test:coverage`) re-verified green before each commit.

| # | Phase name | Task IDs | What was implemented | Test results at commit time | Commit |
|---|---|---|---|---|---|
| 1 | Setup (Shared Infrastructure) | T001–T002 | Confirmed zero new npm deps needed (Mantine v8, SWR, Zod, Day.js, React Router already present from `020-frontend-scaffold`); ran `npm install` to materialize `node_modules` (was absent in this worktree); created the `src/features/sessions/{api,components,components/states,lib}/` and `tests/features/sessions/` skeleton (`.gitkeep` placeholders) | No dedicated tests (scaffolding phase) | `c83aa40` |
| 2 | Foundational (Blocking Prerequisites) | T003–T009 | `schemas.ts` (all Zod domain schemas), `filters.ts` (`FilterStateSchema` + defaults), `keys.ts` (SWR key builders), `errors.ts` extended with `ApiError`, `mutation.ts` (new `apiMutate` transport seam), `lib/time.ts` (Day.js abs/rel/countdown helpers), `lib/refreshPreference.ts` (`ak-sess-refresh` wrapper) | `build` 0, `lint` 0, `typecheck:tests` 0 (no dedicated tests — pure seams consumed by later phases) | `3d79567` |
| 3 | US1 — Grouped sessions view (MVP) | T010–T016 | `useSessionGroups.ts`; shared `LoadingState`/`EmptyState`/`ErrorState`; `GroupRow.tsx` (6 aggregates, conditional `latestRotationAt`); `GroupTable.tsx`; `SessionsTab.tsx` mounted at `/sessions` (replacing the scaffold placeholder) | lint 0 · test 0 (23/23) · build 0 | `6f827dc` |
| 4 | US2 — Expand group → individual sessions | T017–T022 | T017 coordination task confirmed (R2 gap documented in `contracts/sessions-consumption.md` §2; no backend/`024-bff-sessions` edits made); `useClientSessions.ts` (isolates the assumed `group=false` flat-read URL in one file); `SessionRow.tsx` (copy id, status badge, abs+rel/countdown, blank `apiKeyPrefix`); `ClientSessionList.tsx`; expand/collapse wired into `GroupRow`/`GroupTable` | lint 0 · test 0 (27/27) · build 0 | `bff8db9` |
| 5 | US3 — Revoke session / revoke-all client | T023–T028 | `useRevoke.ts` (`apiMutate` + SWR `mutate` + success notification); `RevokeSessionModal.tsx`; `RevokeAllModal.tsx` (typed-word gate, exact match); wired "Revoke"/"Revoke all" actions into `SessionRow`/`GroupRow` | lint 0 · test 0 (29/29) · build 0 | `d1c2fa6` |
| 6 | US8 — Failure-path notify + multi-key revalidation | T029–T030 | Extended `revoke.test.tsx` with a failure-path section (non-2xx `ErrorEnvelope` for both revoke routes); fixed `useRevoke.ts` to call `mutate()` on both `groupedSessionsKey` and (when applicable) `clientSessionsKey` on **failure** as well as success, closing the "no stale revoked state" guarantee (FR-019) | lint 0 · test 0 (31/31) · build 0 | `b9bf35d` |
| 7 | US4 — Active-only ↔ recent-24h view toggle | T031–T034 | `viewToggle.test.tsx`; `SessionsToolbar.tsx` (Mantine `SegmentedControl` bound to `FilterState.view`); wired into `SessionsTab`; visible status `Badge` on `SessionRow` in 24h view | lint 0 · test 0 (34/34) · build 0 | `7bd0f81` |
| 8 | US5 — Refresh cadence + persisted preference | T035–T037 | `refreshPreference.test.ts`; refresh-interval `Select` (5s/15s/30s/60s/Manual) + explicit "Refresh" button added to `SessionsToolbar`; `refreshIntervalMs` threaded through `SessionsTab` → `GroupTable`/`GroupRow`/`ClientSessionList` → `useSessionGroups`/`useClientSessions` | lint 0 · test 0 (38/38) · build 0 | `e7953b1` |
| 9 | US6 — Session drawer + audit drill-down | T038–T041 | `drawer.test.tsx`; `SessionDrawer.tsx` (full `SessionItem` detail, reuses `useRevoke.session`/`RevokeSessionModal`, "View audit events" → `useNavigate()` to `/audit?target_id={id}&target_type=session`); `drawerSessionId` state + row-click wiring through `SessionsTab`/`GroupTable`/`GroupRow`/`ClientSessionList`/`SessionRow` | lint 0 · test 0 (41/41) · build 0 | `8480b76` |
| 10 | US7 — Client/status filters + URL sync | T042–T046 | `filtersUrl.test.tsx`; searchable client `Select` + 24h-only status `MultiSelect` added to `SessionsToolbar` (client options derived from loaded groups per Research R6); confirmed `SessionsTab` sources all filter state exclusively from `useFilterState`; **bugfix found and fixed in this phase**: `filters.ts`'s `FilterStateSchema` didn't round-trip a single `?status=` URL param (scaffold's `useFilterState` passes a scalar for one value, schema expected an array) — fixed with `z.preprocess` | lint 0 · test 0 (46/46) · build 0 | `48ac0da` |
| 11 | Polish & Cross-Cutting Concerns | T047–T051 | Added the FR-020 "persistent error not masked by refresh" case to `groupTable.test.tsx`, `expansion.test.tsx`, `drawer.test.tsx`; confirmed `test:coverage` emits coverage over `src/features/sessions/**` + `src/lib/api/mutation.ts` (90.86% stmts overall); ran and passed all quickstart gate commands (`lint`, `test`, `test:coverage`, `build`, `typecheck:tests`); mapped the quickstart manual-walkthrough steps to the automated suite (steps 2/7 flagged with the R2 caveat, not live-verifiable pre-#28); confirmed zero new npm dependencies against the `origin/main` merge-base (only lockfile delta = incidental `engines` metadata sync from Phase 1's `npm install`) | lint 0 · test 0 (49/49) · test:coverage 0 (90.86%) · build 0 · typecheck:tests 0 | `8b8c852` |

**Aggregate**: 51/51 tasks complete, 11/11 phases committed, 49 tests passing at final state, zero blockers encountered across the entire pipeline.

---

## 8. User Story / FR / SC Completion Analysis

### User Stories (spec.md)

| User Story | Priority | Status | Phase(s) | Notes |
|---|---|---|---|---|
| US1 — See active sessions grouped by client | P1 (MVP) | ✅ **MET** | 3 | Fully implemented and tested; independent test passes per `groupTable.test.tsx`. |
| US2 — Expand a group to inspect individual sessions | P1 | ⚠️ **MET at frontend layer / upstream dependency OUT-OF-SCOPE** | 4 | Implemented and tested against the **pinned** `SessionItem` schema with stubbed `fetch`. The live BFF route (`GET /api/sessions?...&group=false`) does not yet exist on the merged `024-bff-sessions` (#28) — this is the R2 gap, deliberately deferred per plan.md/research.md, tracked by coordination task T017. **Not a defect of this feature's own work.** |
| US3 — Revoke sessions individually or for an entire client | P1 (AC-09) | ✅ **MET** | 5 | Explicit confirm (single) + typed-confirmation gate (per-client) both implemented and tested; AC-09 satisfied. |
| US4 — Switch between active-only and recent-24h views | P2 | ⚠️ **MET, with runtime caveat (F1)** | 7 | Behaviorally correct and tested; F1 (SWR key churn from a live `dayjs()` window) affects only the recent-24h view's `refreshInterval`/Manual guarantee at runtime — masked by clock-frozen tests. Fix proposed in §9. |
| US5 — Control refresh cadence with a remembered preference | P2 | ⚠️ **MET, with runtime caveat (F1, 24h view only)** | 8 | Default 15s, persistence, and Manual mode all correct and tested in the active/default view. Same F1 defect affects revalidation/Manual specifically when the 24h view is active. |
| US6 — Inspect a session in a drawer and drill into its audit trail | P2 | ⚠️ **MET at frontend layer / upstream dependency OUT-OF-SCOPE** | 9 | Drawer, revoke-from-drawer, and audit navigation are all implemented and tested. Full session detail (incl. real `apiKeyPrefix`) depends on the same R2 gap as US2 — deferred to #28, not a defect here. |
| US7 — Filter sessions and share the view via the URL | P2 | ✅ **MET** | 10 | Client filter, 24h-only status multi-select, and full URL round-trip all implemented and tested; a real bug (single-value `status` param not parsing) was found and fixed during this phase. |
| US8 — Immediate feedback and always-fresh data after actions | P1 | ✅ **MET** | 6 | Success **and** failure notification paths both implemented and tested; multi-key revalidation (grouped + client-session keys) verified on both outcomes. |

### Functional Requirements (FR-001…FR-021) and AC-09

All 21 FRs + AC-09 are **MET** at the frontend/presentation layer — see the full FR/AC table in §4 above for phase/test/evidence detail. Summary:

- **0 GAP**, **0 PARTIAL** against the FR set as written in `spec.md`.
- **2 FRs carry an explicit OUT-OF-SCOPE annotation** (¹ in §4): FR-004/FR-005/FR-007/FR-015 (individual-session data + `apiKeyPrefix`) are implemented against the pinned schema but not yet live-verifiable against the merged BFF (R2/#28).
- **2 FRs carry a runtime caveat** (² in §4): FR-009 (Manual refresh) and FR-019 (revalidation targeting) are correct in the active/default view but affected by F1 in the recent-24h view only.

### Success Criteria (SC-001…SC-009)

| SC | Description (abbreviated) | Status | Evidence |
|---|---|---|---|
| SC-001 | Identify the client with the most active sessions without expanding | ✅ MET | `groupTable.test.tsx` — group rows show `sessionCount` per client |
| SC-002 | Locate a specific client's sessions in <15s via grouped view + client filter | ✅ MET | `groupTable.test.tsx` + `filtersUrl.test.tsx` (client `Select` narrows view) |
| SC-003 | Revoke one session and revoke-all-for-client, both gated by confirmation | ✅ MET | `revoke.test.tsx` — explicit confirm (single) + typed-word gate (all) |
| SC-004 | 100% of revokes show success/failure notification + revalidate | ✅ MET | `revoke.test.tsx` happy-path (Phase 5) + failure-path (Phase 6) |
| SC-005 | Default 15s cadence; changed interval (incl. Manual) persists across reload | ⚠️ MET (active/default view); F1 caveat in 24h view | `refreshPreference.test.ts` |
| SC-006 | Recent-24h view surfaces expired/revoked with visible status; active-only doesn't | ✅ MET | `viewToggle.test.tsx` |
| SC-007 | Reach a session's audit events from the drawer in one action | ⚠️ MET at frontend layer (R2-adjacent — drawer detail depends on pinned schema) | `drawer.test.tsx` — navigates to `/audit?target_id=…&target_type=session` |
| SC-008 | Filtered/deep-linked view reproducible via URL in 100% of attempts | ✅ MET | `filtersUrl.test.tsx` — round-trip assertions |
| SC-009 | 0 raw API-key/secret values ever displayed | ✅ MET | `expansion.test.tsx`, `drawer.test.tsx` — blank `apiKeyPrefix` for non-key sessions, no raw value in any rendered output |

**Overall**: 6/9 SC fully MET, 3/9 MET with a documented caveat (2 due to the upstream R2 dependency, which is not this feature's defect; 1 due to F1, which has a proposed in-branch fix in §9).

---

## 9. Suggested Fixes for Identified Gaps

There are **0 GAP and 0 PARTIAL items** against the FR/AC set beyond R2 (which already has its resolution path documented in §5 — a follow-up to `024-bff-sessions`/#28, not fixable from this worktree). However, the review (§2/§5) surfaced two fixable, in-branch code-quality/runtime findings (F1, F2) that underpin the WARN verdict. A sonnet sub-agent was launched to produce concrete, minimal, analysis-only fix proposals for both, grounded in the actual current source. Full proposals below (no files were modified — proposals only):

### F1 (MEDIUM) — recent-24h SWR key churns because it embeds a live `dayjs()` window

**Root cause**: `web/dashboard/src/features/sessions/api/keys.ts` (`buildSessionsQueryParams`, ~lines 32-36) calls `dayjs()` fresh on every invocation to build `start`/`end` for the recent-24h view. This function is invoked un-memoized at three independent call sites — `useSessionGroups.ts`, `useClientSessions.ts`, and `useRevoke.ts`'s `revalidate()` — so each one computes a slightly different `now`, and SWR treats every changed key string as a brand-new cache entry. Effect: **FR-009** (Manual disables auto-refresh) is undermined because any re-render recomputes the key and triggers a fetch independent of the polling timer; **FR-019** (revalidation targeting) is undermined because `useRevoke.revalidate()`'s freshly-computed key rarely matches the currently-mounted hook's key. Scoped to the recent-24h view only (the active/default view never enters this code path). Tests miss it because they freeze the clock via `vi.setSystemTime`.

**Proposed fix**: Add a `bucketedNowMs(bucketMs = 60_000)` helper (e.g. in `lib/time.ts`, floors `Date.now()` to the nearest bucket) and use it in `keys.ts` in place of the raw `dayjs()` call: `const now = dayjs(bucketedNowMs());`. This makes the key a pure function of `(filters, currentBucket)` — all three call sites agree on the same value within a bucket, restoring both FR-009 (no render-driven fetch storms) and FR-019 (revalidation targets the key the visible hook is actually subscribed to). Single-file, single-function change; no signature changes to `groupedSessionsKey`/`clientSessionsKey`, so no other file needs updating.

**Test additions**: A new test asserting the recent-24h SWR key/request `start`/`end` stay stable across a re-render within the same bucket, and do change once the clock advances past a bucket boundary. No existing test needs to change (the existing `FAKE_NOW_ISO` in `viewToggle.test.tsx` happens to sit on a whole-minute boundary, so it remains compatible with a ≤60s bucket).

**Risk/blast radius**: Very low — pure function change in one file plus one new helper export; no API/schema changes; existing tests unaffected.

**Effort**: S. **Recommended**: land as a small follow-up on this same branch before merge (branch is unpushed; near-zero cost to fold in now vs. as a separate PR later).

### F2 (LOW-MEDIUM) — `lib/api/mutation.ts` imports a feature schema, inverting the transport/feature layer boundary

**Root cause**: `web/dashboard/src/lib/api/mutation.ts` imports `ErrorEnvelopeSchema` from `../../features/sessions/api/schemas` — the shared transport seam (`lib/api/`), explicitly intended for reuse by sibling Wave-3 tabs (Users #34, Audit #36), depends on a feature module. `ErrorEnvelopeSchema` has exactly one consumer today (`mutation.ts`) and is a platform-level shape (matches `data-model.md` §6), not sessions-specific — it's simply mis-homed.

**Proposed fix**: Move `ErrorEnvelopeSchema` (and its private `ErrorDetailSchema` helper) from `features/sessions/api/schemas.ts` into `lib/api/errors.ts` (which already defines the sibling error classes `ValidationError`/`HttpError`/`ApiError`). Update `mutation.ts`'s import to pull `ErrorEnvelopeSchema` from `./errors` alongside the existing error-class import. Leave a re-export in `schemas.ts` for feature-internal backward compatibility. Pure relocation, zero logic change.

**Test additions**: None required — no test imports `ErrorEnvelopeSchema` directly; `revoke.test.tsx`'s failure-path assertions exercise behavior, not the import path, and remain green unchanged. Optional (ties into advisory F4): add a small `mutation.test.ts`/`errors.test.ts` with direct unit tests for `apiMutate`'s parse/fallback branches (currently 68% stmt coverage) while the import path is already being touched.

**Risk/blast radius**: Effectively zero — single consumer, pure move + re-export, caught immediately by `typecheck:tests` if any reference is missed.

**Effort**: S. **Recommended**: land on this same branch, ideally before sibling Wave-3 tabs start reusing `apiMutate` and inherit the same inversion by copying the pattern.

---

## 10. Action Items for User Review

Consolidated, prioritized checklist:

**HIGH**
1. ☐ **Coordinate with the #28/`024-bff-sessions` owner** on the flat-mode individual-session endpoint (`GET /api/sessions?client_id={id}&group=false&status=…&start=…&end=…` → `{ sessions: SessionItem[], nextCursor }`, including a per-session `apiKeyPrefix`). This is required before US2 ("expand group") and US6 ("session drawer") show live production data instead of schema-conformant stubbed data. Frontend already isolates the assumed route in a single file (`useClientSessions.ts`) — no rework expected if the BFF matches the pinned `SessionItem` schema (data-model.md §2). Tracked by coordination task T017 / Risk R2 / Research R2. *(Effort: M, owned by #28, not this branch.)*

**MEDIUM**
2. ☐ **Fix F1** — stabilize the recent-24h SWR key by bucketing `dayjs()`'s `now` (e.g. floor to 60s) inside `keys.ts`'s `buildSessionsQueryParams`, so the "Manual disables auto-refresh" guarantee (FR-009) and revoke revalidation targeting (FR-019) hold at runtime in the recent-24h view, not just under frozen-clock tests. See §9 for the full proposal. *(Effort: S.)*

**LOW-MEDIUM**
3. ☐ **Fix F2** — relocate `ErrorEnvelopeSchema` from `features/sessions/api/schemas.ts` into `lib/api/errors.ts` to restore the transport/feature layer boundary (Principle III/IV) before sibling Wave-3 tabs (Users #34, Audit #36) copy the `apiMutate` pattern and inherit the same inversion. See §9 for the full proposal. *(Effort: S.)*

**LOW (optional, no action required to ship)**
4. ☐ F3 — `SessionDrawer` shows a stale status snapshot after an in-drawer revoke until re-opened (list itself still revalidates correctly). Consider closing the drawer on revoke or deriving its content from live data by id.
5. ☐ F4 — `lib/api/mutation.ts` error/fallback branches are at 68% statement coverage; add direct unit tests for `apiMutate` (can be combined with the F2 fix since the file is already being touched).
6. ☑ **F5 — RESOLVED/VERIFIED** — was a single ~648 kB JS bundle (Vite's >500 kB warning), a pre-existing scaffold trait (`020-frontend-scaffold`). Fixed app-wide by `manualChunks` vendor-splitting in `web/dashboard/vite.config.ts` (`026-users-tab`). Verified 2026-07-01 on wave-3 integration branch: `npm run build` emits `vendor-icons` 3.73 kB, `vendor-react` 90.69 kB, `index` 327.70 kB, `vendor-mantine` 375.80 kB — no chunk-size warning.

No action items are BLOCKER-severity. The branch is complete (51/51 tasks, 11/11 phases committed), all gates are green, zero new dependencies, and nothing has been pushed to any remote.

---

## 11. Post-Review Fix Pass

**Date**: 2026-07-01. **Scope**: resolve the action items in §9/§10 above, within this worktree only (no backend/Go changes, no other worktree touched).

### Classification of every action item in §10

| Item | Bucket | Disposition |
|---|---|---|
| 1. Coordinate with the #28/`024-bff-sessions` owner (HIGH) | **SKIP — process only** | Purely coordination ("comment on #28 / a tracking issue"); no code content of its own. Not actioned. |
| 2. Fix F1 — recent-24h SWR key churn (MEDIUM) | **FIX NOW** | Implemented exactly as proposed in §9. |
| 3. Fix F2 — `mutation.ts` → feature-schema layer inversion (LOW-MEDIUM) | **FIX NOW** | Implemented exactly as proposed in §9. |
| 4. F3 — drawer stale snapshot after in-drawer revoke (LOW, optional) | **FIX NOW** | Real, low-risk, in-worktree frontend fix; implemented (see below). |
| 5. F4 — `mutation.ts` error/fallback branch coverage (LOW, optional) | **FIX NOW** | Real, low-risk, in-worktree test-only fix; implemented (see below). |
| 6. F5 — 647.89 kB bundle size (LOW, optional) | **RESOLVED/VERIFIED** | Addressed by `026-users-tab`'s `manualChunks` in `web/dashboard/vite.config.ts` (vendor-react, vendor-mantine, vendor-icons + app index). Re-verified 2026-07-01 on `029-wave3-integration`: `npm run build` — no >500 kB warning; largest chunks `vendor-mantine` 375.80 kB, `index` 327.70 kB. |

The underlying **R2** gap (§5, OUT-OF-SCOPE) that item 1 coordinates around is recorded separately below since it is the substantive cross-cutting dependency, distinct from the "coordinate" action itself.

### What was fixed (Step 1)

1. **F1 — recent-24h SWR key stability.** Added `bucketedNowMs(bucketMs = 60_000)` to `web/dashboard/src/features/sessions/lib/time.ts` (floors `Date.now()` to the nearest minute) and switched `keys.ts`'s `buildSessionsQueryParams` from a raw `dayjs()` call to `dayjs(bucketedNowMs())`. The recent-24h SWR key is now a pure function of `(filters, currentBucket)`, so `useSessionGroups`, `useClientSessions`, and `useRevoke.revalidate()` agree on the same key within a bucket — restoring FR-009 ("Manual" disables auto-refresh) and FR-019 (revoke revalidation targeting) at runtime in the 24h view, not just under frozen-clock tests. Added `web/dashboard/tests/features/sessions/keys.test.ts` — direct unit tests asserting the grouped/client-session keys stay identical across renders within a bucket, change once the clock crosses a bucket boundary, and that the active-only view (no time window) is unaffected. All existing tests (which happen to freeze the clock on whole-minute boundaries) remained green with **no changes**, confirming the fix doesn't reintroduce the flakiness the frozen-clock tests were masking.
2. **F2 — transport/feature layer-boundary inversion.** Moved `ErrorEnvelopeSchema` (and its private `ErrorDetailSchema` helper) from `features/sessions/api/schemas.ts` into `lib/api/errors.ts`, alongside the sibling `ValidationError`/`HttpError`/`ApiError` classes. Updated `lib/api/mutation.ts` to import `ErrorEnvelopeSchema` from `./errors` instead of the feature module. Left a re-export (`export { ErrorEnvelopeSchema, type ErrorEnvelope } from '../../../lib/api/errors'`) in `schemas.ts` for feature-internal backward compatibility, exactly as proposed. Pure relocation, zero logic change; no test changed behavior.
3. **F3 — `SessionDrawer` stale snapshot after in-drawer revoke.** Added an optional `onRevoked` callback to `RevokeSessionModal`, invoked after a successful revoke (in addition to closing the confirm modal). `SessionDrawer` wires `onRevoked={onClose}`, so a successful in-drawer revoke now closes the drawer instead of leaving a stale `SessionItem` snapshot visible until manually re-opened. A failed revoke leaves the drawer open (so the operator can see the failure notification and retry), matching existing failure-path UX elsewhere in the feature. Added a regression test in `drawer.test.tsx` asserting the drawer closes after a successful in-drawer revoke.
4. **F4 — `mutation.ts` coverage.** Added `web/dashboard/tests/lib/mutation.test.ts` with direct unit tests for `apiMutate`: success without a schema, success with a schema, `ApiError` on a valid error envelope, `HttpError` fallback on a non-envelope error body, `HttpError` fallback when the error body isn't valid JSON, and `ValidationError` + notification on a 2xx response that fails schema validation. `mutation.ts` statement and branch coverage both went from 68%/n·a to **100%/100%**.
5. **Doc-accuracy fix (surfaced during the Step 2 review, not in the original §10 list).** F2's relocation made one sentence in `data-model.md` ("Schemas live in `.../schemas.ts`") slightly imprecise for `ErrorEnvelope` specifically. Updated `data-model.md` §0 and `contracts/mutation-boundary.md` to state that `ErrorEnvelopeSchema` is defined in `lib/api/errors.ts` (a platform shape) and re-exported from `schemas.ts` for feature-internal convenience — no code change, docs now match the moved code exactly.

**Verification after every meaningful change**: `npm run lint` (0), `npm run typecheck:tests` (0), `npm run test` (60/60, up from 49 — 11 new tests: 4 in `keys.test.ts`, 6 in `mutation.test.ts`, 1 in `drawer.test.tsx`), `npm run test:coverage` (93.58% stmts / 81.97% branch / 92.52% funcs / 94.5% lines — up from 90.86%/78.94%/89.62%/91.71%), `npm run build` (0; at the time of this pass F5 bundle-size warning was still present — **since resolved**, see F5 below).

### Step 2 — `speckit-review-run` outcome

Ran the review's six lenses (`code`, `comments`, `tests`, `errors`, `types`, `simplify` — all enabled per `review-config.yml`) against the diff introduced by this fix pass (the pre-existing 11-phase implementation was already fully reviewed in §1–§10 above and was not re-litigated). Note: `.specify/extensions/review/scripts/bash/detect-changed-files.sh --json` was run as instructed; because two of this pass's new test files were untracked, they were `git add`-ed first so the script's staged-diff detection picked them up (the script's `git diff --diff-filter=ACMR` only sees tracked/staged paths — an existing script limitation, not a review-run finding).

- **Round 1**: 0 Critical, 0 Important. One **Suggestion**-level finding (comments lens): `data-model.md`'s "Schemas live in `.../schemas.ts`" sentence became slightly imprecise after F2 relocated `ErrorEnvelopeSchema` to `lib/api/errors.ts`. Applied (see doc-accuracy fix above) since it was easy and safe.
- **Round 2**: re-reviewed the full diff including the doc fix. **0 Critical, 0 Important, 0 new Suggestions.** Converged clean.

**Converged in 2 rounds** (well within the 4-round budget). No Critical/Important issues were ever found in either round; the only finding across both rounds was the one Suggestion-level doc nit above, which was fixed rather than deferred.

### DEFER — cross-cutting (verbatim, for the later cross-worktree pass)

```
- R2 / FR-005·FR-007·FR-004·FR-015: individual per-client sessions + per-session `apiKeyPrefix`
  Classification:   OUT-OF-SCOPE — explicitly deferred to Sessions BFF #28 / specs/024-bff-sessions
  Why (not a gap):  The merged BFF exposes only the grouped aggregate read + single-session
                    revoke. Planning deliberately pinned the `SessionItem` schema (data-model §2)
                    and built/tested US2 & US6 against stubbed `fetch` shaped to it (Research R2
                    mitigation). Tracked as coordination task T017 (not a code task).
  Real-world impact: US2 "expand → sessions" and US6 "session drawer detail" (incl. the
                    non-secret API-key prefix) will not show live data until #28 adds the
                    flat read `GET /api/sessions?client_id={id}&group=false` → { sessions[], nextCursor }
                    including `apiKeyPrefix` (blank/absent for non-key sessions).
  How to close:     Resolve T017 with the #28 owner (comment on #28 or a tracking issue);
                    the tab already isolates the URL/flag in `useClientSessions`/`keys.ts`
                    so confirming/adjusting the route touches one place. No frontend rework
                    expected if the BFF matches the pinned schema.
  Effort estimate:  M (backend #28 work, not this branch)
  Severity:         HIGH for end-to-end US2/US6 value; not a blocker for this presentation-only branch
```

- **F5 — bundle size** ~~(~648 kB single JS chunk, Vite's >500 kB warning)~~ **RESOLVED/VERIFIED** (2026-07-01, `029-wave3-integration`): `026-users-tab` added `manualChunks` vendor-splitting in `web/dashboard/vite.config.ts` (`vendor-react`, `vendor-mantine`, `vendor-icons`, plus the app `index` chunk). `npm run build` now completes with no >500 kB chunk-size warning. Observed sizes: `vendor-icons` 3.73 kB, `vendor-react` 90.69 kB, `index` 327.70 kB, `vendor-mantine` 375.80 kB (gzip: 1.31 / 30.73 / 98.90 / 110.64 kB). Was a pre-existing `020-frontend-scaffold` trait; not introduced by the sessions feature.

### SKIP — process only

- "**Coordinate with the #28/`024-bff-sessions` owner**" (§10 item 1): no code content of its own — purely a request to comment on/coordinate with another issue's owner. Not actioned from this worktree; the substantive R2 dependency it refers to is recorded above for the cross-worktree pass.

## 13. Wave-3 Post-Validation Fix Pass (adapted `complete-review-validation`, second session)

**Date**: 2026-07-01 | **Worktree**: `agentkeeper--029-wave3-integration` | **Scope**: adapted
`complete-review-validation` across all three merged features + cross-cutting fixes, run
against the fully-uncommitted working tree. §12 above (R2 flat-session read) had already
landed; this pass audits *that* landed code plus everything else on the branch for
regressions and closes every remaining code-related open item. No commits, no push, no
issue edits — all changes below are in the uncommitted working tree per the operator's
instruction.

### 13.1 Correlation-ID propagation was broken for session-manager's audit events

**Finding**: the AC-01/C1 authoritative onboarding e2e test (`tests/system/us_bff_users_onboarding_e2e_test.go`,
landed by the prior session against issue #38) asserted that session-manager's
`apikey.created` audit event carries the same `correlation_id` as the dashboard-api
operator-intent event that triggered it. That assertion was **vacuous**: it was gated
behind `if downstream.CorrelationID != ""`, and session-manager's audit emitter never
stamped `CorrelationID` at all, so the guard was always false and the equality check
never ran. Separately, the live `TestUS2_BFFSessionRevoke` system test (owned by this
sessions-tab feature — its BFF sends `X-Request-Id`, not `X-Correlation-Id`, on the
`POST /api/sessions/revoke`/`revoke-all` downstream calls) started failing once a naive
first-pass fix made `X-Correlation-Id` the *only* recognized header.

**Fix** (shared infra, exercised by both session-manager and dashboard-api's Sessions-tab
revoke path):
- `pkg/operator/identity.go`: added `WithCorrelationID`/`CorrelationIDFromContext` to carry
  a request-scoped correlation ID through context (same package already used for operator
  identity).
- `pkg/httpmw/correlation.go` (new): `CorrelationID` middleware — reads `X-Correlation-Id`
  first, **falls back to `X-Request-Id`** if absent (preserving compatibility with the
  header this feature's revoke flow already forwards), else mints a fresh UUID; stores the
  result in context and echoes it on the response. Wired into
  `internal/session/transport/http/routes.go` (and `internal/admin/transport/http/routes.go`
  + `internal/dashboard/transport/http/router.go` — see specs/026 §13.2 for the
  dashboard-api-side half of this fix, including a second, deeper bug where
  `ResolveCorrelationID` minted two different UUIDs per request when no OTel span was live).
- `internal/session/service/audit_emitter.go`: `Emit` now stamps
  `CorrelationID: operator.CorrelationIDFromContext(ctx)` on every outbound `audit.Event` —
  including the session-revoke (`session.revoked`) and API-key-creation (`apikey.created`)
  events this feature's revoke flow and the AC-01 onboarding chain depend on. No changes
  needed to individual `AuditEvent{}` call sites in `session_service.go`.

**Tests**: `pkg/httpmw/correlation_test.go` (generate / propagate `X-Correlation-Id` / fall
back to `X-Request-Id` / prefer `X-Correlation-Id` when both present / reject oversized);
`TestAuditEmitter_StampsCorrelationIDFromContext` / `..._CorrelationIDEmptyWhenNotPropagated`
in `internal/session/service/audit_emitter_test.go`. All pass, and both previously-failing
live Testcontainers tests (`TestUS2_BFFSessionRevoke`, `TestUS_BFFUsersOnboardingE2E`) now
pass — verified by the end-to-end `make test-system` run (§13.4).

**Severity**: **HIGH** — not test-only. Without this fix, session-manager's audit trail for
every revoke/key-creation action carries no correlation ID at all, which would have
undermined real incident-investigation correlation for this feature's own revoke flow in
production, independent of the AC-01 test's specific claim.

### 13.2 Cross-cutting: Makefile `dashboard-*` alias rename (no functional effect on this feature)

`dashboard-build` (a pure duplicate of `build-dashboard-api`) was removed, and
`dashboard-lint`/`dashboard-test` were renamed to `lint-dashboard-api`/`test-dashboard-api`
to disambiguate from `ui-lint`/`ui-test` (which target `web/dashboard`, not
`internal/dashboard/...`). No `027-sessions-tab` file references these targets; noted here
only for completeness since the rename is repo-wide. Full detail: specs/026 §13.3.

### 13.3 Sessions coverage backfill (`internal/dashboard/sessions/*_test.go`) — reviewed, no issues found

The five new backend test files landed alongside the AC-01/C1 work
(`clients_test.go`, `errors_test.go`, `handler_test.go`, `routes_test.go`,
`service_map_lister_test.go` under `internal/dashboard/sessions/`, part of `024-bff-sessions`'s
package, not this feature's own frontend code) were read in full as part of this pass's
"catch any NEW issue" mandate, since they back-fill coverage for the same `sessions` BFF
package this Sessions tab's flat-read (§12) depends on. No correctness, quality, or
duplication issues found — they exercise real error paths (malformed downstream JSON,
missing/invalid query params, route wiring, the map-based session lister) with table-driven
cases consistent with the package's existing test conventions. No fix needed.

### 13.4 Validation gate (this pass, fresh run — all green)

```
make lint                                    → golangci-lint run ./...        0 issues
make build                                   → all 6 service binaries built    exit 0
make test-unit                               → 42 packages ok, 0 FAIL          exit 0
make test-system                             → PASS — see specs/026-users-tab §13.6 (run once, shared across all three specs): exit 0, 1418 "--- PASS" / 0 "--- FAIL", incl. TestUS2_BFFSessionRevoke
cd web/dashboard && npm run lint              → eslint .                       exit 0
cd web/dashboard && npm run typecheck:tests   → tsc -p tsconfig.test.json       exit 0
cd web/dashboard && npm test                  → 35 files, 177 tests, 0 failed   exit 0
cd web/dashboard && npm run build             → tsc -b && vite build           exit 0
```

### 13.5 Deliberately left open (pure process, not code)

1. **"Coordinate with the #28/`024-bff-sessions` owner"** (§10 item 1, §11 SKIP): already
   resolved in code by §12 (R2 landed), so this coordination step is now moot — nothing left
   to coordinate. Not actioned (process-only either way).
2. No other code, test, or doc follow-up remains open from this pass.

**No commits, no `git push`, no GitHub issue edits were made during this pass** — every fix
above is in the uncommitted working tree, consistent with every prior pass on this
integration branch.

## 12. Wave-3 Integration Cross-Cutting Fix Pass

**Date**: 2026-07-01 | **Worktree**: `agentkeeper--029-wave3-integration` (branch `029-wave3-integration`, an integration branch combining #34/#35/#36) | **Scope**: resolve the R2 deferral recorded above.

**R2 — individual per-client session list + `apiKeyPrefix`: RESOLVED at the BFF layer.** Commit `f256725`.

- `internal/dashboard/sessions/handler.go`: `GET /api/sessions` now branches — when `client_id` and `group=false` are both present it calls the new `Service.FlatRead` and returns the flat `ClientSessionsPage` shape instead of the grouped aggregate; the existing grouped path is unaffected (verified by test).
- `internal/dashboard/sessions/service.go`: added `Service.FlatRead`, which resolves/validates the window, status, and client-id filters (mirroring `resolveGroupedRead`) and delegates straight to the existing `sessionListerClient.List` (no aggregation, downstream cursor passed straight through). Emits no audit event, matching the grouped read.
- `internal/dashboard/sessions/types.go`: added `ClientSessionItem`/`ClientSessionsPage` (the flat wire shape from `contracts/sessions-consumption.md` §2) and a nullable `ApiKeyPrefix` field on `DownstreamSession`.
- **`apiKeyPrefix` sourcing (verified, not fabricated)**: traced session-manager's actual `GET /v1/sessions` handler (`internal/session/transport/http/session_list_handler.go`) and its `domain.Session` model — sessions are keyed by a random session token and have **no** stored linkage to an `api_keys` row (unlike `CreateAPIKey`'s `KeyPrefix`, which comes straight from the `api_keys` table). Since there is genuinely no join available today, `ApiKeyPrefix` always decodes to `nil` and is surfaced as JSON `null`, honoring the contract's "blank when absent" rule instead of guessing a value. The field is otherwise real (not stubbed) and will populate automatically once session-manager starts returning it.
- Frontend: `web/dashboard/src/features/sessions/api/keys.ts`'s `clientSessionsKey` **already built the exact real route** (`/api/sessions?...&client_id=...&group=false`) and `schemas.ts`'s `ClientSessionsPageSchema` already matched the delivered response shape (including `apiKeyPrefix` as nullish) — this was speculatively pinned correctly per Risk R2 and required no functional change. Only refreshed the now-stale "assumed/future BFF route" docstring in `useClientSessions.ts` to note the route is delivered.
- Backend tests added in `service_test.go` (`TestFlatRead_*`, plus a grouped-mode-unaffected regression test). Verified green: `go build ./... && go test ./internal/dashboard/...` and the `web/dashboard` gate (`lint`, `build`, `test` 175/175, `typecheck:tests` — same pre-existing unrelated `audit/export.test.ts` failure as noted for FR-001, confirmed present before this change too).

Items F1–F4 and the `sort`/AC-01/C1 deferrals from earlier sections remain out of scope for this pass, per the operator's explicit instruction not to touch AC-01/C1/R8. **F5** (bundle size) was deferred from that pass and is now **RESOLVED/VERIFIED** — see F5 entries above (`manualChunks` in `vite.config.ts`, `026-users-tab`).
