# Implementation Plan: Operator Dashboard BFF — Users Endpoints

**Branch**: `023-bff-users` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/023-bff-users/spec.md`

## Summary

Add the **Users slice** of the Operator Dashboard's backend-for-frontend
(`dashboard-api`): the HTTP endpoints under `/api/users/*` that power the Users
tab's full client lifecycle — list/search clients, create/delete clients, manage
roles and path-rules, mint/revoke API keys and credentials, and revoke all of a
client's sessions. The BFF holds **no data**; it is a thin fan-out that composes
responses from the existing `client-admin` and `session-manager` services.

Two cross-cutting guarantees define the slice: (1) every **mutating** action
records a **two-event audit trail** — a `dashboard-api` operator-intent event
linked to the underlying service event by a shared correlation (the request's
**W3C trace ID**, with a forwarded `X-Correlation-Id` convergence aid) — even when
the downstream call fails; and (2) API-key/credential creation returns the raw
secret **exactly once** and the secret never reaches logs, traces, or audit
records.

The slice builds on the BFF meta/identity foundation (GitHub issue #30 /
`022-bff-meta-identity`), which supplies the `dashboard-api` service skeleton,
config, OTel, inbound operator-identity extraction, outbound identity/correlation
threading, the operator-intent audit emitter, and the base downstream HTTP
clients. This slice adds the Users domain DTOs, the specific downstream method
calls, the `/api/users/*` handlers, the composite client-detail aggregation, the
per-verb operator-intent audit emission, the one-time-secret/redaction handling,
and the revoke-all-sessions count — plus a system test per user story. The
technical approach mirrors the established layered architecture and the
`secret-broker` service (the only existing service that already fans out to both
downstreams). **No new external dependencies.**

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging),
OpenTelemetry SDK (metrics/traces + `otelhttp` for trace propagation),
google/uuid, `golang.org/x/sync/errgroup` (concurrent composite fetch), testify,
Testcontainers-go. Reuses `pkg/audit` (Event/Auditor/Sanitize/HTTP sink),
`pkg/operator` (identity + attribution), `pkg/httpmw` (operator middleware).
**No new external dependencies.**

**Storage**: None. The BFF stores no data; all persistence remains in
`client-admin` and `session-manager` (their existing Postgres databases).

**Testing**: Go `testing` + `testify`. Handler unit tests (mock Users service),
service unit tests (mock downstream ports + mock audit emitter, covering
paired-audit/failure-still-audits/composite/partial-failure/redaction), client
unit tests against `httptest.Server`, and one end-to-end system test per user
story under `tests/system` (`//go:build system`) with Testcontainers running
Postgres + `client-admin` + `session-manager` + `dashboard-api`.

**Target Platform**: Linux server container, deployable on Kubernetes as the
`dashboard-api` Deployment (`:8084`), reverse-proxied by the dashboard nginx
sidecar (`020-frontend-scaffold`).

**Project Type**: Backend HTTP microservice (BFF) in the single Go module
`github.com/bivas/agentkeeper`.

**Performance Goals**: Reads are O(downstream). The composite detail (US2) issues
its 3 sub-fetches **concurrently** (~1 RTT, not 3). The active-session count
iterates bounded ≤7-day `created_at` windows over the session list (mandated by
the endpoint's start/end + 7-day cap), back to a lookback horizon and paged with
a per-window cap (research R8), so per-request work is bounded. Mutations are a
single downstream call + one best-effort async audit emit; audit emission never
blocks the operator response.

**Constraints**: Thin fan-out, no datastore, no downstream service changes
(spec Assumptions). Raw secrets returned exactly once and never logged/traced/
audited (FR-009/013, SC-003/004). Mutating actions are operator-attributed and
paired-audited even on downstream failure (FR-010/012/015). Reads emit no audit
(FR-014). Depends on foundation #30 being merged first.

**Scale/Scope**: Operator-dashboard control plane (thousands of clients, modest
operator concurrency). 12 endpoints across 6 user stories; ~14 downstream method
calls; one new package tree (`internal/bff/...` extensions) + `cmd/dashboard-api`
route wiring; no migrations.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design.*

| Principle | Assessment | Status |
|-----------|------------|--------|
| **I. Test-First Delivery** | `tasks.md` will order unit tests (handlers, service fan-out/audit/redaction, downstream clients) and ≥1 `tests/system` story test (US1–US6) before implementation; system tests use Testcontainers with real `client-admin` + `session-manager` + Postgres (research R10). | ✅ PASS |
| **II. Simple, Production-Grade Design** | Thin fan-out, no datastore, no new deps; reuses the established layered layout and the `secret-broker` dual-downstream pattern. The few non-trivial choices (concurrent composite fetch, active-session paging cap) are required by FR-003/SC-005 and justified in Complexity Tracking, not speculative. Service skeleton is inherited from #30, not re-built. | ✅ PASS |
| **III. Explicit Layer Boundaries** | Transport (`transport/http`) parses/validates + maps status; application (`service`) orchestrates fan-out, aggregation, audit; infrastructure (`client/{admin,session}`) owns downstream HTTP. No business rules in adapters; the BFF carries domain DTOs across seams. | ✅ PASS |
| **IV. Interface-Driven Composition** | Downstream access is behind narrow `ClientAdminPort` / `SessionManagerPort` interfaces and an `AuditEmitter` seam (foundation #30), mocked in unit tests. No speculative interfaces introduced. | ✅ PASS |
| **V. Security, Errors, Observability** | Secret material returned once and never logged/traced/audited; `pkg/audit.Sanitize` is a backstop with the metadata-key caveat documented (research R9). Operator attribution + identity threading (FR-015). All downstream failures are explicit typed errors mapped to honest status codes (no silent masking; partial-detail fails closed — research R6). Operator-intent events emitted even on failure (FR-012). OTel spans/metrics + structured logs throughout; trace ID is the audit correlation (research R3). | ✅ PASS |
| **Technical Standards** | Go + make + chi + viper + zap + OTel + testify + Testcontainers; golangci-lint/gofmt/goimports. Kubernetes-deployable as `dashboard-api`. No new tooling or deps. | ✅ PASS |

**Initial Constitution Check: PASS.**
**Post-Design Constitution Check (after Phase 1): PASS** — the Phase 1 design
(data-model, contracts, quickstart) introduced no new violations; the two
justified complexities are documented below.

### Security & observability impact (constitution-required call-outs)

- **Security**: New operator-facing control-plane surface. Highest risk is
  key/credential secret handling — mitigated by exactly-once pass-through return,
  per-route body-logging opt-out, no secret on spans, and audit redaction by
  construction (research R9). Operator attribution is forwarded to downstream so
  backend events name the operator (FR-015). No new authn/authz model is
  introduced (spec Assumptions); the BFF trusts the foundation-extracted
  forwarded identity.
- **Observability**: One trace per operator action spans the BFF + downstream
  services; the operator-intent event's `CorrelationID` is the trace ID, making
  the two-event trail queryable. New OTel metrics for downstream call duration and
  audit emit outcomes (mirroring `internal/broker/client/*` and the service audit
  emitters).

## Project Structure

### Documentation (this feature)

```text
specs/023-bff-users/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 — decisions R1–R11
├── data-model.md        # Phase 1 — BFF DTOs, composite, operator-intent event
├── quickstart.md        # Phase 1 — per-story validation guide
├── contracts/
│   ├── users-api.md         # /api/users/* HTTP contract
│   ├── downstream-calls.md  # BFF → client-admin / session-manager calls
│   ├── audit-events.md      # operator-intent event contract + redaction
│   └── bff-config.md        # dashboard-api config (Users-slice surface)
├── spec.md              # Feature specification (already committed)
├── checklists/          # requirements checklist (already present)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root)

Legend: **[#30]** = provided by the BFF foundation (`022-bff-meta-identity`);
**[#27]** = added/extended by this slice (`023-bff-users`).

```text
cmd/dashboard-api/
├── main.go                 # [#30] service entry; [#27] register /api/users routes
├── config.go               # [#30] config loader (downstream URLs, operator, auditor)
└── otel.go                 # [#30] OTel bootstrap

internal/bff/
├── domain/
│   ├── ports.go            # [#30] ClientAdminPort, SessionManagerPort, AuditEmitter; [#27] +Users methods
│   └── users.go            # [#27] Users DTOs: ClientSummary, ClientDetail, ApiKeyCreated, CredentialCreated, SessionsRevoked, OperatorIntent verbs
├── service/
│   └── users_service.go    # [#27] fan-out orchestration, concurrent composite aggregation, paired-audit, one-time-secret handling
├── client/
│   ├── errors.go           # [#30] typed upstream-error sentinels + classifier (reused; [#27] extends only if a value is missing — see T006)
│   ├── admin/client.go     # [#30] base client + health; [#27] +List/GetProfile/Create/Delete/AssignRole/RevokeRole/GrantPathRule/RevokePathRule
│   └── session/client.go   # [#30] base client + health; [#27] +ListAPIKeys/CreateAPIKey/RevokeAPIKey/CreateCredential/CountActiveSessions (≤7-day created_at windows, R8)/RevokeClientSessions
└── transport/http/
    ├── routes.go           # [#30] router/middleware; [#27] register /api/users/* (reads before {clientId})
    ├── users_handler.go    # [#27] handlers: list/detail/create/delete/roles/path-rules/api-keys/credentials/revoke-all
    ├── response.go         # [#30] JSON + error envelope + upstream-error mapping
    └── mock_test.go        # [#27] mock Users service for handler unit tests

tests/system/
├── us1_bff_users_list_test.go          # [#27] list/search/filter, no-audit
├── us2_bff_users_detail_test.go        # [#27] composite + partial-failure
├── us3_bff_users_lifecycle_test.go     # [#27] create/delete paired audit + failure-still-audits
├── us4_bff_users_roles_paths_test.go   # [#27] roles + path-rules verbs
├── us5_bff_users_secrets_test.go       # [#27] one-time secret + redaction
├── us6_bff_users_revoke_sessions_test.go # [#27] revoke-all count + audit
└── bff_users_helpers_test.go           # [#27] harness wiring (reuse pgcontainer + admin/session helpers)

deploy/kustomize/dashboard-api/base/    # [#30] Deployment/Service/config; [#27] keep in sync if routes/health change
Makefile / Dockerfile                   # [#30] dashboard-api build target + cmd entry
```

**Structure Decision**: Single Go module with the established layered service
layout (`domain` → `service` → `transport/http` + `client/{admin,session}`),
mirrored from `secret-broker` (the existing dual-downstream service). The slice is
purely additive: it extends foundation-owned seams and registers new routes; it
adds **no** datastore, migration, or new external dependency. The `dashboard-api`
binary and `internal/bff` package root are created by foundation #30; this slice
lands on top of it (see research R1 sequencing).

## Complexity Tracking

> Only the items below require justification; every other choice reuses an
> existing repo pattern.

| Complexity | Why Needed | Simpler Alternative Rejected Because |
|------------|------------|--------------------------------------|
| Concurrent composite detail fetch (`errgroup` over 3 downstream reads) in `users_service` | FR-003 requires one consolidated response; SC-005 requires all five parts. Concurrency bounds latency to ~1 RTT. | Sequential sub-fetches triple detail latency for no benefit; a new downstream aggregate endpoint would push composition into a backend service, contradicting the BFF's purpose and the "thin fan-out / no downstream change" constraint. |
| Active-session count by iterating ≤7-day `created_at` windows over the session list, paging each window with a per-window cap | The composite detail needs an active-session count (FR-003) but `session-manager` exposes no count endpoint, and its list endpoint **mandates** `start`/`end` with a **7-day** `created_at` cap (verified in `session_list.go`) — so an open-ended `client_id`+`status=active` query 400s. Windowing back to a lookback horizon, paging each ≤7-day window, is the only way to sum the count without a downstream change; the lookback + per-window cap bound worst-case work and a `capped` marker keeps an over-horizon count honest (Constitution §II/§V). | A single-window/single-page count 400s or undercounts (the C1 defect); adding `GET /v1/sessions/count` to `session-manager` is out of scope (downstream change) — recorded as a possible future optimization (research R8). |
| Audit metadata-key carve-out (`prefix`/`credential_id`, key id in `Target.ID`) | `pkg/audit.Sanitize` redacts any metadata key containing `key` (and `secret`/`token`/`password`). Naively using `key_prefix` would redact a legitimate non-secret identifier, making the high-risk key/credential audit trail useless. | Relying on `Sanitize` alone or using intuitive `key_prefix`/`api_key_id` names silently `[REDACTED]`s the identifiers we must retain (research R9). This is a deliberate, tested naming constraint, not new infrastructure. |

## Phase tracking

- [x] Phase 0 — research.md (all unknowns resolved; **0 remaining `[NEEDS CLARIFICATION]`**)
- [x] Phase 1 — data-model.md, contracts/ (4 files), quickstart.md, agent context updated
- [ ] Phase 2 — tasks.md (generated by `/speckit-tasks`, NOT part of this command)
