# Complete Review & Validation Report

**Feature**: Stamp session-revoke audit event (Event B) with the operator's correlation id
**Spec**: `specs/031-revoke-correlation-id/`
**Report path**: `specs/031-revoke-correlation-id/COMPLETE_REVIEW.md` (this file)
**Log directory**: `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542`
**Intermediates**:
- Verify:  `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542/complete-review-verify.md`
- Review:  `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542/complete-review-review.md`
- Logs:    `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542/complete-review-logs.md`
**Issue**: github.com/bivas/agentkeeper/issues/42 — *session-manager: stamp session.revoke (Event B) with BFF correlation id (X-Request-Id)* (OPEN, label: enhancement)
**Date**: 2026-07-02
**Branch**: `031-revoke-correlation-id`
**Verdict**: **PASS**

> **Execution model note.** The skill specifies fanning out three parallel
> sub-agents. This review ran as a sub-agent itself and cannot spawn nested
> sub-agents in this environment, so the three pillars (verify / review / log
> analysis) were executed **inline**, read-only, and each written to its own
> file in `LOG_DIR` (per the skill's fallback guidance). No files were staged,
> no commits made, nothing pushed, and the GitHub issue was not modified.

---

## 1. Speckit Verify (sub-agent A)

**VERDICT: PASS** — full output: `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542/complete-review-verify.md`

- All 19 tasks (T001–T019) are `[X]`; task→phase→commit trace is consistent and clean.
- Every FR (FR-001…FR-008) and SC (SC-001…SC-004) maps to committed test evidence; FR-007 correctly scoped as optional/SHOULD (revoke-by-client).
- Artifact set complete; `data-model.md` omission is justified (no new entity/field).
- Constitution gates (Principles I–V + Technical Standards) PASS; Phase 6 full delivery gate (`fmt`, `lint`, `test`, `test-system`, `vulncheck`) exited 0.
- Feature is intentionally **test-only hardening** over a mechanism that pre-dates the merge-base (commit `81ad75b`); no production or schema change — matching plan.md/research.md.

## 2. Speckit Review (sub-agent B)

**VERDICT: PASS** — full output: `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542/complete-review-review.md`

- Diff (vs merge-base `07f146b`: 15 files, +1288/-7) is entirely tests + spec docs + 2 speckit metadata files; **no production code changed**, so review risk is minimal.
- New tests are well-structured, FR/SC-annotated, and reuse existing helpers; the `deleteHTTPWithHeaders` helper is minimal and correct.
- The tightened unconditional Event A/B join assertion + full non-correlation field guard are exactly the intended regression protections (FR-003/FR-005/SC-001/SC-003).
- Best-effort audit error handling (FR-006) and inbound-value sanitization (≤128B, printable, whitespace⇒absent) are correct and verified.
- **One LOW advisory (RESOLVED post-PASS)**: audit-reading system tests used a fixed `time.Sleep(200ms)` before scanning the JSONL sink — consistent with the file's existing convention and green in all runs, but a latent CI-flakiness risk. Fixed in a follow-up pass (see §5 "Resolution" and §6 action item 1): `tests/system/session_helpers_test.go` gained `waitForSessionAuditEvent`/`waitForSessionAuditEventCount` bounded-poll helpers (`require.Eventually`, 2s/20ms), and every fixed sleep in `tests/system/us1_session_revoke_by_id_test.go` and `tests/system/us4_session_revoke_test.go` was replaced with them; the one negative-outcome sleep (`TestUS1_RevokeByID_UnknownID`, asserting a session.revoke event is *never* emitted) was removed outright since `SessionServiceImpl.Revoke` returns before calling `audit.Emit` on the not-found path, making the wait provably unnecessary rather than just shorter. All affected tests re-run 3x each with no flakes.

## 3. Log Analysis (sub-agent C)

**VERDICT: PASS** — full output: `/tmp/speckit-pipeline-031-revoke-correlation-id-20260702-152542/complete-review-logs.md`

```
─── 1. EXECUTION ERRORS ──────────────────────────
  [PASS] No unresolved errors — all 6 phases PHASE_STATUS: SUCCESS
  [INFO] 1 incidental gofmt whitespace drift in client_repo_test.go was
         reverted during Phase 1 (resolved; left no code edits)

─── 2. RISKY FILES ───────────────────────────────
  [PASS] No risky files — working tree clean, nothing staged; 15 changed files
         all in tests/, specs/, and 2 expected speckit metadata files. No
         secrets/binaries/artifacts; no file > 1MB.

─── 3. TEST RESULTS SUMMARY ─────────────────────
  [PASS] All tests passed across all suites (no failures in any phase)
    test-unit:   ALL PASS | 0 failed | numeric totals not emitted to logs
    test-system: ALL PASS | 0 failed | numeric totals not emitted to logs
    test (all):  ALL PASS | 0 failed  (Phase 1 baseline + Phase 6 full gate)

─── 4. REMOTE PUSH CHECK ────────────────────────
  [PASS] No commits pushed — no upstream configured, no remote branch, zero
         push entries in reflog; logs explicitly state "Push was not run".

─── 5. GENERAL CONCERNS ─────────────────────────
  [WARN] 1 LOW: fixed time.Sleep(200ms) async-audit synchronization in system
         tests (latent flakiness risk; advisory only).
  [INFO] No TODO/FIXME/HACK added; no hardcoded secrets/IPs; commit-message
         convention followed; no unexpected out-of-scope changes; no prod code
         changed.

  VERDICT: PASS
```

## 4. Issue Cross-Reference

**Source**: GitHub `bivas/agentkeeper#42` — *session-manager: stamp session.revoke (Event B) with BFF correlation id (X-Request-Id)*

Issue **Acceptance Criteria** (AC-*) and **Required Work** (RW-*), mapped to implementation + test evidence. Spec FRs shown for traceability.

| FR / AC | Status | Phase | Test Coverage | Evidence |
|---------|:------:|-------|---------------|----------|
| **AC-1 / RW-1** — session-manager extracts inbound `X-Request-Id` and threads it into the `session.revoke` `correlation_id` (spec FR-001/FR-002) | MET | 3 (US1) | `tests/system/us1_session_revoke_by_id_test.go::TestUS1_RevokeByID_StampsPropagatedCorrelationID` | `pkg/httpmw/correlation.go` (X-Correlation-Id→X-Request-Id→UUID); `internal/session/service/audit_emitter.go:65` stamps from ctx; commit `6ae43d1` |
| **AC-2** — a system test drives a BFF revoke and asserts Event A `correlation_id` == Event B `correlation_id` (SC-002 of #28; spec FR-003/FR-008/SC-001/SC-003) | MET | 3 (US1) | `tests/system/us2_bff_session_revoke_test.go::TestUS2_BFFSessionRevoke` | Tolerant `if eventB.CorrelationID != ""` guard replaced by unconditional `assert.Equal(requestID, eventB.CorrelationID)` + `assert.Equal(eventA.CorrelationID, eventB.CorrelationID)`; commit `6ae43d1` |
| **AC-3 / RW-3** — no regression when header absent; empty/blank treated as absent (spec FR-004/SC-002) | MET | 4 (US2) | `TestUS1_RevokeByID_NoCorrelationID`, `TestUS4_RevokeByClient_BlankCorrelationIDTreatedAsAbsent`, `TestUS1_RevokeByID_OversizedRequestIDFallsBack` | `SanitizeOperatorValue` fallback → minted UUID; commit `c77dc5d` |
| **AC-4** — unit tests for header extraction + correlation stamping | MET | 3–4 | `pkg/httpmw/correlation_test.go::TestCorrelationID_BlankValueFallsBack` (+ existing `TestCorrelationID_*`); stamping via pre-existing `internal/session/service/audit_emitter_test.go::TestAuditEmitter_StampsCorrelationIDFromContext` | header-extraction unit added this feature (commit `c77dc5d`); positive stamp-from-ctx unit is pre-existing (fully satisfies AC) |
| **RW-2** — resulting `session.revoke` Event B stamped with the value (spec FR-002) | MET | 3 (US1) | `TestUS1_RevokeByID_StampsPropagatedCorrelationID`; full-field guard in `TestUS2_BFFSessionRevoke` (FR-005) | emitter stamps; only `CorrelationID` sourcing changes; commit `6ae43d1` |
| **RW-1 (extension)** — "ideally other mutating routes" (spec FR-007, SHOULD/P3) | MET | 5 (US3) | `tests/system/us4_session_revoke_test.go::TestUS4_RevokeByClient_StampsPropagatedCorrelationID` | shared ctx path covers revoke-by-client (and Create/Refresh/sweep) with no prod change; commit `ce95fa6` |
| **Best-effort / no revoke-outcome change** (spec FR-006/SC-004) | MET | 3 (US1) | `internal/session/service/session_service_test.go::TestSessionService_Revoke_AuditWriteFailure_StillSucceeds` | `Emit` never propagates write errors; revoke returns `(session, nil)`; commit `6ae43d1` |
| **No audit-schema change** (spec FR-005) | MET | 3 (US1) | full-field guard in `TestUS2_BFFSessionRevoke` | `audit.Event.CorrelationID` pre-exists; no struct change in diff |
| **Edge cases** (idempotent stamped, unknown-id not stamped, duplicate first-value) | MET | 3–4 | `TestUS1_RevokeByID_Idempotent`, `TestUS1_RevokeByID_UnknownID`, `TestUS1_RevokeByID_DuplicateRequestIDUsesFirstValue` | commits `6ae43d1`, `c77dc5d` |

**Coverage**: 9 / 9 requirement rows MET · 0 PARTIAL · 0 GAP · 0 OUT-OF-SCOPE.

**Scope drift**:
- None. The only non-test/non-spec deltas are two speckit-pipeline metadata files (`.cursor/rules/specify-rules.mdc` agent-context pointer, `.specify/feature.json`), which are expected pipeline bookkeeping — not feature drift. No production code was modified.

## 5. Gap Analysis

No `GAP` or `PARTIAL` items.

One non-blocking advisory (did not affect the verdict) — **now resolved**:

```
- Advisory (not an FR gap): Sleep-based audit synchronization in system tests
  Why:              Every audit-reading test uses a fixed time.Sleep(200ms)
                    before scanning the JSONL sink. Consistent with the file's
                    existing pattern and green across all runs, but a fixed
                    sleep is a latent flakiness risk under CI load.
  How to fix:       Introduce a shared bounded poll-until-present helper
                    (retry the sink read for up to N ms) and replace the fixed
                    sleeps in tests/system/us1_session_revoke_by_id_test.go and
                    tests/system/us4_session_revoke_test.go.
  Effort estimate:  S
  Severity:         LOW
```

### Resolution (post-PASS follow-up)

Fixed in a dedicated fix-and-verify pass on this same branch:

- Added `waitForSessionAuditEventCount` (polls the JSONL sink with a 2s timeout / 20ms interval via `require.Eventually(...)`, following the convention already used elsewhere in `tests/system/`, e.g. `us2_audit_http_sink_test.go`) and `waitForSessionAuditEvent` (a single-event convenience wrapper over it) to `tests/system/session_helpers_test.go`.
- Replaced every `time.Sleep(200 * time.Millisecond)` call in `tests/system/us1_session_revoke_by_id_test.go` (5 sites) and `tests/system/us4_session_revoke_test.go` (3 sites) with calls to the new helpers.
- The one negative-outcome case (`TestUS1_RevokeByID_UnknownID`, which asserts a `session.revoke` event is **never** emitted for an unknown session id) had its sleep removed entirely rather than converted to a poll: `SessionServiceImpl.Revoke` returns `domain.ErrNotFound` before ever calling `audit.Emit` on that path, so absence is a synchronous guarantee, not a race — polling or sleeping would add no correctness value there. A code comment documents this reasoning at the call site.
- Verified: `go build -tags system ./...` and `go vet -tags system ./tests/system/...` are clean; all previously-sleeping tests (`TestUS1_RevokeByID_*`, `TestUS4_RevokeByClient_*`, `TestUS2_BFFSessionRevoke`) pass, with the unknown-id and target-session tests additionally re-run 3x back-to-back with zero flakes.
- `tests/system/us2_bff_session_revoke_test.go`'s two `time.Sleep(200ms)` call sites were intentionally left untouched: they are pre-existing (predate this feature's diff against merge-base `07f146b`) and outside the file set this advisory specifically named; the feature's diff there only added assertions after the existing sleep, not the synchronization mechanism itself.

## 6. Overall Verdict

| Pillar | Result |
|--------|:------:|
| Speckit verify | PASS |
| Speckit review | PASS |
| Log analysis   | PASS |
| Issue coverage | 9 / 9 requirement rows MET |
| Gaps           | 0 / 9 |
| Scope drift    | 0 items |

**Final verdict**: **PASS — ready for PR.** All three pillars PASS, every issue #42 acceptance criterion and required-work item is met with committed test evidence, no risky files, and no unauthorized push (branch has no upstream; nothing was pushed).

**Action items**:
1. ~~(Optional, LOW) Replace the fixed `time.Sleep(200ms)` audit synchronization in the system tests with a bounded poll-until-present helper to reduce latent CI flakiness.~~ **DONE** — see §5 "Resolution".
2. When opening the PR for `031-revoke-correlation-id`, link issue #42 and note that this feature closes Assumption A2 of `024-bff-sessions` (makes SC-002 of #28 verifiable as a literally joined Event A/Event B pair).
3. No code fixes required before PR.

---

## 7. Additional Pipeline Summary

*Appended by the implementation-wave orchestrator after the complete-review-validation run above. The skill's own sections (1–6) are unmodified.*

### 7a. Pipeline Recap

1. **Specify** — `specs/031-revoke-correlation-id/spec.md` was authored from GitHub issue #42 (a downstream follow-up of epic #16 / issue #28, branch `024-bff-sessions`). It defines three prioritized user stories (US1 P1 — correlation-joined revoke trail; US2 P2 — no regression for direct callers; US3 P3 — cross-service consistency), 8 functional requirements (FR-001–FR-008), 4 success criteria (SC-001–SC-004), and 6 edge cases. Scope is explicitly a backend correctness/test-hardening fix — no UI, deployment, or schema change.
2. **Plan** — `plan.md` researched the current tree and found the propagation-and-stamping *mechanism already merged* (commit `81ad75b`): `pkg/httpmw.CorrelationID` middleware resolves the inbound id and `internal/session/service/audit_emitter.go`'s `Emit` already stamps every event from context. The plan concluded the real deliverable is **regression-protecting tests**, not new production code — a conclusion validated by all 6 implementation phases below (zero production code changes across the entire feature).
3. **Tasks** — `tasks.md` broke the work into 6 phases / 19 tasks (T001–T019), organized by user story, each phase independently verifiable.
4. **Analyze-driven fixes** — a `/speckit-analyze` pass (referenced in tasks.md's Notes) found coverage gaps G1–G6 and clarification A1, closed by tasks T014–T019 (full non-correlation-field guard, audit-write-failure unit test, idempotent/unknown-id edge cases, oversized/duplicate-header edge cases) — all folded into the Phase 3/4 task lists below before implementation began.
5. **Phase 1 — Setup** (`Implement_Phase_1.txt` / `Commit_Phase_1.txt`): T001 baseline gate (`make fmt/lint/test/test-system`) confirmed green on the pre-feature tree. Commit `087bf94` (chore — checkbox only).
6. **Phase 2 — Foundational** (`Implement_Phase_2.txt` / `Commit_Phase_2.txt`): No tasks (mechanism already merged, per plan.md). No commit — working tree stayed clean.
7. **Phase 3 — User Story 1 / MVP** (`Implement_Phase_3.txt` / `Commit_Phase_3.txt`): Tightened the BFF happy-path test to an unconditional Event A/B correlation-equality assertion, added a full non-correlation-field guard (FR-005), a direct single-session stamp test, idempotent and unknown-id edge-case tests, and an audit-write-failure unit test (FR-006/SC-004). Commits `6ae43d1` (test) + `19e8055` (chore).
8. **Phase 4 — User Story 2** (`Implement_Phase_4.txt` / `Commit_Phase_4.txt`): Added no-correlation, blank-header, oversized-header, and duplicate-header fallback tests (FR-004, SC-002) at both the system and `pkg/httpmw` middleware-unit level. Commits `c77dc5d` (test) + `5e43d94` (chore).
9. **Phase 5 — User Story 3** (`Implement_Phase_5.txt` / `Commit_Phase_5.txt`): Added a revoke-by-client propagated-correlation test proving the shared context path also covers bulk revoke (FR-007, SHOULD). Commits `ce95fa6` (test) + `c4c29b7` (chore).
10. **Phase 6 — Polish** (`Implement_Phase_6.txt` / `Commit_Phase_6.txt`): Re-ran quickstart Scenarios 1–3 and the full delivery gate (`fmt`, `lint`, `test`, `test-system`, `vulncheck`) — all green. An incidental, out-of-scope `gofmt` whitespace drift in `internal/admin/postgres/client_repo_test.go` (introduced by running `make fmt` repo-wide) was detected by the orchestrator's independent sanity check and reverted before committing, keeping the phase's diff scoped to `tasks.md` only. Commit `e1adb4a` (chore).
11. **Complete-review-validation** — ran as sub-agent `8db7d4dd…`; produced sections 1–6 above. Verdict **PASS**, 9/9 issue requirement rows MET, 0 gaps, 1 non-blocking LOW advisory.

### 7b. US / FR / SC Completion Analysis

| ID | Description (abridged) | Status | Evidence |
|----|------------------------|:------:|----------|
| **US1** (P1) | Correlation-joined revoke trail — dashboard revoke ⇒ Event A/B share one correlation id | **MET** | `TestUS2_BFFSessionRevoke` (unconditional join assert) + `TestUS1_RevokeByID_StampsPropagatedCorrelationID`; commit `6ae43d1` |
| **US2** (P2) | No regression for direct callers — no/blank/invalid id ⇒ self-generated fallback, unchanged behavior | **MET** | `TestUS1_RevokeByID_NoCorrelationID`, `TestUS4_RevokeByClient_BlankCorrelationIDTreatedAsAbsent`, `TestCorrelationID_BlankValueFallsBack`; commit `c77dc5d` |
| **US3** (P3, SHOULD) | Consistency across other operator-attributable mutations (e.g. revoke-by-client) | **MET** | `TestUS4_RevokeByClient_StampsPropagatedCorrelationID`; commit `ce95fa6` |
| **FR-001** | Read inbound correlation id (`X-Request-Id`) on single-session revoke | **MET** | `TestUS1_RevokeByID_StampsPropagatedCorrelationID`; pre-existing `pkg/httpmw/correlation.go` |
| **FR-002** | Stamp `session.revoke` Event B with that inbound id | **MET** | Same test; `audit_emitter.go:65` |
| **FR-003** | Stamped id equals Event A's id (joinable) | **MET** | `TestUS2_BFFSessionRevoke` unconditional `assert.Equal(eventA.CorrelationID, eventB.CorrelationID)` |
| **FR-004** | Absent/empty/invalid ⇒ self-generated fallback, no observable change | **MET** | `TestUS1_RevokeByID_NoCorrelationID`, blank/oversized/duplicate tests (T007/T008/T018/T019) |
| **FR-005** | Event B's shape/other fields unchanged — only correlation sourcing changes | **MET** | Full-field guard added to `TestUS2_BFFSessionRevoke` (T014) asserting `Action`/`Actor`/`Target`/`Result`/`Source`/`Metadata` unchanged |
| **FR-006** | Stamping is observability-only/best-effort — never fails or alters the revoke | **MET** | `TestSessionService_Revoke_AuditWriteFailure_StillSucceeds` (T015) |
| **FR-007** (SHOULD) | Same adoption applies to other mutating ops for consistency | **MET** | `TestUS4_RevokeByClient_StampsPropagatedCorrelationID` (T010) — optional/SHOULD, satisfied |
| **FR-008** | End-to-end verifiable: dashboard revoke ⇒ paired, same-session Event A/B | **MET** | `TestUS2_BFFSessionRevoke` (join + same-`Target.ID` assertions) |
| **SC-001** | 100% of dashboard-driven revokes: Event A/B share correlation id + session target | **MET** | `TestUS2_BFFSessionRevoke` unconditional assertion (was previously conditional — now regression-proof) |
| **SC-002** | 100% of no-correlation revokes: unchanged self-generated-id behavior | **MET** | `TestUS1_RevokeByID_NoCorrelationID` + blank/oversized/duplicate edge tests |
| **SC-003** | Operator can retrieve both paired records via one shared correlation id | **MET** (field-equality proxy; live search UI is explicitly out of scope) | `TestUS2_BFFSessionRevoke` (T002) + full-field guard (T014); spec.md §Assumptions "Scope boundary" defers the actual search/query UI to separate dashboard work |
| **SC-004** | Revoke success/failure outcome unchanged by this feature | **MET** | `TestSessionService_Revoke_AuditWriteFailure_StillSucceeds` + full existing revoke test suite green throughout all 6 phases |

**Summary**: 3/3 user stories MET, 8/8 FRs MET, 4/4 SCs MET. 0 PARTIAL, 0 GAP, 0 OUT-OF-SCOPE among in-spec items. (SC-003's "retrieval" framing is satisfied at the field-equality/data level per the spec's own scope boundary — an actual audit-trail search/query UI is a separate, already out-of-scope dashboard deliverable, not a gap in this feature.)

### 7c. Suggested Fixes for Gaps

**No GAP or PARTIAL items exist** (COMPLETE_REVIEW.md §5: "No `GAP` or `PARTIAL` items" — confirmed independently in §7b above, 15/15 US+FR+SC rows MET). Per the orchestrator's instructions, a dedicated read-only remediation sub-agent is launched only "for every GAP or PARTIAL item" — since there are none, no such sub-agent was needed or launched.

The one item raised was a **non-blocking LOW advisory** (not a spec gap): fixed `time.Sleep(200ms)` audit-sink synchronization in system tests, already fully specified with a remediation in COMPLETE_REVIEW.md §5:
- **Files to touch**: `tests/system/us1_session_revoke_by_id_test.go`, `tests/system/us4_session_revoke_test.go` (and any shared `tests/system/session_helpers_test.go` if a common helper is extracted)
- **Suggested fix**: introduce a shared `pollUntilAuditEvent(t, env, predicate, timeout, interval)`-style bounded-retry helper that repeatedly re-reads the JSONL sink until the expected event appears or a timeout elapses, and replace each fixed `time.Sleep(200ms)` call site with it.
- **Tests to add**: none new — this is a refactor of existing test synchronization, not new coverage; existing tests should continue to pass unchanged in assertions, only the wait mechanism changes.
- **Effort**: S (small) · **Severity**: LOW · Not required before PR.

### 7d. Action Items for User Review

1. ~~(Optional, LOW, deferred) Replace fixed `time.Sleep(200ms)` audit-sync waits in `tests/system/us1_session_revoke_by_id_test.go` and `tests/system/us4_session_revoke_test.go` with a bounded poll-until-present helper to remove a latent CI-flakiness risk — see §7c for the concrete approach.~~ **DONE** in a follow-up fix-and-verify pass — see §5 "Resolution" for the concrete change and verification.
2. When opening the PR for `031-revoke-correlation-id`, link issue #42 and call out that this feature closes Assumption A2 of `024-bff-sessions` (makes SC-002 of #28 verifiable as a literally joined Event A/Event B pair) — per COMPLETE_REVIEW.md §6 action item 2.
3. No blocking code fixes are required before opening the PR — verdict is PASS with 0 gaps across all 3 user stories, 8 functional requirements, and 4 success criteria.
4. This feature is deliberately production-code-free (test-only hardening over a pre-existing mechanism); reviewers should expect and accept a diff that touches only test files, `tasks.md`, and this report — no `internal/`, `pkg/` (non-test), or deployment changes.
5. This branch has no upstream/remote tracking configured and nothing was pushed at any point in this pipeline run, per the orchestrator's instructions — pushing (if desired) remains the user's explicit, separate action.
