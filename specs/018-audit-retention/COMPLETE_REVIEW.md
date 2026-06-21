# Complete Review: Audit-Log Retention & Cleanup (018-audit-retention)

**Worktree:** `/Users/eliran.bivas/projects/personal/agentkeeper--018-audit-retention`
**Branch:** `018-audit-retention`
**Review Date:** 2026-06-21
**Status:** PASS-WITH-CAVEATS

---

## Part A — Per-Phase Implementation Summary

| Phase | Description | Verdict | Commit Hash |
|-------|-------------|:-------:|-------------|
| 1 | Setup (Shared Types) | PASS | `38052e4` |
| 2 | Foundational (Blocking Prerequisites) | PASS | `0d0c7fe` |
| 3 | US1 — Age-based cleanup | PASS | `38e53ca` |
| 4 | US2 — Size-cap oldest-first | PASS | `7cd9b56` |
| 5 | US3 — Safety/observability/scheduling | PASS | `4ccb940` |
| 6 | Polish & Cross-Cutting Concerns | PASS | `6608abc` |

### Phase 1: Setup (Shared Types)
- **Files:** `pkg/audit/cleaner.go` (new), `specs/018-audit-retention/tasks.md`
- **Deliverables:** `RetentionConfig` struct, `DefaultRetentionConfig()`, `Validate()`, `CurrentFileProvider` interface
- **Gate:** `make build` → PASS

### Phase 2: Foundational (Blocking Prerequisites)
- **Files:** `pkg/audit/writer.go`, `pkg/audit/writer_test.go`, `pkg/audit/cleaner.go`, `pkg/audit/cleaner_test.go` (new), `internal/auditor/config/config.go`, `internal/auditor/config/config_test.go`
- **Deliverables:** `FileWriter.CurrentFile()` with mutex guard + compile-time assertion; `parseAuditFile()` parser; `listAuditFiles()` directory scan; `Cleaner` struct; OTel instruments; delete-and-observe helper; `AppConfig.Retention` field with viper defaults and env overrides
- **Gates:** `make build` PASS; `TestFileWriter_CurrentFile` PASS; `TestParseAuditFile` (9 subtests) PASS; `TestDeleteAndObserve` (3 subtests) PASS; `internal/auditor/config` (7 tests) PASS

### Phase 3: User Story 1 — Age-based Cleanup
- **Files:** `pkg/audit/cleaner_test.go`, `pkg/audit/cleaner.go`, `pkg/audit/cleaner_testinject.go` (new), `tests/system/us1_retention_age_test.go` (new)
- **Deliverables:** Age pass in `Cleaner.sweep`; `nowFunc` clock injection; 4 `TestAgePass_*` unit tests; system test `TestUS1_RetentionAge`
- **TDD:** Tests written first, confirmed failing before age pass implementation
- **Gates:** `make build` PASS; `TestAgePass` (4/4) PASS; `TestUS1_RetentionAge` PASS

### Phase 4: User Story 2 — Size-cap Oldest-first
- **Files:** `pkg/audit/cleaner.go`, `pkg/audit/cleaner_test.go`, `tests/system/us2_retention_size_test.go` (new)
- **Deliverables:** Size pass in `Cleaner.sweep` (sort by date+seq, evict oldest-first, cap_unreachable log); 4 `TestSizePass_*` unit tests; system test `TestUS2_RetentionSize`
- **TDD:** Tests written first, confirmed failing before size pass implementation
- **Gates:** `make build` PASS; `TestSizePass` (4/4) PASS; `TestUS2_RetentionSize` PASS

### Phase 5: User Story 3 — Safety/Observability/Scheduling
- **Files:** `pkg/audit/cleaner.go`, `pkg/audit/cleaner_test.go`, `pkg/audit/cleaner_testinject.go`, `cmd/client-auditor/main.go`, `tests/system/us3_retention_safety_test.go` (new)
- **Deliverables:** `Start/Stop` ticker loop with inline sweep; `recover()` panic guard; sweep_started/completed logs; histogram + gauge metrics; main.go wiring (start after auditor, stop before Close, guarded by `Enabled`); 5 scheduling unit tests; system test `TestUS3_RetentionSafety`
- **Gates:** `make build` PASS; `TestScheduling` (5/5) PASS; `TestUS3_RetentionSafety` (4 subtests) PASS

### Phase 6: Polish & Cross-Cutting
- **Files:** `deploy/kustomize/client-auditor/base/configmap.yaml`, `docs/retention.md` (new), `pkg/audit/cleaner_test.go`, `pkg/audit/cleaner_testinject.go`, `tests/system/*.go` (lint fixes)
- **Deliverables:** Retention defaults in K8s ConfigMap; `docs/retention.md` runbook; lint fixes (9 issues)
- **Gates:** `make fmt` PASS; `make lint` (0 issues) PASS; `make test-unit` PASS; retention system tests PASS (Docker-heavy suite timed out on full run — caveat, retention tests individually PASS)

---

## Part B — Complete Review Validation Results

**Validator model:** claude-opus-4-8-thinking-xhigh  
**Scope:** Read-only post-implementation review

### Gate Outcomes

| Gate | Result | Notes |
|------|:------:|-------|
| `make build` | ✅ PASS | All 5 binaries built, exit 0 |
| `make test-unit` | ✅ PASS | All packages green |
| `pkg/audit` retention unit tests | ✅ PASS | 30+ test cases pass |
| `TestUS1_RetentionAge` | ✅ PASS | Age-based cleanup end-to-end |
| `TestUS2_RetentionSize` | ✅ PASS | Size-cap end-to-end |
| `TestUS3_RetentionSafety` | ✅ PASS | All 4 subtests pass |
| `make lint` | ✅ PASS | golangci-lint: 0 issues |
| Format check (`gofmt -s -l`) | ✅ PASS | 0 files to reformat |
| Full system test suite | ⚠️ CAVEAT | Times out due to Testcontainers (Docker-heavy) tests unrelated to retention; retention tests isolated pass |

---

## Part C — Completion Analysis

### User Story Coverage

| User Story | Status | Evidence |
|-----------|:------:|----------|
| **US1** Keep audit storage bounded by age (P1) | ✅ Done | `TestAgePass_*` (4 unit tests), `TestUS1_RetentionAge` (system test), FR-001/003 implemented |
| **US2** Cap total audit storage size (P1) | ✅ Done | `TestSizePass_*` (4 unit tests), `TestUS2_RetentionSize` (system test), FR-001/002/004 implemented |
| **US3** Run cleanup safely and observably on a schedule (P2) | ✅ Done | `TestScheduling_*` (5 unit tests), `TestUS3_RetentionSafety` (4-subtest system test), FR-005/006/007/008/009/011/012 implemented |

### Functional Requirements Coverage

| FR | Description | Status | Evidence |
|----|-------------|:------:|----------|
| FR-001 | Configurable age/size/interval defaults | ✅ Done | `RetentionConfig` in `cleaner.go`; viper defaults in `config.go` (90d/10GiB/24h/enabled); `TestLoad_RetentionDefaults` |
| FR-002 | Both limits active simultaneously, first-to-trigger | ✅ Done | Age pass then size pass on remainder in `sweep()` (`cleaner.go`); `TestSizePass_AgeThenSizeCombinedSweep` |
| FR-003 | Delete files older than max age | ✅ Done | Age pass with `cutoff = now-MaxAge`, `f.date.Before(cutoff)` in `cleaner.go`; `TestAgePass_OldFilesDeletedWithReasonAge`, `TestUS1_RetentionAge` |
| FR-004 | Size cap, oldest-first deletion | ✅ Done | Sort by (date, seq), evict until `≤ cap` in `cleaner.go`; `TestSizePass_OldestFirstEvictionUntilUnderCap`, `TestUS2_RetentionSize` |
| FR-005 | Never delete the open file | ✅ Done | `deleteAndObserve` checks `protected.CurrentFile()` per-file; `TestAgePass_ProtectedFileNeverDeletedEvenIfOld`; US3 "open file survives" |
| FR-006 | Run automatically on configured interval | ✅ Done | `time.Ticker(Interval)` loop in `Start(ctx)` (`cleaner.go`); `TestScheduling_StartRunsAtLeastOneSweep`; US3 "short interval triggers sweep" |
| FR-007 | INFO log per deletion with 5 required fields | ✅ Done | `audit.retention.deleted` with file, date_partition, reason, bytes_deleted, remaining_bytes in `deleteAndObserve`; `TestDeleteAndObserve`; US3 log fields test |
| FR-008 | Increment deletion counter metric per file | ✅ Done | `audit_files_deleted_total{reason}` in `deleteAndObserve`; counter assertions in unit and system tests |
| FR-009 | Cleanup failure must not crash auditor | ✅ Done | `os.Remove` err → ERROR log + `audit_retention_errors_total` + continue; `recover()` guard in `Start` loop; `TestScheduling_PanicRecoveredLoopSurvives`; US3 "failure resilience" |
| FR-010 | Ignore non-matching files | ✅ Done | `parseAuditFile` enforces prefix/suffix/date/seq format; `TestParseAuditFile` (9 cases including rejects) |
| FR-011 | Non-overlapping runs | ✅ Done | Single goroutine, inline (blocking) sweep in ticker loop; `TestScheduling_NoOverlappingSweeps` (maxActive==1 assertion) |
| FR-012 | Master enable/disable toggle, default enabled | ✅ Done (with caveat) | `Enabled=true` default in `config.go`; `main.go` builds/starts cleaner only when enabled; config tests cover enabled=false; *no automated behavioral end-to-end test for disabled path* |

### Success Criteria Coverage

| SC | Description | Status | Evidence |
|----|-------------|:------:|----------|
| SC-001 | Old files removed automatically, total age never materially exceeds limit | ✅ Done | `TestUS1_RetentionAge` (age-based cleanup end-to-end), `TestAgePass_*` |
| SC-002 | Total storage stays at/below size limit after each sweep | ✅ Done | `TestUS2_RetentionSize` (size-cap end-to-end), `TestSizePass_*` |
| SC-003 | Currently-open file never deleted, verified while active | ✅ Done | `TestUS3_RetentionSafety` ("open file survives active writes") |
| SC-004 | Failed deletion never crashes auditor; cleanup retries on schedule | ✅ Done | `TestUS3_RetentionSafety` ("delete failure retried"), `TestScheduling_PanicRecoveredLoopSurvives` |
| SC-005 | Every deletion produces required log fields and increments counter | ✅ Done | `TestUS3_RetentionSafety` ("all 5 log fields and counter"), `TestDeleteAndObserve` |

---

## Part D — Gaps and Suggested Fixes

### Gap Analysis

| # | Severity | FR/Contract | Description | Suggested Fix |
|---|----------|-------------|-------------|---------------|
| G1 | **Major** | Plan contract | `cleaner_testinject.go` exports test-only seams (`RunRetentionSweep`, `SetRetentionNowFunc`, `SetRetentionSweepHook`) as public production API of `pkg/audit` — a shared package imported by session-manager and secret-broker. The original contract (`retention-config.md §2`) specified these as **unexported** test seams. `SetRetentionSweepHook` in particular allows replacing entire sweep behavior at runtime. | Rename `pkg/audit/cleaner_testinject.go` → `pkg/audit/export_test.go` (same package, `_test.go` suffix). The seams become test-only and never shipped in production binary. System tests will still work because they use `//go:build system` and can import from `_test.go` export files. |
| G2 | **Minor** | Plan, contracts/observability.md §3 | OTel tracing is specified in `plan.md` and `contracts/observability.md` ("one span per sweep `Cleaner.sweep`, deletions recorded as span events") but not implemented. This is not an FR, so it doesn't block the spec. | Either add a span in `sweep()` wrapping the age and size passes, or explicitly update the plan/contracts to mark tracing as out-of-scope/deferred. |
| G3 | **Minor** | FR-012 | The "disabled ⇒ no sweeper started, no sweep, no deletion" path has only config-level test coverage (`TestLoad_RetentionEnvOverrides` checks `Enabled=false` is parsed) and a trivial `if cfg.Retention.Enabled` guard, but no automated behavioral test asserting that, when disabled, no files are deleted and no ticker runs. | Add a unit or integration test: create a `Cleaner` with `Enabled=false` (or test `main.go` wiring path), verify `Start` is never called and no sweep runs. |
| G4 | **Minor** | Plan §Performance | Up to 3 `os.ReadDir` calls per size-triggering sweep (one pre-scan + age-pass scan + size-pass re-scan). Negligible at daily cadence but slightly wasteful. | Collapse pre-scan into the single `listAuditFiles` call in `sweep()`; thread the result through from age pass to size pass. |
| G5 | **Cosmetic** | contracts/observability.md | `cap_unreachable` log entry emits `protected_file` field name (`cleaner.go`), but the observability contract specifies `open_file`. | Change the zap field key from `"protected_file"` to `"open_file"` in the `cap_unreachable` log call. |
| G6 | **Cosmetic** | Process | TDD compliance (tests failing before implementation) cannot be verified from git history — tests and implementation are co-committed per phase. | Process note only; no code change needed. Consider separate "write failing tests" and "implement to green" commits in future features. |

### Detailed Suggested Fix for G1 (Major)

The fix for Gap G1 is straightforward:

```bash
# In the worktree
mv pkg/audit/cleaner_testinject.go pkg/audit/export_test.go
```

The file must keep its `package audit` declaration (not `package audit_test`). The system tests in `tests/system/` that call these functions will continue to work because `_test.go` files in the same package are accessible to tests in the same module with the right build tags.

If the system tests use `package audit_test` (external test package), then the export file must also be `package audit_test` — check the system tests' package declaration. If they use the internal package directly, the internal export approach works.

---

## Part E — Consolidated Action Items

### Priority Checklist

- [ ] **[P0 — Pre-merge, 10 min]** Fix Gap G1: rename `pkg/audit/cleaner_testinject.go` → `pkg/audit/export_test.go` to stop exporting test seams as production API. Verify `make build && make test-unit && go test -tags=system ./tests/system/... -run 'TestUS[123]_Retention' -timeout 60s` still passes.
- [ ] **[P1 — Nice-to-have, 1h]** Fix Gap G5: change `"protected_file"` → `"open_file"` in the `cap_unreachable` log call in `cleaner.go` to match `contracts/observability.md`.
- [ ] **[P1 — Nice-to-have, 30 min]** Fix Gap G3: add a small test asserting that when `Retention.Enabled=false`, the cleaner is never started and no files are deleted.
- [ ] **[P2 — Deferred]** Decide on Gap G2 (tracing): either implement one span per sweep with deletion events, or add a comment in `plan.md` and `contracts/observability.md` marking tracing as deferred to a future ticket.
- [ ] **[P3 — Optional refactor]** Fix Gap G4: consolidate `os.ReadDir` calls in `sweep()` to reduce from 3 to 1 on size-triggering sweeps.
- [ ] **[P3 — Process only]** Note for future features (Gap G6): commit "write failing tests" and "implement to green" as separate commits to make TDD compliance visible in git history.
