# Phase 1 Data Model: Operator Dashboard — Users Tab

**Feature**: `026-users-tab` | **Date**: 2026-07-01 | **Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)

The tab **stores no data**. This "data model" is the set of **client-side Zod schemas** that validate the BFF wire responses at the fetch boundary (`useValidatedSWR`/`apiMutate`), plus the **transient UI state shapes** the interaction patterns own. All schemas mirror the wire contracts in `specs/023-bff-users/contracts/users-api.md` + `specs/022-bff-meta-identity/contracts/meta-endpoints.md` (camelCase — the shapes the BFF exposes to the SPA). Raw `key`/`secret` values are modeled but **never persisted** (held only in transient dialog state — §3.1).

> Convention: schemas live in `web/dashboard/src/features/users/schemas.ts`; the `z.infer<>` types are the only client-side domain types. Timestamps are validated as RFC3339 strings (`z.string()` with an ISO refinement) and formatted for display with Day.js.

---

## 1. Read schemas (BFF → tab)

### 1.1 `ClientSummary` + `ClientList` — US1 list (`GET /api/users`)

| Field | Zod | Notes |
|---|---|---|
| `id` | `z.string().uuid()` | shown truncated + copy (FR-004) |
| `displayName` | `z.string()` | searchable (name filter) |
| `status` | `z.enum(['active','suspended','deleted'])` | status badge + filter |
| `createdAt` | `z.string()` (RFC3339) | sortable (R8) |
| `updatedAt` | `z.string()` (RFC3339) | sortable (R8) |

```
ClientList = z.object({ clients: z.array(ClientSummary), nextCursor: z.string() })
```

- Empty match ⇒ `{ clients: [], nextCursor: '' }` — a valid `200`, rendered as the **empty state** (FR-003), not an error.
- **No `activeSessionCount`** in this payload (see plan R7). The list column is a placeholder; the live count is on `ClientDetail` (§1.2).

### 1.2 `ClientDetail` — US2/US3 hub (`GET /api/users/{clientId}`)

```
ClientDetail = z.object({
  client: ClientCore,
  roles: z.array(RoleRef),
  pathRules: z.array(PathRule),
  apiKeys: z.array(ApiKeySummary),
  activeSessionCount: z.number().int().nonnegative(),
  activeSessionCountCapped: z.boolean(),
})
```

**`ClientCore`**: `{ id: uuid, displayName: string, status: enum, metadata: z.record(z.string()).optional() (default {}), createdAt: RFC3339, updatedAt: RFC3339, deletedAt: RFC3339.optional() }`.

- All parts present on `200`; on any sub-fetch failure the BFF returns `404/502/503` (never partial — the tab shows an error/retry state, FR-022).
- Empty `roles`/`pathRules`/`apiKeys` and `activeSessionCount: 0` are valid ⇒ per-section **empty states** (FR-008).
- `activeSessionCountCapped === true` ⇒ render the count as a lower bound (e.g. `3+`) in the Sessions sub-section.

### 1.3 `RoleRef`, `PathRule`, `ApiKeySummary` (sub-entities of detail)

| Schema | Fields (Zod) |
|---|---|
| `RoleRef` | `{ id: uuid, name: string, createdAt: RFC3339 }` |
| `PathRule` | `{ id: uuid, clientId: uuid, pattern: string, patternType: string, effect: string, createdAt: RFC3339 }` |
| `ApiKeySummary` | `{ id: uuid, clientId: uuid, keyPrefix: string, status: string, createdAt: RFC3339, expiresAt: RFC3339.nullable().optional(), lastValidatedAt: RFC3339.nullable().optional() }` |

- `ApiKeySummary` is **metadata only** — it MUST NOT contain a raw key (FR-014/FR-023, SC-007). The schema deliberately has **no `key` field**; a payload containing one would still validate (extra keys stripped) but the tab never reads it.

### 1.4 `RolesCatalog` — role picker (`GET /api/roles`, `022`)

```
RolesCatalog = z.object({ roles: z.array(RoleRef) })
```

- Faithful mirror of the upstream catalog (not reordered/filtered). On `502` the picker shows an error/retry (FR-022) — never a fabricated list.

---

## 2. Write schemas (tab → BFF; response validation)

### 2.1 Request bodies (what the tab sends)

| Action | Endpoint | Body sent |
|---|---|---|
| Register client | `POST /api/users` | `{ displayName: string, metadata?: Record<string,string> }` |
| Assign role | `POST /api/users/{id}/roles` | `{ roleId: uuid }` |
| Grant path-rule | `POST /api/users/{id}/path-rules` | `{ pattern: string }` |
| Create API key | `POST /api/users/{id}/api-keys` | `{ expiresAt?: RFC3339 }` |
| Create credential | `POST /api/users/{id}/credentials` | `{}` (empty) |
| Revoke all sessions | `POST /api/users/{id}/sessions/revoke-all` | `{}` (empty) |
| Delete / revoke role / revoke path-rule / revoke key | `DELETE …` | — (no body) |

- The tab **never** sends `assignedBy`/`createdBy` — the BFF sets them from operator identity (users-api.md US4).
- Metadata rows with an empty key or empty value are **dropped before send** (edge case "empty/incomplete metadata rows are ignored"), so no blanks are transmitted.

### 2.2 Response schemas (validated by `apiMutate`)

| Schema | Fields | Used by |
|---|---|---|
| `ClientCreated` | `ClientCore` (id, displayName, status, createdAt, updatedAt, metadata?) | register → navigate to `/users/{id}` |
| `RoleAssignment` | `{ clientId: uuid, roleId: uuid }` | assign role |
| `PathRuleCreated` | `PathRule` | grant path-rule |
| `SessionsRevoked` | `{ clientId: uuid, revokedCount: z.number().int().nonnegative() }` | revoke-all (show count in notification) |
| **`ApiKeyCreated`** (sensitive) | `{ id: uuid, clientId: uuid, key: string, keyPrefix: string, status: string, createdAt: RFC3339, expiresAt: RFC3339.nullable().optional() }` | one-time API-key reveal |
| **`CredentialCreated`** (sensitive) | `{ credentialId: uuid, clientId: uuid, secret: string, createdAt: RFC3339 }` | one-time credential reveal |
| (no body, 204) | — | delete / revoke role / revoke path-rule / revoke key |

- **Sensitive schemas** (`ApiKeyCreated.key`, `CredentialCreated.secret`) are validated via `apiMutate(..., { schema, sensitive: true })` so the raw value is **never logged** even on a validation failure (plan R1 / FR-023).

### 2.3 `ErrorEnvelope` — failure body

```
ErrorEnvelope = z.object({ error: z.string(), message: z.string(), details: z.array(z.unknown()).optional() })
```

- Parsed on any non-2xx to produce the failure-notification text (FR-020). On an unparseable error body, a generic message is used. Status→UX mapping mirrors users-api.md: `400 validation_failed` (form errors), `404 not_found` (client gone → revalidate), `409 conflict`, `403` (denied), `502/503` (upstream → retry affordance).

---

## 3. Transient UI state (never persisted)

### 3.1 One-Time Secret Display state

| Field | Type | Rule |
|---|---|---|
| `secret` | `string \| null` | the raw `key`/`secret`; held **only** in the owning section's `useState`; set from the create response, cleared on dialog close/unmount |
| `acknowledged` | `boolean` | gates the Done button (FR-012, SC-004) |
| `kind` | `'apiKey' \| 'credential'` | label/copy text |

**Invariants**: never written to SWR cache, `localStorage`, URL, or `console`; `secret` is `null` whenever the dialog is closed; navigating away / reloading loses it permanently (edge case "secret dialog interrupted"; SC-003).

### 3.2 Typed-Confirmation state

| Field | Type | Rule |
|---|---|---|
| `expected` | `string` | fixed word (revoke-all) or client `displayName` (delete) |
| `typed` | `string` | operator input |
| `enabled` | derived | `typed === expected` (strict; no trim/case-fold) — FR-017/018/019, SC-005 |

### 3.3 List view state

| Field | Type | Source |
|---|---|---|
| `filters` | `{ name: string; status: string[] }` | URL via `useFilterState` (R5); URL is source of truth |
| `cursorStack` | `string[]` | in-memory paging history (R6); `nextCursor` pushes, Back pops |
| `sort` | `{ column: keyof ClientSummary; direction: 'asc'\|'desc' } \| null` | in-memory, client-side sort of the loaded page (R8) |

---

## 4. Relationships

```text
useFilterState({name,status[]}) ──► /api/users?name=&status=&pageSize=&cursor=
        │                                    │ useValidatedSWR(ClientList)
        ▼                                    ▼
   URL query (shareable)             ClientTable (client-side sort, cursor paging)
                                             │ row activate
                                             ▼
                                   /users/{clientId}  ──► useValidatedSWR(ClientDetail)
                                             │
        ┌───────────────┬────────────┬──────┴──────┬───────────────┬─────────────┐
     Overview        Roles       PathRules       ApiKeys        Credentials    Sessions
                       │            │              │                │             │
                 /api/roles     grant/revoke   create(once)     create(once)  revoke-all
                 (RolesCatalog)  (confirm)      OneTimeSecret    OneTimeSecret  TypedConfirm
                       │            │              │  DELETE row     │             │
                    assign       ...            ...  revoke        ...           ...
                    {roleId}
   ── every mutation ──► apiMutate ──► runMutation: notify (FR-020) + SWR mutate() (FR-021)
   detail header: DetailHeader + Delete ──► TypedConfirmationDialog(expected=displayName) ──► DELETE ──► back to list
```

---

## 5. Validation & security rules (summary)

| Rule | Source |
|---|---|
| Every BFF response passes its Zod schema before reaching a component | FR-022, scaffold Principle III |
| `ApiKeySummary` / lists carry **no** raw secret; schema omits `key` | FR-014/FR-023, SC-007 |
| Raw `key`/`secret` validated with `sensitive` (no-log) and kept only in transient state | FR-013/FR-023, SC-003 |
| Empty collections/results → explicit empty states, not errors | FR-003/FR-008, SC-008 |
| Non-2xx → `ErrorEnvelope` message → failure notification + revalidate | FR-020/FR-021, SC-006 |
| Typed gates strict-match; ack gate required | FR-012/017/018/019, SC-004/SC-005 |
