# Research: Secret Broker API

**Branch**: `005-secret-broker` | **Date**: 2026-04-14

## R-1: MCP Go Library Selection

**Decision**: Use `github.com/mark3labs/mcp-go` for the MCP stdio server.

**Rationale**: mcp-go is the most widely adopted Go SDK for the Model Context
Protocol. It provides server-side primitives for tool registration, JSON-RPC
transport over stdio, and schema validation. Using an established library avoids
reimplementing JSON-RPC 2.0 framing, content-length headers, and MCP
protocol negotiation from scratch.

**Alternatives considered**:
- Custom JSON-RPC implementation: Rejected because MCP protocol details
  (initialization, capability negotiation, tool schemas) are non-trivial and
  error-prone to implement manually. Constitution §II permits external
  dependencies when they reduce accidental complexity.
- `github.com/anthropics/anthropic-sdk-go`: Does not include an MCP server
  implementation — client-side only.

## R-2: Inter-Service HTTP Client Pattern

**Decision**: Follow the `internal/session/registry/client.go` pattern for
both the session-manager and client-admin HTTP clients.

**Rationale**: The session-manager already implements an HTTP client for
client-admin with the exact pattern needed: configurable base URL and timeout,
`http.Client` with context propagation, OTel span creation per call, histogram
metrics for call duration, structured error wrapping with domain sentinel
errors, response body size limits, and proper cleanup.

**Alternatives considered**:
- gRPC clients: Rejected — existing services expose only HTTP APIs.
- Shared HTTP client library: Premature abstraction. Two clients with
  different response shapes are simpler as independent implementations.

## R-3: Error Mapping Strategy

**Decision**: Map all upstream and provider errors to a fixed set of 6
`BrokerError` categories with static client-facing messages.

**Rationale**: FR-006 and FR-012 require that client-facing error responses
never expose backend details. A categorized error model with fixed messages
ensures information leakage cannot occur through error text. The 6 categories
cover all failure modes:

| Category | HTTP | Client Message |
|----------|------|----------------|
| `authentication_failed` | 401 | "Authentication failed" |
| `authorization_denied` | 403 | "Access denied" |
| `secret_not_found` | 404 | "Secret not found" |
| `internal_error` | 500 | "Internal server error" |
| `dependency_unavailable` | 503 | "Service dependency unavailable" |
| `size_exceeded` | 413 | "Secret exceeds maximum allowed size" |

**Alternatives considered**:
- Passing through upstream error messages: Rejected — violates FR-006.
- Generic 500 for all errors: Rejected — insufficient for client debugging.

## R-4: Correlation ID Strategy

**Decision**: Generate a UUID v4 correlation ID per request at the transport
layer. Propagate it through the context to the service, provider, and audit
layers. Include the correlation ID in all audit events, structured logs, and
the response.

**Rationale**: FR-008 requires correlation IDs linking session, client, and
request trace. Using UUID v4 (already a dependency via google/uuid) with
context propagation is the simplest approach. The correlation ID is generated
at the transport boundary (HTTP middleware or MCP handler) and threaded through
the entire flow.

**Alternatives considered**:
- Using the OTel trace ID as the correlation ID: Rejected — OTel may be
  disabled, and the correlation ID has a different lifecycle (it's a
  domain concern, not an observability concern).
- Accepting a client-provided correlation ID: Not required by spec. Could
  be added later via `X-Request-Id` header passthrough.

## R-5: Secret Size Limit Enforcement

**Decision**: Check secret size after provider retrieval, before returning to
the client. Reject secrets exceeding 1 MiB (1,048,576 bytes).

**Rationale**: FR-010 requires rejecting secrets over 1 MiB. The check occurs
in the BrokerService after the provider returns the value. This is the
simplest location because: (a) the provider interface returns `SecretValue`
with `Data []byte`, so the size is immediately available; (b) checking at the
provider level would require modifying the provider interface, violating the
existing contract; (c) the broker owns the size policy, not the provider.

**Alternatives considered**:
- Streaming with early termination: Over-engineered for 1 MiB limit.
- Provider-level enforcement: Would require changing the provider interface
  and violates separation of concerns.

## R-6: MCP Transport Mode

**Decision**: Single binary with `--mode` flag. `--mode=http` (default) starts
the HTTP server. `--mode=mcp` starts the MCP stdio server. Both modes share
the same `BrokerService`, config, and initialization.

**Rationale**: The MCP stdio protocol requires exclusive stdin/stdout control,
making it incompatible with co-hosting alongside an HTTP server. A mode flag
keeps a single binary (consistent with Dockerfile pattern) while allowing
either transport. The service layer is transport-independent by design (FR-015,
Constitution §III).

**Alternatives considered**:
- Separate binary (`cmd/secret-broker-mcp/`): Adds Dockerfile and Makefile
  complexity. The shared initialization code would need to be extracted to
  a shared package, adding indirection.
- Co-hosted via HTTP-SSE MCP: Spec says "stdio initially" — SSE is deferred.

## R-7: Health Check Dependency Verification

**Decision**: The health endpoint performs concurrent HTTP calls to
session-manager (`GET /healthz`) and client-admin (`GET /healthz`), checks
provider health via `SecretProvider.Health()`, and checks audit health via
`Auditor.Health()`. All checks run with a short timeout (2s). Any failure
causes the overall health to report unhealthy.

**Rationale**: FR-011 requires verifying all critical dependencies. Using the
existing healthz endpoints on upstream services is the simplest way to check
reachability. Provider and auditor health are already available via their
interfaces. Concurrent checks minimize response time.

**Alternatives considered**:
- TCP-only connectivity checks: Insufficient — a service could accept TCP
  but be functionally broken.
- Background health polling with cached result: Over-engineered for the
  initial release. Direct checks are simpler and provide real-time status.

## R-8: Audit Emission Pattern

**Decision**: Reuse the same `AuditEmitter` interface pattern from
client-admin and secret-provider. The broker creates an adapter wrapping
`pkg/audit.Auditor` that maps broker audit events to `audit.Event` values.
Emission is best-effort: failures are logged and counted via an OTel metric.

**Rationale**: FR-009 mandates best-effort audit. The existing `AuditEmitter`
pattern in `internal/admin/domain/service.go` and `pkg/secret/audit.go` is
proven and well-tested. Reusing it avoids inventing a new abstraction.

**Alternatives considered**:
- Async audit via channel: Over-engineered. The `pkg/audit.Auditor.Write()`
  call is already fast (append to local file). No need for a buffer.
