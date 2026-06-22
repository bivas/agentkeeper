# Contract: Meta Endpoints (`/api/me`, `/api/roles`) + Health

**Feature**: `022-bff-meta-identity` | **Service**: `dashboard-api` (`:8084`) | **Consumed by**: dashboard SPA (`web/dashboard/`, via nginx `/api/*` proxy)

All operator-facing endpoints are served under `/api`. Health endpoints are at the root (probed directly by Kubernetes, not via the SPA/nginx hop). Every `/api/*` request first passes the operator-identity middleware (see `operator-identity.md`); in production mode an identity-less request is rejected **before** any handler runs.

---

## `GET /api/me` — current operator (FR-006, US1)

Returns the acting operator resolved by the identity middleware (proxy-supplied or, in dev mode, synthetic). Reads from request context only — **no I/O, no audit event** (FR-008).

**Request**: no body, no required query params.

**Response `200 OK`**:

```json
{ "name": "Alice Operator", "email": "alice@example.com" }
```

| Field | Type | Rule |
|---|---|---|
| `name` | string | the operator's display name; always non-empty when 200 is returned |
| `email` | string | the operator's email, or `""` when the proxy supplied only a name (US1 AC#2) |

**Behavior**:
- Name-only identity ⇒ `200` with `"email": ""` (US1 AC#2).
- Production mode + no identity ⇒ `401` (handled by middleware; this handler is never reached).

---

## `GET /api/roles` — assignable-role catalog (FR-007, US4, AC-02)

Read-through to client-admin `GET /v1/roles`. The operator identity is threaded downstream (see `downstream-threading.md`). **No audit event** is emitted (read; FR-008/SC-005).

**Request**: no body, no required query params.

**Response `200 OK`** — faithful mirror of the upstream catalog (SC-004):

```json
{
  "roles": [
    { "id": "0f8c…", "name": "admin",  "createdAt": "2026-06-01T10:00:00Z" },
    { "id": "1a2b…", "name": "viewer", "createdAt": "2026-06-02T11:30:00Z" }
  ]
}
```

| Field | Type | Rule |
|---|---|---|
| `roles` | array | the same set client-admin returns; not reordered, filtered, or defaulted |
| `roles[].id` | string (UUID) | passed through |
| `roles[].name` | string | passed through |
| `roles[].createdAt` | string (RFC 3339) | passed through |

**Error `502 Bad Gateway`** — upstream unavailable/unparseable (FR-013):

```json
{ "error": "upstream_unavailable", "message": "role catalog is temporarily unavailable" }
```

The BFF MUST NOT return a fabricated or partial catalog on upstream failure (FR-013, US4 edge case).

---

## `GET /healthz` — liveness

Always `200 OK` while the process is serving HTTP. Independent of upstream health so a transient client-admin blip never causes the BFF to be killed (research R10).

```json
{ "status": "healthy" }
```

---

## `GET /readyz` — readiness

Probes client-admin reachability (the `/api/roles` dependency).

- `200 OK` → `{ "status": "ready" }`
- `503 Service Unavailable` → `{ "status": "not_ready", "reason": "client-admin unreachable" }`

---

## Cross-cutting

| Aspect | Rule |
|---|---|
| Content type | `application/json; charset=utf-8` on all responses |
| Unknown route | `404` `{ "error": "not_found", … }` |
| Wrong method | `405` `{ "error": "method_not_allowed", … }` |
| Middleware chain | `otelhttp` → `RealIP` → RequestID → operator-identity → RequestLogging → PanicRecovery (research R10) |
| Audit | **No** endpoint in this feature emits an audit event (FR-008) |
| Observability | each `/api/roles` call records a downstream-duration histogram; each production rejection increments a counter; request log carries `operator_present` |
