# Tasks: Filterable Session List

**Input**: Design documents from `/specs/014-sessions-list-endpoint/`

**Prerequisites**: plan.md (required), spec.md (required for user stories),
research.md, data-model.md, contracts/session-list-api.md, quickstart.md

**Tests**: Tests are **REQUIRED** (Constitution §I Test-First Delivery). Every
user story includes unit tests written first (and failing) and at least one
Testcontainers-based system test.

**Organization**: Tasks are grouped by user story. Stories are ordered US1 (P1)
→ US2 (P1) → US3 (P2). US1 delivers the working endpoint (MVP); US2 and US3 add
dedicated verification and, for US3, the client/status filter parsing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 / US2 / US3 (user story phases only)
- Every task includes an exact file path.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Add the PostgreSQL index that supports the default ordering and the
keyset predicate (data-model.md §"PostgreSQL Schema Change"; research.md R6).

- [ ] T001 Create up-migration `CREATE INDEX idx_sessions_client_created ON sessions (client_id, created_at DESC, id);` in `internal/session/postgres/migrations/003_sessions_list_index.up.sql`
- [ ] T002 [P] Create down-migration `DROP INDEX IF EXISTS idx_sessions_client_created;` in `internal/session/postgres/migrations/003_sessions_list_index.down.sql`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Define the domain value types, validation, and interface
extensions that every user story depends on, and update existing test mocks so
the `service` and `transport/http` packages keep compiling once the interfaces
gain `List`.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T003 [P] Write unit tests for `SessionFilter.Validate()` — required `start`/`end` (FR-002), `end >= start`, window ≤ 7 days (FR-003), valid statuses (FR-005), `limit` within 1–200 (R7), aggregated field errors — in `internal/session/domain/session_list_test.go`
- [ ] T004 Implement list constants (`DefaultPageSize=50`, `MaxPageSize=200`, `MaxListWindow=7*24h`), `SessionFilter`, `SessionCursor`, `SessionPage` types, and `SessionFilter.Validate()` per data-model.md in `internal/session/domain/session_list.go`
- [ ] T005 [P] Add `List(ctx context.Context, filter SessionFilter) (*SessionPage, error)` to the `SessionRepository` interface in `internal/session/domain/repository.go`
- [ ] T006 [P] Add `List(ctx context.Context, filter SessionFilter) (*SessionPage, error)` to the `SessionService` interface in `internal/session/domain/service.go`
- [ ] T007 [P] Add a `List` method to `mockSessionRepo` (configurable return page/error) so the service test suite compiles, in `internal/session/service/session_service_test.go`
- [ ] T008 [P] Add a `List` method to `mockSessionService` (configurable return page/error) so the handler test suite compiles, in `internal/session/transport/http/mock_test.go`

**Checkpoint**: Domain types, interfaces, and mocks ready. Per-story work can begin. (The real repository/service/handler implementations land in US1; the `cmd/session-manager` build goes green at the end of Phase 3.)

---

## Phase 3: US1 — Enumerate Sessions with Cursor Pagination (Priority: P1) 🎯 MVP

**Goal**: `GET /v1/sessions` returns a bounded, time-windowed page of sessions
in stable default order with an opaque next-page cursor; following the cursor
walks every session exactly once.

**Independent Test**: Seed more sessions than one page within a valid window →
request the list → follow `nextCursor` across pages → every seeded session
appears exactly once and the final page returns an empty cursor (SC-001).

### Tests for US1 (write first, ensure they FAIL) ⚠️

- [ ] T009 [P] [US1] Write cursor codec tests — encode→decode round-trip preserves `(ClientID, CreatedAt, ID)`; non-base64, non-JSON, and wrong-shape inputs return an error (FR-011) — in `internal/session/transport/http/cursor_test.go`
- [ ] T010 [P] [US1] Write repository `List` tests with Testcontainers PostgreSQL — window bound on `created_at`; default ordering; keyset paging across multiple pages with no gaps or duplicates; `limit+1` detection sets/omits next cursor; empty result returns empty page; **bounded per-page cost (SC-005): seed many more rows than `limit`, assert each returned page holds at most `limit` rows (i.e. at most `limit+1` rows are fetched) independent of total dataset size, and (optionally) assert via `EXPLAIN` that the query uses `idx_sessions_client_created` (index scan, no Seq Scan / no Sort step)** — in `internal/session/postgres/session_list_repo_test.go`
- [ ] T011 [P] [US1] Write service `List` unit tests with `mockSessionRepo` — filter passed through unchanged; repo error surfaced; `session_list_total`/duration recorded; success path returns the repo page — in `internal/session/service/session_list_service_test.go`
- [ ] T012 [P] [US1] Write handler tests with `mockSessionService` — valid window → 200 with `sessions` + `nextCursor`; missing `start`/`end` → 400; window > 7d → 400; malformed `cursor` → 400; no matches → 200 `{sessions:[],nextCursor:""}` — in `internal/session/transport/http/session_list_handler_test.go`

### Implementation for US1

- [ ] T013 [US1] Implement opaque cursor `encodeCursor(*domain.SessionCursor) string` and `decodeCursor(string) (*domain.SessionCursor, error)` (base64url JSON `{c,t,i}`) in `internal/session/transport/http/cursor.go`
- [ ] T014 [US1] Implement `SessionRepository.List` — dynamic parameterized query: required `created_at` window, optional `client_id =` and `status = ANY($::text[])` clauses, keyset predicate when cursor present, `ORDER BY client_id ASC, created_at DESC, id ASC`, `LIMIT filter.Limit+1`; reuse `scanSession`; build `SessionPage` with `NextCursor` from the last kept row; wrap via `inst.observe(..., "SELECT", "sessions", ...)` — in `internal/session/postgres/session_repo.go`
- [ ] T015 [US1] Implement `SessionServiceImpl.List` — start `session.list` span with attributes, delegate to repo, record `session_list_total{result}` + `session_list_duration_seconds`, log `session.list.success`/`failed`; register the two metrics in `NewSessionService` — in `internal/session/service/session_service.go`
- [ ] T016 [US1] Implement `ListSessions` handler + request/response DTOs — parse `start`/`end` (RFC3339), `limit` (default 50), `cursor` (decode); build `SessionFilter` (ClientID/Statuses empty for US1); on `Validate()` error → `writeServiceError`; call `sessions.List`; map page to camelCase items + encode `nextCursor` (empty string when nil) — in `internal/session/transport/http/session_list_handler.go`
- [ ] T017 [US1] Register `r.Get("/sessions", handler.ListSessions)` under `/v1` (before the `/sessions/{sessionId}` route is irrelevant — distinct method/exact path) in `internal/session/transport/http/routes.go`
- [ ] T018 [US1] Add system-test helpers `seedSession(t, clientID, status, createdAt)` (direct `pool` insert) and `listSessions(t, query)` / `listSessionsRaw` in `tests/system/session_helpers_test.go`
- [ ] T019 [US1] Write US1 system test — seed > 1 page of sessions in a window, page through via `nextCursor`, assert every session appears exactly once and the last page has an empty cursor (SC-001) — in `tests/system/us7_session_list_pagination_test.go`

**Checkpoint**: Endpoint live and paginating; `make build` and `make test-system -run US7` green. US1 independently demoable.

---

## Phase 4: US2 — Default Client-Grouped Ordering (Priority: P1)

**Goal**: Verify the default order groups by `client_id ASC` then
`created_at DESC` (tiebreak `id ASC`) and stays stable across page boundaries.

**Independent Test**: Seed sessions for multiple clients with varying creation
times (including a `created_at` tie) → list → assert client-grouped,
newest-first order, consistent across pages (SC-002).

> The default ordering is implemented in US1 (T014) because stable cursor
> pagination depends on it (FR-007 ↔ FR-008 are coupled). US2 therefore adds
> dedicated ordering coverage rather than new ordering code.

### Tests for US2 (write first, ensure they FAIL) ⚠️

- [ ] T020 [P] [US2] Add repository ordering tests — multi-client dataset returns `client_id ASC, created_at DESC`; two sessions with equal `(client_id, created_at)` are ordered by `id ASC` deterministically — in `internal/session/postgres/session_list_repo_test.go`

### Implementation / Verification for US2

- [ ] T021 [US2] Write US2 system test — multi-client seed (with a created_at tie), page through with a small `limit`, assert grouping + within-group newest-first ordering holds across page boundaries (SC-002) — in `tests/system/us8_session_list_grouping_test.go`

**Checkpoint**: Ordering proven stable across pages for the grouped-by-client view.

---

## Phase 5: US3 — Filter by Client and/or Status (Priority: P2)

**Goal**: Narrow results to a single `client_id` and/or one or more statuses,
combined with the mandatory time range.

**Independent Test**: Seed sessions across clients and statuses → apply
`client_id` and `status` (multi) filters → only matching sessions returned;
combined with the window → all constraints applied (SC-004); missing/oversized
range → 400 (SC-003).

> The repository's optional `client_id` and `status = ANY(...)` clauses are
> implemented in US1 (T014) as part of the one cohesive query builder (§II —
> not fragmenting a single SQL function). US3 wires the handler-side parsing of
> these parameters and adds the filter-specific coverage.

### Tests for US3 (write first, ensure they FAIL) ⚠️

- [ ] T022 [P] [US3] Add repository filter tests with Testcontainers — single `client_id` filter; single and multi `status` filter (matches ANY); combined client+status+window — in `internal/session/postgres/session_list_repo_test.go`
- [ ] T023 [P] [US3] Add handler param tests — invalid `client_id` UUID → 400; unknown `status` value → 400; repeated `status` parsed into multiple values; combined filters produce the expected `SessionFilter` — in `internal/session/transport/http/session_list_handler_test.go`

### Implementation for US3

- [ ] T024 [US3] Extend `ListSessions` to parse optional `client_id` (UUID → `filter.ClientID`) and repeated `status` query values (validate each → `filter.Statuses`) before `Validate()` — in `internal/session/transport/http/session_list_handler.go`
- [ ] T025 [US3] Write US3 system test — seed across clients/statuses; assert client-only, status-only (multi), and combined filters return only matching sessions; assert missing range and > 7-day range → 400 with no data (SC-003/SC-004) — in `tests/system/us9_session_list_filter_test.go`

**Checkpoint**: All three stories independently verified; full filter matrix covered.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Final quality gates and traceability.

- [ ] T026 [P] Append a concrete, checked FR/SC traceability list to `specs/014-sessions-list-endpoint/quickstart.md` — one checkbox per FR-001…FR-011 and SC-001…SC-005, each marked covered with the asserting test(s)/section (and any gap explicitly called out) — then run the `quickstart.md` manual smoke checks
- [ ] T027 Run and green all gates: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`, `make build`
- [ ] T028 [P] Update session-manager endpoint documentation (route list / README or `docs/`) to include `GET /v1/sessions` if such a list exists

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies — start immediately.
- **Foundational (Phase 2)**: independent of Phase 1; **blocks all user stories**. T004 depends on T003 (tests first). T007/T008 depend on T004–T006 (mocks reference the new types/method).
- **US1 (Phase 3)**: depends on Foundational. Tests T009–T012 before impl T013–T019. T014 depends on T004 (types) + T005 (interface). T015 depends on T014 + T006. T016 depends on T013 (cursor) + T015 (service). T017 depends on T016. T018 before T019. The `cmd/session-manager` build is red between T006 and T014/T015 (real impls) — expected TDD red window; green at end of US1.
- **US2 (Phase 4)**: depends on US1 (ordering implemented in T014; helpers in T018). T020 before T021.
- **US3 (Phase 5)**: depends on US1 (repo clauses in T014; handler in T016; helpers in T018). T022/T023 before T024; T024 before T025.
- **Polish (Phase 6)**: depends on US1–US3 complete.

> **Build state (interface extension — T005/T006):** Adding `List` to the
> `SessionRepository` / `SessionService` interfaces in Foundational makes the
> `postgres`, `service`, and `transport/http` packages reference a method whose
> real implementations only land in US1 (T013–T016), so `cmd/session-manager`
> is intentionally compile-red across that window. This is an **accepted TDD red
> state** that goes green at the end of Phase 3 (see the US1 dependency note
> above). If a green build is required throughout (e.g. for CI bisectability),
> adding minimal `List` stubs (returning a not-implemented error) on the
> concrete repository/service in Foundational — alongside the test mocks
> (T007/T008) — is an accepted alternative.

### Story Independence

- **US1** is a self-contained MVP: a working, paginated, time-windowed endpoint.
- **US2** is verification-only (ordering is intrinsic to US1's stable pagination) — documented above.
- **US3** adds genuine handler implementation (client/status parsing) on top of US1's repo capability, plus its own tests.

### Parallel Opportunities

- T001 / T002 in parallel.
- Foundational: T005 / T006 / T007 / T008 in parallel after T004; T003 in parallel with T001/T002.
- US1 tests T009 / T010 / T011 / T012 in parallel (distinct files) before implementation.
- US3 tests T022 / T023 in parallel.

---

## Parallel Example: US1 Tests

```bash
# Write all four US1 test suites first (different files, no interdependency):
Task: "Cursor codec tests in internal/session/transport/http/cursor_test.go"
Task: "Repo List tests in internal/session/postgres/session_list_repo_test.go"
Task: "Service List tests in internal/session/service/session_list_service_test.go"
Task: "Handler tests in internal/session/transport/http/session_list_handler_test.go"
```

---

## Implementation Strategy

### MVP First (US1)

1. Phase 1 (index) + Phase 2 (domain/interfaces/mocks).
2. Phase 3 US1 — TDD: cursor/repo/service/handler tests → implementations → route → system test.
3. **STOP & VALIDATE**: page through a seeded dataset; confirm exactly-once coverage and empty terminal cursor. Demo the endpoint.

### Incremental Delivery

1. US1 → working endpoint (window + pagination + ordering + filter capability).
2. US2 → ordering stability proven across pages.
3. US3 → client/status filter parsing + full filter matrix.
4. Polish → all constitution gates green.

---

## Notes

- `[P]` = different files, no dependency on an incomplete task.
- Tests precede implementation within every story (Constitution §I).
- Token hash is never serialized by the list endpoint.
- Verify each test FAILS before writing its implementation.
- Commit after each task or logical group (auto-commit hook handles this within the worktree).
