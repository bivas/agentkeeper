# Quickstart: Session Manager

**Feature Branch**: `003-session-manager`

## Prerequisites

- Go 1.26+ installed
- PostgreSQL 18+ running (local or container)
- `golangci-lint` installed
- `goimports` installed
- `govulncheck` installed
- Docker (for system tests with Testcontainers)
- client-admin service running (for client registry integration), or
  mock available for standalone testing

## Build

```bash
make build
```

Produces `bin/session-manager`.

## Configure

The service reads configuration from `config.yaml` in the working directory or
`/etc/agentkeeper/`, with environment variable overrides prefixed `AGENTKEEPER_`.

Minimal config for local development:

```yaml
database:
  url: "postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper_sessions?sslmode=disable"
  max_open_conns: 25
  max_idle_conns: 10
  conn_max_lifetime: "5m"
  migrate_on_start: true

session:
  default_ttl: "1h"
  max_ttl: "24h"
  sweep_interval: "5m"

cache:
  enabled: false
  validation_ttl: "30s"

client_registry:
  base_url: "http://localhost:8081"
  timeout: "5s"

audit:
  output_dir: "/tmp/agentkeeper/audit"
  log_successful_validations: false

server:
  address: ":8082"
  read_timeout: "5s"
  write_timeout: "10s"
  idle_timeout: "120s"
  shutdown_timeout: "15s"

log:
  level: "info"
  encoding: "json"

otel:
  enabled: true
  exporter: "stdout"
  service_name: "session-manager"
```

Environment variable overrides:

```bash
export AGENTKEEPER_DATABASE_URL="postgres://..."
export AGENTKEEPER_SERVER_ADDRESS=":8082"
export AGENTKEEPER_SESSION_DEFAULT_TTL="1h"
export AGENTKEEPER_CACHE_ENABLED="true"
export AGENTKEEPER_CLIENT_REGISTRY_BASE_URL="http://localhost:8081"
```

## Run

```bash
# Start PostgreSQL (example with Docker)
docker run -d --name agentkeeper-sessions-pg \
  -e POSTGRES_USER=agentkeeper \
  -e POSTGRES_PASSWORD=agentkeeper \
  -e POSTGRES_DB=agentkeeper_sessions \
  -p 5433:5432 \
  postgres:18

# Start client-admin (prerequisite for client registry resolution)
./bin/client-admin --config config-admin.yaml

# Run the session-manager (migrations run automatically on start)
./bin/session-manager --config config.yaml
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
BASE=http://localhost:8082/v1

# Provision a credential for a client (admin operation)
curl -s -X POST $BASE/credentials \
  -H 'Content-Type: application/json' \
  -d '{"clientId":"a1b2c3d4-...","createdBy":"operator-001"}' | jq .
# Save the returned "secret" value — it is shown only once

# Create a session (authenticate)
curl -s -X POST $BASE/sessions \
  -H 'Content-Type: application/json' \
  -d '{"clientId":"a1b2c3d4-...","secret":"the-secret-from-above"}' | jq .
# Save the returned "token" value

# Validate a session (hot-path, used by secret-broker)
curl -s -X POST $BASE/sessions/validate \
  -H 'Content-Type: application/json' \
  -d '{"token":"the-token-from-above"}' | jq .

# Refresh a session
curl -s -X POST $BASE/sessions/{sessionId}/refresh | jq .

# Get session status (operator diagnostic)
curl -s $BASE/sessions/{sessionId} | jq .

# Revoke all sessions for a client (operator or cross-service)
curl -s -X DELETE $BASE/sessions/by-client/{clientId} | jq .

# Health check
curl -s http://localhost:8082/healthz | jq .
```
