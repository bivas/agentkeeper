# Contract: Audit retention worker

**Service**: existing `client-auditor`
**Package**: new — `internal/auditor/retention/`
**FRs**: FR-140..FR-145 | **SC**: SC-008

This is the canonical contract for the retention worker. Cross-references: `client-auditor-additions.md` §3 carries the same material in the context of the auditor's net delta; this document is the **standalone** reference for reviewers and operators.

---

## 1. Configuration

```yaml
auditor:
  output_path: /var/lib/agentkeeper/audit
  retention:
    enabled: true                          # FR-140 — default ON
    max_age_days: 90                       # FR-141 — default 90 days
    max_total_size_bytes: 10737418240      # FR-141 — default 10 GiB
    interval: 24h                          # FR-143 — daily cleanup default
```

| Key | Type | Default | Notes |
|-----|------|---------|-------|
| `enabled` | bool | `true` | Disables the worker entirely. Useful for system-test fixtures. |
| `max_age_days` | int | `90` | 0 = "delete on next tick" (advanced). Negative = invalid (refuse to start). |
| `max_total_size_bytes` | int64 | `10737418240` | 0 = no size cap. Negative = invalid. |
| `interval` | duration | `24h` | Min 1 minute. ≤0 = invalid. |

Configuration is loaded once at startup (no hot-reload). Changing values requires a service restart.

---

## 2. Algorithm

```
On each tick:
  files := list partitions in cfg.audit.output_path (oldest-first by name)

  age_cutoff := now() - cfg.retention.max_age_days
  age_evict := []
  for f in files:
    if partition_date(f) < age_cutoff:
      age_evict.append(f)

  remaining := files - age_evict
  remaining_bytes := sum(size(r) for r in remaining)

  size_evict := []
  while remaining_bytes > cfg.retention.max_total_size_bytes:
    if len(remaining) == 0:
      break    // defensive — single file > cap; log WARN
    oldest := remaining[0]
    size_evict.append(oldest)
    remaining = remaining[1:]
    remaining_bytes -= size(oldest)

  for f in age_evict:
    delete(f, reason="max_age")
  for f in size_evict:
    delete(f, reason="max_size")

  emit metric auditor_retention_total_size_bytes <- remaining_bytes
```

Per-file delete:

```
size_before := size(f)
err := os.Remove(f)
if err != nil:
  log ERROR audit-retention.delete-failed path=f err=err
  metric auditor_retention_files_failed_total{reason} += 1
  continue
log INFO audit-retention.delete reason=<reason> partition=<date> path=f bytes_deleted=size_before bytes_remaining=remaining_bytes
metric auditor_retention_files_deleted_total{reason} += 1
metric auditor_retention_bytes_deleted_total{reason} += size_before
```

---

## 3. Concurrency

- **Single goroutine** owns the loop; spawned in `cmd/client-auditor/main.go::main` after the HTTP server is registered. Cancellation via the existing root context (the worker checks `ctx.Done()` between deletes and exits cleanly on shutdown).
- **No locks** against the writer (`pkg/audit.fileSink`) or the query reader (`internal/auditor/query.FileScanEngine`). Three concurrent flows:

  | Flow | Operation | Concurrency-safety mechanism |
  |------|-----------|------------------------------|
  | Writer | `os.Open(O_APPEND)` + `Write` | Append is atomic per the auditor's existing fileSink |
  | Reader | `os.Open` + `bufio.Scanner` line-by-line | POSIX inode survives `unlink` while descriptor is open — reader continues to its EOF |
  | Worker | `os.Remove(path)` | `unlink` is the only mutation; existing readers/writers are safe |

  The writer's existing fileSink does NOT hold the file open across appends (it opens, writes, closes per batch). Even the worst-case race — worker unlinks between two writer appends — results in: the next writer append re-creates the file with the same name; the just-deleted partition's events are gone (which is the intent). Acceptable.

---

## 4. Edge cases

| Edge case | Behaviour |
|-----------|-----------|
| **Audit volume exceeds cap mid-day** (Edge Case "Retention pressure during incident") | Worker runs at `interval`. Between ticks, total bytes can transiently exceed the cap. SC-008 allows ≤ 1 partition file's worth of overrun for ≤ 1 cleanup interval. |
| **Single file > size cap** | Defensive WARN; the loop breaks (would otherwise loop forever). Single partitions exceeding 10 GB at persona-A volume are not expected (≤200 K events/day × 600 B ≈ 120 MB/day). |
| **Retention worker fails to delete** (FR-145) | Log ERROR, increment `auditor_retention_files_failed_total`, continue. Next tick re-attempts. |
| **`enabled: false`** | Worker is not spawned at all; metrics report 0; no log lines from the worker. |
| **`max_age_days: 0`** | All partitions older than `now()` (i.e. all closed-out partitions) are evicted on the next tick. |
| **`max_total_size_bytes: 0`** | Size eviction is skipped; only age eviction runs. |
| **`interval`: 1 minute** | Permissible; the loop runs every minute. Resource cost is negligible at persona-A volume (a directory listing + size sum). |
| **Disk full when worker tries to log** | Log lines are dropped silently by the OS; the worker continues. The next tick will likely succeed (after `os.Remove` frees space). Pathological case — operationally avoid. |
| **Clock skew on the host** | Partition date is from filename (UTC); host clock skew of a few minutes does not affect age eviction at day granularity. |
| **Partition file with non-conforming name** | Worker skips it (does not attempt to compute age). Log INFO `audit-retention.skip-unknown` once on first sight; do NOT spam every tick. |

---

## 5. Metrics + Logs

### 5.1 Metrics

| Metric | Type | Labels | Cardinality |
|--------|------|--------|-------------|
| `auditor_retention_files_deleted_total` | Counter | `reason ∈ {max_age, max_size}` | 2 |
| `auditor_retention_bytes_deleted_total` | Counter | `reason ∈ {max_age, max_size}` | 2 |
| `auditor_retention_files_failed_total` | Counter | `reason` (free-form) | bounded |
| `auditor_retention_runs_total` | Counter | (none) | 1 |
| `auditor_retention_run_duration_seconds` | Histogram | (none) | 1 |
| `auditor_retention_total_size_bytes` | Gauge | (none) | 1 |

### 5.2 Log lines

```
INFO  audit-retention.start
      cadence=24h max_age_days=90 max_total_size_bytes=10737418240

INFO  audit-retention.tick.summary
      duration_ms=N files_evicted_age=N files_evicted_size=N
      bytes_evicted_age=N bytes_evicted_size=N total_size_bytes=N

INFO  audit-retention.delete
      reason=max_age|max_size partition=YYYY-MM-DD
      path=/var/lib/agentkeeper/audit/2026-01-01.jsonl
      bytes_deleted=N bytes_remaining=N

ERROR audit-retention.delete-failed
      path=... err="..."

WARN  audit-retention.cap-exceeded-after-eviction
      total_size_bytes=N max=N

INFO  audit-retention.skip-unknown
      path=... (logged once per file lifetime)
```

All structured; each line carries `service=client-auditor` and `component=retention`.

### 5.3 Health surface

The auditor's existing `/healthz` continues to return 200 even if a tick fails to delete a file. `/readyz` returns 200 if at least one tick has run (the worker registers a "ready" signal on first complete tick). Catastrophic config errors (negative cap, etc.) cause `main.go` to refuse to start.

---

## 6. Tests

| Test | Layer | Catches |
|------|-------|---------|
| `internal/auditor/retention/algorithm_test.go` | Unit (pure functions over a fixture FS-listing) | Age + size eviction set computation; both-cap interaction; single-file > cap path |
| `internal/auditor/retention/worker_test.go` | Unit (real tmpdir + small synthetic fixtures) | Single-tick end-to-end; metrics increment; failure-on-unlink continuation |
| `tests/system/operator_dashboard/us6_retention_test.go` | System | 120-day fixture + 12 GB total → after one tick: ≤90 days and ≤10 GB; SC-008 |

---

## 7. Operator runbook

| Symptom | Diagnosis | Action |
|---------|-----------|--------|
| Total size growing past cap | Worker disabled OR ticks failing | Check `auditor_retention_runs_total` (zero → disabled or first-tick failed); check `auditor_retention_files_failed_total` (>0 → permission or disk error). |
| Events older than 90 days still queryable | Worker disabled OR most-recent tick incomplete | Check `auditor_retention_files_deleted_total{reason="max_age"}` over time. |
| Worker crashing | Misconfiguration | Check startup logs — invalid `max_age_days` / `max_total_size_bytes` / `interval` cause refuse-to-start. |
| Need ad-hoc retention pass | (no API) | Restart the auditor with shorter `interval`, then revert. (FR-143 — interval is configurable; no manual-trigger API in v1.) |
