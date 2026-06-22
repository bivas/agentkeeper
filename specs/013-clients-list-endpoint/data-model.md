# Phase 1 Data Model: Paginated, Filterable Client List

**Feature**: `013-clients-list-endpoint` | **Date**: 2026-06-21

This feature introduces **no new persisted entities**. It reuses the existing `clients`,
`client_roles`, `roles`, and `path_rules` tables and the existing `Client` / `ClientProfile`
domain types. The new model elements are an input **query** type, a **cursor** value type, and
an output **page** type, all in package `internal/admin/domain`.

---

## Existing entities (reused, unchanged)

### Client (`internal/admin/domain/client.go`)

| Field | Type | Notes |
|-------|------|-------|
| `ID` | `uuid.UUID` | Primary key (`clients.id`), immutable |
| `DisplayName` | `string` | `clients.display_name`, ≤ 256 chars |
| `Status` | `ClientStatus` | enum: `active` \| `suspended` \| `deleted` |
| `Metadata` | `map[string]string` | `clients.metadata` (JSONB) |
| `CreatedAt` | `time.Time` | `clients.created_at`, immutable |
| `UpdatedAt` | `time.Time` | `clients.updated_at` |
| `DeletedAt` | `*time.Time` | `clients.deleted_at` (nil unless soft-deleted) |

`ClientStatus` valid values and the validator `IsValidClientStatus(s ClientStatus) bool`
already exist and are **reused** for status-filter validation.

### ClientProfile (`internal/admin/domain/repository.go`) — the list item

```text
ClientProfile {
  Client    Client       // the row above
  Roles     []Role       // from roles ⋈ client_roles
  PathRules []PathRule   // from path_rules
}
```

This is exactly what `GET /v1/clients/{clientId}` returns today; the list reuses it (D1).

---

## New domain types (input / output value objects)

### `ListClientsQuery` — validated request

```text
ListClientsQuery {
  Statuses  []ClientStatus  // empty ⇒ no status constraint (all statuses)
  NameQuery string          // empty ⇒ no name constraint; substring match otherwise
  PageSize  int             // already validated & capped to 1..200 by the transport layer
  Cursor    *ClientCursor   // non-nil ⇒ keyset mode
  Offset    *int            // used only when Cursor == nil (offset mode); nil ⇒ 0
}
```

**Validation rules** (enforced in the transport layer before construction; see contract):
- `PageSize`: default 50 when absent; non-integer or `< 1` → 400; `> 200` → capped to 200.
- `Statuses`: each element MUST satisfy `IsValidClientStatus`; otherwise 400.
- `Offset`: default 0; non-integer or `< 0` → 400.
- `Cursor` and a non-zero `Offset` MUST NOT both be supplied → 400.
- `NameQuery`: free text; LIKE metacharacters escaped before use.

### `ClientCursor` — opaque ordering position

```text
ClientCursor {
  CreatedAt time.Time   // sort key part 1
  ID        uuid.UUID   // sort key part 2 (unique tiebreaker)
}
```

- Carried structurally inside the domain/repository (Principle III).
- Serialized to the wire by the transport codec as `base64url(JSON{"c":<RFC3339Nano>,"i":<uuid>})`.
- Decode failures (base64 / JSON / timestamp / uuid) → 400 (FR-012).

### `ClientPage` — repository/service output

```text
ClientPage {
  Clients    []ClientProfile   // ≤ PageSize items, in (created_at ASC, id ASC) order
  NextCursor *ClientCursor      // nil ⇒ this is the last page
}
```

The HTTP layer maps `Clients` → `[]clientProfileResponse` and `NextCursor` → the opaque
`nextCursor` string (empty when nil).

---

## Interface extensions

```text
// domain/repository.go
ClientRepository interface {
  ... existing methods ...
  List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)
}

// domain/service.go
ClientService interface {
  ... existing methods ...
  List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)
}
```

`clientService.List` forwards to `ClientRepository.List` with **no audit emission** (mirrors
`Get`). The test mock `mockClientService` (transport test package) gains a matching `List`.

---

## Ordering & pagination semantics

- **Total order**: `ORDER BY created_at ASC, id ASC`. `id` (UUID PK) guarantees a strict total
  order even when `created_at` ties, so pagination is gap/duplicate-free (FR-008, SC-001).
- **Keyset predicate (cursor mode)**: `(created_at, id) > ($cursorCreatedAt, $cursorId)`.
- **Next-page detection**: fetch `PageSize + 1` rows; if `PageSize + 1` returned, drop the last
  and set `NextCursor` from the `PageSize`-th row; else `NextCursor = nil`.
- **Offset mode**: `LIMIT $PageSize OFFSET $Offset`; `NextCursor` still computed from the last
  returned row when a further row exists (lets callers switch to cursor mode).
- **Empty result**: `Clients = []`, `NextCursor = nil` → `{ "clients": [], }` with 200 (FR-011).

## Backing storage

- **Table**: existing `clients` (`id, display_name, status, metadata, created_at, updated_at,
  deleted_at`). Status `CHECK` constraint already enforces the enum.
- **Batched joins**: existing `client_roles ⋈ roles` and `path_rules` (by `client_id = ANY($ids)`).
- **New index** (migration `002_add_clients_list_index`):
  `CREATE INDEX idx_clients_created_at_id ON clients (created_at, id);` — supports the
  `ORDER BY` + keyset predicate (SC-005). No column or constraint changes.

## State transitions

None. This feature is read-only and introduces no lifecycle changes. Client status values are
filter inputs only; the existing client lifecycle (create → active, delete → deleted) is
unaffected.
