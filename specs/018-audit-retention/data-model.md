# Phase 1 Data Model: Audit-Log Retention & Cleanup

**Feature**: 018-audit-retention | **Date**: 2026-06-21

This feature adds no persistent schema. The "entities" are in-memory value types plus the
existing on-disk file layout (reused unchanged). Field names below are the proposed Go
shapes; exact names are finalized during implementation.

---

## Entity: Audit File (existing layout, reused)

A date-partitioned, append-only JSON Lines file produced by `FileWriter`.

| Property        | Source                          | Notes                                            |
|-----------------|---------------------------------|--------------------------------------------------|
| `name`          | filename                        | `audit-YYYYMMDD-NNNN.jsonl` (`filePrefix`+date+`-`+seq+`.jsonl`) |
| `datePartition` | parsed from name (`YYYYMMDD`)   | `time.Time` at `00:00:00 UTC` of that day        |
| `sequence`      | parsed from name (`NNNN`)       | integer; tiebreaker within a date for ordering   |
| `sizeBytes`     | `DirEntry.Info().Size()`        | on-disk size; summed for total-usage computation |
| `path`          | `filepath.Join(dir, name)`      | absolute path used for `os.Remove`               |

**Parsing rule (FR-010)**: a directory entry is an Audit File **iff** its name matches
`audit-<exactly 8 digits>-<one or more digits>.jsonl` *and* the 8 digits parse as a valid
calendar date. Directories and any non-matching entry are ignored (never sized, never
deleted).

**Ordering rule (FR-004, Assumptions)**: ascending by `(datePartition, sequence)`. This — not
filesystem mtime — defines "oldest". Oldest = smallest date, then smallest sequence.

---

## Entity: Retention Policy (configuration value type)

Proposed `audit.RetentionConfig`:

| Field          | Type            | Default        | Requirement | Meaning                                            |
|----------------|-----------------|----------------|-------------|----------------------------------------------------|
| `Enabled`      | `bool`          | `true`         | FR-001/-012 | Master switch for the background sweeper            |
| `MaxAge`       | `time.Duration` | `2160h` (90d)  | FR-001/-003 | Files whose date partition is older are age-eligible|
| `MaxTotalSize` | `int64`         | `10 GiB` (`10 << 30` = 10737418240) | FR-001/-004 | Hard ceiling on total audit bytes on disk |
| `Interval`     | `time.Duration` | `24h`          | FR-001/-006 | Cadence between sweeps                              |

**Validation / normalization**:
- `Enabled == false` ⇒ master switch off: the `Cleaner` is never started, no sweep runs, and
  no file is deleted (FR-012). The remaining fields are ignored while disabled.
- `MaxAge <= 0`, `MaxTotalSize <= 0`, or `Interval <= 0` ⇒ substitute the documented default
  for that field (spec Edge Case: "both limits disabled or unset ⇒ defaults apply"). The
  policy is never silently no-op'd while `Enabled` is true.
- Both limits are always active simultaneously; whichever is reached first triggers deletion
  (FR-002).

---

## Entity: Cleaner (runtime component)

Proposed `audit.Cleaner` — the scheduled sweeper.

| Collaborator       | Type / seam                       | Purpose                                              |
|--------------------|-----------------------------------|------------------------------------------------------|
| `dir`              | `string`                          | The auditor `output_dir` to scan                     |
| `cfg`              | `RetentionConfig`                 | Policy in effect                                      |
| `protected`        | `CurrentFileProvider` (seam)      | Live base name of the open file — never deleted (FR-005) |
| `now`              | `func() time.Time` (clock seam)   | UTC clock; injectable for deterministic age tests    |
| `logger`           | `*zap.Logger`                     | Structured deletion/sweep logs (FR-007/-009)         |
| metrics            | OTel counters/gauge/histogram     | FR-008 + observability design (see contracts)        |
| `stop`             | `chan struct{}`                   | Stops the scheduler goroutine on shutdown            |

**Behavior (lifecycle + one sweep)**:

- `Start(ctx)`: launches one goroutine running a `time.Ticker(Interval)` loop; each tick
  calls `sweep(ctx)` inline (runs never overlap — FR-011). A `recover()` guards the loop so a
  panic in a sweep cannot crash the process.
- `Stop()`: closes `stop`; the loop returns. Also returns on `ctx` cancellation.
- `sweep(ctx)` (idempotent, side-effecting):
  1. `protectedName := protected.CurrentFile()`.
  2. List `dir`; parse matching files into `[]auditFile` (skip non-matching — FR-010);
     compute `total = Σ sizeBytes`.
  3. **Age pass (FR-003)**: `cutoff = now() - MaxAge`. For each file with
     `datePartition < cutoff` and `name != protectedName`: delete, `reason=age`, subtract its
     size from `total`.
  4. **Size pass (FR-004)**: if `total > MaxTotalSize`, sort the remaining (not-yet-deleted,
     non-protected) files oldest-first and delete until `total ≤ MaxTotalSize` or no safe
     candidates remain; each deletion `reason=size`.
  5. For every deletion: `os.Remove(path)`; on success emit INFO log + increment
     `audit_files_deleted_total{reason}` and `audit_bytes_deleted_total`; on error emit ERROR
     log + increment `audit_retention_errors_total` and continue (FR-009).
  6. After both passes: record `audit_storage_bytes` gauge = residual total; emit
     `audit.retention.sweep_completed`.

**State transitions**: a file is either *retained*, *deleted(age)*, or *deleted(size)* per
sweep. The protected (open) file is always *retained*. A delete failure leaves the file
*retained* and it is re-evaluated on the next sweep (FR-009).

---

## Cross-Entity Invariants

1. **Open-file durability (FR-005, SC-003)**: `protected.CurrentFile()` is excluded from
   deletion in *every* pass, re-read each sweep so rotation between sweeps stays correct.
2. **Whole-file granularity (Assumptions)**: deletion only ever calls `os.Remove` on a whole
   matching file; no truncation or partial rewrite.
3. **Bounded blast radius (FR-010)**: only files matching the audit naming/date pattern are
   candidates; everything else in `dir` is inert to this mechanism.
4. **Convergence (SC-001/SC-002)**: after a sweep, no retained file is older than `MaxAge`
   (except the protected file) and `total ≤ MaxTotalSize` unless the protected file or an
   undeleteable file alone exceeds it (logged, not errored).
5. **No silent failure (§V, FR-009)**: every deletion error is logged + counted; the sweeper
   never crashes the service and retries on the next tick.
