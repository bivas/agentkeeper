# Quickstart & Validation Guide: BFF Sessions Endpoints

**Feature**: `024-bff-sessions` | **Date**: 2026-06-22

Runnable validation scenarios proving the feature works end-to-end. This is a
*validation/run guide* — implementation details live in `tasks.md` (later) and the
code. Contracts: [`bff-sessions-api.md`](./contracts/bff-sessions-api.md),
[`downstream-fanout.md`](./contracts/downstream-fanout.md),
[`operator-intent-audit.md`](./contracts/operator-intent-audit.md). Entities:
[`data-model.md`](./data-model.md).

## Prerequisites

- Go (repo `go.mod` version) + Docker (Testcontainers system tests).
- **The BFF foundation (`#30` / `022-bff-meta-identity`) merged into the working
  branch** — it provides the BFF server, operator-identity extraction, and the
  downstream-threading helper this slice composes onto (research R1). Without it,
  the slice cannot build/run.
- Wave 1 endpoints available downstream: session-manager `GET /v1/sessions` +
  `DELETE /v1/sessions/{id}`, client-admin `GET /v1/clients`.

## Build & gates (constitution)

```bash
make fmt
make lint
make test-unit      # grouping/aggregation, cursor round-trip, mapping, audit emission
make test-system    # //go:build system — US1 + US2 with real dependencies
make build          # compiles cmd/dashboard-api with the sessions slice registered
make vulncheck
```

## Scenario 1 — Active sessions grouped by client (US1)

**Goal**: one summary row per client with correct aggregates + working group paging
and **no audit event** (FR-001, FR-002, FR-003, FR-008 / SC-001, SC-005).

Setup (system test): seed N clients in client-admin, each with several sessions of
mixed `createdAt/expiresAt/lastActivityAt/rotatedAt` in session-manager; note a
baseline of the audit JSONL.

```bash
curl -s "http://localhost:8084/api/sessions?limit=2" | jq
```

Expected:
- `groups[]` has **one row per client**; each row carries `clientId`,
  `clientName` (resolved from client-admin; falls back to id if name unresolved),
  `sessionCount`, and `earliestCreatedAt` / `latestExpiresAt` / `latestActivityAt`
  / `latestRotationAt` matching the seeded sessions (SC-001).
- With more than `limit` clients, `nextCursor` is non-empty; replaying it returns
  the next groups with **no gaps/duplicates**; the final page returns
  `nextCursor: ""`.
- A client with exactly one session appears as a one-session group with consistent
  aggregates (edge case).
- A window/filter matching nothing returns `{ "groups": [], "nextCursor": "" }`
  (edge case — not an error).
- **The audit JSONL is byte-for-byte unchanged** across the call (SC-005).

Negative checks: window `> 7 days`, unknown `status`, malformed `cursor`, bad
`client_id`, `limit` out of range → `400 validation_failed`.

## Scenario 2 — Revoke a single session (US2)

**Goal**: revoke downstream + a paired, operator-attributed audit trail
(FR-004…FR-007 / SC-002, SC-003, SC-004).

```bash
curl -s -X DELETE "http://localhost:8084/api/sessions/<sessionId>" \
  -H "X-Forwarded-User: alice" -H "X-Forwarded-Email: alice@example.com" -H "X-Request-Id: corr-123" | jq
```

Expected (happy path):
- Response `200 { "sessionId": "<sessionId>", "status": "revoked" }`.
- The session is **revoked downstream** (a later session-manager validation fails).
- **Two audit events** exist for the action: the BFF `session.revoke`
  operator-intent event (`source=dashboard-api`, `target.type=session`,
  `actor.type=operator`, `correlationId=corr-123`) **and** the session-manager
  `session.revoke` event targeting the same session — sharing the correlation
  surface (SC-002).
- The downstream event is **operator-attributed** (operator headers threaded by the
  BFF — SC-004).

Variants:
- **Already revoked** → `200` (idempotent), operator-intent event with
  `metadata.idempotent="true"`.
- **Unknown id** → `404 not_found`, **no** operator-intent event.
- **Malformed id** → `400 validation_failed`, no downstream call, no event.
- **Downstream failure** (session-manager `503`/timeout) → BFF `502`/`504`, and an
  operator-intent event is **still** recorded with `result=error` +
  `metadata.downstream_status` (SC-003 — never silent success).

## Requirement / success-criteria traceability

| FR / SC | Validated by |
|---|---|
| FR-001, FR-002, SC-001 | Scenario 1 (one row per client + aggregates) |
| FR-003 | Scenario 1 (cursor paging, no gaps/dupes) |
| FR-008, SC-005 | Scenario 1 (audit JSONL unchanged) |
| FR-004, FR-005, SC-002 | Scenario 2 (revoked + paired trail, shared correlation, session target) |
| FR-006, SC-003 | Scenario 2 downstream-failure variant (operator-intent `error` event) |
| FR-007, SC-004 | Scenario 2 (operator identity threaded + operator-attributed) |
| Edge: single session / empty / already-revoked | Scenario 1 & 2 variants |

## Carried assumptions (confirm with downstream owner)

- **A1 — CLOSED by `032-session-rotated-at`** — `latestRotationAt` is now sourced
  from `max(rotatedAt)` over the group's non-null `rotatedAt` values (the
  session-list contract's dedicated rotation field), returning `""` when no
  session in the group has ever rotated. The `max(lastActivityAt)` proxy
  described in earlier drafts of this document is retired for rotation (R4).
- **A2 — CLOSED by `031-revoke-correlation-id` (issue #42)** — session-manager
  now stamps Event B's `correlationId` from the propagated request id via
  `pkg/httpmw/correlation.go` (extraction/propagation) and
  `internal/session/service/audit_emitter.go` (audit event stamping); both
  events carry the same correlation id end-to-end (R6).
