# Data Model: Session Manager

**Feature Branch**: `003-session-manager`
**Date**: 2026-04-14

## Core Entities

### Session

A time-bounded authenticated context linking a client identity to a bearer token.
Sessions are created when a client authenticates and expire after a configurable
TTL. Only the cryptographic hash of the token is persisted (FR-008).

| Field            | Type              | Required    | Description                                          |
|------------------|-------------------|-------------|------------------------------------------------------|
| `id`             | `uuid.UUID`       | Yes (gen)   | System-generated primary key                         |
| `clientID`       | `uuid.UUID`       | Yes         | Client identity from client registry                 |
| `tokenHash`      | `string`          | Yes (gen)   | SHA-256 hash of the opaque bearer token (hex)        |
| `status`         | `SessionStatus`   | Yes (gen)   | One of: `active`, `expired`, `revoked`               |
| `createdAt`      | `time.Time`       | Yes (gen)   | UTC creation timestamp                               |
| `expiresAt`      | `time.Time`       | Yes (gen)   | UTC expiry timestamp (createdAt + TTL)               |
| `lastActivityAt` | `time.Time`       | Yes (gen)   | UTC timestamp of last validation or refresh          |
| `revokedAt`      | `*time.Time`      | No          | UTC revocation timestamp (set on revoke)             |

**Status enum**: `active`, `expired`, `revoked`

**Validation rules**:
- `clientID` must be a valid UUID (non-zero)
- `tokenHash` must be non-empty, exactly 64 hex characters (SHA-256 output)
- `status` must be a valid enum value
- `expiresAt` must be after `createdAt`

**State transitions**:
```
[new] --create--> active
active --time passes / sweep--> expired
active --operator revoke------> revoked
(no other transitions: expired and revoked are terminal states)
```

### ClientCredential

A stored authentication credential for a client. Owned by the session-manager.
Contains a bcrypt-hashed secret for shared-secret authentication (FR-014).

| Field        | Type                | Required    | Description                                      |
|--------------|---------------------|-------------|--------------------------------------------------|
| `id`         | `uuid.UUID`         | Yes (gen)   | System-generated primary key                     |
| `clientID`   | `uuid.UUID`         | Yes         | FK to external client identity                   |
| `secretHash` | `string`            | Yes         | bcrypt hash of the client secret                 |
| `status`     | `CredentialStatus`  | Yes (gen)   | One of: `active`, `revoked`                      |
| `createdAt`  | `time.Time`         | Yes (gen)   | UTC creation timestamp                           |
| `lastUsedAt` | `*time.Time`        | No          | UTC timestamp of last successful authentication  |

**Status enum**: `active`, `revoked`

**Validation rules**:
- `clientID` must be a valid UUID (non-zero)
- `secretHash` must be non-empty (bcrypt output)
- `status` must be a valid enum value
- A client may have multiple credentials (one-to-many), but only `active`
  credentials are used for authentication

**State transitions**:
```
[new] --provision--> active
active --revoke----> revoked
(credential rotation is deferred per spec assumptions)
```

### Client (External Reference)

Not persisted by session-manager. Resolved at session creation time via the client
registry service (client-admin). The session-manager caches the resolved client
data within the session validation cache entry.

| Field    | Type              | Source          | Description                       |
|----------|-------------------|-----------------|-----------------------------------|
| `id`     | `uuid.UUID`       | client-admin    | Client identity                   |
| `status` | `string`          | client-admin    | `active`, `suspended`, `deleted`  |
| `roles`  | `[]ClientRole`    | client-admin    | Assigned role names               |

## PostgreSQL Schema

### Table: sessions

```sql
CREATE TABLE sessions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id        UUID NOT NULL,
    token_hash       TEXT NOT NULL UNIQUE,
    status           TEXT NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active', 'expired', 'revoked')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at       TIMESTAMPTZ NOT NULL,
    last_activity_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at       TIMESTAMPTZ
);

CREATE INDEX idx_sessions_client_id ON sessions (client_id);
CREATE INDEX idx_sessions_status_expires ON sessions (status, expires_at)
    WHERE status = 'active';
CREATE INDEX idx_sessions_token_hash ON sessions (token_hash);
```

The partial index `idx_sessions_status_expires` accelerates the background sweep
query: `UPDATE sessions SET status = 'expired' WHERE status = 'active' AND expires_at < now()`.

The unique index on `token_hash` ensures no two sessions share the same token
hash (collision resistance confirmation).

### Table: client_credentials

```sql
CREATE TABLE client_credentials (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id   UUID NOT NULL,
    secret_hash TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active'
                CHECK (status IN ('active', 'revoked')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ
);

CREATE INDEX idx_client_credentials_client_id ON client_credentials (client_id)
    WHERE status = 'active';
```

The partial index on `client_id WHERE status = 'active'` accelerates credential
lookups during authentication (only active credentials are checked).

## Entity Relationships

```
Client (external, 1) ----< (N) ClientCredential
Client (external, 1) ----< (N) Session

Session lifecycle:
  authenticate(clientID, secret)
    → resolve client via client-admin (status + roles)
    → verify credential via CredentialRepository
    → create session with token hash + TTL
    → return opaque token to caller

  validate(token)
    → hash token → lookup session by token_hash
    → check status (active?) and expiry (not past?)
    → resolve roles (from cache or client-admin)
    → return validation result

  revoke(clientID)
    → UPDATE sessions SET status='revoked', revoked_at=now()
      WHERE client_id=:clientID AND status='active'
    → invalidate cache entries
```

## Session Validation Cache Entry

The optional in-process cache stores denormalized session data for fast validation
lookups on the hot-path (FR-011).

| Field       | Type              | Description                                   |
|-------------|-------------------|-----------------------------------------------|
| `tokenHash` | `string`          | Cache key (SHA-256 hex of opaque token)        |
| `sessionID` | `uuid.UUID`       | Session primary key                            |
| `clientID`  | `uuid.UUID`       | Client identity                                |
| `roles`     | `[]string`        | Client roles resolved at session creation      |
| `status`    | `SessionStatus`   | Session status at cache time                   |
| `expiresAt` | `time.Time`       | Session expiry time                            |
| `loadedAt`  | `time.Time`       | Cache entry creation time                      |

**TTL**: Configurable (default: 30s). Entries are lazily evicted on read if expired.
**Invalidation**: Explicit per-client invalidation on session revocation.
**Graceful degradation**: When cache is disabled or unavailable, all lookups go
directly to the database (FR-011, SC-005).
