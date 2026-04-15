# Research: MCP Client Identity via Opaque API Key

**Branch**: `007-caller-identity` | **Date**: 2026-04-15

## R1: API Key Storage Strategy (Hashing Algorithm)

**Decision**: SHA-256 for key hashing (not bcrypt).

**Rationale**: API keys are high-entropy random values (32 bytes), unlike
user-chosen passwords. bcrypt is designed for low-entropy passwords where
rainbow tables and brute-force are threats. For 256-bit random keys, SHA-256
provides equivalent security with O(1) lookup performance — critical for the
resolve endpoint which is called by every broker startup and re-validation
cycle. The existing session token storage already uses SHA-256 for the same
reason (`internal/session/service/session_service.go`).

**Alternatives considered**:
- bcrypt: Already used for `client_credentials.secret_hash`. Rejected because
  API key resolution is a hot path (periodic re-validation) and bcrypt's
  intentional slowness adds latency without security benefit for high-entropy
  keys. Additionally, bcrypt lookup requires loading all keys and iterating —
  SHA-256 enables direct indexed lookup.
- Argon2id: Same trade-offs as bcrypt. Excessive for random key material.

## R2: API Key Format and Generation

**Decision**: 32-byte random key, hex-encoded (64 characters), with `agk_`
prefix. Full format: `agk_{64 hex chars}`. Key prefix stored as first 8
characters of the hex portion (characters 5–12 of the full key).

**Rationale**: Follows the pattern established by session tokens (32 random
bytes, hex-encoded). The `agk_` prefix enables easy identification in logs
and configurations per spec assumption. The 8-character prefix provides
sufficient uniqueness for identification without leaking key material (8 hex
chars = 4 bytes = ~4 billion values).

**Alternatives considered**:
- Base64 encoding: Higher density but less human-readable in logs and CLI args.
  Hex is consistent with existing session token encoding.
- UUID-based keys: Insufficient entropy (122 bits) compared to 256 bits.
- Longer prefix (12+ chars): Unnecessary for identification. 8 chars aligns
  with the spec requirement (FR-016).

## R3: Ephemeral Session Rotation Strategy

**Decision**: Background goroutine with proactive rotation at 80% of TTL.
Uses `sync.RWMutex` for atomic session swapping. Rotation creates a new
session via session-manager before discarding the old reference.

**Rationale**: Proactive rotation (at 80% TTL) ensures a fresh session is
always available before the current one expires, avoiding a gap where
requests would fail. The 80% threshold provides a buffer for rotation
latency. The old session is not explicitly revoked — it expires naturally,
matching the spec: "the old session expires naturally — it is not forcibly
terminated."

**Alternatives considered**:
- Reactive rotation (on expiry): Rejected because it creates a window where
  requests fail while the new session is being created.
- Dual-session overlap: Rejected as unnecessarily complex. The atomic swap
  model is simpler and aligns with constitution §II.
- Channel-based rotation: Rejected in favor of mutex for simplicity. The
  rotation goroutine writes at most once per TTL period; contention is minimal.

## R4: Identity Source Architecture

**Decision**: New `internal/broker/identity/` package with `IdentitySource`
interface providing `CurrentSession() SessionContext` and `Close()`. Concrete
`callerIdentitySource` encapsulates key resolution, re-validation, and
ephemeral session rotation.

**Rationale**: The identity source is a meaningful architectural seam
(constitution §IV). It encapsulates three concerns (key resolution, periodic
re-validation, session rotation) behind a narrow interface. The broker
service only needs the current session context — it does not need to know
how the identity was established or how sessions are managed.

**Alternatives considered**:
- Embedding identity logic directly in the broker service: Rejected because
  it violates §III (layer boundaries) and §IV (interface-driven composition).
  The broker service orchestrates access flow; identity management is a
  distinct concern.
- Modifying `SessionValidator` interface: Rejected because the existing
  interface validates per-request tokens, while the identity source provides
  a pre-bound, rotated session. Different lifecycle, different interface.

## R5: Key Re-Validation Strategy

**Decision**: Background ticker at configurable interval (default 60s). On
failure, the broker enters degraded state (rejects new requests). The
re-validation calls the same resolve endpoint used at startup.

**Rationale**: Matches the spec (FR-006). Periodic polling is the simplest
approach for detecting key revocation. The resolve endpoint returns the same
response as startup resolution — no need for a separate "check validity"
endpoint.

**Alternatives considered**:
- Webhook/event-based invalidation: Rejected as out of scope and
  overengineered. Per spec, rate limiting and real-time invalidation are
  deferred.
- Passive detection (only on rotation failure): Rejected because session
  rotation may not fail even if the key is revoked (the session itself is
  independent of the key after creation).

## R6: MCP Tool Interface Migration

**Decision**: Remove `session_token` parameter entirely. New tool schema
has only `path`. The `--caller-identity` flag provides authentication
externally. No backward compatibility per spec and board directive.

**Rationale**: Matches spec FR-011 and the board directive "No backward
compatibility — session_token removed from MCP tool." The MCP tool
description changes from "Requires a valid session token" to "Retrieve
a secret by path. Authentication is handled by the server's caller identity."

**Alternatives considered**:
- Optional `session_token` for backward compat: Explicitly rejected by
  board directive.
- Dual-mode tool (key vs token): Unnecessarily complex. Constitution §II
  demands simplest design.

## R7: Session-Manager API Key Endpoints — Internal vs. Public

**Decision**: All 4 API key endpoints live in session-manager's HTTP
transport. The CRUD endpoints (create, list, revoke) are admin-facing.
The resolve endpoint is internal-facing (broker → session-manager). No
separate service or port. Same HTTP server, different URL paths.

**Rationale**: Session-manager already manages sessions and credentials —
API keys are a natural extension (per spec assumption). Adding endpoints
to the existing server avoids deploying a new service. The resolve endpoint
is protected by network policy (only broker pods can reach session-manager),
matching the spec assumption "The resolve endpoint is internal-only."

**Alternatives considered**:
- Separate microservice for API key management: Overengineered for 4
  endpoints. Violates constitution §II.
- gRPC for resolve endpoint: Unnecessary. HTTP is consistent with all
  existing inter-service communication. Latency difference is negligible
  for this call frequency.

## R8: Error Response Uniformity for Key Resolution

**Decision**: The resolve endpoint returns 404 for both non-existent and
revoked keys (FR-018). The response body is `{"error": "key_not_found",
"message": "API key not found or inactive"}` in both cases. No distinction
between "not found" and "revoked" in the response.

**Rationale**: Prevents key enumeration per FR-018 and SC-007. An attacker
probing with random keys cannot distinguish between never-existed and
revoked keys. The same principle applies to the error message returned by
the broker at startup.

**Alternatives considered**:
- Separate 404 vs 410 (Gone) for not-found vs revoked: Rejected per FR-018.
- 401 for both: Acceptable, but 404 is more accurate semantically for a
  resource resolution endpoint. The broker maps any resolve failure to its
  own startup error regardless of status code.
