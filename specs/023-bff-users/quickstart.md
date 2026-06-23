# Quickstart & Validation: Operator Dashboard BFF — Users Endpoints

**Feature**: `023-bff-users` | **Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

This is a **validation/run guide**, not an implementation guide. It proves the
Users slice works end-to-end. Implementation code lives in `internal/bff/...` and
`cmd/dashboard-api`; concrete request/response shapes are in
[contracts/](./contracts/).

## Prerequisites

- Go 1.26+, Docker (for Testcontainers system tests).
- This slice builds on the BFF foundation (#30 / `022-bff-meta-identity`). Ensure
  the `023-bff-users` branch is **rebased onto / merged after** `022` so the
  `internal/bff` foundation seams (config, router, operator extraction, outbound
  identity helper, operator-intent emitter, base downstream clients) are present.
- Downstream services reachable: `client-admin` (`:8081`), `session-manager`
  (`:8083`, with api-keys enabled), each backed by Postgres. The system tests
  spin these up via Testcontainers (`internal/testutil/pgcontainer`,
  `tests/system/*_helpers_test.go`).

## Build & gate

```bash
make fmt
make lint
make test-unit          # handler + service + client unit tests
make test-system        # //go:build system — per-story end-to-end
make build              # includes cmd/dashboard-api
make vulncheck
```

## Run locally

```bash
# Start client-admin + session-manager + Postgres (see docs/development.md), then:
AGENTKEEPER_CLIENT_ADMIN_BASE_URL=http://localhost:8081 \
AGENTKEEPER_SESSION_MANAGER_BASE_URL=http://localhost:8083 \
AGENTKEEPER_SERVER_ADDRESS=:8084 \
  ./bin/dashboard-api --config deploy/dashboard-api-config.yaml
```

Operator identity is supplied via headers (normally injected by the dashboard
nginx sidecar / foundation #30). For manual calls add:

```bash
-H 'X-Agentkeeper-Operator-Name: Dana Operator' \
-H 'X-Agentkeeper-Operator-Email: dana@example.com'
```

---

## Per-story validation scenarios

Each maps to a user story's **Independent Test** in [spec.md](./spec.md) and is
backed by a `//go:build system` test (`tests/system/us{N}_bff_users_*_test.go`).

### US1 — Browse & find clients (read, no audit)
1. Seed several clients across statuses.
2. `GET /api/users?pageSize=2&status=active&name=acme`.
3. **Expect**: a paged subset matching client-admin's list for those filters; a
   `nextCursor` when more remain; an empty `name` match returns `clients: []`
   (not an error). **No** new audit events (assert audit count unchanged).

### US2 — Composite detail (read, no audit)
1. Create a client; assign a role, grant a path-rule, create an API key, create a
   few active sessions.
2. `GET /api/users/{clientId}`.
3. **Expect**: one body containing `client`, `roles`, `pathRules`, `apiKeys`, and
   `activeSessionCount` consistent with the downstream services; a client with
   none of these returns empty collections + `activeSessionCount: 0`. **No** audit
   events. Stop a downstream service and confirm the detail returns `502/503`
   (never a partial body — research R6).

### US3 — Create & delete client (paired audit)
1. `POST /api/users {displayName}` → `201`.
2. **Expect**: client created in client-admin; **two** audit events sharing one
   correlation/trace — a `dashboard-api` `client.create` intent (actor=operator)
   + the client-admin creation event.
3. `DELETE /api/users/{clientId}` → `204`; same paired-audit for `client.delete`.
4. Force a downstream failure (e.g., delete a non-existent client) and confirm the
   `client.delete` intent is **still** recorded with `Result.Status=error`
   (FR-012).

### US4 — Roles & path-rules (paired audit, correct verb)
1. Assign then revoke a role; grant then revoke a path-rule.
2. **Expect**: each action applied via client-admin and a paired audit trail with
   the matching verb (`role.assign`/`role.revoke`/`path_rule.grant`/
   `path_rule.revoke`); downstream `assignedBy`/`createdBy` reflect the operator.

### US5 — Mint & revoke secrets safely (one-time + redaction)
1. `POST /api/users/{clientId}/api-keys` → `201` with `key` present **once**.
2. `POST /api/users/{clientId}/credentials` → `201` with `secret` present **once**.
3. **Expect**: the raw `key`/`secret` appear only in these response bodies;
   service logs/traces contain none of them; the operator-intent audit records
   contain only `prefix` (key) / `credential_id` (credential) — never the raw
   value. Grep the audit file + captured logs for the raw value ⇒ **0 matches**
   (SC-003/SC-004).
4. `DELETE /api/users/{clientId}/api-keys/{keyId}` → `204`; paired audit
   `api_key.revoke`.

### US6 — Revoke all sessions (count + audit)
1. Create N active sessions for a client.
2. `POST /api/users/{clientId}/sessions/revoke-all` → `200 {revokedCount: N}`.
3. **Expect**: `revokedCount` equals the number revoked downstream; a paired
   `session.revoke_all` audit trail. With zero active sessions, `revokedCount: 0`
   and the intent event is still recorded (US6 AS-2).

---

## Success-criteria checklist (maps to spec SC-001…SC-007)

- [ ] SC-001: every mutation ⇒ operator-intent + downstream event, one correlation/trace.
- [ ] SC-002: downstream-failed mutations still record an intent event with the failure result.
- [ ] SC-003: 0 raw key/credential values in logs, traces, or audit records.
- [ ] SC-004: raw secret returned in exactly one response, never again.
- [ ] SC-005: composite detail returns all five parts for existing clients (or fails whole).
- [ ] SC-006: 0 audit events for `GET /api/users` and `GET /api/users/{id}`.
- [ ] SC-007: list results match client-admin for all paging/status/name combinations.
