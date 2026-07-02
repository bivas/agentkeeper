# Tasks: Stamp session-revoke audit event with the operator's correlation id

**Input**: Design documents from `/specs/031-revoke-correlation-id/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, contracts/revoke-correlation.md, quickstart.md
**Note**: `data-model.md` is intentionally absent — no new entity or `audit.Event` field (plan.md §Project Structure).

**Tests**: Explicitly required by this feature. Per plan.md's Summary and Structure Decision, the *entire deliverable* is test coverage that locks in an already-implemented mechanism (commit `81ad75b`) — this is not a "tests optional" feature. Constitution Principle I (Test-First Delivery) applies; production edits are permitted **only** as minimal, additive fixes if a tightened/new test exposes a real gap.

**Organization**: Tasks are grouped by user story (spec.md priorities P1/P2/P3) to enable independent verification of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Maps task to US1/US2/US3 from spec.md
- File paths are exact and reference the current tree (verified against existing test/source files)

---

## Phase 1: Setup

**Purpose**: Confirm a clean, green baseline before any assertion is tightened, so a later test failure can only be attributed to this feature's changes.

- [X] T001 Run `make fmt && make lint && make test && make test-system` from the repo root and confirm all pass on the current tree before making any edits (baseline gate; no files changed)

---

## Phase 2: Foundational

**Purpose**: Blocking prerequisites for all user stories.

**None required.** Per research.md (R1–R2, R6) and plan.md §Structure Decision, the propagation-and-stamping mechanism (`pkg/httpmw.CorrelationID`, `pkg/operator.WithCorrelationID`/`CorrelationIDFromContext`, `internal/session/service/audit_emitter.go Emit`, router wiring in `internal/session/transport/http/routes.go`) is already merged and shared across every session-manager mutation emitter. No new package, dependency, interface, or schema is introduced (plan.md §Complexity Tracking). User story phases can start immediately after Phase 1.

---

## Phase 3: User Story 1 - Correlation-joined revoke trail (Priority: P1) 🎯 MVP

**Goal**: Guarantee, with an unconditional test, that a dashboard-driven single-session revoke produces Event A (dashboard-api) and Event B (session-manager) sharing one correlation id for the same session target (FR-001–003, FR-008, SC-001, SC-003).

**Independent Test**: Drive a dashboard revoke → downstream single-session revoke and confirm the operator-intent event and the service revoke event carry the same correlation id and target the same session.

### Tests for User Story 1 ⚠️

> Write/tighten these first; the tightened assertion in T002 is the concrete fails-first anchor (research.md R3) — it must be capable of catching a regression of the join guarantee.

- [X] T002 [P] [US1] Tighten `tests/system/us2_bff_session_revoke_test.go`: in `TestUS2_BFFSessionRevoke_HappyPath`, replace the tolerant `if eventB.CorrelationID != "" { assert.Equal(t, requestID, eventB.CorrelationID, ...) }` (current lines ~313-315) with an **unconditional** `assert.Equal(t, requestID, eventB.CorrelationID, "SC-001: Event B must adopt the propagated correlation id")` plus `assert.Equal(t, eventA.CorrelationID, eventB.CorrelationID, "SC-003: Event A and Event B must share one join key")`

  > **Note (A1 — clarifying, non-blocking)**: SC-003 ("an operator can retrieve both paired records … using one shared correlation id") is satisfied here by the field-equality assertion above (T002) plus the full-field guard in T014 — a live search/query capability over the audit trail is explicitly out of this feature's scope (spec.md §Assumptions "Scope boundary"). No task in this file exercises an actual search/query mechanism, by design.

- [X] T003 [P] [US1] Add a header-capable DELETE helper (e.g. `deleteHTTPWithHeaders(t *testing.T, path string, headers map[string]string) *http.Response`) to `tests/system/session_helpers_test.go`, alongside the existing `deleteHTTP` (line ~502), so single-session revoke tests can set `X-Request-Id`
- [X] T004 [US1] (depends on T003) Extend `tests/system/us1_session_revoke_by_id_test.go`: add `TestUS1_RevokeByID_StampsPropagatedCorrelationID` — `DELETE /v1/sessions/{id}` carrying `X-Request-Id: <id>` via the T003 helper returns 200 and the resulting `session.revoke` Event B (via `env.sessionAuditEvents`/`findSessionAuditEvent`) has `CorrelationID == <id>` (FR-001/FR-002)
- [X] T014 [US1] (depends on T002 — same test, sequential edit) Extend `tests/system/us2_bff_session_revoke_test.go`'s `TestUS2_BFFSessionRevoke_HappyPath` (tightened by T002): capture Event B's non-correlation fields (`Action`, `Actor.ID`, `Actor.Type`, `Actor.Name`, `Target.ID`, `Target.Type`, `Result.Status`, `Source.Service`, `Metadata`) and assert each equals its expected pre-feature value with `assert.Equal`, proving the correlation-sourcing change alters only `CorrelationID` and leaves every other field byte-for-byte unchanged (FR-005; closes analysis gap G1)
- [X] T015 [P] [US1] Add `TestSessionService_Revoke_AuditWriteFailure_StillSucceeds` to `internal/session/service/session_service_test.go`: wire a real `NewAuditEmitter` (see `audit_emitter.go`) around a `mockAuditor` (per `audit_emitter_test.go`) whose `writeFn` always returns an error, inject that emitter into `NewSessionService`, call `svc.Revoke(ctx, sessionID)` on an active session, and assert it returns `(session, nil)` with `session.Status == domain.SessionStatusRevoked` — proves FR-006/SC-004 (audit-write failure never fails the revoke) on the actual revoke path, beyond the existing generic non-revoke-path coverage in `TestAuditEmitter_FailureWithBestEffort`. A targeted unit test is used instead of a filesystem-permission fault injection in a system test because root-in-container CI environments can bypass directory-permission checks, which would make that approach non-deterministic (closes analysis gap G2)
- [X] T016 [US1] (depends on T003, T004 — same file, sequential edit) Extend `tests/system/us1_session_revoke_by_id_test.go`'s `TestUS1_RevokeByID_Idempotent`: issue both the first and second `DELETE /v1/sessions/{id}` calls via the T003 `deleteHTTPWithHeaders` helper carrying the same `X-Request-Id: <id>`, then read `env.sessionAuditEvents(t)` / `findAllSessionAuditEvents(events, "session.revoke")` and assert **both** the first-revoke event and the idempotent (second) event have `CorrelationID == <id>` — closes research.md R5 / spec.md Edge Cases' idempotent-revoke correlation guarantee (closes analysis gap G5)
- [X] T017 [US1] (depends on T004, T016 — same file, sequential edit) Extend `tests/system/us1_session_revoke_by_id_test.go`'s `TestUS1_RevokeByID_UnknownID`: after asserting the 404 response, call `env.sessionAuditEvents(t)` and assert `findSessionAuditEvent(events, "session.revoke")` returns `nil` — confirms no `session.revoke` audit event is emitted for an unknown-id revoke attempt (spec.md Edge Cases "Unknown session id"; research.md R5). Optional (LOW; closes analysis gap G6)

### Implementation for User Story 1

- [X] T005 [US1] (depends on T002, T004) Run `go test -tags system ./tests/system/ -run 'TestUS2_BFFSessionRevoke_HappyPath|TestUS1_RevokeByID_StampsPropagatedCorrelationID'`; if the unconditional assertion fails, apply the minimal additive fix in `internal/session/service/audit_emitter.go` or `internal/session/transport/http/routes.go` (only production edit permitted for this story, and only if a real gap is found — plan.md §Structure Decision)

**Checkpoint**: User Story 1 (the MVP — the joined revoke trail) is independently verified.

---

## Phase 4: User Story 2 - No regression for direct callers (Priority: P2)

**Goal**: Guarantee a direct (non-dashboard) revoke with no propagated correlation id keeps today's self-generated-id behavior, and that empty/blank values are treated as absent (FR-004, SC-002).

**Independent Test**: Issue a single-session revoke with no correlation id supplied and confirm the revoke succeeds and its audit event carries a self-generated correlation id, identical to pre-feature behavior.

### Tests for User Story 2 ⚠️

- [X] T006 [P] [US2] Extend `tests/system/us1_session_revoke_by_id_test.go`: add `TestUS1_RevokeByID_NoCorrelationID` — `DELETE /v1/sessions/{id}` with **no** `X-Request-Id` (plain `env.deleteHTTP`) returns 200 and Event B's `CorrelationID` is non-empty and NOT derived from any caller-supplied value
- [X] T007 [P] [US2] (depends on T003) Extend `tests/system/us4_session_revoke_test.go`: add a blank/whitespace-only `X-Request-Id` case (e.g. `TestUS4_RevokeByClient_BlankCorrelationIDTreatedAsAbsent`, using the T003 header helper) asserting the value is treated as absent and Event B(s) carry a self-generated fallback id, not the blank string
- [X] T008 [P] [US2] Extend `pkg/httpmw/correlation_test.go`: add `TestCorrelationID_BlankValueFallsBack` asserting a whitespace-only `X-Correlation-Id` (and separately `X-Request-Id`) header resolves to a freshly generated UUID, not the blank value (explicit edge-case coverage per research.md R4/R5, spec.md Edge Cases)
- [X] T018 [US2] (depends on T003; same-file sequencing with T004/T016/T017 in `tests/system/us1_session_revoke_by_id_test.go` — see note below) Extend `tests/system/us1_session_revoke_by_id_test.go`: add `TestUS1_RevokeByID_OversizedRequestIDFallsBack` — `DELETE /v1/sessions/{id}` carrying an `X-Request-Id` header longer than the 128-byte `SanitizeOperatorValue` bound (e.g. 200 bytes) via the T003 helper returns 200 and Event B's `CorrelationID` is a freshly generated value distinct from the oversized header — a revoke-path-specific companion to the generic `TestCorrelationID_RegeneratesWhenInvalid` coverage in `pkg/httpmw/correlation_test.go` (spec.md Edge Cases "Malformed or oversized correlation value"). Optional (LOW; closes analysis gap G3)
- [X] T019 [US2] (depends on T003, T018 — same file, sequential edit) Extend `tests/system/us1_session_revoke_by_id_test.go`: add `TestUS1_RevokeByID_DuplicateRequestIDUsesFirstValue` — issue `DELETE /v1/sessions/{id}` with **two** `X-Request-Id` header values set on the same request (construct the request directly with `req.Header.Add("X-Request-Id", ...)` called twice, since the T003 helper's `map[string]string` only carries one value per key) and assert the response is 200 and Event B's `CorrelationID` equals the **first** header value, per Go's `http.Header.Get` deterministic first-value behavior (spec.md Edge Cases "Duplicate/multiple correlation values"). Optional (LOW; closes analysis gap G4)

### Implementation for User Story 2

- [X] T009 [US2] (depends on T006, T007, T008) Run `make test-unit` and `go test -tags system ./tests/system/ -run 'TestUS1_RevokeByID_NoCorrelationID|TestUS4_RevokeByClient_BlankCorrelationIDTreatedAsAbsent'`; confirm zero regressions; apply minimal additive fix only if a real gap is found

**Checkpoint**: User Stories 1 AND 2 are both independently verified.

---

## Phase 5: User Story 3 - Consistent correlation across operator-attributable mutations (Priority: P3)

**Goal**: Verify the same context-based adoption already covers another operator-attributable mutation (revoke-by-client), for cross-service traceability consistency (FR-007, SHOULD).

**Independent Test**: Exercise revoke-by-client with a propagated correlation id and confirm its audit event(s) carry that id; exercise it without one and confirm unchanged behavior.

### Tests for User Story 3 ⚠️

- [ ] T010 [US3] (depends on T003, and on T007 completing first — same file, sequential edit) Extend `tests/system/us4_session_revoke_test.go`: add `TestUS4_RevokeByClient_StampsPropagatedCorrelationID` — `DELETE /v1/sessions/by-client/{clientId}` carrying `X-Request-Id: <id>` stamps that id on every resulting `session.revoke` Event B (use `findAllSessionAuditEvents`)

### Implementation for User Story 3

- [ ] T011 [US3] (depends on T010) Run `go test -tags system ./tests/system/ -run TestUS4_RevokeByClient_StampsPropagatedCorrelationID`; confirm the shared context path already covers `RevokeByClient` (and, by the same mechanism, `Create`/`Refresh`/sweep per research.md R6) with no production change

**Checkpoint**: All three user stories are independently verified.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Final validation across all stories.

- [ ] T012 [P] Run through `quickstart.md` Scenarios 1–3 (joined trail, no-regression, consistency) end-to-end and confirm each "Then" holds
- [ ] T013 (depends on T005, T009, T011, T012) Run the full delivery gate: `make fmt && make lint && make test && make test-system && make vulncheck` (constitution §Delivery Workflow & Quality Gates)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — run first.
- **Foundational (Phase 2)**: None (no tasks) — user stories start right after Setup.
- **User Story 1 (Phase 3)**: Depends on Phase 1 only. No dependency on US2/US3.
- **User Story 2 (Phase 4)**: Depends on Phase 1 only. Shares the T003 helper with US1/US3 but does not depend on US1's or US3's test *content*. **Exception**: T018 and T019 (added by speckit-analyze coverage-gap fixes G3/G4) land in the US1 file `tests/system/us1_session_revoke_by_id_test.go` and must run after T004/T016/T017 land there — see the Same-File Sequencing Note below.
- **User Story 3 (Phase 5)**: Depends on Phase 1 and on **T003** (helper) and **T007** (same-file sequencing in `us4_session_revoke_test.go` — see note below). Not depend on US1's content.
- **Polish (Phase 6)**: Depends on all three stories' implementation/verification tasks (T005, T009, T011). T014–T019 (speckit-analyze coverage-gap fixes) are plain test additions with no dedicated verification task of their own — `make test` / `make test-system` in T013 exercises them directly, so T013 also implicitly depends on T014–T019 being in place and green.

### Cross-Story File-Sharing Note

`tests/system/us4_session_revoke_test.go` is touched by **both** T007 (US2) and T010 (US3), per plan.md's own file mapping (`# US2/US3 — no-regression (absent id) + revoke-by-client consistency`). These two tasks cannot be run fully in parallel against each other — T010 should start only after T007 is committed to avoid an edit conflict on the same file, even though US2 and US3 are otherwise independent stories.

### Same-File Sequencing Note (T014–T019, added by speckit-analyze coverage-gap fixes)

- `tests/system/us2_bff_session_revoke_test.go` is touched by **both** T002 and T014 (same test function, `TestUS2_BFFSessionRevoke_HappyPath`) — T014 starts only after T002 is committed.
- `tests/system/us1_session_revoke_by_id_test.go` is touched by **T004, T016, T017, T018, and T019** in that order (each adds or extends a distinct test function in the same file) — these five tasks run sequentially against each other to avoid edit conflicts, even though T016/T017/T018/T019 have no logical dependency on each other's assertions.
- `internal/session/service/session_service_test.go` gains **T015** as a new, independent test function; it has no ordering dependency on any other task beyond Phase 1 and may run in parallel with all of the above.

### Within Each User Story

- Tests are written/tightened before the verification/implementation task runs (Constitution Principle I).
- The verification task (T005 / T009 / T011) is the "make it green, fix only if red" step — it is not assumed to require a code change.

### Parallel Opportunities

- T002 and T003 (US1) — different files, no shared dependency.
- T006, T007, T008 (US2) — different files (`us1_session_revoke_by_id_test.go`, `us4_session_revoke_test.go`, `pkg/httpmw/correlation_test.go`); T007 still has its own dependency on T003.
- T012 (Polish) can run alongside the last story's implementation task since it only reads/validates.
- T015 (US1) — a fully independent unit test in `internal/session/service/session_service_test.go`; can run in parallel with every other task in this file once Phase 1 is green.

---

## Parallel Example: User Story 1

```bash
# T002 and T003 touch different files and have no dependency on each other:
Task: "Tighten tests/system/us2_bff_session_revoke_test.go to an unconditional Event A/Event B correlation assertion"
Task: "Add deleteHTTPWithHeaders helper to tests/system/session_helpers_test.go"

# T004 depends on T003 and runs after it.
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (baseline gate).
2. Complete Phase 3: User Story 1 (T002–T005) — this alone delivers the spec's core value: a regression-protected joined revoke trail (SC-001/SC-003).
3. **STOP and VALIDATE**: run the US1 system tests independently; confirm green.

### Incremental Delivery

1. Setup → baseline green.
2. User Story 1 → verify independently → this is the MVP (closes Assumption A2 of `024-bff-sessions`).
3. User Story 2 → verify independently → locks in zero regression for direct callers.
4. User Story 3 → verify independently → confirms the optional (SHOULD) consistency guarantee.
5. Polish → full quickstart + full delivery gate.

---

## Notes

- No production code change is expected by default (plan.md: mechanism already exists). Every "Implementation" task is a **verification-first** step; a production edit happens only when a tightened/new test fails, and must stay minimal and additive (Constitution Principle II).
- [P] tasks touch different files; the one deliberate cross-story same-file coupling (T007 → T010 in `us4_session_revoke_test.go`) is called out explicitly above rather than marked [P].
- T014–T019 close the coverage gaps (G1–G6) and clarification (A1) found by a `/speckit-analyze` pass over this feature's spec/plan/tasks; T015 (G2) is likewise verification-first and, like every other task in this file, expects no production change unless it exposes a real gap. G3/G4/G6 (T018, T019, T017) are optional (LOW severity) but included per this fix pass since they extend existing test files/helpers without inventing new test infrastructure.
- Commit after each task or logical group, consistent with the rest of this branch's history.
