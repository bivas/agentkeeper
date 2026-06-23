# Phase 1 Data Model: Operator Dashboard BFF — Audit Endpoints

**Feature**: `025-bff-audit` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

The BFF is a **stateless, thin fan-out** — it stores nothing and owns no schema. The "entities"
below are therefore **pass-through shapes** (what crosses the wire) and the small **internal
collaborators** this slice introduces. The authoritative event/query/export shapes live in the
`client-auditor` contracts (016 / 017); this slice forwards them unchanged (see
[research.md](./research.md) Decisions 1, 3, 4). Nothing here is persisted.

---

## 1. Pass-through wire shapes

### 1.1 Audit Event (relayed, not redefined)

The event JSON shape is **owned by `client-auditor`** and relayed verbatim by the query and
export endpoints. The BFF does not parse individual event fields. Canonical shape (016
`contracts/http-api.md` §Response):

```json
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
```

- **Filter dimensions** (relayed as query params, never stored): actor (type/id/name), action,
  target (type/id/name), result status, correlation id, source service, time range.
- **Validation**: performed entirely downstream (`internal/auditor/query.ParseFilter`). The BFF
  applies none.

### 1.2 Event Query (request → response)

A filtered, paged read. The BFF forwards the **raw query string** and relays the response body.

**Request query parameters** (forwarded verbatim; canonical names per 016 contract):

| Param | Forwarded? | Notes |
|-------|-----------|-------|
| `start`, `end` | yes | required time window (downstream-validated, ≤ 7 days) |
| `actor_type`, `actor_id`, `actor_name` | yes | exact-match filters |
| `action` | yes | exact-match |
| `target_type`, `target_id`, `target_name` | yes | exact-match |
| `result_status` | yes | exact-match |
| `correlation_id` | yes | exact-match (group-by-correlation) |
| `source_service` | yes | exact-match |
| `page_size` | yes | default 50, clamp 500 (downstream) |
| `cursor` | yes | backward (older) pagination token |
| `after_id` | yes | forward live-tail token (mutually exclusive with `cursor`) |

**Response body** (relayed unchanged):

| Field | Type | Source | Requirement |
|-------|------|--------|-------------|
| `items` | array of Audit Event | auditor | FR-001 |
| `next_cursor` | string (opaque, `""` when exhausted) | auditor | FR-002 |
| `elapsed_ms` | integer | auditor (server-measured) | FR-003 |

**State / ordering**: there is no BFF-side state. Backward mode → `timestamp DESC, id DESC`;
forward (`after_id`) mode → `timestamp ASC, id ASC`; a no-new-events forward poll → `items: []`
with `next_cursor` echoing the supplied `after_id`. All of this is the auditor's behavior, passed
through (FR-002, FR-009).

### 1.3 Export Stream (request → streamed file)

A downloadable file matching the same filters, streamed through the BFF.

**Request query parameters**: the Event-Query filter set (§1.2, minus `cursor`/`after_id`/
`page_size`) **plus** `format` (`csv` | `jsonl`), all forwarded verbatim.

**Response (success, `200`)** — streamed, never buffered (FR-005):

| Response attribute | Value | Requirement |
|--------------------|-------|-------------|
| `Content-Type` | preserved from auditor (`text/csv; charset=utf-8` or `application/x-ndjson`) | FR-006 |
| `Content-Disposition` | preserved from auditor (`attachment; filename="audit-export.<ext>"`) | FR-006 |
| `Content-Length` | **absent** (chunked) | FR-005 |
| body | byte-for-byte copy of the auditor's stream | FR-004 |

**No-match**: relayed as the auditor sends it — `200` with a header-only CSV / empty JSONL body
(FR-009).

---

## 2. Internal collaborators (this slice's new code)

These are the narrow seams introduced in the `dashboard-api` service for the audit slice. They
hold no durable state.

### 2.1 `AuditBackend` (interface — the downstream seam)

The handler-facing boundary to `client-auditor`. Introduced per Constitution Principle IV
(meaningful seam: a downstream provider) to enable test doubles.

| Method | Purpose | Maps to |
|--------|---------|---------|
| `Query(ctx, rawQuery) (status int, header http.Header, body io.ReadCloser, err error)` | fan out a filtered query | `GET /v1/events?<rawQuery>` |
| `Export(ctx, rawQuery) (status int, header http.Header, body io.ReadCloser, err error)` | open the export stream | `GET /v1/events/export?<rawQuery>` |

- Returns the raw response stream so the handler controls relay/streaming and closing.
- The concrete implementation (`httpAuditBackend`) wraps the foundation's identity-threading
  HTTP transport (research Decision 7) and is configured with `base_url` (Decision 9).
- It calls **only read** endpoints — never any ingest path (research Decision 6, FR-007).

### 2.2 `AuditConfig` (config block — additive to `dashboard-api` config)

| Key | Env override | Default | Notes |
|-----|--------------|---------|-------|
| `downstreams.auditor.base_url` | `AGENTKEEPER_DOWNSTREAMS_AUDITOR_BASE_URL` | `http://client-auditor:8088` | in-cluster auditor service (FR-001/004) |
| `downstreams.auditor.timeout` | `AGENTKEEPER_DOWNSTREAMS_AUDITOR_TIMEOUT` | `10s` | bounds the **query** call only; export uses no short deadline (Decision 9) |

> The top-level `dashboard-api` config struct, server block, log block, and loader are owned by
> the foundation (#30). This slice contributes only the `downstreams.auditor` sub-block.

### 2.3 Error relay shape (no new type)

Relayed errors reuse the platform error JSON already emitted by the auditor and shared across
services:

```json
{ "error": "<code>", "message": "<human readable>" }
```

The BFF passes the downstream `error`/`message` and status through unchanged for pre-stream
rejections (research Decisions 2, 4). It introduces one BFF-originated error for the case where
the auditor is **unreachable** (connection refused / DNS / client timeout before any response):

| Condition | BFF status | `error` code | Notes |
|-----------|-----------|--------------|-------|
| downstream unreachable / query timeout | `502 Bad Gateway` | `upstream_unavailable` | distinct from the auditor's own `503 service_unavailable`, which is relayed as-is |

---

## 3. Validation & invariants

| Invariant | Where enforced | Requirement |
|-----------|----------------|-------------|
| Time-range presence + ≤ 7-day window | downstream auditor; BFF relays rejection | FR-008, SC-006 |
| `cursor` / `after_id` mutual exclusivity, opacity | downstream auditor; BFF forwards | FR-002 |
| Export never fully buffered in BFF memory | BFF streaming copy (bounded buffer) | FR-005, SC-003 |
| `Content-Type` + `Content-Disposition` preserved | BFF header copy | FR-006, SC-004 |
| Zero audit events emitted for query/export | BFF structurally unwired from emitter | FR-007, SC-005 |
| Empty match → empty result, not error | downstream auditor; BFF relays `200` | FR-009 |

## 4. Explicitly out of scope (no model)

- No database, cache, or file storage in the BFF (spec: "stores no data").
- No reshaping of the auditor event schema into a dashboard-specific DTO (research Decision 3).
- No BFF-side filter parsing, cursor minting, or window-cap constant (research Decisions 1, 2).
