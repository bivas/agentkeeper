# Tasks: Operator-Identity Consumption & Actor Attribution

**Input**: Design documents from `specs/019-operator-identity/`

**Prerequisites**: `plan.md` (required), `spec.md` (user stories), `research.md`, `data-model.md`, `contracts/`

**Tests**: REQUIRED. The constitution (§I Test-First Delivery) mandates unit
tests written before production code and at least one system test per user
story. All test tasks below precede their implementation tasks.

**Organization**: Tasks are grouped by user story (US1, US2, US3). Phase 1–2
are shared/foundational and block all stories. The authoritative list of
which emit sites change is the **Attribution Scope** table in `plan.md`.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: may run in parallel (different files, no incomplete dependency)
- **[Story]**: user story the task serves (Setup/Foundational/Polish have none)

## Path Conventions

Single Go module rooted at the repository. New shared package under `pkg/`;
service code under `internal/{admin,session}/`; composition under `cmd/`;
system tests under `tests/system/`.

---

## Phase 1: Setup (Shared baseline)

**Purpose**: Confirm a green baseline and create the new package directory.

- [X] T001 Confirm baseline: run `make fmt lint test-unit` and record current green state (no code change).
- [X] T002 Create the new package directory `pkg/operator/` (empty, ready for foundational tasks).

---

## Phase 2: Foundational (Blocking prerequisites for ALL user stories)

**Purpose**: Shared mechanism every story depends on — the operator identity
value type + attribution helper, the `ActorName` command field, the emitter
name-mapping, per-service config, and the extraction middleware + wiring.

**⚠️ CRITICAL**: No user story phase (3+) may begin until this phase is complete.

### `pkg/operator` (shared attribution seam — research R1/R4/R5)

- [X] T003 [P] Write unit tests in `pkg/operator/identity_test.go`: `WithIdentity`/`FromContext` round-trip; `FromContext` on empty ctx returns `false`; `Attribution()` cases — (a) name+email → `operator`/id=name/name=name, (b) name only → operator, (c) email only → operator/id=email/name="", (d) both blank or whitespace → `system`/id=`system`/name="". (Tests MUST fail first.)
- [X] T004 Implement `pkg/operator/identity.go`: `Identity{Name,Email}` value type, unexported context key, `WithIdentity(ctx,Identity) context.Context`, `FromContext(ctx) (Identity,bool)`, and `Attribution() (actorType, actorID, actorName string)` reusing `audit.ActorTypeOperator`/`ActorTypeSystem` semantics (trim before presence check). Make T003 pass.

### Domain command field (FR-005)

- [X] T005 [P] Add `ActorName string` field to `AuditEvent` in `internal/admin/domain/service.go`.
- [X] T006 [P] Add `ActorName string` field to `AuditEvent` in `internal/session/domain/service.go`.

### Emitter name-mapping (FR-005)

- [X] T007 [P] Extend `internal/admin/service/audit_emitter_test.go`: assert `evt.ActorName` is mapped to `audit.Actor.Name` (operator → name set; system → empty). (Fail first.)
- [X] T008 [P] Extend `internal/session/service/audit_emitter_test.go`: same assertion for the session emitter. (Fail first.)
- [X] T009 Map `Name: evt.ActorName` into `audit.Actor` in `internal/admin/service/audit_emitter.go`. Make T007 pass.
- [X] T010 Map `Name: evt.ActorName` into `audit.Actor` in `internal/session/service/audit_emitter.go`. Make T008 pass.

### Per-service config (FR-002 — research R3)

- [X] T011 [P] Extend `cmd/client-admin/config_test.go`: assert `operator.name_header`/`operator.email_header` defaults and env overrides (`AGENTKEEPER_OPERATOR_NAME_HEADER`/`_EMAIL_HEADER`). (Fail first.)
- [X] T012 [P] Extend `cmd/session-manager/config_test.go`: same assertions. (Fail first.)
- [X] T013 Add `OperatorConfig{NameHeader,EmailHeader}` + `Operator` field (`mapstructure:"operator"`) on `AppConfig` + defaults in `cmd/client-admin/config.go`. Make T011 pass.
- [X] T014 Add `OperatorConfig{NameHeader,EmailHeader}` + `Operator` field (`mapstructure:"operator"`) on `AppConfig` + defaults in `cmd/session-manager/config.go`. Make T012 pass.

### Extraction middleware + wiring (FR-001/FR-008 — research R5/R8)

- [X] T015 [P] Extend `internal/admin/transport/http/middleware_test.go`: `OperatorIdentity` stores identity when a header is present; treats blank/whitespace as absent; treats non-printable/>128B values as absent; case-insensitive header name. (Fail first.)
- [X] T016 [P] Extend `internal/session/transport/http/middleware_test.go`: same cases. (Fail first.)
- [X] T017 Implement `OperatorIdentity(nameHeader, emailHeader string) func(http.Handler) http.Handler` in `internal/admin/transport/http/middleware.go` (bounded-value guard; `operator.WithIdentity`; add `operator_present`/`operator_name` to the request log). Make T015 pass.
- [X] T018 Implement the same `OperatorIdentity` middleware in `internal/session/transport/http/middleware.go`. Make T016 pass.
- [X] T019 Thread header config into `internal/admin/transport/http/routes.go` `NewRouter` and register `OperatorIdentity` after `RequestID`; update `cmd/client-admin/main.go` to pass `cfg.Operator`.
- [X] T020 Thread header config into `internal/session/transport/http/routes.go` `NewRouter` and register `OperatorIdentity` after `RequestID`; update `cmd/session-manager/main.go` to pass `cfg.Operator`.

**Checkpoint**: shared mechanism compiles and is unit-tested; user stories can begin.

---

## Phase 3: User Story 1 - Attribute mutating actions to the acting operator (Priority: P1) 🎯 MVP

**Goal**: With operator identity on the request, every operator-attributable
mutating action records `actor.type="operator"`, the operator name, and an
operator id (name or email) — replacing the hardcoded literals.

**Independent Test**: Invoke a mutating op on each service with operator headers
present; confirm the emitted audit event records actor type `operator`, the
operator's name, and an operator identifier.

### Tests for User Story 1 (write first, MUST fail) ⚠️

- [X] T021 [P] [US1] Extend `internal/admin/service/client_service_test.go`: for all six mutating methods (Create, Delete, AssignRole, RevokeRole, GrantPathRule, RevokePathRule) with operator identity in ctx → assert `ActorType="operator"`, `ActorName`=name, `ActorID`=name; assert `assigned_by`/`created_by` preserved in metadata (R6).
- [X] T022 [P] [US1] Extend `internal/session/service/session_service_test.go`: `RevokeByClient` with operator identity in ctx → assert each emitted `session.revoke` event is `operator` with name/id.
- [X] T023 [P] [US1] Extend `internal/session/service/apikey_service_test.go`: `Create`/`Revoke` with operator identity in ctx → assert `operator` attribution with name/id (resolve path unchanged = system).
- [X] T024 [US1] Create system-test helper `tests/system/operator_helpers_test.go`: start service(s) with file audit sink; helpers to send operator headers and read the latest emitted `actor` from JSONL.
- [X] T025 [US1] Write system test `tests/system/us1_operator_attribution_test.go`: operator headers → mutate on client-admin and on session-manager → assert `actor.type="operator"`, `actor.name="alice"`, `actor.id="alice"` (SC-001). (Fail first.)

### Implementation for User Story 1

- [X] T026 [US1] Convert all six methods in `internal/admin/service/client_service.go` to derive `ActorType/ActorID/ActorName` from `operator.FromContext(ctx).Attribution()`; move `assignedBy`/`createdBy` into `Metadata` (`assigned_by`/`created_by`). Make T021 pass.
- [X] T027 [US1] Convert `RevokeByClient` in `internal/session/service/session_service.go` to context-derived attribution (drop the `operator` literal). Make T022 pass.
- [X] T028 [US1] Convert `Create`/`Revoke` emit sites in `internal/session/service/apikey_service.go` to context-derived attribution (leave `Resolve` = system). Make T023 pass.
- [X] T029 [US1] Run `tests/system/us1_operator_attribution_test.go` green.

**Checkpoint**: operator attribution works end-to-end on both services (MVP).

---

## Phase 4: User Story 2 - Default to system attribution when no operator is present (Priority: P1)

**Goal**: Mutating actions with no operator identity (or blank values) attribute
to the system; mixed traffic attributes each event per its own request.

**Independent Test**: Invoke a mutating op without operator context; confirm the
event is attributed to the system.

**Dependency note**: shares the converted emit sites with US1 (the same
`Attribution()` call yields `system` when ctx is absent). US2 adds the
absent/blank-path tests and a dedicated system test; no new production code is
expected beyond what US1 + Foundational provide. If a gap is found, fix in the
relevant Foundational/US1 file.

### Tests for User Story 2 (write first, MUST fail) ⚠️

- [X] T030 [P] [US2] Extend `internal/admin/service/client_service_test.go`: each mutating method with **no** operator identity in ctx → assert `ActorType="system"`, empty `ActorName`, `ActorID="system"`.
- [X] T031 [P] [US2] Extend `internal/session/service/session_service_test.go` and `apikey_service_test.go`: converted methods with no operator identity → system attribution.
- [X] T032 [P] [US2] Extend `internal/{admin,session}/transport/http/middleware_test.go`: blank/whitespace header values → no identity stored (yields system downstream).
- [X] T033 [US2] Write system test `tests/system/us2_system_default_test.go`: mutate without operator headers → `actor.type="system"`, empty name; mixed-traffic loop (alternating with/without headers) → each event matches its own request (SC-002). (Fail first.)

### Implementation for User Story 2

- [X] T034 [US2] Verify the absent-path tests (T030–T032) pass with **no production change** — the `system` default is already produced by the Foundational `Attribution()` helper (T004) and the US1 emit-site conversions (T026–T028), so US2 adds coverage only. Record the verification outcome. If (and only if) an assertion fails, the fix belongs in `pkg/operator` (the attribution default) or the already-converted service files (`internal/admin/service/client_service.go`, `internal/session/service/session_service.go`, `internal/session/service/apikey_service.go`) or the middleware (`internal/{admin,session}/transport/http/middleware.go`) — never in newly-introduced code.
- [X] T035 [US2] Run `tests/system/us2_system_default_test.go` green.

**Checkpoint**: attribution correctly defaults to system; US1 and US2 both pass.

---

## Phase 5: User Story 3 - Carry the operator name through to the audit record (Priority: P2)

**Goal**: The operator name is threaded from request → service command →
emitted audit record, and matches across both services for a paired action.

**Independent Test**: Perform an operator action; confirm `actor.name` is
populated in the emitted record (not dropped between command and record).

### Tests for User Story 3 (write first, MUST fail) ⚠️

- [X] T036 [P] [US3] Extend `internal/admin/service/client_service_test.go` and `internal/session/service/{session_service_test.go,apikey_service_test.go}`: assert the operator `ActorName` set by the service reaches the emitted `audit.Actor.Name` (operator → name; system → empty) — guards against name being dropped.
- [X] T037 [US3] Write system test `tests/system/us3_operator_name_threaded_test.go`: operator action on each service for the same operator `alice` → both emitted records carry `actor.name="alice"` (SC-003); a system action → `actor.name` empty/absent. (Fail first.)

### Implementation for User Story 3

- [X] T038 [US3] Ensure each converted emit site sets `ActorName` from `Attribution()` (covered by T026–T028; add any missing assignment). Make T036 pass.
- [X] T039 [US3] Run `tests/system/us3_operator_name_threaded_test.go` green.

**Checkpoint**: operator name preserved end-to-end and consistent across services.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [X] T040a [P] Add the optional `operator` config block — `operator.name_header` (default `X-Agentkeeper-Operator-Name`) and `operator.email_header` (default `X-Agentkeeper-Operator-Email`) — to the **client-admin** config samples: `deploy/client-admin-config.yaml` and `deploy/kustomize/client-admin/base/configmap.yaml` (keys documented; defaults explicit).
- [X] T040b [P] Add the same optional `operator` config block (`operator.name_header` / `operator.email_header`, same documented defaults) to the **session-manager** config samples: `deploy/session-manager-config.yaml` and `deploy/kustomize/session-manager/base/configmap.yaml`.
- [X] T041 [P] Run `quickstart.md` validation scenarios 1–3 + the config-override check.
- [X] T042 Cross-check all FR-001…FR-009 and SC-001…SC-004 against the implementation (use the Requirement Traceability table in `plan.md`); confirm `pkg/audit` is unchanged (FR-009).
- [X] T043 Run full validation gates: `make fmt` → `make lint` → `make test-unit` → `make test-system` → `make vulncheck`; all green.

**Phase 6 completion notes (2026-06-21)**:

- **T040a/T040b**: Added documented `operator` blocks with explicit defaults to all four deploy samples; env override keys noted in comments.
- **T041**: Scenarios 1–3 validated via system tests `TestUS1_OperatorAttribution`, `TestUS2_SystemDefaultAttribution`, `TestUS3_OperatorNameThreaded` (all PASS). Config-override check validated via `TestLoadConfig_OperatorEnvOverrides` in both `cmd/*/config_test.go` (PASS). Manual curl quickstart not re-run (covered by equivalent system tests).
- **T042**: FR-001…FR-008 traced to implemented middleware/config/attribution/emitter/service sites per `plan.md` Requirement Traceability table. FR-009 confirmed: `pkg/audit` has zero diff on this branch. SC-001…SC-003 covered by dedicated system tests; SC-004 (api-key create/revoke operator attribution) covered by `apikey_service_test.go` operator cases.
- **T043**: `make fmt`, `make lint`, `make test-unit`, `make test-system` — all green. `make vulncheck` reports 7 pre-existing indirect-dep vulnerabilities (`golang.org/x/net`, `golang.org/x/crypto`, `go-jose`) unrelated to this feature — PASS-with-caveat.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup. **Blocks all user stories.**
  Internal order: `pkg/operator` (T003→T004) and domain fields (T005/T006) →
  emitter mapping (T007–T010) and config (T011–T014) → middleware + wiring
  (T015–T020, needs `pkg/operator` and config).
- **US1 (Phase 3)**: depends on Foundational. Service conversions need
  `pkg/operator` (T004), the `ActorName` field (T005/T006), and the emitter
  mapping (T009/T010); the system test needs middleware wiring (T019/T020).
- **US2 (Phase 4)**: depends on Foundational + US1 conversions (shares the
  converted sites). Largely verification + tests.
- **US3 (Phase 5)**: depends on Foundational (emitter mapping) + US1
  conversions (which set `ActorName`).
- **Polish (Phase 6)**: depends on all desired stories.

### User Story Dependencies (DAG — no cycles)

```text
Setup → Foundational → US1 (MVP) → US2
                               └──→ US3
US2, US3 → Polish
```

US2 and US3 are facets layered on the US1 conversions (the spec itself notes
US2 is "the necessary complement" and US3 "builds on the attribution logic").
They remain independently *testable* (distinct system tests), but are not
independently *implementable* before US1 because they share the converted emit
sites. This is inherent to the feature and is called out explicitly here.

### Parallel Opportunities

- Foundational: T005/T006 [P]; T007/T008 [P]; T011/T012 [P]; T013/T014 touch
  different files; T015/T016 [P]; T017/T018 [P]. (T019/T020 each touch a
  service's routes+main — keep within-service serial.)
- US1 tests T021/T022/T023 [P] (different files).
- US2 tests T030/T031/T032 [P].
- Polish T040a/T040b/T041 [P] (different files: client-admin samples, session-manager samples, quickstart run).

---

## Implementation Strategy

### MVP First (US1)

1. Phase 1 Setup → Phase 2 Foundational → Phase 3 US1.
2. **STOP & VALIDATE**: operator-attributed audit events on both services.
3. This is the demonstrable MVP for issue #32 / AC-01.

### Incremental Delivery

1. Foundation ready → US1 (operator attribution, MVP) →
2. US2 (system default + mixed traffic) →
3. US3 (name threaded + cross-service parity) →
4. Polish (deploy samples, quickstart, full gates).

---

## Notes

- Every production change is preceded by a failing unit test (§I); each story
  has a dedicated Testcontainers system test.
- Genuine client/agent/automated events (`session.create`/`refresh`,
  `mcp.identity.*`, `session.expire`) are intentionally **not** converted — see
  the Attribution Scope table in `plan.md`.
- No `pkg/audit` change (FR-009); no new external dependency; no datastore change.
- Cross-service tasks (T024/T025, T033, T037) span both services by design;
  per-service decomposition is noted in the STEP 3 review.
