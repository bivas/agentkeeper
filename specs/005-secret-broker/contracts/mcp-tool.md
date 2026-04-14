# MCP Tool Contract: Secret Broker

**Branch**: `005-secret-broker` | **Date**: 2026-04-14
**Transport**: stdio (JSON-RPC 2.0 over stdin/stdout)
**MCP Library**: `github.com/mark3labs/mcp-go`

## Tool Definition

### agentkeeper_secret_get (US-5, FR-005)

Retrieves a secret by logical path. Delegates to the same `BrokerService` as
the HTTP endpoint — identical session validation, authorization, and audit
behavior.

**Tool Schema**:
```json
{
  "name": "agentkeeper_secret_get",
  "description": "Retrieve a secret by logical path. Requires a valid session token.",
  "inputSchema": {
    "type": "object",
    "properties": {
      "session_token": {
        "type": "string",
        "description": "A valid session token obtained from the session-manager"
      },
      "path": {
        "type": "string",
        "description": "The logical path of the secret (e.g., 'payments/db-password')"
      }
    },
    "required": ["session_token", "path"]
  }
}
```

**Successful Response** (tool result with `isError: false`):
```json
{
  "content": [
    {
      "type": "text",
      "text": "{\"value\":\"base64-encoded-secret\",\"correlationId\":\"uuid\",\"accessedAt\":\"2026-04-14T12:00:00Z\"}"
    }
  ]
}
```

The text content is a JSON object matching the HTTP success response format.

**Error Responses** (tool result with `isError: true`):

Authentication failure:
```json
{
  "content": [
    {
      "type": "text",
      "text": "{\"error\":\"authentication_failed\",\"message\":\"Authentication failed\",\"correlationId\":\"uuid\"}"
    }
  ],
  "isError": true
}
```

Authorization denial:
```json
{
  "content": [
    {
      "type": "text",
      "text": "{\"error\":\"authorization_denied\",\"message\":\"Access denied\",\"correlationId\":\"uuid\"}"
    }
  ],
  "isError": true
}
```

Other broker-level errors follow the same pattern with the corresponding error
code and fixed message from the HTTP API contract.

**MCP Protocol Error** (distinct from broker errors):

When the tool call itself is malformed (missing required parameters, invalid
types), the server returns an MCP-level error per the JSON-RPC 2.0 spec:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "error": {
    "code": -32602,
    "message": "Invalid params: missing required parameter 'session_token'"
  }
}
```

MCP protocol errors use JSON-RPC error codes (-32600 to -32603) and are
structurally distinct from broker-level errors (which use `isError: true` in
the tool result).

## Server Capabilities

The MCP server registers:
- `tools` capability with the `agentkeeper_secret_get` tool
- Server info: name `"agentkeeper-secret-broker"`, version matching the binary

No resources or prompts are registered. The broker is a pure tool server.

## Audit Behavior (FR-005, SC-006)

MCP tool calls produce identical audit events to HTTP requests:
- Same event types (`secret.access`, `secret.access.denied`, etc.)
- Same correlation ID generation
- Same best-effort emission pattern

The audit event metadata includes `transport: "mcp"` to distinguish from HTTP
access events (which include `transport: "http"`).
