# Quickstart & Validation Guide: Operator Dashboard BFF — Meta Endpoints & Operator Identity

**Feature**: `022-bff-meta-identity` | **Service**: `dashboard-api` (`:8084`)

This guide proves the feature works end-to-end and maps each runnable check to the spec's Success Criteria and user stories. Details live in `contracts/` and `data-model.md`; this file is the **run guide**, not an implementation listing.

> **Definitions live in**: `contracts/meta-endpoints.md`, `contracts/operator-identity.md`, `contracts/downstream-threading.md`, `contracts/config.md`.

---

## Prerequisites

- Go 1.26.2 (per `go.mod`).
- Docker running (Testcontainers spins up PostgreSQL for the real client-admin in system tests).
- Repo deps already vendored (`go mod download`); **no new modules** are added by this feature.

---

## A. Automated gates (authoritative — constitution §Delivery)

Run from the repo root (worktree `…--022-bff-meta-identity`):

```bash
make fmt          # gofmt + goimports
make lint         # golangci-lint
make test-unit    # unit tests w/ coverage (TDD units: identity middleware, dev resolver, injector, roles client, handlers)
make test-system  # //go:build system — per-story Testcontainers tests (real client-admin + PostgreSQL)
make vulncheck    # govulncheck
make build        # compiles all binaries incl. cmd/dashboard-api
```

A feature is **not complete** until all of the above pass (constitution).

---

## B. Per-user-story validation

Each story has a `tests/system/` test (see `research.md` R11). The manual `curl` flows below mirror those tests for a reviewer running the service locally.

### Local run (development mode)

```bash
# Terminal 1: client-admin + PostgreSQL (see docs/development.md), e.g. via kind or docker compose
# Terminal 2: the BFF in relaxed dev mode
AGENTKEEPER_OPERATOR_DEV_ENABLED=true \
AGENTKEEPER_OPERATOR_DEV_NAME="Dev Operator" \
AGENTKEEPER_OPERATOR_DEV_EMAIL="dev@localhost" \
AGENTKEEPER_UPSTREAM_CLIENT_ADMIN_BASE_URL="http://localhost:8081" \
go run ./cmd/dashboard-api --config deploy/dashboard-api-config.yaml
# Expect a one-time startup WARN announcing relaxed dev-operator mode (SC-006, US3 AC#2).
```

### US1 — Identify the signed-in operator (P1) → SC-003

```bash
# Proxy-supplied identity (name + email)
curl -s localhost:8084/api/me \
  -H 'X-Agentkeeper-Operator-Name: Alice Operator' \
  -H 'X-Agentkeeper-Operator-Email: alice@example.com'
# Expect: {"name":"Alice Operator","email":"alice@example.com"}

# Name only → empty email, still 200 (US1 AC#2)
curl -s localhost:8084/api/me -H 'X-Agentkeeper-Operator-Name: Bob'
# Expect: {"name":"Bob","email":""}
```

### US2 — Reject unauthenticated requests in production (P1) → SC-001

```bash
# Run WITHOUT dev mode (production default): unset AGENTKEEPER_OPERATOR_DEV_ENABLED
curl -s -o /dev/null -w '%{http_code}\n' localhost:8084/api/me
# Expect: 401  (and client-admin receives NO call)

# Blank/whitespace-only identity is treated as absent → also 401 (US2 AC#2)
curl -s -o /dev/null -w '%{http_code}\n' localhost:8084/api/roles \
  -H 'X-Agentkeeper-Operator-Name:    '
# Expect: 401
```

### US3 — Local development without a proxy (P2) → SC-006

```bash
# With dev mode enabled (Terminal 2 above), no proxy identity:
curl -s localhost:8084/api/me
# Expect: {"name":"Dev Operator","email":"dev@localhost"}
# And: startup log announced relaxed mode exactly once.
```

### US4 — Provide the role catalog (P2) → SC-004

```bash
# Seed roles in client-admin first (POST /v1/roles), then:
curl -s localhost:8084/api/roles -H 'X-Agentkeeper-Operator-Name: Alice'
# Expect: {"roles":[{"id":"…","name":"admin","createdAt":"…"}, …]}  identical set to client-admin GET /v1/roles

# Upstream-down behavior (stop client-admin), then:
curl -s -o /dev/null -w '%{http_code}\n' localhost:8084/api/roles -H 'X-Agentkeeper-Operator-Name: Alice'
# Expect: 502  (NOT a fabricated/partial catalog — FR-013)
```

### US5 — Thread operator identity to backend services (P1) → SC-002

Asserted by the system test capturing client-admin's received headers: a `/api/roles` request with `X-Agentkeeper-Operator-Name: Alice` / `…-Email: alice@example.com` results in client-admin receiving those same `X-Agentkeeper-Operator-*` headers. The synthetic dev operator threads identically (US5 AC#2).

---

## C. Read endpoints emit no audit events → SC-005

After exercising `/api/me` and `/api/roles`, confirm **no** audit event was produced by the BFF (the BFF wires no auditor in this slice) and that client-admin emitted no audit event for the `GET /v1/roles` read (reads are non-mutating — verified in the US4 system test / by inspecting the client-admin audit log).

---

## D. Health

```bash
curl -s localhost:8084/healthz     # {"status":"healthy"} (always while serving)
curl -s localhost:8084/readyz      # {"status":"ready"} when client-admin reachable; 503 otherwise
```

---

## Success-criteria traceability

| Criterion | Validated by |
|---|---|
| SC-001 (prod rejects identity-less, no downstream call) | US2 curl + `us2_bff_reject_unauthenticated_test.go` |
| SC-002 (identity conveyed on every downstream call) | US5 system test (received-header assertion) |
| SC-003 (correct `/api/me` name + email) | US1 curl + `us1_bff_me_identity_test.go` |
| SC-004 (roles catalog identical to client-admin) | US4 curl + `us4_bff_roles_readthrough_test.go` |
| SC-005 (no audit event for reads) | §C + system tests |
| SC-006 (dev mode synthesis + one startup log) | US3 curl + `us3_bff_dev_operator_test.go` |
