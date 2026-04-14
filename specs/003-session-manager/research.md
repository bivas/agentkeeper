# Research: Session Manager

**Feature Branch**: `003-session-manager`
**Date**: 2026-04-14

## Session Token Generation

**Decision**: `crypto/rand` producing 32 bytes of cryptographic randomness, hex-encoded
to a 64-character opaque token string.

**Rationale**: The spec requires opaque session tokens (FR-001). 32 bytes (256 bits)
provides collision resistance equivalent to UUIDv4 with additional entropy margin.
`crypto/rand` is the standard library's CSPRNG — no external dependency needed.
Hex encoding produces URL-safe output. The token is returned to the client exactly
once at session creation and never stored in plaintext (FR-008).

**Alternatives considered**:
- UUIDv4 as token: 122 bits of entropy, adequate but non-standard for session
  tokens. Session tokens benefit from higher entropy as they are bearer credentials.
- JWT: Over-engineered for an internal session token. The spec explicitly calls for
  opaque tokens with server-side validation. JWTs add signature verification complexity
  and cannot be revoked without a blocklist (defeating the purpose). JWT issuance is
  a separate concern per spec assumptions.
- Base64 encoding: Slightly shorter (43 chars) but contains `+`, `/`, `=` characters
  that require URL encoding. Hex is simpler.

## Token Hashing

**Decision**: SHA-256 hash of the raw token bytes, stored as hex string.

**Rationale**: FR-008 mandates that raw session tokens must never be persisted —
only cryptographic hashes. SHA-256 provides a one-way mapping from token to hash
and is fast enough for the validation hot-path (sub-microsecond on modern hardware).
The token hash serves as the lookup key in both the database and the cache.

**Alternatives considered**:
- bcrypt/argon2: Designed for password hashing with intentional slowness. Session
  tokens have 256 bits of entropy and are not vulnerable to dictionary attacks.
  Slow hashing would degrade the validation hot-path (SC-002: <10ms p99).
- HMAC-SHA256: Adds a server-side secret key. Useful if token rotation required,
  but adds key management complexity. A plain SHA-256 hash is sufficient given the
  high token entropy and the spec's current scope.

## Client Registry Integration

**Decision**: HTTP client calling the client-admin service's REST API over the
internal network to resolve client status and roles.

**Rationale**: FR-012 requires service isolation — the session-manager must call
the client registry (client-admin) over the network. The client-admin already
exposes `GET /v1/clients/{clientId}` which returns client status, roles, and
metadata. A thin HTTP client behind a `ClientRegistryClient` interface satisfies
the requirement while keeping the integration testable and substitutable
(Constitution §IV).

**Alternatives considered**:
- Shared database: Violates FR-012 (service isolation). The spec explicitly states
  session-manager must not own client lifecycle.
- gRPC: Would require proto definitions and a gRPC server in client-admin. The
  existing REST API is sufficient for the initial scope. gRPC can be added later
  if latency becomes a concern.
- Event-driven (Kafka/NATS): Over-engineered for synchronous status resolution.
  The session creation flow needs a real-time status check.

## Optional Session Validation Cache

**Decision**: In-process write-through cache using `sync.RWMutex` + `map[string]*cacheEntry`
keyed by token hash, with configurable TTL (default: 30s) and explicit invalidation
on revocation. The cache is optional and disabled by default.

**Rationale**: FR-011 requires an optional write-through cache for session validation
with graceful degradation. The validation endpoint is the hot-path (SC-002: <10ms p99
with cache). A simple map with RWMutex follows the same pattern established in
`internal/admin/cache/authorization_cache.go` (Constitution §II — simplest design).
Each cache entry stores the session data needed for validation (client ID, roles,
status, expiry). Cache entries are invalidated on revocation (FR-004). When the cache
is disabled or entries miss, the system falls back to database lookups, which must
still meet SC-003 (<50ms p99).

**Alternatives considered**:
- Redis/Memcached: External dependency adds operational complexity. The spec states
  the cache is optional and the system must work without it. An in-process cache
  avoids network hops and is consistent with the admin service pattern.
- `dgraph-io/ristretto`: Full-featured concurrent cache. Over-engineered when
  the keying strategy is simple (token hash → session data). Same reasoning as
  the admin service research.
- No cache option: FR-011 explicitly requires cache support.

## Client Credential Storage

**Decision**: The session-manager owns `client_credentials` table in its own database.
Credentials are stored as bcrypt hashes. A `CredentialRepository` interface provides
the data access layer.

**Rationale**: FR-014 requires a shared-secret authentication model behind a pluggable
interface. Client credentials (hashed secrets) are a session-manager concern, not a
client-admin concern. The client-admin manages client identity and roles; the
session-manager manages authentication credentials. Bcrypt is appropriate here
because credentials are user/operator-provided secrets (lower entropy than session
tokens), and bcrypt's cost factor provides brute-force resistance.

**Alternatives considered**:
- Store credentials in client-admin: Would violate the service boundary. The spec
  lists ClientCredential as a session-manager entity.
- Argon2id: Superior to bcrypt in theory but not in the Go standard ecosystem.
  `golang.org/x/crypto/bcrypt` is battle-tested and widely used. Argon2 can be
  added behind the pluggable interface later.
- SHA-256 for credentials: Insufficient for potentially low-entropy operator-set
  secrets. bcrypt's work factor protects against offline brute-force.

## Background Sweep for Expired Sessions

**Decision**: A goroutine running on a configurable interval (default: 5 minutes)
that queries for sessions past their expiry time, updates their status to "expired",
and emits audit events.

**Rationale**: FR-006 requires a background sweep to mark expired sessions and emit
audit events. The validation endpoint already rejects expired tokens in real time
(comparing `expiresAt` with current time), so the sweep is for data consistency
and audit completeness (US-5). A simple goroutine with a ticker is the simplest
design (Constitution §II). The sweep uses a single UPDATE … WHERE query to batch
status transitions, then emits individual audit events for traceability.

**Alternatives considered**:
- PostgreSQL cron job (pg_cron): Moves logic outside the application. Harder to
  test, requires PostgreSQL extension, and cannot emit Go-side audit events.
- External scheduler (Kubernetes CronJob): Adds deployment complexity for a simple
  periodic task. An in-process goroutine is simpler and testable.
- No sweep (rely on real-time rejection only): Would leave expired sessions as
  "active" in the database indefinitely. The spec requires status consistency
  and audit events for expiry (FR-006, US-5 AS-2).

## Cross-Service Session Revocation on Client Deletion

**Decision**: The session-manager exposes a `DELETE /v1/sessions/by-client/{clientId}`
internal endpoint. When client-admin soft-deletes a client, it calls this endpoint to
revoke all sessions for that client. This is documented as a future integration point —
the endpoint exists in session-manager but client-admin does not yet call it (deferred
to an integration feature).

**Rationale**: FR-013 requires cross-service session revocation when a client is
soft-deleted. The cleanest approach is an explicit API call from client-admin to
session-manager. The session-manager side can implement this endpoint now; wiring
the client-admin caller is a cross-service integration that belongs in a future
feature branch.

**Alternatives considered**:
- Webhook/event bus: Adds infrastructure complexity. A direct HTTP call between
  services is simpler and consistent with the synchronous architecture.
- Session-manager polls client-admin for deletions: Introduces polling latency and
  unnecessary load. Push-based is more responsive.

## Authentication Interface Design

**Decision**: `Authenticator` interface with a single `Authenticate(ctx, clientID, secret)
(*AuthResult, error)` method. The initial implementation uses bcrypt-based shared-secret
verification. The interface allows future authentication methods (mTLS, API keys, etc.)
to be added without changing the session creation flow.

**Rationale**: FR-014 requires a pluggable authentication interface. The interface
is narrow (single method) and sits at a meaningful architectural seam
(Constitution §IV). The concrete implementation wraps the `CredentialRepository`
and bcrypt comparison. Future authentication methods implement the same interface.

**Alternatives considered**:
- No interface (direct bcrypt in service): Would work for initial scope but violates
  FR-014's explicit pluggability requirement.
- Strategy pattern with registration: Over-engineered when there is only one
  authentication method. The interface seam is sufficient for substitution.

## PostgreSQL Driver and Migrations

**Decision**: Same as client-admin — `jackc/pgx/v5` with `pgxpool` for connection
pooling, `golang-migrate/migrate/v4` with embedded SQL migration files.

**Rationale**: Consistency with the established patterns (Constitution §II — no
unnecessary divergence). The session-manager uses its own database schema with its
own migration sequence, but the driver and migration tooling are identical.

## HTTP Router and Configuration

**Decision**: Same as client-admin — `go-chi/chi/v5` for routing, `viper` for
configuration with `AGENTKEEPER_` env prefix, `zap` for structured logging.

**Rationale**: Consistency. Default port `:8082` to avoid conflicts with
client-auditor (`:8080`) and client-admin (`:8081`).

## Testing Strategy

**Decision**: Same as client-admin — unit tests with testify + mock interfaces;
system tests with Testcontainers-go using real PostgreSQL. Additionally, the
client registry integration is tested using a mock HTTP server in system tests
(since client-admin is not started as a container in session-manager's tests).

**Rationale**: Per Constitution §I, TDD is mandatory. Each user story has at
least one system test. The client registry HTTP client is tested against a
lightweight httptest server that simulates client-admin responses.
