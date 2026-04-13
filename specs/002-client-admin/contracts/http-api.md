# HTTP API Contract: Client Admin Service

**Version**: 1.0
**Base Path**: `/v1`
**Default Port**: `:8081` (avoids conflict with client-auditor on `:8080`)
**Authentication**: Deferred to service mesh (Board Decision Q-1, FR-026)

## Endpoints

### POST /v1/clients — Register a New Client

Creates a new client with a system-generated UUID. (US-1, FR-001)

**Request**:
```json
{
  "displayName": "secret-bot-alpha",
  "metadata": {
    "team": "platform",
    "environment": "production"
  }
}
```

**Response 201 Created**:
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "displayName": "secret-bot-alpha",
  "status": "active",
  "metadata": {
    "team": "platform",
    "environment": "production"
  },
  "createdAt": "2026-04-13T10:00:00Z",
  "updatedAt": "2026-04-13T10:00:00Z"
}
```

**Response 409 Conflict** (duplicate display name among active clients):
```json
{
  "error": "conflict",
  "message": "A client with display name 'secret-bot-alpha' already exists"
}
```

**Response 400 Bad Request** (validation failure):
```json
{
  "error": "validation_failed",
  "message": "Request validation failed",
  "details": [
    { "field": "displayName", "message": "must not be empty" }
  ]
}
```

---

### GET /v1/clients/{clientId} — Retrieve Client Details

Returns the full client profile including roles and active path rules. (US-7, FR-004)

**Response 200 OK**:
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "displayName": "secret-bot-alpha",
  "status": "active",
  "metadata": {
    "team": "platform",
    "environment": "production"
  },
  "roles": [
    { "id": "r1-uuid", "name": "reader", "assignedAt": "2026-04-13T10:05:00Z" }
  ],
  "pathRules": [
    {
      "id": "pr1-uuid",
      "pattern": "payments/db-password",
      "patternType": "exact",
      "effect": "allow",
      "createdAt": "2026-04-13T10:10:00Z"
    },
    {
      "id": "pr2-uuid",
      "pattern": "payments/*",
      "patternType": "prefix_wildcard",
      "effect": "allow",
      "createdAt": "2026-04-13T10:11:00Z"
    }
  ],
  "createdAt": "2026-04-13T10:00:00Z",
  "updatedAt": "2026-04-13T10:11:00Z",
  "deletedAt": null
}
```

**Response 404 Not Found**:
```json
{
  "error": "not_found",
  "message": "Client not found"
}
```

---

### DELETE /v1/clients/{clientId} — Soft-Delete a Client

Soft-deletes a client. Sets `deletedAt` timestamp and status to `deleted`.
The client remains retrievable but can no longer pass authorization checks. (US-6, FR-003)

**Response 200 OK**:
```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "displayName": "secret-bot-alpha",
  "status": "deleted",
  "deletedAt": "2026-04-13T12:00:00Z"
}
```

**Response 404 Not Found**:
```json
{
  "error": "not_found",
  "message": "Client not found"
}
```

---

### POST /v1/clients/{clientId}/roles — Assign a Role

Assigns a role to an active client. Idempotent. (US-4, FR-007)

**Request**:
```json
{
  "roleId": "r1-uuid",
  "assignedBy": "operator-001"
}
```

**Response 200 OK** (assigned or already assigned):
```json
{
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "roleId": "r1-uuid",
  "roleName": "reader",
  "assignedAt": "2026-04-13T10:05:00Z"
}
```

**Response 422 Unprocessable Entity** (client not active):
```json
{
  "error": "client_not_active",
  "message": "Cannot assign roles to a client with status 'deleted'"
}
```

**Response 404 Not Found** (client or role not found):
```json
{
  "error": "not_found",
  "message": "Client not found"
}
```

---

### DELETE /v1/clients/{clientId}/roles/{roleId} — Revoke a Role

Removes a role assignment from a client. (US-4, FR-007)

**Response 204 No Content**: Role revoked successfully.

**Response 404 Not Found**: Client, role, or assignment not found.

---

### POST /v1/clients/{clientId}/path-rules — Grant a Path Rule

Grants an authorization path rule to an active client. (US-2, FR-009)

**Request**:
```json
{
  "pattern": "payments/db-password",
  "createdBy": "operator-001"
}
```

**Response 201 Created**:
```json
{
  "id": "pr1-uuid",
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "pattern": "payments/db-password",
  "patternType": "exact",
  "effect": "allow",
  "createdAt": "2026-04-13T10:10:00Z"
}
```

**Response 409 Conflict** (duplicate pattern for this client):
```json
{
  "error": "conflict",
  "message": "Path rule 'payments/db-password' already exists for this client"
}
```

**Response 422 Unprocessable Entity** (client not active):
```json
{
  "error": "client_not_active",
  "message": "Cannot grant path rules to a client with status 'deleted'"
}
```

---

### DELETE /v1/clients/{clientId}/path-rules/{ruleId} — Revoke a Path Rule

Removes a path authorization rule. (US-2, FR-009)

**Response 204 No Content**: Rule revoked successfully.

**Response 404 Not Found**: Client or rule not found.

---

### POST /v1/authorize — Check Path Authorization

Evaluates whether a client is allowed to access a given path. This is the
hot-path API consumed by the secret-broker. (US-3, FR-010, FR-011, FR-012)

**Request**:
```json
{
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "path": "payments/db-password"
}
```

**Response 200 OK** (allowed):
```json
{
  "allowed": true,
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "path": "payments/db-password",
  "matchedRule": {
    "id": "pr1-uuid",
    "pattern": "payments/db-password",
    "patternType": "exact",
    "effect": "allow"
  }
}
```

**Response 200 OK** (denied — no matching rule):
```json
{
  "allowed": false,
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "path": "payments/other-secret",
  "reason": "no matching path rule (default deny)"
}
```

**Response 200 OK** (denied — client not active):
```json
{
  "allowed": false,
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "path": "payments/db-password",
  "reason": "client not active"
}
```

**Response 200 OK** (denied — client not found):
```json
{
  "allowed": false,
  "clientId": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "path": "payments/db-password",
  "reason": "client not found"
}
```

Authorization decisions always return 200. The `allowed` field is the decision.
This design ensures the secret-broker never confuses infrastructure errors (5xx)
with authorization denials.

---

### POST /v1/roles — Create a Role

Creates a custom role. (US-5, FR-005)

**Request**:
```json
{
  "name": "deployer"
}
```

**Response 201 Created**:
```json
{
  "id": "r4-uuid",
  "name": "deployer",
  "createdAt": "2026-04-13T11:00:00Z"
}
```

**Response 409 Conflict** (duplicate name):
```json
{
  "error": "conflict",
  "message": "A role with name 'deployer' already exists"
}
```

---

### GET /v1/roles — List All Roles

Returns all roles including seed roles. (US-5, FR-005)

**Response 200 OK**:
```json
{
  "roles": [
    { "id": "r1-uuid", "name": "reader", "createdAt": "2026-04-13T00:00:00Z" },
    { "id": "r2-uuid", "name": "writer", "createdAt": "2026-04-13T00:00:00Z" },
    { "id": "r3-uuid", "name": "admin", "createdAt": "2026-04-13T00:00:00Z" },
    { "id": "r4-uuid", "name": "deployer", "createdAt": "2026-04-13T11:00:00Z" }
  ]
}
```

---

### DELETE /v1/roles/{roleId} — Delete a Role

Deletes a role only if no clients are currently assigned to it. (US-5, FR-006)

**Response 204 No Content**: Role deleted successfully.

**Response 409 Conflict** (role has assignments):
```json
{
  "error": "conflict",
  "message": "Cannot delete role 'reader': assigned to 3 client(s)"
}
```

**Response 404 Not Found**: Role not found.

---

### GET /healthz — Health Check

Reports database connectivity and service status. (FR-024)

**Response 200 OK** (healthy):
```json
{
  "status": "healthy",
  "database": "connected"
}
```

**Response 503 Service Unavailable** (database unreachable, FR-018):
```json
{
  "status": "unhealthy",
  "database": "unreachable",
  "reason": "connection refused"
}
```

## Common Headers

| Header        | Value              | Notes                                 |
|---------------|--------------------|---------------------------------------|
| Content-Type  | `application/json` | All requests and responses            |
| X-Request-Id  | UUID               | Optional; propagated in audit events  |

## Error Response Format

All error responses follow a consistent structure:

```json
{
  "error": "error_code",
  "message": "Human-readable description",
  "details": []
}
```

| Error Code            | HTTP Status | Description                            |
|-----------------------|-------------|----------------------------------------|
| `validation_failed`   | 400         | Request validation failure             |
| `not_found`           | 404         | Resource does not exist                |
| `conflict`            | 409         | Unique constraint violation            |
| `client_not_active`   | 422         | Operation requires an active client    |
| `service_unavailable` | 503         | Database unavailable (fail-closed)     |
| `internal_error`      | 500         | Unexpected server error                |
