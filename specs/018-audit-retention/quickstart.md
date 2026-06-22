# Quickstart: Audit-Log Retention & Cleanup

**Feature**: 018-audit-retention | **Audience**: developers validating this feature

This is a run/validation guide. Implementation details live in `plan.md`, `data-model.md`,
and `contracts/`. Tasks live in `tasks.md`.

---

## Prerequisites

- Go 1.26+ (per `go.mod`), repo toolchain bootstrapped via `make tools`.
- Work from the repo root of the `018-audit-retention` worktree.
- No new external dependencies are introduced.

---

## Build

```bash
make build-auditor      # compiles cmd/client-auditor
```

---

## Configure retention

Add a `retention` block to the auditor config (see `contracts/retention-config.md`):

```yaml
retention:
  enabled: true
  max_age: 2160h          # 90 days
  max_total_size: 10737418240   # 10 GiB
  interval: 24h
```

Or override per-process via env:

```bash
export AGENTKEEPER_RETENTION_MAX_AGE=168h          # 7 days
export AGENTKEEPER_RETENTION_MAX_TOTAL_SIZE=104857600   # 100 MiB
export AGENTKEEPER_RETENTION_INTERVAL=1h
```

---

## Run the unit tests (TDD inner loop)

```bash
# Fast, deterministic — uses an injected clock + temp dirs, no sleeps.
go test -race -run TestCleaner ./pkg/audit/...
```

Expected: all `TestCleaner_*` cases pass (age eligibility, oldest-first eviction,
open-file skip, non-matching skip, failure-continues, scheduling/stop).

---

## Run the system tests (per user story)

```bash
make test-system        # runs //go:build system suite (includes the 3 retention stories)
# or target just the retention stories during development:
go test -race -tags=system -run TestUS._Retention ./tests/system/...
```

---

## Manual validation scenarios

### US1 — age-based cleanup (FR-003, SC-001)

1. Create files spanning dates, e.g. `audit-20250101-0001.jsonl` … `audit-<today>-0001.jsonl`.
2. Run with `max_age=720h` (30 days).
3. **Expect**: files with a date partition older than 30 days are deleted; newer ones remain.
   Each deletion logs `audit.retention.deleted` with `reason=age`.

### US2 — size cap, oldest-first (FR-004, SC-002)

1. Fill the directory beyond `max_total_size` with several dated files.
2. Run a sweep.
3. **Expect**: the oldest files (by `date`, then `sequence`) are removed first until total
   usage ≤ cap; deletions log `reason=size`; `audit_storage_bytes` reflects the new total.

### US3 — safety, resilience, observability (FR-005/-007/-008/-009/-011, SC-003/-004/-005)

1. Start the auditor writing actively; run cleanup concurrently.
   - **Expect**: the currently-open file (`Health().currentFile`) is never deleted.
2. Make a candidate file undeleteable (e.g. remove write perm on the dir in a controlled
   test) and run a sweep.
   - **Expect**: `audit.retention.delete_failed` (ERROR) is logged, `audit_retention_errors_total`
     increments, the service keeps running, and the next sweep retries.
3. Configure a short `interval` and let time pass.
   - **Expect**: sweeps fire automatically at the cadence and never overlap.

---

## Validation gates (must pass before "done")

```bash
make fmt
make lint
make test-unit
make test-system
make vulncheck
```

All gates green ⇒ feature complete per constitution §Delivery Workflow & Quality Gates.
