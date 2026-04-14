# Research: Secret Provider

**Branch**: `004-secret-provider` | **Date**: 2026-04-14

## R-001: Encryption Algorithm Selection

**Decision**: AES-256-GCM via Go stdlib `crypto/aes` + `crypto/cipher`

**Rationale**: AES-256-GCM provides authenticated encryption (confidentiality +
integrity) in a single primitive. Go's stdlib implementation is well-audited,
FIPS-compatible, and uses hardware acceleration (AES-NI) on modern CPUs. The
32-byte key size matches the spec assumption and Kubernetes secret mount
conventions. GCM's authentication tag detects tampering without a separate HMAC
step.

**Alternatives considered**:
- ChaCha20-Poly1305: Comparable security, better on platforms without AES-NI, but
  AES-GCM is more widely understood and audited in enterprise environments. Go
  stdlib supports both; AES-GCM chosen for ecosystem familiarity.
- AES-256-CBC + HMAC-SHA256: Requires careful MAC-then-encrypt vs
  encrypt-then-MAC ordering. GCM avoids this complexity entirely.
- NaCl/box (libsodium): Requires external dependency (`golang.org/x/crypto/nacl`).
  Constitution §II favors stdlib when possible.
- Age encryption: Full file encryption tool — overkill for in-process library use.

## R-002: File Format Design

**Decision**: Single-byte version prefix followed by codec-specific payload.

```
[version:1 byte][payload:variable]
```

- `0x01` — AES-256-GCM: `[nonce:12 bytes][ciphertext+tag:variable]`
- `0x02` — Base64: `[base64-encoded-plaintext:variable]`

**Rationale**: The version byte is the simplest possible extensibility mechanism.
It allows the provider to auto-detect whether a file is encrypted or base64-encoded
without configuration (FR-011). Future encryption schemes (e.g., key rotation
with new algorithm) can use new version numbers. The format is not
human-readable for encrypted files (satisfying SC-002) but is decodable with
standard base64 tools when in dev mode (US-4 acceptance scenario 4 — after
stripping the 1-byte prefix).

**Alternatives considered**:
- JSON envelope with headers: Adds parsing complexity and makes encrypted files
  partially human-readable (the JSON structure). Rejected per §II simplicity.
- Magic number (multi-byte): Unnecessary for a private format with only a few
  versions. One byte supports 254 future versions.
- Separate metadata file per secret: Doubles file count and introduces
  consistency risk between data and metadata files.

## R-003: Write Atomicity

**Decision**: Temp file + os.Rename for atomic writes.

**Rationale**: Writing to a temp file in the same directory (same filesystem)
then renaming to the target path is the standard POSIX pattern for atomic file
replacement. This prevents partial writes from being visible if the process
crashes mid-write or disk space is exhausted (spec edge case). `os.Rename` is
atomic on the same filesystem on all supported platforms (Linux, macOS).

**Alternatives considered**:
- Direct os.WriteFile: Not atomic — a crash during write leaves a partial file.
- fsync + rename: Adding fsync before rename ensures durability, but the spec
  does not require durability guarantees beyond atomicity. Can be added later if
  needed.
- Advisory file locking (flock): Cross-process safety is out of scope per spec
  assumptions (single-writer). In-process sync.Mutex suffices.

## R-004: Concurrency Model

**Decision**: Per-logical-name `sync.Mutex` stored in a `sync.Map`.

**Rationale**: The spec requires serialized writes to the same secret (FR-008)
but allows concurrent writes to different secrets. A per-name mutex provides
maximum parallelism without a global lock. `sync.Map` is appropriate here
because the set of keys grows monotonically (new secrets) and is read-heavy
(most operations are reads which don't acquire the write mutex).

**Alternatives considered**:
- Global mutex: Simpler but serializes all writes across all secrets. Rejected
  because it unnecessarily limits parallelism.
- sync.RWMutex per name: Read operations don't modify files, so a reader lock
  is unnecessary — the filesystem provides read consistency for complete files.
  Write mutex alone suffices.
- File locking (flock/fcntl): Cross-process — out of scope per spec assumptions.

## R-005: Path Traversal Prevention

**Decision**: Two-layer defense: (1) logical name validation rejects `..`
patterns; (2) post-resolution containment check after `filepath.EvalSymlinks`.

**Rationale**: Name validation catches obvious traversal attempts early with a
clear error message. The post-symlink containment check catches indirect escapes
via symlinks (spec edge case). Both checks are required because name validation
alone cannot detect symlink-based escapes, and symlink resolution alone would
produce confusing errors for `../`-style attacks.

**Alternatives considered**:
- Name validation only: Misses symlink escapes. Rejected per FR-006.
- Chroot/pivot_root: OS-level isolation — out of scope for a library.
- Disallow symlinks entirely: Too restrictive for operators using symlinked
  mounts (common in Kubernetes with projected volumes).

## R-006: Key Loading Strategy

**Decision**: Load encryption key from file at initialization; hold in memory for
the provider's lifetime. Health checks verify key file accessibility via
`os.Stat` without re-reading.

**Rationale**: The spec states the key is loaded from a file at startup (US-2
acceptance scenario 4) and that key rotation requires a restart (spec
assumptions). Re-reading the key on every operation would add latency and
filesystem calls to the hot path. Health checks use `os.Stat` (not `os.ReadFile`)
to avoid re-loading the key material, satisfying US-6 acceptance scenario 4.

**Alternatives considered**:
- Re-read key on every operation: Unnecessary I/O on every read/write. Rejected
  per §II simplicity.
- Hot key reload via fsnotify: Key rotation at runtime is explicitly out of scope
  per spec assumptions.

## R-007: Audit Integration Pattern

**Decision**: `AuditEmitter` interface matching the pattern from
`internal/admin/domain/service.go`. Adapter wraps `pkg/audit.Auditor`. Best-effort
delivery — log failure, increment metric, proceed.

**Rationale**: Consistent with the established audit pattern across services.
The spec requires that audit failure must not block secret operations (FR-010).
The interface boundary allows consumers to inject mock emitters for testing and
allows future replacement of the audit backend.

**Alternatives considered**:
- Direct `pkg/audit.Auditor` dependency: Tight coupling to the concrete auditor.
  Violates §IV interface-driven composition and makes unit testing harder.
- Channel-based async emit: Adds complexity (goroutine management, channel
  sizing, drain on shutdown) for a fire-and-forget operation that is already
  non-blocking. Rejected per §II.

## R-008: System Test Strategy

**Decision**: Use real filesystem with `t.TempDir()` for system tests. No
Testcontainers needed — the provider is a pure library with no external services.

**Rationale**: The secret provider is a library operating on the local filesystem.
There are no databases, network services, or containers to manage. `t.TempDir()`
provides a clean, isolated directory per test that is automatically cleaned up.
Real encryption keys (32 random bytes) are generated per test. This approach
tests the full stack (encryption, file I/O, permissions) without container
overhead.

**Alternatives considered**:
- Testcontainers with a filesystem volume: Overkill — no containerized service
  to test against.
- In-memory filesystem (afero): Adds a dependency and cannot test real file
  permissions or symlinks. Rejected per §II and because permission/symlink
  testing is critical for security.
