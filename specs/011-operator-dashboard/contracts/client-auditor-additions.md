# Contract: `client-auditor` additive endpoints

**Service**: existing `client-auditor` (FR-123..FR-127, FR-128 — overturns `spec-001` §201)
**Net delta**: 2 new routes (`GET /v1/events`, `GET /v1/events/export`) + 1 new background worker (`internal/auditor/retention/`).

The existing routes (`POST /v1/events`, `POST /v1/events/batch`, `GET /healthz`, `GET /readyz`) are **unchanged**.

This contract supersedes `specs/001-client-auditor/spec.md` §201 ("read-only / write-only"). FR-128 records the overturn.

---

## 1. New: `GET /v1/events` — Query

| | |
|--|--|
| Verb | GET |
| Path | `/v1/events` |
| Auth | existing service-API auth |

### 1.1 Query parameters

All filters are AND-combined. All multi-value parameters use repeated query-param syntax (`?actor_type=operator&actor_type=system`).

| Param | Type | Default | Required | Notes |
|-------|------|---------|----------|-------|
| `time_range` | string | `24h` | YES | `1h` `6h` `24h` `7d` (preset) OR `from=<RFC3339>&to=<RFC3339>`. **Server enforces max 7 days** (FR-071, FR-123). 400 on overrun. |
| `actor_type` | string (multi) | none | NO | One or more of `operator` `system` `client` `service` |
| `actor_id` | string | none | NO | Exact match |
| `actor_name` | string | none | NO | Exact match |
| `action` | string | none | NO | Exact match (e.g. `operator.client.create`, `client.created`) |
| `target_type` | string (multi) | none | NO | Per `pkg/audit/event.go` types |
| `target_id` | string | none | NO | Exact match |
| `target_name` | string | none | NO | Exact match |
| `result_status` | string (multi) | none | NO | One or more of `success` `error` `denied` |
| `correlation_id` | string | none | NO | Exact match (pairs operator-intent + primitive) |
| `source_service` | string (multi) | none | NO | One or more service names |
| `after_id` | string | none | NO | Live-tail cursor (FR-080) — chronological ascending. Mutually exclusive with `cursor`. |
| `cursor` | string | none | NO | Main pagination cursor — chronological descending |
| `page_size` | int | 50 | NO | 1..500 |

### 1.2 Response

**200 OK**:

```json
{
  "items": [ /* AuditEvent shape per pkg/audit/event.go */ ],
  "next_cursor": "",
  "query_duration_ms": 47
}
```

- `query_duration_ms` is the wall-clock duration of the file-scan in milliseconds (FR-074 — surfaced in the SPA's elapsed-time indicator).
- `next_cursor` is `""` when there are no more pages.
- `items[]` is in chronological **descending** order by default (newest first); for `after_id` queries it is chronological **ascending** so the SPA can prepend results to the table.

### 1.3 Cursor encoding

Base64-URL-safe-no-padding of the JSON object:

```json
{"timestamp":"2026-05-06T16:55:00.123456789Z","id":"<uuid>"}
```

- Forward (default — newest first): the next page is rows where `(timestamp, id) < cursor` (lexicographic on `timestamp`, then on `id`).
- Live-tail (`after_id`): the next page is rows where `(timestamp, id) > cursor`, ascending. Page-size cap still applies.

### 1.4 Engine

Internal — `internal/auditor/query.FileScanEngine`. The engine:

1. Validates the filter (early reject on 7-day overrun).
2. Computes the partition file set covering the `time_range` (existing date-partitioned JSONL files under `cfg.audit.output_path`).
3. Scans line-by-line via `bufio.Scanner` with `MaxScanTokenSize=1MB`.
4. Applies filter predicates in-memory.
5. Returns up to `page_size + 1` matches and reports `query_duration_ms`.

The engine is replaceable behind the `Engine` interface (R9 in `research.md`), preserving the FR-127 seam for a v2 search backend.

### 1.5 Errors

| HTTP | `error` | When |
|------|---------|------|
| 400 | `invalid_request` | `time_range > 7d` (FR-123); `from` after `to`; invalid filter value; both `cursor` and `after_id` set; `page_size > 500` |
| 401/403 | existing | service-API auth |
| 500 | `internal_error` | I/O error reading partitions |

### 1.6 Performance budget (FR-074, SC-003)

- p95 query duration for any single filter combination at persona-A volume (≤200,000 events/day, ≤1.4 M events / 7-day window) MUST be < 1 s.
- The system test `tests/system/operator_dashboard/us3_audit_query_test.go` seeds a deterministic 1.4 M-event fixture and measures p95 across 8 representative queries. (Catching test for SC-003.)

### 1.7 Audit-of-audit (FR-106)

`GET /v1/events` does NOT itself emit an audit event. Recursive observability is explicitly out of scope. Asserted in the system test.

---

## 2. New: `GET /v1/events/export` — Streaming export

| | |
|--|--|
| Verb | GET |
| Path | `/v1/events/export` |
| Auth | existing service-API auth |

### 2.1 Query parameters

Identical to `GET /v1/events` PLUS:

| Param | Type | Default | Required | Notes |
|-------|------|---------|----------|-------|
| `format` | string | `csv` | YES | One of `csv` `jsonl` |

`page_size`, `cursor`, `after_id` are NOT honoured on the export endpoint — the export is the full filtered set within the `time_range` cap, streamed.

### 2.2 Response (success)

**200 OK** with streaming body.

| Header | Value |
|--------|-------|
| `Content-Type` | `text/csv; charset=utf-8` (csv) or `application/x-ndjson` (jsonl) |
| `Content-Disposition` | `attachment; filename="audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}"` (FR-085 — the `{format}` segment is `csv` or `jsonl`, byte-identical to the file extension) |
| `X-Content-Type-Options` | `nosniff` |
| `Cache-Control` | `no-store` |
| `Transfer-Encoding` | `chunked` (set by Go runtime) |

### 2.3 CSV column contract (FR-126)

The CSV file has a header row followed by one row per event. Column order, names, and casing are **fixed and mirror FR-126 byte-for-byte**:

```
id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata
```

- Casing: `schemaVersion` and `correlationId` are camelCase; the dotted compound names (`actor.id`, `target.type`, `result.status`, …) keep the canonical `pkg/audit/event.go` field paths.
- `actor.roles` is the **joined string** of the actor's role list using a single semicolon (`;`) separator (e.g. `admin;ops`); empty when the actor has no roles.
- Times are RFC3339Nano in UTC.
- `metadata` is JSON-encoded (compact, no whitespace) into a single CSV cell, properly escaped via the standard CSV encoder.
- Empty optional fields render as empty cells.
- `source.version` is **NOT** part of the CSV column set (FR-126 omits it deliberately to keep the export schema stable across binary version bumps); it remains available in JSONL exports because JSONL is byte-identical to the on-disk format.
- The header row is byte-identical across runs (asserted by SC-006 system test).
- Catching test: `internal/auditor/query/csv_test.go` is a golden-file test whose fixture is the exact header line above plus a deterministic event row; any drift from FR-126 fails the test.

### 2.4 JSONL byte-identity (FR-126)

The JSONL export reads the source partition file lines that match the filter and writes them to the response **without re-marshalling**. This guarantees byte-identity to the on-disk JSONL format (asserted by SC-006).

### 2.5 Streaming semantics

- The handler invokes a `Flusher.Flush()` call after every N events written (N=200 default; tuned for ~64 KB chunk size with average 600 B per event).
- The chunked response keeps the browser receiving bytes; the operator sees the download progress immediately (FR-084).

### 2.6 Errors

Errors that occur AFTER headers are flushed cannot be signalled via HTTP status. The handler:

1. Validates the filter BEFORE writing headers.
2. Pre-scans the partition file set list — if any partition file is unreadable, returns 500 BEFORE flushing headers.
3. Streaming I/O errors mid-flight are logged at ERROR; the connection is closed; the operator's browser surfaces the truncated download. The next operator click on Export retries.

### 2.7 Audit emission

The export endpoint is a READ at the auditor; per FR-105 / FR-106 the auditor itself does NOT audit-of-audit. The BFF emits `operator.audit.export` (FR-103) — that is the operator-attribution surface.

---

## 3. Retention worker (FR-140..FR-145)

A new `internal/auditor/retention/` package owns a `Worker` with a single goroutine running `tickAt(cfg.Retention.Interval)`. Default cadence: **24h**.

### 3.1 Configuration (`config.yaml` additions)

```yaml
auditor:
  retention:
    enabled: true
    max_age_days: 90
    max_total_size_bytes: 10737418240    # 10 GiB
    interval: 24h
```

The worker is enabled by default. Setting `enabled: false` disables it (the Sample fixture deployment for the auditor-only system test toggles it off to avoid accidental fixture deletion mid-test).

### 3.2 Algorithm

Every tick:

1. List partition files in `cfg.audit.output_path`. Each file's date is its filename prefix (`YYYY-MM-DD.jsonl`).
2. Compute the deletion set:
   - **Age eviction**: every file with date < `now() - max_age_days`.
   - **Size eviction**: with the age-evicted files removed, if remaining total bytes still exceed `max_total_size_bytes`, evict oldest-first until total ≤ cap.
3. For each file in the deletion set, `os.Remove(path)`. On success:
   - Log INFO `audit-retention.delete reason=<max_age|max_size> partition=<date> path=<full> bytes_deleted=<n> bytes_remaining=<n>`.
   - Increment `auditor_retention_files_deleted_total{reason="<max_age|max_size>"}`.
   - Increment `auditor_retention_bytes_deleted_total{reason="<max_age|max_size>"}` by file size.
4. On `os.Remove` failure: log ERROR with the error and the path; continue with the next file. The next interval re-attempts (FR-145).
5. If the resulting total size still exceeds the size cap after exhausting the deletion set (impossible at persona A — would mean a single file > 10 GB), log a WARN and continue. (Defensive, not expected to fire.)

### 3.3 Concurrency

The worker holds NO locks against the writer (`pkg/audit.fileSink`) or the reader (`internal/auditor/query.FileScanEngine`). POSIX `unlink` of a file with open descriptors keeps the inode alive until the last descriptor closes — so a query in flight at the moment of `os.Remove` continues to read the unlinked file safely.

### 3.4 Edge cases

- **Audit volume exceeds cap mid-day** (Edge Case in spec) — the worker runs at the configured interval; between ticks the size can transiently exceed the cap by up to one ingest period's worth of writes. SC-008 allows this slack window.
- **Retention worker fails to delete (FR-145)** — failure is logged ERROR, counter `auditor_retention_files_failed_total` increments, the worker continues. Operator sees the metric in the dashboard's auditor health badge.
- **`max_age_days=0` configuration** — interpreted as "delete immediately on next tick" (effectively disables historical retention). Acceptable; advanced operators may use this for ephemeral test environments.

### 3.5 Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `auditor_retention_files_deleted_total` | Counter | `reason` (`max_age`,`max_size`) | Files deleted |
| `auditor_retention_bytes_deleted_total` | Counter | `reason` | Bytes deleted |
| `auditor_retention_files_failed_total` | Counter | `reason` | Delete failures |
| `auditor_retention_runs_total` | Counter | (none) | Worker tick count |
| `auditor_retention_run_duration_seconds` | Histogram | (none) | Per-tick wall-clock duration |
| `auditor_retention_total_size_bytes` | Gauge | (none) | Total bytes under management (sampled at start of each tick) |

### 3.6 Tests

| Test | What it catches |
|------|-----------------|
| `internal/auditor/retention/worker_test.go` | Pure unit — synthetic file fixtures with timestamps; both age and size eviction paths; failure-on-unlink fall-through |
| `tests/system/operator_dashboard/us6_retention_test.go` | End-to-end with real filesystem; 120-day fixture + 12 GB total → one tick prunes to ≤10 GB and ≤90 days; SC-008 |

---

## 4. `spec-001` overturn note (FR-128)

`specs/001-client-auditor/spec.md` §201 read:

> Read endpoints are out of scope. The auditor is write-only.

This statement is **overturned** by FR-128 with this PRD's board approval ([`dfc73d08`](/AGE/approvals/dfc73d08-dd01-4920-a6ad-c8bd74a6b86b)). A cross-reference comment is added to `specs/001-client-auditor/spec.md` §201 in the implementation phase pointing forward to this document.

---

## 5. Migration / deploy

- **No DB migration**: client-auditor uses the filesystem as its primary store.
- **Backwards compat**: existing endpoints unchanged.
- **Config additions**: `auditor.retention.*` (with safe defaults). Existing deployments work without config change (defaults apply).
- **Image rebuild**: required.
