# Quickstart & Validation Guide: BFF Audit Endpoints

**Feature**: `025-bff-audit` | **Date**: 2026-06-22

This guide is a **validation runbook**: it proves the Audit slice of the `dashboard-api` BFF
works end-to-end and maps each check to a Success Criterion. It references the
[contract](./contracts/bff-audit-api.md), [data model](./data-model.md), and
[research](./research.md) rather than restating them. It contains **no implementation code**.

> **Branch note**: this slice depends on the BFF meta/identity foundation (#30,
> `022-bff-meta-identity`), which is **not merged into this branch**. To run the full stack you
> need the foundation present (merged or cherry-picked). The **unit tests** for the audit
> handlers (using a fake `AuditBackend`) and the **system test** (which stands up a real
> `client-auditor` as the downstream) are self-contained once the foundation's service skeleton
> is available. See "Prerequisites".

---

## Prerequisites

- Go 1.26+ and Docker (for `system`-tagged tests; gated by `dockerAvailable`).
- The BFF foundation (#30) present in the working tree (provides `cmd/dashboard-api`, the router,
  middleware chain, config loader, and the identity-threading transport).
- A reachable `client-auditor` (real binary, in-cluster Service, or in-process `httptest` server
  wired from `internal/auditor/transport/http.NewRouter`, as the existing auditor system tests
  do).

---

## Build & gate commands

Run from the repository root (these are the constitution's Go gates):

```bash
make fmt
make lint
make test          # unit tests incl. audit handler tests
make test-system   # system tests (Docker-gated)
make vulncheck
make build
```

Expected: all succeed; `dashboard-api` builds with the new audit routes registered.

---

## Configuration

The audit slice adds one config block to the `dashboard-api` config (data-model §2.2):

```yaml
downstreams:
  auditor:
    base_url: "http://client-auditor:8088"   # in-cluster default
    timeout: "10s"                            # query call only; export uses no short deadline
```

Env overrides: `AGENTKEEPER_DOWNSTREAMS_AUDITOR_BASE_URL`,
`AGENTKEEPER_DOWNSTREAMS_AUDITOR_TIMEOUT`.

---

## Scenario 1 — Query the audit trail with filters (User Story 1 · P1)

**Goal**: filters pass through, matching events + continuation cursor + elapsed time come back.

1. Seed the downstream auditor with several events (via its `POST /v1/events`).
2. Call the BFF:

```bash
curl -s "http://localhost:8084/api/audit/events?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&actor_type=agent&result_status=denied&page_size=2"
```

**Expect**: `200` with `{ items: [...matching...], next_cursor: "<token>", elapsed_ms: <n> }`.
- `items` contains only events matching **all** supplied filters.
- `next_cursor` is non-empty when more results exist; following it walks older pages with no
  gaps/dupes.
- `elapsed_ms` is present (the auditor's measured value, relayed).

**Validates**: FR-001, FR-002, FR-003 · **SC-001** · US1 AC1/AC2.

---

## Scenario 2 — Follow new events live (User Story 2 · P2)

**Goal**: a forward cursor returns only newer events; an idle poll is empty, not an error.

1. Run Scenario 1 once; capture `next_cursor` as `T`.
2. Poll with no new events:

```bash
curl -s "http://localhost:8084/api/audit/events?start=...&end=...&after_id=$T"
# Expect: 200 { "items": [], "next_cursor": "<echoes T>", ... }
```

3. Seed one new matching event, then poll again with `after_id=$T`.

**Expect**: only the newer event(s), oldest-first.

**Validates**: FR-002 · **SC-002** · US2 AC1/AC2.

---

## Scenario 3 — Export filtered results, streamed (User Story 3 · P1)

**Goal**: the file streams through without buffering; content type + filename preserved.

```bash
curl -sD - -o /tmp/audit-export.csv \
  "http://localhost:8084/api/audit/events/export?format=csv&start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&result_status=denied"
```

**Expect** (response headers): `200`, `Content-Type: text/csv; charset=utf-8`,
`Content-Disposition: attachment; filename="audit-export.csv"`, **no** `Content-Length` (chunked).
The file body contains exactly the matching events. Repeat with `format=jsonl` →
`Content-Type: application/x-ndjson`, `...filename="audit-export.jsonl"`.

**Streaming / bounded-memory check (SC-003)**: export a large matching window and confirm BFF peak
memory / per-op allocations stay roughly constant regardless of event count (assert via an
allocation benchmark over the relay path, mirroring the auditor's `-benchmem` approach in 017).

**Empty result (FR-009)**: an over-narrow filter → `200`, header-only CSV / empty JSONL body.

**Validates**: FR-004, FR-005, FR-006, FR-009 · **SC-003, SC-004** · US3 AC1/AC2/AC3.

---

## Scenario 4 — Window cap enforced consistently (Edge Case · FR-008)

```bash
curl -si "http://localhost:8084/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-30T00:00:00Z" | head -1
# Expect: HTTP/1.1 400  with body {"error":"window_too_large", ...}
```

Same for `/export`. The 400 is the auditor's, relayed unchanged (the BFF defines no cap).

**Validates**: FR-008 · **SC-006**.

---

## Scenario 5 — No audit-of-audit (FR-007 · SC-005)

With the downstream auditor's **ingest** path observable, run Scenarios 1–4, then assert the
auditor received **zero** new events and the BFF emitted none.

**Expect**: 0 audit events written as a result of any query or export.

**Validates**: FR-007 · **SC-005**.

---

## Scenario 6 — Mid-stream export failure is surfaced (Edge Case · research Decision 5)

Force the downstream export stream to fail after it has begun (e.g. downstream killed / connection
dropped mid-stream).

**Expect**: the client's download is **broken/incomplete** (aborted connection, not a clean EOF);
the BFF logs `audit.export.proxy_read_error` and increments
`bff_audit_export_total{outcome="error"}`. The client cannot mistake the truncated file for a
complete one.

**Validates**: spec Edge Cases · research Decision 5.

---

## Scenario 7 — Upstream unavailable (data-model §2.3)

Point `downstreams.auditor.base_url` at a dead address and call either endpoint.

**Expect**: `502` with `{"error":"upstream_unavailable", ...}` (distinct from the auditor's own
relayed `503 service_unavailable`).

**Validates**: explicit error handling (Constitution Principle V).

---

## Success-criteria coverage map

| Success Criterion | Scenario(s) |
|-------------------|-------------|
| SC-001 query consistency + cursor | 1 |
| SC-002 forward-cursor live tail | 2 |
| SC-003 streamed, bounded memory | 3 |
| SC-004 content type + filename preserved | 3 |
| SC-005 zero audit events emitted | 5 |
| SC-006 window cap enforced | 4 |

All system-test scenarios are authored per **User Story** under `tests/system/` with the
`//go:build system` tag, standing up a real `client-auditor` downstream (Constitution Principle I).
