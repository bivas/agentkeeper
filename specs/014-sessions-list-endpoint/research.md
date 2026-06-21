# Research: Filterable Session List

**Branch**: `014-sessions-list-endpoint` | **Date**: 2026-06-21

All Technical Context items in `plan.md` are resolved — the feature reuses the
existing session-manager stack (Go, chi, pgx, golang-migrate, OTel) with no new
dependency. The decisions below record the design choices and rejected
alternatives. Each uses the format: **Decision / Rationale / Alternatives
considered**.

## R1 — Pagination strategy: keyset (cursor) vs offset

- **Decision**: Use **keyset (cursor) pagination**. Each page is fetched with a
  `WHERE` predicate built from the last row of the previous page over the order
  key `(client_id, created_at, id)`, with `LIMIT page_size + 1` used to detect
  whether a further page exists.
- **Rationale**: SC-005 requires per-request work proportional to page size and
  independent of total session count, and FR-008 requires stable paging with no
  gaps or duplicates even as sessions are created/expired/revoked concurrently.
  Keyset pagination delivers both: each page is an index range scan of `O(page
  size)`, and the predicate is anchored to data values (not positional offsets),
  so concurrent inserts/updates never shift the window.
- **Alternatives considered**:
  - *OFFSET/LIMIT*: rejected — `OFFSET n` forces the database to scan and
    discard `n` rows (cost grows with depth, violating SC-005) and is unstable
    under concurrent writes (rows shift between pages → gaps/duplicates,
    violating FR-008).
  - *Snapshot / materialized cursor table*: rejected as over-engineered (§II);
    no requirement justifies server-side cursor state.

## R2 — Cursor wire format

- **Decision**: The cursor is an **opaque base64url (no padding) string** whose
  decoded bytes are the JSON object `{"c":"<client_id>","t":"<created_at
  RFC3339Nano>","i":"<session_id>"}`. Encoding/decoding lives in the transport
  layer (`transport/http/cursor.go`); the decoded value maps to the domain
  `SessionCursor` value type.
- **Rationale**: Opaque to clients (they must treat it as a token and only echo
  it back), trivial to encode/decode with stdlib (`encoding/base64` +
  `encoding/json`), and self-contained so the server holds no cursor state. The
  three fields are exactly the order key needed by the keyset predicate.
- **Alternatives considered**:
  - *Signed/encrypted cursor (HMAC/AEAD)*: rejected (§II) — the cursor exposes
    only non-sensitive ordering metadata already returned in each row; signing
    adds key-management overhead with no security benefit for a read endpoint.
  - *Raw `client_id:created_at:id` string*: rejected — base64-JSON is more
    robust to delimiter/format edge cases and keeps the wire token visibly
    opaque.

## R3 — Deterministic tiebreaker

- **Decision**: Append `id ASC` as the final ordering key after `client_id ASC,
  created_at DESC`. The cursor therefore carries `id`, and the keyset predicate
  breaks ties on `id`.
- **Rationale**: Two sessions for the same client can share a `created_at`
  (spec edge case). Without a unique tiebreaker the order is non-deterministic
  and pages can overlap or skip. `id` is the primary key — guaranteed unique and
  stable — so it is the natural tiebreaker.
- **Alternatives considered**: ordering by `created_at` only (rejected —
  non-deterministic on ties, breaks FR-008).

## R4 — Time-range semantics

- **Decision**: The required time range bounds **`created_at`**:
  `created_at >= start AND created_at <= end` (inclusive). Both `start` and
  `end` are mandatory; `end` must be at or after `start`; `end - start` must be
  `<= 7 days`.
- **Rationale**: Default ordering and the dashboard's "Recent-24h" toggle are
  expressed in terms of session creation time, so bounding `created_at` is the
  intuitive and index-aligned choice. The mandatory, capped window bounds query
  cost (FR-002/FR-003) and matches the 7-day observability retention assumption
  in the spec.
- **Alternatives considered**: bounding `last_activity_at` (rejected — ordering
  and grouping are by creation time; mixing axes would confuse paging) and
  optional range (rejected — violates FR-002 and removes the cost bound).

## R5 — Multi-value status filter

- **Decision**: Accept the `status` query parameter **repeated** (e.g.
  `?status=active&status=revoked`); each value must be one of `active`,
  `expired`, `revoked`. The repository applies `AND status = ANY($n::text[])`
  with the parsed values. Omitting `status` returns all statuses (within the
  window/client filters).
- **Rationale**: Repeated query params are the standard, unambiguous way to pass
  multi-valued filters and are read directly via `r.URL.Query()["status"]`.
  `= ANY($::text[])` is a single parameterized predicate (no string
  concatenation, injection-safe) and matches the "any selected value" semantics
  of FR-005.
- **Alternatives considered**: comma-separated single value (rejected — extra
  parsing, ambiguous if a value contains a comma; repeated params are cleaner)
  and a JSON body on GET (rejected — non-idiomatic for a read endpoint).

## R6 — Index design

- **Decision**: Add `CREATE INDEX idx_sessions_client_created ON sessions
  (client_id, created_at DESC, id)` (migration `003`).
- **Rationale**: This composite index matches the default ordering `(client_id
  ASC, created_at DESC, id ASC)` and the keyset predicate, enabling an
  index-ordered range scan that yields each page in `O(page size)` without a
  sort step (SC-005). The leading `client_id` also accelerates the optional
  single-client filter; the `created_at` column supports the per-client window
  bound. Existing indexes (`idx_sessions_client_id`,
  `idx_sessions_status_expires`, `idx_sessions_token_hash`) do not cover this
  ordering.
- **Alternatives considered**:
  - *Index on `(created_at)` only*: rejected — would require a separate sort for
    the `client_id`-first ordering and would not support the keyset tiebreaker
    efficiently.
  - *Partial index filtered on status*: rejected — status is an optional,
    multi-valued filter; a partial index would not serve the unfiltered or
    multi-status cases.

## R7 — Default and maximum page size

- **Decision**: `DefaultPageSize = 50`, `MaxPageSize = 200`, defined as domain
  constants. A `limit` query parameter is optional; absent → default; values
  `<= 0` or `> MaxPageSize` are rejected as validation errors (clear client
  error rather than silent clamping).
- **Rationale**: The spec defers page size to "existing session-manager
  conventions"; none exists yet (the only prior list, `GET /v1/api-keys`, is
  unpaginated). We therefore establish explicit, bounded defaults. Rejecting
  out-of-range `limit` (instead of clamping) keeps behavior predictable and
  surfaces client mistakes, consistent with the service's explicit-validation
  posture (§V).
- **Alternatives considered**: silent clamp to max (rejected — hides client
  error); unbounded page size (rejected — violates the bounded-cost intent of
  SC-005).

## R8 — Parameter & response naming conventions

- **Decision**: **Query parameters** use snake_case (`client_id`, `status`,
  `start`, `end`, `limit`, `cursor`), matching the only existing query-param
  precedent, `GET /v1/api-keys` (`client_id`). **Response body** uses camelCase
  session fields (`sessionId`, `clientId`, `status`, `createdAt`, `expiresAt`,
  `lastActivityAt`, `revokedAt`) plus `nextCursor`, matching the existing
  `GET /v1/sessions/{id}` (`getSessionResponse`) so the Sessions resource family
  is internally consistent.
- **Rationale**: The repo is inconsistent across resources (api-keys use
  snake_case bodies; sessions/credentials use camelCase bodies). Aligning the
  new response with the sibling `sessions/{id}` body minimizes surprise for the
  dashboard BFF that already consumes session objects, while query-param
  snake_case follows the one existing list endpoint. This inconsistency is
  flagged here intentionally; a repo-wide convention cleanup is out of scope.
- **Alternatives considered**: snake_case response (rejected — would diverge
  from the sibling `GET /v1/sessions/{id}` body); camelCase query params
  (rejected — diverges from the existing `client_id` list param).

## R9 — Audit emission for a read-only list

- **Decision**: **Do not** emit an audit event for the list operation. Emit OTel
  metrics, a trace span, and structured logs instead.
- **Rationale**: The existing read paths set the precedent —
  `SessionService.Get` (fetch-by-id) emits no audit event, while only state
  mutations (`create`, `validate-denied`, `refresh`, `revoke`, `expire`) do.
  Listing mutates nothing. Constitution §V prohibits *dropping* audit/authz
  outcomes for security-relevant operations; an enumeration read has none to
  drop. Observability requirements are met via metrics/traces/logs.
- **Alternatives considered**: audit every list call (rejected — high-volume
  dashboard polling would flood the audit log with no security signal,
  inconsistent with `Get`).

## R10 — Status filtering uses stored status

- **Decision**: The `status` filter matches the **stored** `status` column
  value. Sessions whose `expires_at` has passed but that the background sweep has
  not yet marked `expired` retain `status = 'active'` and will appear under an
  `active` filter until swept.
- **Rationale**: Listing is an enumeration of persisted rows; computing an
  effective status per row at query time would defeat the index-ordered keyset
  scan and diverge from how the rest of the system represents lifecycle (the
  sweep goroutine owns the `active → expired` transition). This matches the
  data already returned by `GET /v1/sessions/{id}` (which returns the stored
  status).
- **Alternatives considered**: compute effective status in SQL (`CASE WHEN
  expires_at < now() ...`) — rejected (§II); it complicates the keyset predicate
  and is unnecessary given the existing sweep mechanism. The brief, bounded lag
  is documented behavior, not a correctness gap.

## Resolved unknowns

No `NEEDS CLARIFICATION` markers remain. The spec's open conventions (page size,
parameter naming, time-range axis, audit behavior) are resolved by R4–R10 above
with explicit rationale.
