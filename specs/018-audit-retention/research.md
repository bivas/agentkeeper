# Phase 0 Research: Audit-Log Retention & Cleanup

**Feature**: 018-audit-retention | **Date**: 2026-06-21

The spec contained no `[NEEDS CLARIFICATION]` markers — defaults and edge-case behavior
are pinned in spec §Requirements, §Edge Cases, and §Assumptions. This document records the
design decisions that shape the implementation, each with rationale and rejected
alternatives.

---

## D1. Where the cleaner lives

- **Decision**: Implement the `Cleaner` in `pkg/audit` (new `cleaner.go`), next to
  `FileWriter`.
- **Rationale**: `pkg/audit` already owns the file-naming convention
  (`filePrefix = "audit-"`, `fileExtension = ".jsonl"`, `audit-YYYYMMDD-NNNN.jsonl`) and the
  `FileWriter` that holds the only live reference to the currently-open file. Co-locating
  keeps all storage-layout knowledge (parsing, ordering, the protected-file invariant) in a
  single package and lets the cleaner reuse the writer's clock-injection pattern.
- **Alternatives considered**:
  - *`internal/auditor/cleaner`*: rejected — would duplicate the filename-parsing constants
    and need an exported accessor anyway; splits storage knowledge across packages.
  - *Fold cleanup into `FileWriter`*: rejected — mixes a background scheduler into the
    write-path object (violates §II/§III focus); the cleaner is independently testable as
    its own type.

## D2. Determining the currently-open file (FR-005 safety seam)

- **Decision**: Introduce one narrow exported interface,
  `CurrentFileProvider { CurrentFile() string }`, implemented by `FileWriter` via a new
  mutex-guarded `CurrentFile()` accessor returning the base name. The cleaner re-reads it at
  the start of every sweep.
- **Rationale**: The "never delete the open file" invariant requires a *live* reference the
  writer alone owns; re-reading each sweep keeps it correct across rotations. A dedicated
  narrow method is cleaner than passing the whole `HealthStatus` and is the single seam
  §IV permits.
- **Alternatives considered**:
  - *Reuse `Auditor.Health().CurrentFile`*: works but couples the cleaner to the broad
    `Auditor` interface and a heavier struct; the narrow seam is preferred.
  - *Add `CurrentFile()` to the `Auditor` interface*: rejected — broadens the contract for
    `HTTPSink`/`MultiAuditor` that have no such concept.
  - *Compare modification times / skip the newest file*: rejected — racy and wrong if no
    write has happened yet on a freshly rotated file.

## D3. Scheduling & overlap prevention (FR-006, FR-011)

- **Decision**: A single goroutine runs `for { select { case <-stop: return; case <-ticker.C:
  c.sweep(ctx) } }` with `time.NewTicker(Interval)`. Sweeps run inline, so a tick that
  arrives mid-sweep is coalesced by the ticker and cannot start a concurrent run.
- **Rationale**: Simplest possible design that satisfies "runs do not overlap" without a
  lock, channel buffer, or scheduler dependency. `time.Ticker` drops ticks when the receiver
  is busy — exactly the desired no-overlap semantics.
- **Alternatives considered**:
  - *`time.AfterFunc` re-arming*: more code, same effect.
  - *External cron / k8s CronJob*: rejected — the spec wants an in-process background
    goroutine on `client-auditor`, and a CronJob couldn't honor the open-file invariant.
  - *Mutex/`atomic` "running" guard with a sub-second ticker*: rejected — unnecessary; inline
    execution already serializes.

## D4. "Oldest-first" ordering (FR-004, Assumptions)

- **Decision**: Order by parsed `(datePartition, sequence)` ascending, **not** filesystem
  mtime. The filename `audit-YYYYMMDD-NNNN.jsonl` is the source of truth.
- **Rationale**: Spec Assumptions explicitly state oldest-first is determined by date
  partition and sequence within a date. Filenames are stable across copies/restores; mtime
  is not.
- **Alternatives considered**: *`os.Stat` ModTime ordering* — rejected per spec; brittle
  under volume restore or `cp -p`.

## D5. Age-eligibility rule (FR-003)

- **Decision**: Compute `cutoff = now() - MaxAge`. A file with partition date `d` (parsed at
  `00:00:00 UTC`) is age-eligible when `d` is strictly before `cutoff`. `now()` comes from an
  injectable clock (`func() time.Time`, UTC) mirroring `FileWriter.nowFunc`.
- **Rationale**: Conservative — a file is only deleted once its whole day is past the age
  window, so events newer than the limit are never removed prematurely. Clock injection makes
  age tests deterministic without sleeping.
- **Alternatives considered**:
  - *End-of-day comparison (`d + 24h < cutoff`)*: even more conservative; deferred as
    unnecessary precision — the day-granularity rule matches the date-partition model and the
    spec's "date partition older than the maximum age" wording.
  - *Per-event timestamp inspection*: rejected — violates whole-file granularity (spec
    Assumptions) and is far costlier.

## D6. Size computation & the unreachable-cap edge case (FR-004, Edge Cases)

- **Decision**: Sum on-disk sizes via `os.ReadDir`/`DirEntry.Info().Size()` of matching files
  for the running total. During the size pass, evict oldest-first among non-protected files
  until total ≤ cap **or** no further safe deletions remain. If the open file alone (or
  residual undeleteable files) keeps usage above the cap, delete everything safe, keep the
  open file, log the residual state at INFO, and return success (no error).
- **Rationale**: Directly matches spec Edge Case "size limit so low that deleting all
  eligible files still cannot reach it." Never sacrifices the durability invariant (open
  file) for the size target.
- **Alternatives considered**: *Truncating/partial-deleting the open file* — rejected; spec
  scopes deletion to whole-file granularity and forbids touching the open file.

## D7. Non-matching files (FR-010)

- **Decision**: A filename parser returns `(date, seq, ok)`; `ok=false` for any name not
  matching `audit-<8 digits>-<digits>.jsonl`. Non-matching entries (and subdirectories) are
  skipped entirely — never sized, never deleted.
- **Rationale**: Bounds the destructive blast radius to files this mechanism created.
- **Alternatives considered**: *Glob-only filtering* — insufficient; an exact parse also
  yields the date/seq needed for ordering and age checks in one step.

## D8. Configuration surface (FR-001)

- **Decision**: New `audit.RetentionConfig{ Enabled bool; MaxAge time.Duration; MaxTotalSize
  int64; Interval time.Duration }` with defaults `MaxAge=2160h` (90d),
  `MaxTotalSize=10 GiB` (`10 << 30` = 10737418240 bytes), `Interval=24h`. Surfaced under a
  `retention:` block in `internal/auditor/config.AppConfig`
  with viper defaults + `AGENTKEEPER_RETENTION_*` env overrides, and added to the
  `client-auditor` ConfigMap. `Enabled` defaults to **true** so the guardrail is on by
  default (matching the spec's "defaults apply" intent); operators can disable it.
- **Rationale**: Mirrors the existing `audit.Config`/viper pattern in
  `internal/auditor/config`. Keeping retention as its own struct keeps the writer config
  cohesive and the seam testable.
- **Alternatives considered**:
  - *Embed fields in `audit.Config`*: rejected — bloats the writer config with scheduler
    concerns; separate struct reads better and isolates change.
  - *`Enabled` default false*: rejected — leaves unbounded growth (the core risk) on by
    default; spec frames retention as the safe default.

## D9. Lifecycle wiring (FR-006)

- **Decision**: In `cmd/client-auditor/main.go`, after `audit.NewFileAuditor(...)`, when
  `cfg.Retention.Enabled` is true, build the cleaner with the file auditor as the
  `CurrentFileProvider` (type-assert the returned `Auditor` to the exported
  `CurrentFileProvider`), call `cleaner.Start(ctx)`, and `cleaner.Stop()` during graceful
  shutdown before `auditor.Close`.
- **Rationale**: Application layer owns lifecycle; keeps the cleaner decoupled from the HTTP
  server. Type assertion is localized to `main.go`.
- **Alternatives considered**: *Have `FileWriter` own/Start the cleaner inside `NewFileAuditor`*
  — rejected; couples scheduler lifecycle to construction and hides it from the app layer's
  shutdown ordering.

## D10. Testing strategy (§I)

- **Decision**: Unit tests in `pkg/audit/cleaner_test.go` drive every rule with an injected
  clock and a fake `CurrentFileProvider` over `t.TempDir()` fixtures (no sleeps). One
  `//go:build system` test per user story under `tests/system/` exercises the story
  end-to-end against a real on-disk layout, following the existing `us1_library_test.go`
  pattern (`readAuditFiles`/`readAllLines` helpers).
- **Rationale**: Deterministic, fast unit coverage of branching logic; system tests prove
  the story-level behavior the spec's Independent Tests describe. Satisfies constitution
  §I (unit-before-impl + one system test per story).
- **Alternatives considered**: *Real `time.Sleep`-based scheduling tests* — rejected; flaky
  and slow. Scheduling is verified by injecting a short interval and asserting at least one
  sweep ran, plus a unit test that the loop exits on `Stop()`.
