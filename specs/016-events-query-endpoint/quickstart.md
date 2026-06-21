# Quickstart: Audit Event Query API

**Feature Branch**: `016-events-query-endpoint`
**Date**: 2026-06-21

A runnable validation guide for the new `GET /v1/events` read endpoint on the
`client-auditor`. For field-level detail see `data-model.md`, `contracts/http-api.md`, and
`contracts/query-engine.md`. This guide is a validation/run reference only — implementation
lives in `tasks.md` and the code.

## Prerequisites

- Go 1.26+ (`go version`).
- Docker running (for Testcontainers system tests).
- Repo dependencies installed (`go mod download`). **No new modules** are added by this
  feature.

## Build & quality gates

```bash
make fmt        # gofmt + goimports
make lint       # golangci-lint
make test-unit  # unit tests (pkg/audit + internal/auditor/transport/http)
make test-system# Testcontainers system tests (US1/US2/US3)
make vulncheck  # govulncheck
make build      # compile client-auditor
```

## Run the auditor locally

```bash
# Point the auditor at a scratch audit dir (it writes AND reads this dir).
cat > /tmp/auditor.yaml <<'YAML'
audit:
  output_dir: /tmp/agentkeeper-audit
  fsync_per_event: true
server:
  address: ":8088"
log:
  level: info
YAML

go run ./cmd/client-auditor --config /tmp/auditor.yaml
```

## Seed a few events (existing ingest endpoint)

```bash
curl -s -XPOST localhost:8088/v1/events -H 'Content-Type: application/json' -d '{
  "schemaVersion":"1.0","action":"secret.read",
  "actor":{"id":"agent-001","type":"agent","name":"SecretBot"},
  "target":{"id":"secret-42","type":"secret","name":"db-password"},
  "result":{"status":"denied","reason":"not authorized"},
  "source":{"service":"secret-broker"},
  "correlationId":"req-789"
}'
```

(Repeat with varied `actor`, `result.status`, `correlationId`, etc. to exercise filters.)

## Scenario 1 — Query with filters + backward paging (US-1)

```bash
START=$(date -u -v-1d +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '1 day ago' +%Y-%m-%dT%H:%M:%SZ)
END=$(date -u +%Y-%m-%dT%H:%M:%SZ)

curl -s "localhost:8088/v1/events?start=$START&end=$END&actor_type=agent&result_status=denied&page_size=50" | jq
```

**Expected**: `200` with `items` newest-first (`timestamp DESC, id DESC`), a `next_cursor`,
and `elapsed_ms`. To page to older events, resend with `&cursor=<next_cursor>`; stop when
`next_cursor` is `""`. Every event appears exactly once across the walk (SC-001).

**Validate rejections (SC-004)**:

```bash
# Missing range -> 400 time_range_required
curl -s -o /dev/null -w '%{http_code}\n' "localhost:8088/v1/events?actor_type=agent"

# Window > 7 days -> 400 window_too_large
curl -s "localhost:8088/v1/events?start=2026-06-01T00:00:00Z&end=2026-06-21T00:00:00Z" | jq
```

## Scenario 2 — Live-tail with `after_id` (US-2)

```bash
# 1) First backward query; capture the newest position as the tail marker.
MARKER=$(curl -s "localhost:8088/v1/events?start=$START&end=$END&page_size=50" | jq -r .next_cursor)

# 2) Ingest a new event (repeat the POST above), then tail:
curl -s "localhost:8088/v1/events?start=$START&end=$END&after_id=$MARKER" | jq
```

**Expected**: only events **strictly newer** than the marker, ordered oldest-to-newest
(for prepend). With no new events, `items: []` and `next_cursor` echoes the marker. Polling
repeatedly during ingestion delivers each event exactly once (SC-003).

## Scenario 3 — Precise filtering across the 11 filters (US-3)

```bash
curl -s "localhost:8088/v1/events?start=$START&end=$END\
&actor_type=agent&actor_id=agent-001&action=secret.read\
&target_type=secret&result_status=denied&source_service=secret-broker\
&correlation_id=req-789" | jq
```

**Expected**: only events satisfying **all** filters within the window (AND semantics,
SC-002). A `correlation_id`-only query returns all events sharing that id (group-by-
correlation, FR-078).

## Automated validation (authoritative)

Unit + system tests are the source of truth for the checklist in `contracts/http-api.md`:

```bash
go test ./pkg/audit/...                          # query domain + file-scan engine
go test ./internal/auditor/transport/http/...    # handler with mock Querier
make test-system                                 # US1/US2/US3 Testcontainers
```

## Done-when (maps to issue #25 acceptance AC-11)

- [ ] `GET /v1/events` registered and served via the shared middleware chain.
- [ ] All 11 filters work, alone and combined.
- [ ] `time_range` required + 7-day cap enforced.
- [ ] Backward cursor paging on `(timestamp DESC, id DESC)`, exactly-once.
- [ ] `after_id` forward live-tail in ascending order, exactly-once.
- [ ] File-scan engine behind the `Querier` interface (swap-ready).
- [ ] §201 cross-reference note added to `specs/001-client-auditor/spec.md` (FR-015).
- [ ] All make gates pass (`fmt`, `lint`, `test`, `test-system`, `vulncheck`).
