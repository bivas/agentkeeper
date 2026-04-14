# Quickstart: Client Admin Service

**Feature Branch**: `002-client-admin`

## Prerequisites

- Go 1.26+ installed
- PostgreSQL 18+ running (local or container)
- `golangci-lint` installed
- `goimports` installed
- `govulncheck` installed
- Docker (for system tests with Testcontainers)

## Build

```bash
make build
```

Produces `bin/client-admin`.

## Configure

The service reads configuration from `deploy/client-admin-config.yaml` or
`/etc/agentkeeper/`, with environment variable overrides prefixed `AGENTKEEPER_`.

Minimal config for local development:

```yaml
database:
  url: "postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper?sslmode=disable"
  max_open_conns: 10
  min_conns: 5
  conn_max_lifetime: "5m"
  migrate_on_start: true

cache:
  authorization_ttl: "30s"

audit:
  output_dir: "/tmp/agentkeeper/audit"

server:
  address: ":8081"

log:
  level: "info"
  encoding: "json"
```

Environment variable overrides:

```bash
export AGENTKEEPER_DATABASE_URL="postgres://..."
export AGENTKEEPER_SERVER_ADDRESS=":8081"
export AGENTKEEPER_CACHE_AUTHORIZATION_TTL="30s"
```

## Run

```bash
# Start PostgreSQL (example with Docker)
docker run -d --name agentkeeper-pg \
  -e POSTGRES_USER=agentkeeper \
  -e POSTGRES_PASSWORD=agentkeeper \
  -e POSTGRES_DB=agentkeeper \
  -p 5432:5432 \
  postgres:18

# Run the service (migrations run automatically on start)
./bin/client-admin --config deploy/client-admin-config.yaml
```

## Test

```bash
# Unit tests
make test-unit

# System tests (requires Docker for Testcontainers)
make test-system

# All tests
make test

# Lint + format + vulncheck
make fmt
make lint
make vulncheck

# Full validation
make all
```

## Example Usage

```bash
BASE=http://localhost:8081/v1

# Register a client
curl -s -X POST $BASE/clients \
  -H 'Content-Type: application/json' \
  -d '{"displayName":"secret-bot","metadata":{"team":"platform"}}' | jq .

# Create a role
curl -s -X POST $BASE/roles \
  -H 'Content-Type: application/json' \
  -d '{"name":"deployer"}' | jq .

# List roles
curl -s $BASE/roles | jq .

# Assign a role
curl -s -X POST $BASE/clients/{clientId}/roles \
  -H 'Content-Type: application/json' \
  -d '{"roleId":"...","assignedBy":"operator-001"}' | jq .

# Grant a path rule
curl -s -X POST $BASE/clients/{clientId}/path-rules \
  -H 'Content-Type: application/json' \
  -d '{"pattern":"payments/db-password","createdBy":"operator-001"}' | jq .

# Check authorization
curl -s -X POST $BASE/authorize \
  -H 'Content-Type: application/json' \
  -d '{"clientId":"...","path":"payments/db-password"}' | jq .

# Get client details
curl -s $BASE/clients/{clientId} | jq .

# Soft-delete a client
curl -s -X DELETE $BASE/clients/{clientId} | jq .

# Health check
curl -s http://localhost:8081/healthz | jq .
```
