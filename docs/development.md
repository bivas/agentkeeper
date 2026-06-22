# Agentkeeper Development Guide

This document covers local development, build tooling, deployment, and usage
examples for contributors running Agentkeeper outside of production. The
top-level [README](../README.md) focuses on product overview and architecture;
hands-on how-to content lives here.

## Local Dev Tooling (Self-Bootstrapping)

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

To validate overall product stability before pushing or releasing (a fresh
parallel `lint` / `build` / `vulncheck` / `ui-lint`, then the images, then the
Go and UI unit gates plus the Testcontainers system suite), follow
[`docs/testing.md`](./testing.md).

## Local Development

```bash
# Start PostgreSQL
docker run -d --name agentkeeper-pg -p 5432:5432 \
  -e POSTGRES_USER=agentkeeper -e POSTGRES_PASSWORD=agentkeeper \
  -e POSTGRES_DB=agentkeeper postgres:18-alpine

# Start services (each in a separate terminal)
./bin/client-auditor --config deploy/config.yaml
./bin/client-admin --config deploy/client-admin-config.yaml
./bin/session-manager --config deploy/session-manager-config.yaml
./bin/dashboard-api --config deploy/dashboard-api-config.yaml
./bin/secret-broker --config deploy/config.yaml
```

## Dashboard BFF (`dashboard-api`)

The operator dashboard BFF listens on `:8084` and fans out to `client-admin`
(`:8081`) and `session-manager` (`:8083`). Operator identity is extracted from
inbound headers and forwarded to downstream services for audit attribution.

```bash
# Start dashboard-api (requires client-admin + session-manager)
./bin/dashboard-api --config deploy/dashboard-api-config.yaml

# List clients (read — no audit event)
curl http://localhost:8084/api/users \
  -H 'X-Agentkeeper-Operator-Name: Dana Operator' \
  -H 'X-Agentkeeper-Operator-Email: dana@example.com'

# Composite client detail (read — no audit event)
curl http://localhost:8084/api/users/<client-uuid> \
  -H 'X-Agentkeeper-Operator-Name: Dana Operator' \
  -H 'X-Agentkeeper-Operator-Email: dana@example.com'

# Create a client (mutating — emits operator-intent audit)
curl -X POST http://localhost:8084/api/users \
  -H 'Content-Type: application/json' \
  -H 'X-Agentkeeper-Operator-Name: Dana Operator' \
  -H 'X-Agentkeeper-Operator-Email: dana@example.com' \
  -d '{"displayName": "my-agent"}'
```

Users endpoints under `/api/users/*` cover the full client lifecycle: list/search,
create/delete, role and path-rule management, API key and credential minting, and
bulk session revocation. See [`specs/023-bff-users/quickstart.md`](../specs/023-bff-users/quickstart.md)
for the validation guide and [`specs/023-bff-users/contracts/users-api.md`](../specs/023-bff-users/contracts/users-api.md)
for the HTTP contract.

## Kubernetes Deployment

For a one-command bring-up of the full file-provider stack on Kind
(Postgres + four services + DEV-only secrets, with the central auditor
HTTP sink wired in), use `make kind-up`. See [`kind.md`](./kind.md)
for the full contributor walkthrough — prerequisites, port-forward
table, debugging loop, troubleshooting matrix, and teardown.

```bash
# One command — builds images, creates Kind, loads images, deploys
# everything, waits for ordered readiness:
make kind-up
make kind-status        # at-a-glance health table
make kind-port-forward  # foreground; Ctrl+C to stop
```

The lower-level kubectl recipe below is preserved for contributors
who need to drive a custom cluster (e.g. multi-node, alternative
overlays, or partial deployments):

```bash
# Create kind cluster
kind create cluster --name agentkeeper

# Build and load images
make docker-build
kind load docker-image client-auditor:latest client-admin:latest \
  session-manager:latest secret-broker:latest --name agentkeeper

# Apply manifests
kubectl apply -k deploy/kustomize/client-auditor/base  # client-auditor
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

### Session Revocation

Per-session revocation is available on the session-manager (`:8082`). See
[`specs/015-session-revoke-endpoint/contracts/http-api.md`](../specs/015-session-revoke-endpoint/contracts/http-api.md)
for the full HTTP contract (status codes, error envelope, audit semantics).

```bash
# Revoke a single session by id (idempotent — repeat returns 200 revoked)
curl -X DELETE http://localhost:8082/v1/sessions/<session-uuid>
# → {"sessionId":"<session-uuid>","status":"revoked"}

# Optional operator attribution for audit events (defaults to system when omitted)
curl -X DELETE http://localhost:8082/v1/sessions/<session-uuid> \
  -H 'X-Operator-Identity: alice@example.com'

# Confirm the token no longer validates
curl -X POST http://localhost:8082/v1/sessions/validate \
  -H 'Content-Type: application/json' \
  -d '{"token":"<session-token>"}'
# → {"valid":false,"reason":"session revoked",...}
```

To revoke **all** sessions for a client, use
`DELETE /v1/sessions/by-client/{clientId}` (see
[`specs/003-session-manager/contracts/http-api.md`](../specs/003-session-manager/contracts/http-api.md)).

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

## Operator Identity Trust Boundary

The `client-admin` and `session-manager` services attribute audit events to an **operator** when the
`X-Agentkeeper-Operator-Name` and/or `X-Agentkeeper-Operator-Email` HTTP headers are present on an
inbound request. The services consume these headers **as-is** — they do not authenticate the operator
or verify that the value matches any stored identity.

**Deployment requirement:** These services must never be directly reachable by untrusted clients.

The trusted BFF (Backend-For-Frontend) or ingress layer is responsible for:

1. **Stripping** any `X-Agentkeeper-Operator-*` headers supplied by end clients before forwarding the
   request (prevent header spoofing / audit attribution forgery).
2. **Injecting** the correct operator identity headers from the authenticated operator session (e.g.
   from the BFF's own session token / OIDC claims) so the downstream services can attribute the audit
   event to the real operator.

Without this ingress guard, any caller that can reach `client-admin` or `session-manager` directly
could set arbitrary operator headers and pollute the audit trail. See specs `#27`–`#30` (trusted BFF)
for the full authentication design; producing/authenticating operator headers is out of scope for
these services by design.

Header validation in the services (printable ASCII, ≤128 bytes, whitespace-as-absent) is a defence-
in-depth measure against log injection, not a substitute for the BFF trust boundary.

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
