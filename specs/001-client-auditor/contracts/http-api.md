# HTTP API Contract: Client Auditor

**Version**: 1.0
**Base Path**: `/v1`
**Authentication**: Deferred to service mesh (Board Decision Q-1, FR-010)

## Endpoints

### POST /v1/events — Ingest Single Event

Accepts a single audit event for persistence.

**Request**:
```json
{
  "schemaVersion": "1.0",
  "action": "secret.read",
  "actor": {
    "id": "agent-001",
    "type": "agent",
    "name": "SecretBot",
    "roles": ["reader"]
  },
  "target": {
    "id": "secret-42",
    "type": "secret",
    "name": "db-password"
  },
  "result": {
    "status": "success"
  },
  "source": {
    "service": "secret-broker",
    "instance": "pod-abc123"
  },
  "correlationId": "req-789",
  "metadata": {
    "environment": "production"
  }
}
```

**Response 202 Accepted**:
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "timestamp": "2026-04-12T10:30:00Z"
}
```

**Response 400 Bad Request** (validation failure):
```json
{
  "error": "validation_failed",
  "message": "Event validation failed",
  "details": [
    {
      "field": "actor.id",
      "message": "must not be empty"
    },
    {
      "field": "schemaVersion",
      "message": "unsupported version: 2.0"
    }
  ]
}
```

**Response 503 Service Unavailable** (writer unhealthy, FR-011):
```json
{
  "error": "service_unavailable",
  "message": "Audit writer cannot accept events"
}
```

---

### POST /v1/events/batch — Ingest Event Batch

Accepts up to 1000 events (FR-015). Supports partial success (FR-014).

**Request**:
```json
{
  "events": [
    { "schemaVersion": "1.0", "action": "secret.read", "...": "..." },
    { "schemaVersion": "1.0", "action": "secret.write", "...": "..." }
  ]
}
```

**Response 202 Accepted** (all events valid):
```json
{
  "accepted": 2,
  "rejected": 0,
  "results": [
    { "index": 0, "id": "uuid-1", "timestamp": "2026-04-12T10:30:00Z", "status": "accepted" },
    { "index": 1, "id": "uuid-2", "timestamp": "2026-04-12T10:30:00Z", "status": "accepted" }
  ]
}
```

**Response 207 Multi-Status** (partial success):
```json
{
  "accepted": 1,
  "rejected": 1,
  "results": [
    { "index": 0, "id": "uuid-1", "timestamp": "2026-04-12T10:30:00Z", "status": "accepted" },
    {
      "index": 1,
      "status": "rejected",
      "error": {
        "field": "actor.type",
        "message": "invalid actor type: unknown"
      }
    }
  ]
}
```

**Response 400 Bad Request** (batch too large):
```json
{
  "error": "batch_too_large",
  "message": "Batch exceeds maximum of 1000 events"
}
```

**Response 503 Service Unavailable** (writer unhealthy):
```json
{
  "error": "service_unavailable",
  "message": "Audit writer cannot accept events"
}
```

---

### GET /healthz — Health Check

Reports writer status, current file, and file size (FR-012).

**Response 200 OK** (healthy):
```json
{
  "status": "healthy",
  "writerReady": true,
  "currentFile": "audit-20260412-0001.jsonl",
  "fileSizeBytes": 524288
}
```

**Response 503 Service Unavailable** (unhealthy, FR-011):
```json
{
  "status": "unhealthy",
  "writerReady": false,
  "currentFile": "audit-20260412-0003.jsonl",
  "fileSizeBytes": 1073741824,
  "reason": "disk full"
}
```

## Common Headers

| Header        | Value              | Notes                                 |
|---------------|--------------------|---------------------------------------|
| Content-Type  | `application/json` | All requests and responses            |
| X-Request-Id  | UUID               | Optional; mapped to `correlationId`   |

## Error Response Format

All error responses follow a consistent structure:

```json
{
  "error": "error_code",
  "message": "Human-readable description",
  "details": []
}
```

| Error Code            | HTTP Status | Description                          |
|-----------------------|-------------|--------------------------------------|
| `validation_failed`   | 400         | Event schema validation failure      |
| `batch_too_large`     | 400         | Batch exceeds 1000 event limit       |
| `service_unavailable` | 503         | Writer cannot accept events          |
| `internal_error`      | 500         | Unexpected server error              |
