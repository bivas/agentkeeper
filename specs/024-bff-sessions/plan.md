# Implementation Plan: Operator Dashboard BFF — Sessions Endpoints

**Branch**: `024-bff-sessions` | **Date**: 2026-06-22 | **Spec**: [`spec.md`](./spec.md)

**Input**: Feature specification from `/specs/024-bff-sessions/spec.md`

## Summary

Add the **Sessions slice** of the Operator Dashboard BFF: two routes served by the
dashboard-api BFF (`:8084`, `/api/*`). `GET /api/sessions` is a read that fans out
to session-manager's flat session list (Wave 1) and **aggregates it into one
summary row per client** (count + earliest-created / latest-expiry /
latest-activity / latest-rotation timestamps), with opaque cursor paging over
groups and **no audit event**. `DELETE /api/sessions/{sessionId}` fans out to
session-manager's per-session revoke, conveys the acting operator's identity
downstream, and records a **BFF operator-intent audit event** (`session.revoke`,
session target) paired by a shared correlation id to the underlying service event
— recorded even when the downstream call fails, with a result that reflects the
real outcome.

Technical approach (from research): the slice is a thin, **stateless** package
(`internal/dashboard/sessions/`) that **composes onto the BFF meta/identity
foundation** (`#30` / `022-bff-meta-identity`) for the server, operator-identity
extraction, and downstream identity-threading. Client display names (absent from
the session list) are resolved best-effort via a second fan-out to client-admin
`GET /v1/clients`. See [`research.md`](./research.md) for all decisions.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution).

**Primary Dependencies**: existing repo deps only — chi (router), viper (config),
zap (logging), OpenTelemetry SDK (metrics/traces), cobra (CLI), `google/uuid`,
`pkg/audit` (audit emission), `pkg/operator` (`Attribution()`), `pkg/httpmw`
(operator-identity middleware), `net/http` (downstream clients), testify +
Testcontainers-go (tests). **No new external dependencies.**

**Storage**: None. The BFF is stateless; all session state stays in
session-manager. The only persisted artifact is the audit JSONL written via
`pkg/audit` (file sink + best-effort HTTP sink to client-auditor).

**Testing**: Go `testing` + `testify` unit tests; Testcontainers-go system tests
(`//go:build system`) standing up real session-manager + client-admin +
PostgreSQL + client-auditor (and the BFF process) — one per user story.

**Target Platform**: Linux container on Kubernetes; the dashboard-api BFF process
(deployment owned by the foundation `#30`); this slice adds routes + config keys.

**Project Type**: Web-service slice (backend-for-frontend) added to an existing Go
microservice repository.

**Performance Goals**: Bounded per-page work — group paging consumes downstream
session pages without loading the full dataset (research R3); name resolution is a
single batched client-admin call per page. The best-effort name-resolution call is
bounded by a tight default timeout of **2s** (config key
`dashboard.sessions.name_resolution_timeout`, overridable); on timeout the group's
`clientName` degrades to its `clientId` and the read still returns `200` (R5).
No specific latency SLO is set by the spec; reuse the platform's existing
request-handling envelope.

**Constraints**: Downstream `GET /v1/sessions` **requires** `start`+`end` and
rejects windows `> 7 days` — the BFF always supplies a valid (default trailing
7-day) window. Reads emit **zero** audit events (FR-008/SC-005). Mutations must
never report success on a real downstream failure (Principle V).

**Scale/Scope**: Two routes, one application service, three narrow downstream
client interfaces, one opaque cursor codec, one operator-intent audit emitter.

**Key dependencies & assumptions**:
- **D1 (blocking for implementation)** — the BFF foundation (`#30` /
  `022-bff-meta-identity`) is **not present in this branch** (`specs/` here ends at
  `021`). It must be merged/rebased into the working branch before this slice can
  build, run, or pass its system suite. The plan is written against the
  foundation's seams (server, operator extraction, downstream threading).
  In particular, the repo `make build` does **not** build `cmd/dashboard-api`
  today; `#30` owns adding a `dashboard-api` build target (e.g. `build-dashboard`)
  to the root `Makefile`. This slice's `make build` gate (quickstart §"Build &
  gates", tasks `T029`) depends on that target landing — it is a documented
  cross-branch dependency, not a defect fixed in this slice.
- **A1 (non-blocking, superseded by `032-session-rotated-at`)** — `latestRotationAt` was
  sourced from `max(lastActivityAt)` because the session-list item exposed no dedicated
  rotation timestamp (R4); `032-session-rotated-at` added that field, and the BFF now
  computes `latestRotationAt = max(rotatedAt)` (see `specs/024-bff-sessions/research.md` R4
  closure note). This plan reflects the point-in-time design, not current behavior.
- **A2 (non-blocking, superseded by `031-revoke-correlation-id` (issue #42))** —
  session-manager now stamps Event B's `correlationId` from the propagated
  request id via `pkg/httpmw/correlation.go` and
  `internal/session/service/audit_emitter.go` (see `specs/024-bff-sessions/research.md`
  R6 closure note). This plan reflects the point-in-time design, not current
  behavior.

## Constitution Check

*GATE: re-evaluated after Phase 1 design — still PASS.*

| Principle | Verdict | Evidence |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS | TDD: unit tests precede grouping/aggregation, cursor codec, defaulting, name-join+fallback, outcome→status mapping, and operator-intent emission (incl. failure path). One Testcontainers system test **per user story** with realistic deps (session-manager + client-admin + Postgres + client-auditor) — research R10. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Stateless thin fan-out; no storage; reuses foundation server + `pkg/{audit,operator,httpmw}`; no new deps. Two necessary complexities (second name fan-out, group-cursor buffering) are required by FR-002 / FR-003 and justified below — neither adds speculative abstraction. |
| **III. Explicit Layer Boundaries** | ✅ PASS | transport (handlers) ↔ application (grouping/revoke service) ↔ infrastructure (HTTP fan-out clients). No business logic in handlers or clients; grouping lives in the application layer, not in session-manager. |
| **IV. Interface-Driven Composition** | ✅ PASS | Narrow seams introduced only at real boundaries: `SessionLister`, `SessionRevoker`, `ClientNamer`, and the `audit.Auditor` already in the repo. Used for fakes in unit tests and substitution — not speculative. |
| **V. Security, Errors, Observability** | ✅ PASS | Operator attribution via `pkg/operator`; identity threaded downstream (FR-007); operator-intent event always recorded with truthful result, never silent success (FR-006); reads emit no audit (FR-008). OTel spans + call-duration metrics on every fan-out; structured zap logs; platform error envelope. |
| **Technical Standards** | ✅ PASS | Go + chi + viper + zap + OTel + cobra + testify + Testcontainers; `make` gates (`fmt`/`lint`/`test`/`test-system`/`vulncheck`); K8s-deployable (foundation-owned deployment; slice adds routes + config). |

**Initial gate (pre-Phase 0)**: PASS — no violations; the only unknowns were the
research items, now resolved in `research.md`.

**Post-design gate (after Phase 1)**: PASS — design introduces no new violations;
no entry required in Complexity Tracking that is unjustified (see below).

## Project Structure

### Documentation (this feature)

```text
specs/024-bff-sessions/
├── plan.md              # This file
├── research.md          # Phase 0 — decisions R1–R10 + assumptions A1/A2
├── data-model.md        # Phase 1 — in-memory entities, aggregation, cursor
├── quickstart.md        # Phase 1 — validation scenarios mapped to FR/SC
├── contracts/           # Phase 1
│   ├── bff-sessions-api.md       # GET /api/sessions, DELETE /api/sessions/{id}
│   ├── downstream-fanout.md      # consumer contracts for the 3 Wave 1 endpoints
│   └── operator-intent-audit.md  # paired audit trail + shared correlation
└── tasks.md             # Phase 2 — created by /speckit-tasks (NOT here)
```

### Source Code (repository root)

```text
cmd/dashboard-api/                 # BFF binary (OWNED BY FOUNDATION #30)
└── main.go                        # this slice: register sessions routes + config keys

internal/dashboard/sessions/       # THIS SLICE (new package)
├── handler.go                     # GET /api/sessions, DELETE /api/sessions/{id}
├── service.go                     # grouping + revoke application logic
├── group.go                       # aggregation (min/max) + complete-group emission
├── cursor.go                      # opaque GroupCursor encode/decode
├── audit.go                       # operator-intent event builder/emitter (pkg/audit)
├── clients.go                     # SessionLister / SessionRevoker / ClientNamer HTTP clients
├── routes.go                      # RegisterRoutes(r chi.Router, …) seam onto the foundation
└── *_test.go                      # table-driven unit tests (fakes for the 3 seams + auditor)

internal/dashboard/                # foundation packages (server, operator extraction,
                                   # downstream threading) — consumed, not created here

tests/system/
├── us1_bff_sessions_grouped_test.go   # US1 — grouped read + zero audit (//go:build system)
└── us2_bff_session_revoke_test.go     # US2 — revoke + paired audit (+ failure variant)

pkg/audit, pkg/operator, pkg/httpmw # reused unchanged

deploy/kustomize/dashboard-api/    # OWNED BY FOUNDATION #30 (this slice adds no deployment)
```

**Structure Decision**: Single self-contained slice package
`internal/dashboard/sessions/` plus a `RegisterRoutes` seam, mounted into the
foundation's BFF binary `cmd/dashboard-api`. This mirrors how Wave 1 endpoints were
added to existing service routers and keeps the slice independently testable
(narrow interfaces + fakes for unit tests; real dependencies for system tests).
The fan-out HTTP clients follow the existing `internal/session/registry.Client`
pattern (bounded timeout, OTel span, call-duration metric).

## Complexity Tracking

No constitution violations require justification. Two design choices add necessary
(non-speculative) complexity and are recorded for transparency:

| Choice | Why needed | Simpler alternative rejected because |
|---|---|---|
| Second fan-out to client-admin for `displayName` | FR-002 requires the client **name**, which the session-list path does not carry | Treating `clientId` as the name violates FR-002; used only as the degraded fallback (R5) |
| Opaque `GroupCursor` buffering partial groups across session pages | FR-003 needs group-level paging over a session-level downstream cursor with no gaps/dupes (SC-001) | Loading the whole window in memory is unbounded for busy windows and defeats downstream pagination (R3) |
