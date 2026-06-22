# HTTP API Contract: Operator Dashboard BFF — Audit Endpoints

**Version**: 1.0
**Service**: `dashboard-api` (Operator Dashboard backend-for-frontend)
**Base Path**: `/api/audit`
**Authentication / identity**: Operator identity is extracted by the foundation's
operator-identity middleware (`pkg/httpmw.OperatorIdentity`) from the inbound request and
**threaded downstream** on every fan-out call (research Decision 7). These endpoints are
**read-only** and emit **no audit event** (FR-007).

This contract adds two read endpoints to the `dashboard-api` service. The service skeleton,
router, shared middleware chain, config loader, and identity middleware are provided by the **BFF
meta/identity foundation (#30, `022-bff-meta-identity`)**; this slice registers the two routes
below and the `downstreams.auditor` config block.

Both endpoints are **thin fan-outs** to `client-auditor`:

| BFF endpoint | Downstream (`client-auditor`) | Downstream contract |
|--------------|-------------------------------|---------------------|
| `GET /api/audit/events` | `GET /v1/events` | `specs/016-events-query-endpoint/contracts/http-api.md` |
| `GET /api/audit/events/export` | `GET /v1/events/export` | `specs/017-events-export-endpoint/contracts/http-export-api.md` |

> **Forwarding rule (research Decision 1)**: the BFF forwards the inbound **raw query string
> verbatim** to the downstream. It does not parse, rename, validate, or re-serialize any filter,
> cursor, `page_size`, or `format` parameter. The canonical parameter set is therefore the
> downstream's (016/017); it is summarized here for the dashboard's convenience, not redefined.

---

## GET /api/audit/events — Query Audit Events

Fan-out of `GET /v1/events`. Returns matching events, a continuation cursor, and the query's
elapsed time. Supports backward pagination (`cursor`) and forward live-tail (`after_id`).

### Query parameters (forwarded verbatim)

| Param | Required | Notes |
|-------|----------|-------|
| `start`, `end` | **Yes** | RFC3339 window; `end - start ≤ 7 days` (downstream-enforced) |
| `actor_type`, `actor_id`, `actor_name` | No | exact-match |
| `action` | No | exact-match |
| `target_type`, `target_id`, `target_name` | No | exact-match |
| `result_status` | No | exact-match |
| `correlation_id` | No | exact-match |
| `source_service` | No | exact-match |
| `page_size` | No | default 50, clamp 500 (downstream) |
| `cursor` | No | backward token; mutually exclusive with `after_id` |
| `after_id` | No | forward live-tail token; mutually exclusive with `cursor` |

### Response `200 OK` (body relayed unchanged from the auditor)

```json
{
  "items": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "timestamp": "2026-06-20T10:30:00.123Z",
      "schemaVersion": "1.0",
      "action": "secret.read",
      "actor":  { "id": "agent-001", "type": "agent", "name": "SecretBot", "roles": ["reader"] },
      "target": { "id": "secret-42", "type": "secret", "name": "db-password" },
      "result": { "status": "denied", "reason": "not authorized" },
      "source": { "service": "secret-broker", "instance": "pod-abc123" },
      "correlationId": "req-789",
      "metadata": { "environment": "production" }
    }
  ],
  "next_cursor": "MjAyNi0wNi0yMFQxMDozMDowMC4xMjNafDU1MGU4NDAw",
  "elapsed_ms": 12
}
```

- `items` — full event shape, identical to the auditor (FR-001).
- `next_cursor` — opaque continuation token; `""` when no further results in backward mode; in
  forward mode echoes the supplied `after_id` on a no-new-events poll (FR-002).
- `elapsed_ms` — the auditor's server-measured query duration, relayed (FR-003).

**No-match** → `200` with `{ "items": [], "next_cursor": "", "elapsed_ms": <n> }` (FR-009).

**Live-tail** (User Story 2): pass a prior response's `next_cursor` as `after_id`; only strictly
newer events are returned, oldest-first; an idle poll returns `items: []` and is not an error
(SC-002).

### Error responses (relayed from the auditor unless noted)

| HTTP | `error` | Origin | Cause |
|------|---------|--------|-------|
| 400 | `time_range_required` | auditor (relayed) | `start`/`end` missing |
| 400 | `invalid_time_range` | auditor (relayed) | unparseable or `start > end` |
| 400 | `window_too_large` | auditor (relayed) | window > 7 days (FR-008) |
| 400 | `invalid_page_size` | auditor (relayed) | `page_size` not an integer |
| 400 | `conflicting_cursor` | auditor (relayed) | both `cursor` and `after_id` supplied |
| 400 | `invalid_cursor` | auditor (relayed) | malformed/stale cursor |
| 500 | `internal_error` | auditor (relayed) | downstream scan error |
| **502** | **`upstream_unavailable`** | **BFF** | auditor unreachable / query timeout (data-model §2.3) |

Error body shape: `{ "error": "<code>", "message": "<human readable>" }`.

---

## GET /api/audit/events/export — Streaming Export

Fan-out of `GET /v1/events/export`. Streams the matching events as a downloadable file. The
response is **streamed through without buffering** the full result set in BFF memory (FR-005),
and the auditor's `Content-Type` and `Content-Disposition` are **preserved** (FR-006).

### Query parameters (forwarded verbatim)

The Event-Query filter set above (minus `cursor` / `after_id` / `page_size`) **plus**:

| Param | Required | Notes |
|-------|----------|-------|
| `format` | **Yes** | `csv` \| `jsonl`; any other/absent → relayed `400 unsupported_format` |

### Success — `200 OK` (streamed)

| Response header | Value | Note |
|-----------------|-------|------|
| `Content-Type` | preserved from auditor (`text/csv; charset=utf-8` or `application/x-ndjson`) | FR-006 |
| `Content-Disposition` | preserved from auditor (`attachment; filename="audit-export.<ext>"`) | FR-006; dashboard may override filename client-side |
| `Content-Length` | **omitted** → chunked | FR-005 |

Body: byte-for-byte copy of the auditor's stream (FR-004). **Empty result** → `200` with a
header-only CSV / empty JSONL body, relayed as the auditor sends it (FR-009).

### Pre-stream error responses (before any body byte; `Content-Type: application/json`)

These keep their correct HTTP status because the BFF inspects the downstream status before
writing the client response (research Decision 4):

| HTTP | `error` | Origin | Cause |
|------|---------|--------|-------|
| 400 | `unsupported_format` | auditor (relayed) | `format` missing or not `csv`/`jsonl` |
| 400 | `missing_range` | auditor (relayed) | `start`/`end` absent |
| 400 | `invalid_timestamp` | auditor (relayed) | `start`/`end` not RFC3339 |
| 400 | `invalid_range` | auditor (relayed) | `start` after `end` |
| 400 | `window_too_large` | auditor (relayed) | window over cap (FR-008, SC-006) |
| 503 | `service_unavailable` | auditor (relayed) | audit store unreadable |
| **502** | **`upstream_unavailable`** | **BFF** | auditor unreachable before any response |

> **Note — error-vocabulary divergence is intentional (verbatim relay).** The query path and the
> export path return **different `error` codes for the same logical "missing/invalid time range"**:
> the query relays the 016 vocabulary (`time_range_required`, `invalid_time_range`) while the export
> relays the 017 vocabulary (`missing_range`, `invalid_timestamp`, `invalid_range`). This drift is
> **inherited from the two distinct downstream contracts and is correct by design** — the BFF relays
> each downstream's error body verbatim (research Decisions 1–2) and deliberately does **not**
> normalize the codes into a shared vocabulary. The HTTP **status** (`400`) is consistent across both
> paths; only the `error` string differs. Dashboard clients MUST treat each endpoint's `error` codes
> independently and not assume a unified set. (No behavioral change — documentation only.)

### Mid-stream failure (research Decision 5)

If the downstream stream fails **after** `200` + the first bytes have been sent to the client,
the BFF **aborts the client connection** (`panic(http.ErrAbortHandler)` → no terminating chunk),
logs `audit.export.proxy_read_error` (with request id), and increments
`bff_audit_export_total{outcome="error"}`. The client observes a **broken/incomplete** download
and cannot mistake the truncated file for a complete one (spec Edge Cases). The status remains
`200` (already committed).

---

## Cross-cutting

- **No audit-of-audit** (FR-007 / SC-005): neither endpoint emits any audit event; the audit
  handlers are structurally unwired from any emitter and call only the auditor's **read**
  endpoints (research Decision 6).
- **Middleware**: both routes use the shared `dashboard-api` chain — request id, structured
  logging, panic recovery, OTel metrics + tracing — and the operator-identity middleware
  (foundation #30).
- **Identity threading**: operator-identity headers + W3C trace context are forwarded on every
  fan-out (research Decision 7).
- **Window cap** (FR-008 / SC-006): enforced once, downstream; the BFF relays the rejection — it
  defines no cap of its own.

---

## Contract Test Checklist (drives unit + system tests)

**Query (`GET /api/audit/events`)**
- [ ] Filters + `page_size` + `cursor` forwarded verbatim; matching events + `next_cursor` +
      `elapsed_ms` relayed (FR-001/002/003, SC-001).
- [ ] More-results case yields a non-empty `next_cursor` for the next page (US1 AC2).
- [ ] `after_id` live-tail returns only strictly-newer events; idle poll → `items: []`, not an
      error (FR-002, SC-002, US2 AC1/AC2).
- [ ] No-match → `200 { items: [], next_cursor: "" }` (FR-009).
- [ ] `window_too_large` (and other auditor 400s) relayed with status + body intact (FR-008).
- [ ] Auditor unreachable → `502 upstream_unavailable` (data-model §2.3).
- [ ] **Zero audit events emitted** by the query (FR-007, SC-005).

**Export (`GET /api/audit/events/export`)**
- [ ] Filters + `format` forwarded; file streamed through for those filters (FR-004, US3 AC1).
- [ ] Large result set streams without the BFF buffering the full set — memory roughly constant
      (FR-005, SC-003), asserted via an allocation/peak-memory check independent of event count.
- [ ] `Content-Type` and `Content-Disposition` preserved for both formats (FR-006, SC-004).
- [ ] Empty result → `200` header-only CSV / empty JSONL (FR-009).
- [ ] Pre-stream rejection (`unsupported_format`, `window_too_large`, …) relayed with correct
      status before any body byte (FR-008).
- [ ] Mid-stream downstream failure → connection aborted (no clean EOF) + logged + metered
      (research Decision 5, spec Edge Cases).
- [ ] **Zero audit events emitted** by the export (FR-007, SC-005).
