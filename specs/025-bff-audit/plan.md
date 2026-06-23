# Implementation Plan: Operator Dashboard BFF — Audit Endpoints

**Branch**: `025-bff-audit` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/025-bff-audit/spec.md`

## Summary

Add the **Audit slice** of the Operator Dashboard backend-for-frontend (`dashboard-api`): two
**read-only** endpoints under `/api/audit/*` that fan out to the existing `client-auditor`
service — a filtered, paged query with a live-tail cursor (`GET /api/audit/events` →
`GET /v1/events`) and a streaming file export (`GET /api/audit/events/export` →
`GET /v1/events/export`).

The technical approach (see [research.md](./research.md)) is a **thin fan-out**: forward the
inbound raw query string verbatim, relay the auditor's response (query) or stream its bytes
through with the `Content-Type`/`Content-Disposition` preserved (export), and relay the auditor's
validation errors so the 7-day window cap is enforced exactly once, downstream. Two hard
guarantees shape the design: the export must **stream without buffering** the full result set
(and must **abort the connection** — not return a clean EOF — on a mid-stream failure so a
truncated file is never mistaken for a complete one), and these reads must emit **no audit event
at all** ("no audit of audit"), enforced structurally by never wiring the audit handlers to any
emitter.

This slice builds on the **BFF meta/identity foundation (#30, `022-bff-meta-identity`)** for the
`dashboard-api` skeleton, router, shared middleware, config loader, operator-identity middleware,
and identity-threading downstream transport. That foundation is **not merged into this branch**
(the same cross-branch convergence pattern `017` used for the then-absent `016`); the plan marks
exactly what the foundation provides versus what this slice adds.

## Technical Context

**Language/Version**: Go 1.26+ (`go.mod` pins `go 1.26.2`; latest stable per constitution
§Technical Standards).

**Primary Dependencies**: existing repo deps only — `chi` (router), `viper` (config), `zap`
(logging), OpenTelemetry SDK (metrics/traces), `testify` (assertions), Testcontainers-go (system
tests), Go stdlib `net/http` + `io` (downstream client + streaming copy). **No new external
dependency.** Reuses in-repo `pkg/httpmw` (operator-identity middleware) and `pkg/operator`
(request-scoped identity) from the foundation.

**Storage**: None. The BFF is stateless and stores no data; the audit trail remains in
`client-auditor` (spec Assumptions).

**Testing**: Go `testing` + `testify`; unit tests for the handlers against a fake `AuditBackend`;
per-user-story system tests under `tests/system/` (`//go:build system`, Docker-gated) standing up
a real `client-auditor` downstream.

**Target Platform**: Linux containers on Kubernetes; `dashboard-api` Service (port `8084`, per
020 scaffold) fanning out to the in-cluster `client-auditor` Service (port `8088`, confirmed in
`deploy/kustomize/client-auditor/base/service.yaml`).

**Project Type**: Backend HTTP microservice (BFF) — additive routes + one downstream client +
one config block on the existing `dashboard-api` service.

**Performance Goals**: Query is page-bounded (≤ 500 events, default 50) and inherits the auditor's
latency plus one network hop; the BFF adds negligible overhead. Export holds memory **roughly
constant regardless of result-set size** (SC-003) via bounded-buffer streaming. No new p95 budget
introduced beyond the auditor's.

**Constraints**:
- Export MUST NOT buffer the full result set in BFF memory (FR-005 / SC-003).
- Export MUST preserve the auditor's `Content-Type` + `Content-Disposition` (FR-006 / SC-004) and
  MUST signal mid-stream truncation by aborting the connection (research Decision 5).
- The endpoints MUST emit **zero** audit events (FR-007 / SC-005).
- The 7-day window cap MUST be enforced consistently with the auditor — by relaying its rejection,
  not by a BFF-local cap (FR-008 / SC-006).
- Empty matches MUST return an empty result, not an error (FR-009).

**Scale/Scope**: 2 HTTP handlers, 1 `AuditBackend` interface + 1 HTTP implementation, 1
`downstreams.auditor` config sub-block, route registration, 2 OTel counters; ~6 contract checks
per endpoint; 3 user stories with system-test coverage. No DB, no migrations, no new module deps.

**Dependency on foundation #30 (provided, not built here)**: `cmd/dashboard-api` entrypoint, chi
router + shared middleware chain (request id, logging, panic recovery, OTel metrics/tracing),
viper config loader + top-level `dashboard-api` config struct, `OperatorIdentity` middleware, and
the identity-threading downstream HTTP transport (forwards `X-Agentkeeper-Operator-*` headers +
W3C trace context). When branches converge, this slice's `downstreams.auditor` block and route
registration plug into that skeleton.

## Constitution Check

*GATE: evaluated before Phase 0 and re-checked after Phase 1. Constitution v1.0.0.*

| Principle | Status | Evidence |
|-----------|--------|----------|
| **I. Test-First Delivery** | ✅ PASS | TDD: handler unit tests (fake `AuditBackend`) authored before handlers; each user story (query / live-tail / export) gets a `//go:build system` Testcontainers/`httptest` test standing up a **real `client-auditor`** as the realistic runtime dependency (mirrors existing auditor system tests). Contract checklist in `contracts/bff-audit-api.md` drives both layers. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Thinnest viable design: forward raw query string, relay/stream responses, relay errors. No filter re-parsing, no cursor minting, no second window-cap constant, no response reshaping, no `ReverseProxy` (research Decisions 1–4). One narrow downstream interface; no new deps. |
| **III. Explicit Layer Boundaries** | ✅ PASS | Transport (`internal/dashboard/audit` HTTP handlers) depends on an application/infra seam (`AuditBackend`); the HTTP client adapter (`httpAuditBackend`) is the only code that knows the auditor's URL/paths. No business rule embedded in transport; the BFF makes no domain decision (it has none — it is a fan-out). |
| **IV. Interface-Driven Composition** | ✅ PASS | Exactly one new interface, `AuditBackend` (Query + Export), introduced at a real seam (the downstream provider) to enable test doubles — not speculative. Identity-threading transport is reused from the foundation, not re-created. |
| **V. Security, Errors, Observability** | ✅ PASS | No silent failure: downstream errors relayed with status+body intact; unreachable upstream → explicit `502 upstream_unavailable`; mid-stream failure → connection abort + log + metric (never a truncated-as-complete file). Security: read-only, no secrets, operator identity threaded downstream, "no audit of audit" structurally guaranteed (FR-007). Observability: shared per-request span + `http_request_*` metrics + 2 audit counters + structured logs (research Decisions 7–8). |

**Result: PASS (initial and post-design).** No violations → **Complexity Tracking is empty**.

**Kubernetes deployability** (constitution Delivery rule): the `dashboard-api` Deployment/Service/
ConfigMap/NetworkPolicy base is owned by foundation #30; this slice contributes the
`downstreams.auditor.base_url` config value (default `http://client-auditor:8088`) and a
NetworkPolicy **egress** allowance from `dashboard-api` to `client-auditor:8088`. These config and
egress assumptions are explicit here and will be enumerated in `tasks.md`.

## Project Structure

### Documentation (this feature)

```text
specs/025-bff-audit/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Feature specification (input)
├── research.md          # Phase 0 — 9 design decisions (incl. mid-stream signal)
├── data-model.md        # Phase 1 — pass-through shapes + internal collaborators
├── quickstart.md        # Phase 1 — validation runbook (7 scenarios → SCs)
├── contracts/
│   └── bff-audit-api.md  # Phase 1 — /api/audit/* contract + test checklist
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root)

Additive only. Files marked **(foundation #30)** are provided by `022-bff-meta-identity` and are
shown for context — this slice does not create them, it registers into them.

```text
cmd/dashboard-api/
└── main.go                              # (foundation #30) — wires AuditBackend + registers audit routes

internal/dashboard/                       # (foundation #30) BFF service internals
├── transport/http/
│   ├── router.go                         # (foundation #30) shared chain; this slice adds 2 routes
│   └── audit/                            # NEW — this slice
│       ├── handler.go                    # GET /api/audit/events  (query fan-out + relay)
│       ├── handler_test.go               # unit: passthrough, cursor, elapsed_ms, error relay, no-audit
│       ├── export.go                     # GET /api/audit/events/export (streaming proxy + abort-on-fail)
│       ├── export_test.go                # unit: header preserve, bounded-mem, mid-stream abort, no-audit
│       └── observability.go              # bff_audit_query_total / bff_audit_export_total + log helpers
├── audit/                                # NEW — downstream seam
│   ├── backend.go                        # AuditBackend interface (Query, Export)
│   ├── http_backend.go                   # httpAuditBackend over the foundation identity transport
│   └── http_backend_test.go             # unit: builds correct URL, forwards raw query + identity headers
└── config/
    └── config.go                         # (foundation #30) — this slice adds downstreams.auditor block

tests/system/
├── us1_bff_audit_query_test.go           # NEW — US1: filtered query + cursor + elapsed_ms (FR-001/002/003)
├── us2_bff_audit_livetail_test.go        # NEW — US2: after_id forward cursor (FR-002, SC-002)
├── us3_bff_audit_export_test.go          # NEW — US3: streamed export, type/filename, bounded mem (FR-004/005/006)
└── us_bff_audit_noaudit_test.go          # NEW — cross-story: zero audit events emitted (FR-007, SC-005)

deploy/kustomize/dashboard-api/           # (foundation #30) — this slice adds:
└── base/{configmap.yaml,networkpolicy.yaml}  # downstreams.auditor.base_url + egress→client-auditor:8088
```

**Structure Decision**: The audit slice lives under the foundation-owned `internal/dashboard`
tree as a dedicated `transport/http/audit` package (the two read handlers + their observability)
plus an `internal/dashboard/audit` package holding the `AuditBackend` seam and its HTTP adapter —
the Principle III split between transport and the downstream provider. System tests follow the
repository's `tests/system/` + `//go:build system` + per-user-story convention and stand up a
real `client-auditor` downstream. **Exact package paths under `internal/dashboard` must be
reconciled with foundation #30 when branches converge** (the foundation may have chosen slightly
different internal names); this is a bounded naming reconciliation, not a design change, and is
called out as an assumption — identical to how `017` reconciled with the then-absent `016`.

## Complexity Tracking

No constitution violations. No complexity deviations to justify. (Table intentionally empty.)

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| _none_    | _n/a_      | _n/a_                               |

## Phase 0 — Research

See [research.md](./research.md). Nine decisions; highlights:

- **D1** Thin passthrough by forwarding the inbound raw query string (no BFF filter parsing).
- **D2** Window cap enforced by relaying the auditor's rejection (no BFF-local cap) → FR-008.
- **D3** Query relays the auditor response (status + `{items,next_cursor,elapsed_ms}`) unchanged.
- **D4** Export is a streaming reverse-proxy: preserve `Content-Type`/`Content-Disposition`,
  copy body over a bounded buffer with periodic flush, never set `Content-Length`.
- **D5** *(resolves spec's open mid-stream signal)* on a mid-stream downstream failure,
  `panic(http.ErrAbortHandler)` to abort the connection (no terminating chunk) + log + metric, so
  a truncated file is never mistaken for complete.
- **D6** "No audit of audit": handlers structurally unwired from any emitter; only auditor **read**
  endpoints are called → FR-007.
- **D7/D8** Reuse the foundation's identity-threading transport + middleware; add two audit
  counters and structured logs.
- **D9** Auditor base URL + per-call timeout policy are config (query bounded; export not).

No `[NEEDS CLARIFICATION]` remain.

## Phase 1 — Design & Contracts

See:
- [data-model.md](./data-model.md) — pass-through wire shapes (relayed Audit Event, Event Query,
  Export Stream) + the new internal collaborators (`AuditBackend`, `AuditConfig`, error relay).
- [contracts/bff-audit-api.md](./contracts/bff-audit-api.md) — the `/api/audit/*` contract, error
  relay table, mid-stream-abort semantics, and the unit+system test checklist.
- [quickstart.md](./quickstart.md) — seven validation scenarios mapped to SC-001…SC-006.
- Agent context — `.cursor/rules/specify-rules.mdc` SPECKIT block updated to reference this plan.

### Post-design Constitution re-check

| Principle | Status after design | Notes |
|-----------|---------------------|-------|
| I. Test-First | ✅ | Contract checklist + per-story system tests + handler unit tests all defined before code. |
| II. Simple | ✅ | Design stayed thin: raw-query forwarding, relay/stream, no new deps, one interface. |
| III. Layer Boundaries | ✅ | Transport ↔ `AuditBackend` seam; only the HTTP adapter knows auditor URL/paths. |
| IV. Interface-Driven | ✅ | Single justified seam (`AuditBackend`); identity transport reused, not re-created. |
| V. Security/Errors/Observability | ✅ | Errors relayed/explicit (502 upstream, abort-on-midstream), no audit-of-audit, identity threaded, 2 counters + logs. |

**Constitution re-check PASSES post-design. Ready for `/speckit-tasks`.**
