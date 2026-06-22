# Phase 0 Research: Audit Event Query API

**Feature Branch**: `016-events-query-endpoint`
**Date**: 2026-06-21

This document resolves the open technical questions for adding a read/query endpoint to the
ingest-only `client-auditor`. There were no `NEEDS CLARIFICATION` markers in the spec; the
research below records the engineering decisions that the spec's requirements and the
constitution imply.

---

## D1 — Query backend: file-scan over the existing JSON Lines files

**Decision**: Implement v1 as a streaming file-scan over the same
`audit-YYYYMMDD-NNNN.jsonl` files written by `pkg/audit.FileWriter`, placed behind a narrow
`Querier` interface.

**Rationale**:
- FR-012/FR-127 explicitly require a file-scan in v1, behind a replaceable boundary.
- Reuses the existing storage; no new datastore, no migration, no new dependency
  (constitution §II — simplest design).
- The `Event` type, the filename convention, and JSON decode already live in `pkg/audit`,
  so co-locating the reader keeps storage knowledge in one package (§III).

**Alternatives considered**:
- *SQLite FTS5 / embedded index*: rejected for v1 — FR-013/FR-075 forbid full-text search
  now, and it adds a dependency and an index lifecycle. The `Querier` seam keeps it
  available later without touching the HTTP contract.
- *External log store (Loki/OpenSearch)*: rejected — new infrastructure, out of scope.

---

## D2 — `Querier` interface as the replaceable seam (FR-012/FR-127)

**Decision**: Introduce a single interface in `pkg/audit`:

```go
type Querier interface {
    Query(ctx context.Context, q Query) (EventPage, error)
}
```

with `FileScanQuerier` as the v1 implementation. The HTTP handler depends only on `Querier`.

**Rationale**: Mirrors the existing `Auditor` write seam; enables a future indexed backend
and a mock for handler unit tests (§IV). It is the minimum interface that satisfies the
requirement — not speculative.

**Alternatives considered**: free functions (no seam — fails FR-012/§IV testability);
a fat interface with per-filter methods (over-engineered — rejected by §II/§IV).

---

## D3 — Ordering & deterministic tiebreak

**Decision**: Default (backward) order is `timestamp DESC, id DESC`. Forward/live-tail order
is `timestamp ASC, id ASC`. The composite `(timestamp, id)` is the sort key everywhere;
`id` (the event UUID) is the deterministic secondary key.

**Rationale**: FR-005 mandates newest-first with an id tiebreaker; the spec edge case
requires stable ordering when timestamps collide. A composite key makes paging exact (no
gaps/duplicates) even across same-timestamp events.

**Important nuance**: events are appended in *write* order, which approximates timestamp
order but **does not** order same-timestamp events by id (UUIDv4 is random). Therefore the
engine must not rely on file/append order for the `id` tiebreak — it sorts explicitly (see
D5).

**Alternatives considered**: timestamp-only ordering (rejected — non-deterministic paging on
ties); rely on append order (rejected — breaks the id tiebreak and exactly-once paging).

---

## D4 — Cursor / marker format (opaque, validated)

**Decision**: A cursor is an opaque, URL-safe base64 token encoding the composite position
`<RFC3339Nano timestamp>|<event id>`. One codec serves both directions:
- **Backward** (`cursor` param): return events with `(ts,id) < cursor`, newest-first.
  `next_cursor` = position of the **oldest** item on the returned page; empty string when
  the window is exhausted (FR-006, FR-011).
- **Forward** (`after_id` param): return events with `(ts,id) > marker`, oldest-first.
  `next_cursor` = position of the **newest** item returned; on an empty poll, `next_cursor`
  **echoes** the supplied marker so the client advances without gaps or repeats
  (FR-007, FR-010, US2-AC2/AC3).

A malformed or unparseable cursor is rejected with `400 invalid_cursor` (spec edge case) —
never silently reset to the first page.

**`after_id` naming**: The issue names the forward param `after_id`. Because UUIDv4 ids are
random, an id alone cannot be located without first scanning for its timestamp, and it could
not order same-timestamp ties. So `after_id` carries the **opaque composite cursor** (which
encodes the id together with its timestamp), obtained from a prior response's `next_cursor`.
This keeps live-tail O(scan) and ordering deterministic. The contract documents this
explicitly so the dashboard BFF passes the cursor it already received.

**Rationale**: Opaque tokens hide internal layout and let a future backend change the
encoding without breaking clients; base64 keeps them URL-safe as a query param; encoding the
full composite makes paging exact and tamper-evident-enough for a read endpoint.

**Alternatives considered**: raw `id` only (rejected — needs an extra lookup + ambiguous on
ties); offset/limit (rejected — unstable under concurrent ingest, causes gaps/dupes);
encrypted/signed cursor (rejected for v1 — unnecessary for a read-only, mesh-fronted route;
can be added behind the same opaque contract later).

---

## D5 — Bounded-memory top-N scan (SC-005)

**Decision**: Stream every candidate line once and maintain a bounded heap of size
`page_size`:
- Backward: a **min-heap** keyed by `(ts,id)` holding the largest `page_size` matches with
  `(ts,id) < cursor`; output sorted DESC; `next_cursor` = heap minimum.
- Forward: a **max-heap** keyed by `(ts,id)` holding the smallest `page_size` matches with
  `(ts,id) > marker`; output sorted ASC; `next_cursor` = heap maximum.

Memory is O(page_size) (≤ 500 events) regardless of how many events match. Time is O(N)
over events in the windowed files. Uses `container/heap` from the stdlib.

**Rationale**: Satisfies SC-005 (page-sized memory) while honoring the `(ts,id)` ordering
that append order cannot guarantee (D3). Avoids loading or fully sorting whole files.

**Alternatives considered**: load-all-then-sort (rejected — O(N) memory, fails SC-005 for
large windows); reverse-read files line-by-line (rejected — fragile with variable-length
JSONL lines and still wrong for the id tiebreak on ties).

---

## D6 — Candidate-file selection from the time window

**Decision**: Parse the UTC date embedded in each `audit-YYYYMMDD-NNNN.jsonl` filename and
read only files whose date falls within `[floor(start, day), ceil(end, day)]` (inclusive,
UTC). Lines are still timestamp-filtered precisely; the filename filter only prunes whole
files.

**Rationale**: The 7-day window cap (FR-004) bounds candidate files to roughly
`7 × files-per-day`, keeping scans bounded. Day-boundary rotation (existing writer default)
makes filename dates a reliable coarse index.

**Alternatives considered**: read every file in the directory (rejected — unbounded as
history grows); maintain a separate file index (rejected — premature, §II).

---

## D7 — Line reading with ~1 MiB events

**Decision**: Read lines with `bufio.Reader.ReadBytes('\n')` (or `bufio.Scanner` with an
enlarged buffer) sized for the 1 MiB single-event ingest cap enforced in `handler.go`.

**Rationale**: `bufio.Scanner`'s default 64 KiB token limit would error on large events.
Matching the writer's documented 1 MiB cap avoids `bufio.ErrTooLong` and dropped lines
(constitution §V — no silent failure).

**Alternatives considered**: default scanner buffer (rejected — silently fails on big
events); read entire file into memory (rejected — violates SC-005 bound).

---

## D8 — Validation & page-size clamp placement

**Decision**: `Query.Validate()` in `pkg/audit` enforces domain rules: time range required
(FR-003), `End-Start ≤ 7d` and `Start ≤ End` (FR-004), `cursor` XOR `after_id` (not both),
and **clamps** `page_size` (≤0 → 50 default; >500 → 500) rather than rejecting (FR-008 + edge
case "capped at the maximum"). The transport parses raw params, builds a `Query`, and maps
typed errors to HTTP `400`s.

**Rationale**: Business rules belong in the domain layer (§III); the over-max clamp is a
spec-mandated behavior, not an error.

**Alternatives considered**: validating in the handler (rejected — leaks rules into
transport); rejecting over-max page sizes (rejected — contradicts the edge case).

---

## D9 — Telemetry & middleware reuse (FR-014)

**Decision**: Register `GET /v1/events` on the existing chi router so it inherits
`RealIP`, `RequestID`, `PanicRecovery`, `MetricsMiddleware`, `TracingMiddleware`, and
`RequestLogger`. Add query-specific OTel instruments and zap events in `pkg/audit` (see
plan §Observability Design).

**Rationale**: FR-014 requires reuse of the standard request handling; adding the route to
the same `NewRouter` chain is the minimal, consistent approach.

**Alternatives considered**: a separate mux/middleware stack (rejected — duplicates
behavior, violates FR-014).

---

## D10 — Authentication posture

**Decision**: No new auth code. The endpoint follows the existing auditor route model
(service-mesh deferral, per spec Assumptions and feature 001 Board Q-1). If platform auth is
later added to auditor routes, this route inherits it via the shared chain.

**Rationale**: Matches the documented platform model; introducing bespoke auth here would be
inconsistent and out of scope (§V — documented, not silently omitted).

**Alternatives considered**: per-route token check (rejected — inconsistent with the
service's existing posture and not required by the spec).

---

## D11 — Configuration

**Decision**: Reuse `audit.output_dir` (already loaded) as the scan directory. The page-size
defaults/max and the 7-day window are fixed **constants** in `pkg/audit`
(`DefaultPageSize=50`, `MaxPageSize=500`, `MaxQueryWindow=7*24h`) for v1.

**Rationale**: No new config surface needed; the limits are spec-fixed. They can be promoted
to config later without contract changes.

**Alternatives considered**: new query config block (rejected for v1 — YAGNI, §II).

---

## Summary of Decisions

| ID  | Decision                                                                 |
|-----|--------------------------------------------------------------------------|
| D1  | File-scan over existing JSONL files behind a `Querier` seam              |
| D2  | Single `Querier` interface; `FileScanQuerier` v1 impl                    |
| D3  | Composite `(timestamp,id)` ordering; id is deterministic tiebreak        |
| D4  | Opaque base64 `(ts,id)` cursor; `after_id` carries the same opaque token |
| D5  | Streaming bounded heap (size = page_size) for O(page_size) memory        |
| D6  | Prune candidate files by filename UTC date within the window            |
| D7  | Read lines with ~1 MiB buffer to match the ingest cap                    |
| D8  | Domain `Query.Validate()` + page-size clamp; transport maps to 400       |
| D9  | Reuse existing chi middleware chain; add query OTel/zap telemetry        |
| D10 | No new auth; inherit the existing auditor route posture                  |
| D11 | Reuse `audit.output_dir`; limits as constants for v1                     |
