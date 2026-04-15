# HTTP API Contract: Secret Broker

**Version**: 1.0
**Base Path**: `/v1`
**Default Port**: `:8082` (per approved port scheme FR-018)
**Authentication**: Deferred to service mesh, consistent with all Agentkeeper services

## Endpoints

### POST /v1/secrets/access — Retrieve a Secret (US-1, FR-001, FR-002, FR-003, FR-005)

The primary secret access endpoint. Validates the session, checks authorization,
retrieves the secret from the configured provider, and emits audit events.

**Request**:
```json
{
  "path": "payments/db-password"
}
```

**Headers**:
| Header | Required | Description |
|--------|----------|-------------|
| `Authorization` | Yes | `Bearer <session-token>` |
| `Content-Type` | Yes | `application/json` |
| `X-Request-Id` | No | Client-provided correlation ID (UUID). If absent, one is generated. |

**Response 200 OK** (successful retrieval):
```json
{
  "value": "base64-encoded-secret-value",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234",
  "accessedAt": "2026-04-14T12:00:00Z"
}
```

The `value` field is base64-encoded to safely transport arbitrary binary data
over JSON. Clients must base64-decode to obtain the raw secret bytes.

**Response 401 Unauthorized** (session validation failure — US-2):
```json
{
  "error": "authentication_failed",
  "message": "Authentication failed",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234"
}
```

Returned when: session token is missing, invalid, expired, or revoked.
If the session-manager is unreachable, a 503 `dependency_unavailable` is returned
instead (fail-closed per FR-004).

**Response 403 Forbidden** (authorization denied — US-3):
```json
{
  "error": "authorization_denied",
  "message": "Access denied",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234"
}
```

Returned when: the client is not authorized for the requested path.
If client-admin is unreachable, a 503 `dependency_unavailable` is returned
instead (fail-closed per FR-004).

**Response 404 Not Found** (secret does not exist):
```json
{
  "error": "secret_not_found",
  "message": "Secret not found",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234"
}
```

**Response 413 Payload Too Large** (secret exceeds 1 MiB — FR-010):
```json
{
  "error": "size_exceeded",
  "message": "Secret exceeds maximum allowed size",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234"
}
```

**Response 400 Bad Request** (validation failure):
```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234",
  "details": [
    { "field": "path", "message": "must not be empty" }
  ]
}
```

**Response 500 Internal Server Error** (provider failure):
```json
{
  "error": "internal_error",
  "message": "Internal server error",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234"
}
```

Returned when: the provider encounters a decryption error, format error, or
I/O error. No backend details are exposed (FR-006).

**Response 503 Service Unavailable** (dependency unreachable):
```json
{
  "error": "dependency_unavailable",
  "message": "Service dependency unavailable",
  "correlationId": "c3d4e5f6-a7b8-9012-cdef-345678901234"
}
```

**Audit events emitted** (FR-007):
- Success: `secret.access` with client ID, path, provider type, correlation ID
- Auth failure: `secret.access.unauthenticated` with correlation ID
- Authz denial: `secret.access.denied` with client ID, path, denial reason
- Provider error: `secret.access.error` with correlation ID (no secret value or backend details)

---

### GET /healthz — Health Check (US-7, FR-011)

Reports the health of all critical dependencies.

**Response 200 OK** (all healthy):
```json
{
  "healthy": true,
  "sessionManager": { "healthy": true },
  "clientAdmin": { "healthy": true },
  "provider": { "healthy": true },
  "audit": { "healthy": true }
}
```

**Response 503 Service Unavailable** (one or more dependencies unhealthy):
```json
{
  "healthy": false,
  "sessionManager": { "healthy": false, "reason": "connection refused" },
  "clientAdmin": { "healthy": true },
  "provider": { "healthy": true },
  "audit": { "healthy": true }
}
```

Each dependency field is an object with `healthy` (boolean) and an optional
`reason` (string, present only when unhealthy). The top-level `healthy` is
`false` if any dependency is unhealthy.

---

### GET /readyz — Readiness Check

Alias for `/healthz`. Kubernetes readiness probes use this endpoint.

---

## Common Headers

| Header | Value | Notes |
|--------|-------|-------|
| `Content-Type` | `application/json` | All responses |
| `X-Correlation-Id` | UUID | Echoed in all responses |

## Error Response Format

All error responses follow a consistent structure:

```json
{
  "error": "error_code",
  "message": "Fixed human-readable description",
  "correlationId": "uuid",
  "details": []
}
```

| Error Code | HTTP Status | Fixed Message |
|------------|-------------|---------------|
| `authentication_failed` | 401 | "Authentication failed" |
| `authorization_denied` | 403 | "Access denied" |
| `secret_not_found` | 404 | "Secret not found" |
| `validation_failed` | 400 | "Request validation failed" |
| `size_exceeded` | 413 | "Secret exceeds maximum allowed size" |
| `internal_error` | 500 | "Internal server error" |
| `dependency_unavailable` | 503 | "Service dependency unavailable" |

Messages are fixed and never contain backend details (FR-006, FR-012).

## Request Flow Ordering (FR-001)

Every request follows this strict ordering:

1. **Parse & validate** — extract token from `Authorization` header, parse body
2. **Session validate** — `POST session-manager/v1/sessions/validate`
3. **Authorize** — `POST client-admin/v1/authorize`
4. **Provider retrieve** — `SecretProvider.Get()`
5. **Size check** — reject if `len(value.Data) > 1 MiB`
6. **Audit emit** — best-effort, never blocks response
7. **Return response**

Any failure at steps 2–5 short-circuits the pipeline and emits the appropriate
audit event before returning the error response.
