# Quickstart & Validation: Operator-Identity Consumption & Actor Attribution

**Feature**: `019-operator-identity`

This guide proves the feature end-to-end. It assumes the repo toolchain
(Go 1.26+, `make`, Docker for Testcontainers) is available. Run all commands
from the worktree root.

## Prerequisites

- `make build` succeeds for `client-admin` and `session-manager`.
- Docker running (system tests use Testcontainers: PostgreSQL + file audit sink).

## Build & quality gates

```bash
make fmt
make lint
make test-unit
make test-system
make vulncheck
```

All must pass. `make all` runs fmt + lint + test + build as the default gate.

## Unit-level validation

The pure attribution helper and the middleware are the cheapest proof points:

```bash
go test ./pkg/operator/...
go test ./internal/admin/... ./internal/session/...
go test ./cmd/client-admin/... ./cmd/session-manager/...
```

Expected: `pkg/operator` covers operator-present, name-only, email-only,
blank/whitespace, and absent cases; both services' `audit_emitter` tests assert
`ActorName` reaches `audit.Actor.Name`; both services' service tests assert
operator-vs-system attribution per the Attribution Scope table.

## Scenario 1 — Operator attribution (US1 / SC-001)

**Goal**: a mutating action with operator headers is attributed to that operator.

1. Start `client-admin` (Testcontainers PostgreSQL + a temp audit dir).
2. Issue a mutating request with operator headers, e.g.:

   ```bash
   curl -s -X POST http://localhost:8081/v1/clients \
     -H 'Content-Type: application/json' \
     -H 'X-Agentkeeper-Operator-Name: alice' \
     -H 'X-Agentkeeper-Operator-Email: alice@example.com' \
     -d '{"displayName":"acme-prod"}'
   ```

3. Read the latest audit JSONL line and assert:
   - `actor.type == "operator"`
   - `actor.name == "alice"`
   - `actor.id == "alice"`  (name precedence; email used only when no name)

Repeat against `session-manager` (`DELETE /v1/sessions/by-client/{clientId}`)
to confirm the same operator attribution on the `session.revoke` event.

## Scenario 2 — System default (US2 / SC-002)

**Goal**: a mutating action with **no** operator headers defaults to system.

1. Issue the same mutating request **without** the operator headers.
2. Assert the emitted event has `actor.type == "system"` and an empty
   `actor.name`.
3. Mixed-traffic check: alternate requests with/without headers and confirm each
   event's attribution matches its own request (no leakage between requests).

## Scenario 3 — Name threaded end-to-end (US3 / SC-003)

**Goal**: the operator name survives from request → service command → JSONL, and
matches across services for a paired action.

1. Perform an operator action that produces a service-primitive event on each
   service for the same operator (`alice`).
2. Assert **both** emitted records carry `actor.name == "alice"`.
3. Perform a system action and assert `actor.name` is empty/absent.

## Configuration override check (FR-002)

Override the header names and confirm extraction follows config:

```bash
AGENTKEEPER_OPERATOR_NAME_HEADER='X-Op-Name' \
AGENTKEEPER_OPERATOR_EMAIL_HEADER='X-Op-Mail' \
  ./bin/client-admin --config deploy/client-admin-config.yaml
```

Send `X-Op-Name: bob` and confirm `actor.name == "bob"`; confirm the default
`X-Agentkeeper-Operator-Name` header is now ignored.

## References

- Header & config contract: `contracts/operator-identity-headers.md`
- Attribution mapping: `contracts/actor-attribution.md`
- Entities & data flow: `data-model.md`
- Decisions & rationale: `research.md`
- Authoritative emit-site scope: **Attribution Scope** table in `plan.md`
