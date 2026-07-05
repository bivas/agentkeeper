# Tasks: Operator Dashboard BFF — Sessions Endpoints

**Input**: Design documents from `/specs/024-bff-sessions/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Test tasks ARE included. The project constitution (Principle I — Test-First Delivery) mandates TDD with unit tests before production code and **one Testcontainers system test per user story**; the spec/plan/research (R10) and quickstart explicitly request them.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing. Both user stories are **P1**; US1 (grouped read) is treated as the MVP increment.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1, US2)
- Include exact file paths in descriptions

## Path Conventions

This is a **web-service slice** added to an existing Go microservice repo (single module at repo root). The slice is the new package `internal/dashboard/sessions/`; downstream-client + system-test conventions mirror `internal/session/registry/` and `tests/system/` (`//go:build system`). The BFF binary `cmd/dashboard-api/` and `internal/dashboard/` foundation packages are **owned by `#30` / `022-bff-meta-identity`** and must be present in this branch first (see T004 / D1).

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project structure for the slice; confirm the no-new-dependency constraint.

- [x] T001 Create the sessions slice package skeleton at `internal/dashboard/sessions/` with a `doc.go` describing the package as a stateless fan-out (transport → application → downstream clients → audit) per `plan.md` Project Structure.
- [x] T002 [P] Confirm the no-new-dependency constraint: verify `pkg/audit`, `pkg/operator`, `pkg/httpmw`, and `internal/session/registry` are importable from the new package and run `go mod tidy` to confirm zero `go.mod`/`go.sum` module delta (plan Technical Context: "No new external dependencies").
- [x] T003 [P] Add `make`/CI awareness for the slice: ensure `internal/dashboard/sessions/...` is covered by existing `make test-unit` globs and `tests/system` is covered by `make test-system` (no target changes expected; record findings in `internal/dashboard/sessions/doc.go`).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Cross-branch dependency + shared seams/types/config that BOTH user stories require.

**⚠️ CRITICAL**: No user story work can build, run, or be tested until this phase is complete.

- [x] T004 **[D1 — BLOCKING, cross-branch]** Merge/rebase the BFF meta/identity foundation (`#30` / `022-bff-meta-identity`) into branch `024-bff-sessions` so that `cmd/dashboard-api/main.go`, the chi server + middleware stack (request-id, operator-identity extraction, structured logging, panic recovery, OTel HTTP), the `/api` mount on `:8084`, and the downstream identity-threading helper exist (research R1; plan key dependency D1). Until this lands, `internal/dashboard/` is absent and the slice cannot compile.
- [x] T005 [US-shared] Define the three narrow fan-out interfaces `SessionLister`, `SessionRevoker`, `ClientNamer` (signatures only, no implementations) in `internal/dashboard/sessions/clients.go` per `contracts/downstream-fanout.md` §"Fan-out client interfaces" (Principle IV seams).
- [x] T006 [P] [US-shared] Define the shared in-memory types `DownstreamSession`, `ClientSessionGroup`, `GroupedSessionsPage`, and `RevokeOutcome` (no logic) in `internal/dashboard/sessions/types.go` per `data-model.md` (the `GroupCursor` type is defined with its codec in T014).
- [x] T007 [US-shared] Implement the shared downstream HTTP client base (bounded `http.Client` timeout, OTel span, call-duration metric, error decoding to the platform envelope) in `internal/dashboard/sessions/clients.go`, mirroring `internal/session/registry/client.go` (depends on T005; same file).
- [x] T008 [US-shared] Add the slice config keys + defaults to `cmd/dashboard-api` config (viper): session-manager base URL, client-admin base URL, per-downstream timeouts — including the best-effort client-admin **name-resolution timeout** `dashboard.sessions.name_resolution_timeout` (default `2s`; on timeout the name degrades to `clientId` and the read still returns `200`, R5) — default trailing window (`7d`), default group `limit` (`50`, max `200`) per contracts/research R2 (depends on T004).
- [x] T009 [US-shared] Add `RegisterRoutes(r chi.Router, svc *Service, …)` in `internal/dashboard/sessions/routes.go` and invoke it from `cmd/dashboard-api/main.go` under the foundation middleware stack; route bodies are added per story (US1 wires `GET /api/sessions`, US2 wires `DELETE /api/sessions/{sessionId}`) (depends on T004, T005).

**Checkpoint**: Foundation present + slice seams/types/config/route-registration in place — user stories can now proceed in parallel.

---

## Phase 3: User Story 1 - See active sessions grouped by client (Priority: P1) 🎯 MVP

**Goal**: `GET /api/sessions` returns one summary row per client (count + earliest-created / latest-expiry / latest-activity / latest-rotation) with opaque group-cursor paging and **zero audit events**.

**Independent Test**: Seed several clients each with several sessions; call the grouped-sessions endpoint and confirm one correct summary row per client, working group paging (no gaps/duplicates), an empty result for a non-matching window, and that the audit JSONL is unchanged.

### Tests for User Story 1 ⚠️ (write FIRST, must FAIL before implementation)

- [x] T010 [P] [US1] Unit test the `GroupCursor` codec round-trip (encode → decode equality; malformed/undecodable cursor → `400 validation_failed` on field `cursor`) in `internal/dashboard/sessions/cursor_test.go` (data-model GroupCursor; contracts R3).
- [x] T011 [P] [US1] Unit test group aggregation in `internal/dashboard/sessions/group_test.go`: `sessionCount`, `min(createdAt)`, `max(expiresAt)`, `max(lastActivityAt)`, `latestRotationAt = max(lastActivityAt)` (R4/A1 — superseded by `032-session-rotated-at`; `group_test.go` now asserts `latestRotationAt = max(rotatedAt)`), single-session group (all four timestamps equal), and complete-group emission on `clientId` boundary / stream end (R3).
- [x] T012 [P] [US1] Unit test the grouped-read service in `internal/dashboard/sessions/service_test.go`: window/status defaulting (`now-7d..now`, `active`), validation rejects (`end<start`, window `>7d`, unknown `status`, bad `client_id`, `limit` out of `1..200`) → `400`; multi-page complete-group assembly via cursor with no gaps/dupes; name-join with best-effort fallback to `clientId`; empty result → `{groups:[], nextCursor:""}`; **no audit emitted** (uses fake `SessionLister` + fake `ClientNamer` + fake auditor) (R2/R3/R5; FR-008).
- [x] T013 [P] [US1] System test `tests/system/us1_bff_sessions_grouped_test.go` (`//go:build system`): stand up session-manager + client-admin + PostgreSQL + client-auditor + the BFF; seed N clients with several sessions each; assert one correct summary row per client, group paging across pages with no gaps/dupes, single-session and empty-window edge cases, and **the audit JSONL is byte-for-byte unchanged** (SC-001, SC-005).

### Implementation for User Story 1

- [x] T014 [P] [US1] Implement the `GroupCursor` type + opaque base64url-JSON encode/decode (downstreamCursor, lastEmittedClientId, pinned window, pinned filters) and malformed-cursor → `400` in `internal/dashboard/sessions/cursor.go` (data-model GroupCursor; R3).
- [x] T015 [P] [US1] Implement group aggregation (per-client min/max accumulation + complete-group emission) in `internal/dashboard/sessions/group.go` (R4; FR-002).
- [x] T016 [US1] Implement the `SessionLister` HTTP client against session-manager `GET /v1/sessions` (resolved window/status/client_id/limit/cursor query, `X-Request-Id` propagated) in `internal/dashboard/sessions/clients.go` (depends on T007; same file as T017).
- [x] T017 [US1] Implement the `ClientNamer` HTTP client against client-admin `GET /v1/clients` (build `id→displayName` map, best-effort: unavailable/missing → caller falls back to id) in `internal/dashboard/sessions/clients.go` (depends on T007; same file as T016).
- [x] T018 [US1] Implement the grouped-read service method in `internal/dashboard/sessions/service.go`: window/status defaulting+validation, paged downstream fan-out, complete-group emission across pages via `GroupCursor`, name-join + id fallback, `GroupedSessionsPage` assembly, and **no audit emission** (depends on T014, T015, T016, T017).
- [x] T019 [US1] Implement the `GET /api/sessions` handler (query parse/validate, call service, platform error envelope for `400`/`502`/`504`, no audit) in `internal/dashboard/sessions/handler.go` and wire it into `RegisterRoutes` (depends on T018, T009).

**Checkpoint**: US1 is fully functional and independently testable (grouped read + paging + zero audit) — MVP deliverable.

---

## Phase 4: User Story 2 - Revoke a single session (Priority: P1)

**Goal**: `DELETE /api/sessions/{sessionId}` fans out to session-manager's per-session revoke, conveys operator identity downstream, and records a BFF operator-intent `session.revoke` audit event paired by a shared correlation id to the underlying service event — recorded even on downstream failure with a truthful result; never `200` on a real failure.

**Independent Test**: Revoke a single session and confirm it is revoked downstream and that a paired audit trail (operator-intent linked by correlation to the service event) is recorded with the session as target; a downstream-failure variant still records an `error`-result operator-intent event.

### Tests for User Story 2 ⚠️ (write FIRST, must FAIL before implementation)

- [x] T020 [P] [US2] Unit test outcome→status mapping in `internal/dashboard/sessions/service_revoke_test.go`: `200→200 revoked` (fresh/idempotent), downstream `404→404`, malformed UUID → `400` with **no downstream call**, downstream `503`/timeout → `502`/`504`, and the invariant **never `200` on a real failure** (R8; data-model RevokeOutcome).
- [x] T021 [P] [US2] Unit test operator-intent audit emission in `internal/dashboard/sessions/audit_test.go`: emit on downstream `200` (`result=success`) and on `5xx`/timeout (`result=error` + `Result.Reason` + `metadata.downstream_status`); `metadata.idempotent="true"` on idempotent revoke; **no** event on BFF `400` or downstream `404`; actor from `operator.Attribution()` (operator/system, non-empty id); `Target={session,sessionId}`; `CorrelationID` set (R6/R7; contracts/operator-intent-audit.md).
- [x] T022 [P] [US2] System test `tests/system/us2_bff_session_revoke_test.go` (`//go:build system`): stand up session-manager + client-admin + PostgreSQL + client-auditor + the BFF; revoke a seeded session with operator headers + `X-Request-Id`; assert it is revoked downstream, Event A (`dashboard-api` `session.revoke`, target session, actor operator, correlation) **and** Event B (session-manager `session.revoke`) share the correlation surface, Event B is operator-attributed (SC-002/SC-004); and a downstream-failure variant still records an `error`-result operator-intent Event A with `metadata.downstream_status` (SC-003).

### Implementation for User Story 2

- [x] T023 [P] [US2] Implement the `SessionRevoker` HTTP client against session-manager `DELETE /v1/sessions/{sessionId}` in `internal/dashboard/sessions/clients.go`: thread `X-Agentkeeper-Operator-Name`/`-Email` via the foundation downstream-threading helper + shared `X-Request-Id`, and map the response to `RevokeOutcome` (R8/R9; depends on T007, T004).
- [x] T024 [P] [US2] Implement the operator-intent audit emitter in `internal/dashboard/sessions/audit.go`: build the `audit.Event` (action `session.revoke`, source `dashboard-api`, session target, actor `operator.Attribution()`, correlation, result + reason + metadata) and apply the R7 emission decision table; deliver via `pkg/audit` (depends on T006).
- [x] T025 [US2] Implement the revoke service method in `internal/dashboard/sessions/service.go`: validate UUID (`400`, no downstream call), mint/propagate the shared correlation id, call `SessionRevoker`, map `RevokeOutcome → HTTP status`, and emit the operator-intent event per R7 (always on success/failure; not on 400/404) (depends on T023, T024).
- [x] T026 [US2] Implement the `DELETE /api/sessions/{sessionId}` handler (path-param parse, call service, responses `200`/`400`/`404`/`502`/`504` via the platform error envelope) in `internal/dashboard/sessions/handler.go` and wire it into `RegisterRoutes` (depends on T025, T009).

**Checkpoint**: US1 AND US2 both work independently (grouped read; attributed, audited revoke).

---

## Phase 5: Polish & Cross-Cutting Concerns

**Purpose**: Observability, audit delivery wiring, validation gates.

- [x] T027 [P] Verify OTel spans + call-duration metrics on all three fan-out clients and add structured `zap` logs for degraded name resolution and audit-emit failures (Principle V — explicit, never silent) in `internal/dashboard/sessions/clients.go` and `internal/dashboard/sessions/audit.go`.
- [x] T028 [P] Wire the operator-intent audit delivery in `cmd/dashboard-api/main.go` `newAuditor`: durable file sink wrapped with a best-effort HTTP sink to client-auditor via `audit.NewMultiAuditor` (file-sink success never blocked by HTTP-sink failure) per contracts/operator-intent-audit.md §Delivery (depends on T004, T024).
- [x] T029 Run the quickstart.md scenarios 1 & 2 (+ variants) and all constitution gates: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make build`, `make vulncheck`. **Cross-branch dependency (M1, owned by `#30`)**: the repo `make build` does not build `cmd/dashboard-api` today — `#30` must add a `dashboard-api` build target (e.g. `build-dashboard`) to the root `Makefile` so this slice compiles under `make build`. Until that lands, scope the `make build` gate to `go build ./cmd/dashboard-api/...` (after T004 merges the foundation). This is a documented dependency, not a defect to fix in this slice.
- [x] T030 [P] Document the two new routes + config keys for the slice (coordinate with `#30`, which owns `cmd/dashboard-api` + `deploy/kustomize/dashboard-api/`): note `GET /api/sessions`, `DELETE /api/sessions/{sessionId}`, and the new viper keys in the dashboard-api config reference.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Depends on Setup. **T004 (D1) blocks every build/run/test** — it is a hard, cross-branch prerequisite.
- **User Stories (Phase 3, Phase 4)**: Both depend on Foundational completion. After Phase 2 they can proceed in parallel (different handler methods / service methods / downstream clients), or sequentially P1→P1.
- **Polish (Phase 5)**: Depends on the user stories being complete.

### User Story Dependencies

- **US1 (P1)**: Starts after Phase 2. No dependency on US2.
- **US2 (P1)**: Starts after Phase 2. No dependency on US1. (Both edit the shared `service.go`, `handler.go`, `clients.go`, and `routes.go`, but disjoint symbols — see Parallel notes.)

### Within Each User Story

- Tests (T010–T013, T020–T022) are written and MUST FAIL before implementation.
- Codec/aggregation (cursor.go, group.go) and types → service → handler/route.
- Downstream clients before the service method that calls them.

### Parallel Opportunities

- Setup: T002, T003 in parallel.
- Foundational: T006 in parallel with T005/T007 (T005→T007 are sequential, same `clients.go`).
- US1 tests T010, T011, T012, T013 all in parallel (distinct files). US1 impl: T014, T015 in parallel; T016 and T017 are sequential (both edit `clients.go`).
- US2 tests T020, T021, T022 all in parallel. US2 impl: T023 and T024 in parallel (distinct files: `clients.go` vs `audit.go`).
- Polish: T027, T028, T030 in parallel.
- **Caution**: tasks editing the same file are NOT parallel — `clients.go` (T005/T007/T016/T017/T023), `service.go` (T018/T025), `handler.go` (T019/T026), `routes.go` (T009 + per-story wiring).

---

## Parallel Example: User Story 1

```bash
# Launch all US1 tests together (distinct files, write-first):
Task: "Unit test GroupCursor codec in internal/dashboard/sessions/cursor_test.go"
Task: "Unit test group aggregation in internal/dashboard/sessions/group_test.go"
Task: "Unit test grouped-read service in internal/dashboard/sessions/service_test.go"
Task: "System test grouped read in tests/system/us1_bff_sessions_grouped_test.go"

# Then launch the independent-file implementations together:
Task: "Implement GroupCursor codec in internal/dashboard/sessions/cursor.go"
Task: "Implement group aggregation in internal/dashboard/sessions/group.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (Setup).
2. Complete Phase 2 (Foundational) — **land T004/D1 first**.
3. Complete Phase 3 (US1: grouped read).
4. **STOP and VALIDATE**: grouped read returns correct per-client rows + paging + zero audit.
5. Deploy/demo the Sessions tab read.

### Incremental Delivery

1. Setup + Foundational → foundation ready.
2. US1 → test independently → demo (MVP grouped read).
3. US2 → test independently → demo (attributed, audited revoke).

### Parallel Team Strategy

After Phase 2: Developer A takes US1 (cursor/group/lister/namer + GET handler), Developer B takes US2 (revoker + audit emitter + DELETE handler). Coordinate on the shared `service.go`/`handler.go`/`clients.go`/`routes.go` symbols (disjoint per story).

---

## Notes

- [P] = different files, no dependency on incomplete tasks.
- [Story] maps each task to US1/US2 for traceability; `[US-shared]` foundational tasks serve both.
- **D1 (T004)** is the single hard external blocker: the foundation `#30` is not in this branch (`specs/` ends before `022`; `cmd/dashboard-api` and `internal/dashboard/` are absent today).
- Carried assumptions (non-blocking): **A1** `latestRotationAt = max(lastActivityAt)` until a downstream `rotatedAt` exists — **superseded by `032-session-rotated-at`**, which added `rotatedAt` and switched the BFF to `latestRotationAt = max(rotatedAt)`; **A2** the underlying session-manager event carries the shared `correlationId` from the propagated request id — **superseded by `031-revoke-correlation-id` (issue #42)**, which stamps Event B via `pkg/httpmw/correlation.go` and `internal/session/service/audit_emitter.go`.
- Verify tests fail before implementing; commit after each task or logical group.
