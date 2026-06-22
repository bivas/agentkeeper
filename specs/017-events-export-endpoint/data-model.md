# Data Model: Streaming Audit Event Export

**Feature Branch**: `017-events-export-endpoint`
**Date**: 2026-06-21

This feature is **read-only** over the existing audit store. It adds **no** persisted entities and
**no** schema/migration. The model below describes the in-memory/request entities the export path
operates on plus the column mapping contract.

## Reused Entity: `audit.Event` (unchanged)

The source record is `pkg/audit.Event` (and its nested `Actor`, `Target`, `Result`, `Source`),
defined in `001-client-auditor` and persisted one-per-line as JSON in `audit-YYYYMMDD-NNNN.jsonl`.
No fields are added or modified. See `specs/001-client-auditor/data-model.md` for full field
definitions. Relevant fields for export:

| Field | Type | Notes |
|-------|------|-------|
| `id` | `string` (UUID v4) | system-generated |
| `timestamp` | `time.Time` (UTC) | system-generated; the time-window filter key |
| `schemaVersion` | `string` | e.g. `"1.0"` |
| `action` | `string` | e.g. `"secret.read"` |
| `actor` | `Actor{ id, type, name, roles[] }` | `roles` is `[]string` |
| `target` | `Target{ id, type, name }` | |
| `result` | `Result{ status, reason }` | |
| `source` | `Source{ service, instance }` | |
| `correlationId` | `string` | optional |
| `metadata` | `map[string]string` | optional; sanitized at ingest |

## New Entity: `Filter` (`internal/auditor/query`)

Query criteria parsed from the request URL query string. Shared verbatim with feature #25
(`016-events-query-endpoint`). All non-time fields are optional, exact-match, AND-combined.

| Field | Type | Required | Source param | Description |
|-------|------|----------|--------------|-------------|
| `From` | `time.Time` | **Yes** | `from` (RFC3339) | Inclusive window start (filters `timestamp >= From`) |
| `To` | `time.Time` | **Yes** | `to` (RFC3339) | Inclusive window end (filters `timestamp <= To`) |
| `Action` | `string` | No | `action` | Exact match on `event.action` |
| `ActorID` | `string` | No | `actor.id` | Exact match on `event.actor.id` |
| `ActorType` | `string` | No | `actor.type` | Exact match on `event.actor.type` |
| `TargetID` | `string` | No | `target.id` | Exact match on `event.target.id` |
| `TargetType` | `string` | No | `target.type` | Exact match on `event.target.type` |
| `ResultStatus` | `string` | No | `result.status` | Exact match on `event.result.status` |
| `SourceService` | `string` | No | `source.service` | Exact match on `event.source.service` |
| `CorrelationID` | `string` | No | `correlationId` | Exact match on `event.correlationId` |

> The exact parameter name set is the shared `GET /v1/events` (FR-123) filter set. It is defined
> here as the single source of truth so #25 reuses it; if #25's spec enumerates additional fields,
> they are added here and both endpoints inherit them (see `contracts/http-export-api.md`).

**Behaviors**:
- `ParseFilter(values url.Values, maxWindow time.Duration) (Filter, error)`
  - Parses `from`/`to` as RFC3339; missing/unparseable → validation error.
  - Validates `To` strictly after `From`; `To - From <= maxWindow` (else validation error).
  - Unknown query parameters are ignored (forward-compatible) **except** `format` which the
    transport layer consumes separately.
- `Matches(e audit.Event) bool`
  - Time gate: `!e.Timestamp.Before(From) && !e.Timestamp.After(To)`.
  - Each set (non-empty) scalar field must equal the corresponding event field. Empty filter
    fields are ignored. All conditions AND-combined.

**Validation error model**: returns a typed parse error carrying a machine code so the handler can
map it to a `400` body (`missing_range`, `invalid_range`, `window_too_large`, `invalid_timestamp`).

## New Entity: `ExportFormat` (`internal/auditor/export`)

Enumerates the supported output encodings.

| Value | Param | Content-Type | Encoder |
|-------|-------|--------------|---------|
| `FormatCSV` | `csv` | `text/csv; charset=utf-8` | `csvEncoder` |
| `FormatJSONL` | `jsonl` | `application/x-ndjson` | `jsonlEncoder` |

- `ParseFormat(s string) (ExportFormat, error)` — exact lowercase match; any other value (incl.
  empty) → `ErrUnsupportedFormat`.
- `(ExportFormat).ContentType() string` and `.FileExtension() string` helpers.

## New Interface: `Reader` (`internal/auditor/query`)

The streaming read seam over the JSONL store. Mockable in handler tests; reused by #25.

```text
type YieldFunc func(ev audit.Event, raw []byte) error

type Reader interface {
    // Read scans matching events in chronological order, invoking yield for
    // each. Returning a non-nil error from yield stops the scan and is
    // propagated. Honors ctx cancellation. Never buffers the full result set.
    Read(ctx context.Context, f Filter, yield YieldFunc) error
}
```

- `FileReader` implementation: constructed with the audit `output_dir`; lists `audit-*.jsonl`,
  sorts ascending, scans each line, decodes to `audit.Event`, applies `f.Matches`, and calls
  `yield(ev, rawLineBytes)` for matches.
- Skips an undecodable or partial trailing line, logging `audit.export.bad_line_skipped`.
- `raw` is the exact on-disk line bytes (no trailing `\n`), enabling lossless JSONL passthrough.

## New Interface: `Encoder` (`internal/auditor/export`)

Uniform encoder seam so the handler treats both formats identically.

```text
type Encoder interface {
    WriteHeader(w io.Writer) error            // CSV: column row; JSONL: no-op
    WriteEvent(w io.Writer, ev audit.Event, raw []byte) error
    Flush(w io.Writer) error                  // CSV: csv.Writer.Flush; JSONL: no-op
}
```

## CSV Column Mapping Contract (FR-006 / FR-126)

Fixed header, fixed order, one row per event:

| # | Column (header) | Source | Encoding rule |
|---|-----------------|--------|---------------|
| 1 | `id` | `event.id` | as-is |
| 2 | `timestamp` | `event.timestamp` | RFC3339Nano (UTC), same as on-disk |
| 3 | `schemaVersion` | `event.schemaVersion` | as-is |
| 4 | `action` | `event.action` | as-is |
| 5 | `actor.id` | `event.actor.id` | as-is |
| 6 | `actor.type` | `event.actor.type` | as-is |
| 7 | `actor.name` | `event.actor.name` | as-is (may be empty) |
| 8 | `actor.roles` | `event.actor.roles` | `strings.Join(roles, ";")` |
| 9 | `target.id` | `event.target.id` | as-is |
| 10 | `target.type` | `event.target.type` | as-is |
| 11 | `target.name` | `event.target.name` | as-is (may be empty) |
| 12 | `result.status` | `event.result.status` | as-is |
| 13 | `result.reason` | `event.result.reason` | as-is (may be empty) |
| 14 | `source.service` | `event.source.service` | as-is |
| 15 | `source.instance` | `event.source.instance` | as-is (may be empty) |
| 16 | `correlationId` | `event.correlationId` | as-is (may be empty) |
| 17 | `metadata` | `event.metadata` | `json.Marshal(map)`; nil/empty → `{}` |

All cells pass through `encoding/csv`, which RFC 4180-quotes any value containing `,`, `"`, `\r`,
or `\n` (FR-008). An export with zero matches emits **only** the header row (FR-009).

## JSONL Output Contract (FR-007)

Each matching event is emitted as its **original on-disk line** + `\n`, byte-for-byte identical to
the source record (raw passthrough; no re-marshal). An export with zero matches emits an empty
body (FR-009). Re-importing the output reproduces identical records (SC-003).

## Entity Relationships

```text
HTTP request (query string)
   ├── format       → export.ExportFormat → export.Encoder (csv | jsonl)
   └── filters      → query.ParseFilter   → query.Filter
                                              │
                          query.Reader.Read(ctx, Filter, yield) ── scans ──> audit-*.jsonl
                                              │                                  │
                                              └── yield(event, raw) per match ───┘
                                                       │
                                              export.Encoder.WriteEvent → http.ResponseWriter (+ Flush)
```

## Configuration Additions

| Key | Type | Default | Used by | Description |
|-----|------|---------|---------|-------------|
| `query.max_window` | `time.Duration` | `168h` (7 days) | `ParseFilter` | Hard cap on `to - from`; no request can bypass it (SC-005). Shared with #25. |

`FileReader` reuses the existing `audit.output_dir` (no new key). No manifest change is required;
the default preserves the 7-day cap from issue #26.
