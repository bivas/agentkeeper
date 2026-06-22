# Contract: `GET /v1/clients` — Paginated, Filterable Client List

**Feature**: `013-clients-list-endpoint` | **Service**: `client-admin` | **Date**: 2026-06-21

This contract defines the externally observable HTTP behavior of the new endpoint and the
internal Go interface contract it depends on. JSON uses **camelCase** (client-admin
convention). Authentication/authorization match existing client-admin read routes (no new
authz introduced).

---

## 1. HTTP endpoint

### Request

```
GET /v1/clients?status={status}&name={substring}&pageSize={n}&cursor={token}&offset={m}
```

| Param | In | Type | Default | Rules |
|-------|----|------|---------|-------|
| `status` | query (repeatable) | string enum | — (all) | One of `active`, `suspended`, `deleted`. Repeat for OR: `?status=active&status=suspended`. Any invalid value → 400. Absent ⇒ no status constraint (all statuses, **including `deleted`**). |
| `name` | query | string | "" | Case-insensitive **substring** match on `displayName`. LIKE metacharacters escaped (literal). Empty/absent ⇒ no name constraint. |
| `pageSize` | query | integer | 50 | `> 200` ⇒ capped to 200 (success). Non-integer or `< 1` → 400. |
| `cursor` | query | opaque string | — | Opaque `nextCursor` from a prior response. Unparseable/tampered → 400. A well-formed cursor positioned past the end of the data → empty page + 200 (not an error). Mutually exclusive with `offset`. |
| `offset` | query | integer | 0 | `>= 0`. Non-integer or `< 0` → 400. Mutually exclusive with `cursor`. |

Route registration order: `GET /v1/clients` MUST be registered **before**
`GET /v1/clients/{clientId}` (chi distinguishes them; explicit ordering documents intent).

### Success response — `200 OK`

```json
{
  "clients": [
    {
      "id": "f6c0...uuid",
      "displayName": "billing-service",
      "status": "active",
      "metadata": { "team": "payments" },
      "roles": [ { "id": "...", "name": "reader" } ],
      "pathRules": [ { "id": "...", "pattern": "secret/data/*", "patternType": "...", "effect": "allow" } ],
      "createdAt": "2026-06-01T10:00:00Z",
      "updatedAt": "2026-06-01T10:00:00Z"
    }
  ],
  "nextCursor": "eyJjIjoiMjAyNi0wNi0wMVQxMDowMDowMFoiLCJpIjoiZjZjMC4uLiJ9"
}
```

- `clients`: array of **at most `pageSize`** items. Each item's shape is **identical** to the
  body of `GET /v1/clients/{clientId}` (`clientProfileResponse`, incl. `roles`, `pathRules`).
- `nextCursor`: opaque token to fetch the next page. **Omitted/empty when no further results**
  (last page). Following it across pages yields every client exactly once, no gaps/duplicates.
- Items ordered by `(createdAt ASC, id ASC)` — stable & deterministic across concurrent
  create/delete.
- **Empty match**: `{ "clients": [] }` (no `nextCursor`) with `200` — never an error (FR-011).

### Error response — `400 Bad Request`

Wire shape (existing `errorResponse`):

```json
{ "error": "validation_failed", "message": "invalid cursor" }
```

Triggers (FR-012): unparseable/tampered `cursor`; non-integer/`<1` `pageSize`;
non-integer/`<0` `offset`; both `cursor` and `offset` supplied; invalid `status` value
(may include per-field `details`).

Other statuses follow existing conventions (`writeServiceError`): `503 service_unavailable`
on infrastructure errors, `500` on unexpected errors, `499` on client cancellation. **No
`404`** for empty results.

### Behavioral guarantees (traceability)

| Guarantee | Source |
|-----------|--------|
| Bounded page + next cursor with no gaps/duplicates | FR-002, FR-003, FR-008, SC-001 |
| Empty cursor on final page | FR-003 / AS US1-2 |
| Stale (well-formed, past-end) cursor → empty page + 200 | Edge Cases / FR-011 |
| Item shape == fetch-by-id | FR-004 / AS US1-3 |
| Multi-status OR filter | FR-005 / AS US2-1, US2-2, SC-002 |
| Name substring filter (+ combinable with status) | FR-006 / AS US3-1, US3-2, SC-003 |
| pageSize default 50 / cap 200 | FR-007, SC-004 |
| Empty list + success when nothing matches | FR-011 |
| Malformed pagination → 400 | FR-012 |
| No audit events emitted | FR-009 |
| Standard middleware (request id, logging, recovery, OTel) | FR-010 |
| Bounded per-request work ∝ page size | SC-005 (via cursor path) |

---

## 2. Internal interface contract (Go)

### Domain types (`internal/admin/domain`)

```go
type ListClientsQuery struct {
    Statuses  []ClientStatus // empty ⇒ all statuses
    NameQuery string         // empty ⇒ no name filter
    PageSize  int            // validated 1..200 by transport
    Cursor    *ClientCursor  // non-nil ⇒ keyset mode
    Offset    *int           // used only when Cursor == nil; nil ⇒ offset 0 (no offset)
}

type ClientCursor struct {
    CreatedAt time.Time
    ID        uuid.UUID
}

type ClientPage struct {
    Clients    []ClientProfile
    NextCursor *ClientCursor // nil ⇒ last page
}
```

### Interface extensions

```go
// ClientRepository (domain/repository.go)
List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)

// ClientService (domain/service.go)
List(ctx context.Context, q ListClientsQuery) (*ClientPage, error)
```

**Contract obligations**:
- `ClientService.List` MUST forward to `ClientRepository.List` and MUST NOT emit audit
  events (FR-009; mirrors `Get`).
- `ClientRepository.List` MUST: apply filters; order by `(created_at, id)`; in cursor mode
  apply the keyset predicate and fetch `PageSize+1` to set `NextCursor`; in offset mode apply
  `LIMIT/OFFSET`; batch-load roles & path rules via `client_id = ANY($ids)` (no N+1); wrap
  each query in `inst.observe`; return `ErrInfrastructure`-wrapped errors on DB failure.

### Transport codec contract (`internal/admin/transport/http/cursor.go`)

```go
func encodeCursor(c domain.ClientCursor) string          // → opaque base64url(JSON)
func decodeCursor(token string) (domain.ClientCursor, error) // err ⇒ handler returns 400
```

- `encodeCursor(decodeCursor(x)) == x` for any token produced by `encodeCursor`.
- `decodeCursor` returns an error for empty/invalid base64, invalid JSON, missing fields,
  bad RFC3339Nano timestamp, or bad UUID.
