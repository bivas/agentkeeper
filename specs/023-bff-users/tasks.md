# Tasks: Operator Dashboard BFF — Users Endpoints

**Input**: Design documents from `/specs/023-bff-users/`

**Prerequisites**: plan.md (required), spec.md (required), research.md, data-model.md, contracts/ (users-api.md, downstream-calls.md, audit-events.md, bff-config.md), quickstart.md

**Tests**: INCLUDED. Constitution §I (Test-First Delivery) is non-negotiable for
this security-sensitive slice, and plan.md "Testing" + research R10 explicitly
require handler/service/client unit tests plus one `tests/system` test per user
story. Test tasks therefore precede their implementation tasks within each story.

**Organization**: Tasks are grouped by user story to enable independent
implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel — only when the task's file is **not** shared with
  any other incomplete task and it has no unmet dependency.
- **[Story]**: User story the task serves (US1–US6); omitted for Setup,
  Foundational, and Polish.
- Exact file paths are included in every task.

## Path Conventions

Single Go module `github.com/bivas/agentkeeper`, layered BFF layout mirrored from
`secret-broker` (research R1):

- Binary/config: `cmd/dashboard-api/`
- Domain DTOs/ports: `internal/dashboard/domain/`
- Application/fan-out: `internal/dashboard/service/`
- Downstream clients: `internal/dashboard/upstream/{admin,session}/`
- Transport: `internal/dashboard/transport/http/`
- System tests: `tests/system/` (`//go:build system`)

> **Shared-file note (affects every [P] decision)**: the entire slice collapses
> into a handful of shared files — `internal/dashboard/service/users_service.go`
> (+`_test.go`), `internal/dashboard/transport/http/users_handler.go` (+`_test.go`),
> `internal/dashboard/transport/http/router.go`, `internal/dashboard/upstream/admin/client.go`
> (+`_test.go`), and `internal/dashboard/upstream/session/client.go` (+`_test.go`). Tasks
> editing the **same** file across stories therefore serialize and are **not**
> marked [P] relative to one another, even though the stories are otherwise
> independent. True parallelism exists mainly among the per-story system-test
> files and the distinct foundational files.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Make the foundation seams present and pin slice-specific config/deps
before any Users code is written.

- [X] T001 Rebase `023-bff-users` onto the merged BFF foundation (#30 / `022-bff-meta-identity`) so `cmd/dashboard-api/{main.go,config.go,otel.go}`, `internal/dashboard/{domain/ports.go,service,upstream/admin,upstream/session,transport/http/{router.go,response.go}}` seams, the inbound operator-identity middleware (`internal/dashboard/identity`), the outbound identity+correlation helper, the operator-intent audit emitter, and the base downstream HTTP clients exist. Verify with `go build ./cmd/dashboard-api/... ./internal/dashboard/...` (research R1 sequencing).
- [X] T002 [P] Add the slice-specific active-session-count windowing config to `cmd/dashboard-api/config.go`, each registered with a default so `UnmarshalExact` accepts it (contracts/bff-config.md §bff, research R8 — required because the session-manager list endpoint mandates `start`/`end` with a 7-day `created_at` cap): `bff.active_session_count_lookback` (default `720h`, env `AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_LOOKBACK`), `bff.active_session_count_window` (default `168h`, must be ≤ 7d, env `AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_WINDOW`), and `bff.active_session_count_max_pages` (default `20`, env `AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_MAX_PAGES`).
- [X] T003 [P] Ensure `golang.org/x/sync/errgroup` is a **direct** dependency in `go.mod` (promote from indirect) for the concurrent composite fetch, then `go mod tidy`. **Note**: this adds **no new module** — `golang.org/x/sync` is already a transitive dependency in `go.sum`; this is only a `go.mod` require-line promotion (research R5/R11).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Domain types, port extensions, error mapping, and test scaffolding
shared by every user story.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [X] T004 Define Users domain DTOs **and** operator-intent verb/metadata-key constants in `internal/dashboard/domain/users.go`: `ClientSummary`, `ClientCore`, `RoleRef`, `PathRule`, `ApiKeySummary`, `ClientDetail` (+`activeSessionCount`, `activeSessionCountCapped`), `ApiKeyCreated`, `CredentialCreated`, `ClientCreated`, `RoleAssignment`, `PathRuleCreated`, `SessionsRevoked`, and the action verbs (`client.create/delete`, `role.assign/revoke`, `path_rule.grant/revoke`, `api_key.create/revoke`, `credential.create`, `session.revoke_all`) with non-secret metadata keys `prefix`,`credential_id`,`role_id`,`path_rule_id`,`revoked_count`,`displayName`,`pattern` (data-model.md §1–2, audit-events.md, research R9).
- [X] T005 [P] Extend `ClientAdminPort` and `SessionManagerPort` in `internal/dashboard/domain/ports.go` with the Users methods: admin `ListClients/GetClientProfile/CreateClient/DeleteClient/AssignRole/RevokeRole/GrantPathRule/RevokePathRule`; session `ListAPIKeys/CreateAPIKey/RevokeAPIKey/CreateCredential/CountActiveSessions/RevokeClientSessions` (contracts/downstream-calls.md).
- [X] T006 [P] **Reuse/extend the foundation #30 base-client error sentinels** rather than introducing new ones. If #30 already provides typed upstream-error sentinels + a classifier on its base downstream client, reuse them as-is and add only any missing values from contracts/downstream-calls.md "Error classification" (`ErrUpstreamUnavailable`, `ErrUpstreamNotFound`, `ErrUpstreamConflict`, `ErrUpstreamDenied`, `ErrUpstreamRejected`). Only if #30 ships none, define them in `internal/dashboard/upstream/errors.go` (the additive home noted in plan.md Project Structure). Keep this additive — do not fork or shadow #30's sentinels.
- [X] T007 Map typed upstream errors → BFF HTTP status (`400`/`404`/`409`/`403`/`502`/`503`) in the response/error envelope `internal/dashboard/transport/http/response.go` (contracts/users-api.md "Status-code mapping"). Depends on T006.
- [X] T008 Scaffold the Users application service (struct + `NewUsersService(adminPort, sessionPort, auditEmitter, cfg)` constructor, no behavior yet) in `internal/dashboard/service/users_service.go`. Depends on T004, T005.
- [X] T009 Scaffold the Users HTTP handler (struct + `UsersService` consumer interface + constructor, no routes yet) in `internal/dashboard/transport/http/users_handler.go`. Depends on T004.
- [X] T010 [P] Add the handler-test mock Users service in `internal/dashboard/transport/http/mock_test.go` implementing the `UsersService` interface. Depends on T009.
- [X] T011 [P] Build the system-test harness `tests/system/bff_users_helpers_test.go` (`//go:build system`) that boots Postgres + `client-admin` + `session-manager` + `dashboard-api` via Testcontainers (reuse `internal/testutil/pgcontainer` and the existing admin/session/apikey helpers) and exposes operator-header + audit-count helpers (research R10).

**Checkpoint**: Foundation ready — user stories can begin.

---

## Phase 3: User Story 1 - Browse and find clients (Priority: P1) 🎯 MVP

**Goal**: `GET /api/users` returns a paged, status-filtered, name-searched client
list projected from `client-admin`, emitting no audit event.

**Independent Test**: Request the list with paging + a status filter + a name
search and confirm the set matches `client-admin` for those criteria; assert the
audit count is unchanged (FR-001/014, SC-006/007).

### Tests for User Story 1 ⚠️ (write first, must fail)

- [x] T012 [P] [US1] Client unit test for `admin.ListClients` (query forwarding 1:1, `200 {clients,nextCursor}` decode, non-2xx → typed error) against `httptest.Server` in `internal/dashboard/upstream/admin/client_test.go`.
- [x] T013 [P] [US1] Service unit test for `ListClients` (summary projection; **no** audit emit on reads) with mock ports + mock emitter in `internal/dashboard/service/users_service_test.go`.
- [x] T014 [P] [US1] Handler unit test for `GET /api/users` (query parse/validate: `pageSize`, repeatable `status`, `name`, `cursor`/`offset` mutual exclusion → `400`; empty match → `200 {clients:[]}`; no audit) in `internal/dashboard/transport/http/users_handler_test.go`.
- [x] T015 [P] [US1] System test `tests/system/us1_bff_users_list_test.go` (`//go:build system`): seed clients across statuses, exercise paging/status/name, assert results match `client-admin` and audit count unchanged (SC-006/007).

### Implementation for User Story 1

- [x] T016 [US1] Implement `admin.ListClients(ctx, query)` in `internal/dashboard/upstream/admin/client.go` (`GET /v1/clients`, query forwarded, `io.LimitReader` cap, typed errors).
- [x] T017 [US1] Implement `service.ListClients` (project profiles → `ClientSummary`, no audit) in `internal/dashboard/service/users_service.go`. Depends on T016.
- [x] T018 [US1] Implement the list handler (parse/validate query, call service, render `200`) in `internal/dashboard/transport/http/users_handler.go`. Depends on T017.
- [x] T019 [US1] Register `GET /api/users` (reads before `{clientId}` — research R2) in `internal/dashboard/transport/http/router.go`. Depends on T018.

**Checkpoint**: US1 independently functional and testable — minimal MVP.

---

## Phase 4: User Story 2 - View a client's full profile (Priority: P1)

**Goal**: `GET /api/users/{clientId}` returns the composite of client + roles +
path-rules + apiKeys + activeSessionCount, fetched concurrently, failing closed
on any sub-fetch error, with no audit event.

**Independent Test**: Request a populated client's detail and confirm all five
parts; a bare client returns empty collections + `activeSessionCount:0`; stopping
a downstream yields `502/503` (never partial). No audit (FR-003, SC-005/006, R6).

### Tests for User Story 2 ⚠️ (write first, must fail)

- [X] T020 [P] [US2] Client unit test for `session.ListAPIKeys` and `session.CountActiveSessions` against `httptest.Server` in `internal/dashboard/upstream/session/client_test.go`: assert `CountActiveSessions` sends **mandatory** `start`/`end` (RFC3339 UTC) on every page with span ≤ 7d, iterates consecutive `created_at` windows back to the lookback horizon, sums across windows, and sets `capped=true` on a per-window page-cap hit **or** when the oldest window still returns active rows; assert `keyPrefix`-only decode for `ListAPIKeys` (research R8).
- [X] T021 [P] [US2] Client unit test for `admin.GetClientProfile` (decode `clientProfileResponse` incl embedded `roles`/`pathRules`; `404` → `ErrUpstreamNotFound`) in `internal/dashboard/upstream/admin/client_test.go`.
- [X] T022 [P] [US2] Service unit test for `GetClientDetail`: all-five-parts success, empty collections + `activeSessionCount:0` success, **fail-closed** on any sub-fetch error (R6) — including a windowed-count error (e.g. a downstream `400`/`5xx` on a session window) failing the whole detail closed — and `activeSessionCountCapped` propagation from the windowed sum (page-cap or over-horizon lower bound); assert no audit emit in `internal/dashboard/service/users_service_test.go`.
- [X] T023 [P] [US2] Handler unit test for `GET /api/users/{clientId}` (UUID validation `400`, `200` composite shape, `404`, `502`/`503` mapping, no audit) in `internal/dashboard/transport/http/users_handler_test.go`.
- [X] T024 [P] [US2] System test `tests/system/us2_bff_users_detail_test.go`: composite with roles/path-rule/api-key/sessions (seed active sessions so `activeSessionCount` reflects the windowed sum against the real `session-manager`, exercising the mandatory `start`/`end` windowing), empty-client case (`activeSessionCount:0`), and partial-failure (`502/503`, never partial) (SC-005, R6/R8).

### Implementation for User Story 2

- [X] T025 [US2] Implement `admin.GetClientProfile(ctx, id)` in `internal/dashboard/upstream/admin/client.go` (anchor fetch; `404` mapping).
- [X] T026 [P] [US2] Implement `session.ListAPIKeys(ctx, clientId)` in `internal/dashboard/upstream/session/client.go`.
- [X] T027 [US2] Implement `session.CountActiveSessions(ctx, clientId)` in `internal/dashboard/upstream/session/client.go` honoring the session-manager list contract (research R8 — the C1 fix): iterate consecutive **non-overlapping ≤7-day `created_at` windows** from `now` (UTC) back to `bff.active_session_count_lookback`, each window span = `bff.active_session_count_window` (≤ 7d), setting the **mandatory** `start`/`end` (RFC3339 UTC) + `status=active` + `client_id` + `limit=50` on every request and paging via `nextCursor` up to `bff.active_session_count_max_pages` per window; sum active sessions across all windows and return `(count, capped)` where `capped=true` when a per-window page cap is hit **or** the oldest (horizon) window still returns active rows (count is then a lower bound). A request that omits `start`/`end` would 400 — windows are required, not optional. Depends on T026 (same file) and T002 (windowing config).
- [X] T028 [US2] Implement `service.GetClientDetail` — concurrent `errgroup` over profile + api-keys + session-count, fail-closed aggregation (R6), capped marker; profile `404` → not-found — in `internal/dashboard/service/users_service.go`. Depends on T025, T026, T027.
- [X] T029 [US2] Implement the detail handler (validate UUID, call service, map status) in `internal/dashboard/transport/http/users_handler.go`. Depends on T028, T007.
- [X] T030 [US2] Register `GET /api/users/{clientId}` (after the literal `GET /api/users`) in `internal/dashboard/transport/http/router.go`. Depends on T029.

**Checkpoint**: US1 + US2 both independently functional.

---

## Phase 5: User Story 3 - Create and delete clients (Priority: P1)

**Goal**: `POST /api/users` and `DELETE /api/users/{clientId}` fan out to
`client-admin` and emit the paired operator-intent event (`client.create` /
`client.delete`) — even when the downstream call fails.

**Independent Test**: Create then delete a client; confirm a `dashboard-api`
intent event + the downstream event share one correlation/trace; force a
downstream failure and confirm the intent is still recorded with
`Result.Status=error` (FR-002/010/012, SC-001/002).

### Tests for User Story 3 ⚠️ (write first, must fail)

- [X] T031 [P] [US3] Client unit test for `admin.CreateClient`/`admin.DeleteClient` (request body, operator + `X-Correlation-Id` headers threaded, `201`/`204` + typed errors) in `internal/dashboard/upstream/admin/client_test.go`.
- [X] T032 [P] [US3] Service unit test for create/delete: paired-audit with correct verb + correlation; **failure-still-audits** (`Result.Status=error`/`denied`) (FR-012); actor from `operator.Identity.Attribution()` in `internal/dashboard/service/users_service_test.go`.
- [X] T033 [P] [US3] Handler unit test for create (`201`, body validation) and delete (`204`, UUID validation) in `internal/dashboard/transport/http/users_handler_test.go`.
- [X] T034 [P] [US3] System test `tests/system/us3_bff_users_lifecycle_test.go`: create/delete two-event trail (shared correlation) + downstream-failure-still-audits (SC-001/002).

### Implementation for User Story 3

- [X] T035 [US3] Implement `admin.CreateClient`/`admin.DeleteClient` in `internal/dashboard/upstream/admin/client.go` (operator + correlation headers via foundation outbound helper).
- [X] T036 [US3] Implement `service.CreateClient`/`DeleteClient` orchestration: resolve operator+correlation, call downstream, emit one operator-intent event on success **and** failure (R4) in `internal/dashboard/service/users_service.go`. Depends on T035.
- [X] T037 [US3] Implement create/delete handlers in `internal/dashboard/transport/http/users_handler.go`. Depends on T036.
- [X] T038 [US3] Register `POST /api/users` and `DELETE /api/users/{clientId}` in `internal/dashboard/transport/http/router.go`. Depends on T037.

**Checkpoint**: P1 lifecycle (US1+US2+US3) complete.

---

## Phase 6: User Story 4 - Manage roles and path-rules (Priority: P2)

**Goal**: Assign/revoke roles and grant/revoke path-rules, each operator-attributed
(`assignedBy`/`createdBy` from operator) and paired-audited with the matching verb.

**Independent Test**: Assign then revoke a role and grant then revoke a path-rule;
confirm each downstream call carries the operator and each emits a paired audit
trail with the correct verb (FR-004/005/010/011/015).

### Tests for User Story 4 ⚠️ (write first, must fail)

- [X] T039 [P] [US4] Client unit test for `admin.AssignRole/RevokeRole/GrantPathRule/RevokePathRule` (incl. `assignedBy`/`createdBy` populated from operator — research R7) in `internal/dashboard/upstream/admin/client_test.go`.
- [X] T040 [P] [US4] Service unit test asserting `role.assign`/`role.revoke`/`path_rule.grant`/`path_rule.revoke` verbs, targets (`client` + metadata `role_id`/`path_rule_id`/`pattern`), and paired-audit in `internal/dashboard/service/users_service_test.go`.
- [X] T041 [P] [US4] Handler unit test for the four role/path-rule endpoints (body validation, status codes `200`/`201`/`204`) in `internal/dashboard/transport/http/users_handler_test.go`.
- [X] T042 [P] [US4] System test `tests/system/us4_bff_users_roles_paths_test.go`: assign→revoke role + grant→revoke path-rule, asserting matching verbs and operator-attributed downstream records.

### Implementation for User Story 4

- [X] T043 [US4] Implement `admin.AssignRole/RevokeRole/GrantPathRule/RevokePathRule` (populate `assignedBy`/`createdBy` from operator identity — R7) in `internal/dashboard/upstream/admin/client.go`.
- [X] T044 [US4] Implement the four service methods with per-verb operator-intent emission in `internal/dashboard/service/users_service.go`. Depends on T043.
- [X] T045 [US4] Implement the role/path-rule handlers in `internal/dashboard/transport/http/users_handler.go`. Depends on T044.
- [X] T046 [US4] Register `POST/DELETE .../roles[/{roleId}]` and `POST/DELETE .../path-rules[/{ruleId}]` in `internal/dashboard/transport/http/router.go`. Depends on T045.

**Checkpoint**: US4 complete and independently testable.

---

## Phase 7: User Story 5 - Mint and revoke secrets safely (Priority: P1)

**Goal**: Create an API key / credential returning the raw secret **exactly once**
and revoke an API key, with the raw value never reaching logs, traces, or audit;
the operator-intent event carries only non-secret identifiers.

**Independent Test**: Create an API key + credential, confirm `key`/`secret` appear
only in the response body (grep logs/traces/audit ⇒ 0 matches), audit holds
`prefix`/`credential_id` only; revoke an API key with paired audit
(FR-006/007/009/013, SC-003/004).

### Tests for User Story 5 ⚠️ (write first, must fail)

- [X] T047 [P] [US5] Client unit test for `session.CreateAPIKey/RevokeAPIKey/CreateCredential` (request shape, raw `key`/`secret` decoded from downstream `201`, typed errors) in `internal/dashboard/upstream/session/client_test.go`.
- [X] T048 [P] [US5] Service unit test for redaction (R9): emitted event NEVER contains the raw `key`/`secret`; metadata uses `prefix`/`credential_id` and **survives** `pkg/audit.Sanitize`; key id lives in `Target.ID`; verbs `api_key.create`/`api_key.revoke`/`credential.create` in `internal/dashboard/service/users_service_test.go`.
- [X] T049 [P] [US5] Handler unit test: `api-keys`/`credentials` return secret once (`201`), the three secret-bearing routes opt out of body logging, api-key revoke `204` in `internal/dashboard/transport/http/users_handler_test.go`.
- [X] T050 [P] [US5] System test `tests/system/us5_bff_users_secrets_test.go`: create key + credential, grep captured logs/traces + audit file for the raw value ⇒ 0 matches (SC-003/004), audit holds only identifiers; revoke key paired audit.

### Implementation for User Story 5

- [X] T051 [US5] Implement `session.CreateAPIKey/RevokeAPIKey/CreateCredential` in `internal/dashboard/upstream/session/client.go` (raw secret pass-through; never logged/spanned).
- [X] T052 [US5] Implement service api-key create/revoke + credential create with redacted operator-intent emit (`Target.ID`=keyId, metadata `prefix`/`credential_id`; raw value never in event) in `internal/dashboard/service/users_service.go`. Depends on T051.
- [X] T053 [US5] Implement the api-key/credential handlers returning the secret once in `internal/dashboard/transport/http/users_handler.go`. Depends on T052.
- [X] T054 [US5] Register `POST .../api-keys`, `DELETE .../api-keys/{keyId}`, `POST .../credentials` with per-route body-logging suppression for the three secret-bearing routes (FR-013, research R9) in `internal/dashboard/transport/http/router.go`. Depends on T053.

**Checkpoint**: full P1 set (US1+US2+US3+US5) complete.

---

## Phase 8: User Story 6 - Revoke all of a client's sessions (Priority: P2)

**Goal**: `POST /api/users/{clientId}/sessions/revoke-all` revokes every active
session via `session-manager`, returns the revoked count, and emits a paired
`session.revoke_all` event (also when the count is zero).

**Independent Test**: With N active sessions, confirm `revokedCount==N` and a
paired audit trail; with zero, `revokedCount:0` and the intent event is still
recorded (FR-008/010, US6 AS-2).

### Tests for User Story 6 ⚠️ (write first, must fail)

- [X] T055 [P] [US6] Client unit test for `session.RevokeClientSessions` (`DELETE /v1/sessions/by-client/{clientId}` → `{clientId,revokedCount}`) in `internal/dashboard/upstream/session/client_test.go`.
- [X] T056 [P] [US6] Service unit test for `RevokeAllSessions`: `session.revoke_all` verb + `revoked_count` metadata; zero-count still audits in `internal/dashboard/service/users_service_test.go`.
- [X] T057 [P] [US6] Handler unit test for revoke-all (`200 {clientId,revokedCount}`, UUID validation) in `internal/dashboard/transport/http/users_handler_test.go`.
- [X] T058 [P] [US6] System test `tests/system/us6_bff_users_revoke_sessions_test.go`: N sessions → `revokedCount==N` + paired audit; zero-session case still records intent.

### Implementation for User Story 6

- [X] T059 [US6] Implement `session.RevokeClientSessions(ctx, clientId)` in `internal/dashboard/upstream/session/client.go`.
- [X] T060 [US6] Implement `service.RevokeAllSessions` with operator-intent emit (success + failure) in `internal/dashboard/service/users_service.go`. Depends on T059.
- [X] T061 [US6] Implement the revoke-all handler in `internal/dashboard/transport/http/users_handler.go`. Depends on T060.
- [X] T062 [US6] Register `POST /api/users/{clientId}/sessions/revoke-all` in `internal/dashboard/transport/http/router.go`. Depends on T061.

**Checkpoint**: all six user stories independently functional.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: Observability, deployment parity, and the final validation gate.

- [X] T063 [P] Add OTel metrics for downstream call duration and audit-emit outcome counters (mirror `internal/broker/client/*` + service emitters) in `internal/dashboard/upstream/admin/client.go`, `internal/dashboard/upstream/session/client.go`, and `internal/dashboard/service/users_service.go` (plan §Observability).
- [X] T064 [P] Sync `deploy/kustomize/dashboard-api/base/` (Deployment/Service/config) if routes/health/config changed by this slice (plan §Project Structure; contracts/bff-config.md).
- [X] T065 [P] Refresh agent context / docs for the new `/api/users/*` surface if needed in `docs/` (plan §Project Structure).
- [X] T066 Execute `specs/023-bff-users/quickstart.md` per-story validation and tick the SC-001…SC-007 checklist.
- [X] T067 Run the full quality gate: `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`, `make build` (Constitution §Delivery Workflow).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: T001 first (foundation must exist); T002, T003 follow.
- **Foundational (Phase 2)**: depends on Setup; **BLOCKS all user stories**.
- **User Stories (Phases 3–8)**: each depends only on Foundational. They are
  logically independent, but share the service/handler/routes/client files, so
  implementation tasks editing the same file serialize across stories (see the
  Shared-file note). Within a story: tests → client → service → handler → route.
- **Polish (Phase 9)**: depends on the targeted user stories being complete.

### Critical Path

`T001 → T004 → (T005 ∥ T006) → T007 → T008/T009 → US1(T016→T017→T018→T019) →
US2(T025/T026→T027→T028→T029→T030) → US3 → US5 → (US4 ∥ US6) → T067`

### User Story Dependencies

- US1, US2, US3, US5 (P1) and US4, US6 (P2) each depend only on Foundational.
- No story depends on another's code; the only coupling is shared-file
  serialization, not behavioral dependency (each remains independently testable).

### Within Each User Story

- Tests (client/service/handler/system) are written first and MUST fail.
- Client method → service method → handler → route registration.

---

## Parallel Execution Examples

### Foundational (different files)

```bash
# After T004:
Task: "T005 Extend ports in internal/dashboard/domain/ports.go"
Task: "T006 Typed upstream errors in internal/dashboard/upstream/errors.go"
# After T009:
Task: "T010 Handler mock in internal/dashboard/transport/http/mock_test.go"
Task: "T011 System harness in tests/system/bff_users_helpers_test.go"
```

### Per-story tests (distinct test files)

```bash
# User Story 2 tests together (different files):
Task: "T020 session client_test.go"
Task: "T021 admin client_test.go"
Task: "T022 users_service_test.go"
Task: "T023 users_handler_test.go"
Task: "T024 us2_bff_users_detail_test.go"
```

### Across stories (system tests only)

```bash
# Once each story's service/handler is in place, the system-test files are
# independent and can be authored in parallel:
Task: "T015 us1_bff_users_list_test.go"
Task: "T024 us2_bff_users_detail_test.go"
Task: "T034 us3_bff_users_lifecycle_test.go"
Task: "T042 us4_bff_users_roles_paths_test.go"
Task: "T050 us5_bff_users_secrets_test.go"
Task: "T058 us6_bff_users_revoke_sessions_test.go"
```

---

## Implementation Strategy

### MVP First

1. Phase 1 Setup → Phase 2 Foundational.
2. Phase 3 (US1) → **STOP & VALIDATE**: the Users list works end-to-end with no
   audit. This is the smallest shippable increment.

### Incremental P1 then P2

1. Add US2 (composite detail) → validate fail-closed behavior.
2. Add US3 (create/delete) → validate the two-event paired audit + failure path.
3. Add US5 (secrets) → validate one-time return + redaction (highest risk).
4. Add US4 (roles/path-rules) and US6 (revoke-all) → P2 completeness.
5. Phase 9 polish + full gate.

> Recommended first deliverable = the **P1 set** (US1, US2, US3, US5); US4 and US6
> (P2) follow. US1 alone is the minimal demoable MVP.

---

## Notes

- `[P]` honors the Shared-file note: it appears only where the file is unique to
  the task and dependencies are met.
- Reads (US1, US2) MUST emit no audit (FR-014, SC-006); mutations emit exactly one
  operator-intent event, even on downstream failure (FR-012, SC-002).
- The raw `key`/`secret` is pass-through only (US5): never logged, traced, or
  audited; metadata uses `prefix`/`credential_id` to survive `Sanitize` (R9).
- No downstream service code changes (thin fan-out); system tests run the real
  `client-admin` + `session-manager` via Testcontainers.
- Commit after each task or logical group; stop at any checkpoint to validate a
  story independently.
