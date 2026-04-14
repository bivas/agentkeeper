# Data Model: Secret Provider

**Branch**: `004-secret-provider` | **Date**: 2026-04-14

## Entities

### SecretValue

The normalized response from a read operation.

| Field    | Type              | Description                                   |
|----------|-------------------|-----------------------------------------------|
| Data     | `[]byte`          | Raw decrypted/decoded secret material         |
| Version  | `string`          | Optional version identifier (reserved, empty) |
| Metadata | `map[string]string` | Optional provider-specific metadata          |

**Validation**: `Data` must not be nil (even if zero-length is allowed for
empty secrets). `Version` is informational only — not validated by the provider.

### HealthStatus

Structured health report for the provider.

| Field   | Type     | Description                             |
|---------|----------|-----------------------------------------|
| Healthy | `bool`   | Whether the provider is operational     |
| Reason  | `string` | Descriptive reason when unhealthy       |

### LogicalNameMapping

Configuration entry for explicit name-to-path resolution.

| Field        | Type     | Description                                      |
|--------------|----------|--------------------------------------------------|
| LogicalName  | `string` | Logical secret name (e.g., `payments/db-password`) |
| RelativePath | `string` | Relative file path under base directory          |

**Validation**: `LogicalName` must pass logical name validation rules.
`RelativePath` must not escape the base directory (validated at configuration
load time).

### AuditEvent

Internal event structure for audit emission.

| Field      | Type              | Description                        |
|------------|-------------------|------------------------------------|
| Action     | `string`          | `secret.read`, `secret.write`, `secret.delete` |
| ActorID    | `string`          | Provider name (library context)    |
| ActorType  | `string`          | `system` (library-initiated)       |
| TargetID   | `string`          | Logical secret name                |
| TargetType | `string`          | `secret`                           |
| Result     | `string`          | `success`, `denied`, `error`       |
| Metadata   | `map[string]string` | Additional context (provider, error reason) |

## File Format

### On-Disk Layout

Each secret is stored as a single file. The first byte identifies the format:

```
┌─────────────┬───────────────────────────────┐
│ Version (1B)│ Payload (variable)            │
└─────────────┴───────────────────────────────┘
```

### Version 0x01: AES-256-GCM Encrypted

```
┌─────────┬────────────┬───────────────────────┐
│ 0x01    │ Nonce(12B) │ Ciphertext + Tag (var) │
└─────────┴────────────┴───────────────────────┘
```

- Nonce: 12 bytes, cryptographically random, unique per write
- Ciphertext: AES-256-GCM encrypted plaintext
- Tag: 16 bytes, GCM authentication tag (appended by Go's `cipher.AEAD.Seal`)
- Minimum valid file size: 1 + 12 + 16 = 29 bytes (empty plaintext)

### Version 0x02: Base64 Encoded

```
┌─────────┬──────────────────────────────┐
│ 0x02    │ Base64-encoded value (var)   │
└─────────┴──────────────────────────────┘
```

- Payload: Standard base64 encoding of the raw secret value
- Minimum valid file size: 1 byte (empty plaintext produces empty base64)
- Decodable with standard tools after stripping the 1-byte prefix

## Logical Name Rules

| Rule                          | Constraint                              |
|-------------------------------|------------------------------------------|
| Non-empty                     | `len(name) >= 1`                        |
| Max length                    | `len(name) <= 256`                      |
| Allowed characters            | `[a-zA-Z0-9/_.-]`                       |
| No traversal sequences        | Must not contain `..`                    |
| No leading slash              | Must not start with `/`                  |
| No trailing slash             | Must not end with `/`                    |
| No consecutive slashes        | Must not contain `//`                    |

## Name Resolution

### Explicit Map Mode

Logical names are resolved via a configured `map[string]string`:
- Key: logical name (e.g., `payments/db-password`)
- Value: relative file path under base directory (e.g., `payments/db-password.secret`)
- Unmapped names return `ErrNotFound` — no fallback to convention
- All mapped paths validated at init to be within base directory

### Convention Mode (Default)

Logical names map directly to file paths under the base directory:
- Logical name `payments/db-password` → `{baseDir}/payments/db-password`
- Forward slashes map to OS path separators
- Post-resolution: `filepath.EvalSymlinks` + containment check
- Names failing validation are rejected before resolution

## File Permissions

| Resource        | Permissions | Notes                              |
|-----------------|-------------|-------------------------------------|
| Secret files    | `0600`      | Owner read/write only (FR-013)     |
| Base directory  | Operator    | Warning if world-readable (FR-014) |
| Encryption key  | Operator    | Read at init only                  |
| Temp files      | `0600`      | Same as target (atomic write)      |
