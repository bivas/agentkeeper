# Go SDK Contract: Client Auditor

**Package**: `github.com/bivas/agentkeeper/pkg/audit`
**Version**: 1.0

## Public Interface

### Auditor

The core interface for writing audit events. All implementations must satisfy
this contract.

```go
type Auditor interface {
    Write(ctx context.Context, event Event) (string, error)
    WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error)
    Close(ctx context.Context) error
    Health() HealthStatus
}
```

| Method       | Description                                                    |
|--------------|----------------------------------------------------------------|
| `Write`      | Persist a single event. Returns the generated event ID.        |
| `WriteBatch` | Persist multiple events. Returns per-event results (partial success). |
| `Close`      | Drain buffered events and close resources within ctx deadline. |
| `Health`     | Return current writer health status (non-blocking).            |

### Event (input)

Callers construct an `Event` with business fields. The system generates `ID` and
`Timestamp` on acceptance.

```go
type Event struct {
    SchemaVersion string            // Required. Must be a known version.
    Action        string            // Required. The action performed.
    Actor         Actor             // Required.
    Target        Target            // Required.
    Result        Result            // Required.
    Source        Source             // Required.
    CorrelationID string            // Optional. For request tracing.
    Metadata      map[string]string // Optional. Sanitized before storage.
}
```

### Supporting Types

```go
type Actor struct {
    ID    string   // Required.
    Type  string   // Required. One of: client, agent, operator, system.
    Name  string   // Optional.
    Roles []string // Optional.
}

type Target struct {
    ID   string // Required.
    Type string // Required. One of: secret, client, session, role, provider.
    Name string // Optional. Logical name only.
}

type Result struct {
    Status string // Required. One of: success, denied, error.
    Reason string // Optional. Explanation for non-success.
}

type Source struct {
    Service  string // Required. Emitting service name.
    Instance string // Optional. Pod/instance identifier.
}
```

### BatchResult

Returned by `WriteBatch` for each event in the batch.

```go
type BatchResult struct {
    Index     int    // Position in the input slice.
    ID        string // Generated event ID (empty if rejected).
    Accepted  bool   // Whether the event was persisted.
    Error     error  // Validation error (nil if accepted).
}
```

### HealthStatus

Returned by `Health()`.

```go
type HealthStatus struct {
    Healthy      bool   // Whether the writer can accept events.
    CurrentFile  string // Name of the active audit file.
    FileSizeBytes int64 // Current size of the active file.
    WriterReady  bool   // Whether the writer goroutine is running.
}
```

### Configuration Options

```go
type Config struct {
    OutputDir         string        // Directory for audit files.
    MaxFileSize       int64         // Max bytes per file (default: 1GB).
    RotateDayBoundary bool          // Rotate on UTC day boundary (default: true).
    FsyncPerEvent     bool          // Fsync after each event (default: true).
    BatchFsyncInterval time.Duration // Interval for batched fsync (0 = disabled).
    DrainTimeout      time.Duration // Max time to drain on Close (default: 30s).
}
```

### Constructor

```go
func NewFileAuditor(cfg Config, logger *zap.Logger) (Auditor, error)
```

Returns a file-based `Auditor` implementation. The caller is responsible for
calling `Close` during shutdown.

## Error Semantics

| Scenario                    | Behavior                                           |
|-----------------------------|----------------------------------------------------|
| Missing required field      | Returns `ValidationError` with field path + message |
| Unknown schema version      | Returns `ValidationError`                          |
| Batch exceeds 1000 events   | Returns `ErrBatchTooLarge`                         |
| Writer unhealthy (disk full) | Returns `ErrWriterUnavailable`                    |
| Context cancelled           | Returns `ctx.Err()`                                |

## Thread Safety

All methods on the `Auditor` interface are safe for concurrent use. The file-based
implementation serializes writes through an internal channel and mutex.
