# Feature Specification: Audit-Log Retention & Cleanup

**Feature Branch**: `018-audit-retention`

**Created**: 2026-06-21

**Status**: Draft

**Input**: GitHub issue #31 — `[client-auditor] Audit-log retention — time + size cleanup goroutine` (Parent epic #16, PRD ref FR-140–145, chunk 7.2)

## Clarifications

### Session 2026-06-21

- **Q (I1): Should retention be a hard always-on behavior, or is an enable/disable toggle sanctioned?** → A master enable/disable toggle is sanctioned (added as **FR-012**). It defaults to **ENABLED** so the guardrail is on out of the box; when explicitly disabled, no sweeper starts and no cleanup/deletions occur. This reconciles the spec with the plan/contracts/tasks, which already model a `retention.enabled` switch (default `true`).
- **Q (A1): Are the size defaults in "GB" (decimal) or "GiB" (binary)?** → Units are pinned to **GiB (binary)**. The default total-size ceiling is **10 GiB = 10737418240 bytes** (`10 << 30`), matching the exact byte literal already used in `contracts/`, `data-model.md`, and `research.md`. All artifacts now state "10 GiB" consistently, with the exact byte value given where the default is defined.
- **Note (C1): System-test runtime dependency.** The retention cleaner is filesystem-local (it walks and unlinks date-partitioned files under the audit output directory), so a real temp directory is the realistic runtime dependency. The justified deviation from the constitution §I "Testcontainers" wording is recorded in `plan.md` (Constitution Check §I + Complexity Tracking); the tempdir-based story tests are kept.
- **Note (F1): PRD crosswalk.** PRD FR-140–145 were remapped to this spec's FR-001–012. The mapping is recorded in §Requirements → "PRD Requirement Crosswalk".

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Keep audit storage bounded by age (Priority: P1)

A platform operator runs the client-auditor on a volume with finite capacity. Audit files accumulate forever today. The auditor must automatically remove audit data older than a configured age so storage does not grow without bound and retention aligns with policy.

**Why this priority**: Unbounded growth eventually fills the volume and takes down audit ingestion — the most critical reliability risk this feature addresses. Age-based cleanup is the primary control.

**Independent Test**: Place audit files spanning a range of dates, run the cleanup with a configured maximum age, and confirm files older than that age are deleted while newer files remain.

**Acceptance Scenarios**:

1. **Given** audit files older than the configured maximum age, **When** the cleanup runs, **Then** those files are deleted and files within the age limit are retained.
2. **Given** only files within the age limit, **When** the cleanup runs, **Then** no files are deleted.
3. **Given** age-based deletions occur, **When** the cleanup completes, **Then** the freed space is reflected in the storage footprint.

---

### User Story 2 - Cap total audit storage size (Priority: P1)

A platform operator wants a hard ceiling on total audit storage. When the configured size limit is exceeded, the auditor must delete the oldest audit files first until usage falls back under the limit, even if those files are within the age window.

**Why this priority**: A burst of activity can blow past a size budget well before the age limit triggers; the size cap is an equally essential guardrail. Whichever limit is hit first triggers cleanup.

**Independent Test**: Fill storage beyond the configured size limit, run the cleanup, and confirm the oldest files are removed until total usage is back under the limit.

**Acceptance Scenarios**:

1. **Given** total audit storage exceeds the configured size limit, **When** the cleanup runs, **Then** the oldest files are deleted first until total usage is at or below the limit.
2. **Given** both the age and size limits would trigger, **When** the cleanup runs, **Then** files are removed to satisfy both constraints.
3. **Given** total usage is already under the size limit, **When** the cleanup runs, **Then** no size-based deletions occur.

---

### User Story 3 - Run cleanup safely and observably on a schedule (Priority: P2)

A platform operator needs cleanup to run automatically on a schedule, never disrupt active audit writing, never crash the service, and produce clear logs and metrics for every deletion.

**Why this priority**: Safety, resilience, and observability make the feature operable in production; without them, automated deletion is too risky to enable.

**Independent Test**: Run the auditor with cleanup enabled while it is actively writing, verify the currently-open file is never deleted, induce a cleanup failure and confirm the service keeps running, and confirm each deletion is logged and counted.

**Acceptance Scenarios**:

1. **Given** the auditor is actively writing the current file, **When** cleanup runs, **Then** the currently-open file is never deleted.
2. **Given** a deletion fails (e.g., a file cannot be removed), **When** cleanup runs, **Then** the auditor logs the error and continues, without crashing, and retries on the next schedule.
3. **Given** any deletion, **When** it occurs, **Then** an informational log entry records the file, its date partition, the reason (age or size), the bytes deleted, and the remaining total, and a deletion counter metric is incremented.
4. **Given** the configured cleanup interval, **When** time passes, **Then** cleanup runs automatically at that cadence.

---

### Edge Cases

- What happens when the storage directory contains files that do not match the expected audit naming/date pattern? They are ignored by cleanup (not parsed, not deleted by this mechanism).
- What happens when the size limit is so low that deleting all eligible files still cannot reach it (because the open current file must be kept)? Cleanup deletes all it safely can, keeps the open file, and logs the resulting state without error.
- What happens when both limits are disabled or unset? Defaults apply (age 90 days, total size 10 GiB, daily interval).
- What happens if cleanup is still running when the next scheduled run is due? Runs do not overlap; the schedule waits for the prior run to finish.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST provide configurable retention controls: a maximum age (default 90 days), a maximum total storage size (default 10 GiB = 10737418240 bytes), and a cleanup interval (default daily).
- **FR-002**: Both the age limit and the size limit MUST be active simultaneously; whichever limit is reached first MUST trigger cleanup.
- **FR-003**: The system MUST delete whole audit files whose date partition is older than the maximum age.
- **FR-004**: When total storage exceeds the maximum size, the system MUST delete files oldest-first until total usage is at or below the limit.
- **FR-005**: The system MUST never delete the audit file that is currently open for writing.
- **FR-006**: The system MUST run cleanup automatically on the configured interval.
- **FR-007**: The system MUST log an informational entry for every deletion that includes the file path, the date partition, the reason (age or size), the bytes deleted, and the remaining total bytes.
- **FR-008**: The system MUST increment a deletion counter metric for each file deleted.
- **FR-009**: A cleanup failure MUST NOT crash the auditor; the system MUST log the failure at error level and continue, retrying on the next scheduled run.
- **FR-010**: The system MUST ignore files in the storage directory that do not match the expected audit file naming/date pattern.
- **FR-011**: Cleanup runs MUST NOT overlap; a new run MUST wait for any in-progress run to complete.
- **FR-012**: The system MUST provide a master enable/disable toggle for retention cleanup, defaulting to ENABLED. When the toggle is disabled, the system MUST NOT start the cleanup scheduler, MUST NOT run any sweep, and MUST NOT delete any files; the default-enabled state keeps the storage guardrail on out of the box.

### PRD Requirement Crosswalk

This feature realizes PRD FR-140–145 (GitHub issue #31, chunk 7.2). The PRD-level requirements
were decomposed into this spec's FR-001–012 as follows:

| PRD FR  | PRD intent                                                                 | This spec's FRs        |
|---------|---------------------------------------------------------------------------|------------------------|
| FR-140  | Max-age retention limit (default 90 days), active alongside the size limit | FR-001, FR-002, FR-003 |
| FR-141  | Max-total-size limit (default 10 GiB), first-to-trigger wins              | FR-001, FR-002, FR-004 |
| FR-142  | Delete whole files by age, oldest-first by size, never the open file       | FR-003, FR-004, FR-005 |
| FR-143  | INFO log per deletion (file, partition, reason, bytes, remaining total)    | FR-007                 |
| FR-144  | OTel counter incremented per deletion                                      | FR-008                 |
| FR-145  | Cleanup failure must not crash the auditor (ERROR + continue)              | FR-009                 |

This spec additionally pins behavior the PRD left implicit: scheduled execution on a
configurable interval (FR-006), ignoring files outside the audit naming pattern (FR-010),
non-overlapping runs (FR-011), and a master enable/disable toggle (FR-012).

### Key Entities *(include if feature involves data)*

- **Audit File**: A date-partitioned, append-only audit log file identified by a date partition and a sequence within that date, with a size on disk.
- **Retention Policy**: The configured enable/disable toggle, maximum age, maximum total size, and cleanup interval.
- **Cleanup Run**: A scheduled pass that evaluates files against the policy and deletes those that violate it, emitting logs and metrics.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Audit files older than the configured maximum age are removed automatically, and total stored age never materially exceeds the limit over time.
- **SC-002**: Total audit storage stays at or below the configured size limit after each cleanup run, removing oldest data first.
- **SC-003**: The currently-open audit file is never deleted, verified while ingestion is active.
- **SC-004**: A failed deletion never crashes the auditor; ingestion continues and cleanup retries on schedule.
- **SC-005**: Every deletion produces the required informational log fields and increments the deletion counter, giving operators a complete audit of cleanup activity.

## Assumptions

- The platform operator (and the auditor's runtime configuration) is the primary stakeholder; this is a background process, not an interactive feature.
- Default retention values are 90 days, 10 GiB (10737418240 bytes) total, and a daily cleanup cadence, all overridable by configuration.
- "Oldest-first" is determined by the file's date partition (and sequence within a date) rather than filesystem metadata.
- Deletion operates at whole-file granularity; partial truncation of files is out of scope.
- The auditor's existing storage layout (date-partitioned append-only files in a configured directory) is reused unchanged.
- This feature adds a background cleanup capability to the existing `client-auditor` service and is independent of the audit read/export endpoints.
