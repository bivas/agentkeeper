# Quickstart: OpenBao Secret Provider

## Prerequisites

- Go 1.26+ installed
- Docker running (for OpenBao dev server and system tests)
- Existing Agentkeeper codebase checked out on `008-openbao-provider` branch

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

Create `config.yaml`:

```yaml
provider:
  type: "openbao"
  openbao:
    address: "http://127.0.0.1:8200"
    kv_mount: "secret"
    kv_version: 2
    path_prefix: "agentkeeper"
    auth:
      method: "token"
      token:
        token_file: "/tmp/openbao-token"

session_manager:
  base_url: "http://localhost:8083"

client_admin:
  base_url: "http://localhost:8081"

server:
  address: ":8080"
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

## 5. Retrieve a Secret

```bash
curl -H "Authorization: Bearer <valid-session-token>" \
     http://localhost:8080/v1/secrets/db-password
```

## 6. Run Tests

The local gate is **self-bootstrapping**: `make fmt`, `make lint`, `make vulncheck`,
and `make test-*` all depend on the `$(TOOL_BIN)/.tools-ok` sentinel and will
install pinned dev tools (`goimports`, `golangci-lint`, `govulncheck`) into
`.cache/tools/bin/` on first run. You do **not** need anything in `$PATH` beyond
`go` itself; tools are invoked via explicit workspace-local paths. The cache
lives under `.cache/` and is gitignored.

```bash
make tools              # (optional) pre-warm the pinned tool cache under .cache/tools/bin
make fmt                # gofmt + goimports (auto-bootstraps tools)
make lint               # golangci-lint   (auto-bootstraps tools)
make vulncheck          # govulncheck     (auto-bootstraps tools)
make test-unit          # Unit tests across ./pkg/..., ./internal/..., ./cmd/... (no Docker)
make test-system        # System tests (requires Docker)
make all                # Full validation: fmt, lint, test, build
```

To force a tool reinstall (e.g. after bumping a pinned version or if a tool
binary goes missing), simply remove the sentinel or the whole cache:

```bash
rm -rf .cache/tools
make tools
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
