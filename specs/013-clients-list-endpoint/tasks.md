# Tasks: Paginated, Filterable Client List

**Input**: Design documents from `specs/013-clients-list-endpoint/`

**Prerequisites**: plan.md (required), spec.md, research.md, data-model.md, contracts/list-clients.md, quickstart.md

**Tests**: REQUIRED. The project constitution mandates Test-First Delivery (unit tests before
production code) and ≥1 end-to-end system test per user story. Test tasks are therefore
included and ordered before their implementation tasks.

**Organization**: Tasks are grouped by user story (US1 P1, US2 P2, US3 P3) so each story is
independently implementable and testable.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 / US2 / US3 (omitted for Setup, Foundational, Polish)
- All paths are repo-relative to `/Users/eliran.bivas/projects/personal/agentkeeper--013-clients-list-endpoint`

## Path Conventions

Single Go module (`github.com/bivas/agentkeeper`), `client-admin` layered layout:
`internal/admin/{domain,service,postgres,transport/http}`, system tests in `tests/system/`.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm baseline before additive work.

- [X] T001 Confirm branch `013-clients-list-endpoint` baseline builds and no new external Go dependencies are required (cursor codec uses stdlib `encoding/base64`+`encoding/json`); run `make build` from repo root and record green baseline.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Types, interface signatures, migration, route, and compiling stubs that EVERY user story depends on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T002 [P] Add keyset index migration `internal/admin/postgres/migrations/002_add_clients_list_index.up.sql` (`CREATE INDEX idx_clients_created_at_id ON clients (created_at, id);`) and `internal/admin/postgres/migrations/002_add_clients_list_index.down.sql` (`DROP INDEX IF EXISTS idx_clients_created_at_id;`).
- [X] T003 Add pagination domain value types `ListClientsQuery`, `ClientCursor`, `ClientPage` (per data-model.md) in `internal/admin/domain/repository.go`.
- [X] T004 Add `List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)` to the `ClientRepository` interface in `internal/admin/domain/repository.go` and to the `ClientService` interface in `internal/admin/domain/service.go` (depends on T003).
- [X] T005 Add compiling stubs (return a not-implemented `domain.ErrInfrastructure`) for `ClientRepository.List` in `internal/admin/postgres/client_repo.go` and a forwarding `clientService.List` (NO audit emission, mirrors `Get`) in `internal/admin/service/client_service.go` (depends on T004).
- [X] T006 Add `List` to `mockClientService` in `internal/admin/transport/http/mock_test.go` so the transport test package compiles (depends on T004).
- [X] T007 Register route `r.Get("/clients", handler.ListClients)` ABOVE `r.Get("/clients/{clientId}", ...)` in `internal/admin/transport/http/routes.go` and add a `ListClients` handler stub (writes 501/empty) in `internal/admin/transport/http/handler.go` (depends on T004).

**Checkpoint**: Package compiles with stubs; per-story TDD can begin (tests can fail meaningfully).

---

## Phase 3: User Story 1 - Enumerate clients for the operator dashboard (Priority: P1) 🎯 MVP

**Goal**: `GET /v1/clients` returns a bounded, stably-ordered page of clients (full profile shape) plus a `nextCursor`; cursor and offset paging both work; empty/last pages and malformed pagination behave per spec.

**Independent Test**: Seed > pageSize clients, call with no filters, walk `nextCursor` across pages, assert every client appears exactly once with the fetch-by-id shape and the cursor is empty on the last page.

### Tests for User Story 1 (write FIRST; ensure they FAIL before implementation) ⚠️

- [ ] T008 [P] [US1] Unit tests for the cursor codec (round-trip `encode→decode`, and decode errors for empty/invalid-base64/invalid-JSON/missing-field/bad-timestamp/bad-uuid) in `internal/admin/transport/http/cursor_test.go`.
- [ ] T009 [P] [US1] Handler unit tests for `ListClients` in `internal/admin/transport/http/handler_test.go`: default pageSize=50, item shape equals `clientProfileResponse`, `nextCursor` present when more rows / empty on last page, a well-formed `cursor` whose position is past the end → 200 with empty `clients` and no `nextCursor` (stale-but-valid cursor, NOT an error), offset mode, oversized `pageSize` capped to 200 (200 OK), and 400 for unparseable `cursor`, non-integer/`<1` `pageSize`, non-integer/`<0` `offset`, and `cursor`+`offset` both supplied (use `mockClientService.List`).
- [ ] T010 [P] [US1] Repository system tests (`//go:build system`) for `ClientRepository.List` in `internal/admin/postgres/client_repo_test.go`: keyset paging across multiple pages with no gaps/duplicates, `pageSize+1` next-cursor detection, offset paging, `(created_at, id)` ordering, batched roles/pathRules assembly per item, a well-formed cursor positioned past the last row returns an **empty page** with a nil `NextCursor` (no error), and a **bounded-work assertion** that the keyset path scans at most `pageSize+1` client rows per page (independent of total client count, SC-005).
- [ ] T011 [P] [US1] End-to-end system test (`//go:build system`) in `tests/system/us1_list_clients_test.go`: seed > pageSize clients (some with roles/path rules), walk `nextCursor` to exhaustion asserting each client appears once and each item matches the fetch-by-id body, and assert empty `nextCursor` on the final page.

### Implementation for User Story 1

- [ ] T012 [US1] Implement the opaque cursor codec `encodeCursor(domain.ClientCursor) string` and `decodeCursor(string) (domain.ClientCursor, error)` (base64url of `{"c","i"}` JSON, full validation) in `internal/admin/transport/http/cursor.go` (makes T008 pass).
- [ ] T013a [US1] Implement the **paged client query** in `ClientRepository.List` (`internal/admin/postgres/client_repo.go`): `ORDER BY created_at, id`; keyset predicate `(created_at,id) > ($c,$i)` in cursor mode; `LIMIT pageSize+1` (drop the extra row and derive `NextCursor` from the `pageSize`-th row) with `OFFSET` in offset mode; build with empty status/name filters for now; wrap the query in `inst.observe`; wrap DB errors with `domain.ErrInfrastructure`. Returns the page of client rows (roles/path rules attached by T013b) and reads at most `pageSize+1` rows (SC-005). (makes the paging/ordering/`pageSize+1`/empty-page/bounded-work assertions of T010 pass).
- [ ] T013b [US1] Implement **batched profile loading** in `ClientRepository.List` (`internal/admin/postgres/client_repo.go`), depends on T013a: load roles and path rules for the page's client IDs via `client_id = ANY($ids)` (2 batched queries, never N+1), group in memory by `client_id`, and assemble one `ClientProfile` per row into `[]ClientProfile`; wrap each query in `inst.observe`; wrap DB errors with `domain.ErrInfrastructure` (makes the batched roles/pathRules assembly assertions of T010 pass).
- [ ] T014 [US1] Implement the `ListClients` handler in `internal/admin/transport/http/handler.go`: parse `pageSize` (default 50 / cap 200 / 400 on malformed), `cursor`/`offset` (mutual exclusion, decode via T012, 400 on malformed), build `domain.ListClientsQuery`, call `h.clients.List`, map to `listClientsResponse{ Clients []clientProfileResponse `json:"clients"`; NextCursor string `json:"nextCursor,omitempty"` }`, and return 200 with empty `clients` when none match (makes T009, T011 pass).

**Checkpoint**: US1 fully functional and independently testable — the dashboard can enumerate clients via cursor/offset. MVP complete.

---

## Phase 4: User Story 2 - Filter clients by status (Priority: P2)

**Goal**: Callers can restrict the list to one or more lifecycle statuses (`active`, `suspended`, `deleted`) with OR semantics; invalid status values are rejected.

**Independent Test**: Seed clients across statuses; request a single status and then multiple statuses; assert only matching clients are returned and the union is correct.

### Tests for User Story 2 (write FIRST; ensure they FAIL) ⚠️

- [ ] T015 [P] [US2] Handler unit tests in `internal/admin/transport/http/handler_test.go`: repeated `?status=active&status=suspended` parsed into `Statuses`, invalid `status` value → 400 `validation_failed`, absent `status` → no constraint.
- [ ] T016 [P] [US2] Repository system test (`//go:build system`) in `internal/admin/postgres/client_repo_test.go`: single-status filter returns only that status; multi-status returns the union; an **absent status filter returns clients of all statuses, including `deleted`** (FR-005 default); combined with paging stays consistent.
- [ ] T017 [P] [US2] End-to-end system test (`//go:build system`) in `tests/system/us2_list_clients_status_test.go`: seed clients in different statuses, filter by one status then by multiple, assert only matching clients returned (SC-002).

### Implementation for User Story 2

- [ ] T018 [US2] Add `status` parsing to `ListClients` in `internal/admin/transport/http/handler.go`: read repeated `r.URL.Query()["status"]`, validate each via `domain.IsValidClientStatus`, populate `ListClientsQuery.Statuses`, 400 on invalid (depends on T014).
- [ ] T019 [US2] Extend `ClientRepository.List` in `internal/admin/postgres/client_repo.go` to add `status = ANY($n)` to the WHERE clause when `q.Statuses` is non-empty (depends on T013a).

**Checkpoint**: US1 + US2 both work independently.

---

## Phase 5: User Story 3 - Search clients by name (Priority: P3)

**Goal**: Callers can narrow the list by a case-insensitive substring of the display name, combinable with the status filter.

**Independent Test**: Seed clients with distinct display names; request with a substring (alone and combined with a status); assert only display names containing the substring are returned.

### Tests for User Story 3 (write FIRST; ensure they FAIL) ⚠️

- [ ] T020 [P] [US3] Handler unit tests in `internal/admin/transport/http/handler_test.go`: `name` populates `NameQuery`; empty/absent `name` → no name constraint.
- [ ] T021 [P] [US3] Repository system test (`//go:build system`) in `internal/admin/postgres/client_repo_test.go`: case-insensitive substring match on `display_name`, LIKE metacharacters (`%`, `_`) treated literally, and `name` combined with a status filter (SC-003).
- [ ] T022 [P] [US3] End-to-end system test (`//go:build system`) in `tests/system/us3_list_clients_search_test.go`: seed varied display names, search by substring alone and combined with status, assert exact matches only.

### Implementation for User Story 3

- [ ] T023 [US3] Add `name` parsing to `ListClients` in `internal/admin/transport/http/handler.go` (populate `ListClientsQuery.NameQuery`; empty stays empty) (depends on T014).
- [ ] T024 [US3] Extend `ClientRepository.List` in `internal/admin/postgres/client_repo.go` to add escaped `display_name ILIKE '%'||$n||'%'` (escape `%`,`_`,`\`) when `q.NameQuery != ""` (depends on T013a).

**Checkpoint**: All three user stories independently functional.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Validation gates and documentation.

- [ ] T025 [P] If a route catalog doc exists (e.g. under `docs/`), update it to include the new `GET /v1/clients` endpoint. If no route catalog doc exists, **skip this task and note the skip in the PR description** (do not create a new doc solely for this task).
- [ ] T026 Run quickstart.md validation and the full constitution gate: `make fmt && make lint && make test && make test-system && make vulncheck` — all must pass.
- [ ] T027 [P] Confirm the new repository query emits an OTel span + `admin_db_query_duration_seconds` sample via `inst.observe` (FR-010 observability), and that no audit event is emitted on the read path (FR-009).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: after Setup; BLOCKS all user stories. Internal order: T002 [P]; T003 → T004 → {T005, T006, T007}.
- **User Stories (Phase 3–5)**: all depend on Foundational completion.
  - US1 (P1) has no dependency on US2/US3.
  - US2 (P2) and US3 (P3) extend US1's `handler.go` + `client_repo.go` (their repo extensions depend on T013a; their handler parsing depends on T014). US2 and US3 are logically independent of each other but edit the same two files, so run them sequentially (US2 then US3) to avoid edit conflicts.
- **Polish (Phase 6)**: after all targeted stories complete.

### Within Each User Story

- Tests (T008–T011 / T015–T017 / T020–T022) are written and MUST FAIL before implementation.
- Repository before handler wiring where the e2e test depends on both.
- Story complete (its tests green) before moving to the next priority.

### Parallel Opportunities

- T002 runs parallel to T003 (different files).
- Within US1: T008, T009, T010, T011 are all `[P]` (distinct files) and can be authored together.
- Within US2: T015, T016, T017 are `[P]`. Within US3: T020, T021, T022 are `[P]`.
- T012 (cursor.go) is `[P]` to T013a (client_repo.go) within US1; T013b builds on T013a (same file → sequential, not `[P]`).
- Across stories: US2 and US3 are NOT `[P]` (shared `handler.go`/`client_repo.go`).

---

## Parallel Example: User Story 1

```bash
# Author all US1 tests together (they must fail first):
Task: "Cursor codec unit tests in internal/admin/transport/http/cursor_test.go"
Task: "ListClients handler unit tests in internal/admin/transport/http/handler_test.go"
Task: "ClientRepository.List system tests in internal/admin/postgres/client_repo_test.go"
Task: "US1 e2e system test in tests/system/us1_list_clients_test.go"

# Then implement the codec and the paged repo query in parallel (different files):
Task: "Implement cursor codec in internal/admin/transport/http/cursor.go"                 # T012
Task: "Implement paged client query (T013a) in internal/admin/postgres/client_repo.go"

# Then batched profile loading builds on T013a (same file → sequential):
Task: "Implement batched roles/path-rule loading (T013b) in internal/admin/postgres/client_repo.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Phase 1 Setup → Phase 2 Foundational (CRITICAL, blocks all stories).
2. Phase 3 US1: write failing tests → implement codec, repo query, handler.
3. **STOP & VALIDATE**: enumerate-and-paginate works end-to-end. Deploy/demo as MVP.

### Incremental Delivery

1. Foundation ready → US1 (MVP, list + pagination) → test → demo.
2. US2 (status filter) → test → demo.
3. US3 (name search) → test → demo.
4. Polish: full validation gate (`make fmt lint test test-system vulncheck`) + quickstart.

---

## Notes

- `[P]` = different files, no dependency on an incomplete task.
- `[Story]` label maps each task to its user story for traceability.
- Verify tests fail before implementing (constitution: Test-First Delivery).
- The read path emits NO audit events (FR-009); `clientService.List` mirrors `Get`.
- No new external Go dependencies; no `cmd/client-admin/main.go` wiring changes (new method reached through the already-wired `clientService`).
- Commit after each task or logical group; stay on branch `013-clients-list-endpoint`.
