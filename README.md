# Agentkeeper

Agentkeeper is a brokered secrets-access platform for AI agents. Clients call Agentkeeper over HTTPS or MCP and never interact with secret backends directly. The system validates client identity, resolves assigned roles, enforces authorization on logical secret names, and returns only the secrets each agent is entitled to access.

## Why Agentkeeper

AI agents increasingly need access to secrets — API keys, database credentials, service tokens — but giving agents direct access to secret stores creates sprawl, audit gaps, and blast-radius problems. Agentkeeper introduces a broker layer that:

- **Hides backend internals** — clients see logical secret names, never provider-specific paths or tokens.
- **Enforces authorization before retrieval** — the broker checks identity, roles, and path rules before any secret material is touched.
- **Pre-bound caller identity** — MCP servers bind to a single client via an opaque API key at startup, eliminating per-call session management for AI agents.
- **Audits every interaction** — session creation, authorization decisions, API key lifecycle, and secret reads are recorded as structured JSON Lines events.
- **Supports multiple backends** — file-based encrypted storage ships first; the provider interface supports OpenBao, AWS Secrets Manager, and other backends.

## Architecture

```mermaid
graph TD
    Agent["AI Agent / Client"] -->|"HTTPS / MCP (stdio)"| Broker["Secret Broker<br/>(8080)"]
    Broker -->|"validate session<br/>resolve API key"| SM["Session Manager<br/>(8082)"]
    Broker -->|"check authorization"| CA["Client Admin<br/>(8081)"]
    Broker -->|"fetch secret"| SP["Secret Provider<br/>(file / vault)"]
    SM -->|"client lookup"| CA
    SM --> PG["PostgreSQL"]
    CA --> PG
    Broker -.->|"emit audit"| Auditor["Client Auditor<br/>(8080)"]
    SM -.->|"emit audit"| Auditor
    CA -.->|"emit audit"| Auditor
```

| Service | Port | Purpose |
|---------|------|---------|
| **Secret Broker** | 8080 | Public API — authenticates, authorizes, fetches, and returns secrets |
| **Session Manager** | 8082 | Validates client sessions, manages credentials and API keys |
| **Client Admin** | 8081 | Manages client lifecycle, UUID issuance, role assignment, path authorization |
| **Client Auditor** | 8080 | Receives and persists structured audit events |

## Request Flows

### HTTP Mode — Per-Request Session Token

1. Client calls `POST /v1/secrets/access` with a `Bearer` session token and a logical secret path.
2. The **Secret Broker** extracts the token and validates it against the **Session Manager**.
3. The Session Manager returns `client_id`, session state, and assigned roles.
4. The broker checks whether the logical secret path is authorized for that client via the **Client Admin**.
5. The broker resolves which provider stores the secret and retrieves it.
6. The secret value is returned to the client without exposing provider details.

### MCP Mode — Pre-Bound Caller Identity

```mermaid
sequenceDiagram
    participant Op as Operator
    participant SM as Session Manager
    participant Broker as Secret Broker (MCP)
    participant Agent as AI Agent

    Op->>SM: POST /v1/api-keys {client_id}
    SM-->>Op: {key: "agk_...", id, prefix}

    Op->>Broker: Start with --caller-identity agk_...
    Broker->>SM: POST /v1/api-keys/resolve {key}
    SM-->>Broker: {client_id, key_id, key_prefix}
    Broker->>SM: POST /v1/sessions {client_id, secret}
    SM-->>Broker: {token, session_id, expires_at}
    Note over Broker: Identity cached, ephemeral session active

    Agent->>Broker: tools/call agentkeeper_secret_get {path}
    Broker->>Broker: Use cached identity + current session
    Broker-->>Agent: {value, correlationId}
```

1. Operator creates an API key for a client via `POST /v1/api-keys`.
2. Operator starts the broker in MCP mode with `--caller-identity` or `AGENTKEEPER_CALLER_IDENTITY`.
3. The broker resolves the key to a client identity at startup, creates an ephemeral session, and begins serving.
4. The agent calls `agentkeeper_secret_get` with only a `path` parameter — no session token needed.

## API Key Lifecycle

```mermaid
stateDiagram-v2
    [*] --> Created: POST /v1/api-keys
    Created --> Active: Plaintext returned once
    Active --> Active: Periodic re-validation
    Active --> Revoked: DELETE /v1/api-keys/{id}
    Active --> Expired: expires_at reached
    Revoked --> [*]
    Expired --> [*]

    note right of Created: SHA-256 hash stored,<br/>raw key never persisted
    note right of Active: Max 5 active keys per client<br/>(configurable)
```

## Ephemeral Session Rotation

```mermaid
sequenceDiagram
    participant Broker as Secret Broker
    participant SM as Session Manager

    Note over Broker: Startup: key resolved
    Broker->>SM: Create ephemeral session (TTL: 5m)
    SM-->>Broker: Session A (expires T+5m)

    Note over Broker: T+4m (80% TTL threshold)
    Broker->>SM: Create new session
    SM-->>Broker: Session B (expires T+9m)
    Note over Broker: Atomic swap: A → B

    Note over Broker: T+8m (80% of Session B TTL)
    Broker->>SM: Create new session
    SM-->>Broker: Session C (expires T+13m)
    Note over Broker: Atomic swap: B → C

    Note over Broker: If rotation fails:
    Broker->>SM: Create new session
    SM--xBroker: Error (unavailable)
    Note over Broker: Continue with current session.<br/>Degrade only if session expires.
```

## Quick Start

### Prerequisites

- Go 1.26+
- Docker
- kubectl + kind (for Kubernetes deployment)
- PostgreSQL 16+ (for session-manager and client-admin)

### Build

```bash
make build          # Build all 4 binaries to ./bin/
make docker-build   # Build Docker images for all services
make test-unit      # Run unit tests across ./pkg/..., ./internal/..., ./cmd/...
make test-system    # Run system tests (requires Docker for Testcontainers)
```

### Local Dev Tooling (Self-Bootstrapping)

The `fmt`, `lint`, and `vulncheck` Make targets are self-bootstrapping: they
install pinned versions of `goimports`, `golangci-lint`, and `govulncheck`
into a workspace-local `.cache/tools/bin/` directory (gitignored) and invoke
them through explicit paths. Nothing needs to be on `$PATH` beyond `go` itself.

```bash
make tools          # (optional) pre-warm the pinned tool cache
make fmt            # gofmt + goimports
make lint           # golangci-lint
make vulncheck      # govulncheck

# Force a tool reinstall (after bumping a pin or if the cache is corrupted):
rm -rf .cache/tools && make tools
```

Pinned versions live at the top of the `Makefile`; bump them in a dedicated
commit so the sentinel at `.cache/tools/bin/.tools-ok` reinstalls cleanly.

### Local Development

```bash
# Start PostgreSQL
docker run -d --name agentkeeper-pg -p 5432:5432 \
  -e POSTGRES_USER=agentkeeper -e POSTGRES_PASSWORD=agentkeeper \
  -e POSTGRES_DB=agentkeeper postgres:16-alpine

# Start services (each in a separate terminal)
./bin/client-auditor --config deploy/config.yaml
./bin/client-admin --config deploy/client-admin-config.yaml
./bin/session-manager --config deploy/session-manager-config.yaml
./bin/secret-broker --config deploy/config.yaml
```

### Kubernetes Deployment

```bash
# Create kind cluster
kind create cluster --name agentkeeper

# Build and load images
make docker-build
kind load docker-image client-auditor:latest client-admin:latest \
  session-manager:latest secret-broker:latest --name agentkeeper

# Apply manifests
kubectl apply -k deploy/kustomize/base                 # client-auditor
kubectl apply -k deploy/kustomize/client-admin/base    # client-admin
kubectl apply -k deploy/kustomize/session-manager/base # session-manager
kubectl apply -k deploy/kustomize/secret-broker/base   # secret-broker

# For MCP mode with caller identity, create the API key secret:
kubectl create secret generic secret-broker-caller-identity \
  --from-literal=api-key=agk_<your-key-here>
```

## Usage Examples

### HTTP Mode (Traditional)

```bash
# 1. Register a client
curl -X POST http://localhost:8081/v1/clients \
  -H "Content-Type: application/json" \
  -d '{"displayName": "my-agent", "metadata": {"env": "prod"}}'
# → {"id": "<client-uuid>", "status": "active", ...}

# 2. Create a role and assign it
curl -X POST http://localhost:8081/v1/roles \
  -H "Content-Type: application/json" \
  -d '{"name": "secret-reader"}'

curl -X POST http://localhost:8081/v1/clients/<client-uuid>/roles \
  -H "Content-Type: application/json" \
  -d '{"roleId": "<role-uuid>", "assignedBy": "admin"}'

# 3. Grant path access
curl -X POST http://localhost:8081/v1/clients/<client-uuid>/path-rules \
  -H "Content-Type: application/json" \
  -d '{"pattern": "payments/*", "createdBy": "admin"}'

# 4. Create credentials and session
curl -X POST http://localhost:8082/v1/credentials \
  -H "Content-Type: application/json" \
  -d '{"clientId": "<client-uuid>"}'
# → {"secret": "<one-time-secret>", ...}

curl -X POST http://localhost:8082/v1/sessions \
  -H "Content-Type: application/json" \
  -d '{"clientId": "<client-uuid>", "secret": "<secret>"}'
# → {"token": "<session-token>", "expiresAt": "...", ...}

# 5. Access a secret
curl -X POST http://localhost:8082/v1/secrets/access \
  -H "Authorization: Bearer <session-token>" \
  -H "Content-Type: application/json" \
  -d '{"path": "payments/db-password"}'
# → {"value": "<base64-encoded-secret>", "correlationId": "...", ...}
```

### MCP Mode (Pre-Bound Identity)

```bash
# 1. Register client and grant access (same as HTTP mode steps 1-3)

# 2. Create an API key for the client
curl -X POST http://localhost:8082/v1/api-keys \
  -H "Content-Type: application/json" \
  -d '{"client_id": "<client-uuid>"}'
# → {"key": "agk_...", "id": "<key-uuid>", "prefix": "a1b2c3d4", ...}
# ⚠️ Save the key — it is returned only once

# 3. Create credentials for the client
curl -X POST http://localhost:8082/v1/credentials \
  -H "Content-Type: application/json" \
  -d '{"clientId": "<client-uuid>"}'

# 4. Start broker in MCP mode with the API key
export AGENTKEEPER_CALLER_IDENTITY="agk_..."
./bin/secret-broker --mode mcp --config deploy/config.yaml

# 5. Agent calls MCP tool — only path needed
# {"method": "tools/call", "params": {"name": "agentkeeper_secret_get", "arguments": {"path": "payments/db-password"}}}
```

### API Key Management

```bash
# List keys for a client (metadata only, no key material)
curl http://localhost:8082/v1/api-keys?client_id=<client-uuid>

# Revoke a key (immediate invalidation)
curl -X DELETE http://localhost:8082/v1/api-keys/<key-uuid>
```

## MCP Integration

The Secret Broker exposes an MCP (Model Context Protocol) tool for AI agent frameworks:

- **Tool**: `agentkeeper_secret_get`
- **Parameters**: `path` (required)
- **Transport**: stdio

In MCP mode, the broker is started with a pre-bound API key (`--caller-identity` or `AGENTKEEPER_CALLER_IDENTITY` env var). The agent calls the tool with only a `path` parameter — authentication is handled transparently via the pre-bound identity. The environment variable is recommended over the CLI flag to avoid `/proc` argument exposure.

## Security Design

- **API keys** stored as SHA-256 hashes — raw key returned once at creation, never persisted
- **Key prefix** (first 8 hex characters) used for identification in logs and audit events — raw key never logged
- **Client credentials** hashed with bcrypt before storage
- **Session tokens** SHA-256 hashed; raw tokens never persisted
- **Error uniformity** — non-existent, revoked, and expired key errors are identical to prevent enumeration
- **Ephemeral sessions** auto-rotate at 80% TTL for provider isolation
- All containers run as non-root (UID 65534) with read-only root filesystems
- Network policies restrict inter-service communication
- Secret values are never logged — audit events record operations, not payloads
- Authorization is enforced in the broker before any provider is contacted

## Project Structure

```
cmd/                    # Service entry points
  client-auditor/       # Audit ingestion service
  client-admin/         # Client lifecycle management
  session-manager/      # Session validation, credentials, and API keys
  secret-broker/        # Secret access broker (HTTP + MCP)
internal/               # Service-specific domain, transport, and storage
  auditor/              # Audit service internals
  admin/                # Client admin internals
  session/              # Session manager internals (incl. API key domain, service, repo)
  broker/               # Secret broker internals (incl. identity source, session rotation)
pkg/                    # Shared libraries
  audit/                # Audit event writer (JSON Lines)
  secret/               # Secret provider interface, file implementation, SessionContext
deploy/                 # Deployment configuration
  kustomize/            # Kubernetes manifests (base + per-service overlays)
tests/system/           # End-to-end system tests (Testcontainers)
```

## License

See [LICENSE](LICENSE) for details.
