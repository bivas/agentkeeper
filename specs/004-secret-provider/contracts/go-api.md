# Go API Contract: Secret Provider

**Branch**: `004-secret-provider` | **Date**: 2026-04-14
**Package**: `github.com/bivas/agentkeeper/pkg/secret`

## Interfaces

### SecretProvider (Read Interface)

```go
type SecretProvider interface {
    // Get retrieves a secret by logical name. Returns the decrypted/decoded
    // value or an error. Emits a secret.read audit event on every call.
    //
    // Errors:
    //   - ErrNotFound: no secret exists for this logical name
    //   - ErrInvalidName: logical name fails validation
    //   - ErrPathTraversal: name resolves outside the base directory
    //   - ErrDecryptionFailed: wrong encryption key or corrupted ciphertext
    //   - ErrUnsupportedFormat: unrecognized file format version
    //   - ErrCorruptedFile: truncated, zero-byte, or structurally invalid file
    Get(ctx context.Context, name string) (SecretValue, error)

    // Name returns the provider's identifier (e.g., "file").
    Name() string

    // Health reports the provider's operational status.
    Health() HealthStatus
}
```

### SecretWriter (Write Interface)

```go
type SecretWriter interface {
    // Put stores a secret under the given logical name. If a secret already
    // exists for this name, it is overwritten. Emits a secret.write audit event.
    //
    // Errors:
    //   - ErrInvalidName: logical name fails validation
    //   - ErrPathTraversal: name resolves outside the base directory
    Put(ctx context.Context, name string, value []byte) error

    // Delete removes the secret for the given logical name. Emits a
    // secret.delete audit event.
    //
    // Errors:
    //   - ErrNotFound: no secret exists for this logical name
    //   - ErrInvalidName: logical name fails validation
    //   - ErrPathTraversal: name resolves outside the base directory
    Delete(ctx context.Context, name string) error
}
```

### AuditEmitter

```go
type AuditEmitter interface {
    // Emit sends an audit event with best-effort delivery. Failures are
    // logged and metriced but do not block the caller.
    Emit(ctx context.Context, event AuditEvent)
}
```

## Types

### SecretValue

```go
type SecretValue struct {
    Data     []byte
    Version  string
    Metadata map[string]string
}
```

### HealthStatus

```go
type HealthStatus struct {
    Healthy bool
    Reason  string
}
```

### AuditEvent

```go
type AuditEvent struct {
    Action     string
    ActorID    string
    ActorType  string
    TargetID   string
    TargetType string
    Result     string
    Metadata   map[string]string
}
```

## Construction

### NewFileProvider

```go
func NewFileProvider(baseDir string, opts ...Option) (*FileProvider, error)
```

Returns a `FileProvider` implementing both `SecretProvider` and `SecretWriter`.

**Parameters**:
- `baseDir` — absolute path to the directory containing secret files

**Options**:
- `WithEncryptionKeyFile(path string)` — load AES-256-GCM key from file (32 bytes). If omitted, base64 mode is used with a startup warning.
- `WithNameMappings(mappings map[string]string)` — use explicit logical-name-to-path mappings. If omitted, convention-based resolution is used.
- `WithAuditEmitter(emitter AuditEmitter)` — inject audit emitter. If omitted, audit events are not emitted.
- `WithLogger(logger *zap.Logger)` — inject structured logger. If omitted, a no-op logger is used.
- `WithMeterProvider(mp metric.MeterProvider)` — inject OTel meter provider. If omitted, no-op.
- `WithTracerProvider(tp trace.TracerProvider)` — inject OTel tracer provider. If omitted, no-op.

**Initialization errors**:
- `ErrBaseDirInaccessible` — base directory does not exist or is not readable
- `ErrKeyFileInvalid` — encryption key file missing, wrong size, or unreadable

**Initialization warnings** (logged, not errors):
- Base directory has world-readable permissions
- No encryption key configured (base64 mode)

## Error Sentinels

```go
var (
    ErrNotFound           = errors.New("secret not found")
    ErrPathTraversal      = errors.New("path traversal detected")
    ErrInvalidName        = errors.New("invalid logical name")
    ErrDecryptionFailed   = errors.New("decryption failed")
    ErrUnsupportedFormat  = errors.New("unsupported file format version")
    ErrCorruptedFile      = errors.New("corrupted or truncated file")
    ErrKeyFileInvalid     = errors.New("encryption key file invalid")
    ErrBaseDirInaccessible = errors.New("base directory inaccessible")
)
```

All errors may be wrapped with additional context. Callers should use
`errors.Is()` for sentinel comparison.

## Usage Example

```go
provider, err := secret.NewFileProvider("/var/lib/agentkeeper/secrets",
    secret.WithEncryptionKeyFile("/etc/agentkeeper/encryption.key"),
    secret.WithAuditEmitter(auditAdapter),
    secret.WithLogger(logger),
)
if err != nil {
    log.Fatal("failed to init secret provider", zap.Error(err))
}

// Write
err = provider.Put(ctx, "payments/db-password", []byte("s3cret"))

// Read
val, err := provider.Get(ctx, "payments/db-password")
fmt.Println(string(val.Data)) // "s3cret"

// Delete
err = provider.Delete(ctx, "payments/db-password")

// Health
status := provider.Health()
fmt.Println(status.Healthy) // true
```
