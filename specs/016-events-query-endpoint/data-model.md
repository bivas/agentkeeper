# Data Model: Audit Event Query API

**Feature Branch**: `016-events-query-endpoint`
**Date**: 2026-06-21

This feature adds **read-side** entities only. The stored record — `AuditEvent` and its
`Actor`/`Target`/`Result`/`Source` sub-entities — is unchanged; see
`specs/001-client-auditor/data-model.md`. The entities below model a query request, its
result page, and the pagination cursor. They live in `pkg/audit` (Go types) and are exposed
over HTTP via the transport layer.

---

## Entity: Query

The validated input to the query engine. Built by the transport layer from request
parameters; consumed by a `Querier`.

| Field          | Type        | Required | Description                                                              |
|----------------|-------------|----------|--------------------------------------------------------------------------|
| `Start`        | `time.Time` | Yes      | Inclusive lower bound of the time range (FR-003).                        |
| `End`          | `time.Time` | Yes      | Inclusive upper bound of the time range (FR-003).                        |
| `ActorType`    | `string`    | No       | Filter on `actor.type` (exact).                                          |
| `ActorID`      | `string`    | No       | Filter on `actor.id` (exact).                                            |
| `ActorName`    | `string`    | No       | Filter on `actor.name` (exact).                                          |
| `Action`       | `string`    | No       | Filter on `action` (exact).                                             |
| `TargetType`   | `string`    | No       | Filter on `target.type` (exact).                                         |
| `TargetID`     | `string`    | No       | Filter on `target.id` (exact).                                           |
| `TargetName`   | `string`    | No       | Filter on `target.name` (exact).                                         |
| `ResultStatus` | `string`    | No       | Filter on `result.status` (exact).                                       |
| `CorrelationID`| `string`    | No       | Filter on `correlationId` (exact) — powers group-by-correlation (FR-078).|
| `SourceService`| `string`    | No       | Filter on `source.service` (exact).                                      |
| `PageSize`     | `int`       | No       | Max events to return. Default 50, clamped to 500 (FR-008).              |
| `Cursor`       | `string`    | No       | Backward (older) pagination token. Mutually exclusive with `AfterID`.    |
| `AfterID`      | `string`    | No       | Forward (live-tail) marker token. Mutually exclusive with `Cursor`.      |

**Derived**: `Mode` — `Backward` when `AfterID` is empty (default, newest-first), `Forward`
when `AfterID` is set (oldest-first). `Cursor` only applies in `Backward` mode.

**The eleven filters (FR-002, FR-070)**: `ActorType`, `ActorID`, `ActorName`, `Action`,
`TargetType`, `TargetID`, `TargetName`, `ResultStatus`, `CorrelationID`, `SourceService`,
and the time range (`Start`/`End`). All supplied filters combine with **AND** semantics; an
empty filter field is not applied.

**Validation rules** (`Query.Validate()`):
- Time range REQUIRED — both `Start` and `End` must be set / non-zero (FR-003). → `ErrTimeRangeRequired`
- `Start <= End`. → `ErrInvalidTimeRange`
- `End - Start <= 7*24h` (`MaxQueryWindow`). → `ErrWindowTooLarge`
- `Cursor` and `AfterID` MUST NOT both be set. → `ErrConflictingCursor`
- `Cursor` / `AfterID`, when set, MUST decode to a valid composite position. → `ErrInvalidCursor`
- `PageSize` is clamped, not rejected: `<= 0 → DefaultPageSize (50)`; `> MaxPageSize → 500`.

---

## Entity: EventPage

The query engine's output — one bounded page of results.

| Field        | Type           | Description                                                                 |
|--------------|----------------|-----------------------------------------------------------------------------|
| `Items`      | `[]audit.Event`| The page of matching events, ordered per the query mode (FR-005/FR-007).    |
| `NextCursor` | `string`       | Token to fetch the next page in the same direction (FR-006/FR-009).         |
| `ElapsedMS`  | `int64`        | Wall-clock query time in milliseconds (FR-009).                             |

**`NextCursor` semantics**:
- **Backward**: position of the **oldest** item in `Items`; empty string `""` when the
  window has no further (older) results (FR-006, FR-011).
- **Forward**: position of the **newest** item in `Items`; on an empty poll it **echoes**
  the supplied `AfterID` so the client advances exactly once (FR-010).

**Ordering invariant**:
- Backward → `Items` sorted `timestamp DESC, id DESC`.
- Forward  → `Items` sorted `timestamp ASC, id ASC`.

---

## Entity: Cursor (value object)

An opaque pagination position. Not exposed as a structured type to clients — only its
base64 string form crosses the boundary.

| Field       | Type        | Description                                      |
|-------------|-------------|--------------------------------------------------|
| `Timestamp` | `time.Time` | Timestamp of the boundary event.                 |
| `ID`        | `string`    | UUID of the boundary event (the tiebreak key).   |

**Encoding**: URL-safe base64 of `"<RFC3339Nano>|<id>"`.

**Decoding**: a value that is not valid base64, lacks the separator, or whose timestamp does
not parse is rejected as `ErrInvalidCursor` (→ HTTP `400`). No silent fallback to page 1.

**Comparison** (composite, total order):
```
less(a, b) := a.Timestamp <  b.Timestamp
           || (a.Timestamp == b.Timestamp && a.ID < b.ID)
```
- Backward page selects events with `less(event, cursor)`; output DESC.
- Forward page selects events with `less(marker, event)`; output ASC.

---

## Entity: AuditFile (read-side view)

Same physical artifact as feature 001 (`audit-YYYYMMDD-NNNN.jsonl`). For querying it is
treated as a read-only source pruned by the UTC date in its filename.

| Property   | Type     | Description                                              |
|------------|----------|---------------------------------------------------------|
| `Path`     | `string` | Absolute file path under `audit.output_dir`.            |
| `Date`     | `string` | UTC date (`YYYYMMDD`) parsed from the filename.         |
| `InWindow` | `bool`   | Whether `Date` intersects `[floor(Start), ceil(End)]`.  |

Only files with `InWindow == true` are opened and scanned (research D6).

---

## Constants (`pkg/audit`)

| Name              | Value        | Requirement |
|-------------------|--------------|-------------|
| `DefaultPageSize` | `50`         | FR-008      |
| `MaxPageSize`     | `500`        | FR-008      |
| `MaxQueryWindow`  | `7 * 24h`    | FR-004      |

---

## Typed Errors (`pkg/audit`)

| Error                   | Mapped HTTP            | Cause                                            |
|-------------------------|------------------------|-------------------------------------------------|
| `ErrTimeRangeRequired`  | `400 time_range_required` | `Start`/`End` missing (FR-003)               |
| `ErrInvalidTimeRange`   | `400 invalid_time_range`  | `Start > End`                                |
| `ErrWindowTooLarge`     | `400 window_too_large`    | `End-Start > 7d` (FR-004)                    |
| `ErrConflictingCursor`  | `400 conflicting_cursor`  | both `cursor` and `after_id` supplied        |
| `ErrInvalidCursor`      | `400 invalid_cursor`      | malformed/stale cursor (edge case)           |
| (scan/IO failure)       | `500 internal_error`      | unexpected filesystem/decode error           |

Empty result set is **not** an error → `200` with `Items: []` (FR-011).

---

## Entity Relationships

```
Query ──(validated input)──▶ Querier.Query() ──▶ EventPage
  │                                                  ├── Items: []AuditEvent  (from AuditFile lines)
  │                                                  └── NextCursor: Cursor (opaque base64)
  └── Cursor / AfterID ◀── derived from a prior EventPage.NextCursor

AuditFile (read-only, date-pruned) ──contains 0..N──▶ AuditEvent (one JSON object per line)
```
