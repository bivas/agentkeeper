# Contract: MCP Tool — agentkeeper_secret_get (Updated)

**Service**: secret-broker (MCP mode) | **Transport**: stdio (JSON-RPC 2.0)

## Tool Definition

```json
{
  "name": "agentkeeper_secret_get",
  "description": "Retrieve a secret by path. Authentication is handled by the server's pre-bound caller identity.",
  "inputSchema": {
    "type": "object",
    "properties": {
      "path": {
        "type": "string",
        "description": "The logical path of the secret (e.g., 'payments/db-password')"
      }
    },
    "required": ["path"]
  }
}
```

**Breaking change from 005-secret-broker**: The `session_token` parameter
is removed entirely. The MCP server process is pre-bound to a client
identity via the `--caller-identity` flag at startup. Agents no longer
manage session lifecycle.

## Startup Requirements

The MCP server requires `--caller-identity` (or `AGENTKEEPER_CALLER_IDENTITY`
env var) when running in MCP mode. If omitted, the server exits with a
non-zero exit code and a clear error:

```
Error: --caller-identity is required in MCP mode
```

If the key is invalid, expired, or revoked:

```
Error: failed to resolve caller identity: API key not found or inactive
```

The error message does not distinguish between not-found and revoked
(FR-018).

## Success Response

```json
{
  "content": [
    {
      "type": "text",
      "text": "{\"value\":\"c2VjcmV0LXZhbHVl\",\"correlationId\":\"550e8400-...\",\"accessedAt\":\"2026-04-15T12:00:00Z\"}"
    }
  ],
  "isError": false
}
```

| Field         | Type   | Description                              |
|---------------|--------|------------------------------------------|
| value         | string | Base64-encoded secret value              |
| correlationId | string | Unique request correlation identifier    |
| accessedAt    | string | RFC 3339 timestamp of access             |

## Error Response (Tool-Level)

When the broker returns a domain error (authorization denied, not found, etc.):

```json
{
  "content": [
    {
      "type": "text",
      "text": "{\"error\":\"authorization_denied\",\"message\":\"Access denied\",\"correlationId\":\"550e8400-...\"}"
    }
  ],
  "isError": true
}
```

| Category                | When                                   |
|-------------------------|----------------------------------------|
| `authorization_denied`  | Client not authorized for path         |
| `secret_not_found`      | No secret at the requested path        |
| `internal_error`        | Provider or internal failure           |
| `dependency_unavailable`| Session-manager or client-admin down   |
| `identity_invalid`      | Caller identity revoked or degraded    |

## Protocol Error (JSON-RPC -32602)

When required parameters are missing:

```json
{
  "jsonrpc": "2.0",
  "error": {
    "code": -32602,
    "message": "missing required parameter: path"
  },
  "id": 1
}
```

## Audit Events

Every MCP tool call emits an audit event with:
- `auth_method`: `"caller_identity"`
- `key_prefix`: The API key prefix (e.g., `"7f3a8b9c"`)
- `key_id`: The API key UUID
- `client_id`: The resolved client identity
- `session_id`: The current ephemeral session ID
- `correlation_id`: Per-request unique identifier
- `transport`: `"mcp"`
