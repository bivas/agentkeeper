# Agentkeeper

Agentkeeper is a brokered secrets-access platform for AI agents. Clients call Agentkeeper over HTTPS or MCP and never interact with secret backends directly. The system validates client identity, resolves assigned roles, enforces authorization on logical secret names, and returns only the secrets each agent is entitled to access.

## Why Agentkeeper

AI agents increasingly need access to secrets — API keys, database credentials, service tokens — but giving agents direct access to secret stores creates sprawl, audit gaps, and blast-radius problems. Agentkeeper introduces a broker layer that:

- **Hides backend internals** — clients see logical secret names, never provider-specific paths or tokens.
- **Enforces authorization before retrieval** — the broker checks identity, roles, and path rules before any secret material is touched.
- **Audits every interaction** — session creation, authorization decisions, and secret reads are recorded as structured JSON Lines events.
- **Supports multiple backends** — file-based encrypted storage ships first; the provider interface supports OpenBao, AWS Secrets Manager, and other backends.

## Architecture

```
┌──────────────┐    HTTPS/MCP     ┌──────────────┐
│  AI Agent /  │ ──────────────▶  │ Secret Broker │
│  Client      │                  │   (8082)      │
└──────────────┘                  └──────┬───┬────┘
                                         │   │
                     ┌───────────────────┘   └─────────────────┐
                     ▼                                         ▼
              ┌──────────────┐                         ┌──────────────┐
              │   Session    │──── validates via ────▶  │ Client Admin │
              │   Manager    │                         │   (8081)     │
              │   (8082)     │                         └──────────────┘
              └──────────────┘                                │
                     │                                        │
                     ▼                                        ▼
              ┌──────────────┐                         ┌──────────────┐
              │  PostgreSQL  │                         │   Auditor    │
              │              │                         │   (8080)     │
              └──────────────┘                         └──────────────┘
```

| Service | Port | Purpose |
|---------|------|---------|
| **Secret Broker** | 8082 | Public API — authenticates, authorizes, fetches, and returns secrets |
| **Session Manager** | 8082 | Validates client sessions and returns canonical identity + roles |
| **Client Admin** | 8081 | Manages client lifecycle, UUID issuance, role assignment, path authorization |
| **Client Auditor** | 8080 | Receives and persists structured audit events |

## Request Flow

1. Client calls `POST /v1/secrets/access` with a `Bearer` session token and a logical secret path.
2. The **Secret Broker** extracts the token and validates it against the **Session Manager**.
3. The Session Manager returns `client_id`, session state, and assigned roles.
4. The broker checks whether the logical secret path is authorized for that client and role set via the **Client Admin**.
5. The broker resolves which provider stores the secret and retrieves it.
6. The secret value is returned to the client without exposing provider details.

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
make test-unit      # Run unit tests
make test-system    # Run system tests (requires Docker for Testcontainers)
```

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
```

## Usage Example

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
# → {"id": "<role-uuid>", ...}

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

## MCP Integration

The Secret Broker also exposes an MCP (Model Context Protocol) tool for AI agent frameworks:

- **Tool**: `agentkeeper_secret_get`
- **Parameters**: `session_token` (required), `path` (required)
- **Transport**: stdio

Agents obtain a session token via the HTTP API, then use the MCP tool for secret retrieval within their agent framework.

## Security Design

- Client credentials are hashed with bcrypt before storage
- Session tokens are SHA-256 hashed; raw tokens are never persisted
- All containers run as non-root (UID 65534)
- Read-only root filesystems with explicit volume mounts
- Network policies restrict inter-service communication
- Secret values are never logged — audit events record operations, not payloads
- Authorization is enforced in the broker before any provider is contacted

## Project Structure

```
cmd/                    # Service entry points
  client-auditor/       # Audit ingestion service
  client-admin/         # Client lifecycle management
  session-manager/      # Session validation and credentials
  secret-broker/        # Secret access broker (HTTP + MCP)
internal/               # Service-specific domain, transport, and storage
  auditor/              # Audit service internals
  admin/                # Client admin internals
  session/              # Session manager internals
  broker/               # Secret broker internals
pkg/                    # Shared libraries
  audit/                # Audit event writer (JSON Lines)
  secret/               # Secret provider interface and file implementation
deploy/                 # Deployment configuration
  kustomize/            # Kubernetes manifests (base + per-service overlays)
tests/system/           # End-to-end system tests (Testcontainers)
```

## License

See [LICENSE](LICENSE) for details.
