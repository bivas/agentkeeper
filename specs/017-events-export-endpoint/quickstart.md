# Quickstart: Streaming Audit Event Export

Validation guide for `GET /v1/events/export`. See `plan.md` for design, `contracts/` for the
request/response and format contracts, and `data-model.md` for entities.

## Prerequisites

- Go 1.26+ (per `go.mod`)
- Make
- Docker (for the Testcontainers system tests; build the image first — see below)
- `jq` and a CSV-aware tool (optional, for manual inspection)

## Build

```bash
make build
```

## Run locally

```bash
./bin/client-auditor --config deploy/config.yaml
# default listener :8088, audit dir from audit.output_dir, window cap query.max_window (default 168h)
```

Seed a couple of events so there is something to export:

```bash
curl -s -X POST http://localhost:8088/v1/events \
  -H "Content-Type: application/json" \
  -d '{"schemaVersion":"1.0","action":"secret.read","actor":{"id":"agent-001","type":"agent","name":"SecretBot","roles":["reader","writer"]},"target":{"id":"secret-42","type":"secret","name":"db-password"},"result":{"status":"success"},"source":{"service":"secret-broker","instance":"pod-abc123"},"correlationId":"req-789","metadata":{"environment":"production"}}'
```

## Validate the happy paths

Use a window that contains the seeded events (replace the dates as needed).

### CSV export (US1 + US2)

```bash
curl -s -OJ "http://localhost:8088/v1/events/export?format=csv&from=2026-06-21T00:00:00Z&to=2026-06-22T00:00:00Z"
# Expect: a downloaded audit-export.csv with the 17-column header (contracts/export-formats.md)
head -1 audit-export.csv
# id,timestamp,schemaVersion,action,actor.id,actor.type,actor.name,actor.roles,target.id,target.type,target.name,result.status,result.reason,source.service,source.instance,correlationId,metadata
```

Expected outcomes:
- `Content-Type: text/csv; charset=utf-8`, `Content-Disposition: attachment`.
- Header row present; one row per matching event; `actor.roles` joined by `;`; `metadata` is a
  JSON object in a single quoted cell.

### JSONL export (US2 — lossless)

```bash
curl -s "http://localhost:8088/v1/events/export?format=jsonl&from=2026-06-21T00:00:00Z&to=2026-06-22T00:00:00Z" -o audit-export.jsonl
# Expect: Content-Type: application/x-ndjson; each line == the on-disk record
diff <(jq -c . audit-export.jsonl) <(cat /var/lib/agentkeeper/audit/audit-*.jsonl | jq -c 'select(.timestamp>="2026-06-21T00:00:00Z" and .timestamp<="2026-06-22T00:00:00Z")')
```

Expected: JSONL lines round-trip 1:1 with the stored records (SC-003).

### Empty result (FR-009)

```bash
# A window with no events:
curl -s -D - "http://localhost:8088/v1/events/export?format=csv&from=2000-01-01T00:00:00Z&to=2000-01-02T00:00:00Z" -o empty.csv
wc -l empty.csv     # CSV: header row only
curl -s "http://localhost:8088/v1/events/export?format=jsonl&from=2000-01-01T00:00:00Z&to=2000-01-02T00:00:00Z"   # JSONL: empty body, 200
```

## Validate the rejection paths (FR-010 / SC-005)

```bash
# Unsupported format -> 400 unsupported_format
curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8088/v1/events/export?format=xml&from=2026-06-21T00:00:00Z&to=2026-06-22T00:00:00Z"

# Missing time range -> 400 missing_range
curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8088/v1/events/export?format=csv"

# Window over cap (8 days > 168h) -> 400 window_too_large
curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8088/v1/events/export?format=csv&from=2026-06-10T00:00:00Z&to=2026-06-18T00:01:00Z"
```

All three return `400` with a JSON error body and **no** file content.

## Validate streaming / bounded memory (US3 — SC-004)

- Ingest a large batch (e.g. thousands of events via `POST /v1/events/batch`).
- Request a CSV/JSONL export and confirm bytes begin arriving promptly (e.g. `curl --no-buffer`
  shows incremental output) rather than after a long pause.
- The system test `tests/system/us3_export_streaming_test.go` asserts incremental flow and that
  peak memory does not scale with the match count.

## Run tests

```bash
# Unit tests (filter parse/match, csv/jsonl encoders, reader streaming, handler)
make test-unit

# System tests (Testcontainers). Build the auditor image first:
make docker-build-auditor
make test-system

# Full pipeline
make fmt && make lint && make test && make vulncheck && make build
```

## What "done" looks like (issue #26)

- [ ] `GET /v1/events/export` route registered; both `csv` and `jsonl` formats work.
- [ ] Streaming verified — no full-set buffering (US3 system test).
- [ ] Correct `Content-Type` + `Content-Disposition: attachment` per format.
- [ ] CSV columns exactly match FR-126 order with RFC-safe escaping.
- [ ] JSONL output is 1:1 lossless vs. the on-disk format.
- [ ] 7-day window cap enforced server-side; over-cap/missing-range/unknown-format → 400.
- [ ] Unit tests for the CSV/JSONL encoders + filter; one system test per user story.
