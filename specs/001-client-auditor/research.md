# Research: Client Auditor

**Feature Branch**: `001-client-auditor`
**Date**: 2026-04-12

## Decision 1: Go Module and Package Layout

**Decision**: Monorepo with `pkg/audit/` as the public Go SDK and
`internal/auditor/` for service internals. Single `cmd/client-auditor/` binary.

**Rationale**: FR-019 mandates library-first design with thin HTTP wrapper.
Placing the core library in `pkg/audit/` makes it importable by other Agentkeeper
services (`import "github.com/bivas/agentkeeper/pkg/audit"`). Internal service
logic (file writer, HTTP transport, config) stays in `internal/` to prevent
accidental coupling.

**Alternatives considered**:
- Separate Go module per service: Rejected — premature for a greenfield project
  with one service. Go workspace mode adds complexity with no current benefit.
- Flat `audit/` at repo root: Rejected — conflicts with Go convention of `pkg/`
  for importable libraries and limits future service additions.

## Decision 2: Concurrency Model for File Writes

**Decision**: Single writer goroutine behind a buffered channel. The writer holds
an exclusive `sync.Mutex` during write+fsync to guarantee no interleaving. Events
are serialized through the channel; concurrent callers receive results via a
per-event response channel or future.

**Rationale**: FR-008 requires 50+ concurrent writers with zero corruption or
interleaving. A mutex-serialized writer is the simplest correct approach — no
lock-free ring buffers or WAL needed. The channel decouples callers from disk I/O
latency when batch fsync is enabled.

**Alternatives considered**:
- Per-event mutex with direct write: Simpler, but fsync-per-event under high
  concurrency creates head-of-line blocking. Chosen approach allows optional
  batched fsync without changing the caller interface.
- Lock-free append with `O_APPEND`: Kernel guarantees atomic append only up to
  `PIPE_BUF` (4KB). Audit events can exceed this. Rejected.

## Decision 3: File Rotation Strategy

**Decision**: Two independent policies checked after each write:
1. **Day boundary**: Compare current event timestamp date (UTC) against active
   file date. If different, rotate.
2. **Size threshold**: Compare active file size against configured max (default
   1 GB). If exceeded, rotate.

Rotation: close active file, rename to `audit-YYYYMMDD-NNNN.jsonl` (date +
zero-padded sequence), open new file.

**Rationale**: FR-006 requires both policies independently active. Checking after
write (not before) ensures the triggering event is in the file that caused
rotation, keeping the logic simple and avoiding partial-write edge cases.

**Alternatives considered**:
- Pre-write rotation check: Creates a TOCTOU race under concurrency — file could
  exceed size between check and write. Post-write avoids this.
- External rotation (logrotate): Violates FR-006 which requires application-level
  configurability. Also loses the ability to guarantee no event loss across
  rotation boundaries.

## Decision 4: Fsync Strategy

**Decision**: Default to `fsync` after every event write. Configurable
`batch_fsync_interval` (duration) groups writes and fsyncs once per interval.

**Rationale**: FR-009 (Board Decision Q-4) mandates per-event fsync as default
for durability. Batch fsync is opt-in for throughput-sensitive deployments where
some durability trade-off is acceptable.

**Alternatives considered**:
- Always batch fsync: Violates FR-009 default requirement.
- O_DSYNC file flag: Per-event sync at kernel level, but no batching control.
  Less flexible than explicit fsync calls.

## Decision 5: HTTP Framework

**Decision**: `net/http` with `chi` router for lightweight HTTP routing.

**Rationale**: The HTTP layer is a thin wrapper (FR-019). `chi` is idiomatic,
composable with `net/http` middleware, has zero external dependencies beyond the
stdlib, and supports context-based routing. It's the simplest production-grade
option.

**Alternatives considered**:
- `gin`: Heavier framework with custom context type. Overkill for 3 endpoints.
- `gorilla/mux`: Maintenance status uncertain. `chi` is actively maintained.
- Raw `net/http`: Possible but loses clean route grouping and middleware chaining
  that `chi` provides at near-zero cost.

## Decision 6: Configuration Loading

**Decision**: `viper` with YAML config file + environment variable overrides.
Config struct with `mapstructure` tags.

**Rationale**: Constitution Technical Standards mandate viper with YAML. Env var
override precedence satisfies FR assumption about configuration loading.

**Alternatives considered**: None — constitution mandates viper.

## Decision 7: JSON Lines Serialization

**Decision**: Standard `encoding/json` with `json.Encoder` writing one event per
line followed by `\n`. No custom serializer.

**Rationale**: FR-005 requires JSON Lines format compatible with `jq` and `grep`.
Standard `encoding/json` is correct, well-tested, and produces compact JSON.
Performance is sufficient for the expected event rates.

**Alternatives considered**:
- `jsoniter` or `sonic`: Faster but adds a dependency for negligible gain at
  expected throughput levels. Violates Constitution §II (simplest design).
- `json.Marshal` + manual newline: Equivalent to `json.Encoder`; encoder is
  slightly cleaner for streaming writes.

## Decision 8: Health Check Design

**Decision**: `/healthz` endpoint returning JSON with `status` (healthy/unhealthy),
`currentFile`, `fileSizeBytes`, and `writerReady` fields. Returns HTTP 200 when
healthy, HTTP 503 when writer cannot accept events.

**Rationale**: FR-012 requires health reporting writer status, current file, and
size. FR-011 (Board Decision Q-5) requires 503 + unhealthy when disk is full.

**Alternatives considered**:
- Separate liveness and readiness probes: Could be added later for K8s, but a
  single health endpoint satisfies the current spec. YAGNI applies.

## Decision 9: Testing Strategy

**Decision**:
- Unit tests: `testing` + `testify` for domain logic, validation, sanitization,
  writer mechanics, rotation logic.
- System tests: Testcontainers (Go) spinning up the full auditor binary in a
  container, writing events via both library and HTTP, verifying output files.

**Rationale**: Constitution §I mandates TDD with unit tests before implementation
and at least one system test per user story. Testcontainers provides realistic
runtime behavior with PVC-like volume mounts.

**Alternatives considered**:
- Integration tests without containers: Possible for file-based logic, but system
  tests need the full binary + HTTP server running. Testcontainers provides
  reproducible environments.

## Decision 10: Metadata Sanitization

**Decision**: Regex-based key pattern matching against configurable patterns
(default: keys containing `secret`, `token`, `password`, `key`). Matched values
are replaced with `[REDACTED]`. A structured warning log is emitted per
sanitization.

**Rationale**: FR-013 requires stripping known sensitive patterns with warnings.
Key-pattern matching is simple and effective. Value-pattern matching (e.g., JWT
detection) is deferred — YAGNI per Constitution §II.

**Alternatives considered**:
- Value-based detection (regex on values): Over-engineered for initial version.
  Can be added later if needed.
- Allowlist instead of denylist: More secure but impractical when metadata keys
  are user-defined.

## Decision 11: Kubernetes Deployment

**Decision**: Kustomize-based manifests in `deploy/kustomize/base/` with
Deployment, Service, PVC, and ConfigMap resources.

**Rationale**: FR-020 mandates K8s deployment with PVC-backed storage and
Kustomize manifests. Base manifests provide the standard deployment; overlays
can be added per environment later.

**Alternatives considered**:
- Helm chart: More features but more complexity. Kustomize is simpler and
  satisfies the spec requirement. Constitution §II applies.
