# Tasks: Per-Session Revocation

**Input**: Design documents from `/specs/015-session-revoke-endpoint/`

**Prerequisites**: plan.md (required), spec.md (user stories), research.md, data-model.md, contracts/http-api.md, quickstart.md

**Tests**: REQUIRED. The project constitution (Principle I — Test-First Delivery; Delivery Workflow & Quality Gates) mandates unit tests before implementation and at least one Testcontainers system test per user story. Test tasks below are therefore not optional.

**Organization**: Tasks are grouped by user story (both P1) so each story is independently implementable and testable.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: US1 = revoke a single session; US2 = attribute revocation to operator
- All paths are repository-relative (single-project Go layout per plan.md "Structure Decision")

## Path Conventions

- Production code: `internal/session/{domain,postgres,cache,service,transport/http}/`
- Unit tests: co-located `*_test.go`
- System tests: `tests/system/*_test.go` with `//go:build system`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish a clean baseline. No new dependencies, config, or migrations are introduced (per plan.md Technical Context).

- [X] T001 Establish a green baseline on branch `015-session-revoke-endpoint`: run `make build` and `go test ./internal/session/...` and confirm they pass before any change (no files modified; documents the pre-change state for TDD red/green tracking).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared seams both user stories depend on — the operator-identity context value object and the interface extensions (with compile stubs) so story tests can compile and run RED.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T002 [P] Write failing unit tests for the operator-identity context accessors in `internal/session/domain/operator_test.go`: `WithOperator`/`OperatorFromContext` round-trip, and `OperatorFromContext` on an empty context returns the default `{ID:"system", Type:"system"}` (data-model.md "Value Object: OperatorIdentity").
- [ ] T003 Implement the `OperatorIdentity` value object plus `WithOperator(ctx, OperatorIdentity) context.Context` and `OperatorFromContext(ctx) OperatorIdentity` (default system) in `internal/session/domain/operator.go` to make T002 pass (research.md Decision 5).
- [ ] T004 Extend `domain.SessionRepository` with `RevokeByID(ctx, id uuid.UUID) (*Session, error)` in `internal/session/domain/repository.go` and add a temporary compile stub (returns `domain.ErrNotFound`) in `internal/session/postgres/session_repo.go` so the package compiles before the real implementation (research.md Decision 2).
- [ ] T005 Extend `domain.SessionService` with `Revoke(ctx, sessionID uuid.UUID) (*Session, error)` in `internal/session/domain/service.go`, add a temporary compile stub (returns `domain.ErrNotFound`) in `internal/session/service/session_service.go`, and add `revokeFn` to `mockSessionService` in `internal/session/transport/http/mock_test.go` so handler tests compile (research.md Decision 3).

**Checkpoint**: Repo compiles; new interface methods exist as stubs; story tests can be written and observed failing.

---

## Phase 3: User Story 1 - Revoke a single suspicious session (Priority: P1) 🎯 MVP

**Goal**: `DELETE /v1/sessions/{sessionId}` revokes exactly one session by id, leaves siblings active, returns not-found for unknown ids, rejects malformed ids, is idempotent on repeat, and emits one session-targeted audit event (system-attributed by default).

**Independent Test**: Create a session, `DELETE /v1/sessions/{id}`, confirm its token no longer validates while a sibling session of the same client still validates; unknown id → 404; repeat → 200.

### Tests for User Story 1 (write FIRST, must FAIL before implementation) ⚠️

- [ ] T006 [P] [US1] Unit tests for `RevokeByID` in `internal/session/postgres/session_repo_test.go`: fresh active session → returns session with `status=revoked` and `revoked_at` set; already-revoked → returns session idempotently with `revoked_at` **preserved** (not re-stamped); unknown id → `domain.ErrNotFound`; a sibling session of the same client remains `active` (FR-002, FR-006, FR-007).
- [ ] T007 [P] [US1] Unit tests for `SessionService.Revoke` in `internal/session/service/session_service_test.go`: success emits exactly one `session.revoke` audit event with `TargetType=session`, `TargetID=<id>`, default `ActorType=system`/`ActorID=system`, `Result=success`, `Metadata[client_id]` set; not-found → `ErrNotFound` and **no** audit event; infrastructure error is propagated (no silent success, FR-009); `session_revoke_total{scope="session"}` incremented; cache `InvalidateByClient` invoked (FR-004, FR-005 default, FR-006).
- [ ] T008 [P] [US1] Unit tests for `RevokeSession` handler in `internal/session/transport/http/handler_test.go`: `200` with body `{sessionId,status:"revoked"}`; malformed id → `400 validation_failed` with `sessionId` detail (FR-008); unknown id → `404 not_found` (FR-006); infrastructure error → `503 service_unavailable` (FR-009).
- [ ] T009 [US1] System test in `tests/system/us1_session_revoke_by_id_test.go` (`//go:build system`, Testcontainers + file auditor per `tests/system/session_helpers_test.go`): revoke a single session then assert its token validates as `{valid:false, reason:"session revoked"}` (US1-AC1); a sibling session of the same client still validates `true` (US1-AC2); revoking an unknown id returns `404` (US1-AC3); revoking the same id twice both return `200` (US1-AC4).

### Implementation for User Story 1

- [ ] T010 [US1] Implement `RevokeByID` in `internal/session/postgres/session_repo.go`: conditional `UPDATE sessions SET status='revoked', revoked_at=now() WHERE id=$1 AND status<>'revoked' RETURNING …`; on 0 rows, `GetByID` to distinguish already-revoked (return session) from unknown (`ErrNotFound`); instrument via existing `inst.observe` (research.md Decision 2).
- [ ] T011 [US1] Implement `SessionService.Revoke` in `internal/session/service/session_service.go`: open span `session.revoke_by_id`; call `RevokeByID`; on success call `cache.InvalidateByClient(session.ClientID)`, emit one `session.revoke` audit event using `domain.OperatorFromContext(ctx)` for actor (default system), with `Metadata[client_id]` and `Metadata[idempotent]` when already revoked; increment `revokeCounter` with `scope="session"` + `result`; on `ErrNotFound` increment `result="not_found"` and return without emitting; propagate infra errors. **Side-edit (same file — do not miss):** also update the existing `RevokeByClient` counter call to pass `scope="client"` on the shared `revokeCounter` (`session_revoke_total`), so per-session vs by-client revocations stay distinguishable. This modifies an existing metric label, not just the new code path (research.md Decision 3).
- [ ] T012 [US1] Implement `RevokeSession` handler in `internal/session/transport/http/handler.go`: parse `{sessionId}` via `uuid.Parse` (→ `400` validation error on failure), call `sessions.Revoke`, map result to `200 {sessionId,status}` and errors via `writeServiceError` (contracts/http-api.md).
- [ ] T013 [US1] Register `r.Delete("/sessions/{sessionId}", handler.RevokeSession)` in `internal/session/transport/http/routes.go` inside the existing `/v1` group, adjacent to `GET /sessions/{sessionId}`.

**Checkpoint**: User Story 1 is fully functional and independently testable — per-session revocation works end-to-end with system-default audit attribution (MVP deliverable).

---

## Phase 4: User Story 2 - Attribute the revocation to the acting operator (Priority: P1)

**Goal**: When a revoke request carries operator-identity context, the emitted `session.revoke` audit event names the acting operator; when absent it is attributed to the system. Target is always the revoked session.

**Independent Test**: Revoke a session with operator-identity request context and confirm the audit event's actor is the named operator and target is the session; revoke without it and confirm the actor is the system.

### Tests for User Story 2 (write FIRST, must FAIL before implementation) ⚠️

- [ ] T014 [P] [US2] Unit tests for the operator-identity middleware in `internal/session/transport/http/middleware_test.go`: a request with the `X-Operator-Identity` header yields `OperatorFromContext` = `{Type:"operator", ID:<value>}` downstream; a request without it leaves the default system identity (FR-005).
- [ ] T015 [P] [US2] Unit test for operator attribution in `SessionService.Revoke` in `internal/session/service/session_service_test.go`: when the context carries an operator (`domain.WithOperator`), the emitted audit event has `ActorType=operator`/`ActorID=<operator>`; when absent, `ActorType=system` (FR-005, US2-AC1/AC2). Also assert `TargetType=session` and `TargetID=<sessionId>` (US2-AC3).
- [ ] T016 [US2] System test in `tests/system/us2_session_revoke_attribution_test.go` (`//go:build system`): revoke with `X-Operator-Identity` header → audit shows exactly one `session.revoke` with `actor.type=operator`, `actor.id=<email>`, `target.type=session`, `target.id=<id>` (US2-AC1/AC3, SC-002, SC-003); revoke without the header → `actor.type=system` (US2-AC2).

### Implementation for User Story 2

- [ ] T017 [US2] Implement the `OperatorIdentity` middleware in `internal/session/transport/http/middleware.go`: read the `X-Operator-Identity` request header and, when present, store `domain.OperatorIdentity{ID:<value>, Type:"operator"}` on the request context via `domain.WithOperator`; when absent, pass through unchanged (service defaults to system). Validate/trim the header value defensively (research.md Decision 5).
- [ ] T018 [US2] Wire the operator-identity middleware into the `/v1` route group (mutating routes) in `internal/session/transport/http/routes.go` so `RevokeSession` receives operator context, preserving the existing RequestID/PanicRecovery/RequestLogging/OTel ordering (FR-010).

**Checkpoint**: Both user stories work independently — revocation succeeds (US1) and is correctly attributed to operator or system (US2).

---

## Phase 5: Polish & Cross-Cutting Concerns

**Purpose**: Documentation and final validation across both stories.

- [ ] T019 [P] Document the new endpoint where session-manager routes are listed (e.g. `README.md` and/or `docs/`), referencing `contracts/http-api.md` (no behavior change).
- [ ] T020 Run the full constitution validation gates and fix any findings: `make fmt && make lint && make test && make test-system && make vulncheck`.
- [ ] T021 [P] Execute the `quickstart.md` manual scenarios A–F against a locally running service and confirm each expected outcome.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup; **blocks** all user stories.
- **User Story 1 (Phase 3)**: depends on Foundational. Delivers the MVP.
- **User Story 2 (Phase 4)**: depends on Foundational and on US1's revoke pipeline existing (attribution is layered onto the `session.revoke` action). US2 adds only transport-layer operator extraction + wiring.
- **Polish (Phase 5)**: depends on US1 (and US2 if delivered).

### Task-Level Dependencies (DAG)

- T001 → T002, T004, T005
- T002 → T003
- T003 → T011, T015, T017
- T004 → T006, T010
- T005 → T007, T008, T011
- T006, T007, T008, T009 (US1 tests, RED) → T010, T011, T012, T013 (US1 impl, GREEN)
- T010 → T011 → T012 → T013
- T014, T015, T016 (US2 tests, RED) → T017, T018 (US2 impl, GREEN)
- T013 → T018 (middleware wired into the route group that hosts the DELETE route)
- T017 → T018
- All implementation complete → T019, T020, T021

No cycles. Each task names explicit input artifacts (interfaces/files) and output (file edited), so inputs/outputs are explicit and the graph is a DAG.

### Within Each User Story

- Tests (T006–T009 for US1; T014–T016 for US2) are written first and MUST fail before implementation.
- Repository → service → handler → route ordering is preserved.

### Parallel Opportunities

- Foundational: T002 (tests) is independent; T004 and T005 touch different packages and can proceed in parallel after T001.
- US1 tests: T006, T007, T008 are different files → run in parallel; T009 (system) independent.
- US2 tests: T014 and T015 are different files → parallel.
- Polish: T019 and T021 are parallel.

---

## Parallel Example: User Story 1 tests

```bash
# Launch the three US1 unit-test tasks together (different files):
Task: "Unit tests for RevokeByID in internal/session/postgres/session_repo_test.go"   # T006
Task: "Unit tests for SessionService.Revoke in internal/session/service/session_service_test.go"  # T007
Task: "Unit tests for RevokeSession handler in internal/session/transport/http/handler_test.go"   # T008
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Phase 1 Setup → Phase 2 Foundational.
2. Phase 3 (US1): write RED tests T006–T009, implement T010–T013 to green.
3. **STOP & VALIDATE**: per-session revocation works (system-attributed audit). Deployable MVP.

### Incremental Delivery

1. Foundation ready → US1 (revoke works) → demo.
2. US2 (operator attribution) → demo.
3. Polish + full gates.

---

## Notes

- [P] tasks = different files, no incomplete dependencies.
- No DB migration, no new config key, no new external dependency (plan.md).
- Cache eviction reuses the existing `InvalidateByClient` (research.md Decision 4); a per-session cache index is intentionally deferred (YAGNI).
- Authenticated population of operator identity is owned by feature #32 (`019-operator-identity`); this feature consumes the context and defaults to system, keeping it independently shippable.
- Verify each story's tests fail before implementing; commit after each task or logical group.
