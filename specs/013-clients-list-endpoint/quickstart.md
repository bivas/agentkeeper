# Quickstart & Validation: Paginated, Filterable Client List

**Feature**: `013-clients-list-endpoint` | **Service**: `client-admin` | **Date**: 2026-06-21

This guide proves `GET /v1/clients` works end-to-end. It references
[`contracts/list-clients.md`](./contracts/list-clients.md) and
[`data-model.md`](./data-model.md) for shapes rather than duplicating them.

## Prerequisites

- Go 1.26+ toolchain; Docker running (Testcontainers needs it for system tests).
- Repo deps installed (`go mod download`).
- From repo root: `make build` succeeds.

## Automated validation (authoritative)

Run the test gates in TDD order (tests must exist and fail before implementation, then pass):

```bash
# Unit tests: handler query parsing, cursor codec, paging shape (mock service)
make test-unit

# System tests: repository keyset/offset + e2e endpoint over Testcontainers Postgres
make test-system

# Full gate before completion
make fmt && make lint && make test && make test-system && make vulncheck
```

Expected: all green; coverage reported. The system tests in
`tests/system/us1_list_clients_test.go` cover US1 (enumerate + cursor), US2 (status filter),
and US3 (name search), and the repository tests in
`internal/admin/postgres/client_repo_test.go` cover keyset paging, offset paging, and batched
profile assembly.

## Manual smoke test (optional)

Start a local Postgres and the service (defaults from `cmd/client-admin/config.go`):

```bash
# Postgres (matches default DSN: agentkeeper/agentkeeper@localhost:5432/agentkeeper)
docker run --rm -d --name ak-pg -e POSTGRES_USER=agentkeeper \
  -e POSTGRES_PASSWORD=agentkeeper -e POSTGRES_DB=agentkeeper -p 5432:5432 postgres:18-alpine

AGENTKEEPER_DATABASE_MIGRATE_ON_START=true ./bin/client-admin &
```

Seed a few clients, then exercise the endpoint:

```bash
# Seed
for n in alpha bravo charlie delta; do
  curl -s -XPOST localhost:8081/v1/clients -H 'content-type: application/json' \
    -d "{\"displayName\":\"$n-service\"}" >/dev/null
done

# US1 — first page (default pageSize 50) + cursor
curl -s 'localhost:8081/v1/clients' | jq '{count: (.clients|length), nextCursor}'

# US1 — small page to force pagination, then follow the cursor
CUR=$(curl -s 'localhost:8081/v1/clients?pageSize=2' | jq -r '.nextCursor')
curl -s "localhost:8081/v1/clients?pageSize=2&cursor=$CUR" | jq '.clients[].displayName'

# US1 — offset mode
curl -s 'localhost:8081/v1/clients?pageSize=2&offset=2' | jq '.clients[].displayName'

# US2 — filter by status (repeatable)
curl -s 'localhost:8081/v1/clients?status=active&status=suspended' | jq '.clients[].status'

# US3 — name substring (case-insensitive), combinable with status
curl -s 'localhost:8081/v1/clients?name=alph&status=active' | jq '.clients[].displayName'

# Edge — oversized pageSize is capped (success), not rejected
curl -s -o /dev/null -w '%{http_code}\n' 'localhost:8081/v1/clients?pageSize=9999'   # 200

# Edge — malformed cursor is rejected
curl -s -o /dev/null -w '%{http_code}\n' 'localhost:8081/v1/clients?cursor=not-a-cursor'  # 400

# Edge — no matches → empty list + 200 (not 404)
curl -s 'localhost:8081/v1/clients?name=zzzz-no-match' | jq '{count:(.clients|length), code:200}'
```

### Expected outcomes

| Check | Expected |
|-------|----------|
| Default list | ≤ 50 items; each item shape == fetch-by-id (`roles`, `pathRules` present) |
| Cursor walk | Following `nextCursor` returns every client once; `nextCursor` empty/absent on last page |
| Offset mode | Returns the requested window in the same `(createdAt, id)` order |
| Status filter | Only selected statuses returned; multiple statuses → union |
| Name search | Only display names containing the substring; combinable with status |
| `pageSize=9999` | `200`, at most 200 items |
| Bad cursor | `400 validation_failed` |
| No matches | `200` with `{"clients": []}` |

## Teardown

```bash
kill %1 2>/dev/null; docker rm -f ak-pg 2>/dev/null
```

## Validation gate (definition of done)

Per the constitution, the feature is complete only when `make fmt`, `make lint`, `make test`,
`make test-system`, and `make vulncheck` all pass, every user story has passing system-test
coverage, and the behaviors in the traceability table of `contracts/list-clients.md` are
verified.
