# Quickstart: Secret Provider

**Branch**: `004-secret-provider` | **Date**: 2026-04-14

## Overview

The secret provider is a Go library (`pkg/secret`) that manages file-based
secret storage with optional encryption at rest. It is consumed by the future
secret-broker service and operator tooling.

## Prerequisites

- Go 1.26+ (per go.mod)
- No additional external dependencies

## Build

```bash
make build
```

## Run Tests

```bash
# Unit tests (includes pkg/secret/...)
make test-unit

# System tests
make test-system

# All tests
make test

# Lint + format
make fmt
make lint
```

## Library Usage

### Production Mode (Encrypted)

```go
import "github.com/bivas/agentkeeper/pkg/secret"

provider, err := secret.NewFileProvider("/var/lib/agentkeeper/secrets",
    secret.WithEncryptionKeyFile("/etc/agentkeeper/encryption.key"),
    secret.WithLogger(logger),
    secret.WithAuditEmitter(auditEmitter),
    secret.WithMeterProvider(meterProvider),
    secret.WithTracerProvider(tracerProvider),
)
if err != nil {
    // ErrBaseDirInaccessible or ErrKeyFileInvalid
    logger.Fatal("provider init failed", zap.Error(err))
}
```

### Development Mode (Base64)

```go
provider, err := secret.NewFileProvider("/tmp/dev-secrets",
    secret.WithLogger(logger),
)
// Logs warning: "encryption disabled — base64 mode active"
```

### Explicit Name Mappings

```go
provider, err := secret.NewFileProvider("/var/lib/agentkeeper/secrets",
    secret.WithEncryptionKeyFile("/etc/agentkeeper/encryption.key"),
    secret.WithNameMappings(map[string]string{
        "payments/db-password": "payments/db-password.secret",
        "auth/jwt-key":        "auth/signing-key.secret",
    }),
)
```

### Read a Secret

```go
val, err := provider.Get(ctx, "payments/db-password")
if err != nil {
    // errors.Is(err, secret.ErrNotFound) — secret does not exist
    // errors.Is(err, secret.ErrDecryptionFailed) — wrong key
    return err
}
fmt.Println(string(val.Data))
```

### Write a Secret

```go
err := provider.Put(ctx, "payments/db-password", []byte("new-value"))
```

### Delete a Secret

```go
err := provider.Delete(ctx, "payments/db-password")
```

### Health Check

```go
status := provider.Health()
if !status.Healthy {
    fmt.Println("unhealthy:", status.Reason)
}
```

## Encryption Key Setup

Generate a 32-byte encryption key for production:

```bash
dd if=/dev/urandom bs=32 count=1 > /etc/agentkeeper/encryption.key
chmod 600 /etc/agentkeeper/encryption.key
```

On Kubernetes, mount the key as a Secret:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: agentkeeper-encryption-key
type: Opaque
data:
  encryption.key: <base64-encoded-32-byte-key>
```

## Configuration Integration

The provider is configured programmatically via functional options. When
consumed by a service (e.g., secret-broker), the service's viper config
maps to provider options:

```yaml
secret:
  base_dir: /var/lib/agentkeeper/secrets
  encryption_key_file: /etc/agentkeeper/encryption.key
  mappings:
    payments/db-password: payments/db-password.secret
```
