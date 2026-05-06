# Contract: `client-admin` additive endpoints

**Service**: existing `client-admin` (FR-120)
**Net delta**: 1 new route (`GET /v1/clients`) + 1 small change to read operator headers (FR-107).

The existing single-client routes (`GET /v1/clients/{id}`, `POST /v1/clients`, `DELETE /v1/clients/{id}`, role/path-rule routes) are **unchanged**. Only the list route is new and the operator-attribution change is purely additive.

---

## 1. New: `GET /v1/clients` — List clients

| | |
|--|--|
| Verb | GET |
| Path | `/v1/clients` |
| Auth | existing service-API auth (caller-identity API key) |
| Operator attribution | reads `X-Agentkeeper-Operator-Name`/`-Email` if present, sets `actor.type=operator`/`actor.name=...` on resulting audit emits (FR-107) |

### 1.1 Query parameters

| Param | Type | Default | Required | Notes |
|-------|------|---------|----------|-------|
| `status` | string (multi) | none | NO | One or more of `active` `suspended` `deleted` (repeated) |
| `name` | string | none | NO | Case-insensitive substring match (`ILIKE '%' || $name || '%'`). Length: 1..200. |
| `page_size` | int | 50 | NO | 1..200 (server-enforced; 400 on overrun) |
| `cursor` | string | none | NO | Opaque base64 cursor from prior response |

### 1.2 Response

**200 OK**:

```json
{
  "items": [
    {
      "id": "f4c1...",
      "display_name": "team-alice",
      "status": "active",
      "created_at": "2026-05-01T10:00:00Z",
      "updated_at": "2026-05-04T09:12:00Z",
      "metadata": {}
    }
  ],
  "next_cursor": ""
}
```

- Item shape: identical to the existing single-client `GET /v1/clients/{id}` response. The list endpoint adds NO fields and removes NO fields.
- `next_cursor`: `""` when no more pages; otherwise an opaque base64 string suitable for the next `cursor` query param.

### 1.3 Cursor encoding

Base64-URL-safe-no-padding of the JSON object:

```json
{"created_at":"2026-05-01T10:00:00.123456789Z","id":"f4c1..."}
```

The server MUST treat the cursor as opaque from the client's perspective; the format is internal and can change without breaking the client (clients pass it back unchanged).

### 1.4 Ordering

`ORDER BY created_at DESC, id DESC`. Stable under concurrent inserts thanks to the `id` tiebreaker.

### 1.5 Indexing

Required: `client_admin.clients(created_at DESC, id DESC)` composite. The existing single-column `created_at` index is INSUFFICIENT (it does not give a stable tiebreaker under cursor pagination). The migration plan adds the composite via the existing `golang-migrate` toolchain in `internal/admin/postgres/migrations/`.

### 1.6 Errors

| HTTP | Body | When |
|------|------|------|
| 400 | `{"error":"invalid_request","message":"page_size must be between 1 and 200"}` | `page_size > 200` |
| 400 | `{"error":"invalid_request","message":"invalid status value"}` | `status` not in allow-list |
| 400 | `{"error":"invalid_request","message":"invalid cursor"}` | Cursor decode fails |
| 401/403 | existing | service-API auth failure (unchanged) |
| 500 | `{"error":"internal_error","message":"..."}` | DB error |

### 1.7 Audit emission

The list endpoint is a READ. Per FR-105 (no read-path auditing) it does NOT emit an audit event. The single-client routes (existing + unchanged) do.

---

## 2. Operator attribution change (existing routes)

For every WRITE route on `client-admin` (`POST /v1/clients`, `DELETE /v1/clients/{id}`, role assign/revoke, path-rule grant/revoke):

- The handler reads `X-Agentkeeper-Operator-Name` and `X-Agentkeeper-Operator-Email` from the inbound request (FR-107).
- If `X-Agentkeeper-Operator-Name` is present and non-empty, the existing audit emission sets:

  ```go
  evt.Actor.Type = "operator"
  evt.Actor.Name = <header value>
  evt.Actor.ID   = <header value>      // we use Name as ID (no separate operator ID source)
  ```

- If `X-Agentkeeper-Operator-Email` is present and non-empty, it is included in `evt.Actor` via the existing `actor.metadata` map (no schema change to `pkg/audit.Actor` is required).
- If `X-Agentkeeper-Operator-Name` is absent, the existing `actor.type=client` / `actor.type=service` / `actor.type=system` shape is preserved unchanged. Edge-case "actor.type ambiguity" is resolved here: presence of header → operator, absence → existing shape.

The change lives in `internal/admin/transport/http/middleware.go` (a new `OperatorAttribution` middleware that stashes the header values in `context.Context`) and in `internal/admin/service/audit_emitter.go` (consumes the context value when building events).

---

## 3. Correlation-ID propagation (FR-101)

For every WRITE route on `client-admin`:

- The handler reads `X-Agentkeeper-Correlation-Id` from the inbound request. If non-empty, it is used as `evt.CorrelationID` on the resulting service-primitive audit event. If absent, `evt.CorrelationID` falls back to the chi `RequestID` of THIS request (existing behaviour).

The change lives in the same `OperatorAttribution` middleware.

---

## 4. Tests

| Test | What it catches |
|------|-----------------|
| `internal/admin/postgres/client_repo_list_test.go` | Cursor pagination correctness (3-page test with stable ordering under concurrent insert) |
| `internal/admin/transport/http/clients_list_handler_test.go` | 200 envelope; 400 on page_size overflow; 400 on invalid status; cursor round-trip |
| `internal/admin/service/audit_emitter_test.go` | Operator attribution from headers; correlation-id reuse; absent-header fallback |
| `tests/system/admin/list_clients_test.go` (existing system test extended) | End-to-end with real DB and pagination |

---

## 5. Migration / deploy

- **DB migration**: add `idx_clients_created_at_id` composite. Up-only (drop on rollback is safe — the single-column `created_at` index remains).
- **Backwards compat**: existing single-client routes unchanged; list endpoint is additive — old service-API callers see no change.
- **Config impact**: none (no new config keys).
- **Image rebuild**: required (binary code change). Single image tag bump.
