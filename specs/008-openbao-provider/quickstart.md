# Quickstart: OpenBao Secret Provider

## Prerequisites

### 0. Platform Prerequisites

The broker is the **last** service in the dependency chain: it calls
`session-manager` (token → client identity), `client-admin` (path-rule
RBAC), and OpenBao (secret retrieval) on every request. Before running
`./bin/secret-broker` you need all three upstreams reachable, plus the
Postgres 16 instance that `session-manager` and `client-admin` share.
The recommended dev topology below mirrors what the system tests boot
(see `tests/system/us_openbao_broker_boundary_test.go` and
`tests/system/broker_helpers_test.go` — the same request shapes below
are exercised there, which IS the regression fence for this
quickstart: if you break the bodies in §4.5a / §4.5b, the boundary
suite fails).

All four dependencies can run as plain `docker run …` / local
processes — **no Compose, no Helm, no k8s is required** for this
walkthrough. Alternate deployments are fine so long as:

- `deploy/session-manager-config.yaml`'s `database.url` connection
  string resolves;
- session-manager's `server.address` (`:8082`) is reachable on
  `localhost:8082`;
- client-admin's `server.address` (`:8081`) is reachable on
  `localhost:8081`;
- OpenBao is reachable on `http://127.0.0.1:8200` with a token that
  can write under the `secret/` KV v2 mount.

#### (a) Postgres 16

Both `session-manager` and `client-admin` auto-migrate their schemas
on startup (see `migrate_on_start: true` in
`deploy/session-manager-config.yaml:6` and
`deploy/client-admin-config.yaml:6`; migration runners live under
`pkg/session/postgres` and `internal/admin/postgres` respectively),
so you only need the empty database to exist.

```bash
docker run -d --name agentkeeper-pg -p 5432:5432 \
  -e POSTGRES_USER=agentkeeper \
  -e POSTGRES_PASSWORD=agentkeeper \
  -e POSTGRES_DB=agentkeeper \
  postgres:16
```

User/password/db (`agentkeeper`/`agentkeeper`/`agentkeeper`) match
the connection string hard-coded in
`deploy/session-manager-config.yaml:2` and
`deploy/client-admin-config.yaml:2`. If you override any of the
three values you must also patch the `database.url` field in both
`deploy/*-config.yaml` files (or pass your own overriding configs
via each binary's `--config` flag).

#### (b) session-manager (listens `0.0.0.0:8082`)

```bash
make build-session                      # → ./bin/session-manager
./bin/session-manager --config deploy/session-manager-config.yaml
```

Schema migration runs before the HTTP listener is bound — the first
startup against an empty Postgres will take ~1s longer than
subsequent ones. See `deploy/session-manager-config.yaml` for the
full `database:` / `server:` stanzas.

#### (c) client-admin (listens `0.0.0.0:8081`)

```bash
make build-admin                        # → ./bin/client-admin
./bin/client-admin --config deploy/client-admin-config.yaml
```

Same auto-migration contract as session-manager; same Postgres
instance (both configs point at `postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper`).
See `deploy/client-admin-config.yaml`.

#### (d) OpenBao dev-server

Covered by §1 below — kept unchanged so the OpenBao-specific
walkthrough stays contiguous with §2 (seed a secret).

---

### Install Dev Tools (optional)

The local gate is **self-bootstrapping** (Theme 26 / T126–T128): running any
of `make fmt`, `make lint`, `make test-unit`, `make test-system`, or
`make vulncheck` on a fresh checkout automatically installs the pinned dev
tools (`goimports`, `golangci-lint`, `govulncheck`, `kustomize`) into
`.cache/tools/bin/` and writes a `$(TOOL_BIN)/.tools-ok` sentinel. You do
**not** need anything in `$PATH` beyond `go` itself — every tool is
invoked via its explicit workspace-local path.

You only need to run `make tools` explicitly if you want to pre-warm the
cache (e.g. a CI job that restores `.cache/tools/bin/` from a cache key,
or a reviewer who wants to populate the tool bin before running the
full gate):

```bash
make tools              # pre-populates .cache/tools/bin/.tools-ok
```

To force a tool reinstall (e.g. after bumping a pinned version or if a
binary goes missing), remove the sentinel or the whole cache and let the
next `make` target re-bootstrap:

```bash
rm -rf .cache/tools
make tools
```

### Runtime prerequisites

- Go 1.26+ installed
- Docker running (for OpenBao dev server and system tests)
- Existing Agentkeeper codebase checked out on `008-openbao-provider`
  branch

## 1. Start OpenBao Dev Server

```bash
docker run -d --name openbao-dev \
  -p 8200:8200 \
  -e BAO_DEV_ROOT_TOKEN_ID=dev-root-token \
  quay.io/openbao/openbao:latest \
  server -dev
```

## 2. Seed a Test Secret

```bash
export BAO_ADDR=http://127.0.0.1:8200
export BAO_TOKEN=dev-root-token

# KV v2 is enabled by default at "secret/"
bao kv put secret/agentkeeper/db-password value="s3cret"
```

## 3. Configure the Broker

The example block below mirrors the `provider:` stanza rendered by the
Theme 33 Kustomize overlay at
`deploy/kustomize/secret-broker/openbao/configmap.yaml` (see also D-8
*Kustomize Overlay* and Theme 33 / T155–T156 for overlay
self-containment). Keep these two in sync whenever the overlay
contract changes — the golden manifest at
`deploy/kustomize/secret-broker/openbao/overlay-rendered.golden.yaml`
is the authoritative source for field names and defaults; this
quickstart swaps only the auth stanza (`token` for local dev vs. `jwt`
in the cluster overlay).

Create `config.yaml`:

```yaml
provider:
  type: "openbao"
  openbao:
    address: "http://127.0.0.1:8200"
    kv_mount: "secret"
    kv_version: 2
    path_prefix: "agentkeeper"
    timeout: "10s"
    auth:
      method: "token"
      token:
        token_file: "/tmp/openbao-token"

session_manager:
  base_url: "http://localhost:8082"
  timeout: "5s"

client_admin:
  base_url: "http://localhost:8081"
  timeout: "5s"

server:
  address: ":8080"
  read_timeout: "10s"
  write_timeout: "10s"
  idle_timeout: "120s"
  shutdown_timeout: "30s"

audit:
  output_dir: "/var/lib/agentkeeper/audit"
  max_file_size: 1073741824
  rotate_day_boundary: true
  fsync_per_event: true
  drain_timeout: "30s"

log:
  level: "info"
  encoding: "json"

identity:
  revalidation_interval: "60s"
  session_ttl: "5m"
  session_rotation_threshold: 0.8
```

Write the dev token to a file:

```bash
echo -n "dev-root-token" > /tmp/openbao-token
```

## 4. Build and Run

```bash
make build
./bin/secret-broker --config config.yaml
```

## 4.5. Bootstrap a Test Client + Session Token

Before the broker will return the secret seeded in §2 it must (a)
recognise the caller as a registered client in `client-admin`, (b)
find a path-rule that authorises the requested secret path, and (c)
accept the bearer token as a live session in `session-manager`. The
two subsections below drive the three API contracts that system-test
helper `broker_helpers_test.go` (`adminCreateClient`,
`adminGrantPathRule`, `sessionProvisionCredentials`,
`sessionCreateSession`) exercises for every US1/US3 scenario — if
either pair of request bodies below drifts from what those helpers
send, the boundary suite under `tests/system/` will fail first, so
this walkthrough stays live against the regression fence.

> **Prerequisite:** the Postgres, session-manager, and client-admin
> processes from §0 (Platform Prerequisites) must already be up, and
> the broker from §4 must be running against `config.yaml`.

### 4.5a. Create a test client and grant it access to `db-password`

Register the client with `client-admin`. The response returns the
server-assigned UUID; capture it for the subsequent calls:

```bash
CLIENT_ID=$(curl -s -X POST http://localhost:8081/v1/clients \
  -H "Content-Type: application/json" \
  -d '{"displayName":"quickstart-client","metadata":{"purpose":"openbao-quickstart-walkthrough"}}' \
  | jq -r '.id')
echo "CLIENT_ID=$CLIENT_ID"
```

Authorise that client to read the `db-password` secret you seeded in
§2. The grant body is two fields — `pattern` and `createdBy` — with
no `patternType`: the server infers `exact` vs. `prefix_wildcard`
from the pattern syntax (see
`internal/admin/domain/path_rule.go`; trailing `/*` → wildcard, no
trailing `/*` → exact):

```bash
curl -s -X POST "http://localhost:8081/v1/clients/$CLIENT_ID/path-rules" \
  -H "Content-Type: application/json" \
  -d '{"pattern":"db-password","createdBy":"quickstart"}'
```

A broader `"pattern":"*"` grant (cluster-wide read) would also work
for this walkthrough, but the tightly scoped `db-password` rule
matches the least-privilege posture the broker's RBAC tests fence.

### 4.5b. Mint a session token

Session-manager requires a two-step exchange: first provision a
client secret (`POST /v1/credentials`), then redeem that secret for
a short-lived session token (`POST /v1/sessions`). Both endpoints
return 201 Created on success; the bodies you send must match the
shapes that `sessionProvisionCredentials` and `sessionCreateSession`
use in the system tests (see
`tests/system/broker_helpers_test.go:298-322`):

```bash
CLIENT_SECRET=$(curl -s -X POST http://localhost:8082/v1/credentials \
  -H "Content-Type: application/json" \
  -d "{\"clientId\":\"$CLIENT_ID\"}" \
  | jq -r '.secret')

SESSION_TOKEN=$(curl -s -X POST http://localhost:8082/v1/sessions \
  -H "Content-Type: application/json" \
  -d "{\"clientId\":\"$CLIENT_ID\",\"secret\":\"$CLIENT_SECRET\"}" \
  | jq -r '.token')
echo "SESSION_TOKEN=$SESSION_TOKEN"
```

`$SESSION_TOKEN` is the opaque bearer token the broker will present
to session-manager for identity resolution on every `/v1/secrets/access`
call (see §5). TTL defaults to `session.ttl` from
`deploy/session-manager-config.yaml` (1h); the broker's own
identity-cache refresh window is shorter and lives under the
`identity:` stanza in §3.

## 5. Retrieve a Secret

The broker exposes a single secret-retrieval endpoint:
`POST /v1/secrets/access` (see
`internal/broker/transport/http/routes.go` for the route registration
and `internal/broker/transport/http/handler.go:SecretAccess` for the
request/response contract). The secret path is carried in the JSON
body — **not** in the URL — so the endpoint is identical regardless of
which secret you are fetching. The `$SESSION_TOKEN` referenced below
is the bearer minted by §4.5b; if you jumped here directly, run
§4.5a then §4.5b first or the broker will reject the request at the
session-manager boundary before it ever touches OpenBao:

```bash
curl -X POST \
     -H "Authorization: Bearer $SESSION_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"path": "db-password"}' \
     http://localhost:8080/v1/secrets/access
```

**Request body schema** (`accessRequestBody` in
`internal/broker/transport/http/handler.go`):

| Field  | Type   | Required | Notes                                         |
| ------ | ------ | -------- | --------------------------------------------- |
| `path` | string | yes      | Secret path relative to `provider.openbao.path_prefix`; must be non-empty. |

**Success response** (HTTP 200, `successResponse` in
`internal/broker/transport/http/response.go`):

```json
{
  "value": "czNjcmV0",
  "correlationId": "5c9b1e0b-6f2e-4b0a-9d6c-3a1e7c8f9a2b",
  "accessedAt": "2026-04-17T09:30:21Z"
}
```

- `value` is **base64-encoded** raw secret bytes (decode with
  `base64 -d` or `echo ... | base64 --decode`).
- `correlationId` echoes the `X-Correlation-ID` request header if
  present, otherwise a server-generated UUID.
- `accessedAt` is RFC 3339, assigned at the moment the provider
  successfully returned the value.

**Error response** (HTTP 4xx/5xx, `errorResponse` in
`internal/broker/transport/http/response.go`):

```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "correlationId": "5c9b1e0b-6f2e-4b0a-9d6c-3a1e7c8f9a2b",
  "details": [
    { "field": "path", "message": "must not be empty" }
  ]
}
```

The Authorization header is required on every request: the broker
resolves the bearer token against Session Manager, enforces the
path-rule RBAC check at Client Admin, and only then fetches the
secret from OpenBao. Requests missing or carrying an invalid token
are rejected before OpenBao is touched.

## 6. Run Tests

Thanks to the self-bootstrap gate (see Prerequisites §0) you can run
any of the targets below on a fresh checkout — the first invocation
populates `.cache/tools/bin/` automatically:

```bash
make fmt                # gofmt + goimports   (auto-bootstraps tools)
make lint               # golangci-lint       (auto-bootstraps tools)
make vulncheck          # govulncheck         (auto-bootstraps tools)
make kustomize-check    # render + diff golden overlays (auto-bootstraps kustomize)
make test-unit          # unit tests across ./pkg/..., ./internal/..., ./cmd/... (no Docker)
make test-system        # system tests (requires Docker; has kustomize-check as a prerequisite)
make all                # full validation: fmt, lint, test, build
```

## Auth Method Quick Reference

### JWT Auth (Production)

```yaml
auth:
  method: "jwt"
  jwt:
    signing_key_file: "/path/to/private.pem"
    algorithm: "RS256"
    role: "broker"
```

Requires OpenBao JWT auth mount pre-configured with the corresponding public key.
This is the default rendered by the Theme 33 Kustomize overlay.

### AppRole Auth (CI)

```yaml
auth:
  method: "approle"
  approle:
    role_id_file: "/path/to/role-id"
    secret_id_file: "/path/to/secret-id"
```

### Static Token Auth (Dev)

```yaml
auth:
  method: "token"
  token:
    token_file: "/path/to/token"
```
