# Contract: Session-Manager API Key Endpoints

**Service**: session-manager | **Base URL**: `http://localhost:8083`

## POST /v1/api-keys

Create an API key for a client. Returns the plaintext key exactly once.

### Request

```json
{
  "client_id": "550e8400-e29b-41d4-a716-446655440000",
  "expires_at": "2026-05-15T00:00:00Z"
}
```

| Field       | Type   | Required | Description                                    |
|-------------|--------|----------|------------------------------------------------|
| client_id   | string | yes      | UUID of the target client                      |
| expires_at  | string | no       | RFC 3339 timestamp; omit for non-expiring key  |

### Response — 201 Created

```json
{
  "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "client_id": "550e8400-e29b-41d4-a716-446655440000",
  "key": "agk_7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a",
  "key_prefix": "7f3a8b9c",
  "status": "active",
  "created_at": "2026-04-15T12:00:00Z",
  "expires_at": "2026-05-15T00:00:00Z"
}
```

The `key` field contains the full plaintext API key. It is returned exactly
once and never retrievable again.

### Error Responses

| Status | Condition                              | Body                                                        |
|--------|----------------------------------------|-------------------------------------------------------------|
| 400    | Invalid request body or missing fields | `{"error": "validation_error", "message": "...", "details": [...]}` |
| 404    | Client not found                       | `{"error": "not_found", "message": "Client not found"}`    |
| 409    | Per-client key limit reached           | `{"error": "conflict", "message": "Maximum active API keys reached for client"}` |
| 422    | Client not active                      | `{"error": "client_not_active", "message": "Client is not active"}` |

---

## GET /v1/api-keys

List API keys for a client. Returns metadata only — never key material.

### Query Parameters

| Param     | Type   | Required | Description            |
|-----------|--------|----------|------------------------|
| client_id | string | yes      | UUID of the client     |

### Response — 200 OK

```json
{
  "keys": [
    {
      "id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "client_id": "550e8400-e29b-41d4-a716-446655440000",
      "key_prefix": "7f3a8b9c",
      "status": "active",
      "created_at": "2026-04-15T12:00:00Z",
      "expires_at": "2026-05-15T00:00:00Z",
      "last_validated_at": "2026-04-15T13:00:00Z"
    }
  ]
}
```

### Error Responses

| Status | Condition        | Body                                                        |
|--------|------------------|-------------------------------------------------------------|
| 400    | Missing client_id | `{"error": "validation_error", "message": "client_id is required"}` |

---

## DELETE /v1/api-keys/{keyId}

Revoke an API key. Immediate invalidation.

### Path Parameters

| Param | Type   | Description            |
|-------|--------|------------------------|
| keyId | string | UUID of the API key    |

### Response — 204 No Content

Empty body.

### Error Responses

| Status | Condition                | Body                                                    |
|--------|--------------------------|---------------------------------------------------------|
| 404    | Key not found            | `{"error": "not_found", "message": "API key not found"}`|
| 409    | Key already revoked      | `{"error": "conflict", "message": "API key already revoked"}` |

---

## POST /v1/api-keys/resolve

Resolve an opaque API key to a client identity. Internal endpoint used by
the secret-broker. Returns identical error for non-existent and revoked
keys (FR-018).

### Request

```json
{
  "key": "agk_7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
}
```

| Field | Type   | Required | Description               |
|-------|--------|----------|---------------------------|
| key   | string | yes      | The full opaque API key   |

### Response — 200 OK

```json
{
  "client_id": "550e8400-e29b-41d4-a716-446655440000",
  "client_status": "active",
  "key_id": "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
  "key_prefix": "7f3a8b9c"
}
```

### Error Responses

| Status | Condition                                     | Body                                                                 |
|--------|-----------------------------------------------|----------------------------------------------------------------------|
| 400    | Missing or empty key                          | `{"error": "validation_error", "message": "key is required"}`       |
| 404    | Key not found OR revoked OR expired (FR-018)  | `{"error": "key_not_found", "message": "API key not found or inactive"}` |
