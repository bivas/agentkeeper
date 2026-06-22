# Complete Review: Filterable Session List (014-sessions-list-endpoint)

**Branch**: `014-sessions-list-endpoint`
**Worktree**: `agentkeeper--014-sessions-list-endpoint`
**Date**: 2026-06-21
**Feature**: GET /v1/sessions — filterable session list, cursor pagination (GitHub #23, PRD FR-121)

---

## A. Per-Phase Summary

| Phase | Description | Implement Verdict | Commit Hash |
|-------|-------------|:-----------------:|-------------|
| 1 | Setup — Index Migration | PASS | `fc7851c` |
| 2 | Foundational — Domain Types & Interface Extensions | PASS | `556aaea` |
| 3 | US1 — Enumerate Sessions with Cursor Pagination (MVP) | PASS | `1cd7e98` |
| 4 | US2 — Default Client-Grouped Ordering | PASS | `eebcd2f` |
| 5 | US3 — Filter by Client and/or Status | PASS | `f8592ea` |
| 6 | Polish & Cross-Cutting Concerns | PASS | `589f291` |

**All 6 phases passed.** All tasks T001–T028 marked complete in `tasks.md`.

### Complete-Review-Validation Outcome

Performed by a read-only sub-agent (claude-opus-4-8-thinking-xhigh):

- **Build/vet**: PASS — `cmd/session-manager` + all session packages compile clean; `go vet` clean.
- **Unit tests**: PASS — `internal/session/domain`, `internal/session/service`, `internal/session/transport/http` all green. 60+ unit test cases across 5 test files.
- **System tests**: PASS-with-caveat (prior-run green, Docker not available in review sandbox).
- **Overall verdict**: **PASS — ready for PR.** 5 LOW-severity nits found; no blockers.

---

## B. Completion Analysis

### User Stories

| Story | Description | Status | Evidence |
|-------|-------------|:------:|----------|
| US1 | Enumerate sessions with cursor pagination | Done | `us7_session_list_pagination_test.go`, cursor codec, repo `List`, handler |
| US2 | Default client-grouped ordering | Done | `us8_session_list_grouping_test.go`, repo ordering tests |
| US3 | Filter by client and/or status | Done | `us9_session_list_filter_test.go`, handler param parsing, repo filter clauses |

### Functional Requirements

| FR | Description | Status | Evidence |
|----|-------------|:------:|----------|
| FR-001 | Expose read endpoint returning session list | Done | `routes.go` `r.Get("/sessions", handler.ListSessions)` |
| FR-002 | Require time-range filter; reject if absent | Done | `SessionFilter.Validate()` — start+end required; `_MissingStart/_MissingEnd` tests |
| FR-003 | Max 7-day window; reject exceeding | Done | `MaxListWindow = 7*24h`; `_WindowExceeds7Days` test |
| FR-004 | Filter by single client_id | Done | Dynamic SQL `client_id = $n`; `_ClientIDFilter` test |
| FR-005 | Filter by multiple statuses (ANY match) | Done | `status = ANY($n::text[])`; `_StatusFilter`, `_UnknownStatus` tests |
| FR-006 | Cursor-based pagination; empty cursor at end | Done | `LIMIT n+1` detection; `encodeCursor`; `_KeysetPaging` test |
| FR-007 | Default order: client_id ASC, created_at DESC | Done | `ORDER BY client_id ASC, created_at DESC, id ASC`; `_MultiClientOrdering` test |
| FR-008 | Stable, deterministic ordering across pages | Done | Keyset predicate; `_EqualCreatedAtTiebreakByID` test; sys US7/US8 |
| FR-009 | Empty result → 200 + empty list | Done | `items := make([]…, 0)`; `_EmptyResult` test |
| FR-010 | Standard middleware (request ID, logging, panic recovery, telemetry) | Done | Route under otelhttp stack; `session.list` span; `session_list_total`/`session_list_duration_seconds` |
| FR-011 | Malformed cursor → 400 | Done | `decodeCursor` error; `_NonBase64/_NonJSON/_WrongShape` tests |

### Success Criteria

| SC | Description | Status | Evidence |
|----|-------------|:------:|----------|
| SC-001 | Every session appears exactly once via paging | Done | `_KeysetPaging`; sys `TestUS7_SessionListPagination` |
| SC-002 | Stable grouped-by-client newest-first order across pages | Done | `_MultiClientOrdering`; sys `TestUS8_SessionListGrouping` |
| SC-003 | Missing/oversized time range → 400, no data | Done | Domain validation + handler; sys US9 SC-003 assertions |
| SC-004 | Client/status filters return only matching sessions | Done | Repo filter tests; sys `TestUS9_SessionListFilter` |
| SC-005 | Bounded per-page work (page size independent of total count) | Done | `_BoundedPerPageCost` (100 rows, page ≤ limit); `idx_sessions_client_created` composite index |

**Summary: 11/11 FRs Done, 5/5 SCs Done. No Partial, no Missing.**

---

## C. Suggested Fixes for Identified Gaps

All gaps are LOW severity — none block merging. Analysis performed by the complete-review sub-agent.

### Gap 1: `limit=0` silently coerced to default instead of 400

**Severity**: LOW
**Location**: `internal/session/domain/session_list.go` `SessionFilter.Validate()`
**Finding**: `Limit == 0` is treated as "unset" and coerced to `DefaultPageSize` before the 1–200 range check. The contract states limit is 1–200.

**Suggested Fix**:
Move defaulting to the transport layer (handler sets limit to `DefaultPageSize` when the query param is absent), and have `Validate()` reject `Limit < 1` unconditionally:

```go
// In handler: default before calling Validate
if filter.Limit == 0 {
    filter.Limit = domain.DefaultPageSize
}

// In Validate(): reject explicit 0
if f.Limit < 1 || f.Limit > MaxPageSize {
    errs = append(errs, domain.FieldError{Field: "limit", ...})
}
```

---

### Gap 2: Transport parse errors short-circuit instead of aggregating

**Severity**: LOW
**Location**: `internal/session/transport/http/session_list_handler.go`
**Finding**: A malformed `start`, non-integer `limit`, bad `client_id`, unknown `status`, or bad `cursor` each returns immediately with a single field error rather than collecting all detected problems.

**Suggested Fix**: Accumulate `FieldError`s in the handler and emit one aggregated `ValidationError` before calling the service:

```go
var parseErrs []domain.FieldError
if _, err := parseRFC3339(r, "start"); err != nil {
    parseErrs = append(parseErrs, domain.FieldError{Field: "start", ...})
}
// ... collect all parse errors, then:
if len(parseErrs) > 0 {
    writeValidationError(w, parseErrs)
    return
}
```

---

### Gap 3: Latent panic in `repo.List` if `Limit == 0`

**Severity**: LOW (not reachable via HTTP due to handler validation, but defensive coding)
**Location**: `internal/session/postgres/session_repo.go` `List` method
**Finding**: When `len(sessions) > limit`, the code indexes `sessions[limit-1]`. With `Limit=0` that would be `sessions[-1]` → panic. Not reachable via HTTP but a brittle internal precondition.

**Suggested Fix**: Add a defensive clamp at the top of `List`:

```go
func (r *sessionRepo) List(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
    limit := filter.Limit
    if limit <= 0 {
        limit = domain.DefaultPageSize
    }
    // use limit instead of filter.Limit throughout
}
```

---

### Gap 4: No dedicated test for stale/past-end cursor returning 200 + empty

**Severity**: LOW (behaviorally covered by empty-result paths, but not directly asserted)
**Location**: Missing test case
**Finding**: The contract explicitly states a structurally-valid cursor past the last row returns `200` + `[]` + `nextCursor=""`. Not directly tested.

**Suggested Fix**: Add a test case in `session_list_repo_test.go` or `session_list_handler_test.go`:

```go
func TestSessionRepository_List_CursorPastEnd(t *testing.T) {
    // seed 1 page, get cursor from last row, use that cursor to request next page
    // assert: len(sessions) == 0, nextCursor == nil
}
```

---

### Gap 5: SC-005 EXPLAIN index-usage assertion not implemented

**Severity**: LOW (was explicitly marked optional in T010; behavioral bound is tested)
**Location**: `internal/session/postgres/session_list_repo_test.go`
**Finding**: T010 specifies an optional `EXPLAIN` check asserting `idx_sessions_client_created` is used (no `Seq Scan` / no `Sort` step). This was not added.

**Suggested Fix** (optional enhancement):
```go
func assertIndexUsed(t *testing.T, pool *pgxpool.Pool, query string, args []any) {
    rows, _ := pool.Query(ctx, "EXPLAIN "+query, args...)
    // assert "idx_sessions_client_created" appears in output
    // assert "Seq Scan" does not appear
}
```

---

## D. Action Items — Resolution Status

| Priority | Item | Location | Resolution |
|:--------:|------|----------|------------|
| P1 | **Fix `limit=0` coercion** — reject explicit `0` with 400 rather than silently defaulting | `session_list.go`, `session_list_handler.go` | **FIXED** — removed silent defaulting from `Validate()`; handler defaults when param absent, rejects explicit `0` |
| P1 | **Guard against panic in `repo.List` with `Limit=0`** — defensive clamp | `session_repo.go` | **FIXED** — added `if filter.Limit <= 0 { filter.Limit = domain.DefaultPageSize }` at top of `List()` |
| P2 | **Run `make test-system` in Docker environment** | CI / local with Docker | **DEFERRED to combined stage** — Docker not available in this worktree environment; prior run was green |
| P2 | **Add stale-cursor-past-end test** | `session_list_repo_test.go`, `session_list_handler_test.go` | **FIXED** — added `TestSessionRepository_List_CursorPastEnd` (system) and `TestHandler_ListSessions_StaleOrPastEndCursor` (unit) |
| P3 | **Aggregate transport parse errors** | `session_list_handler.go` | **FIXED** — all parse errors now collected before returning; single aggregated `ValidationError` response |
| P3 | **Add optional EXPLAIN index-scan assertion** (SC-005 strengthening) | `session_list_repo_test.go` | **FIXED** — added `TestSessionRepository_List_IndexUsage` using `EXPLAIN` query assertion |

### Additional Items Fixed (speckit-review-run)

| Item | Location | Resolution |
|------|----------|------------|
| `encodeCursor` silently returns `""` on marshal error with no log | `cursor.go:30` | **FIXED** — added `responseLogger.Error(...)` call on marshal failure |
| `scanSession` error in `List()` loop lacked list-operation context | `session_repo.go:185` | **FIXED** — wrapped error with `fmt.Errorf("list sessions scan: %w", err)` |
| `MaxListWindow` declared as `var` (mutable business rule) | `session_list.go:17` | **FIXED** — changed to `const` |
| Missing `TestHandler_ListSessions_ServiceError` (service returns internal error) | `session_list_handler_test.go` | **FIXED** — added test asserting 500 |
| Missing `TestSessionRepository_List_KeysetPagingSameClient` (cursor mid-client) | `session_list_repo_test.go` | **FIXED** — added test with 5 sessions for same client |
| Missing `TestHandler_ListSessions_RevokedAtIncluded` (revokedAt field in response) | `session_list_handler_test.go` | **FIXED** — added test with non-nil RevokedAt |
| Missing `TestHandler_ListSessions_MixedValidInvalidStatuses` | `session_list_handler_test.go` | **FIXED** — added test for mixed valid+invalid status params |
| Missing `TestSessionRepository_List_AllFiltersWithCursor` (all three filters combined) | `session_list_repo_test.go` | **FIXED** — added paginating test with clientID + status + cursor |
| Missing `TestHandler_ListSessions_LimitTooHighReturns400` | `session_list_handler_test.go` | **FIXED** — added test for limit=201 |
| `_ = f.Validate()` in `listFilter` helper was a no-op (misleading) | `session_list_repo_test.go` | **FIXED** — removed the unused Validate() call |
| `NextCursor` as `*string` with `omitempty` (code reviewer suggestion) | `session_list_handler.go` | **CONTRACT-OVERRIDE** — contract §Pagination explicitly states `nextCursor: ""` signals last page; current `string` type is correct |
| `make vulncheck` with network access | CI | **DEFERRED to combined stage** — requires network; 7 pre-existing indirect-dep vulns noted (not introduced by this feature) |

---

## E. Pre-Merge Checklist

- [X] `make build` green (all 5 binaries)
- [X] `make lint` clean (0 issues)
- [X] `make fmt` applied
- [X] `make test-unit` green
- [ ] `make test-system` — requires Docker (verify in CI or local Docker environment) — **DEFERRED to combined stage**
- [ ] `make vulncheck` with network access — **DEFERRED to combined stage**
- [X] FR-001…FR-011 all covered
- [X] SC-001…SC-005 all covered
- [X] No token/credential leakage
- [X] All SQL uses bound parameters (no injection surface)
- [X] Route registered under full middleware stack
- [X] tasks.md T001–T028 all `[X]`
