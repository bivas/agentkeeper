# Implementation Plan: Operator-Identity Consumption & Actor Attribution

**Branch**: `019-operator-identity` | **Date**: 2026-06-21 | **Spec**: `specs/019-operator-identity/spec.md`

**Input**: Feature specification from `specs/019-operator-identity/spec.md` (GitHub issue #32, parent epic #16, PRD refs FR-014/FR-107, acceptance AC-01)

## Summary

Today the `client-admin` and `session-manager` services hardcode the audit
`actor.type` (literal `"operator"` / `"system"`) on every mutating action and
never populate `actor.name`, so audit events cannot say *who* performed an
action. This feature makes both services **receive** the acting operator's
identity from incoming request headers and **attribute** the emitted audit
event to that operator — defaulting to the system when no operator identity is
present.

Technical approach (smallest design that satisfies the spec):

1. A shared, pure value type + context carrier (`pkg/operator`) holding the
   operator `Name`/`Email`, with one tested attribution helper so both
   services derive `actor.{type,id,name}` identically (protects SC-003).
2. A small chi middleware in each service's `transport/http` package that reads
   two **config-overridable** headers, treats blank/whitespace as absent, and
   stores the identity in the request context (FR-002, FR-008).
3. A new `ActorName` field on each service's `AuditEvent` domain command, mapped
   to `audit.Actor.Name` by the existing emitters (FR-005).
4. Replacing the hardcoded `actor.type` literals in the operator-facing mutating
   service methods with context-derived attribution (FR-003, FR-004, FR-006).

No new microservice, datastore, external dependency, or change to the shared
`pkg/audit` actor model is introduced (the model already supports
`ActorTypeOperator`, `ActorTypeSystem`, and `Actor.Name`).

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: chi (HTTP router/middleware), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), `pkg/audit` (emission). **No new external dependency** — extraction uses Go stdlib `net/http`, `context`, `strings`.

**Storage**: N/A — no schema or persistence change. Operator identity is request-scoped context only; it lands in append-only audit JSONL via the existing auditor.

**Testing**: Go `testing` + testify for unit tests; Testcontainers (PostgreSQL + file audit sink) for per-story system tests.

**Target Platform**: Linux containers on Kubernetes (existing `client-admin` / `session-manager` deployments).

**Project Type**: Cross-service backend feature modifying two existing Go microservices (`client-admin`, `session-manager`) plus one new shared helper package (`pkg/operator`). Receive-and-attribute side only; the header **producer** (BFF) is out of scope (#27–#30).

**Performance Goals**: Negligible per-request overhead — two header reads + a `context.WithValue` per request; no I/O, no allocation hot path beyond the identity struct.

**Constraints**: Attribution must never be empty or misleading (FR-004). Blank/whitespace header values are treated as absent. Header names must be operator-overridable per service (FR-002). Client/agent-driven events (e.g. `session.create`, `session.refresh`) MUST retain their existing `client` attribution — they are not operator actions.

**Scale/Scope**: ~1 new shared package (2 files + tests), 2 new middleware funcs (+ tests), 2 config blocks, 2 domain command field additions, 2 emitter mappings, 8 service-method attribution conversions, 3 user stories, 9 functional requirements, 4 success criteria.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **§I Test-First Delivery**: ✅ PASS. Every change is reachable by unit tests
  (attribution helper, middleware extraction, emitter name-mapping, per-method
  attribution) written before implementation, plus one system test per user
  story exercised end-to-end through the real HTTP stack + file audit sink with
  Testcontainers. See `tasks.md` ordering (tests precede implementation in each
  story).

- **§II Simple, Production-Grade Design**: ✅ PASS. No new service, datastore,
  or dependency. A single shared value type + pure attribution function avoids
  duplicating the operator/system decision in two places (the one justified
  abstraction — it directly de-risks SC-003 cross-service name parity). The
  middleware is a thin transport adapter; no caching or state. Simpler
  alternative (duplicate the extraction + attribution inline in each service)
  was rejected because divergence between the two copies is exactly the SC-003
  failure mode. See `research.md` R1.

- **§III Explicit Layer Boundaries**: ✅ PASS. Header parsing lives in the
  transport middleware; attribution **decision** is a pure helper consumed by
  the application/service layer; the domain command carries `ActorName`; the
  emitter (infrastructure adapter) maps it to `pkg/audit`. No business rule
  leaks into the HTTP handler or the audit writer.

- **§IV Interface-Driven Composition**: ✅ PASS. No speculative interface is
  added. `operator.Identity` is a plain value type with a context carrier and a
  pure method — the correct tool here, not an interface. The existing
  `AuditEmitter` seam is reused unchanged.

- **§V Security, Errors, Observability**: ✅ PASS. Attribution is never silently
  dropped — absence deterministically resolves to `system` (FR-004). Operator
  email/name are non-secret identity values written only to audit + structured
  logs (no new secret handling). Middleware adds a structured log field and the
  existing OTel request span is preserved; emit metrics already exist. Malformed
  / oversized header values are bounded (printable-ASCII + length cap, mirroring
  the existing `X-Request-Id` guard) so a hostile header cannot poison the audit
  trail.

- **Required toolchain (Technical Standards)**: ✅ PASS. viper config, zap logs,
  OTel, testify, Testcontainers, `make fmt/lint/test/test-system/vulncheck` all
  apply unchanged.

**Result**: PASS — no violations; Complexity Tracking table is empty.

## Project Structure

### Documentation (this feature)

```text
specs/019-operator-identity/
├── plan.md                              # This file (/speckit-plan output)
├── research.md                          # Phase 0 — decisions & rationale
├── data-model.md                        # Phase 1 — entities & attribution mapping
├── quickstart.md                        # Phase 1 — build + validation scenarios
├── contracts/
│   ├── operator-identity-headers.md     # Phase 1 — header + config + middleware contract
│   └── actor-attribution.md             # Phase 1 — request-context → audit-actor mapping per action
├── checklists/                          # Pre-existing (from /speckit-specify)
└── tasks.md                             # Phase 2 — created by /speckit-tasks
```

### Source Code (repository root)

```text
pkg/
└── operator/
    ├── identity.go                      # NEW: Identity value type, context carrier, Attribution() helper
    └── identity_test.go                 # NEW: context round-trip + attribution unit tests

internal/admin/
├── domain/
│   └── service.go                       # MODIFY: + ActorName string on AuditEvent
├── service/
│   ├── audit_emitter.go                 # MODIFY: map evt.ActorName → audit.Actor.Name
│   ├── audit_emitter_test.go            # MODIFY: assert Name mapping
│   ├── client_service.go                # MODIFY: 6 mutating methods derive attribution from ctx
│   └── client_service_test.go           # MODIFY: operator-present vs absent attribution cases
└── transport/http/
    ├── middleware.go                    # MODIFY: + OperatorIdentity(cfg) middleware
    ├── middleware_test.go               # MODIFY: header→context extraction cases
    └── routes.go                        # MODIFY: NewRouter accepts header cfg; wire middleware

internal/session/
├── domain/
│   └── service.go                       # MODIFY: + ActorName string on AuditEvent
├── service/
│   ├── audit_emitter.go                 # MODIFY: map evt.ActorName → audit.Actor.Name
│   ├── audit_emitter_test.go            # MODIFY: assert Name mapping
│   ├── session_service.go               # MODIFY: RevokeByClient derives attribution from ctx
│   ├── session_service_test.go          # MODIFY: operator-present vs absent attribution cases
│   ├── apikey_service.go                # MODIFY: api-key create/revoke derive attribution from ctx
│   └── apikey_service_test.go           # MODIFY: attribution cases
└── transport/http/
    ├── middleware.go                    # MODIFY: + OperatorIdentity(cfg) middleware
    ├── middleware_test.go               # MODIFY: header→context extraction cases
    └── routes.go                        # MODIFY: NewRouter accepts header cfg; wire middleware

cmd/client-admin/
├── config.go                            # MODIFY: + OperatorConfig{NameHeader,EmailHeader} (mapstructure:"operator") + defaults
├── config_test.go                       # MODIFY: defaults + env override assertions
└── main.go                              # MODIFY: pass cfg.Operator into NewRouter

cmd/session-manager/
├── config.go                            # MODIFY: + OperatorConfig{NameHeader,EmailHeader} (mapstructure:"operator") + defaults
├── config_test.go                       # MODIFY: defaults + env override assertions
└── main.go                              # MODIFY: pass cfg.Operator into NewRouter

tests/system/
├── us1_operator_attribution_test.go     # NEW: US1 — operator-present → operator + name (both services)
├── us2_system_default_test.go           # NEW: US2 — absent identity → system attribution
├── us3_operator_name_threaded_test.go   # NEW: US3 — actor.name preserved end-to-end
└── operator_helpers_test.go             # NEW: shared helpers (set headers, read audit actor)
```

**Structure Decision**: Cross-service feature following the established layered
pattern (domain → service → transport, with `cmd/*` for composition). The only
new package is `pkg/operator`, a shared pure value type placed in `pkg/`
alongside the existing `pkg/audit` and `pkg/secret` value-type precedents so
**both** services derive attribution from a single tested code path (the
SC-003 anti-divergence seam). Everything else is an additive modification to
existing files; no file is removed and no public `pkg/audit` contract changes.

## Attribution Scope (authoritative)

This table is the single source of truth for which emit sites change. "Convert"
= replace the hardcoded literal with `operator.FromContext(ctx).Attribution()`.
"Keep" = genuine client/agent/automated action, attribution unchanged.

| Service | Method (file:line) | Action | Current actor.type | Decision |
|---|---|---|---|---|
| client-admin | `client_service.go:94` Create | `client.create` | `system` | **Convert** (operator-or-system) |
| client-admin | `client_service.go:136` Delete | `client.delete` | `system` | **Convert** |
| client-admin | `client_service.go:168` AssignRole | `client.role.assign` | `operator` | **Convert** (drop literal; keep `assignedBy` as metadata) |
| client-admin | `client_service.go:195` RevokeRole | `client.role.revoke` | `system` | **Convert** |
| client-admin | `client_service.go:237` GrantPathRule | `client.path.grant` | `operator` | **Convert** (drop literal; keep `createdBy` as metadata) |
| client-admin | `client_service.go:278` RevokePathRule | `client.path.revoke` | `system` | **Convert** |
| session-manager | `session_service.go:523` RevokeByClient | `session.revoke` | `operator` | **Convert** (the issue's named site) |
| session-manager | `apikey_service.go:140` Create | `apikey.created` | `system` | **Convert** (operator dashboard action; FR-007/SC-004) |
| session-manager | `apikey_service.go:208` Revoke | `apikey.revoked` | `system` | **Convert** (operator dashboard action; FR-007/SC-004) |
| session-manager | `session_service.go` Create/Refresh/Validate | `session.*` | `client` | **Keep** — client-driven, not operator |
| session-manager | `apikey_service.go:315` Resolve | `mcp.identity.*` | `system` | **Keep** — broker/automated, no operator request |
| session-manager | `session_service.go:563` SweepExpired | `session.expire` | `system` | **Keep** — background sweep, no request context |

Rationale for including `apikey_service.go` create/revoke: they are
operator-facing mutating endpoints (`POST`/`DELETE /v1/api-keys`) currently
hardcoding `system`; leaving them would violate SC-004 when an operator
performs them. Resolve is broker-driven and correctly stays `system`. See the
review notes in `tasks.md` for the explicit decomposition into per-service work.

## Requirement Traceability

| Req | Component | Design Element |
|---|---|---|
| FR-001 | `transport/http/middleware.go` (both) | `OperatorIdentity` reads name+email headers into request context |
| FR-002 | `cmd/*/config.go` `OperatorConfig` (`mapstructure:"operator"`) | `operator.name_header` / `operator.email_header` overridable; defaults `X-Agentkeeper-Operator-Name` / `-Email` |
| FR-003 | `pkg/operator/identity.go` `Attribution()` | Identity present → type=`operator`, name=Name, id=Name-or-Email |
| FR-004 | `pkg/operator/identity.go` `Attribution()` | Identity absent/blank → type=`system` default |
| FR-005 | `internal/*/domain/service.go` + `audit_emitter.go` | `AuditEvent.ActorName` added and mapped to `audit.Actor.Name` |
| FR-006 | `client_service.go`, `session_service.go`, `apikey_service.go` | Hardcoded literals replaced per Attribution Scope table |
| FR-007 | Attribution Scope table | Every operator-attributable mutating emit derives from context, consistently across both services |
| FR-008 | `transport/http/routes.go` (both) | Middleware registered in the chi chain after `RequestID`, beside `RequestLogging`/`PanicRecovery` |
| FR-009 | `pkg/audit/event.go` (unchanged) | Reuses existing `Actor{ID,Type,Name}` + `ActorTypeOperator/System`; no model change |

## User Story Coverage

| Story | Description | Unit Tests | System Test |
|---|---|---|---|
| US1 (P1) | Attribute mutating actions to the acting operator | `Attribution()` operator case; middleware extraction; per-method attribution in both services | `us1_operator_attribution_test.go`: send operator headers → mutate on each service → audit actor = operator + correct name + id |
| US2 (P1) | Default to system when no operator present | `Attribution()` absent/blank cases; middleware absent case; per-method default | `us2_system_default_test.go`: mutate with no headers (and with mixed traffic) → audit actor = system |
| US3 (P2) | Carry operator name through to the audit record | emitter name-mapping tests (both); `Attribution()` returns name | `us3_operator_name_threaded_test.go`: operator action → `actor.name` populated in emitted JSONL; system action → name empty |

## Observability Design

### Structured Logs (zap)

| Field / event | Where | Notes |
|---|---|---|
| `operator_name`, `operator_present` | middleware (both services) | Added to request log; name only, never a secret |
| existing `admin.*` / `session.*` info logs | service layer | unchanged |

### Metrics (OpenTelemetry)

No new metric required. The existing `admin_audit_emit_total` /
`session_audit_emit_total` counters continue to cover emission. (Optional, not
required by spec: an `actor_type` attribute could be added later — out of scope.)

### Trace Spans

Existing `otelhttp` request span and `audit.emit` span are preserved. The
middleware does not open a new span (negligible work). Operator presence MAY be
recorded as a span attribute on the request span if cheap — non-blocking.

### Audit Events

The audit event itself is the primary observable: operator-attributed events now
carry `actor.type="operator"`, `actor.name="<operator>"`, `actor.id="<name|email>"`;
system-attributed events carry `actor.type="system"` with empty `actor.name`.

## Implementation Order (TDD)

Per Constitution §I, each phase writes failing tests first, then implementation.

### Phase 1: Shared `pkg/operator` (foundational, blocks both services)

1. Write `identity_test.go`: context round-trip (`WithIdentity`/`FromContext`),
   `Attribution()` for (a) name+email present → operator, (b) only name, (c) only
   email, (d) both blank/whitespace → system, (e) absent → system.
2. Implement `identity.go`: `Identity{Name,Email}`, unexported context key,
   `WithIdentity`/`FromContext`, and `Attribution() (actorType, actorID, actorName string)`.

### Phase 2: Domain command + emitter name mapping (both services)

1. Write/extend `audit_emitter_test.go` (both) asserting `ActorName` → `Actor.Name`.
2. Add `ActorName string` to `AuditEvent` in both `domain/service.go`.
3. Map `evt.ActorName` in both `audit_emitter.go`.

### Phase 3: Config (both services)

1. Write/extend `config_test.go` (both): default header names; env override
   (`AGENTKEEPER_OPERATOR_NAME_HEADER` etc.).
2. Add `OperatorConfig{NameHeader,EmailHeader}` (`mapstructure:"operator"`) to both `AppConfig` + defaults.

### Phase 4: Middleware extraction (both services)

1. Write/extend `middleware_test.go` (both): present → context populated; blank
   → absent; oversized/non-printable → treated as absent; case-insensitive header.
2. Implement `OperatorIdentity(nameHeader, emailHeader)` middleware; thread cfg
   through `NewRouter` and register after `RequestID`; update `main.go` wiring.

### Phase 5: Service-layer attribution (per Attribution Scope table)

1. client-admin: extend `client_service_test.go` for all 6 methods (operator vs
   system); convert literals to `operator.FromContext(ctx).Attribution()`,
   preserving `assignedBy`/`createdBy` as metadata.
2. session-manager: extend `session_service_test.go` (RevokeByClient) and
   `apikey_service_test.go` (create/revoke); convert literals.

### Phase 6: System tests (one per user story)

1. `operator_helpers_test.go`: spin up service(s) + file audit sink; helpers to
   send operator headers and read the emitted actor from JSONL.
2. `us1_*`, `us2_*`, `us3_*` per the User Story Coverage table.

### Phase 7: Validation gates

`make fmt` → `make lint` → `make test-unit` → `make test-system` →
`make vulncheck`; cross-check all FRs + SCs; confirm no `pkg/audit` change.

## Post-Design Constitution Re-Check

- **§I**: ✅ TDD order explicit per phase; each story has unit + system coverage.
- **§II**: ✅ One shared value type is the only abstraction, justified by SC-003.
  No new service/dep/store.
- **§III**: ✅ transport extracts, service decides, emitter maps — clean layers.
- **§IV**: ✅ No speculative interface; value type + reused `AuditEmitter` seam.
- **§V**: ✅ Deterministic system default, bounded header values, structured log
  field, no secret handling, no silent drops.

**Result**: PASS post-design.

## Complexity Tracking

> No constitution violations — table intentionally empty.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|---|---|---|
| — | — | — |
