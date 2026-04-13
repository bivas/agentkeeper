# Data Model: Client Admin Service

**Feature Branch**: `002-client-admin`
**Date**: 2026-04-13

## Core Entities

### Client

A registered consumer of the secret management platform. Identified by a
system-generated UUID. Carries a display name, optional metadata, and a
lifecycle status.

| Field        | Type                | Required    | Description                                 |
|--------------|---------------------|-------------|---------------------------------------------|
| `id`         | `uuid.UUID`         | Yes (gen)   | System-generated primary key                |
| `displayName`| `string`            | Yes         | Unique among active clients (FR-002)        |
| `status`     | `ClientStatus`      | Yes (gen)   | One of: `active`, `suspended`, `deleted`    |
| `metadata`   | `map[string]string` | No          | Arbitrary key-value pairs                   |
| `createdAt`  | `time.Time`         | Yes (gen)   | UTC creation timestamp                      |
| `updatedAt`  | `time.Time`         | Yes (gen)   | UTC last-modified timestamp                 |
| `deletedAt`  | `*time.Time`        | No          | UTC soft-deletion timestamp (FR-003)        |

**Status enum**: `active`, `suspended`, `deleted` (FR-022 includes `suspended`
in schema even though suspend/unsuspend API is deferred per Board Q-3).

**Validation rules**:
- `displayName` must be non-empty, max 256 characters
- `displayName` must be unique across active (non-deleted) clients (FR-002)
- `metadata` keys max 64 characters, values max 1024 characters
- `status` must be a valid enum value

**State transitions**:
```
[new] --create--> active
active --delete--> deleted
(suspended state exists in schema but transitions deferred per Q-3)
```

### Role

A named capability that can be assigned to clients.

| Field       | Type        | Required    | Description                            |
|-------------|-------------|-------------|----------------------------------------|
| `id`        | `uuid.UUID` | Yes (gen)   | System-generated primary key           |
| `name`      | `string`    | Yes         | Unique lowercase role name             |
| `createdAt` | `time.Time` | Yes (gen)   | UTC creation timestamp                 |

**Seed roles**: `reader`, `writer`, `admin` — pre-created during initial migration
(FR-005, US-5 AS-1).

**Validation rules**:
- `name` must be non-empty, lowercase, max 64 characters
- `name` must be unique across all roles (FR-005 US-5 AS-3)
- Deletion only allowed when no clients are assigned (FR-006)

### ClientRole

Join entity recording the assignment of a role to a client.

| Field        | Type        | Required    | Description                            |
|--------------|-------------|-------------|----------------------------------------|
| `clientId`   | `uuid.UUID` | Yes         | FK to Client                           |
| `roleId`     | `uuid.UUID` | Yes         | FK to Role                             |
| `assignedAt` | `time.Time` | Yes (gen)   | UTC timestamp of assignment            |
| `assignedBy` | `string`    | Yes         | Actor ID who made the assignment       |

**Constraints**:
- Composite unique key on (`clientId`, `roleId`)
- Assignment is idempotent — re-assigning the same role is a no-op (FR-007)
- Only active clients can receive role assignments (FR-008)

### PathRule

A client-level authorization rule granting access to a logical secret path
or path prefix.

| Field       | Type          | Required    | Description                            |
|-------------|---------------|-------------|----------------------------------------|
| `id`        | `uuid.UUID`   | Yes (gen)   | System-generated primary key           |
| `clientId`  | `uuid.UUID`   | Yes         | FK to Client                           |
| `pattern`   | `string`      | Yes         | Path pattern (exact or wildcard)       |
| `patternType`| `PatternType`| Yes (gen)   | `exact` or `prefix_wildcard`           |
| `effect`    | `string`      | Yes (gen)   | Always `allow` in v1                   |
| `createdAt` | `time.Time`   | Yes (gen)   | UTC creation timestamp                 |
| `createdBy` | `string`      | Yes         | Actor ID who granted the rule          |

**Pattern semantics**:
- Exact: `payments/db-password` — matches only that exact path
- Prefix wildcard: `payments/*` — matches `payments/` and everything below
- The `patternType` is derived from the pattern: if it ends with `/*`, it is
  `prefix_wildcard`; otherwise `exact`

**Validation rules**:
- `pattern` must be non-empty, max 512 characters
- `pattern` must contain only alphanumeric, `-`, `_`, `/`, `.`, and `*` characters
- `*` is only valid as the final character after a `/` (i.e., `prefix/*`)
- Composite unique on (`clientId`, `pattern`) — no duplicate rules (US-2 AS-4)
- Only active clients can receive path rules (FR-008)

## PostgreSQL Schema

### Table: clients

```sql
CREATE TABLE clients (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    display_name TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active'
                CHECK (status IN ('active', 'suspended', 'deleted')),
    metadata    JSONB,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_clients_display_name_active
    ON clients (display_name) WHERE status != 'deleted';
```

The partial unique index on `display_name` enforces uniqueness only among
non-deleted clients (FR-002).

### Table: roles

```sql
CREATE TABLE roles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO roles (name) VALUES ('reader'), ('writer'), ('admin');
```

Seed roles are inserted in the initial migration (FR-005).

### Table: client_roles

```sql
CREATE TABLE client_roles (
    client_id   UUID NOT NULL REFERENCES clients(id),
    role_id     UUID NOT NULL REFERENCES roles(id),
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by TEXT NOT NULL,
    PRIMARY KEY (client_id, role_id)
);
```

### Table: path_rules

```sql
CREATE TABLE path_rules (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id    UUID NOT NULL REFERENCES clients(id),
    pattern      TEXT NOT NULL,
    pattern_type TEXT NOT NULL CHECK (pattern_type IN ('exact', 'prefix_wildcard')),
    effect       TEXT NOT NULL DEFAULT 'allow' CHECK (effect = 'allow'),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   TEXT NOT NULL,
    UNIQUE (client_id, pattern)
);

CREATE INDEX idx_path_rules_client_id ON path_rules (client_id);
```

## Entity Relationships

```
Client (1) ----< (N) ClientRole >---- (1) Role
Client (1) ----< (N) PathRule

Authorization evaluation:
  Client.status == active?
    → PathRule[] for client (cached, 30s TTL)
      → exact match first
      → longest prefix wildcard match
      → default deny
```

## Authorization Data (Cache Entry)

The authorization cache stores a denormalized view per client for fast evaluation.

| Field        | Type                | Description                              |
|--------------|---------------------|------------------------------------------|
| `clientID`   | `uuid.UUID`         | Cache key                                |
| `status`     | `ClientStatus`      | Client status at cache time              |
| `exactRules` | `map[string]bool`   | Exact path → true (fast O(1) lookup)     |
| `prefixRules`| `[]string`          | Sorted prefix patterns (longest first)   |
| `loadedAt`   | `time.Time`         | Cache entry creation time                |

**TTL**: 30 seconds (Board Q-2). Entries are lazily evicted on read if expired.
**Invalidation**: Explicit per-client invalidation on path rule grant/revoke.
