# HTTP API Contract: Session Manager

**Version**: 1.0
**Base Path**: `/v1`
**Default Port**: `:8082` (avoids conflict with client-auditor on `:8080` and client-admin on `:8081`)
**Authentication**: Deferred to service mesh, consistent with client-admin (spec assumptions)

## Endpoints

### POST /v1/sessions — Create a Session (US-1, FR-001, FR-014)

Authenticates a client using credentials and issues an opaque session token.
The token is returned exactly once and is never retrievable again.

**Request**:
```json
{
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "secret": "client-provided-secret-value"
}
```

**Response 201 Created**:
```json
{
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "token": "a3f8c2e1d4b5...64-hex-chars",
  "expiresAt": "2026-04-14T11:00:00Z",
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
}
```

**Response 401 Unauthorized** (invalid credentials):
```json
{
  "error": "unauthorized",
  "message": "Invalid credentials"
}
```

**Response 422 Unprocessable Entity** (client suspended or deleted):
```json
{
  "error": "client_not_active",
  "message": "Client is not active"
}
```

**Response 400 Bad Request** (validation failure):
```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "clientId", "message": "must be a valid UUID" }
  ]
}
```

**Audit events emitted**:
- Success: `session.create` with target type `session`
- Failure (bad credentials): `session.create-denied` with result `denied`
- Failure (client not active): `session.create-denied` with result `denied`

---

### POST /v1/sessions/validate — Validate a Session Token (US-2, FR-002)

The hot-path endpoint consumed by the secret-broker. Returns the canonical client
identity, roles, session status, and remaining TTL. Does not require the session ID —
only the bearer token.

**Request**:
```json
{
  "token": "a3f8c2e1d4b5...64-hex-chars"
}
```

**Response 200 OK** (valid session):
```json
{
  "valid": true,
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "roles": ["reader", "writer"],
  "status": "active",
  "expiresAt": "2026-04-14T11:00:00Z",
  "remainingTTLSeconds": 1847
}
```

**Response 200 OK** (expired session):
```json
{
  "valid": false,
  "reason": "session expired"
}
```

**Response 200 OK** (revoked session):
```json
{
  "valid": false,
  "reason": "session revoked"
}
```

**Response 200 OK** (unknown token):
```json
{
  "valid": false,
  "reason": "session not found"
}
```

Validation decisions always return 200. The `valid` field is the decision. This
design mirrors the authorization endpoint in client-admin — infrastructure errors
(5xx) are never confused with validation outcomes.

**Audit events emitted** (configurable, FR-010):
- Denied validations always audited: `session.validate-denied`
- Successful validations audited only when configured (`audit.log_successful_validations: true`)

---

### POST /v1/sessions/{sessionId}/refresh — Refresh a Session (US-3, FR-003)

Extends an active session's expiry by the configured TTL.

**Response 200 OK**:
```json
{
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "expiresAt": "2026-04-14T12:00:00Z",
  "status": "active"
}
```

**Response 410 Gone** (session expired or revoked):
```json
{
  "error": "session_gone",
  "message": "Session is expired or revoked and cannot be refreshed"
}
```

**Response 404 Not Found**:
```json
{
  "error": "not_found",
  "message": "Session not found"
}
```

**Audit events emitted**:
- Success: `session.refresh`

---

### DELETE /v1/sessions/by-client/{clientId} — Revoke All Sessions for a Client (US-4, FR-004)

Revokes all active sessions for the specified client. This is the operator
revocation endpoint and the cross-service integration point for client deletion
(FR-013).

**Response 200 OK**:
```json
{
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "revokedCount": 3
}
```

**Response 200 OK** (no active sessions):
```json
{
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "revokedCount": 0
}
```

**Audit events emitted**:
- One `session.revoke` event per revoked session

---

### GET /v1/sessions — List Sessions (014, FR-121)

Filterable, cursor-paginated session list for operator dashboards. Read-only;
returns session metadata in default client-grouped order (`client_id ASC`,
`created_at DESC`, `id ASC` tiebreak).

**Query parameters**:

| Param       | Required | Description                                                                 |
|-------------|----------|-----------------------------------------------------------------------------|
| `start`     | yes      | RFC 3339 lower bound on `created_at` (inclusive)                            |
| `end`       | yes      | RFC 3339 upper bound on `created_at` (inclusive); window must be ≤ 7 days   |
| `client_id` | no       | UUID; restrict to a single client                                           |
| `status`    | no       | Repeatable; one of `active`, `expired`, `revoked` (matches ANY supplied)    |
| `limit`     | no       | Page size 1–200; default 50                                                 |
| `cursor`    | no       | Opaque next-page token from a previous response                             |

**Response 200 OK**:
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
  "nextCursor": "eyJjIjoiNTUw..."
}
```

When no further pages exist, `nextCursor` is an empty string. When no sessions
match the filters, `sessions` is an empty array and `nextCursor` is `""` (200 OK).

**Response 400 Bad Request** (validation failure — missing range, window > 7 days,
invalid `client_id`, unknown `status`, malformed `cursor`):
```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "start", "message": "start is required" }
  ]
}
```

> Full contract (error matrix, cursor encoding, ordering guarantees):
> `specs/014-sessions-list-endpoint/contracts/session-list-api.md`.

---

### GET /v1/sessions/{sessionId} — Get Session Status (US-6, FR-007)

Diagnostic endpoint for operators. Returns session metadata.

**Response 200 OK** (active session):
```json
{
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "status": "active",
  "createdAt": "2026-04-14T10:00:00Z",
  "expiresAt": "2026-04-14T11:00:00Z",
  "lastActivityAt": "2026-04-14T10:30:00Z",
  "revokedAt": null
}
```

**Response 200 OK** (revoked session):
```json
{
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "status": "revoked",
  "createdAt": "2026-04-14T10:00:00Z",
  "expiresAt": "2026-04-14T11:00:00Z",
  "lastActivityAt": "2026-04-14T10:15:00Z",
  "revokedAt": "2026-04-14T10:20:00Z"
}
```

**Response 404 Not Found**:
```json
{
  "error": "not_found",
  "message": "Session not found"
}
```

---

### DELETE /v1/sessions/{sessionId} — Revoke a Single Session

Revokes exactly one session by `{sessionId}`. Idempotent on repeat; sibling
sessions of the same client are unaffected. Optional `X-Operator-Identity`
header attributes the audit actor (defaults to system when absent).

Full request/response contract, error codes, and audit semantics:
[`specs/015-session-revoke-endpoint/contracts/http-api.md`](../../015-session-revoke-endpoint/contracts/http-api.md).

**Response 200 OK** (freshly revoked or already revoked):
```json
{
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "status": "revoked"
}
```

**Response 400 Bad Request** (malformed `{sessionId}`):
```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "sessionId", "message": "must be a valid UUID" }
  ]
}
```

**Response 404 Not Found** (unknown session):
```json
{
  "error": "not_found",
  "message": "Resource not found"
}
```

**Audit events emitted**:
- One `session.revoke` event per successful revoke (fresh or idempotent); none for 400/404

---

### POST /v1/credentials — Provision a Client Credential (Admin, FR-014)

Creates a shared-secret credential for a client. Returns the plaintext secret
exactly once. The session-manager stores only the bcrypt hash.

**Request**:
```json
{
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "createdBy": "operator-001"
}
```

**Response 201 Created**:
```json
{
  "credentialId": "c1d2e3f4-a5b6-7890-dcba-fedcba098765",
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "secret": "generated-plaintext-secret-returned-once",
  "createdAt": "2026-04-14T09:00:00Z"
}
```

**Response 400 Bad Request** (validation failure):
```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "clientId", "message": "must be a valid UUID" }
  ]
}
```

---

### GET /healthz — Health Check (FR-019)

Reports database connectivity and optional cache connectivity.

**Response 200 OK** (healthy):
```json
{
  "status": "healthy",
  "database": "connected",
  "cache": "enabled"
}
```

**Response 200 OK** (healthy, cache disabled):
```json
{
  "status": "healthy",
  "database": "connected",
  "cache": "disabled"
}
```

**Response 503 Service Unavailable** (database unreachable):
```json
{
  "status": "unhealthy",
  "database": "unreachable"
}
```

## Common Headers

| Header        | Value              | Notes                                 |
|---------------|--------------------|---------------------------------------|
| Content-Type  | `application/json` | All requests and responses            |
| X-Request-Id  | UUID               | Optional; propagated in audit events  |

## Error Response Format

All error responses follow a consistent structure matching client-admin:

```json
{
  "error": "error_code",
  "message": "Human-readable description",
  "details": []
}
```

| Error Code            | HTTP Status | Description                             |
|-----------------------|-------------|-----------------------------------------|
| `validation_failed`   | 400         | Request validation failure              |
| `unauthorized`        | 401         | Invalid credentials                     |
| `not_found`           | 404         | Resource does not exist                 |
| `session_gone`        | 410         | Session expired or revoked              |
| `client_not_active`   | 422         | Client not active in client registry    |
| `service_unavailable` | 503         | Database or client registry unreachable |
| `internal_error`      | 500         | Unexpected server error                 |
