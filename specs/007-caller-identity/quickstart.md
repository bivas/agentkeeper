# Quickstart: MCP Client Identity via Opaque API Key

**Branch**: `007-caller-identity`

## Prerequisites

- Go 1.26+
- Docker (for system tests via Testcontainers)
- PostgreSQL 16+ (runs in container for tests)
- Make

## Build

```bash
make build
```

## Run Session-Manager (with API Key Support)

```bash
./bin/session-manager --config config/session-manager.yaml
```

## Create an API Key

```bash
# Create a client via client-admin
CLIENT_ID=$(curl -s -X POST http://localhost:8081/v1/clients \
  -H "Content-Type: application/json" \
  -d '{"name": "my-agent"}' | jq -r '.id')

# Create credentials for the client
curl -s -X POST http://localhost:8083/v1/credentials \
  -H "Content-Type: application/json" \
  -d "{\"client_id\": \"$CLIENT_ID\", \"secret\": \"initial-secret\"}"

# Create an API key for the client
API_KEY=$(curl -s -X POST http://localhost:8083/v1/api-keys \
  -H "Content-Type: application/json" \
  -d "{\"client_id\": \"$CLIENT_ID\"}" | jq -r '.key')

echo "API Key: $API_KEY"
```

## Run Secret-Broker in MCP Mode with Caller Identity

```bash
# Option 1: CLI flag
./bin/secret-broker --mode mcp --caller-identity "$API_KEY" --config config/broker.yaml

# Option 2: Environment variable (recommended — avoids /proc exposure)
export AGENTKEEPER_CALLER_IDENTITY="$API_KEY"
./bin/secret-broker --mode mcp --config config/broker.yaml
```

## MCP Tool Usage (from Agent)

The agent calls the simplified tool — only `path` is needed:

```json
{
  "method": "tools/call",
  "params": {
    "name": "agentkeeper_secret_get",
    "arguments": {
      "path": "payments/db-password"
    }
  }
}
```

No `session_token` parameter. Authentication is pre-bound.

## API Key Management

```bash
# List keys for a client
curl -s "http://localhost:8083/v1/api-keys?client_id=$CLIENT_ID" | jq

# Revoke a key
KEY_ID="<key-id-from-create-response>"
curl -s -X DELETE "http://localhost:8083/v1/api-keys/$KEY_ID"
```

## Run Tests

```bash
# All tests
make test

# Unit tests only
make test-unit

# System tests only (requires Docker)
make test-system

# Full validation suite
make fmt && make lint && make test-unit && make test-system && make vulncheck
```

## Configuration Reference

See `contracts/broker-identity.md` for full CLI flags and YAML config
options for the identity subsystem.
