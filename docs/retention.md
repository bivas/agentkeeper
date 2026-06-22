# Audit Log Retention (client-auditor)

The client-auditor service runs a background retention sweeper that deletes
closed audit files when they exceed age or total-storage limits. The open file
currently being written is never deleted.

## Default settings

| Setting | Default | Notes |
|---------|---------|-------|
| `retention.enabled` | `true` | Master switch; sweeper runs when enabled |
| `retention.max_age` | `2160h` (90 days) | Files older than this (by date partition) are age-eligible |
| `retention.max_total_size` | `10737418240` (10 GiB) | Total bytes ceiling across all audit files |
| `retention.interval` | `24h` | How often a sweep runs |

These defaults are set in viper (`internal/auditor/config/config.go`) and in
the Kubernetes ConfigMap at
`deploy/kustomize/client-auditor/base/configmap.yaml`.

## Environment variable overrides

All retention keys follow the existing `AGENTKEEPER_` prefix with `.` → `_`:

| Environment variable | Config key |
|---------------------|------------|
| `AGENTKEEPER_RETENTION_ENABLED` | `retention.enabled` |
| `AGENTKEEPER_RETENTION_MAX_AGE` | `retention.max_age` |
| `AGENTKEEPER_RETENTION_MAX_TOTAL_SIZE` | `retention.max_total_size` |
| `AGENTKEEPER_RETENTION_INTERVAL` | `retention.interval` |

Setting `retention.enabled` to `false` (or `AGENTKEEPER_RETENTION_ENABLED=false`)
disables the sweeper entirely — no sweeps run and no files are deleted.

## Structured log events

Search for these zap event keys when operating or debugging retention:

| Event key | Level | Purpose |
|-----------|-------|---------|
| `audit.retention.deleted` | INFO | One line per successful deletion (file, date partition, reason, bytes freed, remaining total) |
| `audit.retention.sweep_started` | INFO | Sweep began (`files_scanned`) |
| `audit.retention.sweep_completed` | INFO | Sweep finished (files scanned/deleted, bytes deleted, remaining bytes, duration) |
| `audit.retention.delete_failed` | ERROR | `os.Remove` failed; sweep continues, next tick retries |
| `audit.retention.skipped_open_file` | DEBUG | Candidate skipped because it is the open write file |
| `audit.retention.cap_unreachable` | INFO | Total still above cap because the open file alone exceeds the limit |

## Metrics

OpenTelemetry instruments (meter: `github.com/bivas/agentkeeper/pkg/audit`):

| Metric | Type | Labels / unit | Purpose |
|--------|------|---------------|---------|
| `audit_files_deleted_total` | Counter | `reason=age\|size` | One increment per successfully deleted file |
| `audit_bytes_deleted_total` | Counter | `By` | Bytes freed across all deletions |
| `audit_retention_errors_total` | Counter | `{error}` | Delete or sweep errors |
| `audit_retention_sweep_duration_seconds` | Histogram | `s` | Wall time per sweep |
| `audit_storage_bytes` | Gauge | `By` | Total audit directory size after each sweep |

## Contract reference

Field-level requirements, trace attributes, and acceptance mapping live in
[`specs/018-audit-retention/contracts/observability.md`](../specs/018-audit-retention/contracts/observability.md).

Configuration schema and SDK seam details are in
[`specs/018-audit-retention/contracts/retention-config.md`](../specs/018-audit-retention/contracts/retention-config.md).
