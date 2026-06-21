# Implementation Plan: Paginated, Filterable Client List

**Branch**: `013-clients-list-endpoint` | **Date**: 2026-06-21 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/013-clients-list-endpoint/spec.md`

## Summary

Add a read-only `GET /v1/clients` endpoint to the existing `client-admin` service that
returns a paginated, filterable list of registered clients. The endpoint supports
**dual-mode pagination** (opaque keyset cursor *and* offset), filtering by one or more
lifecycle statuses (`active`, `suspended`, `deleted`), and a case-insensitive substring
search on the client display name. Each list item reuses the existing single-client
fetch representation (`clientProfileResponse`, including roles and path rules) so the
Operator Dashboard reuses one client shape. Results are returned in a stable,
deterministic order (`created_at ASC, id ASC`) so cursor pagination yields no gaps or
duplicates. The endpoint is read-only and emits **no audit events**.

The technical approach extends the established layered architecture: a new `List` method
on the existing `domain.ClientService` and `domain.ClientRepository` interfaces, a
keyset/offset SQL query in the PostgreSQL repository with **batched** role/path-rule
loading (3 bounded queries per page, never N+1), an opaque base64url cursor codec in the
HTTP transport layer, and a `ListClients` handler registered ahead of the existing
`/clients/{clientId}` route. A new index migration backs the keyset ordering.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: chi (HTTP router), pgx/v5 + pgxpool (PostgreSQL), viper (config),
zap (logging), OpenTelemetry SDK (metrics/traces), google/uuid (IDs), testify (assertions),
Testcontainers-go (system tests), golang-migrate/v4 (migrations). **No new external
dependencies** — cursor encoding uses stdlib `encoding/base64` + `encoding/json`.

**Storage**: PostgreSQL — existing `clients` table in the client-admin database. One additive
index migration (`002_add_clients_list_index`) on `(created_at, id)`. No schema/column changes.

**Testing**: Go `testing` + `testify`; handler unit tests with mock `ClientService`
(`internal/admin/transport/http`); repository system tests with Testcontainers Postgres
(`internal/admin/postgres`); end-to-end system tests (`tests/system`, `//go:build system`).

**Target Platform**: Linux server container, deployable on Kubernetes (existing client-admin
Deployment; no new runtime config required — page-size policy lives as code constants).

**Project Type**: Backend HTTP microservice (single Go module `github.com/bivas/agentkeeper`).

**Performance Goals**: Bounded per-request work proportional to page size (SC-005). Cursor
(keyset) path reads at most `pageSize + 1` client rows + 2 batched lookups, independent of
total client count. Default page size 50, hard maximum 200.

**Constraints**: Stable deterministic ordering across concurrent create/delete (FR-008,
SC-001); malformed pagination input rejected with a clear 400 (FR-012); no audit emission
(FR-009); reuse standard middleware chain (FR-010).

**Scale/Scope**: Operator-dashboard fleet listing (thousands of clients expected, not
millions). One new endpoint, one repository method, one service method, one index migration.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design.*

| Principle | Assessment | Status |
|-----------|------------|--------|
| **I. Test-First Delivery** | tasks.md will order unit tests (handler + cursor codec) and repository system tests before implementation; each user story (US1 list, US2 status filter, US3 name search) gets ≥1 end-to-end system test under `tests/system` with Testcontainers Postgres. | ✅ PASS |
| **II. Simple, Production-Grade Design** | Reuses existing layers; no new services/datastores. Dual-mode pagination + the keyset index are required by FR-002 / SC-005, not speculative. Batched profile loading is the simplest design that satisfies FR-004 **and** SC-005 (see Complexity Tracking). | ✅ PASS |
| **III. Explicit Layer Boundaries** | Cursor encode/decode and query-param parsing live in the HTTP transport layer; the domain carries a structured `ClientCursor`; the repository owns SQL. No business rules leak into adapters. | ✅ PASS |
| **IV. Interface-Driven Composition** | Extends the existing `domain.ClientService` and `domain.ClientRepository` interfaces with `List`; no new speculative interfaces. The mock at the existing seam is extended for tests. | ✅ PASS |
| **V. Security, Errors, Observability** | Read-only; reuses the existing auth model for client-admin read routes (no new authz). All input-validation failures return explicit 400s (no silent failure). Inherits RequestID/RequestLogging/PanicRecovery/OTel middleware; the repo query is wrapped in the existing `inst.observe` span+metric helper. No audit by design (FR-009). | ✅ PASS |
| **Technical Standards** | Go + make + viper + zap + OTel + testify + Testcontainers, golangci-lint/gofmt/goimports. All satisfied; no new tooling. | ✅ PASS |

**Initial Constitution Check: PASS.** **Post-Design Constitution Check (after Phase 1): PASS** — no new violations introduced; the single justified complexity (batched profile loading) is documented below.

## Project Structure

### Documentation (this feature)

```text
specs/013-clients-list-endpoint/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 output — decisions & rationale
├── data-model.md        # Phase 1 output — entities, query/cursor model, validation
├── quickstart.md        # Phase 1 output — runnable validation guide
├── contracts/
│   └── list-clients.md  # Phase 1 output — HTTP contract + internal interface contract
├── spec.md              # Feature specification (already committed)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by /speckit-plan)
```

### Source Code (repository root)

```text
internal/admin/
├── domain/
│   ├── client.go            # Client, ClientStatus enum, IsValidClientStatus (existing — reused)
│   ├── repository.go        # +ListClientsQuery, ClientCursor, ClientPage; +ClientRepository.List
│   └── service.go           # +ClientService.List
├── service/
│   └── client_service.go    # +clientService.List (thin forward; NO audit emission — mirrors Get)
├── postgres/
│   ├── client_repo.go       # +ClientRepository.List (keyset/offset query + batched role/path-rule load)
│   └── migrations/
│       ├── 002_add_clients_list_index.up.sql    # NEW: index on clients (created_at, id)
│       └── 002_add_clients_list_index.down.sql  # NEW: drop index
└── transport/http/
    ├── routes.go            # +r.Get("/clients", handler.ListClients) above /clients/{clientId}
    ├── handler.go           # +ListClients handler, listClientsResponse DTO, query parsing
    ├── cursor.go            # NEW: opaque base64url(JSON) cursor encode/decode
    └── mock_test.go         # +List on mockClientService (test-only, keeps package compiling)

tests/
├── system/
│   └── us1_list_clients_test.go   # NEW: end-to-end system tests for US1/US2/US3 (//go:build system)
└── (repository system tests live beside code: internal/admin/postgres/client_repo_test.go)
```

**Structure Decision**: Single Go module with the established `client-admin` layered layout
(`domain` → `service` → `postgres` / `transport/http`), mirrored from the existing
fetch-by-id / create / delete endpoints. The feature is purely additive: it extends two
existing interfaces and adds one route; no new packages, services, or datastores are
introduced. `cmd/client-admin/main.go` wiring is unchanged because the new method is reached
through the already-wired `clientService`.

## Complexity Tracking

> Only the one item below requires justification; all other choices reuse existing patterns.

| Violation / Complexity | Why Needed | Simpler Alternative Rejected Because |
|------------------------|------------|--------------------------------------|
| Batched role + path-rule loading in `ClientRepository.List` (3 queries/page: clients page + `roles WHERE client_id = ANY($ids)` + `path_rules WHERE client_id = ANY($ids)`) instead of calling `GetProfile` per row | FR-004 / Acceptance 1.3 require each list item to reuse the **full single-client fetch representation** (`clientProfileResponse`, with roles + pathRules). SC-005 requires per-request work bounded by page size. | Per-row `GetProfile` (the literal reuse) issues `1 + 2N` queries per page → violates SC-005's bounded-work guarantee. Returning the lean `clientResponse` shape would be simpler but violates FR-004 / AS-1.3 (list item shape must equal fetch-by-id). Batching is the minimal design satisfying both. |
| New index migration `002_add_clients_list_index` on `clients (created_at, id)` | Backs the deterministic keyset ordering (FR-008) so the cursor path reads only `pageSize+1` rows (SC-005) rather than sorting the full filtered set each request | No index → Postgres sorts the entire filtered set per page, breaking SC-005's bounded-work guarantee at scale. The PK index alone does not order by `created_at`. |
