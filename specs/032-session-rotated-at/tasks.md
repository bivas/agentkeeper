# Tasks: Real Per-Session Rotation Timestamp (`rotatedAt`)

**Input**: Design documents from `/specs/032-session-rotated-at/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/, quickstart.md

**Tests**: Test tasks ARE included. Constitution Principle I (Test-First Delivery) mandates TDD with unit tests before production code, plus **one Testcontainers system test per user story** (research R6; quickstart.md).

**Organization**: Tasks are grouped by user story per spec.md priorities (US1 = P1, US2 = P1, US3 = P2), plus a dedicated phase for the plan's Complexity Tracking item **C1** (secret-broker wiring, justified as a third in-scope component for FR-012). This feature spans **three components** — every task below is explicitly tagged with the component it touches: **[session-manager]**, **[dashboard-api]**, or **[secret-broker]**.

## Format: `[ID] [P?] [Story] [Component] Description`

- **[P]**: Can run in parallel (different files, no dependency on incomplete tasks)
- **[Story]**: US1, US2, US3 (user-story phase tasks only — Setup/Foundational/C1-phase/Polish carry no story label, per template convention)
- **[Component]**: `[session-manager]`, `[dashboard-api]`, or `[secret-broker]` — always present so cross-service scope is unambiguous
- Include exact file paths in descriptions

## Path Conventions

Multi-service Go monorepo, single module at repo root (plan.md "Project Structure"):

- **session-manager** (US1): `internal/session/{domain,service,postgres,transport/http}/**`
- **dashboard-api BFF** (US2/US3): `internal/dashboard/sessions/**`
- **secret-broker** (C1 / production rotation path): `internal/broker/{identity,client/session}/**`
- **System tests**: `tests/system/*_test.go` (`//go:build system`), one per user story plus one for the C1 production path

---

## Phase 1: Setup

**Purpose**: Confirm the additive, no-new-dependency constraint before touching code (plan Technical Context: "No new external dependencies").

- [X] T001 Confirm no new dependencies are required: review `go.mod` against plan.md's Primary Dependencies list (chi, viper, zap, OTel SDK, cobra, google/uuid, pgx/v5, golang-migrate/v4, pkg/audit, testify, Testcontainers-go — all pre-existing) and run `go mod tidy` at the repo root to confirm zero `go.mod`/`go.sum` delta.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Cross-story shared infrastructure that would block more than one user story.

**Finding**: There is **no shared blocking infrastructure** for this feature beyond what User Story 1 itself builds (the `rotated_at` migration, the `domain.Session.RotatedAt` field, and the extended `SessionService.Create`/`SessionRepository` seams are all consumed **only** by session-manager's own transport in US1). The dashboard-api BFF (US2/US3) depends on US1's **API contract** being live, not on any separate shared code — that is a **User Story dependency** (see "Dependencies & Execution Order" below), not a Foundational-phase task. Per plan.md Assumption A2 ("Internal sequencing"), session-manager (US1) MUST be implemented and merged before the BFF switch (US2/US3) is implemented.

- *(No tasks in this phase — see the note above and the User Story Dependencies section.)*

---

## Phase 3: User Story 1 - Session service exposes real per-session rotation time (Priority: P1) 🎯 MVP

**Component**: `[session-manager]`

**Goal**: session-manager persists a per-session `rotated_at` and surfaces it as `rotatedAt` on `GET /v1/sessions` and `GET /v1/sessions/{sessionId}`, stamped on a create that carries the new optional `rotatesFromSessionId` (research R1); never rotated ⇒ `null` (FR-001–FR-006).

**Independent Test**: Create session A (no `rotatesFromSessionId`), then create session B with `rotatesFromSessionId: A`. List sessions and confirm `B.rotatedAt == B.createdAt` (distinct from `B.lastActivityAt` after a later validate call) while `A.rotatedAt` stays `null`; confirm `GET /v1/sessions/{B}` returns the same value.

### Tests for User Story 1 ⚠️ (write FIRST, must FAIL before implementation)

- [X] T002 [P] [US1] [session-manager] Unit test: `domain.Session.RotatedAt` defaults to `nil` and is not required by `Validate()` (nil and non-nil both pass validation) in `internal/session/domain/session_test.go`.
- [X] T003 [P] [US1] [session-manager] Unit test: `SessionRepository.Create` persists `rotated_at` (NULL when unset, the given timestamp when set) and `GetByID`/`GetByTokenHash`/`List`/`RevokeByID` all round-trip the column, in `internal/session/postgres/session_repo_test.go` (Testcontainers-backed, table-driven per existing `TestSessionRepository_*` convention; data-model.md migration `004_sessions_rotated_at`).
- [X] T004 [P] [US1] [session-manager] Unit test: `SessionServiceImpl.Create` rotation-vs-initial stamping in `internal/session/service/session_service_test.go` — `rotatesFromSessionId` absent ⇒ `RotatedAt` nil; present + resolves to a session owned by the **same authenticated client** ⇒ `RotatedAt = CreatedAt`; present but malformed/unknown/**cross-client** ⇒ create still succeeds for the caller's own new session but the stamp is **not** honored (`RotatedAt` nil) (research R5); assert the `session.create` audit event gains `rotated_from_session_id` metadata and the rotation metric label only on a validated rotation create.
- [X] T005 [P] [US1] [session-manager] Unit test: `POST /v1/sessions` accepts optional `rotatesFromSessionId` (valid UUID passed through; malformed UUID ⇒ `400 validation_failed`) in `internal/session/transport/http/handler_test.go`.
- [X] T006 [P] [US1] [session-manager] Unit test: `GetSession` (`getSessionResponse`) and `ListSessions` (`listSessionItem`) both serialize nullable `rotatedAt` (`null` when unset, RFC 3339 string when set) in `internal/session/transport/http/handler_test.go` and `internal/session/transport/http/session_list_handler_test.go` respectively.
- [X] T007 [US1] [session-manager] System test `tests/system/us1_session_rotated_at_test.go` (`//go:build system`): against real session-manager + PostgreSQL, create initial session A, list and confirm `A.rotatedAt == null`; create successor B with `rotatesFromSessionId: A`; list and confirm `B.rotatedAt == B.createdAt` and (after a subsequent validate call advances `lastActivityAt`) `B.rotatedAt != B.lastActivityAt`; confirm `GET /v1/sessions/B` agrees with the list value (FR-001–FR-006; SC-001, SC-006; quickstart.md Scenario 1).

### Implementation for User Story 1

- [X] T008 [US1] [session-manager] Add migration `internal/session/postgres/migrations/004_sessions_rotated_at.up.sql` (`ALTER TABLE sessions ADD COLUMN rotated_at TIMESTAMPTZ;` — nullable, no default, no index) and `004_sessions_rotated_at.down.sql` (`DROP COLUMN rotated_at`), following the `001`–`003` embedded golang-migrate convention (research R2; data-model.md).
- [X] T009 [P] [US1] [session-manager] Add `RotatedAt *time.Time` to `domain.Session` in `internal/session/domain/session.go` (data-model.md; INV-3 — never coerced to an activity/creation/expiry value).
- [X] T010 [US1] [session-manager] Extend `domain.SessionService.Create` in `internal/session/domain/service.go` to accept the rotation signal (e.g. an additional `rotatesFrom uuid.UUID` parameter, `uuid.Nil` = absent) so the interface can express "this create is a rotation successor" (depends on T009).
- [X] T011a [US1] [session-manager] Update `Create`'s `INSERT`/column list and `scanSession`'s `Scan` call in `internal/session/postgres/session_repo.go` to persist/read `rotated_at` (`scanSession` is shared by `GetByID`, `GetByTokenHash`, `List`, and both `RevokeByID` queries) (depends on T008, T009).
- [X] T011b [US1] [session-manager] Update `buildListQuery`'s `SELECT` column list and both `RevokeByID` queries' column lists in `internal/session/postgres/session_repo.go` to include `rotated_at` so `scanSession` can populate it for `List` and `RevokeByID` results — same file as T011a, sequential edits (depends on T011a).
- [X] T012 [US1] [session-manager] Implement rotation-vs-initial stamping in `SessionServiceImpl.Create` (`internal/session/service/session_service.go`): validate `rotatesFromSessionId` UUID form, resolve the referenced session and enforce same-authenticated-client ownership (research R5) before honoring it, set `session.RotatedAt = session.CreatedAt` only when validated, enrich the `session.create` audit event with `rotated_from_session_id` metadata, and add a `rotation` metric label / counter (depends on T010, T011a, T011b).
- [X] T013 [US1] [session-manager] Add optional `rotatesFromSessionId` to `createSessionRequest`, validate its UUID form (`400 validation_failed` per contracts/session-manager-sessions-api.md), and pass it through to `h.sessions.Create` in `internal/session/transport/http/handler.go` (depends on T012).
- [X] T014 [US1] [session-manager] Add nullable `rotatedAt` (`*string`, RFC 3339, mirroring the existing `revokedAt` pattern) to `getSessionResponse` in `internal/session/transport/http/handler.go` (`GetSession`) — same file as T013, sequential (depends on T012).
- [X] T015 [P] [US1] [session-manager] Add the same nullable `rotatedAt` to `listSessionItem` in `internal/session/transport/http/session_list_handler.go` (`ListSessions`) — distinct file from T013/T014, parallel-safe (depends on T012).

**Checkpoint**: User Story 1 is fully functional and independently testable/deployable — session-manager now exposes real `rotatedAt` end-to-end (this is the plan's MVP increment and the hard prerequisite for US2/US3).

---

## Phase 4: User Story 2 - Operator sees accurate latest-rotation time per client (Priority: P1)

**Component**: `[dashboard-api]`

**Goal**: `GET /api/sessions` computes each client group's `latestRotationAt` as `max(rotatedAt)` over that client's sessions (ignoring sessions with no `rotatedAt`), replacing the `max(lastActivityAt)` proxy, with **no response-shape change** (FR-007, FR-008, FR-011; research R4).

**Independent Test**: Seed a client with sessions carrying differing, known `rotatedAt` values (and a latest-activity time that differs from the latest rotation time); call the grouped-sessions read and confirm `group.latestRotationAt == max(rotatedAt)` and differs from `latestActivityAt`, with the response shape unchanged.

**Dependency**: Requires User Story 1 to be deployed first — the BFF reads `rotatedAt` from session-manager's `GET /v1/sessions` (plan Assumption A2).

**Note on shared implementation with User Story 3**: The implementation below (T020) is the **single shared implementation** for both US2 (this story, the populated/mixed case) and US3 (Phase 5, the empty/never-rotated case) per research R4's unified-accumulator design (see plan.md — the BFF aggregation switch is one code change, not two). Per Constitution Principle I, **all** failing tests T020 must satisfy — the US2 case (T016) **and** the US3 case (T017) — are written together below, in this phase, **before** T020 is implemented. Phase 5 (below) therefore contributes only User Story 3's system test (T021); its unit-test coverage is delivered here, ahead of the shared implementation.

### Tests for User Story 2 & 3 ⚠️ (write FIRST, must FAIL before implementation)

- [X] T016 [P] [US2] [dashboard-api] Unit test `internal/dashboard/sessions/group_test.go`: replace the existing proxy assertions (`TestGroupAccumulator_AggregatesMinMax`, `TestGroupAccumulator_SingleSession` — currently asserting `LatestRotationAt == max(lastActivityAt)` per the old R4/A1 comment) with the real semantics: `latestRotationAt == max(rotatedAt)` over sessions that have one, for a group where every session carries a populated, differing `rotatedAt` (research R4; data-model.md AGG-1, AGG-4).
- [X] T017 [P] [US3] [dashboard-api] Unit test `internal/dashboard/sessions/group_test.go`: add a "never-rotated group" case (every session's `RotatedAt` nil ⇒ `LatestRotationAt == ""`, **not** `max(lastActivityAt)`) and a "mixed group" case (some populated, some nil ⇒ max over the populated ones only, nils ignored) (data-model.md AGG-1, AGG-2; FR-009, FR-010).
- [X] T018 [US2] [dashboard-api] System test `tests/system/us2_bff_latest_rotation_test.go` (`//go:build system`): stand up dashboard-api BFF + session-manager + client-admin + client-auditor; seed one client with ≥2 rotation-successor sessions (via `rotatesFromSessionId`) with differing `rotatedAt`, and an activity time that diverges from the rotation time; call `GET /api/sessions` and assert `group.latestRotationAt == max(rotatedAt)`, `latestRotationAt != latestActivityAt`, the response has the same fields/structure as the pre-feature `024-bff-sessions` shape, and **no audit event** is emitted for the read (FR-007, FR-008, FR-011; SC-002, SC-003, SC-004; quickstart.md Scenario 2).

### Implementation for User Story 2 & 3

- [X] T019 [P] [US2] [dashboard-api] Add `RotatedAt *string` (`json:"rotatedAt"`) to `DownstreamSession` in `internal/dashboard/sessions/types.go`, decoding to `nil` when the downstream item omits/nulls it (data-model.md "DownstreamSession — MODIFIED").
- [X] T020 [US2] [dashboard-api] In `internal/dashboard/sessions/group.go`, replace `groupAccumulator`'s proxy line (`LatestRotationAt: a.latestActivity...`) with real tracking: parse each populated `RotatedAt` (RFC 3339), keep the max plus a "seen any rotation" flag, and have `finalize()` set `LatestRotationAt` to that max (RFC 3339) or to `""` when no session in the group carried a `rotatedAt`; leave `latestActivityAt`'s `max(lastActivityAt)` computation untouched and fully independent (research R4; data-model.md AGG-1–AGG-4; depends on T019). This single implementation satisfies both T016 (US2) and T017 (US3).

**Checkpoint**: User Stories 1 AND 2 both work independently — the BFF's rotation column is now sourced from real data for the populated case.

---

## Phase 5: User Story 3 - Graceful handling when sessions have never rotated (Priority: P2)

**Component**: `[dashboard-api]`

**Goal**: A client group whose sessions have no `rotatedAt` reports `latestRotationAt == ""` (present but empty) rather than falling back to the activity proxy; a mixed group takes the max over populated values only (FR-009, FR-010).

**Independent Test**: Seed a client whose sessions were never rotated; call the grouped-sessions read and confirm `latestRotationAt == ""` (not `max(lastActivityAt)`), field still present. Seed a second client with a mix of rotated/never-rotated sessions and confirm the max ignores the empty ones.

**Dependency**: Requires User Story 1 (real `rotatedAt` source) and shares its implementation with User Story 2 (T020 — see the shared-implementation note in Phase 4). No new production code is added in this phase; its unit-test coverage (T017) was already written in Phase 4 alongside T016, before T020 was implemented, per strict TDD. This phase adds only the story's own system test.

### Tests for User Story 3 ⚠️ (unit test T017 already written in Phase 4 — see the shared-implementation note there)

- [X] T021 [US3] [dashboard-api] System test `tests/system/us3_bff_never_rotated_test.go` (`//go:build system`): stand up the same BFF + session-manager + client-admin + client-auditor stack; seed a client whose sessions were all created without `rotatesFromSessionId`; call `GET /api/sessions` and assert that group's `latestRotationAt == ""` (field present, not the activity proxy); seed a second client with a mix of rotated/never-rotated sessions and assert `latestRotationAt == max(rotatedAt over the rotated ones)` (FR-009, FR-010; SC-005; quickstart.md Scenario 3).

### Implementation for User Story 3

*(No new implementation task — delivered by T020 in Phase 4, per research R4's unified accumulator. T017 (Phase 4) and T021 (above) are the failing-first proof that T020's implementation genuinely covers the empty/mixed cases, not just the populated case.)*

**Checkpoint**: All three user stories are independently testable — the dashboard's rotation column is real end-to-end, in every case (populated, empty, mixed).

---

## Phase 6: Production Rotation Path — secret-broker wiring (Complexity Tracking C1 / FR-012)

**Component**: `[secret-broker]`

**Goal**: Implement the plan's justified third-component change (Complexity Tracking C1): the secret-broker's rotation loop passes the outgoing session's id as `rotatesFromSessionId` on every rotation create, so **real production rotations** — not just directly-driven API calls — populate `rotatedAt` (FR-012, SC-006). This phase is **not** required for US1/US2/US3's own independent system tests (each drives rotation directly via the session-manager API), but is required for the feature's end-to-end production claim and is the one item flagged in plan.md's Complexity Tracking table — it must not be silently dropped from delivery.

**Dependency**: Requires User Story 1 complete (the `rotatesFromSessionId` field must exist on session-manager's `POST /v1/sessions` before the broker can pass it).

### Tests (write FIRST, must FAIL before implementation)

- [X] T022 [P] [secret-broker] Unit test `internal/broker/identity/session_rotator_test.go`: extend/add a case asserting `sessionRotator.rotate()` passes the **current (outgoing) session's `SessionID`** as the rotation signal on its `CreateSession` call (verify via a fake `SessionClient` capturing the argument), for every rotation attempt — not just the first.
- [X] T023 [P] [secret-broker] Unit test `internal/broker/client/session/client_test.go`: `Client.CreateSession` marshals a non-empty rotation id into the request body as `rotatesFromSessionId`, and omits the field when the rotation id is empty (covers the initial-create call site in `caller.go`, which must remain unaffected).
- [X] T024 [secret-broker] New system test `tests/system/us_broker_rotation_rotated_at_test.go` (`//go:build system`, following the `broker_helpers_test.go` env setup used by `us2_broker_session_test.go`): configure a bounded short session TTL/rotation-threshold (e.g. 2-3 seconds) so the broker's real rotation loop fires deterministically, and use a generous test timeout (e.g. 30s) to avoid wall-clock flakiness in CI; drive that rotation loop against real session-manager + PostgreSQL, then call session-manager's `GET /v1/sessions` directly and assert the broker-created successor session's `rotatedAt` is populated and reflects the rotation — proving the full production path end-to-end (FR-012, SC-006).

### Implementation

- [X] T025 [secret-broker] Extend the `SessionClient.CreateSession` interface signature in `internal/broker/identity/types.go` to accept the outgoing session id as an additional parameter (empty string / zero value = "not a rotation, this is an initial create") (depends on T022, T023).
- [X] T026 [P] [secret-broker] Update `sessionRotator.rotate()` in `internal/broker/identity/session_rotator.go` to capture `r.session.SessionID` **before** calling `r.client.CreateSession` and pass it as the rotation-signal argument, so every periodic rotation (not just conceptually the first) is correctly attributed (depends on T025).
- [X] T027 [P] [secret-broker] Update `internal/broker/client/session/client.go`: add `RotatesFromSessionID` to `createSessionRequest` (`json:"rotatesFromSessionId,omitempty"`) and thread the new `CreateSession` parameter into it (depends on T025; distinct file from T026, parallel-safe).
- [X] T028 [secret-broker] Update the initial-session-creation call site in `internal/broker/identity/caller.go` (`NewCallerIdentitySource`'s startup `client.CreateSession` call) to pass the empty/zero rotation-id value explicitly, confirming the broker's very first session for a client is never mis-stamped as a rotation (depends on T025).

**Checkpoint**: The secret-broker's live rotation loop now feeds real rotations into `rotatedAt`, closing the gap the plan's Complexity Tracking C1 justified. FR-012's "verifiable end-to-end" claim is now provable from the actual production trigger, not only from direct API calls.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Formatting, linting, full quickstart validation, and the constitution's mandatory gates.

- [X] T029 [P] Run `make fmt` and `make lint` across all touched packages (`internal/session/**`, `internal/dashboard/sessions/**`, `internal/broker/**`, `tests/system/**`).
- [X] T030 Manually run quickstart.md Scenarios 1, 2, and 3 end-to-end against a running stack (session-manager + PostgreSQL + dashboard-api + client-admin + client-auditor) and confirm every "Pass" criterion.
- [X] T031 [P] Confirm whether `README.md`'s "Ephemeral Session Rotation" section (mermaid sequence diagram) depicts the rotation swap without mentioning the new `rotatesFromSessionId` stamping mechanism; if it does, update it to reflect the new stamping mechanism; document the outcome (updated, or confirmed no change needed) either way.
- [X] T032 Run the full constitution gate suite from the repo root: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`, `make build` (constitution §Delivery Workflow & Quality Gates; quickstart.md "Automated gates").

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Empty — no shared blocking infra beyond US1 itself (see the note in Phase 2).
- **User Story 1 (Phase 3)**: Depends on Setup only. **Hard prerequisite for Phase 4 and Phase 5** (plan Assumption A2 — session-manager ships before the BFF switch).
- **User Story 2 (Phase 4)**: Depends on Phase 3 (US1) being complete and deployed.
- **User Story 3 (Phase 5)**: Depends on Phase 3 (US1); **shares its implementation task (T020) with Phase 4 (US2)** — see the shared-implementation note in Phase 4. Its unit test (T017) is written alongside T016 in Phase 4, before T020 lands; only its system test (T021) remains in this phase.
- **Phase 6 (secret-broker / C1)**: Depends on Phase 3 (US1) — the broker cannot pass `rotatesFromSessionId` until session-manager accepts it. Independent of Phase 4/5 (does not touch dashboard-api code); can run in parallel with Phase 4/5 once Phase 3 is done.
- **Polish (Phase 7)**: Depends on Phases 3–6 all being complete.

### User Story Dependencies

- **US1 (P1)**: No dependency on other stories. MVP / must-ship-first increment.
- **US2 (P1)**: Depends on US1 (real `rotatedAt` must exist downstream). No dependency on US3.
- **US3 (P2)**: Depends on US1; shares group.go implementation with US2 (T020) — see the shared-implementation note in Phase 4. Functionally, US3's guarantees are proven by tests only (T017, T021), since T020 is written once to satisfy both stories' acceptance criteria simultaneously.
- **C1 / secret-broker (Phase 6)**: Depends on US1 only. Does not depend on US2/US3 and does not block them (different service, disjoint files).

### Explicit dependency chain relevant to migration ordering

The `004_sessions_rotated_at` migration (T008) MUST land before any task that assumes the `rotated_at` column exists:

```text
T008 (migration) ─┬─> T011a (repo SQL: Create + scanSession) ─> T011b (repo SQL: List/RevokeByID column lists) ─┐
                   │                                                                                              │
T009 (domain field)┘─> T010 (service interface) ─────────────────────────────────────────────────────────────────┴─> T012 (service stamping) ─> T013/T014/T015 (transport)
```

T003 (repo unit test) and T007 (US1 system test) both require T008 to have run (via the session-manager's startup migration path) before they can pass.

### Secret-broker sequencing relevant to the session-manager API dependency

```text
T013 (session-manager accepts rotatesFromSessionId) ─> T025 (broker SessionClient interface)
                                                          ─> T026 (rotator passes outgoing session id)
                                                          ─> T027 (broker HTTP client marshals field)
                                                          ─> T028 (initial-create call site unaffected)
```

### Within Each User Story

- Tests are written and MUST FAIL before implementation (T002–T007 before T008–T015; T016 + T017 before T020; T022–T024 before T025–T028).
- Migration → domain field → service/repository seam → service logic → transport (US1).
- Types (decode seam) → accumulator logic (US2/US3).
- Client interface → rotator call site → HTTP client marshaling → other call sites (C1).

### Parallel Opportunities

- Setup: T001 only (trivial).
- US1 tests: T002, T003, T004, T005, T006 in parallel (distinct files); T007 is a separate system-test file, also parallel-safe with the unit tests but must run after they exist.
- US1 impl: T009 parallel with nothing yet (T008 is prerequisite for T011a only); T011a sequential after T008+T009; T011b sequential after T011a (same file); T012 sequential after T010+T011a+T011b; T013/T014 sequential (same file, `handler.go`); T015 parallel with T013/T014 (different file, `session_list_handler.go`).
- US2/US3 tests: T016 and T017 in parallel (same file, different test functions — coordinate to avoid merge conflicts, but no logical dependency between them); T018 (US2 system test) is a separate file, parallel-safe with the unit tests but must run after they exist.
- US2/US3 impl: T019 alone, then T020 (single shared task for US2+US3).
- C1 tests: T022, T023 in parallel (distinct files); T024 depends on both existing.
- C1 impl: T026 and T027 in parallel (distinct files) once T025 lands; T028 can run alongside T026/T027 (distinct call site, same file family as T025 but no line-level overlap).
- Phase 6 (C1) as a whole can run in parallel with Phase 4/5 (US2/US3) — different service, disjoint files — once Phase 3 (US1) is done.
- Polish: T029, T031 in parallel; T030 and T032 are sequential validation gates run last.

---

## Parallel Example: User Story 1

```bash
# Launch all US1 tests together (distinct files, write-first):
Task: "Unit test domain.Session.RotatedAt in internal/session/domain/session_test.go"
Task: "Unit test SessionRepository rotated_at round-trip in internal/session/postgres/session_repo_test.go"
Task: "Unit test SessionServiceImpl.Create rotation stamping in internal/session/service/session_service_test.go"
Task: "Unit test POST /v1/sessions rotatesFromSessionId in internal/session/transport/http/handler_test.go"
Task: "Unit test rotatedAt in get/list responses in internal/session/transport/http/{handler,session_list_handler}_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (Setup).
2. Complete Phase 3 (US1) — session-manager exposes real `rotatedAt`.
3. **STOP and VALIDATE**: run `tests/system/us1_session_rotated_at_test.go`; confirm rotation vs. never-rotated behavior independently of the BFF.
4. Deploy session-manager (a) per plan Assumption A2 before starting US2.

### Incremental Delivery

1. Setup → US1 (MVP: session-manager real rotation data).
2. US1 deployed → US2 (BFF sources real `latestRotationAt`) → test independently → demo.
3. US3's unit test written alongside US2's in Phase 4 (shared implementation, T020) → validate the empty/mixed cases independently; US3's system test (T021) follows in Phase 5.
4. Phase 6 (secret-broker / C1) in parallel with or after US2/US3 — closes the production-path gap (FR-012) without blocking the BFF stories.
5. Phase 7 (Polish) — full gate suite, quickstart validation, README check.

### Parallel Team Strategy

After Phase 3 (US1) ships: Developer A takes US2+US3 (`internal/dashboard/sessions/**`, shared `group.go` change satisfying both), Developer B takes Phase 6 (`internal/broker/**`, the C1 justified complexity). Both depend only on US1, not on each other.

---

## Notes

- [P] = different files, no dependency on incomplete tasks.
- [Story] maps each task to US1/US2/US3 for traceability; Phase 6 (C1) tasks carry no story label because they serve a plan-level Complexity Tracking justification (FR-012) rather than one of the three spec-level user stories — see Phase 6's Goal for why this is still mandatory delivery, not optional polish.
- **Every task carries a `[component]` tag** (`[session-manager]`, `[dashboard-api]`, `[secret-broker]`) — no task spans more than one component/service boundary.
- Migration-before-column-use ordering: T008 before T011a/T011b/T003/T007 (see "Explicit dependency chain" above).
- Cross-story shared implementation: T020 is written once and must satisfy both T016 (US2) and T017 (US3) — write T016, T017, and T018 before touching `group.go`'s production code.
- Verify tests fail before implementing; commit after each task or logical group.
