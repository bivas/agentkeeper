# Implementation Plan: Streaming Audit Event Export

**Branch**: `017-events-export-endpoint` | **Date**: 2026-06-21 | **Spec**: `specs/017-events-export-endpoint/spec.md`

**Input**: Feature specification from `specs/017-events-export-endpoint/spec.md`

## Summary

Add a streaming export endpoint `GET /v1/events/export?format={csv|jsonl}&<filters>` to the
existing `client-auditor` service. The endpoint reuses the audit query filter set (shared with
feature #25 / `016-events-query-endpoint`), enforces the required, capped time window (7-day
default, no bypass), and streams matching audit events as a downloadable file in either a
flattened tabular (CSV, FR-126 columns) or a lossless line-delimited (JSONL, 1:1 with the
on-disk format) representation. The response is marked as a file attachment with the
format-appropriate content type and is streamed incrementally — the full result set is never
buffered in memory (FR-084).

Because the audit query/read seam does not yet exist in this codebase (the `client-auditor`
service currently only **writes** JSONL via `pkg/audit.FileWriter`), this feature introduces the
shared read seam — a `Filter` (parse + match) and a streaming `Reader` over the append-only
JSONL store — in `internal/auditor/query/`. Feature #25 (the `GET /v1/events` query endpoint)
will reuse this exact seam, which is how filter-semantics consistency between the two features is
guaranteed (single source of truth for parsing, validation, and matching).

## Delivery & Consistency Notes

> These notes record bounded assumptions from the `/speckit-analyze` / review pass
> (see `spec.md` → Clarifications 2026-06-21). They make two otherwise-implicit constraints explicit.

- **Filter param set is provisional until #25 converges (U1)**: `internal/auditor/query` is the
  **single source of truth** for filter parsing, validation, and matching;
  `contracts/http-export-api.md` is the canonical enumeration of the filter query-parameter names.
  Because feature #25 (`016-events-query-endpoint`) is **not present in this worktree**, the exact
  parameter names are currently inferred from issue #26 and MUST be reconciled against #25's spec
  when the branches converge. Any added/renamed filter fields land in `internal/auditor/query` so
  both endpoints inherit them automatically — no per-endpoint filter logic is duplicated.
- **US1 + US2 ship together; the route is gated until both land (X1)**: For incremental delivery,
  US1 (T017) wires only the JSONL path and temporarily returns `unsupported_format` for
  `format=csv`. This **contradicts FR-003 in the interim** (FR-003 requires both CSV and JSONL).
  The contradiction is intentional and bounded: the `GET /v1/events/export` route MUST NOT be
  exposed in a released build until US2 (CSV, T022/T023) also lands. FR-003 is considered satisfied
  only at the US1+US2 boundary; no release advertises the route with the CSV format stubbed out.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards)

**Primary Dependencies**: existing repo deps only — `chi` (HTTP router + middleware), `viper`
(config), `zap` (logging), OpenTelemetry SDK (metrics/traces), `testify` (assertions),
`Testcontainers-go` (system tests). Go stdlib `encoding/csv`, `encoding/json`, `bufio`,
`net/http` (incl. `http.Flusher`), `path/filepath`, `time`. **No new external dependencies.**

**Storage**: Read-only over the existing local-filesystem append-only JSON Lines files
(`audit-YYYYMMDD-NNNN.jsonl`) written by `pkg/audit.FileWriter`. No new datastore; no schema
change; no migration.

**Testing**: Go `testing` + `testify` for unit tests (filter parse/match, CSV/JSONL encoders,
reader streaming, handler); `Testcontainers-go` for one system test per user story against the
`client-auditor:latest` container (reusing `internal/testutil/auditorcontainer`).

**Target Platform**: Linux containers on Kubernetes (existing `client-auditor` Deployment + PVC).

**Project Type**: Go microservice route addition (`internal/auditor/...`) over the public
`pkg/audit` event model. Single project.

**Performance Goals**: Bytes begin flowing before the full result is computed (SC-004);
peak memory bounded and independent of total result size (constant per-event working set, no
accumulating slices). No fixed throughput SLA in scope.

**Constraints**: Streaming only — never buffer the full result set (FR-005/FR-084); required
time range with hard 7-day window cap, no bypass (FR-002/FR-010/SC-005); CSV columns exactly per
FR-126 in fixed order with RFC-safe escaping (FR-006/FR-008); JSONL byte-for-byte 1:1 with the
on-disk record (FR-007/SC-003); all request validation MUST complete before the first response
byte is written (status code cannot change after streaming starts).

**Scale/Scope**: One new route; ~3 new internal packages/files
(`internal/auditor/query/`, `internal/auditor/export/`, `internal/auditor/transport/http/export.go`);
config addition for the window cap; 3 user stories; 11 functional requirements.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **§I Test-First Delivery**: ✅ PASS. Plan is TDD-ordered: failing unit tests precede each unit
  (filter parse/match → reader → CSV encoder → JSONL encoder → handler), and each of the three
  user stories gets a Testcontainers system test (US1 export-with-filters, US2 both-formats,
  US3 streaming/bounded-memory). Tasks (`/speckit-tasks`) will encode tests-before-implementation.

- **§II Simple, Production-Grade Design**: ✅ PASS. Reuses the existing chi router + middleware
  stack and the existing `pkg/audit.Event` model. No buffering, no new datastore, no index, no
  pagination engine — a forward scan over JSONL files with per-line filtering and direct
  streaming to the `http.ResponseWriter`. JSONL losslessness uses raw-line passthrough (no
  re-marshal). The only new abstraction (the `Reader` interface) is justified below.

- **§III Explicit Layer Boundaries**: ✅ PASS. Clean separation:
  - **Domain**: `pkg/audit` (`Event` and nested types — unchanged).
  - **Application/read**: `internal/auditor/query/` — `Filter` (parse + validate + match) and the
    `Reader` interface + `FileReader` infrastructure adapter over the JSONL store.
  - **Encoding**: `internal/auditor/export/` — `csv` / `jsonl` encoders (format concern only).
  - **Transport**: `internal/auditor/transport/http/export.go` — param parsing, header/status,
    streaming orchestration; no business rules.
  No filtering or window-cap logic leaks into the HTTP handler beyond translating parsed input;
  parsing/validation lives in `query.ParseFilter`.

- **§IV Interface-Driven Composition**: ✅ PASS. One new interface — `query.Reader` — introduced
  at a real seam: it lets the handler stream without knowing about files, and (critically) is the
  shared contract that feature #25's query endpoint reuses. The CSV/JSONL encoders share a small
  `export.Encoder` interface so the handler treats both formats uniformly. No speculative
  interfaces beyond these two seams.

- **§V Security, Errors, Observability**: ✅ PASS.
  - Auth deferred to the service mesh consistent with the rest of the auditor routes (FR — see
    `specs/001-client-auditor` Board Q-1); documented, not silently omitted.
  - Window cap is enforced server-side with no bypass (SC-005); over-cap / missing-range /
    unknown-format all return explicit `400` **before** any bytes are written.
  - All errors handled explicitly — no silent drops. Mid-stream read/parse failures are logged
    and the stream is aborted (the truncation risk and its mitigation are documented in
    `research.md`, Decision 7) because HTTP status cannot change after the body starts.
  - Reuses `RequestID`, `RequestLogger`, `PanicRecovery`, `MetricsMiddleware`, `TracingMiddleware`
    (FR-011) and adds export-specific metrics (`audit_export_requests_total`,
    `audit_export_rows_total`, `audit_export_duration_seconds`).

- **Required toolchain**: ✅ PASS. No new deps; all mandated make targets (`fmt`, `lint`, `test`,
  `test-unit`, `test-system`, `vulncheck`, `build`, `all`) continue to apply. Runtime stays
  K8s-deployable on the existing Deployment/PVC (no manifest change required; the window-cap
  config has a safe default).

**Result: PASS — no violations. Complexity Tracking table intentionally empty.**

## Project Structure

### Documentation (this feature)

```text
specs/017-events-export-endpoint/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 — design decisions
├── data-model.md        # Phase 1 — Filter, ExportFormat, column mapping, stream entities
├── quickstart.md        # Phase 1 — build/run/validate guide
├── contracts/
│   ├── http-export-api.md   # Phase 1 — GET /v1/events/export request/response contract
│   └── export-formats.md    # Phase 1 — CSV column + JSONL losslessness contract
├── checklists/
│   └── requirements.md      # Pre-existing spec quality checklist
└── tasks.md             # Phase 2 (/speckit-tasks — NOT created by /speckit-plan)
```

### Source Code (repository root)

```text
pkg/
└── audit/                              # UNCHANGED public SDK (Event model, FileWriter)

internal/
└── auditor/
    ├── query/                          # NEW — shared read seam (reused by #25)
    │   ├── filter.go                   # Filter struct, ParseFilter(url.Values, max), Matches(Event)
    │   ├── filter_test.go              # parse + validation + match unit tests
    │   ├── reader.go                   # Reader interface + FileReader (streaming scan over JSONL)
    │   └── reader_test.go              # streaming/order/skip-bad-line unit tests
    ├── export/                         # NEW — 017-specific encoders
    │   ├── encoder.go                  # Encoder interface + ContentType/format helpers
    │   ├── csv.go                      # CSV encoder (FR-126 columns, csv-safe escaping)
    │   ├── csv_test.go
    │   ├── jsonl.go                    # JSONL encoder (raw-line passthrough, lossless)
    │   └── jsonl_test.go
    ├── transport/http/
    │   ├── export.go                   # NEW — HandleExport: parse → headers → stream
    │   ├── export_test.go              # NEW — handler unit tests (mock Reader)
    │   ├── routes.go                   # MODIFIED — register GET /v1/events/export
    │   ├── response.go                 # MODIFIED (if needed) — export error helper reuse
    │   ├── handler.go                  # MODIFIED — Handler gains Reader + maxWindow deps
    │   └── ...                         # health.go, middleware.go UNCHANGED
    └── config/
        └── config.go                   # MODIFIED — add query.max_window (default 168h) + dir reuse

cmd/
└── client-auditor/
    └── main.go                         # MODIFIED — construct FileReader + pass to NewHandler

tests/
└── system/
    ├── us1_export_filters_test.go      # NEW — //go:build system
    ├── us2_export_formats_test.go      # NEW — //go:build system
    └── us3_export_streaming_test.go    # NEW — //go:build system
```

**Structure Decision**: Extend the existing `client-auditor` service in place. The new read seam
(`internal/auditor/query`) is service-internal (only the auditor reads its own JSONL store), so it
lives under `internal/` rather than the public `pkg/audit` SDK — matching the layering established
in `001-client-auditor` (writer is public because other services emit; reading is internal). The
encoders are isolated in `internal/auditor/export` so format logic never mixes with read or
transport concerns. The handler is a thin streaming orchestrator.

## Requirement Traceability

| Req    | Component                                              | Design Element                                                        |
|--------|-------------------------------------------------------|----------------------------------------------------------------------|
| FR-001 | `internal/auditor/transport/http/export.go`, `routes.go` | `GET /v1/events/export` handler + route returns a downloadable file |
| FR-002 | `internal/auditor/query/filter.go`                    | `ParseFilter` reads same filters + required, capped time range; no bypass |
| FR-003 | `internal/auditor/export/{csv,jsonl}.go`, `encoder.go`| `format=csv|jsonl` selects encoder; unknown → 400                     |
| FR-004 | `internal/auditor/transport/http/export.go`           | Sets `Content-Type` per format + `Content-Disposition: attachment`    |
| FR-005 | `query/reader.go` + `export.go`                        | Streaming scan + per-event write + `http.Flusher`; no full-set buffer |
| FR-006 | `internal/auditor/export/csv.go`                       | Fixed 17-column header + per-event row in FR-126 order                |
| FR-007 | `internal/auditor/export/jsonl.go`                     | Raw-line passthrough → byte-for-byte 1:1 with on-disk JSONL           |
| FR-008 | `internal/auditor/export/csv.go`                       | `encoding/csv` quoting of separators/quotes/newlines; roles `;`-joined; metadata JSON-encoded |
| FR-009 | `export.go` + `csv.go`                                 | Empty match → 200; CSV header-only; JSONL empty body                  |
| FR-010 | `query/filter.go` + `export.go`                        | Unknown format / missing range / over-cap → explicit `400` pre-stream |
| FR-011 | `routes.go` (existing middleware) + `export.go`        | Reuses RequestID/logging/panic-recovery/metrics/tracing; adds export metrics |

## User Story Coverage

| Story | Description                              | Unit Tests                                                       | System Test (Testcontainers)                                  |
|-------|------------------------------------------|-----------------------------------------------------------------|--------------------------------------------------------------|
| US1   | Export filtered events as a download     | `filter_test.go` (parse/validate/match), `export_test.go` (attachment headers, exact-match set) | `us1_export_filters_test.go`: ingest → export → file has exactly matching events |
| US2   | Choose CSV vs JSONL                       | `csv_test.go` (columns/order/escaping), `jsonl_test.go` (lossless round-trip) | `us2_export_formats_test.go`: both formats; CSV columns; JSONL == on-disk lines |
| US3   | Export large sets without exhausting memory | `reader_test.go` (streaming yield, no accumulation), `export_test.go` (Flush invoked) | `us3_export_streaming_test.go`: large set streams incrementally, bounded memory |

## Observability Design

**Structured logs (zap)** — in `export.go` / `query.FileReader`:
- `audit.export.started` (info): format, parsed window, filter summary, request id.
- `audit.export.completed` (info): rows written, bytes, duration.
- `audit.export.rejected` (warn): reason (`unknown_format` / `missing_range` / `window_too_large`).
- `audit.export.read_error` (error): file + line on a mid-stream read/parse failure (stream aborted).
- `audit.export.bad_line_skipped` (warn): undecodable/partial trailing line skipped.

**Metrics (OpenTelemetry)** — registered in `export` package:
- `audit_export_requests_total{format,outcome}` (counter) — outcome ∈ {accepted, rejected, error}.
- `audit_export_rows_total{format}` (counter) — events emitted.
- `audit_export_duration_seconds{format}` (histogram) — end-to-end stream duration.
- (existing `http_request_*` middleware metrics still cover the route.)

**Traces (OpenTelemetry)**: existing `TracingMiddleware` span per request; `FileReader.Read` adds
a child span with attributes for files scanned + rows matched.

## Security & Privacy Notes

- **No window bypass (SC-005)**: the cap is enforced in `ParseFilter`; the handler cannot stream
  until parsing succeeds. There is no query parameter that disables the cap.
- **Auth**: same posture as existing auditor routes — deferred to the service mesh; the route adds
  no auth of its own and this is explicit, not implicit.
- **Data exposure**: the export re-emits already-stored audit records (including any `metadata`
  that survived ingest-time sanitization in `pkg/audit.Sanitize`). No new sensitive data is
  introduced; CSV metadata is JSON-encoded as text, not expanded into separate columns.
- **Resource safety**: bounded memory (streaming) prevents a large-window export from OOMing the
  pod; `read_timeout`/`write_timeout` from server config still apply (see research Decision 7 for
  the long-stream vs. `WriteTimeout` interaction).

## Complexity Tracking

> No constitution violations requiring justification. Table intentionally empty.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|--------------------------------------|
| —         | —          | —                                    |

## Post-Design Constitution Re-Check

- **§I Test-First**: ✅ TDD order preserved; each story has unit + system coverage (table above).
- **§II Simple Design**: ✅ Forward-scan + stream; no index/pagination/buffer; raw-passthrough JSONL.
- **§III Layer Boundaries**: ✅ query (read) / export (encode) / transport (stream) cleanly split.
- **§IV Interface-Driven**: ✅ `query.Reader` + `export.Encoder` at real seams; `Reader` shared with #25.
- **§V Security/Errors/Observability**: ✅ Pre-stream validation, explicit mid-stream error handling,
  logs + metrics + traces designed; no-bypass window cap.

**Phase 0 (research.md) and Phase 1 (data-model.md, contracts/, quickstart.md) complete. Ready for `/speckit-tasks`.**
