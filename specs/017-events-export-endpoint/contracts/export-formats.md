# Export Format Contract: CSV & JSONL

**Version**: 1.0
**Feature**: `017-events-export-endpoint`

Defines the byte-level output contracts for both export encodings. The encoders live in
`internal/auditor/export/` and consume `pkg/audit.Event` (plus the raw on-disk line for JSONL).

---

## 1. CSV (`format=csv`) — FR-006 / FR-008 / FR-126

- Media type: `text/csv; charset=utf-8`.
- Produced with Go stdlib `encoding/csv` (RFC 4180 quoting).
- Line terminator: `\r\n` per the `encoding/csv` default (RFC 4180).
- **Row 1 is always the header**, even when there are zero data rows (FR-009).

### Column order (exact — 17 columns)

```text
id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata
```

### Per-column encoding

| # | Column | Value | Notes |
|---|--------|-------|-------|
| 1 | `id` | `event.id` | |
| 2 | `timestamp` | `event.timestamp` formatted RFC3339Nano (UTC) | matches on-disk encoding |
| 3 | `schemaVersion` | `event.schemaVersion` | |
| 4 | `action` | `event.action` | |
| 5 | `actor.id` | `event.actor.id` | |
| 6 | `actor.type` | `event.actor.type` | |
| 7 | `actor.name` | `event.actor.name` | empty cell if absent |
| 8 | `actor.roles` | `strings.Join(event.actor.roles, ";")` | empty cell if no roles |
| 9 | `target.id` | `event.target.id` | |
| 10 | `target.type` | `event.target.type` | |
| 11 | `target.name` | `event.target.name` | empty cell if absent |
| 12 | `result.status` | `event.result.status` | |
| 13 | `result.reason` | `event.result.reason` | empty cell if absent |
| 14 | `source.service` | `event.source.service` | |
| 15 | `source.instance` | `event.source.instance` | empty cell if absent |
| 16 | `correlationId` | `event.correlationId` | empty cell if absent |
| 17 | `metadata` | `json.Marshal(event.metadata)` | `{}` when nil/empty; JSON object as a single text cell |

### Escaping (FR-008)

`encoding/csv` quotes any field containing the delimiter (`,`), a double quote (`"`), CR (`\r`), or
LF (`\n`); embedded quotes are doubled (`"` → `""`). The `metadata` JSON cell — which contains `"`
— is therefore wrapped in quotes with doubled inner quotes, keeping the file parseable.

### Example (1 header + 1 data row)

```text
id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata
e7c1...,2026-06-21T10:30:00Z,1.0,client.create,op-7,operator,Dana,admin;auditor,client-9,client,billing,denied,"insufficient, permissions",client-admin,pod-1,req-42,"{""ip"":""10.0.0.1""}"
```

(Note: the `result.reason` value `insufficient, permissions` is quoted because it contains a comma.)

### Empty export (FR-009)

```text
id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata
```

(header row only)

---

## 2. JSONL (`format=jsonl`) — FR-007 / SC-003

- Media type: `application/x-ndjson`.
- **Lossless raw passthrough**: each emitted line is the **exact bytes** of the matching on-disk
  record (as written by `pkg/audit.FileWriter`), followed by a single `\n`. The encoder does
  **not** re-marshal the decoded `Event`.
- Ordering: chronological (file lexicographic order = date/sequence order; append order within a
  file).
- Round-trip guarantee (SC-003): feeding the export back through the auditor's record parser
  yields identical `Event` records.

### Example (2 records)

```text
{"id":"e7c1...","timestamp":"2026-06-21T10:30:00Z","schemaVersion":"1.0","action":"client.create","actor":{"id":"op-7","type":"operator","name":"Dana","roles":["admin","auditor"]},"target":{"id":"client-9","type":"client","name":"billing"},"result":{"status":"denied","reason":"insufficient, permissions"},"source":{"service":"client-admin","instance":"pod-1"},"correlationId":"req-42","metadata":{"ip":"10.0.0.1"}}
{"id":"f902...","timestamp":"2026-06-21T10:31:05Z","schemaVersion":"1.0","action":"secret.read","actor":{"id":"agent-1","type":"agent"},"target":{"id":"s-1","type":"secret"},"result":{"status":"success"},"source":{"service":"secret-broker"}}
```

### Empty export (FR-009)

Empty body (zero bytes), `200 OK`.

---

## 3. Streaming guarantees (both formats) — FR-005 / FR-084 / SC-004

- Bytes are flushed incrementally as events are matched; the server holds at most one event +
  fixed I/O buffers in memory regardless of total match count.
- For CSV, `csv.Writer` is flushed per row (or small cadence) then `http.Flusher.Flush()`; for
  JSONL each raw line is written and flushed.
- No `Content-Length` is sent; the response is chunked.
