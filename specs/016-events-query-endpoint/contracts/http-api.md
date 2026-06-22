# HTTP API Contract: Audit Event Query

**Version**: 1.0
**Service**: `client-auditor`
**Base Path**: `/v1`
**Authentication**: Follows the existing auditor route model (service-mesh deferral; no new
auth introduced by this feature — see plan §Security & Auth and feature 001 Board Q-1).

This contract adds a single read endpoint to the auditor. The existing ingest endpoints
(`POST /v1/events`, `POST /v1/events/batch`) and `GET /healthz` are unchanged.

---

## GET /v1/events — Query Audit Events

Returns stored audit events matching the supplied filters, paginated. Supports a default
**backward** mode (newest-first, walk to older events) and a **forward** live-tail mode
(`after_id`, returns only strictly-newer events oldest-first).

### Query Parameters

| Param           | Type    | Required | Default | Notes                                                                        |
|-----------------|---------|----------|---------|------------------------------------------------------------------------------|
| `start`         | RFC3339 | **Yes**  | —       | Inclusive start of the time range (FR-003).                                  |
| `end`           | RFC3339 | **Yes**  | —       | Inclusive end of the time range (FR-003). `end - start ≤ 7 days` (FR-004).   |
| `actor_type`    | string  | No       | —       | Exact match on `actor.type`.                                                 |
| `actor_id`      | string  | No       | —       | Exact match on `actor.id`.                                                   |
| `actor_name`    | string  | No       | —       | Exact match on `actor.name`.                                                 |
| `action`        | string  | No       | —       | Exact match on `action`.                                                     |
| `target_type`   | string  | No       | —       | Exact match on `target.type`.                                                |
| `target_id`     | string  | No       | —       | Exact match on `target.id`.                                                  |
| `target_name`   | string  | No       | —       | Exact match on `target.name`.                                                |
| `result_status` | string  | No       | —       | Exact match on `result.status`.                                             |
| `correlation_id`| string  | No       | —       | Exact match on `correlationId` (powers group-by-correlation, FR-078).       |
| `source_service`| string  | No       | —       | Exact match on `source.service`.                                            |
| `page_size`     | int     | No       | `50`    | Max events returned. Values `> 500` are **clamped** to `500`; `≤ 0` → `50`. |
| `cursor`        | string  | No       | —       | Opaque **backward** pagination token. Mutually exclusive with `after_id`.    |
| `after_id`      | string  | No       | —       | Opaque **forward** live-tail marker. Mutually exclusive with `cursor`.       |

- All supplied filters combine with **AND**. Omitted filters are not applied.
- `cursor` and `after_id` are opaque tokens obtained from a prior response's `next_cursor`
  (see "Cursor semantics"). Clients MUST treat them as opaque.
- The filter parameters listed above (`start`/`end` and all field filters) are the **canonical names**
  shared with `GET /v1/events/export` (`017-events-export-endpoint`). Both endpoints are parsed by
  `internal/auditor/query.ParseFilter` — the single source of truth. Pagination params (`cursor`,
  `after_id`, `page_size`) and `format` are endpoint-specific and not shared.

### Example request — backward (first page)

```
GET /v1/events?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&actor_type=agent&result_status=denied&page_size=50
```

### Example request — backward (next/older page)

```
GET /v1/events?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&actor_type=agent&result_status=denied&page_size=50&cursor=MjAyNi0wNi0yMFQxMDozMDowMC4xMjNafGFiYy0xMjM
```

### Example request — forward live-tail

```
GET /v1/events?start=2026-06-21T00:00:00Z&end=2026-06-21T12:00:00Z&after_id=MjAyNi0wNi0yMVQwODowMDowMFp8ZGVmLTQ1Ng
```

---

### Response 200 OK

```json
{
  "items": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "timestamp": "2026-06-20T10:30:00.123Z",
      "schemaVersion": "1.0",
      "action": "secret.read",
      "actor": { "id": "agent-001", "type": "agent", "name": "SecretBot", "roles": ["reader"] },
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

- `items` — events for this page (full `Event` shape, identical to the ingest schema).
  - **Backward** mode: ordered `timestamp DESC, id DESC` (newest-first, FR-005).
  - **Forward** mode: ordered `timestamp ASC, id ASC` (oldest-first, for prepend, FR-007).
- `next_cursor` — token for the next page in the same direction (FR-006/FR-009). See below.
- `elapsed_ms` — server-measured query duration in milliseconds (FR-009).

### Cursor semantics

| Mode     | `next_cursor` value                                   | When empty (`""`)                          |
|----------|-------------------------------------------------------|--------------------------------------------|
| Backward | Position of the **oldest** item on the page           | No further (older) results in window (FR-006/FR-011) |
| Forward  | Position of the **newest** item returned              | Never empty — on a no-new-events poll it **echoes** the supplied `after_id` (FR-010) |

- **Backward paging**: pass the returned `next_cursor` back as `cursor` to fetch older
  events. Stop when `next_cursor` is `""`.
- **Forward live-tail**: to begin tailing after the newest event currently shown, take the
  `next_cursor` from a first backward query and pass it as `after_id`; then repeatedly pass
  each response's `next_cursor` as the next `after_id`. Each event is returned **exactly
  once** across successive polls (FR-010).

### Response 200 OK — empty result (filters match nothing)

```json
{ "items": [], "next_cursor": "", "elapsed_ms": 3 }
```

A query that matches no events is a success, not an error (FR-011).

---

### Error responses

All errors use the existing `client-auditor` error shape:

```json
{ "error": "<code>", "message": "<human readable>" }
```

| HTTP | `error` code           | Cause                                                              |
|------|------------------------|-------------------------------------------------------------------|
| 400  | `time_range_required`  | `start` and/or `end` missing (FR-003, SC-004).                    |
| 400  | `invalid_time_range`   | `start`/`end` unparseable, or `start > end`.                      |
| 400  | `window_too_large`     | `end - start > 7 days` (FR-004, SC-004).                          |
| 400  | `invalid_page_size`    | `page_size` not an integer. (Valid-but-over-max is clamped, not 400.) |
| 400  | `conflicting_cursor`   | both `cursor` and `after_id` supplied.                            |
| 400  | `invalid_cursor`       | `cursor`/`after_id` malformed or stale (edge case).              |
| 500  | `internal_error`       | unexpected filesystem/decode error during scan.                  |

**Example 400** (missing range):

```json
{ "error": "time_range_required", "message": "start and end query parameters are required" }
```

**Example 400** (window too large):

```json
{ "error": "window_too_large", "message": "time range must not exceed 7 days" }
```

---

## Contract Test Checklist (drives unit + system tests)

- [ ] Missing `start`/`end` → `400 time_range_required`; never returns data (SC-004).
- [ ] `end-start > 7d` → `400 window_too_large`; never returns data (SC-004).
- [ ] Each of the 11 filters, alone and combined, returns exactly matching events (SC-002).
- [ ] Backward default order is `timestamp DESC, id DESC` (FR-005).
- [ ] Backward cursor walk returns every event exactly once, no gaps/dupes (SC-001).
- [ ] `page_size > 500` clamped to 500; `page_size ≤ 0` → 50 (FR-008).
- [ ] Forward `after_id` returns only `(ts,id) > marker`, ascending (FR-007, SC-003).
- [ ] Forward empty poll → `items: []`, `next_cursor` echoes `after_id` (FR-010).
- [ ] Forward repeated polls during ingestion deliver each event once (FR-010, SC-003).
- [ ] `cursor` + `after_id` together → `400 conflicting_cursor`.
- [ ] Malformed `cursor`/`after_id` → `400 invalid_cursor` (no silent page-1 reset).
- [ ] No-match query → `200 { items: [], next_cursor: "", ... }` (FR-011).
- [ ] Response always includes `elapsed_ms` (FR-009).
- [ ] Route uses the shared middleware chain — request id, logging, recovery, OTel (FR-014).
