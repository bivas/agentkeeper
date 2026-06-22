# Implementation Plan: Audit-Log Retention & Cleanup

**Branch**: `018-audit-retention` | **Date**: 2026-06-21 | **Spec**: `specs/018-audit-retention/spec.md`

**Input**: Feature specification from `specs/018-audit-retention/spec.md` (GitHub issue #31, PRD FR-140–145, chunk 7.2)

## Summary

Add a background retention/cleanup capability to the `client-auditor` service so its
append-only JSON Lines storage stays bounded by **age** and **total size**. A new
`Cleaner` (retention sweeper) lives in `pkg/audit` alongside the existing `FileWriter`,
reuses the established `audit-YYYYMMDD-NNNN.jsonl` storage layout, and runs on a
configurable interval (default daily). Each sweep deletes whole files whose date
partition is older than the maximum age (default 90 days), then — if total usage still
exceeds the size cap (default 10 GiB = 10737418240 bytes) — deletes the oldest files first
until usage is at or below the limit. Retention is governed by a master enable/disable
toggle (default enabled). The currently-open file is never deleted, failures never crash the
service, runs never overlap, and every deletion emits a structured log line plus a
deletion-counter metric. The sweeper is wired into `cmd/client-auditor/main.go` lifecycle
(start after the auditor is constructed, stop on graceful shutdown).

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: existing repo deps only — `zap` (logging), OpenTelemetry SDK (metrics), `viper` (config), `testify` (assertions). System tests are filesystem-local (`t.TempDir()`), not Testcontainers — see the §I deviation in Constitution Check / Complexity Tracking. Go stdlib `os`, `path/filepath`, `sort`, `strconv`, `time`, `sync`, `context`. **No new external dependencies.**

**Storage**: Local filesystem — the existing date-partitioned, append-only JSON Lines files under the auditor's configured `output_dir` on PVC-backed volumes. Layout is reused unchanged (`audit-YYYYMMDD-NNNN.jsonl`).

**Testing**: Go `testing` + `testify` for unit tests (`pkg/audit/cleaner_test.go`); a `//go:build system` filesystem-local system test per user story under `tests/system/` using `t.TempDir()` (the realistic runtime dependency — documented §I deviation, see Constitution Check / Complexity Tracking).

**Target Platform**: Linux container on Kubernetes (`client-auditor` Deployment, PVC storage).

**Project Type**: Go library (`pkg/audit`) consumed by a Go microservice (`cmd/client-auditor`). Single-project monorepo layout.

**Performance Goals**: Cleanup is a low-frequency background sweep (daily by default). A sweep is O(n) over directory entries with one `os.Stat`/`os.Remove` per candidate; it must not block the write path. Reading the protected (currently-open) file name holds the writer mutex only momentarily.

**Constraints**: MUST NOT delete the currently-open file (FR-005). MUST NOT crash on deletion failure (FR-009). Runs MUST NOT overlap (FR-011). Both age and size limits active simultaneously, first-to-trigger wins (FR-002). Oldest-first is determined by date partition + sequence, not filesystem mtime (spec Assumptions).

**Scale/Scope**: Single service. ~2 new Go source files (`pkg/audit/cleaner.go`, plus a small `CurrentFile()` accessor on `FileWriter`), config additions in `internal/auditor/config` + `audit.RetentionConfig`, main.go wiring, kustomize configmap defaults, 3 user stories, 12 functional requirements.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **§I Test-First Delivery**: ✅ PASS (with one documented deviation — see Complexity Tracking). TDD order is explicit (see Implementation Order). Unit tests for age eligibility, size eviction, oldest-first ordering, protected-file skip, non-matching-file skip, failure resilience, and scheduling are written before `cleaner.go`. Each of the 3 user stories gets a `//go:build system` end-to-end test. **Deviation**: §I says system tests run "with Testcontainers using realistic runtime dependencies." The retention cleaner is filesystem-local — it walks and unlinks date-partitioned files under the audit output directory and has no network/database/external dependency — so the realistic runtime dependency IS a real on-disk directory. The story tests therefore use `t.TempDir()` (the actual filesystem), which a container would not improve in fidelity; the constitution's intent (exercise the story end-to-end against realistic runtime dependencies) is fully met. Justification is recorded in Complexity Tracking.
- **§II Simple, Production-Grade Design**: ✅ PASS. A single ticker-driven goroutine running synchronous sweeps — no work queue, no separate process, no cron library. Overlap prevention falls out of running the sweep inline in the ticker loop (ticks coalesce). No speculative abstraction beyond the one seam needed for the safety invariant.
- **§III Explicit Layer Boundaries**: ✅ PASS. The `Cleaner` is an infrastructure/storage concern co-located with the storage layout it understands (`pkg/audit`). It never touches transport (HTTP) or business validation. The application layer (`cmd/client-auditor/main.go`) owns lifecycle (start/stop) and config wiring only.
- **§IV Interface-Driven Composition**: ✅ PASS. Exactly one narrow seam is introduced — `CurrentFileProvider` (reports the base name of the file currently open for writing) — because the "never delete the open file" invariant requires a live reference the writer alone owns. A `func() time.Time` clock seam (matching `FileWriter.nowFunc`) is reused for deterministic age tests. No other interfaces are added.
- **§V Security, Errors, Observability**: ✅ PASS. Deletion is destructive, so every path is explicit: per-deletion INFO log (file, date partition, reason, bytes deleted, remaining total — FR-007), `audit_files_deleted_total{reason}` counter (FR-008), ERROR-level log + sweep-error counter on failure with continue-and-retry semantics (FR-009), no silent drops. Files outside the audit naming pattern are ignored, never parsed or deleted (FR-010), bounding blast radius.
- **Required toolchain / Make targets**: ✅ PASS. No new tools. Validated via existing `make fmt`, `make lint`, `make test-unit`, `make test-system`, `make vulncheck`. Runtime stays Kubernetes-deployable; retention defaults ship in the existing `client-auditor` ConfigMap.

**Result: PASS — one documented deviation (system-test runtime dependency, §I), justified in Complexity Tracking.**

## Project Structure

### Documentation (this feature)

```text
specs/018-audit-retention/
├── plan.md              # This file
├── research.md          # Phase 0 output — design decisions & rationale
├── data-model.md        # Phase 1 output — entities, parsing & eviction rules
├── quickstart.md        # Phase 1 output — build/run/validate guide
├── contracts/
│   ├── retention-config.md      # Config keys, defaults, env overrides, SDK seam
│   └── observability.md         # Log fields + metric contracts for cleanup
└── tasks.md             # Phase 2 output (created by /speckit-tasks)
```

### Source Code (repository root)

```text
pkg/audit/
├── cleaner.go              # NEW: Cleaner, RetentionConfig, CurrentFileProvider, sweep logic
├── cleaner_test.go         # NEW: unit tests (TDD first)
├── writer.go               # EDIT: add CurrentFile() accessor implementing the seam
└── auditor.go              # EDIT (optional): DefaultRetentionConfig helper / doc

internal/auditor/config/
├── config.go               # EDIT: add Retention block to AppConfig + viper defaults
└── config_test.go          # EDIT: cover retention defaults + env override

cmd/client-auditor/
└── main.go                 # EDIT: construct Cleaner, Start after auditor, Stop on shutdown

deploy/kustomize/client-auditor/base/
└── configmap.yaml          # EDIT: add retention defaults block

tests/system/
├── us1_retention_age_test.go      # NEW: US1 age-based cleanup (//go:build system)
├── us2_retention_size_test.go     # NEW: US2 size-cap oldest-first (//go:build system)
└── us3_retention_safety_test.go   # NEW: US3 open-file safety, resilience, scheduling, logs/metrics
```

**Structure Decision**: Reuse the established library-first layout from 001-client-auditor.
The retention sweeper belongs in `pkg/audit` because that package already owns the audit
file naming convention (`filePrefix`, `fileExtension`, `audit-YYYYMMDD-NNNN.jsonl`) and the
`FileWriter` that holds the only live reference to the currently-open file. Co-locating the
`Cleaner` keeps all storage-layout knowledge in one place and lets the cleaner share the
clock seam pattern with the writer. The application layer (`main.go`) owns only
construction, lifecycle, and config; the transport layer is untouched (this feature adds no
HTTP surface).

## Requirement Traceability

| Req    | Component                         | Design Element                                                                 |
|--------|-----------------------------------|--------------------------------------------------------------------------------|
| FR-001 | `pkg/audit/cleaner.go`, `internal/auditor/config` | `RetentionConfig{Enabled, MaxAge, MaxTotalSize, Interval}` + viper defaults (90d / 10 GiB = 10737418240 bytes / 24h) |
| FR-002 | `pkg/audit/cleaner.go`            | Single sweep applies age pass then size pass; both limits always active        |
| FR-003 | `pkg/audit/cleaner.go`            | Age pass deletes whole files whose parsed date partition is before the cutoff   |
| FR-004 | `pkg/audit/cleaner.go`            | Size pass sorts remaining files oldest-first (date, seq) and evicts until ≤ cap |
| FR-005 | `pkg/audit/writer.go` + `CurrentFileProvider` | Sweep skips the file returned by `CurrentFile()` in every pass     |
| FR-006 | `cmd/client-auditor/main.go`, `cleaner.go` | `time.Ticker(Interval)` loop launched at startup                      |
| FR-007 | `pkg/audit/cleaner.go`            | INFO `audit.retention.deleted` log with file, date_partition, reason, bytes_deleted, remaining_bytes |
| FR-008 | `pkg/audit/cleaner.go`            | `audit_files_deleted_total{reason}` OTel counter incremented per deletion       |
| FR-009 | `pkg/audit/cleaner.go`            | `os.Remove` error → ERROR log + `audit_retention_errors_total`, continue; retry next tick |
| FR-010 | `pkg/audit/cleaner.go`            | Filename parser returns ok=false for non-matching names; they are ignored       |
| FR-011 | `pkg/audit/cleaner.go`            | Sweep runs inline in the ticker loop; overlapping ticks coalesce (no concurrency)|
| FR-012 | `internal/auditor/config`, `cmd/client-auditor/main.go` | `RetentionConfig.Enabled` (default `true`); when `false`, `main.go` never builds/starts the `Cleaner` so no sweep or deletion occurs |

## User Story Coverage

| Story | Description                              | Unit Tests (pkg/audit/cleaner_test.go)                                   | System Test (tests/system, //go:build system)        |
|-------|------------------------------------------|--------------------------------------------------------------------------|------------------------------------------------------|
| US1   | Keep storage bounded by age (P1)         | age cutoff eligibility, within-limit no-op, mixed ages, non-matching skip | `us1_retention_age_test.go`: seed dated files → sweep → assert old gone / new kept |
| US2   | Cap total storage size (P2 in issue/P1 in spec) | oldest-first eviction, stop-at-limit, already-under no-op, age+size combined | `us2_retention_size_test.go`: fill past cap → sweep → assert oldest removed until ≤ cap |
| US3   | Safe, observable, scheduled cleanup (P2) | open-file never deleted, delete failure continues, log fields present, counter increments, ticker fires, no overlap | `us3_retention_safety_test.go`: write live + sweep → open file survives; induce failure → service survives; assert log+metric |

## Observability Design

**Structured logs (zap)** — emitted by the cleaner:
- `audit.retention.deleted` (INFO): `file`, `date_partition`, `reason` (`age`|`size`), `bytes_deleted`, `remaining_bytes` — FR-007.
- `audit.retention.sweep_started` / `audit.retention.sweep_completed` (INFO): `files_scanned`, `files_deleted`, `bytes_deleted`, `remaining_bytes`, `duration_ms`.
- `audit.retention.delete_failed` (ERROR): `file`, `error` — FR-009 (continue, do not crash).
- `audit.retention.skipped_open_file` (DEBUG): `file` — FR-005 visibility.

**Metrics (OpenTelemetry)**:
- `audit_files_deleted_total` (counter, attr `reason=age|size`) — FR-008.
- `audit_bytes_deleted_total` (counter) — freed bytes per sweep.
- `audit_retention_errors_total` (counter) — failed deletions / sweep errors (FR-009).
- `audit_retention_sweep_duration_seconds` (histogram) — sweep wall time.
- `audit_storage_bytes` (gauge) — total audit bytes on disk after each sweep (SC-001/SC-002 visibility).

**Traces**: one span per sweep (`Cleaner.sweep`) with scanned/deleted attributes; deletions recorded as span events. Reuses the existing `pkg/audit` tracer/meter names.

## Security & Failure Design

- **Destructive-action containment**: only files matching `audit-YYYYMMDD-NNNN.jsonl` are ever candidates; anything else in the directory is ignored (FR-010), so an operator dropping unrelated files cannot trigger accidental deletion.
- **Open-file protection (FR-005)**: the sweep re-reads `CurrentFileProvider.CurrentFile()` each pass, so even if rotation happens between sweeps the live file is always protected. The unreachable-size edge case (cannot get under the cap because the open file must stay) deletes all it safely can, keeps the open file, logs the residual state at INFO, and returns no error (spec Edge Cases).
- **No silent failure (§V, FR-009)**: every `os.Remove` error is logged at ERROR and counted; the sweep continues to the next candidate and the loop retries on the next tick. A panic inside a sweep is recovered so the scheduler goroutine cannot take down the process.
- **Lifecycle**: `Start(ctx)` launches the goroutine; `Stop()` (or ctx cancellation / writer Close) signals the loop to exit before process shutdown so no sweep races teardown.

## Complexity Tracking

One documented deviation from a constitution principle; no added implementation complexity
requiring justification.

| Constitution principle | Deviation | Why it is the realistic runtime dependency | Simpler/standard alternative rejected because |
|------------------------|-----------|--------------------------------------------|-----------------------------------------------|
| §I Test-First Delivery — "Every user story MUST also have at least one system test that exercises the story end-to-end **with Testcontainers** using realistic runtime dependencies." | Story system tests (`tests/system/us{1,2,3}_retention_*_test.go`, `//go:build system`) use `t.TempDir()` (a real on-disk directory) instead of a Testcontainers container. | The retention cleaner is **filesystem-local**: it `os.ReadDir`s the audit output directory, parses `audit-YYYYMMDD-NNNN.jsonl` names, and `os.Remove`s whole files. Its only runtime dependency is a real POSIX filesystem with date-partitioned files — which `t.TempDir()` provides directly. The constitution's intent (end-to-end against realistic runtime dependencies) is satisfied. | A container would wrap the same local filesystem operations behind extra orchestration, adding flakiness and runtime with **zero fidelity gain** — there is no database, network service, or external broker to containerize. Testcontainers remains the standard for services with such dependencies (e.g. session-manager's Postgres). |

Simplicity choices (no justification needed):
- One ticker-driven goroutine, synchronous sweeps (no scheduler library, no work queue).
- Overlap prevention is structural (inline sweep in the loop), not a lock.
- Plain `os.ReadDir` + filename parse for ordering (no DB, no index, no mtime reliance).
- One interface seam (`CurrentFileProvider`) justified solely by the FR-005 safety invariant; one reused clock seam for deterministic tests.

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ Unit tests precede `cleaner.go`; one system test per story (filesystem-local via `t.TempDir()` — documented §I deviation, see Complexity Tracking).
- **§II Simple Design**: ✅ No new deps, no extra processes, no speculative abstraction.
- **§III Layer Boundaries**: ✅ Storage concern in `pkg/audit`; lifecycle/config in `cmd` + `internal/config`; transport untouched.
- **§IV Interface-Driven**: ✅ Single justified seam (`CurrentFileProvider`) + reused clock func.
- **§V Security/Errors/Observability**: ✅ Explicit error handling, full log/metric coverage, destructive-action containment.

**Re-check result: PASS.**
