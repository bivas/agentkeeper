# Quickstart & Validation: Per-Session Revocation

**Feature**: `015-session-revoke-endpoint` | **Service**: `session-manager`

This guide validates the feature end-to-end. It references the contract
(`contracts/http-api.md`) and data model (`data-model.md`) rather than restating them.
It is a run/validation guide — implementation belongs in `tasks.md`.

## Prerequisites

- Go 1.26+ toolchain (`make build` compiles the repo).
- Docker running (Testcontainers spins up PostgreSQL for system tests).
- From the repository root.

## Build & static gates

```bash
make fmt
make lint
make build
```

## Unit tests (run first; must fail before implementation — TDD)

```bash
# Repository, service, handler, and operator-identity accessor unit tests
go test ./internal/session/...
# or the constitution target:
make test-unit
```

Expected once implemented: green at every layer
(`postgres` `RevokeByID`, `service` `Revoke`, `transport/http` `RevokeSession`,
operator-identity context accessor).

## System tests (Testcontainers — one+ per user story)

```bash
go test -tags=system ./tests/system/ -run 'US1.*Revoke|SessionRevokeByID'
# or the constitution target:
make test-system
```

The system suite (`tests/system/us1_session_revoke_by_id_test.go`) provisions a real
PostgreSQL container + file auditor (pattern from `tests/system/session_helpers_test.go`).

## Manual validation scenarios

Assume the service is reachable at `$BASE` and a session has been created
(`POST /v1/sessions`) yielding `$SID` (and a `$TOKEN`).

### Scenario A — Revoke a single session (US1 / SC-001)

```bash
# 1. Revoke by id
curl -i -X DELETE "$BASE/v1/sessions/$SID"
# Expect: 200 OK  { "sessionId": "$SID", "status": "revoked" }

# 2. Validate the revoked token now fails
curl -s -X POST "$BASE/v1/sessions/validate" \
  -H 'Content-Type: application/json' -d "{\"token\":\"$TOKEN\"}"
# Expect: { "valid": false, "reason": "session revoked" }
```

### Scenario B — Sibling sessions unaffected (US1-AC2 / FR-002)

Create two sessions for the same client (`$SID1/$TOK1`, `$SID2/$TOK2`); revoke `$SID1`.

```bash
curl -i -X DELETE "$BASE/v1/sessions/$SID1"            # 200, status revoked
curl -s -X POST "$BASE/v1/sessions/validate" -H 'Content-Type: application/json' -d "{\"token\":\"$TOK2\"}"
# Expect: { "valid": true, ... }  (sibling still active)
```

### Scenario C — Unknown id → 404, no side effects (US1-AC3 / FR-006)

```bash
curl -i -X DELETE "$BASE/v1/sessions/$(uuidgen)"
# Expect: 404 not_found ; no audit event produced
```

### Scenario D — Idempotent repeat (US1-AC4 / FR-007)

```bash
curl -i -X DELETE "$BASE/v1/sessions/$SID"   # 200 revoked
curl -i -X DELETE "$BASE/v1/sessions/$SID"   # 200 revoked again (no error)
```

### Scenario E — Malformed id → 400 (FR-008)

```bash
curl -i -X DELETE "$BASE/v1/sessions/not-a-uuid"
# Expect: 400 validation_failed with details[].field = "sessionId"
```

### Scenario F — Audit attribution (US2 / FR-004, FR-005, SC-002, SC-003)

```bash
# With operator context → actor is the operator
curl -i -X DELETE "$BASE/v1/sessions/$SID" -H 'X-Operator-Identity: alice@example.com'
# Inspect audit output: one event, action=session.revoke,
#   target.type=session, target.id=$SID, actor.type=operator, actor.id=alice@example.com

# Without operator context → actor is system
curl -i -X DELETE "$BASE/v1/sessions/$SID2"
# Inspect audit output: actor.type=system, actor.id=system
```

## Acceptance → scenario coverage

| Acceptance | Scenario / Test |
|------------|-----------------|
| US1-AC1 (revoke + later validation fails) | A |
| US1-AC2 (siblings remain active) | B |
| US1-AC3 (unknown id → not found) | C |
| US1-AC4 (idempotent repeat) | D |
| US2-AC1/AC3 (operator-attributed, session target) | F (with header) |
| US2-AC2 (system default attribution) | F (without header) |
| Edge: malformed id | E |
| Edge: storage failure surfaced (no silent success) | unit/service test (simulated repo error → 503) |

## Final validation gates (constitution)

```bash
make fmt && make lint && make test && make test-system && make vulncheck
```

All gates green ⇒ feature complete.
