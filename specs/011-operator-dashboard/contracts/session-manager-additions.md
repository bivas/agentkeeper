# Contract: `session-manager` additive endpoints

**Service**: existing `session-manager` (FR-121, FR-122)
**Net delta**: 2 new routes (`GET /v1/sessions`, `DELETE /v1/sessions/{sessionId}`) + 1 small change to read operator headers (FR-107).

The existing routes (`POST /v1/sessions/...`, `DELETE /v1/sessions/by-client/{clientId}`, API-key + credential CRUD) are **unchanged**.

---

## 1. New: `GET /v1/sessions` — List sessions

| | |
|--|--|
| Verb | GET |
| Path | `/v1/sessions` |
| Auth | existing service-API auth |
| Operator attribution | reads `X-Agentkeeper-Operator-*` (FR-107) |

### 1.1 Query parameters

| Param | Type | Default | Required | Notes |
|-------|------|---------|----------|-------|
| `time_range` | string | `24h` | YES | Either `1h` `6h` `24h` `7d` (preset) OR `from=<RFC3339>&to=<RFC3339>`. Server enforces max 7 days (FR-071). |
| `client_id` | string | none | NO | UUID, single value |
| `status` | string (multi) | `active` | NO | One or more of `active` `expired` `revoked` |
| `order_by` | string | `client_created` | NO | One of `client_created` (default — `client_id ASC, created_at DESC`) or `created_desc` (`created_at DESC, id DESC`) |
| `page_size` | int | 50 | NO | 1..200 |
| `cursor` | string | none | NO | Opaque base64 cursor matching the `order_by` tuple |

### 1.2 Response

**200 OK**:

```json
{
  "items": [
    {
      "id": "uuid",
      "client_id": "uuid",
      "status": "active",
      "created_at": "2026-05-06T16:55:00Z",
      "expires_at": "2026-05-07T04:55:00Z",
      "last_activity_at": "2026-05-06T16:59:00Z",
      "api_key_prefix": "ak_x9k2",
      "metadata": {}
    }
  ],
  "next_cursor": ""
}
```

- Item shape: identical to the existing per-session response shape returned elsewhere in `session-manager`.
- `last_activity_at`: existing column; included in the SQL select.
- `api_key_prefix`: the first 8 chars of the API key bound to the session (safe to display; the raw key is never returned, FR-108).

### 1.3 Cursor / ordering

When `order_by=client_created`:

- SQL: `ORDER BY client_id ASC, created_at DESC, id DESC`.
- Cursor JSON: `{"client_id":"...","created_at":"...","id":"..."}`.

When `order_by=created_desc`:

- SQL: `ORDER BY created_at DESC, id DESC`.
- Cursor JSON: `{"created_at":"...","id":"..."}`.

Cursors are opaque base64 to the client.

### 1.4 Errors

| HTTP | `error` | When |
|------|---------|------|
| 400 | `invalid_request` | `time_range > 7d`; `from` after `to`; invalid `status` value; `page_size > 200`; invalid `order_by`; invalid cursor |
| 401/403 | existing | service-API auth failure |
| 500 | `internal_error` | DB error |

### 1.5 Audit

Read endpoint — no audit emission (FR-105).

### 1.6 Indexing

Required indexes (the SQL-builder side asserts these on startup):

- `session_manager.sessions(client_id, created_at DESC, id DESC)` — for the default `client_created` order
- `session_manager.sessions(created_at DESC, id DESC)` — for the alternate `created_desc` order

Composite indexes on `client_id, created_at` likely already exist (used for the existing per-client list endpoint); the migration adds `id` as the tiebreaker.

---

## 2. New: `DELETE /v1/sessions/{sessionId}` — Revoke single session

| | |
|--|--|
| Verb | DELETE |
| Path | `/v1/sessions/{sessionId}` |
| Auth | existing service-API auth |
| Operator attribution | reads `X-Agentkeeper-Operator-*` (FR-107) |

### 2.1 Behaviour

Atomic DB update flipping `sessions.status` from `active` to `revoked` (and stamping `revoked_at = now()`). Returns:

| HTTP | Body | When |
|------|------|------|
| 204 | (empty) | Success |
| 404 | `{"error":"not_found","message":"session not found or already revoked"}` | Session row missing OR `status != active` |
| 500 | `{"error":"internal_error","message":"..."}` | DB error |

### 2.2 Audit emission

On 204, emit a service-primitive audit event:

```json
{
  "schema_version": 1,
  "action": "session.revoke",
  "actor": { "type": "operator", "id": "alice", "name": "alice" },
  "target": { "type": "session", "id": "<sessionId>" },
  "result": { "status": "success" },
  "source": { "service": "session-manager", "version": "..." },
  "correlation_id": "<X-Agentkeeper-Correlation-Id>",
  "metadata": { "client_id": "<from-row>", "reason": "operator-action" }
}
```

If the inbound request lacks `X-Agentkeeper-Operator-Name`, fall back to the existing `actor.type=client`/`actor.type=service` shape.

### 2.3 Idempotency

- Repeated DELETEs return 404 on second call (the row was already flipped). The BFF surfaces this as a Mantine notification "Session not found or already revoked" (FR-029-style optimistic UX).

### 2.4 Edge cases

- **Concurrent revoke**: two operators click "Revoke" near-simultaneously. The DB UPDATE WHERE status='active' is atomic; one operator gets 204 + an audit event; the other gets 404 + no audit event. (Edge case "Concurrent revoke conflict".)
- **Session expires between query and revoke**: the row's `status` is `expired` at UPDATE time, so the WHERE clause matches no rows → 404.

---

## 3. Operator attribution change (existing routes)

For every WRITE route on `session-manager` (the existing API-key / credential / session-management routes):

- The handler reads `X-Agentkeeper-Operator-Name` and `X-Agentkeeper-Operator-Email` from the inbound request and stashes them in `context.Context` via the new `OperatorAttribution` middleware.
- The existing `internal/session/service/audit_emitter.go` consumes the context value when building events. If absent, the existing actor shape is preserved.

The middleware is shared logic; the implementation is identical to `client-admin`'s (a small `pkg/transport/operatorattribution/` candidate could absorb both, but for v1 we duplicate the few lines per service to keep change scope tight — Constitution II "Simple Design", lift-on-second-use principle applies if a third use surfaces).

---

## 4. Correlation-ID propagation (FR-101)

Identical mechanism to `client-admin`:

- WRITE handlers read `X-Agentkeeper-Correlation-Id`. If non-empty, used as `evt.CorrelationID` on the audit event. If absent, fall back to chi `RequestID`.

---

## 5. Tests

| Test | What it catches |
|------|-----------------|
| `internal/session/postgres/session_repo_list_test.go` | Cursor pagination correctness for both `order_by` modes; 7-day cap; status multi-filter |
| `internal/session/transport/http/sessions_list_handler_test.go` | 200 envelope; 400 cap-overrun; 400 invalid order_by |
| `internal/session/transport/http/sessions_revoke_handler_test.go` | 204 on success; 404 on already-revoked; concurrent-revoke smoke (sql-mock) |
| `internal/session/service/audit_emitter_test.go` | Operator attribution; correlation-id reuse |
| `tests/system/operator_dashboard/us2_session_revoke_test.go` | End-to-end revoke + revoke-all-for-client + paired audit (covers FR-122, FR-054, FR-055) |

---

## 6. Migration / deploy

- **DB migration**: add `idx_sessions_client_created_id` and `idx_sessions_created_id` composites if not already present.
- **Backwards compat**: existing routes unchanged.
- **Config impact**: none.
- **Image rebuild**: required.
