# Contract: dashboard-api BFF — Grouped Sessions (`latestRotationAt` re-sourced)

**Service**: dashboard-api (BFF) | **Base path**: `/api` (`:8084`) | **Feature**:
`032-session-rotated-at`

This contract records the **only** change to the BFF grouped-sessions read: the
**source** of `latestRotationAt` switches from the `max(lastActivityAt)` proxy to
the real `max(rotatedAt)`. **The request surface, the response shape, and the
`no-audit-on-read` guarantee are all unchanged** from
[`024-bff-sessions`](../../024-bff-sessions/contracts/bff-sessions-api.md)
(FR-008, SC-003). This closes `024` Assumption A1 / SC-001 (FR-013, SC-004).

---

## GET /api/sessions — Active sessions grouped by client (source of `latestRotationAt` only)

Query parameters (`start`, `end`, `status`, `client_id`, `limit`, `cursor`),
defaulting (trailing 7-day window, `status=active`), group cursor semantics, and
error responses are **unchanged** (see the `024` contract). Read-only; **emits no
audit event** (FR-008).

### Response — 200 OK (shape identical to `024`)

```json
{
  "groups": [
    {
      "clientId": "550e8400-e29b-41d4-a716-446655440000",
      "clientName": "billing-service",
      "sessionCount": 3,
      "earliestCreatedAt": "2026-07-02T09:00:00Z",
      "latestExpiresAt":   "2026-07-02T13:30:00Z",
      "latestActivityAt":  "2026-07-02T12:45:00Z",
      "latestRotationAt":  "2026-07-02T12:40:00Z"
    }
  ],
  "nextCursor": ""
}
```

| Field | Type | Change | Derivation |
|---|---|---|---|
| `clientId`, `clientName`, `sessionCount`, `earliestCreatedAt`, `latestExpiresAt`, `latestActivityAt` | (as `024`) | **unchanged** | as `024` |
| **`latestRotationAt`** | RFC 3339 string | **source changed** (shape unchanged) | `max(rotatedAt)` over the group's sessions **that have one**; sessions with no `rotatedAt` are ignored (FR-007, FR-010). |

### Rotation-source rules

- **`latestRotationAt = max(rotatedAt)`** across the client's sessions in the
  resolved window/filters, ignoring sessions with no `rotatedAt` (FR-007, FR-010).
- **Empty group** (no session has a `rotatedAt`): `latestRotationAt` is the empty
  string `""` — **present but empty**, and **never** back-filled with
  `max(lastActivityAt)` (FR-009, US3-AS1, US3-AS3).
- **Independent of activity**: `latestRotationAt` may differ from the (still
  reported) `latestActivityAt`; they are computed from different fields (FR-007,
  US2-AS2, edge "Rotation time vs last-activity time differ").
- **No shape change**: the field keeps its name, type (string), and position; the
  only observable difference is a truthful value (FR-008, SC-003, US2-AS3).

### Acceptance mapping

| Guarantee | Requirement | Scenario |
|---|---|---|
| `latestRotationAt = max(rotatedAt)` per client | FR-007, FR-011 | US2-AS1 |
| Reflects real rotation, not the activity proxy | FR-007, FR-013 | US2-AS2 |
| Response shape identical to pre-feature | FR-008, SC-003 | US2-AS3 |
| Never-rotated group → empty, no proxy fallback | FR-009 | US3-AS1, US3-AS3 |
| Mixed group → max over populated only | FR-010 | US3-AS2 |
| `024` A1 proxy caveat no longer applies | FR-013, SC-004 | — |

---

## Downstream dependency

The BFF reads `rotatedAt` from session-manager
[`GET /v1/sessions`](./session-manager-sessions-api.md). Deploy ordering:
session-manager (a) ships before the BFF switch (b) (plan §Assumptions A2). A BFF
pointed at an older session-manager decodes `rotatedAt` as `nil` for every
session and reports empty `latestRotationAt` for all groups (safe; self-heals once
(a) is present).
