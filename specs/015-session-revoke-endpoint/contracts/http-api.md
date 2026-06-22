# HTTP API Contract: Per-Session Revocation

**Feature**: `015-session-revoke-endpoint` | **Service**: `session-manager`

This contract adds a single route to the existing session-manager HTTP API
(`specs/003-session-manager/contracts/http-api.md`). All common headers, the error
response envelope, and the error-code → HTTP-status table from that base contract apply
unchanged and are referenced (not duplicated) here.

---

## DELETE /v1/sessions/{sessionId} — Revoke a Single Session (US1, US2 / FR-001, FR-004, FR-005)

Revokes exactly one session identified by `{sessionId}`. Idempotent: revoking an
already-revoked session succeeds. Only the named session is affected; sibling sessions of
the same client are untouched (FR-002). Emits exactly one `session.revoke` audit event
targeting the session (FR-004) attributed to the acting operator when operator-identity
request context is present, otherwise to the system (FR-005).

### Path parameters

| Name | Type | Description |
|------|------|-------------|
| `sessionId` | UUID | Identifier of the session to revoke. |

### Request

No body. Standard headers apply (`Content-Type` not required for an empty body).

| Header | Required | Notes |
|--------|----------|-------|
| `X-Request-Id` | optional | Propagated to logs/audit; generated if absent. |
| `X-Operator-Identity` *(provisional)* | optional | Operator attribution context. **The header name is provisional** and will align with feature #32 (`019-operator-identity`), which owns the authenticated operator-identity mechanism. When present, the audit actor is the operator; when absent, the actor is `system`. |

### Response 200 OK — revoked (freshly revoked or already revoked / idempotent)

```json
{
  "sessionId": "f1e2d3c4-b5a6-7890-fedc-ba0987654321",
  "status": "revoked"
}
```

- Returned for both the first revocation and any subsequent repeat of the same session (FR-007). The body is identical in both cases.

### Response 400 Bad Request — malformed session identifier (FR-008)

```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "sessionId", "message": "must be a valid UUID" }
  ]
}
```

### Response 404 Not Found — unknown session identifier (FR-006)

```json
{
  "error": "not_found",
  "message": "Resource not found"
}
```

- No session state is changed and **no audit event is emitted** for an unknown target.

### Response 503 Service Unavailable — storage failure (FR-009)

```json
{
  "error": "service_unavailable",
  "message": "Service temporarily unavailable"
}
```

- Returned when revocation cannot be completed due to an infrastructure error. The
  operation never returns success on failure (no silent success).

### Audit events emitted

| Condition | Event | Actor | Target |
|-----------|-------|-------|--------|
| Revoked (fresh or idempotent), operator context present | `session.revoke` (`result=success`) | `type=operator`, `id=<operator>` | `type=session`, `id=<sessionId>` |
| Revoked (fresh or idempotent), no operator context | `session.revoke` (`result=success`) | `type=system`, `id=system` | `type=session`, `id=<sessionId>` |
| Malformed id (400) or unknown id (404) | *(none)* | — | — |

Exactly one event per revoke call that targets an existing session (SC-002). Event
`Metadata` includes `client_id` (and `idempotent="true"` on repeat revokes).

### Behavioral guarantees (acceptance mapping)

| Guarantee | Requirement(s) | Acceptance scenario(s) |
|-----------|----------------|------------------------|
| Single session invalidated; later validation fails | FR-001, FR-003 | US1-AC1 |
| Sibling sessions of same client remain active | FR-002 | US1-AC2 |
| Unknown id → 404, no other session affected, no event | FR-006 | US1-AC3 |
| Repeat revoke → success, stays revoked (idempotent) | FR-007 | US1-AC4 |
| Operator-attributed audit event when context present | FR-004, FR-005 | US2-AC1, US2-AC3 |
| System-attributed audit event when context absent | FR-005 | US2-AC2 |
| Malformed id → 400 client error, no event | FR-008 | Edge case |
| Storage failure surfaced explicitly (no silent success) | FR-009 | Edge case |
| Reuses request-id, request logging, panic recovery, OTel | FR-010 | — |

---

## Common Headers, Error Envelope, Status Codes

Inherited verbatim from `specs/003-session-manager/contracts/http-api.md`:

- **Common Headers**: `Content-Type: application/json`, `X-Request-Id` (optional, propagated).
- **Error Response Format**: `{ "error", "message", "details": [] }`.
- **Error Code → HTTP Status** table includes the codes used here: `validation_failed` (400),
  `not_found` (404), `service_unavailable` (503), `internal_error` (500).
