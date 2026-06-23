# Phase 0 Research: Operator Dashboard BFF — Audit Endpoints

**Feature**: `025-bff-audit` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

This document resolves the open questions in the Technical Context and records the design
decisions that shape Phase 1. Each decision is stated with its rationale and the alternatives
considered. The single spec marker that required resolution — the **mid-stream export failure
signal**, which the spec Edge Cases originally deferred to planning — is resolved in **Decision 5**
(the spec Edge Cases now states the resolved abort-on-mid-stream behavior directly).

---

## Context recap

The Audit slice exposes two **read-only** BFF endpoints that fan out to the existing
`client-auditor` service:

| BFF endpoint                     | Fans out to (`client-auditor`)        | Delivered by |
|----------------------------------|---------------------------------------|--------------|
| `GET /api/audit/events`          | `GET /v1/events` (016-events-query)   | Wave 1       |
| `GET /api/audit/events/export`   | `GET /v1/events/export` (017-export)  | Wave 1       |

The downstream contracts are fixed and authoritative:
`specs/016-events-query-endpoint/contracts/http-api.md` and
`specs/017-events-export-endpoint/contracts/http-export-api.md`.

This slice depends on the **BFF meta/identity foundation (#30, branch `022-bff-meta-identity`)**
for the `dashboard-api` service skeleton, the chi router + shared middleware chain, viper config
loading, the operator-identity extraction middleware, and the identity-threading downstream
HTTP transport. That foundation is **not merged into this branch** (this is the same
cross-branch convergence pattern that `017-events-export-endpoint` used for the then-absent
`016`). Decisions below mark exactly what the foundation provides versus what this slice adds.

---

## Decision 1 — Thin passthrough by raw-query-string forwarding (no filter parsing in the BFF)

**Decision**: Both handlers forward the **inbound raw query string** (`r.URL.RawQuery`)
verbatim onto the downstream auditor request. The BFF does **not** parse, validate, re-name, or
re-serialize the filter set, the `cursor`/`after_id` pagination tokens, `page_size`, or the
export `format`.

**Rationale**:
- The spec frames the BFF as "a thin fan-out" that "passes the full filter set through" (FR-001,
  FR-002) and "mirrors the cap rather than defining its own" (Assumptions, FR-008). Forwarding
  the raw query string is the literal, simplest realization (Constitution Principle II).
- The downstream's filter parameter names are the **canonical set** owned by
  `internal/auditor/query.ParseFilter` (016/017 contracts). Forwarding the string unchanged means
  any future filter the auditor adds is inherited automatically with zero BFF change
  (forward-compatible).
- Avoids a second, drift-prone copy of the 11-filter parsing/validation logic in the BFF.

**Alternatives considered**:
- *Parse → typed filter struct → re-serialize in the BFF*: rejected. It duplicates the auditor's
  validation, creates a drift surface, and adds nothing — the BFF stores no data and makes no
  decision based on the filters.
- *Allow-list / strip unknown params*: rejected. The downstream already ignores unknown params
  (017 contract: "Unknown parameters are ignored"); an allow-list would have to be maintained in
  lockstep with the auditor for no security benefit (these are read-only filters, not auth input).

---

## Decision 2 — Window cap is enforced by relaying the downstream's rejection, not re-validated

**Decision**: The BFF does **not** independently validate the time-range or the 7-day window cap.
It forwards the request and **faithfully relays** the auditor's validation response — status code
and JSON error body (`time_range_required`, `invalid_time_range`, `window_too_large`,
`missing_range`, `unsupported_format`, …) — to the dashboard client.

**Rationale**:
- Satisfies FR-008 ("enforce the allowed time-window cap **consistently with** the audit
  service") by construction: there is exactly one cap implementation (the auditor's), so the BFF
  can never diverge.
- Spec Assumptions: "the BFF passes them through and mirrors the cap rather than defining its
  own."
- No silent failure (Principle V): a rejected query/export surfaces the same machine-readable
  error code to the client; the BFF does not swallow or rewrite it.

**Alternatives considered**:
- *Pre-validate the window in the BFF for a faster 400*: rejected. Introduces a second cap value
  that can drift from the auditor's `query.max_window`, and the latency saved is negligible (the
  auditor rejects pre-stream, before any scan). It would violate "mirrors the cap rather than
  defining its own."

---

## Decision 3 — Query endpoint relays the auditor response (status + JSON body) unchanged

**Decision**: `GET /api/audit/events` issues the downstream GET, then:
- On a non-2xx downstream status: relay the status code and the JSON error body to the client
  unchanged.
- On `200 OK`: relay `200` and copy the JSON body (`{ items, next_cursor, elapsed_ms }`) through
  to the client unchanged.

The `elapsed_ms` reported to the client is the **auditor's server-measured value**, carried
through verbatim. The continuation cursor (`next_cursor`) and the forward live-tail behavior
(empty page echoes `after_id`) are the auditor's and pass through untouched.

**Rationale**:
- FR-003 requires the response to include an elapsed-time value; the auditor already supplies a
  server-measured `elapsed_ms` (016 FR-009). Relaying it keeps a single source of truth and keeps
  the BFF thin (Principle II).
- Live-tail (User Story 2) is entirely a function of the `after_id` cursor the auditor already
  implements; the BFF only needs to forward the cursor and return the page (FR-002, SC-002).
- A no-match query is a `200` with `items: []` at the auditor; relaying it satisfies FR-009 /
  SC-001 with no special-casing.

**Alternatives considered**:
- *BFF measures and substitutes its own round-trip elapsed time*: rejected as the default. It
  would mask the actual query cost the operator cares about and add a field the auditor already
  provides. (The shared per-request OTel span still records BFF round-trip latency for operators;
  see Decision 7.)
- *Decode → reshape into a dashboard-specific schema*: rejected. The dashboard's audit Zod schema
  (020 fetch boundary) can mirror the auditor event shape directly; reshaping adds a maintenance
  burden with no consumer need in this slice.

---

## Decision 4 — Export is a streaming reverse-proxy: preserve headers, copy body, never buffer

**Decision**: `GET /api/audit/events/export` issues the downstream GET and inspects the response
**before** writing the client response:
1. **Pre-stream errors** (downstream status ≠ 200): read the (small) JSON error body and relay
   the status + body to the client. No streaming has started, so the status is accurate
   (`unsupported_format`, `window_too_large`, `service_unavailable`, …).
2. **Success** (downstream `200`): copy the downstream `Content-Type` and `Content-Disposition`
   response headers onto the client response (FR-006), write `200`, then stream the body to the
   client with `io.Copy` over a small fixed-size buffer, calling `http.Flusher.Flush()`
   periodically. The full result set is **never** assembled in BFF memory (FR-005 / SC-003).
   `Content-Length` is intentionally **not** set, so the response is chunked.

**Rationale**:
- Streaming copy with a bounded buffer holds memory roughly constant regardless of result size
  (SC-003), the explicit reliability requirement.
- Preserving `Content-Disposition` carries the auditor's fallback filename through; the dashboard
  may still override it client-side (017 contract note). Preserving `Content-Type` keeps csv vs
  jsonl correct (FR-006 / SC-004).
- Reading the downstream status first lets genuine pre-stream errors keep their correct HTTP
  status, matching the auditor's own "validate before any body byte" contract.

**Alternatives considered**:
- *Buffer the whole export, then send*: rejected outright — violates FR-005/SC-003 and defeats the
  reason export is streamed downstream in the first place.
- *Blind `httputil.ReverseProxy`*: rejected. `ReverseProxy` would also pass through hop-by-hop
  concerns and gives less control over (a) the no-audit guarantee, (b) the mid-stream abort
  semantics in Decision 5, and (c) selectively copying only `Content-Type`/`Content-Disposition`.
  A small explicit handler is clearer and easier to test (Principle II/III). Standard
  `net/http.Client` + `io.Copy` + `Flusher` is sufficient.

---

## Decision 5 — Mid-stream failure signal: abort the connection (no clean EOF) + log + metric

**Decision** (resolves the spec's open "exact mid-stream failure signaling"): once `200` + the
first body bytes have been sent to the client and the downstream stream then fails (the auditor
truncates, the connection drops, or `io.Copy` returns an error), the BFF MUST **abort the client
connection** rather than terminate it cleanly. Concretely, the handler `panic(http.ErrAbortHandler)`
after a mid-stream copy error, which makes Go's HTTP server drop the connection **without** writing
the terminating zero-length chunk. The client therefore observes a broken/incomplete download and
**cannot** mistake a truncated file for a complete one. The failure is also logged
(`audit.export.proxy_read_error`, with request id) and metered
(`bff_audit_export_total{outcome="error"}`).

**Rationale**:
- The spec edge case requires: "The failure is surfaced; the BFF does not silently return a
  truncated file as if complete." With chunked transfer encoding, a normal handler return would
  emit the final chunk → the client sees a clean EOF and assumes success. Aborting the connection
  is the idiomatic Go mechanism (`http.ErrAbortHandler`) to prevent that and is the only way to
  signal truncation once the status line is already `200`.
- No silent failure (Principle V): the error is explicit on the wire (broken stream), in logs,
  and in metrics.

**Alternatives considered**:
- *Return normally after a partial copy*: rejected — emits the terminating chunk, so the client
  sees a complete-looking truncated file (the exact failure mode the spec forbids).
- *HTTP trailer signaling a failure status*: rejected — trailer support across browsers/`fetch`
  download paths is unreliable, so it cannot be the guarantee; abort is robust and client-agnostic.
- *Switch to a 5xx mid-stream*: impossible — the status line (`200`) is already committed once the
  first byte is written.

---

## Decision 6 — No audit-of-audit: the audit handlers never touch the audit emitter

**Decision**: The audit handlers and the auditor downstream client have **no dependency** on the
BFF's audit-emission path. No operator-intent event, and no event of any kind, is produced for
`GET /api/audit/events` or `GET /api/audit/events/export`. The downstream client calls only the
auditor's **read** endpoints (`GET /v1/events`, `GET /v1/events/export`) and never its ingest
endpoints (`POST /v1/events`, `POST /v1/events/batch`).

**Rationale**:
- FR-007 / SC-005: "No audit-of-audit" is the agreed policy for this version. The cleanest
  enforcement is structural — the audit slice is simply not wired to any emitter, so it is
  impossible for it to emit (Principle V: explicit, not best-effort).
- Unlike the mutating BFF slices (users/sessions), this slice exposes only reads, so it has no
  operator-intent event to emit (spec Overview / Assumptions).

**Verification**: a system test points the downstream at a real `client-auditor` whose ingest
path is observed, exercises a query and an export, and asserts **zero** events were written
(SC-005).

---

## Decision 7 — Operator-identity threading & observability reuse the foundation

**Decision**: The auditor downstream client uses the **foundation's** identity-threading
round-tripper, which injects the operator-identity headers
(`X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email`, per `pkg/httpmw` /
`pkg/operator`) and the W3C trace context from the request context onto every outbound call. The
shared middleware chain (request id, structured `zap` logging, panic recovery, OTel metrics +
tracing) wraps the audit routes exactly as it wraps every other `dashboard-api` route.

**Rationale**:
- Spec: this slice "depends on the BFF meta/identity foundation (#30) for operator-identity
  extraction and downstream identity-threading." Reusing the foundation's transport keeps
  behavior uniform across BFF slices and avoids a bespoke client (Principle II/IV).
- Threading identity to read endpoints is harmless and consistent: the auditor read endpoints do
  not consume operator identity and emit no audit events, so FR-007 still holds (Decision 6).
- Observability: the existing per-request span + `http_request_*` metrics cover BFF round-trip
  latency; this slice adds two small audit-specific counters (Decision 8) for fan-out outcomes.

**Alternatives considered**:
- *A dedicated, non-identity-forwarding client for audit reads*: rejected. It diverges from the
  foundation, complicates the wiring, and provides no benefit since threading is harmless here.

---

## Decision 8 — Minimal, additive observability surface

**Decision**: Beyond the inherited `http_request_duration_seconds` / `http_request_total`
middleware metrics and the per-request span, the audit slice adds:
- `bff_audit_query_total{outcome}` — counts query fan-outs by outcome (`ok` / `client_error` /
  `upstream_error`).
- `bff_audit_export_total{outcome}` — counts export fan-outs by outcome (`ok` / `client_error` /
  `upstream_error` / `error` where `error` = mid-stream abort, Decision 5).
- Structured logs: `audit.query.proxied`, `audit.export.started`, `audit.export.completed`,
  `audit.export.proxy_read_error`, each with the request id and (for rejections) the relayed
  upstream status.

**Rationale**: gives operators per-endpoint visibility and makes the mid-stream-abort path
observable (Principle V) without over-instrumenting a thin proxy (Principle II). Mirrors the
auditor's own export observability naming for symmetry.

---

## Decision 9 — Downstream base URL is configuration; egress is explicit

**Decision**: The auditor's base URL is a config value on the `dashboard-api` service
(`downstreams.auditor.base_url`, default the in-cluster `http://client-auditor:8088`, overridable
via `AGENTKEEPER_DOWNSTREAMS_AUDITOR_BASE_URL`), loaded with the same viper pattern as the other
services. A bounded client timeout for the **query** call is configurable
(`downstreams.auditor.timeout`, default `10s`); the **export** call uses a context **without** a
short overall deadline so large streamed exports are not cut off (the dashboard/client and
server write-timeout policy bound it instead — consistent with the auditor's own export
write-timeout note).

**Rationale**:
- Kubernetes-deployable with explicit config and dependency assumptions (Constitution Delivery
  rules). `client-auditor:8088` is the confirmed in-cluster service/port
  (`deploy/kustomize/client-auditor/base/service.yaml`).
- A short timeout is correct for the bounded query (page-sized) but wrong for a long streaming
  export; separating them avoids truncating valid large exports while still bounding the query.

**Alternatives considered**:
- *Single shared timeout for both*: rejected — either too short for exports or too long for
  queries. Per-call policy is the minimal correct design.

---

## Resolved unknowns summary

| Unknown (Technical Context)                                   | Resolution |
|--------------------------------------------------------------|------------|
| How filters/cursors/page_size/format are passed downstream   | Decision 1 — forward raw query string |
| How the window cap is enforced "consistently"                | Decision 2 — relay the auditor's rejection |
| Whose `elapsed_ms` the query returns                         | Decision 3 — the auditor's, relayed |
| How export avoids buffering & preserves type/filename        | Decision 4 — streaming copy + header preserve |
| **Exact mid-stream export failure signal** (spec marker)     | Decision 5 — `panic(http.ErrAbortHandler)` + log + metric |
| How "no audit of audit" is guaranteed                        | Decision 6 — structurally unwired from any emitter |
| Operator-identity threading + observability                  | Decision 7 / 8 — reuse foundation; add 2 counters |
| Downstream address & timeout policy                          | Decision 9 — config; per-call timeout |

No `[NEEDS CLARIFICATION]` items remain.
