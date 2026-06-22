# Contract: Retention Observability (Logs & Metrics)

**Feature**: 018-audit-retention | **Status**: design contract for `/speckit-tasks`

Cleanup is destructive and runs unattended, so its observability surface is a first-class
contract (constitution §V, FR-007, FR-008). Names reuse the existing `pkg/audit`
tracer/meter (`github.com/bivas/agentkeeper/pkg/audit`).

---

## 1. Structured logs (zap)

| Event key                         | Level | Required fields                                                                 | Requirement |
|-----------------------------------|-------|--------------------------------------------------------------------------------|-------------|
| `audit.retention.deleted`         | INFO  | `file`, `date_partition`, `reason` (`age`\|`size`), `bytes_deleted`, `remaining_bytes` | **FR-007** |
| `audit.retention.sweep_started`   | INFO  | `files_scanned`                                                                 | observability |
| `audit.retention.sweep_completed` | INFO  | `files_scanned`, `files_deleted`, `bytes_deleted`, `remaining_bytes`, `duration_ms` | SC-001/-002 |
| `audit.retention.delete_failed`   | ERROR | `file`, `error`                                                                 | **FR-009** (continue, no crash) |
| `audit.retention.skipped_open_file` | DEBUG | `file`                                                                        | FR-005 visibility |
| `audit.retention.cap_unreachable` | INFO  | `remaining_bytes`, `max_total_size`, `open_file`                                | Edge case: cannot reach cap because open file kept |

**FR-007 exactness**: the `audit.retention.deleted` line MUST carry all five fields (file
path, date partition, reason, bytes deleted, remaining total bytes) for *every* deletion —
this is the operator-facing audit trail of cleanup activity (SC-005).

---

## 2. Metrics (OpenTelemetry)

| Instrument                              | Type      | Attributes        | Unit          | Requirement |
|-----------------------------------------|-----------|-------------------|---------------|-------------|
| `audit_files_deleted_total`             | Counter   | `reason=age\|size`| `{file}`      | **FR-008**  |
| `audit_bytes_deleted_total`             | Counter   | —                 | `By`          | freed bytes |
| `audit_retention_errors_total`          | Counter   | —                 | `{error}`     | FR-009      |
| `audit_retention_sweep_duration_seconds`| Histogram | —                 | `s`           | sweep timing|
| `audit_storage_bytes`                   | Gauge     | —                 | `By`          | SC-001/-002 |

**FR-008 exactness**: `audit_files_deleted_total` MUST be incremented exactly once per
successfully deleted file, attributed by the triggering `reason`.

---

## 3. Traces (OpenTelemetry)

- One span per sweep: `Cleaner.sweep`, attributes `files_scanned`, `files_deleted`,
  `bytes_deleted`, `remaining_bytes`.
- Each deletion recorded as a span event with `file` + `reason`.

---

## 4. Acceptance mapping

| Spec acceptance / success criterion                              | Verified by                                  |
|-----------------------------------------------------------------|----------------------------------------------|
| US3 AC3 (every deletion logged with the 5 fields + counter)      | log assertion on `audit.retention.deleted` + counter read |
| US3 AC2 (failure logs error, continues, no crash)                | `audit.retention.delete_failed` + `audit_retention_errors_total` + service stays up |
| SC-005 (complete audit of cleanup activity)                      | `sweep_completed` summary + per-file deletes  |
| SC-001 / SC-002 (age & size bounds upheld)                       | `audit_storage_bytes` gauge after sweep       |
