# Implementation Plan: Operator Dashboard BFF — Meta Endpoints & Operator Identity

**Branch**: `022-bff-meta-identity` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/022-bff-meta-identity/spec.md`

**Source issue**: GitHub #30 (parent epic #16, chunk 7.3) — PRD ref FR-010–017, FR-035; acceptance AC-02

## Summary

Stand up the **Operator Dashboard backend-for-frontend (BFF)** as a new Go service, `dashboard-api`, that the existing dashboard SPA (`web/dashboard/`, feature 020) already reverse-proxies to at `http://dashboard-api:8084` via nginx `/api/*`. This first BFF slice delivers two responsibilities:

1. **The shared operator-identity layer** every later BFF slice (Users #27, Sessions #28, Audit #29) reuses: extract the acting operator (name, optional email) from a trusted, proxy-supplied request header pair; **reject** identity-less requests in production (no downstream call); offer an **opt-in development-operator** that synthesizes a named operator for localhost; and **thread** the operator identity onto every outbound backend call so backend services attribute their audit events correctly.
2. **Two read-only meta endpoints**: `GET /api/me` (the acting operator) and `GET /api/roles` (the assignable-role catalog, read-through to client-admin's `GET /v1/roles`). Neither emits an audit event.

The BFF holds **no data of its own** — it is a thin fan-out. It reuses the existing `pkg/operator` request-context identity type and the `internal/broker/client/admin` downstream-HTTP-client pattern, and mirrors the `cmd/client-admin` service skeleton (cobra + viper + zap + OTel + chi + graceful shutdown).

## Technical Context

**Language/Version**: Go 1.26.2 (per `go.mod`; latest stable per constitution §Technical Standards).

**Primary Dependencies**: existing repo deps only — `chi/v5` (HTTP router), `cobra` (CLI), `viper` (config), `zap` (logging), OpenTelemetry SDK + `otelhttp` (metrics/traces), `testify` (assertions), `Testcontainers-go` + `modules/postgres` (system tests). Reuses in-tree `pkg/operator` (request-scoped identity), `pkg/httpmw` (canonical header constants + permissive inbound middleware). **No new external Go dependencies.**

**Storage**: None. The BFF is stateless and owns no database; the role catalog is read-through to client-admin on each request (no caching in this slice — YAGNI).

**Testing**: Go `testing` + `testify` for unit tests (TDD); `Testcontainers-go` system tests in `tests/system/` (`//go:build system`) that stand up a real client-admin (backed by a PostgreSQL container) and exercise the BFF end-to-end per user story.

**Target Platform**: Linux container on Kubernetes; new Dockerfile target `dashboard-api` (EXPOSE 8084) and Kustomize base under `deploy/kustomize/dashboard-api/base/`.

**Project Type**: Web backend microservice (stateless BFF / API gateway slice), single Go module.

**Performance Goals**: Not a hot path. `GET /api/me` is served entirely from request context (no I/O). `GET /api/roles` is one upstream call; target p95 < 200 ms under nominal client-admin latency. This p95 is an **informational, non-gated** target — no task validates it and there is **no perf gate task** (not a hot path; no success criterion depends on it). No throughput target beyond dashboard operator traffic (tens of req/s).

**Constraints**:
- The BFF MUST be deployed behind a trusted identity-injecting proxy in production; it MUST strip/ignore any client-supplied identity headers that did not originate from that proxy (deployment trust boundary, inherited from 019 `COMPLETE_REVIEW.md`).
- Same canonical header contract as 019: `X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email`, printable ASCII, ≤ 128 bytes, trimmed; blank ⇒ absent.
- "Production mode" vs. "relaxed local development" is determined **solely** by the development-operator option being disabled (default) vs. enabled (spec Assumptions) — there is no separate environment flag.
- No password, cookie/session login, or IAM surface of the BFF's own (FR-012).

**Scale/Scope**: One new `cmd/dashboard-api` service; one reusable `internal/dashboard/identity` package (inbound enforcement middleware + dev-operator resolver + downstream injector) shared with #27/#28/#29; one `internal/dashboard/transport/http` package (router + `me`/`roles`/health handlers); one `internal/dashboard/upstream/admin` read-through client; config + OTel wiring; Dockerfile + Makefile + Kustomize additions; 5 per-story system tests.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

Constitution `/.specify/memory/constitution.md` v1.0.0. This is a Go microservice, so every Technical Standard applies literally.

| Principle | Status | Application / justification |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS | TDD: unit tests authored before production code for the identity middleware (extract/reject/dev-synthesize), the downstream injector, the role read-through client, and the `me`/`roles` handlers. Each user story (US1 me-identity, US2 reject-in-prod, US3 dev-operator, US4 roles read-through, US5 downstream threading) gets at least one `tests/system/` Testcontainers test that stands up a real client-admin + PostgreSQL and drives the BFF end-to-end. |
| **II. Simple, Production-Grade Design** | ✅ PASS | Simplest design that satisfies the slice: a stateless fan-out with no DB, no cache, no auth store. Reuses `pkg/operator` and the existing admin-client pattern rather than inventing new infrastructure. Abstractions are limited to one narrow seam per architectural boundary (role-catalog source, identity resolver). No speculative Users/Sessions/Audit plumbing beyond the shared identity package the spec explicitly requires (FR-010). |
| **III. Explicit Layer Boundaries** | ✅ PASS | Transport (`internal/dashboard/transport/http`) → application/identity (`internal/dashboard/identity`) → infrastructure (`internal/dashboard/upstream/admin` HTTP client). Business rules (reject-in-prod, dev-synthesis, threading) live in the identity package, not in HTTP handlers or the upstream client. Handlers depend on a narrow `RoleCatalog` interface, not on a concrete HTTP client. |
| **IV. Interface-Driven Composition** | ✅ PASS | Two reuse/test-justified seams: `RoleCatalog` (the roles source — real impl is the client-admin HTTP client; tests use a fake) and the identity-resolver function the middleware applies. Reuses the existing `operator.FromContext` seam. No speculative interfaces. |
| **V. Security, Errors, and Observability** | ✅ PASS | Security designed in: production rejects identity-less requests with 401 and makes **no** downstream call (FR-003/SC-001); identity is advisory metadata trusted only from the proxy edge (documented trust boundary); dev-operator is opt-in, default-off, and announced once at startup. Errors explicit: a failed upstream role fetch surfaces as 5xx, never a fabricated/partial catalog (FR-013); no silent failures. Observability: zap structured logs, OTel meter/tracer via `otelhttp`, downstream-call duration metric, `operator_present` log field. No secrets logged (name/email are not secrets per 019). |

**Result: Constitution Check PASSES.** No violations; **Complexity Tracking is intentionally empty.**

**Post-design re-check (after Phase 1).** The Phase 1 design (`research.md`, `data-model.md`, `contracts/`) introduces **no new external dependencies**, **no database**, and **no audit emission**, and keeps the wire/header contract single-sourced with feature 019. The only design seams added (`RoleCatalog` interface, the identity resolver, the downstream injector) are each reuse- or test-justified (Principle IV). Production-reject (401, no downstream call), no-fabricated-catalog (502), per-story Testcontainers system tests, and OTel/zap observability all survive the design unchanged. **Constitution re-check still PASSES — no new violations; Complexity Tracking remains empty.** Ready for `/speckit-tasks`.

## Project Structure

### Documentation (this feature)

```text
specs/022-bff-meta-identity/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Existing feature specification
├── research.md          # Phase 0 output — design decisions
├── data-model.md        # Phase 1 output — entities & state
├── quickstart.md        # Phase 1 output — reviewer validation guide
├── contracts/
│   ├── meta-endpoints.md       # GET /api/me, GET /api/roles, /healthz, /readyz
│   ├── operator-identity.md    # inbound extraction + prod/dev enforcement + dev-operator
│   ├── downstream-threading.md # outbound identity header injection + roles read-through
│   └── config.md               # dashboard-api viper config schema
├── checklists/
│   └── requirements.md  # Existing spec-quality checklist
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by this command)
```

### Source Code (repository root)

Additions only; existing backend services and `web/dashboard/` are untouched.

```text
cmd/dashboard-api/                       # NEW — BFF service entrypoint
├── main.go                              # cobra root + wiring + graceful shutdown (mirrors cmd/client-admin)
├── config.go                            # viper AppConfig: server/operator/upstream/log/otel
├── config_test.go                       # defaults + AGENTKEEPER_ env overrides
├── otel.go                              # OTel meter/tracer providers (mirrors cmd/client-admin/otel.go)
└── otel_test.go

internal/dashboard/                      # NEW — BFF internal root (shared by #27/#28/#29)
├── identity/
│   ├── middleware.go                    # inbound extraction + prod-reject + dev-synthesis (FR-001..005)
│   ├── middleware_test.go
│   ├── resolver.go                      # dev-operator config → synthetic Identity (FR-005)
│   ├── resolver_test.go
│   ├── downstream.go                    # outbound header injection from operator.FromContext (FR-009/010)
│   └── downstream_test.go
├── transport/http/
│   ├── router.go                        # chi router + middleware chain + route table (/api/*, /healthz, /readyz)
│   ├── router_test.go
│   ├── handler.go                       # MeHandler, RolesHandler
│   ├── handler_test.go
│   ├── health.go                        # /healthz (liveness) + /readyz (client-admin reachability)
│   ├── health_test.go
│   ├── response.go                      # JSON write + error envelope helpers (mirrors admin transport)
│   └── response_test.go
└── upstream/admin/
    ├── client.go                        # RoleCatalog impl: GET client-admin /v1/roles with identity threading (FR-007/013)
    └── client_test.go                   # httptest-server-backed unit tests

tests/system/
├── us1_bff_me_identity_test.go          # US1: /api/me returns proxy identity (name [+ email])
├── us2_bff_reject_unauthenticated_test.go  # US2: prod-mode reject, no downstream call
├── us3_bff_dev_operator_test.go         # US3: dev-operator synthesis + startup announce
├── us4_bff_roles_readthrough_test.go    # US4: /api/roles mirrors client-admin catalog; upstream failure surfaced
├── us5_bff_downstream_threading_test.go # US5: operator headers conveyed downstream
└── bff_helpers_test.go                  # spins up client-admin (Testcontainers PG) + dashboard-api (httptest)

deploy/
├── dashboard-api-config.yaml            # NEW — local/sample config
└── kustomize/dashboard-api/base/        # NEW — configmap.yaml, deployment.yaml, service.yaml, kustomization.yaml

Dockerfile                               # +builder line for dashboard-api; +`FROM runtime AS dashboard-api` (EXPOSE 8084)
Makefile                                 # +DASHBOARDAPI_BINARY/CMD; +build/docker/kind targets
```

**Structure Decision**: A new stateless Go microservice rooted at `cmd/dashboard-api` with its internal packages under `internal/dashboard/`. The reusable identity mechanism lives in `internal/dashboard/identity` (not `pkg/`) because it is BFF-domain behavior (production-reject + dev-synthesis + downstream injection) shared only among the four BFF slices — the backend services keep their existing permissive `pkg/httpmw.OperatorIdentity`. FR-010's "reusable by #27/#28/#29" is therefore satisfied as a **structural guarantee** — the extraction + downstream-threading mechanism is placed in this shared in-tree package with no slice-specific coupling, so later slices import it as-is — rather than a runtime behavior this slice exercises end-to-end (the consuming slices ship under #27/#28/#29, not here). The identity package reuses `pkg/operator.Identity`/`FromContext` and the canonical header constants from `pkg/httpmw`, so the wire contract stays single-sourced with feature 019. The roles read-through reuses the established `internal/broker/client/admin` HTTP-client shape. Kustomize/kind full-stack wiring may be refined by epic sub-issues #37/#38, but the service's own base manifests and config sample ship with this feature so it is independently deployable (constitution §Delivery: "Runtime behavior MUST be deployable on Kubernetes").

## Complexity Tracking

*No constitution violations — this section is intentionally empty.*

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |
