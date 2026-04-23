# Quickstart: OpenBao Secret Provider

> **Closure update (AGE-341).** This quickstart has been revised to
> reflect the LLD closure for AGE-342:
>
> - **FR-090** — the broker's `provider.openbao.*` config block is
>   nested (Option A). Flat keys (`kv_mount`, `kv_version`,
>   `path_prefix`, `timeout`, shared `auth.mount_path`, flat TLS
>   `*_file` keys, `signing_key_file`, `subject`) are removed. A new
>   top-level `namespace` field is opt-in. `auth.jwt.audience` is
>   **required**; `auth.jwt.role` is **optional with a Viper default
>   of `"broker"`** (R5.2 PO-fidelity fix — see `plan.md` Revision
>   History).
> - **FR-101** — every OpenBao container reference in this document
>   now pulls `ghcr.io/openbao/openbao:latest` (GHCR is the canonical
>   distribution channel; `quay.io` is deprecated for OpenBao).
> - **FR-103** — the Kustomize overlay has moved from
>   `deploy/kustomize/secret-broker/openbao/` to
>   `deploy/kustomize/secret-broker/overlays/openbao/`. All overlay
>   references in this document point at the new path.
> - **FR-104 / FR-105** — the overlay now ships a `certmanager.yaml`
>   manifest for the broker's JWT signing key and mTLS client
>   certificate. See the **cert-manager prerequisites** stanza below
>   before deploying the overlay.

## Prerequisites

### 0. Platform Prerequisites

The broker is the **last** service in the dependency chain: it calls
`session-manager` (token → client identity), `client-admin` (path-rule
RBAC), and OpenBao (secret retrieval) on every request. Before running
`./bin/secret-broker` you need all three upstreams reachable, plus the
Postgres 16 instance that `session-manager` and `client-admin` use for
their schemas (each service owns its own logical database — see §0(a)).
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
`pkg/session/postgres` and `internal/admin/postgres` respectively).
Each service owns a **separate logical database** on a single
Postgres server so their independent `schema_migrations` tables do
not collide (see T207 — GREEN Evidence in
`specs/008-openbao-provider/tasks.md` for the architectural
rationale; this mirrors how the system-test harness has always
provisioned separate DBs per service — see
`tests/system/broker_helpers_test.go` and
`tests/system/session_helpers_test.go`). You only need the two
empty databases to exist.

```bash
docker run -d --name agentkeeper-pg -p 5432:5432 \
  -e POSTGRES_USER=agentkeeper \
  -e POSTGRES_PASSWORD=agentkeeper \
  -e POSTGRES_DB=agentkeeper_session \
  postgres:18

# Wait for Postgres to accept connections, then create the second DB.
# The official postgres:18 image only honours a single POSTGRES_DB on
# first boot, so the client-admin database is created as an explicit
# follow-up step.
until docker exec agentkeeper-pg pg_isready -U agentkeeper -d agentkeeper_session >/dev/null 2>&1; do
  sleep 1
done
docker exec -u postgres agentkeeper-pg \
  createdb -O agentkeeper agentkeeper_admin
```

User/password (`agentkeeper`/`agentkeeper`) and the two database
names (`agentkeeper_session` for session-manager,
`agentkeeper_admin` for client-admin) match the connection strings
hard-coded in `deploy/session-manager-config.yaml:9` and
`deploy/client-admin-config.yaml:9` (the `database.url` lines — the
comment block above them starts at line 2). If you override any of
those values you must also patch the `database.url` field in both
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
instance, but its **own** logical database — session-manager points
at `postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper_session`
and client-admin at
`postgres://agentkeeper:agentkeeper@localhost:5432/agentkeeper_admin`
(see §0(a) for the split-DB rationale and the `createdb` follow-up
step). See `deploy/client-admin-config.yaml`.

#### (d) OpenBao dev-server

Covered by §1 below — kept unchanged so the OpenBao-specific
walkthrough stays contiguous with §2 (seed a secret).

#### (e) `bao` CLI + `jq` (required for §2 seeding and §4.5 bootstrap)

§2 (secret seeding) invokes `bao kv put`, and §4.5a / §4.5b pipe
`curl` output through `jq -r` to capture the client-admin UUID and
session-manager session token. Both binaries live outside the
self-bootstrapping Go-toolchain cache (§Install Dev Tools below) and
must be installed separately before running those sections. Pick the
block that matches your host:

> **Host-arch note:** the OpenBao release tarballs follow GoReleaser's
> canonical naming (`bao_${BAO_VER}_${GOOS^}_${GOARCH}.tar.gz` — capital
> `Linux` / `Darwin`, literal `x86_64` for `amd64`). The Linux snippets
> below default to `x86_64`; replace the asset filename with
> `bao_${BAO_VER}_Linux_arm64.tar.gz` on aarch64 hosts (or with the
> matching Darwin variant if you are running the Linux block under
> emulation). The full asset list for a given release is at
> `https://github.com/openbao/openbao/releases/tag/v${BAO_VER}`.

**macOS (Homebrew):**

```bash
brew install openbao jq
```

**Debian / Ubuntu (apt):**

```bash
sudo apt update && sudo apt install -y jq
# OpenBao has no official apt package yet — install from release tarball:
BAO_VER=2.5.2   # see https://github.com/openbao/openbao/releases for latest
curl -fsSL "https://github.com/openbao/openbao/releases/download/v${BAO_VER}/bao_${BAO_VER}_Linux_x86_64.tar.gz" \
  | sudo tar -xz -C /usr/local/bin bao
```

**Fedora (dnf):**

```bash
sudo dnf install -y jq
BAO_VER=2.5.2   # see https://github.com/openbao/openbao/releases for latest
curl -fsSL "https://github.com/openbao/openbao/releases/download/v${BAO_VER}/bao_${BAO_VER}_Linux_x86_64.tar.gz" \
  | sudo tar -xz -C /usr/local/bin bao
```

**Generic Linux (`curl | tar -xz`, no package manager):**

```bash
BAO_VER=2.5.2
curl -fsSL "https://github.com/openbao/openbao/releases/download/v${BAO_VER}/bao_${BAO_VER}_Linux_x86_64.tar.gz" \
  | sudo tar -xz -C /usr/local/bin bao
# jq: install via your distro's package manager or:
curl -fsSL https://github.com/jqlang/jq/releases/download/jq-1.7.1/jq-linux-amd64 \
  -o /usr/local/bin/jq && chmod +x /usr/local/bin/jq
```

**Verification (must succeed before proceeding to §1):**

```bash
bao --version && jq --version
```

**Zero-install alternative — use the OpenBao container's `bao`:**
every `bao …` invocation below (e.g. `bao kv put …` in §2) can be
run without a host-installed CLI by prefixing with
`docker exec -e BAO_ADDR=http://127.0.0.1:8200 -e BAO_TOKEN=dev-root-token openbao-dev`
(the container name from §1). `jq` has no equivalent container
shortcut — the Compose variant in §7 still depends on host `jq` for
the bootstrap `curl | jq -r` pipelines.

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
- GNU `make` on `$PATH` — the §0(b), §0(c), and §4 build steps invoke
  `make build-session`, `make build-admin`, and `make build`
  respectively. On bare Debian/Ubuntu install it with
  `sudo apt install -y make` (or `build-essential` if you also need a
  C toolchain for `cgo`); on Fedora it lives in the base `make`
  package; macOS ships it with the Xcode Command Line Tools.
- Existing Agentkeeper codebase checked out on `008-openbao-provider`
  branch

## 1. Start OpenBao Dev Server

```bash
# FR-101 (AGE-341 closure): the canonical OpenBao image now lives on
# GHCR; quay.io is deprecated upstream and has shown elevated rate
# limiting / pull-through gaps for CI.
docker run -d --name openbao-dev \
  -p 8200:8200 \
  -e BAO_DEV_ROOT_TOKEN_ID=dev-root-token \
  ghcr.io/openbao/openbao:latest \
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
`deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml` (moved
under FR-103 — see also D-8 *Kustomize Overlay* and Theme 33 /
T155–T156 for overlay self-containment). Keep these two in sync
whenever the overlay contract changes — the golden manifest at
`deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`
is the authoritative source for field names and defaults; this
quickstart swaps only the auth stanza (`token` for local dev vs. `jwt`
in the cluster overlay). The YAML uses the nested FR-090 schema;
`kv.version` is the string `"v2"` (not an integer), and flat keys from
previous revisions (`kv_mount`, `kv_version`, `path_prefix`, `timeout`)
are no longer valid and will fail schema validation with a diagnostic
pointing at the new key.

Create `config.yaml`:

```yaml
provider:
  type: "openbao"
  openbao:
    address: "http://127.0.0.1:8200"
    # namespace: ""            # FR-090 — optional; set for OpenBao namespaces
    kv:
      mount: "secret"
      version: "v2"             # string; see FR-090 in contracts/broker-config.md
      path_prefix: "agentkeeper"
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
  # Repo-relative throwaway demo directory — created by `mkdir -p
  # .audit` in §4 below. Production deployments use the Kustomize
  # overlay (deploy/kustomize/secret-broker/overlays/openbao/ —
  # moved under FR-103) which renders
  # output_dir: /var/lib/agentkeeper/audit backed by a PVC — see
  # deploy/kustomize/base/ for the durable mount contract.
  output_dir: "./.audit"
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

The broker writes audit events to the `audit.output_dir` configured in
§3; create the repo-relative throwaway directory before starting the
binary (the path is already listed in the root `.gitignore`):

```bash
mkdir -p .audit
make build
./bin/secret-broker --config config.yaml
```

> **Production note.** The repo-relative `./.audit` path is a
> demo-only convenience. Production deployments use the Kustomize
> overlay at `deploy/kustomize/secret-broker/overlays/openbao/`
> (moved under FR-103 — see also the cert-manager prereq section
> below) which renders `output_dir: /var/lib/agentkeeper/audit`
> backed by a PVC. See `deploy/kustomize/base/` for the durable
> mount contract and D-8 *Kustomize Overlay* in `plan.md` for the
> rationale.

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
| `path` | string | yes      | Secret path relative to `provider.openbao.kv.path_prefix` (FR-090 nested schema — the legacy flat `provider.openbao.path_prefix` key is removed); must be non-empty. |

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

## 7. Minimal-Host Compose Variant (optional)

If you prefer not to run four separate `docker run` / `./bin/…`
invocations to stand up §0's platform prerequisites, the Compose
snippet below brings up all four long-lived dependencies (Postgres
16, OpenBao dev-server, `client-admin`, `session-manager`) with a
single command. The broker itself is intentionally **not** in this
file — you still build and run it on the host as in §4, because §3's
broker `config.yaml` references the published host ports
(`localhost:8080/8081/8082/8200`), and that IS the shape the
`tests/system/` boundary suite exercises. Only §0(a)–(d) are
replaced; §1 still works unchanged (`container_name: openbao-dev` is
preserved, so the `docker exec openbao-dev …` pattern from §0(e) and
§2 keeps working), as do §3–§5.

**Requirements.** Docker Engine 20.10+ / Docker Desktop 4.x with
Compose v2 (`docker compose …`, space-separated). Legacy Compose v1
(`docker-compose …`, hyphenated) also works with this file — only the
CLI name differs.

Save the following as `docker-compose.quickstart.yml` at the repo
root (same directory as `Makefile` / `Dockerfile`):

```yaml
# Minimal-host platform for specs/008-openbao-provider/quickstart.md §7.
# Replaces §0(a)-(d); everything from §1 onward is unchanged.
services:
  postgres:
    image: postgres:18
    environment:
      POSTGRES_USER: agentkeeper
      POSTGRES_PASSWORD: agentkeeper
      # Split-DB (T207, F5-extension-2): session-manager and
      # client-admin each own their own logical database to keep
      # their independent schema_migrations tables isolated. The
      # postgres:18 image honours a single POSTGRES_DB on first
      # boot (used here to seed agentkeeper_session); the second
      # database is created via the init script mounted below.
      # See specs/008-openbao-provider/tasks.md T207 — GREEN
      # Evidence for rationale and §0(a) for the native-flow
      # equivalent.
      POSTGRES_DB: agentkeeper_session
    volumes:
      # Seeds the agentkeeper_admin database on first boot. The
      # postgres:18 image runs any *.sh / *.sql file under
      # /docker-entrypoint-initdb.d/ exactly once, before
      # accepting client connections, so client-admin's migrator
      # finds its target database ready on startup.
      - ./deploy/postgres-init/01-create-admin-db.sh:/docker-entrypoint-initdb.d/01-create-admin-db.sh:ro
    ports: ["5432:5432"]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U agentkeeper -d agentkeeper_session"]
      interval: 2s
      timeout: 3s
      retries: 30

  openbao:
    # Name MUST be openbao-dev so §1 / §2 / §0(e)'s
    # `docker exec openbao-dev …` references keep working against
    # the Compose-managed server.
    # FR-101 (AGE-341 closure): GHCR is the canonical distribution
    # channel; quay.io is deprecated upstream.
    image: ghcr.io/openbao/openbao:latest
    container_name: openbao-dev
    command: server -dev
    environment:
      BAO_DEV_ROOT_TOKEN_ID: dev-root-token
    ports: ["8200:8200"]
    cap_add: [IPC_LOCK]
    healthcheck:
      test:
        - "CMD-SHELL"
        - "BAO_ADDR=http://127.0.0.1:8200 bao status"
      interval: 2s
      timeout: 3s
      retries: 30

  client-admin:
    # Builds the client-admin stage of the repo's multi-stage Dockerfile.
    build:
      context: .
      target: client-admin
    ports: ["8081:8081"]
    volumes:
      - ./deploy/client-admin-config.yaml:/etc/agentkeeper/config.yaml:ro
    environment:
      # Viper binds AGENTKEEPER_<KEY_WITH_DOTS_REPLACED_BY_UNDERSCORES>
      # → config fields (cmd/client-admin/config.go: v.AutomaticEnv() +
      # SetEnvPrefix("AGENTKEEPER") + SetEnvKeyReplacer(...)). The
      # override below points client-admin at the in-compose Postgres
      # (agentkeeper_admin database — see the split-DB note on the
      # postgres service above) instead of the mounted config file's
      # `localhost:5432` default.
      AGENTKEEPER_DATABASE_URL: "postgres://agentkeeper:agentkeeper@postgres:5432/agentkeeper_admin?sslmode=disable"
    depends_on:
      postgres:
        condition: service_healthy

  session-manager:
    build:
      context: .
      target: session-manager
    ports: ["8082:8082"]
    volumes:
      - ./deploy/session-manager-config.yaml:/etc/agentkeeper/config.yaml:ro
    environment:
      # Points session-manager at its own logical database
      # (agentkeeper_session) — see the split-DB note on the
      # postgres service above.
      AGENTKEEPER_DATABASE_URL: "postgres://agentkeeper:agentkeeper@postgres:5432/agentkeeper_session?sslmode=disable"
      AGENTKEEPER_CLIENT_REGISTRY_BASE_URL: "http://client-admin:8081"
    depends_on:
      postgres:
        condition: service_healthy
      client-admin:
        condition: service_started
```

**Bring up the platform:**

```bash
docker compose -f docker-compose.quickstart.yml up -d --build
docker compose -f docker-compose.quickstart.yml ps
# All four services should report (healthy) / Up within ~10–15 s.
```

**Continue the walkthrough** starting at §2 (seed the secret — use
`docker exec openbao-dev bao …` if you skipped the host `bao`
install in §0(e)), then §3 (broker `config.yaml` — unchanged), §4
(`mkdir -p .audit && make build && ./bin/secret-broker …`, still on
the host), §4.5 (bootstrap client + session token), and §5 (retrieve
the secret).

**Tear down when done (removes the anonymous Postgres volume):**

```bash
docker compose -f docker-compose.quickstart.yml down -v
```

**Limitations & caveats.**

- **Split-DB migration isolation (T207).** `session-manager` and
  `client-admin` each run `migrate_on_start: true` against their
  **own** logical database (`agentkeeper_session` and
  `agentkeeper_admin` respectively — see the postgres service's
  `POSTGRES_DB` + init script, and the matching native-flow step in
  §0(a)), so their independent `schema_migrations` tables stay
  isolated. This mirrors the system-test harness
  (`tests/system/broker_helpers_test.go` +
  `tests/system/session_helpers_test.go`, which have always
  provisioned separate DBs per service) and replaces the prior
  shared-`agentkeeper`-database arrangement that caused
  `client-admin` to fail with `no migration found for version 2:
  read down for version 2 migrations: file does not exist` whenever
  `session-manager` (which ships `002_api_keys.up.sql`) won the
  first-boot migration race. See `specs/008-openbao-provider/tasks.md`
  T207 — GREEN Evidence for the full rationale and the decision log
  on AGE-340.
- **Ephemeral state.** Postgres data lives in an anonymous volume
  that `docker compose down -v` wipes. Container-local audit output
  (`/tmp/agentkeeper/audit` inside each service — see the `audit`
  stanzas in `deploy/*-config.yaml`) disappears on container removal.
  The broker's host-side `./.audit/` from §4 survives.
- **Not a production topology.** Dev-mode OpenBao boots unsealed with
  the root token in memory, and `migrate_on_start: true` is a
  dev-convenience. Production deployments use the Kustomize overlays
  under `deploy/kustomize/` (see Theme 33 / D-8 *Kustomize Overlay*
  in `plan.md`).

**Troubleshooting.**

- `build target "session-manager" does not exist` — Compose
  <v2.20 may not parse the multi-stage `target:` keyword. Upgrade
  Docker Desktop / Engine, or pre-build manually with
  `docker build --target session-manager -t agentkeeper/session-manager:quickstart .`
  (and equivalent for `client-admin`), then swap `build: …` for
  `image: agentkeeper/session-manager:quickstart` in the file above.
- `connection refused` on 8081/8082 from the host-side broker — wait
  for the `depends_on.condition: service_healthy` gates to clear;
  Postgres first-start takes 5–10 s and session-manager / client-admin
  apply migrations before binding their listeners.
- `Error response from daemon: Conflict. The container name
  "/openbao-dev" is already in use` — a §1 OpenBao dev-server from an
  earlier run is still around. `docker rm -f openbao-dev` and retry.
- `address already in use` (5432/8081/8082/8200) — a previous
  `docker run` from §0(a)–(d) or a broker process is still bound.
  Stop it first (`docker rm -f agentkeeper-pg openbao-dev` plus
  `pkill -f '^./bin/(session-manager|client-admin|secret-broker)'`),
  then re-run `docker compose up -d`.

## Auth Method Quick Reference

> All auth-method snippets below use the **nested FR-090 schema**
> (AGE-341 closure): each method owns its own `mount_path`
> (defaulted when omitted — `jwt` / `approle`; token auth is
> mount-less). The pre-closure shared `auth.mount_path` key has been
> removed. For JWT, `audience` is **required**; `role` is **optional
> with a Viper default of `"broker"`** (R5.2 PO-fidelity fix, 2026-04-17).
> There is no `subject` field (the JWT's `sub` claim is derived at issue
> time as `"<issuer>/<role>"`; see
> `specs/008-openbao-provider/contracts/auth-method.md`).

### JWT Auth (Production)

```yaml
auth:
  method: "jwt"
  jwt:
    mount_path: "jwt"                    # optional; default "jwt"
    key_file: "/path/to/private.pem"     # renamed from signing_key_file
    algorithm: "RS256"
    issuer: "agentkeeper-broker"         # optional; default shown
    audience: "openbao"                  # REQUIRED (FR-090 PRD addition)
    role: "broker"                       # OPTIONAL; Viper default "broker" (R5.2)
    ttl: "5m"                             # optional; default 5m
```

Requires OpenBao JWT auth mount pre-configured with the corresponding public key
**and** the role's `bound_audiences` / `bound_subject` aligned with the config
above (the overlay's cert-manager-issued key is consumed via `key_file` — see
§Cert-manager prerequisites below). This is the default rendered by the
Theme 33 Kustomize overlay at
`deploy/kustomize/secret-broker/overlays/openbao/`.

### AppRole Auth (CI)

```yaml
auth:
  method: "approle"
  approle:
    mount_path: "approle"                # optional; default "approle"
    role_id_file: "/path/to/role-id"
    secret_id_file: "/path/to/secret-id"
```

### Static Token Auth (Dev)

```yaml
auth:
  method: "token"
  token:
    token_file: "/path/to/token"
    # Token auth is mount-less — no mount_path field.
```

## Cert-manager Prerequisites (Production Overlay)

> Applies only to the Kustomize overlay at
> `deploy/kustomize/secret-broker/overlays/openbao/`. Dev walkthroughs
> §1–§6 use the static token file in `/tmp/openbao-token` and do not
> need cert-manager.

The overlay assumes **cert-manager ≥ v1.13** is already installed in
the cluster and that a `ClusterIssuer` named `agentkeeper-ca` is
reachable from the broker's namespace. cert-manager is **not vendored
into the overlay** — operators install it once per cluster using the
upstream manifest or Helm chart, same as any other CRD-backed platform
add-on:

```bash
# cert-manager v1.13.x — CRDs + controllers + webhook.
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.13.5/cert-manager.yaml
kubectl -n cert-manager rollout status deploy/cert-manager-webhook --timeout=120s
```

### Bring your own `agentkeeper-ca` `ClusterIssuer`

The overlay's two `Certificate` resources reference
`issuerRef: {name: agentkeeper-ca, kind: ClusterIssuer}` and the overlay
does **not** materialize the issuer itself — cluster-scoped issuers are a
platform concern, not a workload concern. The operator MUST create the
`agentkeeper-ca` `ClusterIssuer` before applying the overlay, or the
two `Certificate` resources will sit in the `Pending` state indefinitely.

Three sample `ClusterIssuer` manifests ship as **commented-out** blocks
at the bottom of
`deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml`.
Uncomment the block that matches your cluster topology, move it into a
separate manifest (keep `certmanager.yaml` issuer-less by design), and
`kubectl apply -f` it before the overlay.

**(a) Self-signed `ClusterIssuer` — dev / demo only.** Zero external
dependencies; trust anchors never leave the cluster.

```yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: agentkeeper-ca
spec:
  selfSigned: {}
```

**(b) Internal-CA `ClusterIssuer` — production (recommended).** Bring
your own PEM-encoded CA cert+key as a `Secret` in the `cert-manager`
namespace and reference it from a CA-backed `ClusterIssuer`. This is
the standard production path aligned with `plan.md` §FR-104 Decision.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: agentkeeper-ca-key-pair
  namespace: cert-manager
type: kubernetes.io/tls
data:
  tls.crt: <base64-encoded CA certificate>
  tls.key: <base64-encoded CA private key>
---
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: agentkeeper-ca
spec:
  ca:
    secretName: agentkeeper-ca-key-pair
```

**(c) Let's Encrypt `ClusterIssuer` — publicly-resolvable workloads only.**
Let's Encrypt signs server certs for public DNS names; it is **not** a
substitute for `agentkeeper-ca` because the broker's `Certificate`
resources target in-cluster SANs (`broker.<namespace>.svc*`) that Let's
Encrypt cannot sign. Use Let's Encrypt only if you front the broker
with a public Gateway / Ingress that *also* consumes cert-manager, and
ship it alongside `agentkeeper-ca` as a second `ClusterIssuer`.

```yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt-prod
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: platform@example.com
    privateKeySecretRef:
      name: letsencrypt-prod-account-key
    solvers:
      - http01:
          ingress:
            class: nginx
```

Once cert-manager and the `agentkeeper-ca` `ClusterIssuer` are up, apply
the overlay:

```bash
kubectl apply -k deploy/kustomize/secret-broker/overlays/openbao/
```

### Rendered `Certificate` resources

The overlay renders two `Certificate` resources
(`deploy/kustomize/secret-broker/overlays/openbao/certmanager.yaml` —
new under FR-104 / FR-105):

| Certificate (kind)      | Purpose                           | Consumes-via            |
|-------------------------|-----------------------------------|-------------------------|
| `broker-jwt-signing-key` | RS256 private key for `auth.jwt` | `auth.jwt.key_file`     |
| `broker-openbao-client`  | mTLS client cert for OpenBao     | `tls.client.{cert,key}` + `tls.ca.file` |

Each `Certificate` targets a `Secret` of the same name, mounted into
the broker Pod at `/var/run/broker/jwt/` and `/var/run/broker/openbao/`
respectively. See the overlay's
[`README.md`](../../deploy/kustomize/secret-broker/overlays/openbao/README.md)
for the exact `Secret` ↔ ConfigMap path mapping.

#### Rotation semantics

cert-manager auto-renews each `Certificate` at 2/3 of the configured
`duration` (90d → renews at 60d). The broker does **NOT** hot-reload
certificate materials in-process; the drift is two-sided and each half
requires a **Pod restart within the cert `duration` window** to pick up
rotated PEM:

- **JWT signing-key rotation.** `pkg/jwtissuer/issuer.go` (`NewIssuer`)
  reads `auth.jwt.key_file` **once at process startup** and caches the
  parsed private key for the broker's lifetime. Every subsequent
  `Issue()` call — including `tryReauthLogin` on token re-auth — signs
  with the cached in-memory key; the file is never re-read on re-auth.
  A cert-manager rewrite of `broker-jwt-signing-key` produces fresh PEM
  on disk, but the broker keeps minting JWTs signed with the stale key
  until the Pod restarts. Startup re-reads the file fresh (no stale
  parent-process reuse).
- **mTLS client-cert rotation.** `pkg/openbao/provider.go`
  (`NewProvider`) calls `apiCfg.ConfigureTLS(...)` **once at process
  startup**; the cached `*api.Client`'s HTTP transport binds to that
  cert file. `pkg/openbao/token_lifecycle.go` (`retryReauth`) reuses the
  same `*api.Client` and **never rebuilds its HTTP transport**, so
  re-auth alone will **NEVER** pick up rotated cert material. A
  cert-manager rewrite of `broker-openbao-client` requires a Pod
  restart before the broker presents the new cert on the mTLS
  handshake.

**Canonical mitigation — Stakater Reloader.** Both halves share a
single auto-rollout mitigation: the overlay Deployment carries
`spec.template.metadata.annotations.reloader.stakater.com/auto: "true"`
so [Stakater Reloader](https://github.com/stakater/Reloader) fires a
rolling restart whenever cert-manager rewrites either
`broker-jwt-signing-key` or `broker-openbao-client`. Stakater Reloader
is a **cluster-wide prerequisite** alongside cert-manager ≥ v1.13 —
without it, operators MUST manually
`kubectl rollout restart deploy/secret-broker` within the cert
`duration` window on every renewal or the broker will continue
operating with stale in-process material until otherwise restarted.
