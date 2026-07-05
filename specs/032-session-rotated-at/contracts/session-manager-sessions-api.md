# Contract: session-manager — Sessions API (`rotatedAt` additive change)

**Service**: session-manager | **Base path**: `/v1` | **Feature**:
`032-session-rotated-at`

This contract records the **additive** changes to session-manager's existing
Sessions API. Everything not shown here is **unchanged** (FR-006). No API version
bump — additive within `/v1` (research [R3](../research.md)). Timestamps are
RFC 3339 UTC. Nullable timestamps follow the existing `revokedAt` pattern
(`null`/omitted when unset).

---

## POST /v1/sessions — Create a session (ADD optional `rotatesFromSessionId`)

Authenticates the client and issues a new session (unchanged). **New**: an
optional `rotatesFromSessionId` marks this create as an **ephemeral rotation
successor** (the atomic swap of an old session for a new one). When present, the
new session's `rotatedAt` is stamped equal to its creation time; when absent, the
new session is an initial create and its `rotatedAt` is `null`
(research [R1](../research.md)).

### Request body

```json
{
  "clientId": "550e8400-e29b-41d4-a716-446655440000",
  "secret": "…",
  "ttlSeconds": 300,
  "rotatesFromSessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321"
}
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `clientId` | string (UUID) | yes | unchanged |
| `secret` | string | yes | unchanged |
| `ttlSeconds` | integer | no | unchanged |
| **`rotatesFromSessionId`** *(NEW)* | string (UUID) | no | Outgoing session being swapped away. **Presence = rotation** (stamp `rotatedAt`). Absence = initial create (`rotatedAt` null). Must be a valid UUID and, when resolvable, belong to the **same authenticated client** (research [R5](../research.md)). |

### Response — 201 Created (unchanged shape)

```json
{
  "sessionId": "…", "token": "…", "expiresAt": "2026-07-02T12:05:00Z",
  "clientId": "550e8400-e29b-41d4-a716-446655440000"
}
```

The create response is **unchanged** (it already does not echo `lastActivityAt`
or `revokedAt`; it likewise does not echo `rotatedAt`). Read the new field via the
list/get reads below.

### Errors (additive)

| Status | `error` | Condition |
|---|---|---|
| 400 | `validation_failed` | `rotatesFromSessionId` present but not a valid UUID (joins existing field validation) |

- A `rotatesFromSessionId` that is well-formed but references an unknown session,
  or a session **not owned by the authenticated client**, MUST NOT stamp a
  cross-client rotation. (Behavior: the create still succeeds for the client's own
  new session; the rotation reference is not honored for stamping when it fails
  the same-client check — never used to mutate another client's row. R5.)

---

## GET /v1/sessions — List sessions (ADD `rotatedAt` to each item)

All query parameters, ordering, cursor paging, and every existing item field are
**unchanged** (FR-006). Each item gains a nullable `rotatedAt`.

### Response — 200 OK

```json
{
  "sessions": [
    {
      "sessionId": "…",
      "clientId": "…",
      "status": "active",
      "createdAt": "2026-07-02T12:00:00Z",
      "expiresAt": "2026-07-02T12:05:00Z",
      "lastActivityAt": "2026-07-02T12:03:30Z",
      "revokedAt": null,
      "rotatedAt": "2026-07-02T12:00:00Z"
    },
    {
      "sessionId": "…(initial, never rotated)…",
      "clientId": "…",
      "status": "active",
      "createdAt": "2026-07-02T11:55:00Z",
      "expiresAt": "2026-07-02T12:00:00Z",
      "lastActivityAt": "2026-07-02T11:59:00Z",
      "revokedAt": null,
      "rotatedAt": null
    }
  ],
  "nextCursor": ""
}
```

| Field | Type | Notes |
|---|---|---|
| **`rotatedAt`** *(NEW)* | RFC 3339 string \| `null` | The session's rotation time (= its creation time when it was created as a rotation successor); `null` when the session was never rotated (FR-003, FR-005). Distinct from `lastActivityAt`. |

---

## GET /v1/sessions/{sessionId} — Get one session (ADD `rotatedAt`)

Adds the same nullable `rotatedAt` to the single-session response, **consistent
with the list read** (FR-004).

### Response — 200 OK

```json
{
  "sessionId": "…",
  "clientId": "…",
  "status": "active",
  "createdAt": "2026-07-02T12:00:00Z",
  "expiresAt": "2026-07-02T12:05:00Z",
  "lastActivityAt": "2026-07-02T12:03:30Z",
  "revokedAt": null,
  "rotatedAt": "2026-07-02T12:00:00Z"
}
```

| Field | Type | Notes |
|---|---|---|
| **`rotatedAt`** *(NEW)* | RFC 3339 string \| `null` | Same value the list read returns for this session (FR-004). |

---

## Acceptance mapping

| Guarantee | Requirement | Scenario |
|---|---|---|
| Rotation successor carries a real `rotatedAt` on the list read | FR-001, FR-002, FR-003 | US1-AS1 |
| Never-rotated session → `rotatedAt` empty (not activity) | FR-005 | US1-AS2 |
| Single-session read returns the same `rotatedAt` | FR-004 | US1-AS3 |
| Purely additive; all prior fields/shape unchanged | FR-006 | US1-AS4 |
| No cross-client rotation stamping | (security, R5) | — |
