# Data Model: Secret Broker API

**Branch**: `005-secret-broker` | **Date**: 2026-04-14

## Domain Entities

### AccessRequest

A normalized, transport-independent request for a secret. Both HTTP and MCP
transports produce the same `AccessRequest` structure.

```go
type AccessRequest struct {
    SessionToken  string
    SecretPath    string
    CorrelationID string
}
```

| Field | Type | Validation | Source |
|-------|------|-----------|--------|
| `SessionToken` | string | Non-empty | HTTP header `Authorization: Bearer <token>` or MCP tool param |
| `SecretPath` | string | Non-empty, must pass `secret.ValidateName()` from `pkg/secret` | HTTP request body or MCP tool param |
| `CorrelationID` | string | UUID v4, auto-generated | Transport layer (middleware or MCP handler) |

### AccessResponse

The result of a successful secret access attempt.

```go
type AccessResponse struct {
    Value         []byte
    CorrelationID string
    AccessedAt    time.Time
}
```

| Field | Type | Description |
|-------|------|-------------|
| `Value` | `[]byte` | The decrypted secret value |
| `CorrelationID` | string | Links this response to the request and audit trail |
| `AccessedAt` | `time.Time` | Timestamp of the access (UTC) |

### BrokerError

A categorized error with a fixed client-facing message. The internal cause is
logged but never exposed to the client.

```go
type ErrorCategory string

const (
    ErrCategoryAuthentication      ErrorCategory = "authentication_failed"
    ErrCategoryAuthorization       ErrorCategory = "authorization_denied"
    ErrCategoryNotFound            ErrorCategory = "secret_not_found"
    ErrCategoryInternal            ErrorCategory = "internal_error"
    ErrCategoryDependencyUnavail   ErrorCategory = "dependency_unavailable"
    ErrCategorySizeExceeded        ErrorCategory = "size_exceeded"
)

type BrokerError struct {
    Category ErrorCategory
    Message  string       // fixed client-facing message
    Cause    error        // internal, never serialized
}
```

| Category | HTTP Status | Fixed Message | Triggers |
|----------|-------------|---------------|----------|
| `authentication_failed` | 401 | "Authentication failed" | Invalid, expired, revoked, or missing session token; session-manager unreachable (fail-closed) |
| `authorization_denied` | 403 | "Access denied" | Client not authorized for path; client-admin unreachable (fail-closed) |
| `secret_not_found` | 404 | "Secret not found" | Provider returns `ErrNotFound` |
| `internal_error` | 500 | "Internal server error" | Provider returns decryption, format, or I/O error |
| `dependency_unavailable` | 503 | "Service dependency unavailable" | Session-manager or client-admin HTTP call fails (connection refused, timeout, 5xx) |
| `size_exceeded` | 413 | "Secret exceeds maximum allowed size" | Provider returns secret larger than 1 MiB |

### SessionInfo

The validated session identity returned by the session-manager client.

```go
type SessionInfo struct {
    Valid    bool
    ClientID string
    Reason   string // populated when Valid is false
}
```

### AuthorizationResult

The authorization decision returned by the client-admin client.

```go
type AuthorizationResult struct {
    Allowed bool
    Reason  string // populated when Allowed is false
}
```

### BrokerAuditEvent

A broker-specific audit event emitted for every access attempt.

```go
type BrokerAuditEvent struct {
    EventType     string            // secret.access, secret.access.denied, etc.
    CorrelationID string
    ClientID      string            // empty for unauthenticated requests
    SecretPath    string
    ProviderType  string            // e.g., "file"; empty for pre-provider failures
    Result        string            // "success", "denied", "unauthenticated", "error"
    Reason        string            // denial or error reason (internal)
    Metadata      map[string]string
}
```

| Event Type | When | Result | FR |
|-----------|------|--------|-----|
| `secret.access` | Successful retrieval | `"success"` | FR-007 |
| `secret.access.denied` | Authorization denied | `"denied"` | FR-007 |
| `secret.access.unauthenticated` | Session validation failure | `"unauthenticated"` | FR-007 |
| `secret.access.error` | Provider error or internal error | `"error"` | FR-007 |

All audit events include `CorrelationID` per FR-008.

### HealthReport

Aggregated health status for all dependencies.

```go
type HealthReport struct {
    Healthy        bool
    SessionManager HealthDetail
    ClientAdmin    HealthDetail
    Provider       HealthDetail
    Audit          HealthDetail
}

type HealthDetail struct {
    Healthy bool
    Reason  string // populated when unhealthy
}
```

## Service Interfaces

### BrokerService

The core orchestration service. Transport-independent.

```go
type BrokerService interface {
    Access(ctx context.Context, req AccessRequest) (*AccessResponse, error)
    Health(ctx context.Context) HealthReport
}
```

### SessionValidator

HTTP client abstraction for the session-manager's validate endpoint.

```go
type SessionValidator interface {
    Validate(ctx context.Context, token string) (*SessionInfo, error)
}
```

Errors: infrastructure errors (connection refused, timeout, 5xx) return a
sentinel `ErrSessionManagerUnavailable`.

### AuthorizationChecker

HTTP client abstraction for the client-admin's authorize endpoint.

```go
type AuthorizationChecker interface {
    CheckAuthorization(ctx context.Context, clientID string, path string) (*AuthorizationResult, error)
}
```

Errors: infrastructure errors return a sentinel `ErrClientAdminUnavailable`.

### AuditEmitter

Best-effort audit event emission.

```go
type AuditEmitter interface {
    Emit(ctx context.Context, event BrokerAuditEvent)
}
```

No error return — failures are logged and metriced internally.

## State Transitions

The broker is stateless. Each request follows a fixed pipeline:

```
Request → Session Validate → Authorize → Provider Get → Audit → Response
              ↓ fail            ↓ fail       ↓ fail       ↓ fail (logged)
           401 + audit       403 + audit   4xx/5xx + audit   (response unaffected)
```

No persistent state is stored by the broker. All state resides in upstream
services (session-manager, client-admin) and the provider (filesystem).

## Relationships

```
AccessRequest ──→ SessionValidator ──→ SessionInfo
                                           │
                                           ↓
                  AuthorizationChecker ──→ AuthorizationResult
                                           │
                                           ↓
                  SecretProvider ──→ SecretValue
                                           │
                                           ↓
                  AuditEmitter ←── BrokerAuditEvent
                                           │
                                           ↓
                                    AccessResponse
```
