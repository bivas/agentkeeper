# Feature Specification: Secret Provider

**Feature Branch**: `004-secret-provider`
**Created**: 2026-04-14
**Status**: Draft
**Input**: File-based secret provider library — secret retrieval via provider interface, encrypted storage at rest, base64 fallback for development, logical name mapping, health reporting, write/delete operations, and audit integration via shared audit package.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Retrieve Secret by Logical Name (Priority: P1)

The secret-broker service (or any consuming library) requests a secret by its logical name. The provider resolves the name to the underlying storage, decrypts the value if encryption is configured, and returns the raw secret material. This is the core read path and the primary reason the provider exists.

**Why this priority**: Every other capability depends on secrets being retrievable. Without this, the platform cannot serve secret material to authorized clients. This is the foundational value of the provider.

**Independent Test**: Can be fully tested by configuring a provider with a base directory containing pre-written secret files, calling the read operation with a valid logical name, and verifying the correct decrypted value is returned. Delivers value as the minimum viable secret retrieval flow.

**System Test Requirement**: Start a provider instance backed by a temporary directory populated with secret files (both encrypted and base64). Read secrets by logical name and verify correct values are returned. Read a nonexistent secret name and verify a clear "not found" error. Read a corrupted file and verify an explicit error (not garbled data). Verify that a `secret.read` audit event is emitted for each read (success and failure).

**Acceptance Scenarios**:

1. **Given** a provider configured with encryption and a secret stored under a logical name, **When** the consumer reads that secret by logical name, **Then** the decrypted raw value is returned.
2. **Given** a provider configured without encryption (base64 mode) and a secret stored under a logical name, **When** the consumer reads that secret, **Then** the decoded raw value is returned.
3. **Given** a logical name that does not map to any stored secret, **When** the consumer reads that name, **Then** the provider returns a "secret not found" error.
4. **Given** a corrupted or truncated secret file on disk, **When** the consumer reads that secret, **Then** the provider returns an explicit decryption/decode error, not garbled data.
5. **Given** any read operation (success or failure), **When** the operation completes, **Then** a `secret.read` audit event is emitted with the logical name, provider type, and result status.

---

### User Story 2 - Encrypted Storage at Rest (Priority: P1)

A platform operator deploying Agentkeeper in a secure environment configures an encryption key. All secrets on disk are encrypted so that filesystem access alone does not expose secret material. The encryption key is loaded from a file at startup (compatible with Kubernetes secret mounts).

**Why this priority**: Co-equal with US-1. Encryption at rest is a security baseline for any secrets platform. Without it, stored secret files are plaintext-readable, defeating the purpose of a secrets manager.

**Independent Test**: Can be fully tested by configuring a provider with an encryption key file, writing a secret, verifying the on-disk file is not human-readable, then reading the secret back and verifying the original value is returned. Also testable with a wrong key to verify decryption fails cleanly.

**System Test Requirement**: Start a provider with an encryption key file. Write a secret. Verify the on-disk file content is not the raw secret value (binary inspection). Read the secret back and verify the original value. Replace the key file with a different key, restart the provider, and verify the read fails with a clear decryption error. Verify the file format includes a version indicator so the provider can distinguish encrypted from unencrypted files.

**Acceptance Scenarios**:

1. **Given** an encryption key is configured, **When** a secret is written, **Then** the on-disk file is not human-readable.
2. **Given** an encryption key is configured and a secret was previously written, **When** the secret is read, **Then** the original plaintext value is returned.
3. **Given** a secret was written with one encryption key, **When** the provider is configured with a different key and reads the secret, **Then** a clear decryption error is returned.
4. **Given** an encryption key is configured, **When** the provider is initialized, **Then** the key is loaded from a file path (not from inline configuration or environment variables).

---

### User Story 3 - Logical Name Mapping (Priority: P1)

A platform operator configures how logical secret names (e.g., `payments/db-password`) map to files on disk. The operator can either provide explicit name-to-path mappings or rely on a default convention where the logical name directly corresponds to a file path under the base directory. Path traversal attacks are prevented at validation time.

**Why this priority**: Co-equal with US-1. The logical name is the API contract between the broker and the provider. Without mapping, consumers would need to know filesystem details, breaking the abstraction.

**Independent Test**: Can be fully tested by configuring a provider with explicit mappings, reading secrets by logical name, and verifying the correct files are resolved. Also testable with path traversal attempts and unmapped names.

**System Test Requirement**: Start a provider with explicit logical-name-to-path mappings. Read a mapped secret and verify the correct file is used. Attempt to read an unmapped name and verify "not found" (no path guessing). Configure a convention-based provider (no explicit mappings), store a secret, and verify the default path convention resolves correctly. Attempt path traversal via logical name (e.g., `../../../etc/passwd`) and verify rejection.

**Acceptance Scenarios**:

1. **Given** an explicit mapping from logical name to file path, **When** a secret is read by logical name, **Then** the provider reads from the mapped file path.
2. **Given** no explicit mapping is configured, **When** a secret is read by logical name, **Then** the provider uses a default convention to resolve the logical name to a file path under the base directory.
3. **Given** a logical name that is not mapped and convention mapping would resolve outside the base directory, **When** the consumer reads that name, **Then** the provider rejects the request.
4. **Given** a logical name containing path traversal sequences (e.g., `../`), **When** the name is used, **Then** the provider detects and rejects the traversal attempt.
5. **Given** an unmapped logical name with no convention fallback, **When** the consumer reads that name, **Then** the provider returns a "secret not found" error without falling back to path-based guessing.

---

### User Story 4 - Unencrypted Mode for Development (Priority: P2)

A platform operator running Agentkeeper in a development or test environment stores secrets as base64-encoded files without requiring an encryption key. This lowers the barrier to entry for local development while clearly signaling that base64 is encoding, not security.

**Why this priority**: Important for developer experience but not required for production operation. The system is fully functional with encryption enabled; base64 mode is a convenience for local development and testing.

**Independent Test**: Can be fully tested by configuring a provider without an encryption key, writing a secret, verifying the on-disk file is base64-decodable with standard tools, and reading the secret back. Also verifiable that a startup warning is logged when encryption is disabled.

**System Test Requirement**: Start a provider without configuring an encryption key. Write a secret. Verify the on-disk content can be decoded with standard base64 tools. Read the secret back and verify the original value. Verify a warning is logged at startup indicating encryption is disabled. Verify the file format includes a version indicator distinguishing it from encrypted files.

**Acceptance Scenarios**:

1. **Given** no encryption key is configured, **When** a secret is written, **Then** the on-disk file content is base64-encoded.
2. **Given** no encryption key is configured and a secret was previously written, **When** the secret is read, **Then** the original plaintext value is returned.
3. **Given** no encryption key is configured, **When** the provider starts, **Then** a warning is logged indicating that encryption is disabled and base64 is encoding, not security.
4. **Given** a base64-encoded secret file on disk, **When** a standard base64 decode tool is used, **Then** the raw secret value is recoverable (for development debugging).

---

### User Story 5 - Write and Delete Secrets (Priority: P2)

A platform operator or setup script writes (stores) and deletes secrets through the provider library. This supports initial secret seeding, value rotation, and lifecycle management without requiring direct manipulation of encrypted files on disk.

**Why this priority**: Essential for secret lifecycle management but secondary to the read path. Operators need to populate and manage secrets, but the primary consumer (secret-broker) only reads.

**Independent Test**: Can be fully tested by writing a secret, reading it back to verify correctness, overwriting it with a new value, reading again to verify the update, then deleting it and verifying a subsequent read returns "not found". Also verifiable that concurrent writes to the same secret do not corrupt data.

**System Test Requirement**: Start a provider. Write a secret and read it back. Overwrite the same secret and read the updated value. Delete the secret and verify read returns "not found". Attempt concurrent writes to the same secret from multiple goroutines and verify no data corruption. Verify `secret.write` and `secret.delete` audit events are emitted for each operation.

**Acceptance Scenarios**:

1. **Given** a valid logical name and secret value, **When** the operator writes a secret, **Then** the secret is stored on disk (encrypted or base64 depending on configuration).
2. **Given** an existing secret, **When** the operator writes a new value to the same logical name, **Then** the previous value is overwritten.
3. **Given** an existing secret, **When** the operator deletes it, **Then** the file is removed and subsequent reads return "not found".
4. **Given** concurrent write operations to the same logical name, **When** both complete, **Then** the file is not corrupted (writes are serialized).
5. **Given** any write or delete operation, **When** the operation completes, **Then** the corresponding audit event (`secret.write` or `secret.delete`) is emitted.

---

### User Story 6 - Provider Health Reporting (Priority: P3)

The secret-broker or a health probe checks whether the provider's storage backend is accessible and correctly configured. The health check reports whether the base directory exists and is readable, and whether the encryption key file (when configured) is accessible.

**Why this priority**: Valuable for operational readiness and deployment verification but not required for the core read/write functionality. The system can serve secrets without a health endpoint; this enables proactive monitoring.

**Independent Test**: Can be fully tested by configuring a provider with a valid base directory and checking health (expect healthy). Removing the base directory and checking health (expect unhealthy with reason). Configuring an encryption key file, making the key file unreadable, and checking health (expect unhealthy with reason).

**System Test Requirement**: Start a provider with a valid base directory and optional encryption key. Check health and verify the result is healthy. Remove read permissions from the base directory and check health again — verify unhealthy with a descriptive reason. When encryption is configured, make the key file unreadable and verify the health check reports unhealthy. Verify health checks do not load or parse the encryption key on every call.

**Acceptance Scenarios**:

1. **Given** a correctly configured provider with an accessible base directory, **When** the health check is called, **Then** the result is healthy.
2. **Given** a base directory that does not exist or is not readable, **When** the health check is called, **Then** the result is unhealthy with a descriptive reason.
3. **Given** encryption is configured and the key file is not readable, **When** the health check is called, **Then** the result is unhealthy with a descriptive reason.
4. **Given** a healthy provider, **When** the health check is called multiple times, **Then** it does not re-load the encryption key on each call.

---

### Edge Cases

- What happens when the base directory does not exist at startup? The provider returns an initialization error and the health check reports unhealthy.
- What happens when the encryption key file is missing or has wrong size? The provider returns an initialization error indicating the key file is invalid.
- What happens when a secret file has zero bytes? The provider returns an explicit error, not an empty value.
- What happens when disk space is exhausted during a write? The provider returns an explicit I/O error and does not leave a partially-written file.
- What happens when two processes write to the same secret file concurrently? Within a single provider instance, writes are serialized via file-level locking. Cross-process concurrency is out of scope (single-writer assumption).
- What happens when a logical name contains only valid characters but resolves to a path outside the base directory via symlinks? The provider detects this after symlink resolution and rejects the operation.
- What happens when the audit subsystem is unavailable during a read/write? The operation completes (best-effort audit), the audit failure is logged, and a failure metric is incremented.
- What happens when the file format version byte is unrecognized? The provider returns a clear error indicating an unsupported format version.
- What happens when the base directory has world-readable permissions? The provider logs a security warning at initialization.
- What happens when a secret file has permissions more permissive than owner-only? The provider still reads the file but logs a warning about insecure permissions.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide a read operation that accepts a logical secret name and returns the decrypted/decoded secret value.
- **FR-002**: System MUST support encryption at rest using a key loaded from a file path at initialization.
- **FR-003**: System MUST support a base64-encoding fallback when no encryption key is configured, with a startup warning.
- **FR-004**: System MUST map logical secret names to file paths via configurable explicit mappings or a default naming convention.
- **FR-005**: System MUST detect and reject path traversal attempts (e.g., `../`) in logical secret names, both at configuration load time and at runtime.
- **FR-006**: System MUST validate that all resolved file paths remain within the configured base directory after symlink resolution.
- **FR-007**: System MUST provide write and delete operations for secret lifecycle management.
- **FR-008**: System MUST serialize concurrent writes to the same logical secret name to prevent file corruption.
- **FR-009**: System MUST report health status including base directory accessibility and encryption key file accessibility (when configured).
- **FR-010**: System MUST emit audit events (`secret.read`, `secret.write`, `secret.delete`) for all operations, with best-effort delivery — audit failure MUST NOT block the secret operation.
- **FR-011**: System MUST include a format version indicator in stored files to distinguish between encryption schemes and encoding modes.
- **FR-012**: System MUST return explicit errors for corrupted, truncated, or unrecognizable file formats — never garbled data.
- **FR-013**: System MUST write secret files with restrictive permissions (owner read/write only).
- **FR-014**: System MUST log a security warning at initialization if the base directory has overly permissive access.
- **FR-015**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-016**: System MUST emit structured logs, metrics, and traces for the primary flow and critical failure paths.
- **FR-017**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns.
- **FR-018**: Read and write interfaces MUST be segregated so that read-only consumers do not depend on write capabilities.

### Key Entities

- **SecretProvider (read interface)**: The core abstraction for secret retrieval. Accepts a logical secret name and returns the decrypted value along with optional version and metadata. Also exposes the provider's identity (name) and health status. Read-only consumers depend only on this interface.
- **SecretWriter (write interface)**: A separate abstraction for secret lifecycle management. Supports writing (creating/updating) and deleting secrets by logical name. Used by operator tooling and setup scripts. Segregated from the read interface per interface segregation principles.
- **SecretValue**: The normalized response from a read operation. Contains the raw secret material (decrypted bytes), an optional version identifier, and optional provider-specific metadata.
- **HealthStatus**: A structured health report containing an operational status indicator and a descriptive reason when unhealthy.
- **LogicalNameMapping**: The configuration that maps a logical secret name (e.g., `payments/db-password`) to a relative file path under the base directory. Can be explicitly configured or resolved via a default naming convention.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Consumers can retrieve any stored secret by logical name in a single call, receiving the correct decrypted value.
- **SC-002**: Encrypted secrets on disk are not recoverable without the correct encryption key — standard file inspection tools show binary content, not plaintext.
- **SC-003**: Path traversal attempts are rejected 100% of the time — no logical name can resolve to a file outside the configured base directory.
- **SC-004**: The provider correctly handles both encrypted and base64-encoded files, detecting the format automatically from file content.
- **SC-005**: Concurrent writes to the same secret from multiple callers within a single provider instance produce no data corruption.
- **SC-006**: All secret operations (read, write, delete) produce corresponding audit trail entries.
- **SC-007**: The health check accurately reports provider readiness, detecting inaccessible base directories and key files.
- **SC-008**: Each user story has at least one passing end-to-end system test using Testcontainers.

## Assumptions

- The provider is a library consumed by the secret-broker service and other Go programs — it is not a standalone network service.
- The shared audit package (`pkg/audit`) is available and follows the conventions established by the client-auditor service.
- The encryption key is a raw 32-byte key stored in a file, compatible with Kubernetes secret mounts.
- The base directory is provided by the operator (e.g., a PVC-backed mount in Kubernetes).
- Single-writer assumption: only one provider instance writes to a given base directory at a time. Distributed locking is out of scope.
- Secret enumeration (`ListSecrets`) is deferred — the provider does not support listing available secrets.
- Key rotation requires restarting the provider with a new key file. Zero-downtime key rotation is a future enhancement.
- Secret versioning history is out of scope — the provider stores only the current value.
- Access control and authorization are the responsibility of the consuming service (secret-broker + client-admin), not the provider.
- Multi-tenancy is out of scope — one provider instance per deployment.
- Secret value size limits are not enforced by the provider; the consuming service may impose its own limits.
