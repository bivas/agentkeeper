# Tasks: Audit-Log Retention & Cleanup

**Input**: Design documents from `/specs/018-audit-retention/`

**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Tests**: REQUIRED. Constitution §I (Test-First Delivery) mandates unit tests before
production code and at least one system test per user story. Test tasks are therefore
included and ordered before their implementation tasks.

**Organization**: Tasks are grouped by user story (spec priorities: US1=P1 age, US2=P1 size,
US3=P2 safety/observability/scheduling) so each story is independently implementable and
testable.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 / US2 / US3 (omitted for Setup, Foundational, Polish)
- All paths are repo-root-relative.

## Path Conventions

Single-project Go monorepo (per plan.md Structure Decision):
- Library + retention sweeper: `pkg/audit/`
- Service config: `internal/auditor/config/`
- Service wiring: `cmd/client-auditor/`
- System tests: `tests/system/` (`//go:build system`)
- Deploy: `deploy/kustomize/client-auditor/base/`

---

## Phase 1: Setup (Shared Types)

**Purpose**: Establish the new value types every story depends on. No new external deps.

- [ ] T001 [P] Define `RetentionConfig` struct + `DefaultRetentionConfig()` (defaults: `Enabled=true`, `MaxAge=2160h`, `MaxTotalSize=10<<30`, `Interval=24h`; non-positive durations/size normalize to default) in `pkg/audit/cleaner.go`
- [ ] T002 [P] Declare `CurrentFileProvider` interface (`CurrentFile() string`) with a compile-time assertion placeholder in `pkg/audit/cleaner.go`

**Checkpoint**: Types compile; ready for foundational behavior.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared sweep machinery (open-file seam, filename parsing, directory scan, the
delete-and-observe helper) and config plumbing that ALL user stories build on.

**⚠️ CRITICAL**: No user-story sweep logic can be implemented until this phase is complete.

- [ ] T003 [P] Unit test: `FileWriter.CurrentFile()` returns the open file's base name while writing and `""` after `Close()` — add to `pkg/audit/writer_test.go` (write test FIRST, must fail)
- [ ] T004 Implement mutex-guarded `FileWriter.CurrentFile()` in `pkg/audit/writer.go` and assert `var _ CurrentFileProvider = (*FileWriter)(nil)` (FR-005 seam). **Guard**: this is an *additive* method on the `FileWriter` concrete type; do NOT widen the shared `Auditor` interface — `pkg/audit` is imported by `session-manager` and `secret-broker`, so adding `CurrentFile()` to `Auditor` would force those services (and `HTTPSink`/`MultiAuditor`) to implement a method they have no concept of. The `CurrentFileProvider` seam stays narrow and is type-asserted in `main.go` (see T019).
- [ ] T005 [P] Unit test: filename parser `parseAuditFile(name) (date, seq, ok)` — valid `audit-YYYYMMDD-NNNN.jsonl`, rejects non-matching names and invalid dates (FR-010) — in `pkg/audit/cleaner_test.go` (write FIRST, must fail)
- [ ] T006 Implement filename parser + directory scan (`os.ReadDir`, skip non-matching entries and dirs, build `[]auditFile` with size via `DirEntry.Info()`, compute total bytes) in `pkg/audit/cleaner.go` (FR-010)
- [ ] T007 [P] Unit test: delete-and-observe helper logs `audit.retention.deleted` with all 5 fields (file, date_partition, reason, bytes_deleted, remaining_bytes), increments `audit_files_deleted_total{reason}` + `audit_bytes_deleted_total`; on `os.Remove` error logs ERROR `audit.retention.delete_failed` + `audit_retention_errors_total` and returns continue (no panic) — in `pkg/audit/cleaner_test.go` (write FIRST, must fail) (FR-007/-008/-009)
- [ ] T008 Implement the `Cleaner` struct, constructor, OTel instrument init, and the delete-and-observe helper that skips the protected (open) file (FR-005) and never crashes on failure (FR-009) in `pkg/audit/cleaner.go`. Use the exact Go SDK seam signatures from `contracts/retention-config.md` §2: `func NewCleaner(dir string, cfg RetentionConfig, protected CurrentFileProvider, logger *zap.Logger) (*Cleaner, error)`; lifecycle `func (c *Cleaner) Start(ctx context.Context)` / `func (c *Cleaner) Stop()` (loop body lands in T018); and an unexported `sweep(ctx)` test seam. The delete-and-observe helper takes a candidate `auditFile` + `reason` (`age|size`), skips it when `name == protected.CurrentFile()`, calls `os.Remove`, and on success emits the `audit.retention.deleted` log + `audit_files_deleted_total{reason}`/`audit_bytes_deleted_total` per `contracts/observability.md`; on error emits `audit.retention.delete_failed` (ERROR) + `audit_retention_errors_total` and returns continue (no panic).
- [ ] T009 [P] Unit test: retention config defaults load (90d/10GiB/24h, enabled) and `AGENTKEEPER_RETENTION_*` env overrides apply — in `internal/auditor/config/config_test.go` (write FIRST, must fail)
- [ ] T010 Add `Retention audit.RetentionConfig` field to `AppConfig` and `retention.*` viper `setDefaults` (including `retention.enabled=true`) in `internal/auditor/config/config.go` (FR-001, FR-012)

**Checkpoint**: Foundation ready — sweep scanning, deletion helper, open-file seam, and
config all in place; user stories can proceed.

---

## Phase 3: User Story 1 - Keep storage bounded by age (Priority: P1) 🎯 MVP

**Goal**: Each sweep deletes whole files whose date partition is older than `MaxAge`; newer
files and the open file are kept.

**Independent Test**: Seed files spanning dates, run one sweep with a configured `MaxAge`,
assert files older than the limit are deleted and newer ones remain.

### Tests for User Story 1 ⚠️ (write FIRST, must fail before T012)

- [ ] T011 [P] [US1] Unit tests for the age pass in `pkg/audit/cleaner_test.go`: (a) files with `datePartition < now-MaxAge` are deleted with `reason=age`; (b) all-within-limit ⇒ no deletions; (c) mixed ages ⇒ only old deleted; (d) the protected file is never deleted even if old; using an injected `now func()` clock and a fake `CurrentFileProvider` over `t.TempDir()` (AC1-3, FR-003, FR-005)

### Implementation for User Story 1

- [ ] T012 [US1] Implement the age pass in `Cleaner.sweep` (`cutoff = now()-MaxAge`; delete non-protected files with `datePartition < cutoff` via the T008 helper; decrement running total) in `pkg/audit/cleaner.go` (FR-003)
- [ ] T013 [P] [US1] System test `tests/system/us1_retention_age_test.go` (`//go:build system`): build a dir of dated files, run a sweep, assert old files removed + recent files retained + total bytes reflect freed space; reuse the `readAuditFiles` fixture pattern (AC1-3, SC-001)

**Checkpoint**: Age-based cleanup works end-to-end and is independently demoable (MVP).

---

## Phase 4: User Story 2 - Cap total storage size (Priority: P1)

**Goal**: When total usage exceeds `MaxTotalSize`, delete oldest files first (by date then
sequence) until usage is at or below the cap; both limits active, first-to-trigger wins.

**Independent Test**: Fill the dir beyond `MaxTotalSize`, run one sweep, assert the oldest
files are removed until total usage ≤ cap.

### Tests for User Story 2 ⚠️ (write FIRST, must fail before T015)

- [ ] T014 [P] [US2] Unit tests for the size pass in `pkg/audit/cleaner_test.go`: (a) over-cap ⇒ oldest-first eviction (date, then seq) until ≤ cap with `reason=size`; (b) already-under-cap ⇒ no size deletions; (c) age+size combined in one sweep (age runs first, size on the remainder); (d) unreachable-cap edge — open file alone exceeds cap ⇒ delete all safe, keep open file, log `audit.retention.cap_unreachable`, return no error (AC1-3, FR-002, FR-004, FR-005, Edge Cases)

### Implementation for User Story 2

- [ ] T015 [US2] Implement the size pass in `Cleaner.sweep` (if `total > MaxTotalSize`, sort remaining non-protected files oldest-first and evict via the T008 helper until `total ≤ cap` or no safe candidates remain; emit `cap_unreachable` INFO on residual overage) in `pkg/audit/cleaner.go` (FR-002, FR-004)
- [ ] T016 [P] [US2] System test `tests/system/us2_retention_size_test.go` (`//go:build system`): fill the dir beyond the cap with multiple dated files, run a sweep, assert oldest removed first until total ≤ cap and the newest/open file remains (AC1-3, SC-002)

**Checkpoint**: Both age and size guardrails work; whichever triggers first cleans up.

---

## Phase 5: User Story 3 - Safe, observable, scheduled cleanup (Priority: P2)

**Goal**: Cleanup runs automatically on the interval, never deletes the open file, never
crashes on failure, never overlaps, and logs + counts every deletion.

**Independent Test**: Run the auditor writing actively with cleanup enabled; verify the open
file survives, an induced failure does not crash the service and retries, and each deletion
is logged and counted.

### Tests for User Story 3 ⚠️ (write FIRST, must fail before T018)

- [ ] T017 [P] [US3] Unit tests for scheduling/resilience in `pkg/audit/cleaner_test.go`: (a) `Start` with a short `Interval` runs ≥1 sweep; (b) `Stop()` (and ctx cancel) terminates the loop; (c) a slow sweep is not overlapped by the next tick (FR-011); (d) a panic inside a sweep is recovered and the loop survives (FR-009) (AC4)

### Implementation for User Story 3

- [ ] T018 [US3] Implement `Start(ctx)`/`Stop()` ticker loop running `sweep` inline (no overlap, FR-011), with `recover()` guard (FR-009), `audit.retention.sweep_started`/`sweep_completed` logs, `audit_retention_sweep_duration_seconds` histogram, and `audit_storage_bytes` gauge in `pkg/audit/cleaner.go` (FR-006, FR-011)
- [ ] T019 [US3] Wire the cleaner into `cmd/client-auditor/main.go`: only when `cfg.Retention.Enabled` is true, type-assert the `Auditor` to `audit.CurrentFileProvider`, `NewCleaner(...)`, `Start` after the auditor is created, and `Stop` during graceful shutdown before `auditor.Close`; when disabled, the cleaner is never built or started (FR-006, FR-012)
- [ ] T020 [P] [US3] System test `tests/system/us3_retention_safety_test.go` (`//go:build system`): (a) actively write while sweeping ⇒ open file never deleted; (b) induce a delete failure ⇒ service keeps running, ERROR logged, error counter increments, next sweep retries; (c) assert a deletion emits all 5 log fields and increments `audit_files_deleted_total`; (d) short interval ⇒ scheduled sweep fires (AC1-4, SC-003/-004/-005)

**Checkpoint**: All three stories independently functional; feature is production-operable.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [ ] T021 [P] Add the `retention` defaults block (`enabled/max_age/max_total_size/interval`) to `deploy/kustomize/client-auditor/base/configmap.yaml` (FR-001, K8s deployability)
- [ ] T022 [P] Add a retention runbook note (defaults, env overrides, observed log/metric names) to `docs/` referencing `specs/018-audit-retention/contracts/observability.md`
- [ ] T023 Run validation gates and fix any findings: `make fmt && make lint && make test-unit && make test-system && make vulncheck`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies — start immediately.
- **Foundational (Phase 2)**: depends on Setup — BLOCKS all user stories.
- **User Stories (Phase 3-5)**: all depend on Foundational completion.
  - US1 (Phase 3) and US2 (Phase 4) are both P1. They share `Cleaner.sweep` in
    `pkg/audit/cleaner.go`, so their **implementation** tasks (T012, T015) are sequential
    (T015 after T012) to avoid same-file conflict, but each story remains **independently
    testable** (age and size are independent branches).
  - US3 (Phase 5) depends on Foundational; T018 builds on the sweep produced by US1/US2 but
    its scheduling/resilience tests (T017) and wiring (T019) are independent of US1/US2 test
    outcomes.
- **Polish (Phase 6)**: after the desired stories are complete.

### Critical Path

`T001/T002 → T004 → T006 → T008 → (T012 → T015) → T018 → T019 → T023`
(test tasks T003/T005/T007/T009/T011/T014/T017/T020 precede their paired implementation.)

### Within Each User Story

- Tests are written and MUST fail before implementation.
- Sweep-branch implementation before its system test.
- Story complete (unit + system green) before moving to the next priority.

### Dependency DAG (no cycles)

```text
T001 ┐
T002 ┘→ T004 → T006 → T008 ─┬→ T012 → T013        (US1)
T003 → T004                 ├→ T012 → T015 → T016  (US2, T015 after T012)
T005 → T006                 └→ T018 → T019 → T020  (US3)
T007 → T008
T009 → T010 → T019
T011 → T012
T014 → T015
T017 → T018
T013,T016,T020,T021,T022 → T023
```

---

## Parallel Opportunities

- **Setup**: T001 and T002 in parallel (same new file but independent declarations — or
  merge; if treated as one file, do sequentially).
- **Foundational tests**: T003, T005, T007, T009 in parallel (distinct test files / cases).
- **Per story**: each story's unit-test task is `[P]` and its system test is `[P]` (different
  files from the implementation).
- **Cross-story**: once Foundational is done, US3 scheduling work (T017) can proceed in
  parallel with US1/US2 sweep branches since it targets `Start/Stop` rather than the pass
  logic.

### Parallel Example: Foundational tests

```bash
# Author these failing tests together before implementing T004/T006/T008/T010:
Task: "FileWriter.CurrentFile() test in pkg/audit/writer_test.go"        # T003
Task: "filename parser test in pkg/audit/cleaner_test.go"               # T005
Task: "delete-and-observe helper test in pkg/audit/cleaner_test.go"     # T007
Task: "retention config defaults/env test in internal/auditor/config/config_test.go"  # T009
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Phase 1 Setup → Phase 2 Foundational → Phase 3 US1.
2. **STOP and VALIDATE**: age-based cleanup deletes old files, keeps new + open file.
3. Demo: unbounded-age growth is now bounded — the primary reliability risk is addressed.

### Incremental Delivery

1. Setup + Foundational → foundation ready.
2. US1 (age) → test → demo (MVP).
3. US2 (size cap) → test → demo.
4. US3 (safety/observability/scheduling) → test → demo.
5. Polish (configmap, docs) → run all validation gates.

---

## Notes

- `[P]` = different files / no incomplete dependency.
- Every user story carries one `//go:build system` system test (constitution §I).
- Verify each test fails before implementing the paired code.
- Commit after each task or logical group; stay on branch `018-audit-retention`.
- No new external Go dependencies are introduced by any task.
- Validation gates (T023) gate "done": `make fmt`, `make lint`, `make test-unit`,
  `make test-system`, `make vulncheck` (constitution §Delivery Workflow & Quality Gates).
