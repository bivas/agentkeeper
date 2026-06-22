# Tasks: Operator Dashboard BFF — Meta Endpoints & Operator Identity

**Input**: Design documents from `specs/022-bff-meta-identity/`

**Prerequisites**: `plan.md` (required), `spec.md` (user stories), `research.md`, `data-model.md`, `contracts/`

**Tests**: REQUIRED. The constitution (§I Test-First Delivery) mandates unit
tests written before production code and at least one Testcontainers system
test per user story. All test tasks below precede their implementation tasks
and MUST fail first.

**Organization**: Tasks are grouped by user story. Phase 1–2 are
shared/foundational and block all stories. Phases 3+ are in priority order
(P1 first), adjusted only where a hard dependency requires it (see the
Dependencies section: US5's downstream injector is built before US4's roles
client consumes it, and US5's end-to-end check rides US4's only downstream
call).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: may run in parallel (different files, no incomplete dependency)
- **[Story]**: user story the task serves (Setup/Foundational/Polish have none)
- Every task names an exact file path.

## Path Conventions

Single Go module rooted at the repository. New BFF service under
`cmd/dashboard-api/`; reusable BFF internals under `internal/dashboard/`
(`identity/`, `transport/http/`, `upstream/admin/`); system tests under
`tests/system/` (`//go:build system`); deploy assets under `deploy/`. Existing
backend services and `web/dashboard/` are untouched.

---

## Phase 1: Setup (Shared baseline)

**Purpose**: Confirm a green baseline and create the new service/package skeleton.

- [ ] T001 Confirm baseline: run `make fmt lint test-unit build` and record the current green state (no code change).
- [ ] T002 [P] Create the new directories `cmd/dashboard-api/`, `internal/dashboard/identity/`, `internal/dashboard/transport/http/`, and `internal/dashboard/upstream/admin/` (empty, ready for the phases below).

---

## Phase 2: Foundational (Blocking prerequisites for ALL user stories)

**Purpose**: The stateless service skeleton every story depends on — config,
OTel wiring, JSON/error helpers, the chi router + middleware chain (with an
injected seam for the identity middleware and handlers), liveness/readiness
endpoints (readiness behind a checker seam), and the composition root.

**⚠️ CRITICAL**: No user story phase (3+) may begin until this phase is complete.

### Configuration (`contracts/config.md`, `data-model.md` §4)

- [ ] T003 [P] Write `cmd/dashboard-api/config_test.go`: assert defaults (`server.address` `:8084` + timeouts; `operator.name_header`/`email_header`; `operator.downstream.name_header`/`email_header`; `operator.dev.enabled=false`; `upstream.client_admin.base_url`/`timeout=5s`; `log`; `otel`), `AGENTKEEPER_*` env overrides (`.`→`_` replacer), and fail-fast validation (dev.enabled⇒dev.name non-blank; base_url required & parseable; `1s ≤ timeout ≤ 30s`). (Fail first.)
- [ ] T004 Implement `cmd/dashboard-api/config.go`: `AppConfig` (`Server`, `Operator{NameHeader,EmailHeader,Downstream{NameHeader,EmailHeader},Dev{Enabled,Name,Email}}`, `Upstream{ClientAdmin{BaseURL,Timeout}}`, `Log`, `OTel`), viper defaults, `AGENTKEEPER_` env binding, and `Validate()`. Mirror `cmd/client-admin/config.go`. Make T003 pass.

### OpenTelemetry providers (research R10)

- [ ] T005 [P] Write `cmd/dashboard-api/otel_test.go` mirroring `cmd/client-admin/otel_test.go` (provider construction + clean shutdown; disabled-mode no-op). (Fail first.)
- [ ] T006 [P] Implement `cmd/dashboard-api/otel.go`: meter + tracer providers (stdout exporters, `service_name=dashboard-api`) mirroring `cmd/client-admin/otel.go`. Make T005 pass.

### Transport baseline (`contracts/meta-endpoints.md` §Cross-cutting)

- [ ] T007 [P] Write `internal/dashboard/transport/http/response_test.go`: JSON writer sets `application/json; charset=utf-8` + status; error envelope shape `{"error","message"}`; 404 `not_found` / 405 `method_not_allowed` helpers. (Fail first.)
- [ ] T008 Implement `internal/dashboard/transport/http/response.go`: `writeJSON` + `errorResponse` envelope mirroring `internal/admin/transport/http/response.go`. Make T007 pass.
- [ ] T009 [P] Write `internal/dashboard/transport/http/health_test.go`: `/healthz`→`200 {"status":"healthy"}`; `/readyz`→`200 {"status":"ready"}` when the injected checker returns nil, `503 {"status":"not_ready","reason":...}` when it errs (fake `ReadinessChecker`). (Fail first.)
- [ ] T010 Implement `internal/dashboard/transport/http/health.go`: `HealthzHandler` + `ReadyzHandler` behind a narrow `ReadinessChecker` interface (`Check(ctx) error`); concrete client-admin checker wired later in US4. Make T009 pass.
- [ ] T011 [P] Write `internal/dashboard/transport/http/router_test.go`: `NewRouter` applies the chain `otelhttp → RealIP → RequestID → operator-identity(seam) → RequestLogging → PanicRecovery`; registers `/api/me`, `/api/roles`, `/healthz`, `/readyz`; unknown route→404 envelope; wrong method→405 envelope; JSON content type. Use a no-op identity middleware + stub handlers. (Fail first.)
- [ ] T012 Implement `internal/dashboard/transport/http/router.go`: `NewRouter(deps)` building the chi router, middleware chain, and route table, taking the identity middleware, `MeHandler`, `RolesHandler`, and readiness checker as injected dependencies. Make T011 pass.

### Composition root (research R10)

- [ ] T013 Implement `cmd/dashboard-api/main.go` skeleton: cobra root with `--config`; viper load (`config.go`) + `Validate()`; zap logger; OTel providers (`otel.go`); construct `http.Server` from `NewRouter` (health wired now; identity middleware + `me`/`roles` handlers wired in later phases); signalled graceful shutdown using `server.shutdown_timeout`. Mirror `cmd/client-admin/main.go`.

**Checkpoint**: `make build` produces `dashboard-api`; it serves `/healthz`/`/readyz`, validates config, and emits OTel. User stories can begin.

---

## Phase 3: User Story 1 - Identify the signed-in operator (Priority: P1) 🎯 MVP

**Goal**: With proxy-supplied operator identity on the request, `GET /api/me`
returns the operator's name (and email when present) sourced from request
context — no audit event, no I/O.

**Independent Test**: Call `/api/me` with `X-Agentkeeper-Operator-Name` (and
optionally `…-Email`) present → returns that name and email; name-only → email
`""`. (`contracts/meta-endpoints.md` §`/api/me`; SC-003.)

### Tests for User Story 1 (write first, MUST fail) ⚠️

- [ ] T014 [P] [US1] Write `internal/dashboard/identity/middleware_test.go` (present-identity cases): usable proxy identity (name+email; name-only) → `operator.FromContext` populated + `next` called; sanitization parity with `pkg/httpmw` (trim; value >128 bytes or non-printable/non-ASCII → that field absent; name-only still usable). (Fail first.)
- [ ] T015 [P] [US1] Write `internal/dashboard/transport/http/handler_test.go` (`MeHandler`): identity in ctx → `200 {"name","email"}`; name-only identity → `"email":""`. (Fail first.)
- [ ] T016 [US1] Write `tests/system/us1_bff_me_identity_test.go` plus the shared harness `tests/system/bff_helpers_test.go` (boots the `dashboard-api` router via `httptest`; provides a real client-admin on a PostgreSQL Testcontainer for later stories): `/api/me` with proxy name+email → both returned; name-only → email `""`. (`//go:build system`; fail first.) → SC-003.

### Implementation for User Story 1

- [ ] T017 [US1] Implement `internal/dashboard/identity/middleware.go` `Mw(cfg, logger, metrics)`: read + sanitize the two configurable inbound headers by **exporting and reusing the shared sanitizer** — promote `pkg/httpmw.sanitizeOperatorValue` to the exported `pkg/httpmw.SanitizeOperatorValue` and call it directly (also reuse the exported `pkg/httpmw.DefaultOperator*Header` constants), so the rule stays single-sourced with feature 019; do **not** re-implement the rule and do **not** reference the unexported symbol (see review note S1); usable identity → `operator.WithIdentity` + `next`; add `operator_present`/`operator_name` to the request log. (Present-identity branch only; reject/dev added in US2/US3.) Make T014 pass.
- [ ] T018 [US1] Implement `MeHandler` in `internal/dashboard/transport/http/handler.go`: read `operator.FromContext`, write `{"name","email"}` (email `""` when absent); no audit, no I/O. Make T015 pass.
- [ ] T019 [US1] Wire the identity middleware (with `cfg.Operator`, logger, metrics) and the `/api/me` route into `NewRouter` and `cmd/dashboard-api/main.go`. Run T016 green.

**Checkpoint**: `/api/me` returns the proxy-supplied operator (demonstrable MVP).

---

## Phase 4: User Story 2 - Reject unauthenticated requests in production (Priority: P1)

**Goal**: In production mode (dev-operator disabled), an identity-less request
is rejected `401` before any handler runs, so no downstream call is made.

**Independent Test**: With dev mode off, call any `/api/*` endpoint without
identity (and with blank/whitespace-only identity) → `401`; confirm the
upstream client-admin received no call. (`contracts/operator-identity.md`
truth table row 2; SC-001.)

### Tests for User Story 2 (write first, MUST fail) ⚠️

- [ ] T020 [P] [US2] Extend `internal/dashboard/identity/middleware_test.go`: dev disabled + no usable identity (absent; blank/whitespace-only values treated as absent) → `401 {"error":"unauthorized","message":"operator identity required"}`, `next` NOT called, rejection counter incremented; header values never logged. (Fail first.)
- [ ] T021 [US2] Write `tests/system/us2_bff_reject_unauthenticated_test.go`: production mode, identity-less `/api/me` and `/api/roles` → `401`; assert the client-admin stand-in received **zero** calls. (`//go:build system`; fail first.) → SC-001.

### Implementation for User Story 2

- [ ] T022 [US2] Add the production-reject branch to `internal/dashboard/identity/middleware.go` (dev disabled + absent → write `401` envelope, short-circuit without calling `next`, increment the rejection counter) and define `Metrics` (the rejection counter) in `internal/dashboard/identity/metrics.go`. Make T020 pass.
- [ ] T023 [US2] Construct the rejection-counter `Metrics` from the OTel meter and pass it into the identity middleware in `cmd/dashboard-api/main.go`. Run T021 green.

**Checkpoint**: production rejects identity-less requests with `401` and no downstream call.

---

## Phase 5: User Story 3 - Local development without a proxy (Priority: P2)

**Goal**: With the opt-in dev-operator enabled, an identity-less request is
served as the configured synthetic operator; the relaxed mode is announced
exactly once at startup; a proxy-supplied identity still wins.

**Independent Test**: Start with `operator.dev.enabled=true` + a name; an
identity-less `/api/me` → synthetic operator; startup logs the relaxed mode
once. (`contracts/operator-identity.md` truth table row 4; SC-006.)

### Tests for User Story 3 (write first, MUST fail) ⚠️

- [ ] T024 [P] [US3] Write `internal/dashboard/identity/resolver_test.go`: dev config → synthetic `operator.Identity{dev.name,dev.email}`; `enabled=true` + blank/whitespace name → validation error (fail-fast). (Fail first.)
- [ ] T025 [P] [US3] Extend `internal/dashboard/identity/middleware_test.go`: dev enabled + no usable identity → context = synthetic identity + `next`; dev enabled + usable proxy identity → proxy wins (synthetic only fills the gap). (Fail first.)
- [ ] T026 [US3] Write `tests/system/us3_bff_dev_operator_test.go`: dev enabled, identity-less `/api/me` → synthetic operator returned; assert the startup announcement (warn) was logged exactly once (capture the zap logs). (`//go:build system`; fail first.) → SC-006.

### Implementation for User Story 3

- [ ] T027 [US3] Implement `internal/dashboard/identity/resolver.go`: build the synthetic `operator.Identity` from `DevOperatorConfig` and expose the non-blank-name validation used at startup. Make T024 pass.
- [ ] T028 [US3] Add the dev-synthesis branch to `internal/dashboard/identity/middleware.go` (absent + `dev.enabled` → inject synthetic identity; preserve proxy precedence). Make T025 pass.
- [ ] T029 [US3] In `cmd/dashboard-api/main.go`: log the one-time relaxed-mode announcement (warn, including the synthetic operator name) when `operator.dev.enabled`, and ensure `config.Validate()` fails fast on a blank `dev.name` when enabled. Run T026 green.

**Checkpoint**: dev-operator synthesizes identity on localhost and is announced once at startup.

---

## Phase 6: User Story 5 - Thread operator identity to backend services (Priority: P1)

**Goal**: Deliver the reusable downstream injector — the shared primitive
(FR-010) every BFF→backend call uses to convey the operator identity so backend
services attribute their audit events. (Built before US4 because US4's roles
client is its first consumer; end-to-end verification rides US4's call — T035.)

**Independent Test (unit)**: Given a context with an operator identity and an
outbound request, the configured outbound headers are set (synthetic threaded
identically; empty fields omitted; no identity → no-op). (`contracts/downstream-threading.md`; SC-002.)

### Tests for User Story 5 (write first, MUST fail) ⚠️

- [ ] T030 [P] [US5] Write `internal/dashboard/identity/downstream_test.go`: identity in ctx → sets the configured outbound name/email headers; no identity → no-op; empty email omitted; outbound header names configurable independently of inbound; synthetic (dev) identity threaded identically to proxy-supplied. (Fail first.)

### Implementation for User Story 5

- [ ] T031 [US5] Implement `internal/dashboard/identity/downstream.go` `InjectDownstream(ctx, req *http.Request, names DownstreamHeaders)`: read `operator.FromContext`; when present set `names.NameHeader`/`names.EmailHeader` (omit empties); no-op when absent. Make T030 pass.

**Checkpoint**: the reusable downstream injector exists and is unit-tested (FR-009/FR-010 primitive); its end-to-end proof is T035 in Phase 7.

---

## Phase 7: User Story 4 - Provide the role catalog for assignment (Priority: P2)

**Goal**: `GET /api/roles` reads through to client-admin `GET /v1/roles`,
returns the catalog verbatim, threads operator identity downstream (via the
US5 injector), surfaces upstream failure as `502` (never a fabricated catalog),
and emits no audit event; `/readyz` becomes dependency-aware.

**Independent Test**: Seed roles in client-admin → `/api/roles` returns the
identical set; stop client-admin → `502`, no fabricated/partial catalog.
(`contracts/meta-endpoints.md` §`/api/roles`; `contracts/downstream-threading.md`; SC-004.)

### Tests for User Story 4 (write first, MUST fail) ⚠️

- [ ] T032 [P] [US4] Write `internal/dashboard/upstream/admin/client_test.go` (httptest-backed): `ListRoles` decodes `{"roles":[{"id","name","createdAt"}]}` **verbatim** (no reorder/filter/default) on 200; non-200 / transport error / undecodable body / context cancel → wrapped `ErrClientAdminUnavailable`; bounded body read (`io.LimitReader`); W3C trace context injected + call-duration histogram recorded; `InjectDownstream` invoked (assert outbound `X-Agentkeeper-Operator-*` present); `HealthCheck` probes client-admin `/healthz`. (Fail first.)
- [ ] T033 [P] [US4] Extend `internal/dashboard/transport/http/handler_test.go` (`RolesHandler`): `RoleCatalog` success → `200` faithful mirror `{"roles":[...]}`; `RoleCatalog` error → `502 {"error":"upstream_unavailable",...}`; no audit event. (Fail first.)
- [ ] T034 [US4] Write `tests/system/us4_bff_roles_readthrough_test.go`: seed roles in a real client-admin (PostgreSQL Testcontainer, via `bff_helpers_test.go`) → `/api/roles` mirrors the catalog exactly (SC-004); client-admin down → `502`, no fabricated catalog (FR-013). (`//go:build system`; fail first.) → SC-004.
- [ ] T035 [US5] Write `tests/system/us5_bff_downstream_threading_test.go`: a `/api/roles` request carrying operator headers results in the captured downstream client-admin request carrying the same `X-Agentkeeper-Operator-*`; a synthetic dev operator threads identically (US5 AC#2). (`//go:build system`; fail first; **depends on the US4 roles client T036**.) → SC-002.

### Implementation for User Story 4

- [ ] T036 [US4] Implement `internal/dashboard/upstream/admin/client.go`: `RoleCatalog`/`Role` types + `Client.ListRoles(ctx)` (build `GET {base_url}/v1/roles`, call `identity.InjectDownstream` from US5, inject W3C trace + span + duration histogram, bounded body read, verbatim decode, wrapped `ErrClientAdminUnavailable` on any failure) + `HealthCheck(ctx)`. Model on `internal/broker/client/admin/client.go`. Make T032 pass.
- [ ] T037 [US4] Implement `RolesHandler` in `internal/dashboard/transport/http/handler.go` against the narrow `RoleCatalog` interface: success → `200` mirror; error → `502` envelope; no audit. Make T033 pass.
- [ ] T038 [US4] Wire the admin client + `/api/roles` route + the concrete `/readyz` `ReadinessChecker` (admin `HealthCheck`) into `NewRouter` and `cmd/dashboard-api/main.go` (construct the client from `cfg.Upstream.ClientAdmin`). Run T034 + T035 green.

**Checkpoint**: `/api/roles` mirrors client-admin, identity is threaded downstream end-to-end, and readiness reflects the upstream dependency.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Deployability (constitution §Delivery), no-audit verification, and the full validation gates.

- [ ] T039 [P] Add `deploy/dashboard-api-config.yaml` (sample config matching `contracts/config.md` schema + defaults).
- [ ] T040 [P] Add `deploy/kustomize/dashboard-api/base/`: `configmap.yaml` (same schema), `deployment.yaml` (EXPOSE 8084, `/healthz` liveness, `/readyz` readiness), `service.yaml` (name `dashboard-api`, port 8084 — the name the SPA nginx proxies to), `kustomization.yaml`.
- [ ] T041 Update `Dockerfile`: add the `cmd/dashboard-api` builder line + `FROM runtime AS dashboard-api` target (EXPOSE 8084).
- [ ] T042 Update `Makefile`: add `DASHBOARDAPI_BINARY`/`DASHBOARDAPI_CMD` and `build` / `docker-dashboard-api` / `kind-*` plumbing.
- [ ] T043 [P] Verify SC-005 (no audit events): confirm `dashboard-api` wires no auditor and that `/api/me` + `/api/roles` emit none, and that client-admin's `GET /v1/roles` read emits none (assert in the US4 system test / inspect the client-admin audit log).
- [ ] T044 Run the quickstart §A automated gates from the worktree root: `make fmt` → `make lint` → `make test-unit` → `make test-system` → `make vulncheck` → `make build`; all green.
- [ ] T045 Cross-check FR-001…FR-013 and SC-001…SC-006 against the implementation (use `plan.md` + `quickstart.md` traceability); confirm no `pkg/audit`/backend-service changes and no new external Go dependency. **Negative requirements** FR-011 (all operators equal — no per-operator authorization) and FR-012 (no password/cookie/session/IAM surface) are satisfied **by absence**: this task verifies no such authorization logic, login surface, or identity store exists (there is no positive behavior to unit/system test, so the cross-check is their verification).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup. **Blocks all user stories.**
  Internal order: config (T003→T004) and OTel (T005→T006) and transport
  helpers (T007→T008, T009→T010) are independent; the router (T011→T012)
  depends on response + health; the composition root (T013) depends on config,
  OTel, and the router.
- **US1 (Phase 3)**: depends on Foundational. The middleware (T017) and
  `MeHandler` (T018) need `pkg/operator` + the router seam; the system test
  (T016) needs the router wired (T019).
- **US2 (Phase 4)**: depends on US1 — it extends the same `middleware.go` /
  `middleware_test.go` with the reject branch.
- **US3 (Phase 5)**: depends on US1 (extends the same middleware) + adds the
  resolver; independent of US4/US5.
- **US5 (Phase 6)**: depends on Foundational only — the injector unit is
  self-contained. Placed before US4 because US4's client consumes it.
- **US4 (Phase 7)**: depends on Foundational + **US5 injector (T031)**. The
  US5 end-to-end test (T035) depends on the US4 roles client (T036).
- **Polish (Phase 8)**: depends on all desired stories (T044 runs all gates).

### User Story Dependencies (DAG — no cycles)

```text
Setup → Foundational ─┬─→ US1 ─┬─→ US2
                      │        └─→ US3
                      └─→ US5(injector T031) ─→ US4(client T036) ─→ US5(e2e T035)
US2, US3, US4, US5 → Polish
```

**Acyclic.** Note the US5 story spans two phases by design: its reusable
**injector (T030/T031)** lands in Phase 6 (depends only on Foundational),
while its **end-to-end proof (T035)** lands in Phase 7 because the only
BFF→backend downstream call in this slice is the US4 roles read-through. The
task-level graph `T031 → T036 → T035` is a straight line — no cycle. This is
the single intentional priority/dependency adjustment: US5 (P1) is sequenced
around US4 (P2) because US4 is US5's only in-slice consumer.

### Within Each User Story

- Tests are written first and MUST fail before implementation (§I).
- Middleware/resolver before handler wiring; client before handler before route wiring.
- Story complete (its system test green) before moving on.

### Parallel Opportunities

- **Foundational**: T003/T005/T007/T009/T011 (test authoring, different files)
  are [P]; T006 [P]. Implementations T004/T008/T010/T012/T013 are serialized by
  their seams.
- **US1**: T014/T015 [P] (different files); T016 after.
- **US3**: T024/T025 [P] (different files).
- **US4**: T032/T033 [P] (different files); T034/T035 after their impl.
- **Polish**: T039/T040/T043 [P] (different files); T041/T042 touch
  `Dockerfile`/`Makefile` (keep serial).
- Caution — these files are touched by multiple phases and MUST stay serial
  across phases: `internal/dashboard/identity/middleware.go` &
  `…/middleware_test.go` (US1→US2→US3), `internal/dashboard/transport/http/handler.go`
  & `…/handler_test.go` (US1→US4), `internal/dashboard/transport/http/router.go`
  and `cmd/dashboard-api/main.go` (Foundational→US1→US2→US3→US4).

---

## Implementation Strategy

### MVP First (US1)

1. Phase 1 Setup → Phase 2 Foundational → Phase 3 US1.
2. **STOP & VALIDATE**: `/api/me` returns the proxy-supplied operator.
3. This is the demonstrable MVP (identity widget data + AC-02 foundation).

### Incremental Delivery

1. Foundation ready → US1 (`/api/me`, MVP) →
2. US2 (production reject — security gate) →
3. US3 (dev-operator for localhost) →
4. US5 injector → US4 (`/api/roles` read-through + downstream threading proven) →
5. Polish (deploy assets, no-audit verification, full gates).

### Parallel Team Strategy

After Foundational, one developer can take the identity-middleware track
(US1→US2→US3, same files — keep serial) while another takes the
upstream/roles track (US5 injector → US4 client/handler/routes). They converge
at T038 (router/main wiring) and T035 (the cross-track e2e test).

---

## Notes

- Every production change is preceded by a failing unit test (§I); each user
  story has a dedicated `//go:build system` Testcontainers test (US1 T016,
  US2 T021, US3 T026, US4 T034, US5 T035).
- The BFF is stateless: **no database, no auditor, no audit events** in this
  slice (FR-008/SC-005). It reuses `pkg/operator` and the `pkg/httpmw` header
  constants so the wire contract stays single-sourced with feature 019.
- **Review note S1** (resolved — decision recorded): the design says inbound
  sanitization is "single-sourced" with `pkg/httpmw`, but
  `pkg/httpmw.sanitizeOperatorValue` is currently **unexported**. The chosen
  approach (T017) is to **export it as `pkg/httpmw.SanitizeOperatorValue`
  (promoting the unexported `sanitizeOperatorValue`) and reuse it directly**,
  preserving a single source of truth. Re-implementing the rule byte-for-byte
  was rejected because it would risk drift from feature 019.
- US4's admin client invokes the US5 injector (T031) — do not wire `/api/roles`
  before the injector exists.
- No `pkg/audit` change, no backend-service change, no new external Go
  dependency (FR-010 reuse only).
