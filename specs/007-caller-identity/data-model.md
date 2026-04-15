# Data Model: MCP Client Identity via Opaque API Key

**Branch**: `007-caller-identity` | **Date**: 2026-04-15

## Entities

### APIKey (session-manager domain)

Represents an opaque credential binding a pre-authenticated identity to an
MCP server process.

| Field          | Type              | Constraints                                  |
|----------------|-------------------|----------------------------------------------|
| ID             | uuid.UUID         | Primary key, generated server-side            |
| ClientID       | uuid.UUID         | NOT NULL, references client-admin registry    |
| KeyHash        | string            | NOT NULL, UNIQUE, SHA-256 hex (64 chars)      |
| KeyPrefix      | string            | NOT NULL, first 8 hex chars of key body       |
| Status         | APIKeyStatus      | NOT NULL, enum: `active`, `revoked`           |
| CreatedAt      | time.Time         | NOT NULL, server-generated                    |
| ExpiresAt      | *time.Time        | Nullable, optional expiry                     |
| RevokedAt      | *time.Time        | Nullable, set on revocation                   |
| LastValidatedAt| *time.Time        | Nullable, updated on resolve calls            |

**Status transitions**: `active` → `revoked` (terminal, irreversible).

**Validation rules**:
- `ClientID` must be non-zero UUID
- `KeyHash` must be exactly 64 hex characters
- `KeyPrefix` must be exactly 8 hex characters
- `Status` must be `active` or `revoked`
- `ExpiresAt`, if set, must be after `CreatedAt`

### ResolvedIdentity (session-manager domain)

The response from the resolve endpoint: the mapping from an API key to a
client identity.

| Field       | Type         | Description                                  |
|-------------|--------------|----------------------------------------------|
| ClientID    | uuid.UUID    | The resolved client identity                 |
| ClientStatus| string       | Current client status from registry          |
| KeyID       | uuid.UUID    | The API key's unique identifier              |
| KeyPrefix   | string       | Key prefix for audit and display             |

### CallerIdentity (broker domain)

The cached identity established at broker startup from API key resolution.
Held in memory for the process lifetime.

| Field       | Type         | Description                                  |
|-------------|--------------|----------------------------------------------|
| ClientID    | string       | Resolved client ID (UUID string)             |
| KeyID       | string       | API key ID for audit (UUID string)           |
| KeyPrefix   | string       | Key prefix for logs and audit events         |
| ResolvedAt  | time.Time    | When the key was last successfully resolved  |

### SessionContext (pkg/secret)

The set of identifiers passed to the secret provider for every access
request. Carried via `context.Context` using a typed key.

| Field         | Type   | Description                                      |
|---------------|--------|--------------------------------------------------|
| ClientID      | string | Resolved client identity                         |
| SessionID     | string | Current ephemeral session ID                     |
| CorrelationID | string | Per-request correlation identifier               |

### EphemeralSession (broker identity)

A short-lived session created after API key resolution, automatically
rotated before expiry.

| Field       | Type         | Description                                  |
|-------------|--------------|----------------------------------------------|
| SessionID   | uuid.UUID    | From session-manager session creation        |
| ClientID    | uuid.UUID    | Bound client identity                        |
| Token       | string       | Session token (used for session-manager API) |
| ExpiresAt   | time.Time    | Session expiry time                          |
| CreatedAt   | time.Time    | Session creation time                        |

## PostgreSQL Schema Extension

### Migration: `002_api_keys.up.sql` (session-manager)

```sql
CREATE TABLE api_keys (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id         UUID        NOT NULL,
    key_hash          TEXT        NOT NULL UNIQUE,
    key_prefix        TEXT        NOT NULL,
    status            TEXT        NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'revoked')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at        TIMESTAMPTZ,
    revoked_at        TIMESTAMPTZ,
    last_validated_at TIMESTAMPTZ
);

CREATE INDEX idx_api_keys_client_id ON api_keys (client_id)
    WHERE status = 'active';
CREATE INDEX idx_api_keys_key_hash ON api_keys (key_hash);
```

### Migration: `002_api_keys.down.sql`

```sql
DROP TABLE IF EXISTS api_keys;
```

## Relationships

```
┌─────────────┐      resolves to      ┌──────────────┐
│   API Key    │ ────────────────────▶ │    Client     │
│ (session-mgr)│      client_id        │ (client-admin)│
└─────────────┘                        └──────────────┘
       │
       │ resolved by broker at startup
       ▼
┌─────────────────┐    creates    ┌──────────────────┐
│ Caller Identity  │ ───────────▶ │ Ephemeral Session │
│ (broker memory)  │              │  (session-mgr DB)  │
└─────────────────┘              └──────────────────┘
       │                                  │
       │ provides SessionContext          │ session ID
       ▼                                  ▼
┌─────────────────┐
│ Secret Provider  │ ◀── SessionContext (via context.Context)
│   (pkg/secret)   │
└─────────────────┘
```

## Interfaces

### APIKeyService (session-manager domain)

```go
type APIKeyService interface {
    Create(ctx context.Context, clientID uuid.UUID, expiresAt *time.Time) (*APIKey, string, error)
    List(ctx context.Context, clientID uuid.UUID) ([]APIKey, error)
    Revoke(ctx context.Context, keyID uuid.UUID) error
    Resolve(ctx context.Context, rawKey string) (*ResolvedIdentity, error)
}
```

### APIKeyRepository (session-manager domain)

```go
type APIKeyRepository interface {
    Create(ctx context.Context, key *APIKey) error
    GetByKeyHash(ctx context.Context, keyHash string) (*APIKey, error)
    ListByClientID(ctx context.Context, clientID uuid.UUID) ([]APIKey, error)
    Revoke(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) error
    CountActiveByClientID(ctx context.Context, clientID uuid.UUID) (int, error)
    UpdateLastValidated(ctx context.Context, keyID uuid.UUID, at time.Time) error
}
```

### IdentitySource (broker domain)

```go
type IdentitySource interface {
    CurrentSession() (SessionContext, error)
    CallerIdentity() CallerIdentity
    Close() error
}
```
