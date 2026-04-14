# Research: Client Admin Service

**Feature Branch**: `002-client-admin`
**Date**: 2026-04-13

## PostgreSQL Driver

**Decision**: `jackc/pgx/v5` with `pgxpool` for connection pooling.

**Rationale**: pgx is the de facto standard pure-Go PostgreSQL driver. v5 provides
native PostgreSQL type support, prepared statement caching, connection pooling via
`pgxpool`, and structured error handling with PostgreSQL error codes. The pool
manages idle connections and health checks transparently.

**Alternatives considered**:
- `lib/pq`: Maintenance mode, no connection pooling built-in, lacks modern features.
- `database/sql` + pgx stdlib adapter: Adds an unnecessary abstraction layer when
  pgx's native API is simpler and more performant for our use case.

## Database Migrations

**Decision**: `golang-migrate/migrate/v4` with embedded SQL migration files.

**Rationale**: golang-migrate is the most widely adopted Go migration library. It
supports embedding migration files via `embed.FS`, PostgreSQL via pgx driver, and
provides both a CLI and library API. Migrations run at startup before the service
accepts traffic, using an advisory lock to prevent concurrent migration execution
across replicas.

**Alternatives considered**:
- `pressly/goose`: Good but less ecosystem adoption. golang-migrate's `embed.FS`
  support and advisory locking make it the simpler choice.
- Manual SQL execution: Fragile, no version tracking, no rollback support.

## In-Memory Authorization Cache

**Decision**: Custom cache with `sync.RWMutex` + `map[string]*cacheEntry` with 30s
TTL and explicit invalidation.

**Rationale**: The cache requirements are narrow — keyed by client ID, storing a
client's path rules for authorization evaluation. A simple map with RWMutex is the
simplest design that satisfies the spec (Constitution §II). Each entry tracks its
creation time; reads check TTL and evict lazily. Path rule mutations call
`Invalidate(clientID)` to remove the entry immediately.

**Alternatives considered**:
- `dgraph-io/ristretto`: Full-featured concurrent cache with admission policy. Over-
  engineered for our scope — we cache by client ID, not by arbitrary keys, and don't
  need frequency-based admission.
- `patrickmn/go-cache`: Simpler but pulls in an external dependency for something
  achievable in ~60 lines of code. No lazy per-key invalidation.
- No cache: Would make the authorization check API hit PostgreSQL on every call.
  The spec explicitly requires caching (FR-014, Board Q-2).

## Audit Event Emission

**Decision**: Import `github.com/bivas/agentkeeper/pkg/audit` Go SDK directly and
call `Auditor.Write()` for each lifecycle event.

**Rationale**: The 001-client-auditor was designed as a library-first architecture
(FR-019 of 001-spec). Internal Go services import `pkg/audit` directly without the
HTTP hop. The client-admin service constructs an `audit.Event` for each lifecycle
operation (client.create, client.delete, role.assign, role.revoke, path.grant,
path.revoke) and writes it via the Auditor interface. Best-effort semantics (FR-016):
if the write fails, log the error, increment a failure metric, and proceed.

**Alternatives considered**:
- HTTP client to client-auditor: Unnecessary network hop when both services can share
  the Go library. The HTTP API exists for non-Go consumers.
- Async event queue: Over-engineered for best-effort emission. Direct synchronous
  call with error handling is simpler.

## Authorization Evaluation Algorithm

**Decision**: Default-deny with exact-match-first, then longest-prefix-match.

**Rationale**: The spec defines a clear evaluation order (FR-010, FR-012):
1. Check client status — if not `active`, deny immediately
2. Look up cached path rules for the client (cache miss → load from DB)
3. Check for exact match on the requested path
4. If no exact match, find the longest prefix wildcard match
5. If no match, deny (default-deny)

This is a straightforward linear scan over a client's path rules. Given the expected
scale (tens to hundreds of rules per client, not millions), a sorted slice with
binary search for prefix matching is sufficient. No need for a trie or radix tree.

**Alternatives considered**:
- Trie/radix tree: Optimal for large rule sets but over-engineered for initial
  scope. Can be introduced later if performance profiling shows a need.

## HTTP Router

**Decision**: `go-chi/chi/v5` — same as 001-client-auditor.

**Rationale**: Consistency with existing service. chi is stdlib-compatible, minimal,
and already a project dependency. No reason to introduce a different router.

## Configuration Pattern

**Decision**: Viper with YAML config + `AGENTKEEPER_` env var prefix — same pattern
as 001-client-auditor.

**Rationale**: Consistency with existing service. The client-admin config adds
sections for `database` (connection string, pool settings, migration) and `cache`
(TTL) alongside the existing `server`, `log`, and a new `audit` section pointing
to the auditor output directory.

## Testing Strategy

**Decision**: Unit tests with testify + mock interfaces; system tests with
Testcontainers-go using real PostgreSQL and client-auditor containers.

**Rationale**: Per Constitution §I, TDD is mandatory. Repository interfaces enable
testing service logic without a database. System tests spin up PostgreSQL via
Testcontainers and exercise the full HTTP API. The 001 service already uses
Testcontainers for system tests — same pattern applies.

**New dependency**: `testcontainers/testcontainers-go` with PostgreSQL module.
