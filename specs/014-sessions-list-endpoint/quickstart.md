# Quickstart: Filterable Session List

**Branch**: `014-sessions-list-endpoint` | **Date**: 2026-06-21

This guide validates the `GET /v1/sessions` endpoint end-to-end. It references
`contracts/session-list-api.md` for the wire format and `data-model.md` for the
filter/cursor/page types; it does not duplicate implementation detail.

## Prerequisites

- Go 1.26+ (`go version`)
- Docker running (Testcontainers spins up PostgreSQL for repo + system tests)
- Repository checked out on branch `014-sessions-list-endpoint`

## Build & static gates

```bash
make fmt        # gofmt + goimports
make lint       # golangci-lint
make build      # compile all binaries (incl. session-manager)
make vulncheck  # govulncheck
```

## Unit tests (TDD inner loop)

Run the session module's unit tests (domain validation, cursor codec, service,
handler) — these must be written first and fail before implementation:

```bash
go test ./internal/session/...
# or the constitution target:
make test-unit
```

Key unit suites for this feature:

- `internal/session/domain/session_list_test.go` — `SessionFilter.Validate()`:
  required range, `end >= start`, ≤ 7-day cap, valid statuses, `limit` bounds.
- `internal/session/transport/http/cursor_test.go` — encode→decode round-trip;
  malformed (non-base64, non-JSON, wrong shape) input returns an error.
- `internal/session/postgres/session_list_repo_test.go` — keyset paging
  (no gaps/dupes), default ordering, client/status/time-range filters, empty
  result (Testcontainers PostgreSQL).
- `internal/session/service/session_list_service_test.go` — service `List()`
  passes the filter through, surfaces repo errors, records metrics.
- `internal/session/transport/http/session_list_handler_test.go` — param
  parsing, validation → 400, success → 200 with `nextCursor`.

## System tests (per user story, Testcontainers)

```bash
go test -tags system ./tests/system/ -run 'US7|US8|US9' -v
# or the constitution target:
make test-system
```

- `us7_session_list_pagination_test.go` (US1, SC-001): seed more sessions than
  one page → request with a valid window → follow `nextCursor` across pages →
  assert every seeded session appears **exactly once** and the final page has an
  empty cursor.
- `us8_session_list_grouping_test.go` (US2, SC-002): seed multiple clients with
  varying `created_at` → assert results are ordered by `client_id ASC` then
  `created_at DESC`, and the ordering holds across page boundaries.
- `us9_session_list_filter_test.go` (US3, SC-003/SC-004): assert missing range
  and > 7-day range → 400 with no data; assert `client_id`, `status` (multi),
  and combined filters return only matching sessions.

> System tests seed sessions **directly via the connection pool**
> (`env.pool`) so `created_at`, `status`, and `client_id` can be controlled
> precisely — the public `POST /v1/sessions` route always creates `active`
> sessions at "now". A `seedSession(t, clientID, status, createdAt)` helper is
> added to `tests/system/session_helpers_test.go`.

## Manual smoke test (optional)

With a session-manager instance running against a migrated database (see
`docs/` / existing run instructions) and a few sessions present:

```bash
# First page (last 7 days), client-grouped default order
curl -s "http://localhost:8081/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&limit=2" | jq

# Follow the cursor for the next page (echo nextCursor back verbatim)
curl -s "http://localhost:8081/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&limit=2&cursor=<nextCursor>" | jq

# Filter by client + statuses
curl -s "http://localhost:8081/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&client_id=<uuid>&status=active&status=revoked" | jq

# Negative: missing range → 400
curl -s -o /dev/null -w '%{http_code}\n' "http://localhost:8081/v1/sessions"

# Negative: window > 7 days → 400
curl -s -o /dev/null -w '%{http_code}\n' "http://localhost:8081/v1/sessions?start=2026-06-01T00:00:00Z&end=2026-06-21T00:00:00Z"

# Negative: malformed cursor → 400
curl -s -o /dev/null -w '%{http_code}\n' "http://localhost:8081/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&cursor=not-valid"
```

Expected: `200` for the valid requests (with `nextCursor` populated until the
last page, then `""`); `400` for each negative case.

## Done / acceptance

- All five unit suites green; `make test-unit` passes with coverage.
- `US7`, `US8`, `US9` system tests green; `make test-system` passes.
- `make fmt`, `make lint`, `make vulncheck`, `make build` all clean.
- Migration `003_sessions_list_index` applies (and reverts) cleanly.
- Endpoint behavior matches `contracts/session-list-api.md` for all documented
  success and error cases (FR-001…FR-011; SC-001…SC-005).

## FR / SC traceability

Checked coverage map for feature `014-sessions-list-endpoint`. Wire contract:
`contracts/session-list-api.md`. No gaps identified.

### Functional requirements

- [x] **FR-001** — Read endpoint returns a session list. Covered by
  `routes.go` (`GET /v1/sessions`), `session_list_handler.go`, and
  `TestHandler_ListSessions_ValidWindow`; system: `TestUS7_SessionListPagination`.
- [x] **FR-002** — Time range required on every request. Covered by
  `TestSessionFilter_Validate_MissingStart`, `_MissingEnd`, `_MissingStartAndEnd`;
  `TestHandler_ListSessions_MissingStartEnd`; system: `TestUS9_SessionListFilters`
  (missing range → 400).
- [x] **FR-003** — Maximum 7-day window enforced. Covered by
  `TestSessionFilter_Validate_WindowExceeds7Days`, `_WindowExactly7Days`;
  `TestHandler_ListSessions_WindowExceeds7Days`; system: `TestUS9_SessionListFilters`
  (> 7-day window → 400).
- [x] **FR-004** — Filter by single client identifier. Covered by
  `TestSessionRepository_List_ClientIDFilter`, `TestHandler_ListSessions_CombinedFilters`;
  system: `TestUS9_SessionListFilters` (client-only filter).
- [x] **FR-005** — Filter by one or more statuses (matches ANY). Covered by
  `TestSessionFilter_Validate_InvalidStatus`, `_ValidStatuses`;
  `TestSessionRepository_List_StatusFilter`, `_CombinedClientStatusWindow`;
  `TestHandler_ListSessions_UnknownStatus`, `_RepeatedStatusParams`; system:
  `TestUS9_SessionListFilters` (status-only and combined filters).
- [x] **FR-006** — Cursor-based pagination with empty terminal cursor. Covered by
  `TestSessionRepository_List_KeysetPaging`, `_LimitPlusOneDetection`;
  `TestEncodeDecodeCursor_RoundTrip`; `TestHandler_ListSessions_ValidWindow`; system:
  `TestUS7_SessionListPagination`.
- [x] **FR-007** — Default order: `client_id ASC`, `created_at DESC`. Covered by
  `TestSessionRepository_List_DefaultOrdering`, `_MultiClientOrdering`; system:
  `TestUS8_SessionListGrouping`.
- [x] **FR-008** — Stable, deterministic ordering across pages (no gaps/dupes).
  Covered by `TestSessionRepository_List_KeysetPaging`,
  `_EqualCreatedAtTiebreakByID`; system: `TestUS7_SessionListPagination`,
  `TestUS8_SessionListGrouping`.
- [x] **FR-009** — No matches → empty list + 200. Covered by
  `TestSessionRepository_List_EmptyResult`, `TestHandler_ListSessions_NoMatches`;
  system: `TestUS9_SessionListFilters` (filter with no matches).
- [x] **FR-010** — Standard middleware stack (request ID, logging, panic recovery,
  OTel). Covered by `routes.go` (route mounted under existing middleware chain);
  handler/service metrics in `session_service.go` (`session_list_total`,
  `session_list_duration_seconds`).
- [x] **FR-011** — Malformed cursor → client error. Covered by
  `TestDecodeCursor_NonBase64`, `_NonJSON`, `_WrongShape`;
  `TestHandler_ListSessions_MalformedCursor`; system: `TestUS9_SessionListFilters`
  (malformed cursor → 400).

### Success criteria

- [x] **SC-001** — Every session in window appears exactly once via cursor paging.
  Covered by `TestSessionRepository_List_KeysetPaging`; system:
  `TestUS7_SessionListPagination`.
- [x] **SC-002** — Client-grouped, newest-first ordering stable across pages.
  Covered by `TestSessionRepository_List_MultiClientOrdering`,
  `_EqualCreatedAtTiebreakByID`; system: `TestUS8_SessionListGrouping`.
- [x] **SC-003** — Missing or oversized range rejected with no data. Covered by
  handler/domain tests above (FR-002/FR-003); system: `TestUS9_SessionListFilters`.
- [x] **SC-004** — Client and/or status filters return only matching sessions.
  Covered by repo/handler filter tests above (FR-004/FR-005); system:
  `TestUS9_SessionListFilters`.
- [x] **SC-005** — Per-page work bounded by page size, independent of total count.
  Covered by `TestSessionRepository_List_BoundedPerPageCost`,
  `_LimitPlusOneDetection`; index `003_sessions_list_index` supports keyset scan.
