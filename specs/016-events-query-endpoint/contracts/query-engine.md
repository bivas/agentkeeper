# Go Interface Contract: Query Engine Seam

**Version**: 1.0
**Package**: `github.com/bivas/agentkeeper/pkg/audit`
**Purpose**: Define the replaceable query-backend boundary required by FR-012/FR-127. The
file-scan engine is the v1 implementation; a future indexed/external backend MUST satisfy
this same interface so the HTTP contract (`contracts/http-api.md`) never changes.

---

## Interface: `Querier`

```go
// Querier reads stored audit events. Implementations MUST be safe for concurrent use.
// The file-scan implementation is read-only and never mutates the audit files.
type Querier interface {
    // Query returns one page of events matching q, ordered per q's mode.
    // It returns a typed validation error (see below) for an invalid Query,
    // and a non-nil error only for unexpected backend failures. A query that
    // matches no events returns an empty EventPage with a nil error.
    Query(ctx context.Context, q Query) (EventPage, error)
}
```

**Behavioral contract**:
1. `Query` MUST call `q.Validate()` (or equivalent) and return the corresponding typed error
   before touching the backend (FR-003, FR-004).
2. Ordering:
   - Backward mode (`q.AfterID == ""`): results ordered `timestamp DESC, id DESC` (FR-005).
   - Forward mode (`q.AfterID != ""`): results ordered `timestamp ASC, id ASC` (FR-007).
3. Paging is exact: across a full backward cursor walk, every matching event appears
   **exactly once**, with no gaps or duplicates (SC-001), even across same-timestamp events
   (resolved by the `id` tiebreak).
4. Forward mode returns only events strictly greater than the marker; across successive
   polls each event is delivered **exactly once** (FR-010, SC-003).
5. Memory is bounded to O(`q.PageSize`) regardless of how many events match (SC-005).
6. An empty match set returns `EventPage{Items: nil/[], NextCursor: "", ElapsedMS: …}` with
   `err == nil` (FR-011) — never an error.
7. `ElapsedMS` MUST be populated with the wall-clock duration of the call (FR-009).
8. `ctx` cancellation/deadline MUST abort the scan and return `ctx.Err()`.

---

## Types

```go
// Query is the validated request to the engine. See data-model.md for field semantics.
type Query struct {
    Start, End time.Time

    ActorType, ActorID, ActorName      string
    Action                             string
    TargetType, TargetID, TargetName   string
    ResultStatus                       string
    CorrelationID                      string
    SourceService                      string

    PageSize int    // clamped by Validate(): <=0 -> 50, >500 -> 500
    Cursor   string // backward token; mutually exclusive with AfterID
    AfterID  string // forward token;  mutually exclusive with Cursor
}

// Validate enforces the domain rules and clamps PageSize. It returns one of the
// typed errors below. Validate is idempotent and mutates only PageSize (clamp).
func (q *Query) Validate() error

// Forward reports whether the query is in forward (live-tail) mode.
func (q Query) Forward() bool { return q.AfterID != "" }

// EventPage is one page of results.
type EventPage struct {
    Items      []Event // ordered per mode (see contract #2)
    NextCursor string  // next-page token; see data-model.md for empty/echo semantics
    ElapsedMS  int64   // wall-clock query duration in milliseconds
}
```

### Constants

```go
const (
    DefaultPageSize = 50
    MaxPageSize     = 500
    MaxQueryWindow  = 7 * 24 * time.Hour
)
```

### Typed errors

```go
var (
    ErrTimeRangeRequired = errors.New("time range required")
    ErrInvalidTimeRange  = errors.New("invalid time range")     // start > end
    ErrWindowTooLarge    = errors.New("time range exceeds 7 days")
    ErrConflictingCursor = errors.New("cursor and after_id are mutually exclusive")
    ErrInvalidCursor     = errors.New("invalid or stale cursor")
)
```

The transport layer maps each to the HTTP `error` codes in `contracts/http-api.md`. Any
other (non-typed) error from `Query` maps to `500 internal_error`.

---

## Cursor codec (internal, opaque to clients)

```go
// encodeCursor renders a composite (timestamp,id) position as a URL-safe base64 token.
func encodeCursor(ts time.Time, id string) string

// decodeCursor parses a token back into (ts,id); returns ErrInvalidCursor on any
// malformed/unparseable input (no silent fallback).
func decodeCursor(tok string) (ts time.Time, id string, err error)
```

- Encoding: `base64url("<RFC3339Nano>|<id>")`.
- Total order used for paging:
  `less(a,b) = a.ts < b.ts || (a.ts == b.ts && a.id < b.id)`.

---

## v1 Implementation: `FileScanQuerier`

```go
// NewFileScanQuerier returns a Querier that scans the append-only JSON Lines files in dir
// (the same files written by FileWriter). Read-only; safe for concurrent use.
func NewFileScanQuerier(dir string, logger *zap.Logger) *FileScanQuerier
```

**Algorithm** (per research D5/D6/D7):
1. `q.Validate()` — return typed error on failure.
2. Decode `Cursor`/`AfterID` to a boundary position (if present).
3. List `dir`; keep files whose filename UTC date intersects `[floor(Start), ceil(End)]`.
   **Date-pruning assumption (`rotate_day_boundary`)**: this prune is exact when
   `audit.rotate_day_boundary=true` (the config default, asserted in
   `internal/auditor/config/config_test.go`), because each file name encodes the UTC date of
   the rotation and size-triggered rotations stay within a single UTC day. When an operator
   sets `rotate_day_boundary=false`, a size-only rotation may produce a file that spans
   multiple UTC days; in that case a query for a later-dated sub-range could miss events
   stored in an earlier-dated file. Deployments with `rotate_day_boundary=false` should
   widen the query window by at least one day in each direction, or re-enable day-boundary
   rotation.
4. Stream each candidate file line-by-line (buffer sized for ~1 MiB events); JSON-decode
   each line to an `Event`; skip events outside `[Start, End]` or failing any filter.
5. Maintain a bounded heap of size `PageSize`:
   - Backward → min-heap keeping the largest `PageSize` matches with `less(event, cursor)`.
   - Forward  → max-heap keeping the smallest `PageSize` matches with `less(marker, event)`.
6. Drain the heap into `Items` (DESC for backward, ASC for forward); set `NextCursor`
   (oldest item for backward / newest for forward; backward empty when exhausted, forward
   echoes the marker on an empty poll); set `ElapsedMS`.
7. Emit the query span + metrics + structured log (plan §Observability Design).

**Invariants the implementation MUST uphold**: read-only (never writes/locks the active
file against the writer), O(PageSize) memory, deterministic ordering via the composite key,
and explicit error handling on every file open / read / decode (constitution §V — no silent
skips; a decode error on a malformed line is logged and surfaced, not silently dropped).

---

## Substitutability note (FR-012 / FR-127)

A future backend (e.g. SQLite FTS5 or an external log store) is introduced by providing an
alternative `Querier` and constructing it in `cmd/client-auditor/main.go`. Because the HTTP
handler depends only on `Querier`, swapping the implementation changes **no** request or
response field in `contracts/http-api.md`. Full-text search remains out of scope for v1
(FR-013/FR-075); adding it later is a backend concern behind this same seam.
