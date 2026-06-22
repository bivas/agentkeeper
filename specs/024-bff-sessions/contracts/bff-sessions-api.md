# Contract: Operator Dashboard BFF — Sessions API

**Service**: dashboard-api (BFF) | **Base path**: `/api` (served on `:8084`,
proxied same-origin as `/api/*` by the dashboard frontend) | **Feature**:
`024-bff-sessions`

Both routes are served under the BFF foundation (`#30`) middleware stack
(request id, operator-identity extraction, structured request logging, panic
recovery, OpenTelemetry HTTP instrumentation). Error bodies use the platform
error envelope: `{ "error": "<code>", "message": "<human message>", "details": [ … ] }`.

---

## GET /api/sessions — Active sessions grouped by client (US1 / FR-001…FR-003, FR-008)

Returns one summary row **per client**, aggregated by the BFF from the
session-manager flat session list, with cursor paging over groups. **Read-only;
emits no audit event** (FR-008).

### Query parameters

| Param | Type | Required | Default | Description |
|---|---|---|---|---|
| `start` | string (RFC 3339) | no | `now − 7d` | Inclusive lower bound, passed through to downstream `start` |
| `end` | string (RFC 3339) | no | `now` | Inclusive upper bound; `end − start` must be ≤ 7 days |
| `status` | string (repeatable) | no | `active` | `active` / `expired` / `revoked`; passed through; default `active` (US1) |
| `client_id` | string (UUID) | no | — | Restrict to one client |
| `limit` | integer | no | `50` | **Group** page size, `1`–`200` |
| `cursor` | string | no | — | Opaque group cursor from a previous response |

> Window/status defaulting is performed by the BFF so the mandatory downstream
> window contract is always satisfied (research R2). When supplied explicitly,
> `start`/`end`/`status`/`client_id` are validated and passed through; the same
> downstream validation rules (window ≤ 7 days, valid UUID, known status) apply
> and surface as `400 validation_failed`.

### Response — 200 OK

```json
{
  "groups": [
    {
      "clientId": "550e8400-e29b-41d4-a716-446655440000",
      "clientName": "billing-service",
      "sessionCount": 3,
      "earliestCreatedAt": "2026-06-20T09:00:00Z",
      "latestExpiresAt":   "2026-06-20T13:30:00Z",
      "latestActivityAt":  "2026-06-20T12:45:00Z",
      "latestRotationAt":  "2026-06-20T12:45:00Z"
    }
  ],
  "nextCursor": "eyJkb3duc3RyZWFtQ3Vyc29yIjoi…"
}
```

| Field | Type | Description |
|---|---|---|
| `groups` | array | Up to `limit` **complete** client groups; `[]` when nothing matches (edge case: empty result is **not** an error). |
| `nextCursor` | string | Opaque token for the next page; **empty `""`** on the last page. |

Group row fields are defined in [`../data-model.md`](../data-model.md)
(`ClientSessionGroup`). `clientName` falls back to `clientId` when the name
cannot be resolved from client-admin (R5).

### Error responses

| Status | `error` | Condition |
|---|---|---|
| 400 | `validation_failed` | `end` before `start`; window > 7 days; invalid `client_id`; unknown `status`; `limit` out of `1`–`200`; malformed `cursor` |
| 502 | `upstream_error` | Downstream session-manager unavailable / `5xx` |
| 504 | `gateway_timeout` | Downstream call exceeded the deadline |

`clientName` resolution failures do **not** produce an error — they degrade to
the id fallback (R5).

### Acceptance mapping

| Guarantee | Requirement | Scenario |
|---|---|---|
| One summary row per client with the 6 aggregate fields | FR-001, FR-002 | US1-AS1 |
| Cursor/continuation for more groups | FR-003 | US1-AS2 |
| No audit event on the read | FR-008 | US1-AS3 / SC-005 |
| Single-session client → consistent one-session group | (edge case) | — |
| Empty result returns `[]`, not an error | (edge case) | — |

---

## DELETE /api/sessions/{sessionId} — Revoke a single session (US2 / FR-004…FR-007)

Fans out to session-manager `DELETE /v1/sessions/{sessionId}`, conveys the acting
operator's identity downstream, and records a BFF **operator-intent** audit event
paired by correlation to the underlying service event. See
[`operator-intent-audit.md`](./operator-intent-audit.md) and
[`downstream-fanout.md`](./downstream-fanout.md).

### Path parameters

| Name | Type | Description |
|---|---|---|
| `sessionId` | UUID | Session to revoke |

### Request

No body. Operator identity is taken from the request context (extracted by the
foundation from `X-Forwarded-*`); `X-Request-Id` is honoured/minted and used as
the shared correlation id.

### Response 200 OK — revoked (fresh or idempotent already-revoked)

```json
{ "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321", "status": "revoked" }
```

### Response 400 — malformed session id (no downstream call, no audit event)

```json
{ "error": "validation_failed", "message": "Request validation failed",
  "details": [ { "field": "sessionId", "message": "must be a valid UUID" } ] }
```

### Response 404 — unknown session (no audit event)

```json
{ "error": "not_found", "message": "Resource not found" }
```

### Response 502 / 504 — downstream failure (operator-intent event emitted with `error` result)

```json
{ "error": "upstream_error", "message": "Downstream revoke failed" }
```

### Outcome → status → audit matrix (R7/R8)

| Downstream result | BFF status | Operator-intent event |
|---|---|---|
| `200` revoked (fresh) | `200` | `session.revoke`, `result=success`, target=session, correlation shared |
| `200` already-revoked (idempotent) | `200` | as above, `metadata.idempotent="true"` |
| `404` unknown id | `404` | **none** (no real target — mirrors `015`) |
| BFF `400` malformed id | `400` | **none** (no downstream call) |
| `503` / timeout / transport | `502` / `504` | `session.revoke`, `result=error`, `metadata.downstream_status` |

### Acceptance mapping

| Guarantee | Requirement | Scenario |
|---|---|---|
| Revoked downstream + paired audit trail with session target & shared correlation | FR-004, FR-005 | US2-AS1 / SC-002 |
| Operator-intent event recorded even on downstream failure, truthful result | FR-006 | US2-AS2 / SC-003 |
| Operator identity conveyed downstream + operator-attributed | FR-007 | US2-AS3 / SC-004 |
