# Implementation Plan: Secret Provider

**Branch**: `004-secret-provider` | **Date**: 2026-04-14 | **Spec**: `specs/004-secret-provider/spec.md`
**Input**: Feature specification from `specs/004-secret-provider/spec.md`

## Summary

Build the secret-provider library: a Go package (`pkg/secret`) providing a
file-based secret storage and retrieval backend. Secrets are identified by
logical name, resolved to files on disk via configurable mappings or a default
naming convention, and stored either AES-256-GCM encrypted (production) or
base64-encoded (development). The library exposes segregated read and write
interfaces consumed by the future secret-broker service and operator tooling.
All operations emit audit events via the existing `pkg/audit` Go SDK with
best-effort delivery. The design follows the same layered, interface-driven
patterns established by 001-client-auditor, 002-client-admin, and
003-session-manager.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod; latest stable per constitution)
**Primary Dependencies**: existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies
**Storage**: Local filesystem — secret files under a configurable base directory on PVC-backed volumes
**Testing**: Go `testing` + testify for unit tests; Testcontainers not needed for the provider library itself (pure filesystem); system tests use temp directories with real encryption keys
**Target Platform**: Linux containers on Kubernetes (library consumed by services running on K8s)
**Project Type**: Go library (`pkg/secret`) consumed by the future secret-broker service and other Go programs
**Performance Goals**: Sub-millisecond reads for cached filesystem calls; no network I/O in the hot path
**Constraints**: Single-writer assumption per base directory; encryption key is a raw 32-byte file; no distributed locking
**Scale/Scope**: Single shared library, ~15 Go source files, 2 interfaces, 6 user stories, 18 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (§III)**: ✅ PASS. Three distinct layers within the library:
  - **Domain**: `pkg/secret/` top-level files — interfaces (`SecretProvider`, `SecretWriter`), value types (`SecretValue`, `HealthStatus`), domain errors, logical name validation
  - **Infrastructure**: `pkg/secret/internal/` — file I/O, encryption/decryption, base64 encoding, file format handling, name-to-path resolution
  - **Application**: consumer-facing — `NewFileProvider()` constructor wires encryption, name resolution, audit, and observability
  Business rules (name validation, path traversal detection, format version dispatch) do not leak into file I/O or encoding routines.

- **Simplest design (§II)**: ✅ PASS. No external dependencies beyond Go stdlib crypto.
  AES-256-GCM for encryption (Go stdlib, industry standard). Base64 for dev mode
  (Go stdlib). sync.Mutex for per-secret write serialization (no distributed lock).
  Direct os.ReadFile/os.WriteFile (no abstracted filesystem layer). No database.
  No network calls. The encryption key is read once at init, not re-loaded per call.

- **Interface seams at meaningful boundaries (§IV)**: ✅ PASS. Interfaces at:
  - `SecretProvider` — testability: mock reads in consumer tests; substitution: swap file-based for vault-based in future
  - `SecretWriter` — testability: mock writes; segregated from reads so read-only consumers don't depend on write capabilities (FR-018)
  - `AuditEmitter` — testability: mock audit in provider tests; decouples from `pkg/audit`
  - `NameResolver` (internal) — testability: mock path resolution separately from file I/O
  - `Codec` (internal) — testability: test encryption and encoding independently from file operations
  No other interfaces introduced speculatively.

- **Security, errors, observability (§V)**: ✅ PASS.
  - Encryption at rest with AES-256-GCM (FR-002), key loaded from file only (not env/inline)
  - Path traversal detection at validation time AND post-symlink-resolution (FR-005, FR-006)
  - Secret files written with 0600 permissions (FR-013)
  - Warning logged for world-readable base directory (FR-014)
  - All errors handled explicitly — no silent drops (FR-015)
  - Corrupted/truncated files produce explicit errors, never garbled data (FR-012)
  - Structured logging via zap for initialization, security warnings, audit failures (FR-016)
  - OTel metrics and traces on read/write/delete operations (FR-016)
  - Best-effort audit: log failure, increment metric, proceed (FR-010)

- **TDD execution order (§I)**: ✅ PASS. Plan follows test-first order:
  1. Domain types and interfaces (unit tests first)
  2. Codec implementations — encryption and base64 (unit tests with known test vectors)
  3. Name resolver (unit tests with path traversal attacks)
  4. File provider (unit tests with temp directories)
  5. System tests per user story (real filesystem with encryption keys)

- **Required toolchain (constitution Technical Standards)**: ✅ PASS. All mandated tools
  available: viper (config integration at consumer level), zap, OpenTelemetry,
  testing + testify, golangci-lint, gofmt, goimports. All required make targets
  already exist and cover `pkg/...` in test-unit. Note: cobra is not relevant
  for a library package; viper integration deferred to the consumer service.

## Project Structure

### Documentation (this feature)

```text
specs/004-secret-provider/
├── plan.md              # This file
├── research.md          # Phase 0 output — technology decisions
├── data-model.md        # Phase 1 output — entity definitions and file format
├── quickstart.md        # Phase 1 output — usage guide
├── contracts/
│   └── go-api.md        # Phase 1 output — Go API contracts
└── tasks.md             # Phase 2 output (created by /speckit-tasks)
```

### Source Code (repository root)

```text
go.mod                              # No new external dependencies
go.sum

pkg/
└── secret/
    ├── provider.go                 # SecretProvider interface (read + health + name)
    ├── writer.go                   # SecretWriter interface (write + delete)
    ├── value.go                    # SecretValue, HealthStatus types
    ├── errors.go                   # Domain error types (ErrNotFound, ErrPathTraversal, etc.)
    ├── name.go                     # LogicalName validation rules
    ├── name_resolver.go            # NameResolver interface + implementations (explicit map, convention)
    ├── codec.go                    # Codec interface + AES-256-GCM and base64 implementations
    ├── format.go                   # File format: version byte constants, read/write helpers
    ├── file_provider.go            # FileProvider: SecretProvider + SecretWriter implementation
    ├── options.go                  # Functional options for NewFileProvider
    ├── audit.go                    # AuditEmitter interface + adapter wrapping pkg/audit.Auditor
    ├── otel.go                     # OTel metrics and trace span helpers
    ├── provider_test.go            # SecretProvider unit tests (read path)
    ├── writer_test.go              # SecretWriter unit tests (write/delete path)
    ├── codec_test.go               # Encryption and base64 codec unit tests
    ├── name_resolver_test.go       # Name resolution and path traversal unit tests
    ├── name_test.go                # Logical name validation unit tests
    ├── format_test.go              # File format read/write unit tests
    ├── audit_test.go               # AuditEmitter unit tests
    └── health_test.go              # Health check unit tests

tests/
└── system/
    ├── secret_helpers_test.go      # Shared test helpers for secret provider system tests
    ├── us1_secret_read_test.go     # US-1: Retrieve secret by logical name
    ├── us2_secret_encrypt_test.go  # US-2: Encrypted storage at rest
    ├── us3_secret_mapping_test.go  # US-3: Logical name mapping
    ├── us4_secret_base64_test.go   # US-4: Unencrypted mode for development
    ├── us5_secret_write_test.go    # US-5: Write and delete secrets
    └── us6_secret_health_test.go   # US-6: Provider health reporting
```

**Structure Decision**: Shared library package (`pkg/secret/`) following the same
pattern as `pkg/audit/`. The provider is consumed by the future secret-broker
service and other Go programs. Domain interfaces and types live at the package
root. Internal implementation details (codec, name resolver) are unexported
implementation types behind exported interfaces. No `internal/` subdirectory
needed — the package itself provides encapsulation via exported/unexported
boundaries. System tests live alongside existing service system tests in
`tests/system/`.

## Requirement Traceability

| Req    | Component                        | Design Element                                               |
|--------|----------------------------------|--------------------------------------------------------------|
| FR-001 | `file_provider.go`               | `Get()` resolves name → path → read file → decode → return  |
| FR-002 | `codec.go`                       | AES-256-GCM codec, key loaded from file at init              |
| FR-003 | `codec.go`, `options.go`         | Base64 codec when no encryption key configured + startup warn|
| FR-004 | `name_resolver.go`               | Explicit map resolver + convention resolver                  |
| FR-005 | `name_resolver.go`, `name.go`    | Path traversal detection in name validation and resolution   |
| FR-006 | `name_resolver.go`               | Post-symlink filepath.EvalSymlinks + base dir containment    |
| FR-007 | `file_provider.go`               | `Put()` and `Delete()` on FileProvider                       |
| FR-008 | `file_provider.go`               | Per-name sync.Mutex via sync.Map for write serialization     |
| FR-009 | `file_provider.go`               | `Health()` checks base dir + key file accessibility          |
| FR-010 | `audit.go`, `file_provider.go`   | AuditEmitter.Emit on every operation, best-effort delivery   |
| FR-011 | `format.go`                      | Version byte prefix: 0x01=encrypted, 0x02=base64             |
| FR-012 | `format.go`, `codec.go`          | Format validation before decode; explicit error on corrupt   |
| FR-013 | `file_provider.go`               | os.WriteFile with 0600 permissions                           |
| FR-014 | `file_provider.go`               | Base dir permission check at init; zap warn if world-readable|
| FR-015 | All files                        | No silenced errors; constitution §V enforced                 |
| FR-016 | `otel.go`, all files             | zap structured logs + OTel spans/metrics on all operations   |
| FR-017 | Architecture                     | Domain types/interfaces separated from infra (file I/O)      |
| FR-018 | `provider.go`, `writer.go`       | SecretProvider (read) and SecretWriter (write) segregated     |

## User Story Coverage

| Story | Description                      | Unit Tests                                                 | System Test                                                |
|-------|----------------------------------|------------------------------------------------------------|------------------------------------------------------------|
| US-1  | Retrieve secret by logical name  | Read encrypted, read base64, not-found, corrupted, audit   | TC: Write → read → verify value + audit event              |
| US-2  | Encrypted storage at rest        | Encrypt/decrypt round-trip, wrong key, key file loading    | TC: Write → inspect raw file → read back → wrong key error |
| US-3  | Logical name mapping             | Explicit map, convention, path traversal, unmapped name    | TC: Explicit + convention mapping, traversal rejection     |
| US-4  | Unencrypted mode (development)   | Base64 encode/decode, startup warning, format detection    | TC: Write → base64 decode raw → read back                  |
| US-5  | Write and delete secrets         | Write, overwrite, delete, concurrent writes, audit events  | TC: Write → read → overwrite → read → delete → not found   |
| US-6  | Provider health reporting        | Healthy, missing dir, unreadable key, no repeated key load | TC: Healthy → remove dir → unhealthy → restore → healthy   |

## Implementation Order (TDD)

The implementation follows test-first order per Constitution §I. Each phase writes
failing tests first, then implementation to make them pass.

### Phase 1: Foundation — Domain Types and Interfaces

1. Define `SecretValue` type (raw bytes, optional version string, optional metadata map)
2. Define `HealthStatus` type (healthy bool, reason string)
3. Define domain error types:
   - `ErrNotFound` — secret does not exist
   - `ErrPathTraversal` — logical name resolves outside base directory
   - `ErrInvalidName` — logical name fails validation
   - `ErrDecryptionFailed` — wrong key or corrupted ciphertext
   - `ErrUnsupportedFormat` — unrecognized version byte
   - `ErrCorruptedFile` — truncated or zero-byte file
   - `ErrKeyFileInvalid` — encryption key file missing, wrong size, or unreadable
   - `ErrBaseDirInaccessible` — base directory does not exist or is not accessible
4. Define `SecretProvider` interface:
   - `Get(ctx context.Context, name string) (SecretValue, error)`
   - `Name() string`
   - `Health() HealthStatus`
5. Define `SecretWriter` interface:
   - `Put(ctx context.Context, name string, value []byte) error`
   - `Delete(ctx context.Context, name string) error`
6. Define `AuditEmitter` interface:
   - `Emit(ctx context.Context, event AuditEvent)`
   - Reuse the same best-effort pattern from `internal/admin/domain/service.go`
7. Define `AuditEvent` struct (action, actorID, actorType, targetID, targetType, result, metadata)
8. Define logical name validation rules:
   - Non-empty, max 256 chars
   - Allowed chars: alphanumeric, `/`, `-`, `_`, `.`
   - Must not contain `..` (traversal)
   - Must not start or end with `/`
9. Write unit tests for logical name validation (valid names, traversal attempts, edge cases)

### Phase 2: Infrastructure — Codec (Encryption and Encoding)

1. Define file format constants:
   - `FormatVersionEncrypted byte = 0x01`
   - `FormatVersionBase64 byte = 0x02`
2. Write format read/write unit tests (version byte prefix, round-trip)
3. Implement format helpers:
   - `writeFormatted(version byte, payload []byte) []byte` — prepend version byte
   - `readFormatted(data []byte) (version byte, payload []byte, error)` — parse version byte
4. Define internal `Codec` interface:
   - `Encode(plaintext []byte) ([]byte, error)` — encrypt or base64-encode
   - `Decode(data []byte) ([]byte, error)` — decrypt or base64-decode
   - `FormatVersion() byte` — returns the version byte this codec produces
5. Write AES-256-GCM codec unit tests:
   - Round-trip encrypt/decrypt with known key
   - Decrypt with wrong key → `ErrDecryptionFailed`
   - Decrypt truncated ciphertext → `ErrCorruptedFile`
   - Decrypt empty payload → `ErrCorruptedFile`
   - Nonce uniqueness across multiple encryptions
6. Implement `encryptedCodec`:
   - Init: validate 32-byte key
   - `Encode`: generate random 12-byte nonce, AES-256-GCM seal (nonce + ciphertext + tag)
   - `Decode`: extract nonce (first 12 bytes), GCM open (decrypt + verify tag)
   - `FormatVersion`: returns `0x01`
7. Write base64 codec unit tests:
   - Round-trip encode/decode
   - Decode invalid base64 → explicit error
   - Decode empty payload → `ErrCorruptedFile`
8. Implement `base64Codec`:
   - `Encode`: standard base64 encoding
   - `Decode`: standard base64 decoding with explicit error wrapping
   - `FormatVersion`: returns `0x02`

### Phase 3: Infrastructure — Name Resolution

1. Define internal `NameResolver` interface:
   - `Resolve(name string) (absolutePath string, error)` — map logical name to absolute file path
2. Write explicit-map resolver unit tests:
   - Mapped name → correct path
   - Unmapped name → `ErrNotFound`
   - Mapped path outside base dir → `ErrPathTraversal`
3. Implement `explicitMapResolver`:
   - Init: validate all configured paths are within base dir
   - `Resolve`: lookup in map, join with base dir, validate containment
4. Write convention resolver unit tests:
   - Simple name → `baseDir/name`
   - Nested name (`a/b/c`) → `baseDir/a/b/c`
   - Traversal attempt (`../etc/passwd`) → rejected by name validation before reaching resolver
   - Symlink escape → `ErrPathTraversal` (post-EvalSymlinks check)
5. Implement `conventionResolver`:
   - `Resolve`: join base dir + name, EvalSymlinks, validate containment
6. Write containment check unit tests:
   - Path inside base dir → pass
   - Path outside base dir → `ErrPathTraversal`
   - Symlink pointing outside → `ErrPathTraversal`

### Phase 4: Core — File Provider Implementation

1. Write `FileProvider.Get()` unit tests:
   - Read encrypted secret → correct decrypted value
   - Read base64 secret → correct decoded value
   - Read nonexistent secret → `ErrNotFound`
   - Read corrupted file → `ErrCorruptedFile` or `ErrDecryptionFailed`
   - Read zero-byte file → `ErrCorruptedFile`
   - Read with unrecognized version byte → `ErrUnsupportedFormat`
   - Audit event emitted on success and failure
   - OTel span created
2. Implement `FileProvider.Get()`:
   - Validate logical name
   - Resolve name to path via NameResolver
   - Read file bytes
   - Parse format version byte
   - Dispatch to appropriate codec based on version
   - Emit audit event (`secret.read`)
   - Return SecretValue
3. Write `FileProvider.Put()` unit tests:
   - Write new secret → file created with correct permissions (0600)
   - Overwrite existing secret → file updated
   - Write creates intermediate directories if needed
   - Concurrent writes → no corruption (goroutine test)
   - Audit event emitted
   - OTel span created
4. Implement `FileProvider.Put()`:
   - Validate logical name
   - Resolve name to path
   - Acquire per-name mutex
   - Encode value via codec
   - Write formatted bytes to temp file + rename (atomic write)
   - Set file permissions to 0600
   - Release mutex
   - Emit audit event (`secret.write`)
5. Write `FileProvider.Delete()` unit tests:
   - Delete existing secret → file removed
   - Delete nonexistent secret → `ErrNotFound`
   - Audit event emitted
   - OTel span created
6. Implement `FileProvider.Delete()`:
   - Validate logical name
   - Resolve name to path
   - Acquire per-name mutex
   - Check file exists → `ErrNotFound` if not
   - Remove file
   - Release mutex
   - Emit audit event (`secret.delete`)

### Phase 5: Health, Audit, and Observability

1. Write health check unit tests:
   - Accessible base dir, no encryption → healthy
   - Accessible base dir + accessible key file → healthy
   - Missing base dir → unhealthy with reason
   - Unreadable key file → unhealthy with reason
   - Multiple health calls do not re-load key
2. Implement `FileProvider.Health()`:
   - Check base dir exists and is readable (os.Stat)
   - If encryption configured: check key file is accessible (os.Stat, not re-read)
   - Return HealthStatus
3. Write `AuditEmitter` adapter unit tests:
   - Successful emit → no error logged
   - Failed emit → error logged at warn + metric incremented
4. Implement `auditAdapter` wrapping `pkg/audit.Auditor`:
   - `Emit()`: construct `audit.Event`, call `Write()`, log failures, increment metric
5. Implement OTel instrumentation:
   - Metrics: `secret_read_total`, `secret_write_total`, `secret_delete_total`,
     `secret_read_duration_seconds`, `secret_write_duration_seconds`,
     `secret_audit_emit_total` (success/failure)
   - Traces: `secret.read`, `secret.write`, `secret.delete` spans with
     logical_name, provider_name, result attributes

### Phase 6: Provider Construction and Options

1. Write constructor unit tests:
   - NewFileProvider with encryption key → encrypted codec selected
   - NewFileProvider without encryption key → base64 codec selected + warning logged
   - Invalid key file (wrong size) → `ErrKeyFileInvalid`
   - Missing base dir → `ErrBaseDirInaccessible`
   - World-readable base dir → warning logged
   - Explicit mappings option → explicit resolver used
   - No mappings option → convention resolver used
2. Implement `NewFileProvider()` with functional options:
   - `WithEncryptionKeyFile(path string)` — load 32-byte key, create encrypted codec
   - `WithNameMappings(map[string]string)` — use explicit map resolver
   - `WithAuditEmitter(AuditEmitter)` — inject audit emitter
   - `WithLogger(*zap.Logger)` — inject logger
   - `WithMeterProvider(metric.MeterProvider)` — inject OTel meter
   - `WithTracerProvider(trace.TracerProvider)` — inject OTel tracer
3. Implement initialization checks:
   - Validate base dir exists and is accessible
   - Log security warning if base dir has world-readable permissions
   - Load encryption key if configured; validate 32-byte length
   - Log warning if no encryption key configured (base64 mode)

### Phase 7: System Tests

1. US-1 system test: Create provider with encryption → write secret → read by
   logical name → verify correct value → read nonexistent → verify ErrNotFound →
   write corrupted file manually → read → verify explicit error → verify
   `secret.read` audit events emitted for all operations
2. US-2 system test: Create provider with encryption key file → write secret →
   read raw file bytes → verify not human-readable → read secret back → verify
   original value → create new provider with different key → read → verify
   `ErrDecryptionFailed` → verify file has version byte prefix
3. US-3 system test: Create provider with explicit mappings → read mapped name →
   verify correct file → read unmapped name → verify `ErrNotFound` → create
   convention-based provider → write secret → verify default path → attempt
   `../` traversal → verify rejection
4. US-4 system test: Create provider without encryption key → write secret →
   read raw file → base64 decode with stdlib → verify matches original → read
   secret back → verify original value → verify startup warning was logged →
   verify file has base64 version byte
5. US-5 system test: Create provider → write secret → read back → overwrite →
   read back updated value → delete → read → verify `ErrNotFound` → concurrent
   writes from goroutines → verify no corruption → verify `secret.write` and
   `secret.delete` audit events
6. US-6 system test: Create provider with valid dir → health check → verify
   healthy → remove base dir → health check → verify unhealthy with reason →
   create provider with encryption + make key file unreadable → health check →
   verify unhealthy with reason → verify health check does not re-load key

### Phase 8: Quality and Validation

1. Verify all make targets pass: `make fmt`, `make lint`, `make test-unit`,
   `make test-system`, `make vulncheck`
2. Verify test coverage meets minimum threshold
3. Cross-reference implementation against all 18 functional requirements
4. Cross-reference implementation against all 8 success criteria

## Observability Design

### Log Events

| Event Name                        | Level | When                                       |
|-----------------------------------|-------|--------------------------------------------|
| `secret.provider.init`            | Info  | Provider initialized successfully          |
| `secret.provider.init.no_encrypt` | Warn  | No encryption key — base64 mode active     |
| `secret.provider.init.perms`      | Warn  | Base directory has world-readable perms     |
| `secret.read.success`             | Debug | Secret read successfully                   |
| `secret.read.not_found`           | Info  | Secret not found                           |
| `secret.read.error`               | Error | Secret read failed (corruption/decrypt)    |
| `secret.write.success`            | Info  | Secret written successfully                |
| `secret.write.error`              | Error | Secret write failed                        |
| `secret.delete.success`           | Info  | Secret deleted successfully                |
| `secret.delete.not_found`         | Warn  | Attempted to delete nonexistent secret     |
| `secret.audit.emit_failed`        | Warn  | Audit event emission failed (best-effort)  |
| `secret.file.perms`               | Warn  | Secret file has insecure permissions       |

### Metrics

| Metric Name                           | Type      | Labels                       |
|---------------------------------------|-----------|------------------------------|
| `secret_read_total`                   | Counter   | result (success/not_found/error) |
| `secret_write_total`                  | Counter   | result (success/error)       |
| `secret_delete_total`                 | Counter   | result (success/not_found/error) |
| `secret_read_duration_seconds`        | Histogram | —                            |
| `secret_write_duration_seconds`       | Histogram | —                            |
| `secret_audit_emit_total`             | Counter   | status (success/failure)     |
| `secret_health_check_total`           | Counter   | result (healthy/unhealthy)   |

### Trace Spans

| Span Name        | Parent    | Attributes                            |
|------------------|-----------|---------------------------------------|
| `secret.read`    | Caller    | logical_name, provider, result        |
| `secret.write`   | Caller    | logical_name, provider, result        |
| `secret.delete`  | Caller    | logical_name, provider, result        |
| `secret.health`  | Caller    | provider, healthy                     |

## Complexity Tracking

No constitution violations. All design decisions use the simplest approach:
- Go stdlib `crypto/aes` + `crypto/cipher` for AES-256-GCM (no external crypto library)
- Go stdlib `encoding/base64` for development mode (no encoding framework)
- Go stdlib `os` for file I/O (no abstracted filesystem layer)
- `sync.Mutex` per logical name for write serialization (no distributed lock)
- Temp file + rename for atomic writes (no WAL or journaling)
- Version byte prefix for format detection (no magic number library)
- Functional options pattern for provider construction (established Go convention)

## Post-Design Constitution Re-Check

**§I Test-First Delivery**: Every phase begins with failing tests. Each user story
has both unit tests and a dedicated system test file. The implementation order
(types → codec → resolver → provider → system tests) ensures TDD discipline.

**§II Simple, Production-Grade Design**: No speculative abstractions. Pure Go stdlib
crypto (no external encryption library). Direct file I/O (no abstracted VFS).
Mutex-based locking (no distributed coordinator). The provider is a library — no
HTTP server, no database, no network calls in the hot path.

**§III Explicit Layer Boundaries**: Domain types and interfaces at package root.
Implementation details (codec, name resolver, file I/O) are unexported types.
The `AuditEmitter` interface decouples from the concrete `pkg/audit` package.
Consumers depend only on the exported interfaces.

**§IV Interface-Driven Composition**: Five interfaces at meaningful seams:
`SecretProvider`, `SecretWriter` (segregated per FR-018), `AuditEmitter`
(decouples audit), `NameResolver` (testable resolution), `Codec` (testable
encryption/encoding). Each exists for testability or substitution. No
speculative interfaces.

**§V Security, Errors, and Observability**: AES-256-GCM encryption at rest. Key
loaded from file only (K8s secret mount compatible). Path traversal detection
pre- and post-symlink. 0600 file permissions. All errors explicit — corrupted
files produce clear errors, never garbled data. Best-effort audit with metrics.
Full OTel instrumentation (7 metrics, 4 trace spans). Structured logging for
all lifecycle events and security warnings.
