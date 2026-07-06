# Contract: MCP Secret-Get over Live-Pod stdio (JSON-RPC 2.0)

**Feature**: `033-mcp-secrets-demo` | **Transport**: `kubectl exec -i` → broker
`--mode mcp` stdio | **Protocol**: MCP over JSON-RPC 2.0 (line-delimited)

Defines how the demo retrieves secrets over MCP **against the live in-cluster broker**
(FR-018), using the existing `007-caller-identity` MCP mode and the
`agentkeeper_secret_get` tool contract
([specs/007-caller-identity/contracts/mcp-tool.md](../../007-caller-identity/contracts/mcp-tool.md))
**unchanged**. This contract only pins the *invocation shape and message sequence* the
demo driver (`kind/scripts/mcp-demo/lib.sh`) must produce.

## Invocation

A **persistent** process is exec'd into the running `secret-broker` pod, pre-bound to
one agent's identity (research Decision 2):

```bash
kubectl --context "kind-${KIND_CLUSTER_NAME}" -n "${KB_NAMESPACE}" exec -i \
  deploy/secret-broker -- \
  env \
    AGENTKEEPER_CALLER_IDENTITY="<agent raw API key>" \
    AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET="<agent credential secret>" \
    secret-broker --mode mcp --config /etc/agentkeeper/config.yaml
```

- The broker binary is `secret-broker` (on `PATH`, ENTRYPOINT in the image); MCP mode
  requires `AGENTKEEPER_CALLER_IDENTITY` (API key) and `identity.credential_secret`
  (supplied via `AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET`) — both consumed from the
  environment, never printed (security clause; matches the broker's own
  `resolveCallerIdentity` guidance).
- The process reads its config from the pod-mounted `/etc/agentkeeper/config.yaml`,
  which under the demo overlay carries `identity.revalidation_interval: "5s"`
  (E5 / FR-011). It inherits the pod's secrets PVC (read), encryption key, and
  `auditor.base_url` (so its audit events reach client-auditor).
- On startup with a **valid** key the process resolves identity + opens an ephemeral
  session and begins its revalidation loop; on an **already-revoked/invalid** key it
  exits non-zero with `failed to resolve caller identity` (used only for the negative
  startup case — the demo's block is instead observed on a *persistent* session, below).

The driver keeps this one process alive across the allowed reads, the denied read, and
the post-revocation blocked read; it feeds JSON-RPC requests on stdin and reads
responses on stdout (bash `coproc` or `mkfifo` + tailed stdout). Structured broker logs
go to **stderr** (MCP mode forces `stderr` + disables stdout OTel exporters), so stdout
carries only JSON-RPC.

## Message sequence (per session)

```jsonc
// 1. initialize (id:1)
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"mcp-demo","version":"1.0"}}}
// <- server responds with serverInfo + capabilities (id:1)

// 2. initialized notification (no id)
{"jsonrpc":"2.0","method":"notifications/initialized"}

// 3. tools/call — one per secret-get (id:2,3,...)
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"agentkeeper_secret_get","arguments":{"path":"payments/db-password"}}}
// <- server responds with a CallToolResult (id:2)
```

## Response parsing

The tool result body is JSON text at `result.content[0].text`:

- **Success** → `{"value":"<base64>","correlationId":"<uuid>","accessedAt":"<rfc3339>"}`
  and the CallToolResult `isError=false`. The driver base64-decodes `value` and asserts
  it is non-empty (never prints it).
- **Tool error** → `isError=true`, text `{"error":"<category>","message":"...","correlationId":"..."}`.
  Relevant categories:
  - `authorization_denied` → the **denied** read (step 8; expected PASS).
  - `identity_invalid` → the **blocked** read after revocation (step 11; expected PASS).
  - `secret_not_found` → maps to the seed-missing diagnostic (edge case).
- **Protocol error** (`-32602 missing required parameter: path`) → driver bug; treat as
  failure.

## Revocation → blocked (the live demonstration)

1. The persistent session performs a successful `payments/db-password` read (step 6).
2. The orchestrator revokes the API key out-of-band (BFF `DELETE …/api-keys/{keyId}`,
   step 10).
3. Within ~one `identity.revalidation_interval` (5s under the demo overlay), the broker's
   background revalidation loop re-resolves the key, fails, flips the identity to
   *degraded*, and emits **one** `mcp.identity.revoked` audit event.
4. On the SAME session, a repeated `tools/call agentkeeper_secret_get
   {path: payments/db-password}` now returns `isError=true` /
   `identity_invalid` with no value (step 11). The driver polls this call up to
   `MCP_DEMO_REVOKE_WAIT_S` (default 30s) to absorb the revalidation window (edge case
   "Revocation not yet propagated").

This is exactly the behaviour proven by `TestUS1_BrokerMCP_DegradedState_ToolReturnsError`
(system tests), shown live.

## Session teardown

Close the process's stdin (EOF) so `RunStdio` returns and `shutdownAll` **drains the
audit emitter** (flushing the buffered `mcp.identity.revoked` event to client-auditor)
before exit. Do not `kill -9`; a graceful close avoids losing the audit event the
subsequent assertion (step 13) depends on.

## Non-goals / invariants

- **No** `session_token` argument (removed in #007 — pre-bound identity).
- **No** new secret-write API is exercised (FR-014) — reads only.
- The demo runs against the **live** broker pod; it never starts a local or mocked
  broker (FR-018).
