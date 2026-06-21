# Implementation Plan: Per-Session Revocation

**Branch**: `015-session-revoke-endpoint` | **Date**: 2026-06-21 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/015-session-revoke-endpoint/spec.md`

## Summary

Add a per-session revocation capability to the existing `session-manager` service:
`DELETE /v1/sessions/{sessionId}`. The endpoint revokes exactly one session by its
identifier (leaving sibling sessions of the same client untouched), is idempotent for
already-revoked sessions, returns not-found for unknown identifiers, rejects malformed
identifiers with a client error, and emits exactly one audit event whose target is the
revoked session and whose actor is the acting operator (or `system` when no operator
identity is present in request context). The work reuses the existing session lifecycle,
storage (`sessions` table), audit emitter, cache invalidation, and HTTP middleware
stack; it adds one route, one service method (`Revoke`), one repository method
(`RevokeByID`), and a transport-layer operator-identity accessor.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations — no new migration required), `pkg/audit` (audit emission). **No new external dependencies.**

**Storage**: PostgreSQL 16+ — existing `sessions` table (no schema change). Reuses `status` + `revoked_at` columns already present (added in `001_initial.up.sql`).

**Testing**: Go `testing` + `testify`; Testcontainers-go for system tests (`//go:build system`) using a real PostgreSQL container and the file auditor, matching `tests/system/session_helpers_test.go`.

**Target Platform**: Linux server, deployable on Kubernetes (existing `session-manager` Deployment; no new config keys, ports, or runtime dependencies).

**Project Type**: Web service (Go microservice) — single project layout under `internal/session/` + `cmd/session-manager/`.

**Performance Goals**: Consistent with existing mutating routes. Revocation is a single indexed `UPDATE … WHERE id = $1` plus a best-effort cache invalidation; no measurable change to validate hot-path.

**Constraints**: Idempotent outcome for repeat revokes (FR-007); explicit failure surfacing — no silent success (FR-009); audit event mandatory on every attempt that targets an existing session (FR-004); reuse standard request handling — request ID, request logging, panic recovery, OTel (FR-010).

**Scale/Scope**: Adds 1 route, 1 service method, 1 repository method, and 1 transport accessor/middleware; cache eviction reuses the existing `InvalidateByClient` (no new cache helper in MVP — research Decision 4; a per-session `InvalidateBySession` is deferred). Touches ~6 production files in `internal/session/**` plus tests; no cross-service changes.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Assessment | Status |
|-----------|------------|--------|
| **I. Test-First Delivery** | Unit tests precede implementation at every layer (repository `RevokeByID`, service `Revoke`, handler `RevokeSession`, operator-identity accessor). Two user stories each get ≥1 Testcontainers system test: US1 = revoke single session + sibling isolation + not-found + idempotent; US2 = operator-attributed audit + system-default audit + session-typed target. | PASS |
| **II. Simple, Production-Grade Design** | No new datastore, migration, config, or service. Reuses existing lifecycle, audit emitter, cache. Adds the minimum seams needed (one route/service/repo method). | PASS |
| **III. Explicit Layer Boundaries** | Operator identity is extracted at the transport boundary and propagated via `context.Context`; revocation business logic lives in the service; persistence lives in the repository. No business rules in HTTP or SQL adapters. | PASS |
| **IV. Interface-Driven Composition** | Extends existing `domain.SessionService` and `domain.SessionRepository` interfaces (stable seams already used for tests/substitution). No speculative interfaces. | PASS |
| **V. Security, Errors, Observability** | Audit emission is mandatory and result-bearing (success/failure). All errors surfaced explicitly (not-found, infrastructure → 503). Structured logs, OTel span `session.revoke_by_id`, and a `session_revoke_total` counter dimensioned by `scope` + `result`. No silent failure (FR-009). | PASS |

**Result**: PASS (initial). Re-evaluated after Phase 1 — see "Post-Design Constitution Re-Check". No complexity deviations recorded.

## Project Structure

### Documentation (this feature)

```text
specs/015-session-revoke-endpoint/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 output (/speckit-plan)
├── data-model.md        # Phase 1 output (/speckit-plan)
├── quickstart.md        # Phase 1 output (/speckit-plan)
├── contracts/
│   └── http-api.md      # Phase 1 output — DELETE /v1/sessions/{sessionId} contract
├── checklists/
│   └── requirements.md  # Existing (spec quality checklist)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/session/
├── domain/
│   ├── service.go         # MODIFY: add Revoke(ctx, sessionID) to SessionService; add OperatorIdentity + context accessors
│   ├── repository.go      # MODIFY: add RevokeByID(ctx, id) to SessionRepository
│   └── session.go         # (unchanged) Session entity + revoked state already present
├── postgres/
│   └── session_repo.go    # MODIFY: implement RevokeByID (conditional UPDATE … RETURNING + not-found distinction)
├── cache/
│   └── session_cache.go   # (unchanged in MVP) Revoke reuses existing InvalidateByClient; per-session InvalidateBySession deferred (research Decision 4)
├── service/
│   └── session_service.go # MODIFY: implement Revoke (idempotent, operator-attributed audit, cache evict, metrics)
└── transport/http/
    ├── routes.go          # MODIFY: register r.Delete("/sessions/{sessionId}", handler.RevokeSession)
    ├── handler.go         # MODIFY: add RevokeSession handler (parse UUID, call service, map result)
    └── middleware.go      # MODIFY (optional): OperatorIdentity extractor populating request context

cmd/session-manager/
└── main.go                # (unchanged unless middleware wiring is required)

tests/system/
└── us1_session_revoke_by_id_test.go   # NEW: US1 + US2 system tests (Testcontainers)
```

**Structure Decision**: Single-project Go microservice. All production code changes are confined to the existing `internal/session/**` tree (domain → postgres → cache → service → transport), preserving the established transport→service→repository layering. Tests follow the existing `*_test.go` co-location for unit tests and `tests/system/` for `//go:build system` Testcontainers tests.

## Complexity Tracking

> No constitution violations. No complexity deviations to justify. Table intentionally empty.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |

## Post-Design Constitution Re-Check

After Phase 1 design (data model, contract, quickstart), all gates still PASS:

- **Test-First**: Contract (`contracts/http-api.md`) maps directly to handler unit tests and the US1/US2 system tests; quickstart codifies the executable acceptance checks.
- **Simplicity**: Design confirmed no migration and no new config; cache eviction reuses the existing in-memory cache abstraction.
- **Layer boundaries / Interfaces**: Operator identity stays a transport concern surfaced via context; the service consumes an explicit `OperatorIdentity` value object — no transport types leak into the service.
- **Security/Errors/Observability**: Audit attribution (operator vs system), explicit not-found/infrastructure handling, and revoke metrics/traces are specified in the data model and contract.

**Cross-feature dependency**: Authenticated population of operator identity (the request mechanism that proves *who* the operator is) is owned by feature #32 (`019-operator-identity`). This feature consumes that context if present and defaults to `system` when absent (FR-005), so it remains independently deliverable and testable. See `research.md` Decision 5.
