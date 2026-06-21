# Contract: Session List Endpoint

**Service**: session-manager | **Base URL (example)**: `http://localhost:8081`

## GET /v1/sessions

Return a filterable, cursor-paginated list of sessions in the default
client-grouped order. Read-only; mutates no session state.

Served under the standard session-manager middleware stack (request ID,
structured request logging, panic recovery, OpenTelemetry HTTP instrumentation)
— FR-010.

### Query Parameters

| Param       | Type    | Required | Description                                                                                   |
|-------------|---------|----------|-----------------------------------------------------------------------------------------------|
| `start`     | string  | **yes**  | RFC 3339 timestamp; inclusive lower bound on `created_at` (FR-002)                             |
| `end`       | string  | **yes**  | RFC 3339 timestamp; inclusive upper bound on `created_at`; must be `>= start`; window ≤ 7 days (FR-002/FR-003) |
| `client_id` | string  | no       | UUID; restrict to a single client (FR-004)                                                    |
| `status`    | string  | no       | Repeatable; one of `active`, `expired`, `revoked`; matches ANY of the supplied values (FR-005)|
| `limit`     | integer | no       | Page size; `1`–`200`; default `50` (R7)                                                       |
| `cursor`    | string  | no       | Opaque next-page token returned by a previous response (FR-006)                               |

> **`time_range` realization**: The spec's required time-range filter (FR-002)
> is realized by the `start` and `end` parameters **together** — there is no
> separate `time_range` parameter on the wire. The 7-day maximum window (FR-003)
> is enforced on the `end - start` span, not on either bound individually.

**Example**:

```
GET /v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z
    &client_id=550e8400-e29b-41d4-a716-446655440000
    &status=active&status=revoked&limit=50&cursor=eyJjIjoiNTUw...
```

### Response — 200 OK

```json
{
  "sessions": [
    {
      "sessionId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "clientId": "550e8400-e29b-41d4-a716-446655440000",
      "status": "active",
      "createdAt": "2026-06-20T12:00:00Z",
      "expiresAt": "2026-06-20T13:00:00Z",
      "lastActivityAt": "2026-06-20T12:30:00Z",
      "revokedAt": null
    }
  ],
  "nextCursor": "eyJjIjoiNTUwZTg0MDAtZTI5Yi00MWQ0LWE3MTYtNDQ2NjU1NDQwMDAwIiwidCI6IjIwMjYtMDYtMjBUMTI6MDA6MDBaIiwiaSI6ImExYjJjM2Q0LWU1ZjYtNzg5MC1hYmNkLWVmMTIzNDU2Nzg5MCJ9"
}
```

| Field        | Type            | Description                                                          |
|--------------|-----------------|----------------------------------------------------------------------|
| `sessions`   | array           | Up to `limit` sessions, ordered `client_id ASC, created_at DESC, id ASC` (FR-007). Empty `[]` when nothing matches (FR-009). |
| `nextCursor` | string          | Opaque token to fetch the next page. **Empty string `""`** when this is the last page (FR-006). |

#### Session item fields

| Field            | Type            | Description                                            |
|------------------|-----------------|--------------------------------------------------------|
| `sessionId`      | string (UUID)   | Session identifier                                     |
| `clientId`       | string (UUID)   | Owning client                                          |
| `status`         | string          | Stored status: `active` / `expired` / `revoked` (R10)  |
| `createdAt`      | string (RFC3339)| Creation time                                          |
| `expiresAt`      | string (RFC3339)| Expiry time                                            |
| `lastActivityAt` | string (RFC3339)| Last activity time                                     |
| `revokedAt`      | string\|null    | Revocation time, or `null` if not revoked              |

The token hash is never returned.

### Pagination semantics

- The client requests the first page **without** `cursor`.
- If `nextCursor` is non-empty, the client requests the next page by sending it
  back verbatim as `cursor` (all other filters must remain unchanged).
- Iteration ends when `nextCursor` is `""`.
- Ordering is stable across pages: every matching session appears **exactly
  once**, with no gaps or duplicates (FR-008, SC-001), even under concurrent
  session creation/expiry/revocation.

### Error Responses

All errors use the service's standard error envelope:

```json
{ "error": "<code>", "message": "<human message>", "details": [ { "field": "...", "message": "..." } ] }
```

| Status | `error` code        | Condition                                                                                  |
|--------|---------------------|--------------------------------------------------------------------------------------------|
| 400    | `validation_failed` | Missing `start` or `end` (FR-002); `end` before `start`; window > 7 days (FR-003); invalid `client_id` UUID; unknown `status` value; `limit` out of `1`–`200`; **malformed/undecodable `cursor`** (FR-011) |
| 503    | `service_unavailable` | Underlying datastore failure (`domain.ErrInfrastructure`)                                |
| 504    | `gateway_timeout`   | Request context deadline exceeded                                                          |
| 500    | `internal_error`    | Unhandled error                                                                            |

Validation errors aggregate every detected problem in `details` (one entry per
offending field), matching the service's `writeServiceError` behavior. A
well-formed cursor that points past the end of the data is **not** an error — it
yields an empty `sessions` array with `nextCursor = ""`.

### Examples

**Missing time range → 400**

```
GET /v1/sessions
```

```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "start", "message": "is required" },
    { "field": "end", "message": "is required" }
  ]
}
```

**Window exceeds 7 days → 400**

```
GET /v1/sessions?start=2026-06-01T00:00:00Z&end=2026-06-21T00:00:00Z
```

```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [ { "field": "end", "message": "time range must not exceed 7 days" } ]
}
```

**Malformed cursor → 400**

```
GET /v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&cursor=not-a-valid-cursor
```

```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [ { "field": "cursor", "message": "is malformed" } ]
}
```

**No matches → 200 empty**

```json
{ "sessions": [], "nextCursor": "" }
```
