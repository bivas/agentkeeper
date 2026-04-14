# Quickstart: Secret Broker API

**Branch**: `005-secret-broker` | **Date**: 2026-04-14

## Prerequisites

- Go 1.26+ installed
- Running session-manager (default: `http://localhost:8083`)
- Running client-admin (default: `http://localhost:8081`)
- Secret provider base directory with at least one secret
- Audit output directory (default: `/var/lib/agentkeeper/audit`)

## Build

```bash
make build-broker
```

Or directly:

```bash
CGO_ENABLED=0 go build -v -ldflags "-s -w" -o ./bin/secret-broker ./cmd/secret-broker
```

## Run (HTTP mode — default)

```bash
./bin/secret-broker --config config.yaml
```

Or with environment overrides:

```bash
AGENTKEEPER_SERVER_ADDRESS=:8082 \
AGENTKEEPER_SESSION_MANAGER_BASE_URL=http://localhost:8083 \
AGENTKEEPER_CLIENT_ADMIN_BASE_URL=http://localhost:8081 \
AGENTKEEPER_PROVIDER_BASE_DIR=/var/lib/agentkeeper/secrets \
AGENTKEEPER_PROVIDER_ENCRYPTION_KEY_FILE=/etc/agentkeeper/encryption.key \
./bin/secret-broker
```

## Run (MCP stdio mode)

```bash
./bin/secret-broker --mode=mcp --config config.yaml
```

In MCP mode, the broker reads JSON-RPC from stdin and writes to stdout. The
`agentkeeper_secret_get` tool is registered automatically.

## Configuration

Create `config.yaml`:

```yaml
session_manager:
  base_url: "http://localhost:8083"
  timeout: "5s"

client_admin:
  base_url: "http://localhost:8081"
  timeout: "5s"

provider:
  type: "file"
  base_dir: "/var/lib/agentkeeper/secrets"
  encryption_key_file: "/etc/agentkeeper/encryption.key"

audit:
  output_dir: "/var/lib/agentkeeper/audit"
  max_file_size: 1073741824
  rotate_day_boundary: true
  fsync_per_event: true
  drain_timeout: "30s"

server:
  address: ":8082"
  read_timeout: "10s"
  write_timeout: "10s"
  idle_timeout: "120s"
  shutdown_timeout: "30s"

log:
  level: "info"
  encoding: "json"

otel:
  enabled: true
  service_name: "secret-broker"
  metric_exporter: "stdout"
  trace_exporter: "stdout"
```

Environment variables override YAML keys with `AGENTKEEPER_` prefix and `_` as
the nested separator (e.g., `AGENTKEEPER_SESSION_MANAGER_BASE_URL`).

## Usage Examples

### Retrieve a secret via HTTP

```bash
curl -X POST http://localhost:8082/v1/secrets/access \
  -H "Authorization: Bearer <session-token>" \
  -H "Content-Type: application/json" \
  -d '{"path": "payments/db-password"}'
```

Response:
```json
{
  "value": "czNjcmV0",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234",
  "accessedAt": "2026-04-14T12:00:00Z"
}
```

Decode the value: `echo "czNjcmV0" | base64 -d` → `s3cret`

### Check health

```bash
curl http://localhost:8082/healthz
```

### Run tests

```bash
make test-unit          # unit tests
make test-system        # system tests (requires Docker)
make test               # both
make lint               # linting
make fmt                # formatting
make vulncheck          # vulnerability scanner
make all                # fmt + lint + test + build
```
