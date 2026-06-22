# HTTP API Contract: Audit Event Export

**Version**: 1.0
**Service**: `client-auditor`
**Base Path**: `/v1`
**Authentication**: Deferred to the service mesh (consistent with all `client-auditor` routes; see `specs/001-client-auditor` Board Q-1).
**Consistency note (U1 resolved)**: The filter query parameters are the **same canonical set** as
`GET /v1/events` (`016-events-query-endpoint`). Both endpoints share the single implementation in
`internal/auditor/query.ParseFilter` — neither endpoint re-implements filter parsing. The canonical
parameter names are defined by `016-events-query-endpoint/contracts/http-api.md` and are enforced
here. Any future filter additions or renames MUST be made in `internal/auditor/query` so both
endpoints inherit them automatically.

---

## GET /v1/events/export — Streaming Export

Streams audit events matching the supplied filters as a downloadable file in the selected format.
The response is **streamed incrementally** and the full result set is never buffered server-side
(FR-005 / FR-084).

### Query Parameters

Canonical parameter names shared with `GET /v1/events` (see `016-events-query-endpoint/contracts/http-api.md`).

| Param | Required | Type / Format | Description |
|-------|----------|---------------|-------------|
| `format` | **Yes** | `csv` \| `jsonl` | Output encoding. Any other/absent value → `400 unsupported_format`. |
| `start` | **Yes** | RFC3339 timestamp | Inclusive window start. |
| `end` | **Yes** | RFC3339 timestamp | Inclusive window end. Must be `> start` and `end - start <= max_window` (default 7 days). |
| `action` | No | string | Exact match on `action`. |
| `actor_id` | No | string | Exact match on `actor.id`. |
| `actor_type` | No | string | Exact match on `actor.type` (`client`/`agent`/`operator`/`system`). |
| `actor_name` | No | string | Exact match on `actor.name`. |
| `target_id` | No | string | Exact match on `target.id`. |
| `target_type` | No | string | Exact match on `target.type`. |
| `target_name` | No | string | Exact match on `target.name`. |
| `result_status` | No | string | Exact match on `result.status` (`success`/`denied`/`error`). |
| `source_service` | No | string | Exact match on `source.service`. |
| `correlation_id` | No | string | Exact match on `correlationId`. |

- Multiple filters are AND-combined. Unknown parameters are ignored (forward-compatible).
- The time window cap (`max_window`, default `168h`) is enforced server-side from config; **no
  parameter can bypass it** (SC-005).

### Success — `200 OK` (streamed)

**Response headers**:

| Header | Value (csv) | Value (jsonl) |
|--------|-------------|---------------|
| `Content-Type` | `text/csv; charset=utf-8` | `application/x-ndjson` |
| `Content-Disposition` | `attachment; filename="audit-export.csv"` | `attachment; filename="audit-export.jsonl"` |
| `Transfer-Encoding` | `chunked` (implicit; no `Content-Length`) | `chunked` |

> The `filename` is a server **fallback**. The dashboard overrides it client-side with
> `audit-{YYYYMMDD-HHMMSS}-{format}.{ext}` (spec Assumptions).

**Body (csv)** — header row then one row per event (columns per `export-formats.md`):

```text
id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata
550e8400-e29b-41d4-a716-446655440000,2026-06-21T10:30:00Z,1.0,secret.read,agent-001,agent,SecretBot,reader;writer,secret-42,secret,db-password,success,,secret-broker,pod-abc123,req-789,"{""environment"":""production""}"
```

**Body (jsonl)** — one on-disk record per line, byte-for-byte identical to storage:

```text
{"id":"550e8400-e29b-41d4-a716-446655440000","timestamp":"2026-06-21T10:30:00Z","schemaVersion":"1.0","action":"secret.read","actor":{"id":"agent-001","type":"agent","name":"SecretBot","roles":["reader","writer"]},"target":{"id":"secret-42","type":"secret","name":"db-password"},"result":{"status":"success"},"source":{"service":"secret-broker","instance":"pod-abc123"},"correlationId":"req-789","metadata":{"environment":"production"}}
```

**Empty result (FR-009)**: still `200 OK`.
- csv → header row only.
- jsonl → empty body.

### Error responses (returned **before** any body bytes; `Content-Type: application/json`)

All validation occurs pre-stream so these always carry the correct status. Once streaming starts
the status is `200` and cannot change (see "Mid-stream failures" below).

**`400 Bad Request` — unsupported / missing format**:
```json
{ "error": "unsupported_format", "message": "format must be one of: csv, jsonl" }
```

**`400 Bad Request` — missing time range**:
```json
{ "error": "missing_range", "message": "both start and end are required (RFC3339)" }
```

**`400 Bad Request` — invalid timestamp**:
```json
{ "error": "invalid_timestamp", "message": "start/end must be RFC3339 timestamps" }
```

**`400 Bad Request` — invalid range (`end <= start`)**:
```json
{ "error": "invalid_range", "message": "end must be after start" }
```

**`400 Bad Request` — window over cap (SC-005)**:
```json
{ "error": "window_too_large", "message": "time window exceeds maximum of 168h" }
```

**`503 Service Unavailable` — store unreadable** (e.g. output directory inaccessible):
```json
{ "error": "service_unavailable", "message": "audit store cannot be read" }
```

### Mid-stream failures (§V)

If a read/parse/IO error occurs **after** streaming has begun, the server logs
`audit.export.read_error` (with file + line), increments
`audit_export_requests_total{outcome="error"}`, and terminates the response. The client observes a
truncated download; the HTTP status remains `200` because the body already started. Undecodable or
partial trailing lines are skipped (`audit.export.bad_line_skipped`) rather than aborting.

> Operational note: `server.write_timeout` (default `10s`) bounds the whole response. Very large
> exports may need an increased/disabled write timeout for this route. Default config is unchanged
> in this feature; see `research.md` Decision 7.

### Error Code Summary

| Error Code | HTTP Status | Phase | Description |
|------------|-------------|-------|-------------|
| `unsupported_format` | 400 | pre-stream | `format` missing or not `csv`/`jsonl` |
| `missing_range` | 400 | pre-stream | `start` and/or `end` absent |
| `invalid_timestamp` | 400 | pre-stream | `start`/`end` not RFC3339 |
| `invalid_range` | 400 | pre-stream | `end` not strictly after `start` |
| `window_too_large` | 400 | pre-stream | `to - from` exceeds `query.max_window` |
| `service_unavailable` | 503 | pre-stream | audit store cannot be opened/listed |
| (none — truncated body) | 200 | mid-stream | read error after stream start; logged + metered |

## Observability

- Logs: `audit.export.started`, `audit.export.completed`, `audit.export.rejected`,
  `audit.export.read_error`, `audit.export.bad_line_skipped`.
- Metrics: `audit_export_requests_total{format,outcome}`, `audit_export_rows_total{format}`,
  `audit_export_duration_seconds{format}`; existing `http_request_*` middleware metrics also apply.
- Traces: existing per-request span (`TracingMiddleware`) + a `FileReader.Read` child span.
