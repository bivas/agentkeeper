# Tasks: Operator Dashboard BFF — Audit Endpoints

**Input**: Design documents from `specs/025-bff-audit/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/

**Tests**: Tests are **REQUIRED** (Constitution §I — Test-First Delivery). Every unit is written
test-first (failing tests precede implementation), and every user story has at least one
Testcontainers-based system test standing up a real `client-auditor` downstream.

**Organization**: Tasks are grouped by user story. US1 (query) and US3 (export) are priority **P1**;
US2 (live-tail) is **P2**. They are ordered US1 → US2 → US3 for incremental delivery. US1 is the MVP.

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task).
- **[Story]**: `[US1]`/`[US2]`/`[US3]` for user-story tasks only (Setup/Foundational/Polish have none).
- All paths are relative to the repository root.

## Path Conventions

- BFF transport (handlers + observability): `internal/dashboard/transport/http/audit/`.
- Downstream seam (interface + HTTP adapter): `internal/dashboard/audit/`.
- Config (foundation-owned struct, this slice adds a sub-block): `internal/dashboard/config/`.
- Router + entrypoint (foundation-owned, this slice registers into them):
  `internal/dashboard/transport/http/router.go`, `cmd/dashboard-api/main.go`.
- System tests: `tests/system/` with `//go:build system`.
- Deploy: `deploy/kustomize/dashboard-api/base/`.

> **Foundation dependency (#30, `022-bff-meta-identity`) — NOT merged into this branch.** Files
> marked **(foundation #30)** below (`config.go`, `router.go`, `cmd/dashboard-api/main.go`, the
> identity-threading transport, `pkg/httpmw`/`pkg/operator`) are provided by the foundation and are
> registered into here, not created here. Exact internal package names under `internal/dashboard`
> MUST be reconciled with the foundation when branches converge (bounded naming reconciliation, not
> a design change — same pattern `017` used for the then-absent `016`). See plan.md §Structure.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the new package skeletons this slice adds (the two new `internal/dashboard`
packages); everything else is foundation-owned.

- [x] T001 Create new packages `internal/dashboard/transport/http/audit/` (handlers + observability) and `internal/dashboard/audit/` (downstream seam) with package doc files (`internal/dashboard/transport/http/audit/doc.go`, `internal/dashboard/audit/doc.go`), noting the foundation-#30 reconciliation in each doc comment

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The downstream seam (`AuditBackend` interface + `httpAuditBackend` HTTP adapter), the
`downstreams.auditor` config block, and the observability counters/log helpers that ALL user
stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

### Tests first (write failing, then implement)

- [x] T002 [P] Add failing test for the `downstreams.auditor` config sub-block: `base_url` default `http://client-auditor:8088`, `timeout` default `10s`, plus env overrides `AGENTKEEPER_DOWNSTREAMS_AUDITOR_BASE_URL` / `AGENTKEEPER_DOWNSTREAMS_AUDITOR_TIMEOUT` in `internal/dashboard/config/config_test.go`
- [x] T003 [P] Add failing unit tests for `httpAuditBackend` (against an `httptest` stub auditor): `Query` builds `GET <base_url>/v1/events?<rawQuery>` and `Export` builds `GET <base_url>/v1/events/export?<rawQuery>` with the inbound raw query string forwarded **verbatim**; operator-identity headers (`X-Agentkeeper-Operator-*`) + W3C trace context are threaded onto the outbound call; returns `(status, header, body io.ReadCloser, err)` without buffering; connection-refused/timeout surfaces a transport error (mapped to `502` by handlers); **only read paths are called — never `POST /v1/events*`** in `internal/dashboard/audit/http_backend_test.go`
- [x] T004 [P] Add failing unit test asserting the OTel counters `bff_audit_query_total{outcome}` and `bff_audit_export_total{outcome}` are registered with the documented outcome label values (`ok`/`client_error`/`upstream_error`, plus `error` for export mid-stream abort) in `internal/dashboard/transport/http/audit/observability_test.go`

### Implementation

- [x] T005 [P] Define the `AuditBackend` interface — `Query(ctx, rawQuery) (int, http.Header, io.ReadCloser, error)` and `Export(ctx, rawQuery) (int, http.Header, io.ReadCloser, error)` — in `internal/dashboard/audit/backend.go` (research Decision 6: read-only seam, no emitter dependency)
- [x] T006 Implement `httpAuditBackend` over the foundation's identity-threading HTTP transport (calls only `GET /v1/events` and `GET /v1/events/export`, forwards `rawQuery` verbatim, applies the query `timeout` but **no** short deadline for export per research Decision 9) in `internal/dashboard/audit/http_backend.go` — makes T003 pass (depends on T005)
- [x] T007 [P] Add the `downstreams.auditor` sub-block (`base_url`, `timeout`) with viper defaults + env binding to the **(foundation #30)** `dashboard-api` config struct in `internal/dashboard/config/config.go` — makes T002 pass
- [x] T008 [P] Implement the audit observability surface — register `bff_audit_query_total{outcome}` + `bff_audit_export_total{outcome}` counters and the structured-log helpers (`audit.query.proxied`, `audit.export.started`/`completed`/`proxy_read_error`) in `internal/dashboard/transport/http/audit/observability.go` — makes T004 pass

**Checkpoint**: Downstream seam, config block, and observability exist and compile; nothing is wired
into a route yet (no emitter dependency anywhere). User stories can begin.

---

## Phase 3: User Story 1 - Query the audit trail with filters (Priority: P1) 🎯 MVP

**Goal**: An operator queries the audit trail with a rich filter set and gets back matching events,
a continuation cursor, and the query's elapsed time — fanned out to `client-auditor`, no audit event
emitted.

**Independent Test**: Issue `GET /api/audit/events` with several filters set against a real
`client-auditor`; confirm the BFF returns the matching events, a `next_cursor`, and an `elapsed_ms`,
and that no audit event was written.

### Tests for User Story 1 ⚠️ (write first, ensure they FAIL)

- [x] T009 [P] [US1] Add failing handler unit tests (fake `AuditBackend`): inbound `r.URL.RawQuery` (filters + `page_size` + `cursor`) forwarded verbatim to `AuditBackend.Query`; `200` relays the body `{items,next_cursor,elapsed_ms}` unchanged (FR-001/002/003); non-2xx downstream status + JSON error body relayed intact incl. `window_too_large` (FR-008); auditor unreachable (backend transport error) → `502 {"error":"upstream_unavailable"}` (data-model §2.3); no-match → `200 {items:[],next_cursor:""}` (FR-009); **fake backend records that no emitter is ever invoked — zero audit events (FR-007/SC-005)**; `bff_audit_query_total{outcome}` incremented per path in `internal/dashboard/transport/http/audit/handler_test.go`
- [x] T010 [P] [US1] Add failing system test: stand up a real `client-auditor` downstream, ingest a known event set via `POST /v1/events`, call `GET /api/audit/events` with a time window + several filters + `page_size`; assert matching events returned, `next_cursor` non-empty when more results exist, `elapsed_ms` present, and an over-cap window relays `400 window_too_large` in `tests/system/us1_bff_audit_query_test.go` (`//go:build system`)

### Implementation for User Story 1

- [x] T011 [US1] Implement the query `Handler`: fan out via `AuditBackend.Query(ctx, r.URL.RawQuery)`, relay downstream status + JSON body unchanged, map a backend transport error to `502 upstream_unavailable`, emit `bff_audit_query_total{outcome}` + `audit.query.proxied` log; **structurally unwired from any emitter** (FR-007) in `internal/dashboard/transport/http/audit/handler.go` — makes T009 pass (depends on T005, T008)
- [x] T012 [US1] Register `GET /api/audit/events` → query `Handler` on the **(foundation #30)** shared middleware chain in `internal/dashboard/transport/http/router.go`, and construct `httpAuditBackend` (from `cfg.Downstreams.Auditor`) + the handler in `cmd/dashboard-api/main.go` **(foundation #30)** — depends on T006, T007, T011

**Checkpoint**: US1 fully functional — filtered query fans out, relays events + cursor + elapsed_ms,
relays auditor errors, returns 502 on unreachable, emits zero audit events. US1 unit + system tests pass.

---

## Phase 4: User Story 2 - Follow new events live (Priority: P2)

**Goal**: The query accepts a forward `after_id` cursor that returns only events newer than the last
one seen; an idle poll returns an empty page, not an error.

**Independent Test**: Query once to obtain a forward cursor, generate a new event, then query again
with `after_id` and confirm only the newer event is returned; with no new events confirm `items: []`.

> **No new production code expected.** Live-tail is delivered entirely by US1's raw-query forwarding
> (research Decision 1/3): `after_id` rides through verbatim and the auditor implements the forward
> semantics. This phase is therefore **coverage-only** — it proves the passthrough satisfies US2 and
> guards against a future regression that would start parsing/dropping `after_id`.

### Tests for User Story 2 ⚠️ (write first, ensure they FAIL)

- [ ] T013 [P] [US2] Add failing handler unit test (fake `AuditBackend`): an inbound `after_id=…` is forwarded verbatim in the raw query to `AuditBackend.Query` and is **not** parsed/rewritten by the BFF; an idle-poll downstream response (`200 {items:[],next_cursor:"<echoes after_id>"}`) is relayed as `200`, not converted to an error (FR-002, FR-009) in `internal/dashboard/transport/http/audit/handler_test.go`
- [ ] T014 [P] [US2] Add failing system test: against a real `client-auditor`, run a query to capture `next_cursor` as `T`, poll `GET /api/audit/events?...&after_id=T` with no new events → `200 {items:[]}`; ingest one newer matching event; poll again with `after_id=T` → only the newer event(s), oldest-first (FR-002, SC-002) in `tests/system/us2_bff_audit_livetail_test.go` (`//go:build system`)

### Implementation for User Story 2

- [ ] T015 [US2] Add the live-tail regression-guard assertion (no new prod code; locks the US1 passthrough): a table-driven handler test (fake `AuditBackend`) proving — **input** an inbound query string carrying `after_id=<token>` → **output** `AuditBackend.Query` receives that raw query **byte-for-byte unchanged** (assert the captured `rawQuery` equals the inbound `r.URL.RawQuery`, with `after_id` neither parsed, renamed, dropped, nor re-minted); and an idle-poll downstream `200 {items:[],next_cursor:"<echoes after_id>"}` is relayed as `200` with that body intact (not converted to `204`/error). Guards against a future change that starts interpreting `after_id`. Add a one-line handler doc comment pointing to this guard in `internal/dashboard/transport/http/audit/handler_test.go` (asserts the `handler.go` path; depends on T011)

**Checkpoint**: US1 + US2 both pass independently; forward live-tail works through pure passthrough.

---

## Phase 5: User Story 3 - Export filtered results (Priority: P1)

**Goal**: An operator downloads the filtered audit results as a streamed file; the BFF proxies the
auditor's byte stream without buffering, preserves `Content-Type`/`Content-Disposition`, aborts the
connection on a mid-stream failure, and emits no audit event.

**Independent Test**: Request `GET /api/audit/events/export?format=csv&...` against a real
`client-auditor`; confirm the file streams through (no full-set buffering), the content type +
download filename are preserved, the body holds the filtered results, and no audit event is written.

### Tests for User Story 3 ⚠️ (write first, ensure they FAIL)

- [ ] T016 [P] [US3] Add failing export-handler unit tests (fake `AuditBackend`): on downstream `200`, copy `Content-Type` + `Content-Disposition` onto the response and **omit** `Content-Length` (chunked), then stream the body (FR-004/006); pre-stream downstream error (status ≠ 200) read + relayed with correct status before any body byte incl. `unsupported_format`/`window_too_large` (FR-008); auditor unreachable → `502 upstream_unavailable`; empty result → `200` header-only CSV / empty JSONL (FR-009); **mid-stream copy error → `panic(http.ErrAbortHandler)` (no terminating chunk) + `audit.export.proxy_read_error` log + `bff_audit_export_total{outcome="error"}`** (research Decision 5); **no emitter ever invoked — zero audit events (FR-007/SC-005)** in `internal/dashboard/transport/http/audit/export_test.go`
- [ ] T017 [P] [US3] Add failing system test: against a real `client-auditor`, ingest a known set, `GET /api/audit/events/export?format=csv&...` and `format=jsonl&...`; assert `200`, preserved `Content-Type` (`text/csv; charset=utf-8` / `application/x-ndjson`) + `Content-Disposition: attachment; filename="audit-export.<ext>"`, **no** `Content-Length`, and that the body contains exactly the matching events in `tests/system/us3_bff_audit_export_test.go` (`//go:build system`)

### Implementation for User Story 3

- [ ] T018 [US3] Implement the export `Handler`: issue `AuditBackend.Export(ctx, r.URL.RawQuery)`; inspect downstream status first — on ≠ 200 relay status + JSON error body (pre-stream); on `200` copy `Content-Type`/`Content-Disposition`, write `200`, `io.Copy` the body over a small fixed-size buffer with periodic `http.Flusher.Flush()` and never set `Content-Length`; on a mid-stream copy error `panic(http.ErrAbortHandler)` + log `audit.export.proxy_read_error` + `bff_audit_export_total{outcome="error"}`; map unreachable backend → `502 upstream_unavailable`; structurally unwired from any emitter (FR-007) in `internal/dashboard/transport/http/audit/export.go` — makes T016 pass (depends on T005, T008)
- [ ] T019 [US3] Register `GET /api/audit/events/export` → export `Handler` on the **(foundation #30)** shared chain in `internal/dashboard/transport/http/router.go`, and wire the export handler in `cmd/dashboard-api/main.go` **(foundation #30)** — depends on T006, T007, T018

**Checkpoint**: All three user stories pass independently — query, live-tail, and streaming export
with header preservation + mid-stream abort + zero audit events.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [ ] T020 [P] Add the cross-story no-audit-of-audit system test: against a real `client-auditor` with its ingest path observable, exercise a query and an export (US1 + US3 flows) and assert **zero** new audit events were written and the BFF emitted none (FR-007, SC-005) in `tests/system/us_bff_audit_noaudit_test.go` (`//go:build system`)
- [ ] T021 [P] Add the bounded-memory assertion for the export relay path (SC-003 / FR-005): an allocation benchmark (`-benchmem`) or peak-memory check over the streaming copy proving `allocs/op` + `B/op` stay roughly constant and do **not** scale with result-set size (mirrors 017's `BenchmarkFileReader_Read` approach) in `internal/dashboard/transport/http/audit/export_test.go`
- [ ] T022 [P] Add the `dashboard-api` deploy deltas: `downstreams.auditor.base_url: http://client-auditor:8088` in `deploy/kustomize/dashboard-api/base/configmap.yaml` and an **egress** allowance `dashboard-api → client-auditor:8088` in `deploy/kustomize/dashboard-api/base/networkpolicy.yaml` (plan §Kubernetes deployability) — both **(foundation #30)**-owned bases; add only these keys/rules
- [ ] T023 [P] Run the `quickstart.md` validation (Scenarios 1–7: filtered query, live-tail, streamed export + headers, window cap, no-audit-of-audit, mid-stream failure, upstream-unavailable) per `specs/025-bff-audit/quickstart.md`
- [ ] T024 Run the full quality gate: `make fmt && make lint && make test-unit && make test-system && make vulncheck && make build`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies.
- **Foundational (Phase 2)**: depends on Setup; **blocks all user stories**.
- **User Stories (Phases 3–5)**: all depend on Foundational. They are independent of each other:
  - **US1 (P1)**: depends only on Foundational. MVP.
  - **US2 (P2)**: depends on Foundational + US1's `Handler` (T011) — it is coverage-only over the
    same query path and adds no new production code (T015 is a regression-guard test asserting the
    `after_id` passthrough, not a doc-only task).
  - **US3 (P1)**: depends only on Foundational (its own `export.go` handler). Independent of US1/US2.
- **Polish (Phase 6)**: depends on the user stories it exercises (T020 needs US1+US3; T021 needs US3;
  T023/T024 need all desired stories complete). T022 (deploy) depends only on the config block (T007).

### Critical path

T001 → (T002–T004 tests) → (T005/T007/T008 impl, then T006) → T009/T010 → T011 → T012
→ (US2 T013/T014 → T015) ∥ (US3 T016/T017 → T018 → T019) → T020/T021/T022/T023 → T024.

### Within each user story

- Tests are written and MUST FAIL before implementation.
- Seam/config/observability (foundational) before handlers; handlers before route registration/wiring.
- Story complete and independently testable before moving to the next priority.

---

## Parallel Opportunities

- **Foundational tests** T002, T003, T004 are different files → run in parallel.
- **Foundational impls** T005 (backend.go), T007 (config.go), T008 (observability.go) touch different
  files → parallel; T006 (http_backend.go) follows T005.
- **US1 tests** T009 (handler_test.go) and T010 (system test) are different files → parallel.
- **US2 tests** T013 (handler_test.go) and T014 (system test) are different files → parallel.
- **US3 tests** T016 (export_test.go) and T017 (system test) are different files → parallel.
- **US3 is independent of US1/US2** (separate `export.go`) → the whole US3 chain can run in parallel
  with the US1→US2 chain once Foundational completes.
- **Polish** T020, T021, T022, T023 are parallel; T024 runs last.

### Parallel example: Foundational tests

```bash
# Launch the foundational failing-test tasks together (different files):
Task: "T002 config_test.go — downstreams.auditor defaults + env overrides"
Task: "T003 http_backend_test.go — URL build + verbatim raw-query + identity threading + read-only"
Task: "T004 observability_test.go — bff_audit_query_total / bff_audit_export_total registration"
```

---

## Implementation Strategy

### MVP first (User Story 1 only)

1. Complete Phase 1 (Setup) + Phase 2 (Foundational).
2. Complete Phase 3 (US1) — filtered query fan-out with cursor + elapsed_ms + error relay + 502.
3. **STOP and VALIDATE**: run US1 unit + system tests; demo a filtered query.

### Incremental delivery

1. Setup + Foundational → seam + config + observability ready.
2. US1 → filtered query works end-to-end (MVP).
3. US2 → live-tail coverage (pure passthrough, no new prod code).
4. US3 → streaming export with header preservation + mid-stream abort.
5. Polish → no-audit-of-audit system test, bounded-memory assertion, deploy deltas, quickstart, full gate.

### Parallel team strategy

Once Foundational is done: Developer A takes US1 (+US2 coverage); Developer B takes US3 (independent
`export.go`). They converge at Polish.

---

## Notes

- `[P]` = different files, no incomplete-task dependency.
- **Foundation #30 not in this branch — ACCEPTED RISK / CONVERGENCE PREREQUISITE (do NOT merge #30
  here).** T007 (config block), T012/T019 (router + `main.go` wiring), and T022 (kustomize bases)
  register into foundation-owned files (`config.go`, `router.go`, `cmd/dashboard-api/main.go`, the
  kustomize bases). Foundation #30 (`022-bff-meta-identity`) is **intentionally not merged into this
  branch**; this is a deliberate, accepted cross-branch dependency, not an oversight. Exact
  `internal/dashboard` package names + the config struct field path (`cfg.Downstreams.Auditor`) MUST
  be reconciled when branches converge — bounded naming reconciliation, not a design change (plan
  §Structure; same pattern `017` used for the absent `016`). **Convergence prerequisite**: #30 MUST
  land before these foundation-owned tasks (T007/T012/T019/T022) can move past placeholder skeletons;
  until then they may target placeholders, and merge of this slice is gated on that reconciliation.
- **No audit-of-audit is structural** (FR-007/SC-005): the audit handlers and `httpAuditBackend` have
  **no** dependency on any emitter and call only the auditor's read endpoints — asserted in the US1
  handler test (T009), the export handler test (T016), and the cross-story system test (T020).
- **Raw-query forwarding** (research Decision 1): the BFF never parses filters, cursors, `page_size`,
  or `format`; the window cap (FR-008) and all validation are relayed from the auditor (Decision 2).
- Constitution gate (§I): every unit test is written before its implementation; each user story has a
  Testcontainers/`httptest` system test under `tests/system/` (`//go:build system`).
- No new external Go dependencies (plan §Primary Dependencies); reuses the foundation's
  identity-threading transport, `pkg/httpmw`, and `pkg/operator`.
