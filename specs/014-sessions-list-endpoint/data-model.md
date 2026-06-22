# Data Model: Filterable Session List

**Branch**: `014-sessions-list-endpoint` | **Date**: 2026-06-21

This feature adds **no new persisted entity**. It reuses the existing `sessions`
table and introduces three in-memory value types (filter, cursor, page) in the
session-manager domain, plus one index migration.

## Existing Entity (reused)

### Session (session-manager domain — unchanged)

Defined in `internal/session/domain/session.go`. Relevant fields for listing:

| Field          | Type            | Notes                                            |
|----------------|-----------------|--------------------------------------------------|
| ID             | uuid.UUID       | Primary key; deterministic ordering tiebreaker   |
| ClientID       | uuid.UUID       | Owning client; primary grouping key              |
| Status         | SessionStatus   | enum: `active`, `expired`, `revoked` (stored)    |
| CreatedAt      | time.Time       | Window bound + secondary ordering key (DESC)     |
| ExpiresAt      | time.Time       | Returned in list items                           |
| LastActivityAt | time.Time       | Returned in list items                           |
| RevokedAt      | *time.Time      | Returned in list items (nullable)                |
| TokenHash      | string          | **Never** returned by the list endpoint          |

The list endpoint never exposes `TokenHash`.

## New Value Types (session-manager domain)

Defined in `internal/session/domain/session_list.go`.

### Constants

```go
const (
    DefaultPageSize = 50
    MaxPageSize     = 200
    MaxListWindow   = 7 * 24 * time.Hour
)
```

### SessionFilter

The validated query criteria for a list request.

| Field    | Type             | Constraints / Meaning                                              |
|----------|------------------|--------------------------------------------------------------------|
| Start    | time.Time        | Required (non-zero); inclusive lower bound on `created_at`          |
| End      | time.Time        | Required (non-zero); inclusive upper bound; `>= Start`; window ≤ 7d |
| ClientID | *uuid.UUID       | Optional; when set, `client_id = ClientID`                          |
| Statuses | []SessionStatus  | Optional; when non-empty, each must be a valid status; matches ANY  |
| Limit    | int              | `1 <= Limit <= MaxPageSize`; defaulted to `DefaultPageSize` upstream |
| Cursor   | *SessionCursor   | Optional; keyset anchor for the next page                           |

**Validation rules** (`SessionFilter.Validate() error`, returns
`*ValidationError` aggregating all violations):

- `Start` must be non-zero (field `start`, "is required") — FR-002
- `End` must be non-zero (field `end`, "is required") — FR-002
- `End` must not be before `Start` (field `end`, "must be at or after start")
- `End.Sub(Start)` must be `<= MaxListWindow` (field `end`, "time range must not exceed 7 days") — FR-003
- each entry in `Statuses` must satisfy `IsValidSessionStatus` (field `status`, "must be one of: active, expired, revoked") — FR-005
- `Limit` must be `>= 1` and `<= MaxPageSize` (field `limit`, "must be between 1 and 200") — R7

> Note: page-size defaulting (absent `limit` → `DefaultPageSize`) and cursor
> decoding are performed in the transport layer before constructing the filter;
> `Validate()` enforces the invariants on the already-parsed values.

### SessionCursor

The opaque keyset anchor identifying the last row of the previous page.

| Field     | Type       | Meaning                                   |
|-----------|------------|-------------------------------------------|
| ClientID  | uuid.UUID  | `client_id` of the last returned row      |
| CreatedAt | time.Time  | `created_at` of the last returned row     |
| ID        | uuid.UUID  | `id` of the last returned row (tiebreaker)|

Wire form (transport-only, see `contracts/session-list-api.md`): base64url(JSON
`{"c","t","i"}`). The domain type is a plain struct; encode/decode lives in
`transport/http/cursor.go`.

### SessionPage

The repository/service result: a bounded slice plus the anchor for the next
page.

| Field      | Type            | Meaning                                                       |
|------------|-----------------|---------------------------------------------------------------|
| Sessions   | []Session       | Up to `Limit` sessions, in default order                      |
| NextCursor | *SessionCursor  | Anchor for the next page; `nil` when no further results exist  |

## Ordering & Keyset Predicate

**Default order** (FR-007): `ORDER BY client_id ASC, created_at DESC, id ASC`.

**Keyset predicate** for the page after cursor `(c, t, i)` — appended to the
WHERE clause when a cursor is present:

```sql
(client_id > c)
  OR (client_id = c AND created_at < t)
  OR (client_id = c AND created_at = t AND id > i)
```

This is the exact "strictly after" condition for the default order: next client
group, or same client with an older creation time, or same client/time with a
larger id. It guarantees no gaps or duplicates across pages (FR-008).

**Next-page detection**: fetch `LIMIT Limit + 1`. If `Limit + 1` rows are
returned, drop the extra row and set `NextCursor` from the last *kept* row;
otherwise `NextCursor = nil` (FR-006).

## Repository Query (shape)

`internal/session/postgres/session_repo.go` — `List(ctx, domain.SessionFilter)`:

```sql
SELECT id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at
FROM sessions
WHERE created_at >= $1 AND created_at <= $2          -- start, end (required)
  -- [optional] AND client_id = $n                    -- when filter.ClientID != nil
  -- [optional] AND status = ANY($n::text[])          -- when len(filter.Statuses) > 0
  -- [optional] AND (keyset predicate using $n,$n+1,$n+2)  -- when filter.Cursor != nil
ORDER BY client_id ASC, created_at DESC, id ASC
LIMIT $last                                            -- Limit + 1
```

Args are appended positionally as optional clauses are added (no string
interpolation of values — all values are bound parameters; the multi-status
filter binds a single `[]string`). Rows are scanned with the existing
`scanSession` row shape (status string → `domain.SessionStatus`).

## PostgreSQL Schema Change

### Migration: `003_sessions_list_index.up.sql`

```sql
CREATE INDEX idx_sessions_client_created
    ON sessions (client_id, created_at DESC, id);
```

### Migration: `003_sessions_list_index.down.sql`

```sql
DROP INDEX IF EXISTS idx_sessions_client_created;
```

No column, constraint, or data change. The index supports the default ordering,
the keyset predicate, and the optional single-client filter (see `research.md`
R6).

## Interface Extensions

### domain.SessionRepository (add one method)

```go
type SessionRepository interface {
    // ... existing methods ...
    List(ctx context.Context, filter SessionFilter) (*SessionPage, error)
}
```

### domain.SessionService (add one method)

```go
type SessionService interface {
    // ... existing methods ...
    List(ctx context.Context, filter SessionFilter) (*SessionPage, error)
}
```

The PostgreSQL `SessionRepository` and `SessionServiceImpl` implement the new
methods; existing test mocks (`internal/session/service` repo mock,
`internal/session/transport/http/mock_test.go`) are updated to satisfy the
extended interfaces.

## Relationships

```
GET /v1/sessions  (transport)
   │  parse query params → decode cursor → build SessionFilter
   ▼
SessionService.List  (service: validate via filter, metrics/trace/logs)
   │
   ▼
SessionRepository.List  (postgres: keyset SQL over idx_sessions_client_created)
   │
   ▼
SessionPage { Sessions []Session, NextCursor *SessionCursor }
   │  encode NextCursor → opaque string
   ▼
{ "sessions": [...], "nextCursor": "<opaque|empty>" }   (200)
```
