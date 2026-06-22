# Research: Streaming Audit Event Export

**Feature Branch**: `017-events-export-endpoint`
**Date**: 2026-06-21

This document resolves the open design questions for the export endpoint. There were no
`NEEDS CLARIFICATION` markers left in the spec; the decisions below pin the implementation choices
the plan depends on, with emphasis on the consistency contract shared with feature #25
(`016-events-query-endpoint`).

## Decision 1: Shared read seam location (`internal/auditor/query`)

**Decision**: Introduce the audit read/query seam in `internal/auditor/query/` with a `Filter`
type (parse + validate + match) and a `Reader` interface backed by a `FileReader` that scans the
JSONL store. Both the export endpoint (#26 / this feature) and the query endpoint (#25 / 016)
depend on this single package.

**Rationale**: The spec and issue #26 require the export to accept "the same filters as
`GET /v1/events`" and to share filter semantics with #25 "and remain consistent with it." A single
shared parser + matcher is the only robust way to guarantee that consistency — duplicated filter
logic would drift. The seam is service-internal (only the auditor reads its own files), so it
belongs in `internal/` not the public `pkg/audit` SDK, mirroring the layering from
`001-client-auditor` (write path public, read path internal).

**Alternatives considered**:
- *Put the reader in `pkg/audit` next to `FileWriter`*: rejected — no external service needs to
  read the auditor's files; exporting read internals publicly violates §II/§III minimalism.
- *Implement export-only filtering inline in the handler*: rejected — guarantees divergence from
  #25 and embeds business rules in transport (§III violation).
- *Wait for #25 to land the reader first*: rejected — #25 is not present in this worktree;
  export cannot ship without a read path. This feature therefore owns the seam and #25 reuses it.

## Decision 2: Streaming model — forward scan + `http.Flusher`, zero buffering

**Decision**: `FileReader.Read(ctx, Filter, yield func(ev audit.Event, raw []byte) error) error`
streams matching events one at a time via the `yield` callback. The handler writes each event to
the `http.ResponseWriter` immediately inside the callback and calls `http.Flusher.Flush()`
periodically (every event for JSONL passthrough; the `csv.Writer` is flushed per row / on a small
cadence). No `[]Event` slice or `bytes.Buffer` accumulates the full result.

**Rationale**: FR-005/FR-084 forbid buffering the full result set; SC-004 requires bytes to begin
flowing before the full set is computed and memory bounded regardless of match count. A
callback/visitor stream keeps the working set to one event plus a fixed I/O buffer.

**Alternatives considered**:
- *Return `[]audit.Event` then encode*: rejected — buffers everything; violates FR-084.
- *Go 1.23 `iter.Seq` range-over-func*: viable and idiomatic, but the explicit `yield` callback is
  equally simple, makes error propagation (`return err`) and `ctx` cancellation obvious, and keeps
  the contract trivially mockable in handler tests. Either is acceptable; the callback is chosen
  for explicit error/cancel ergonomics. (Noted as a free implementation choice.)
- *Channel of events*: rejected — adds goroutine lifecycle + cancellation complexity for no gain.

## Decision 3: File discovery, ordering, and time-window scoping

**Decision**: `FileReader` lists files matching the writer's convention `audit-*.jsonl`
(`pkg/audit` `filePrefix`/`fileExtension`) in the configured `audit.output_dir`, sorts them
lexicographically (which equals chronological order because the name is
`audit-YYYYMMDD-NNNN.jsonl`), and scans each with a `bufio.Scanner` line by line, decoding each
line into `audit.Event` and applying `Filter.Matches`. As an **optional** optimization the reader
MAY skip whole files whose filename date lies entirely outside the `[from, to]` window; the
correctness path always re-checks each event's `timestamp`.

**Rationale**: Lexicographic == chronological for this naming scheme (asserted by the existing
`TestFileWriter_NamingConvention`), giving deterministic, time-ordered export output for free.
Per-event timestamp filtering is the source of truth; filename-date pruning is a pure performance
optimization that never changes results, so it is optional (YAGNI by default).

**Alternatives considered**:
- *Trust filename dates for inclusion*: rejected as the sole filter — rotation by size means a
  file's date is the open date, not a guarantee about every line; per-event timestamp check is
  required for correctness.
- *Maintain an index*: rejected — no index exists; building one is out of scope (§II).

## Decision 4: JSONL losslessness via raw-line passthrough (FR-007 / SC-003)

**Decision**: For `format=jsonl`, the encoder writes the **original raw bytes** of each matching
line (captured by the reader) followed by `\n`. It does not re-marshal the decoded `audit.Event`.

**Rationale**: FR-007/SC-003 require the JSONL export to be a byte-for-byte 1:1 representation of
the on-disk record so re-import yields identical records. Re-marshaling would *usually* round-trip
identically (the writer uses `json.Marshal` of the same struct), but raw passthrough is guaranteed
lossless even if the stored line ever contained fields or formatting the current struct would
normalize. The reader still decodes the line to apply the filter, then hands both the decoded
event and the raw line to the encoder.

**Alternatives considered**:
- *Re-marshal the decoded `Event`*: rejected as the contract — fragile if the on-disk schema ever
  diverges from the in-memory struct; "1:1 lossless" is best satisfied by passthrough.

## Decision 5: CSV shape and escaping (FR-006 / FR-008 / FR-126)

**Decision**: Use stdlib `encoding/csv`. Emit a fixed header row, then one row per event with
columns in this exact order (FR-126):
`id, timestamp, schemaVersion, action, actor.id, actor.type, actor.name, actor.roles,
target.id, target.type, target.name, result.status, result.reason, source.service,
source.instance, correlationId, metadata`.
- `actor.roles`: joined with `;` (semicolon).
- `metadata`: JSON-encoded (`json.Marshal(map[string]string)`) into a single cell; empty/nil → `{}`
  (or empty string — pinned in the contract).
- `timestamp`: RFC3339 / `time.RFC3339Nano` consistent with the on-disk encoding.
- All field values are written through `encoding/csv`, which RFC 4180-quotes any value containing
  the delimiter, a double quote, `\r`, or `\n` (FR-008).

**Rationale**: `encoding/csv` is correct, well-tested, and handles all escaping required by FR-008
with no custom code (§II). The header lets spreadsheet tools interpret columns and satisfies the
header-only empty case (FR-009).

**Alternatives considered**:
- *Hand-rolled CSV*: rejected — re-implements quoting and risks FR-008 corruption bugs.
- *Expand metadata into dynamic columns*: rejected — FR-126/FR-006 require a single
  text-encoded `metadata` column; dynamic columns break the fixed schema.

## Decision 6: Time-window cap — configurable, default 7 days (FR-002 / FR-010 / SC-005)

**Decision**: `from` and `to` (RFC3339) are **both required**. Validation: `to` must be strictly
after `from`, and `to - from` must be `<= maxWindow`. `maxWindow` is a new auditor config value
`query.max_window` (viper, default `168h` = 7 days). Inclusive bounds: an event matches when
`from <= timestamp <= to`. Missing either bound, `to <= from`, or `to - from > maxWindow` → `400`
with a clear error code, **before** any streaming begins. There is no parameter that bypasses the
cap.

**Rationale**: Issue #26 states a 7-day window cap, no bypass, enforced server-side. Making it
config-driven (with a safe default) follows the constitution's viper standard while keeping the
no-bypass guarantee (the value is read from config, never from the request). Sharing the same
`query.max_window` with #25 keeps the two endpoints consistent.

**Alternatives considered**:
- *Hardcoded 7-day constant*: simplest, but config-driven aligns with the mandated viper standard
  and lets ops tune the cap without a rebuild. Chosen with a default that matches the issue.
- *Window measured against `now`*: rejected — the cap is on window **width**, not recency; an
  operator may export an old 7-day window.

## Decision 7: Status finality vs. mid-stream errors (§V)

**Decision**: Perform **all** request validation (format recognized, range present, window within
cap) *before* writing any response bytes, returning `400`/`503` as appropriate. Once validation
passes, write headers + `200 OK` and begin streaming. If a read/parse/IO error occurs mid-stream,
log `audit.export.read_error` and **terminate the stream** (stop writing, return). The client
detects truncation (e.g. via a partial/short download); the HTTP status cannot be changed after
the body has started.

**Rationale**: HTTP semantics forbid changing the status code after the body begins. Constitution
§V forbids silent failure, so mid-stream errors are logged loudly and surfaced via stream
termination + metrics (`audit_export_requests_total{outcome="error"}`). Front-loading validation
guarantees the common error cases (FR-010) get a clean `400`.

**Secondary note — server `WriteTimeout`**: the existing `server.write_timeout` (default `10s`)
bounds the whole response. A very large export could exceed it and be cut off. The plan documents
this; mitigations (raising/zeroing `WriteTimeout` for the export route, or per-request deadline)
are an operational tuning concern. Default behaviour is left unchanged in scope; the risk is
recorded here and surfaced in the analyze/review step.

**Alternatives considered**:
- *HTTP trailers to signal completion/error*: rejected for v1 — most download clients (and the
  dashboard `fetch`/anchor download) ignore trailers; adds complexity for little real signal.
- *Buffer-then-validate-then-flush*: rejected — defeats streaming (FR-084).

## Decision 8: Content-Type, Content-Disposition, and filename (FR-004)

**Decision**:
- `format=csv` → `Content-Type: text/csv; charset=utf-8`.
- `format=jsonl` → `Content-Type: application/x-ndjson`.
- Both → `Content-Disposition: attachment` with a server fallback filename
  `audit-export.<csv|jsonl>`; the dashboard overrides the filename client-side with its
  `audit-{YYYYMMDD-HHMMSS}-{format}.{ext}` pattern (spec Assumptions).

**Rationale**: Matches issue #26's content types and the spec assumption that the service supplies
disposition + content type while the client owns the final filename. A fallback filename keeps the
endpoint usable directly (e.g. `curl -OJ`) without breaking the client-chosen-name contract.

**Alternatives considered**:
- *`text/csv` without charset*: acceptable; `; charset=utf-8` is added for spreadsheet correctness
  with non-ASCII values.
- *No filename at all*: works, but a fallback improves direct/manual use; client still overrides.

## Decision 9: Format parameter handling

**Decision**: `format` is **required**. Accepted values: `csv`, `jsonl` (case-sensitive,
lowercase). Absent or any other value → `400 unsupported_format`. No default format.

**Rationale**: FR-010 mandates rejecting unsupported formats with a clear client error; requiring
an explicit choice avoids silently exporting an unexpected format and keeps the contract
unambiguous and consistent for the dashboard's two-item Export menu.

**Alternatives considered**:
- *Default to jsonl when omitted*: rejected — silent defaulting is a footgun for an attachment
  download; explicit selection is clearer and testable.

## Decision 10: Testing strategy

**Decision**:
- **Unit** (`testing`+`testify`): `filter_test.go` (parse valid/invalid params, window-cap
  boundaries, `Matches` per field), `reader_test.go` (multi-file ordering, streaming yield, skip
  bad/partial trailing line, ctx-cancel), `csv_test.go` (exact columns/order, `;`-joined roles,
  JSON metadata cell, escaping of delimiter/quote/newline, header-only empty), `jsonl_test.go`
  (raw passthrough byte-equality, empty body), `export_test.go` (headers, content types, 400 paths
  pre-stream, `Flush` invoked, mock `Reader`).
- **System** (Testcontainers, `//go:build system`, reusing `internal/testutil/auditorcontainer`):
  one per user story (US1 filters→file, US2 both formats, US3 large/streaming).

**Rationale**: Constitution §I mandates failing unit tests first and ≥1 system test per story.
Reusing `auditorcontainer` (already built for the HTTP-sink system test) avoids new harness code;
tests ingest via the existing `POST /v1/events` then export.

**Alternatives considered**:
- *Only unit tests*: rejected — §I requires per-story system tests.
- *New container harness*: rejected — `auditorcontainer` already exposes `BaseURL()` + JSONL read.
