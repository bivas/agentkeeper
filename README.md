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
    SM-->>Broker: Session A (rotatedAt null, expires T+5m)

    Note over Broker: T+4m (80% TTL threshold)
    Broker->>SM: Create new session (rotatesFromSessionId: A)
    SM-->>Broker: Session B (rotatedAt = createdAt, expires T+9m)
    Note over Broker: Atomic swap: A → B

    Note over Broker: T+8m (80% of Session B TTL)
    Broker->>SM: Create new session (rotatesFromSessionId: B)
    SM-->>Broker: Session C (rotatedAt = createdAt, expires T+13m)
    Note over Broker: Atomic swap: B → C

    Note over Broker: If rotation fails:
    Broker->>SM: Create new session (rotatesFromSessionId: current)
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

## Demo (local Kind cluster)

The fastest way to see Agentkeeper in action is the one-command demo flow on a local [kind](https://kind.sigs.k8s.io/) cluster.

**Prerequisites:** Docker (≥4 GiB memory on macOS), `kind` ≥ v0.20, `kubectl`, `jq`, Go 1.26+.

```bash
# 1. Bring up the full stack (Postgres + all four services + pre-seeded secret).
make kind-up          # ~3-5 min on first run (image pull)

# 2. Start background port-forwards (returns once all four /healthz endpoints are healthy).
make kind-port-forward-bg

# 3. Run the end-to-end demo: register client → create role → assign path rule →
#    issue API key → open session → read secret → audit ping. Exits 0 in ≤30 s.
make kind-example

# 4. Stop port-forwards when done.
make kind-port-forward-stop

# 5. Tear down the cluster.
make kind-down
```

See [docs/kind.md §4](docs/kind.md#4-walk-the-full-http-demo) for a step-by-step walkthrough of what each call does, and [`kind/scripts/example.sh`](kind/scripts/example.sh) for the full script.

## Development

Local tooling (self-bootstrapping `fmt` / `lint` / `vulncheck`), running the
services locally, Kubernetes deployment on `kind`, end-to-end usage examples
(HTTP and MCP modes), MCP integration notes, security design, and the project
directory layout now live in [docs/development.md](docs/development.md). See
that guide for day-to-day contributor workflows.

## License

See [LICENSE](LICENSE) for details.
