# Contract: Users Tab ⇄ BFF Consumption

**Feature**: `026-users-tab` (frontend) | **Consumes**: `023-bff-users` `/api/users/*` + `022-bff-meta-identity` `/api/roles`

This is the **frontend consumption contract**: for each backend endpoint the tab calls, it states what the tab **sends**, the schema it **validates** the response with (see [data-model.md](../data-model.md)), and the **UX + security handling** on success and failure. The tab adds **no** backend behavior — it is the mirror image of the BFF contracts, from the caller's side. All requests are same-origin `/api/*` (nginx-proxied per `020-frontend-scaffold`). Reads use `useValidatedSWR`; writes use `apiMutate` (see [mutation-boundary.md](./mutation-boundary.md)).

Legend: **read** = `useValidatedSWR(key, Schema)`; **write** = `apiMutate(url, {method, body?, schema?, sensitive?})` wrapped in `runMutation` (notify + revalidate).

---

## US1 — List clients (read)

| | |
|---|---|
| Call | `GET /api/users?pageSize=50&cursor={cursor?}&name={name?}&status={s?}&status={s?}` |
| Sends | `name` (from search box), `status[]` (from filter), `pageSize=50`, `cursor` (paging, R6) |
| Validates | `ClientList` (`{ clients: ClientSummary[], nextCursor }`) |
| SWR key | the full URL (filter + cursor) — refetches when filters/cursor change |
| Success | render table (client-side sort R8); `clients: []` ⇒ **empty state** (not error) — FR-003 |
| Failure | `400 validation_failed` (bad filter) / network → SWR `error` ⇒ error+retry state — FR-022, SC-008 |
| Security | read; no audit; no secrets |

- **Gap (R7)**: `ClientSummary` has no `activeSessionCount`; the count column is a placeholder — authoritative count lives on detail (US2).
- **Gap (R8)**: no server `sort` param; sorting is client-side over the loaded page.
- Row activation → React Router navigate to `/users/{id}` (FR-004). Copy affordance copies the **full** `id` (FR-004, R10).

## US2/US3 — Client detail (read)

| | |
|---|---|
| Call | `GET /api/users/{clientId}` |
| Validates | `ClientDetail` (client + roles + pathRules + apiKeys + activeSessionCount + capped) |
| SWR key | `/api/users/{clientId}` — the `mutate` for this key is the revalidation target for every per-client mutation |
| Success | header (name, **full id**+copy, status badge, created/updated) + 6 sub-sections; empty collections ⇒ per-section empty states — FR-007/FR-008 |
| Failure | `404 not_found` ⇒ "client not found" (revalidate list); `502/503` ⇒ error+retry — FR-022 |
| Security | read; no audit; `apiKeys[*]` metadata only (no raw key) |

- `activeSessionCountCapped` ⇒ render count as a lower bound (`N+`).

## US2 (role picker) — role catalog (read)

| | |
|---|---|
| Call | `GET /api/roles` (`022`) |
| Validates | `RolesCatalog` (`{ roles: RoleRef[] }`) |
| Success | populate the assign-role picker (AC-02) |
| Failure | `502` ⇒ picker error/retry; never a fabricated catalog — FR-022 |

## US2 — Register client (write)

| | |
|---|---|
| Call | `POST /api/users` body `{ displayName, metadata? }` |
| Validates | `ClientCreated` (client core) |
| Success | success notification + navigate to `/users/{newId}` (FR-005) |
| Failure | `400`/downstream reject ⇒ **dialog stays open**, shows envelope `message`, **keeps input** (FR-006) |
| Security | metadata rows with empty key/value dropped before send (no blanks) |

## US5 — Roles & path-rules (write)

| Action | Call | Response | Confirm | Audit (BFF) |
|---|---|---|---|---|
| Assign role | `POST /api/users/{id}/roles` `{ roleId }` | `RoleAssignment` | — | `role.assign` |
| Revoke role | `DELETE /api/users/{id}/roles/{roleId}` | 204 | `ConfirmDialog` (FR-024) | `role.revoke` |
| Grant path-rule | `POST /api/users/{id}/path-rules` `{ pattern }` | `PathRuleCreated` | — | `path_rule.grant` |
| Revoke path-rule | `DELETE /api/users/{id}/path-rules/{ruleId}` | 204 | `ConfirmDialog` (FR-024) | `path_rule.revoke` |

- Tab never sends `assignedBy`/`createdBy` (BFF sets from operator identity).
- All four → `runMutation`: notify + revalidate `/api/users/{id}` (FR-020/021).

## US4 — Secrets (write; security-critical)

| Action | Call | Response | Handling |
|---|---|---|---|
| Create API key | `POST /api/users/{id}/api-keys` `{ expiresAt? }` | `ApiKeyCreated` **(sensitive)** | validate with `sensitive:true`; raw `key` → **OneTimeSecretDialog** only; revalidate detail after dismiss |
| Revoke API key | `DELETE /api/users/{id}/api-keys/{keyId}` | 204 | `ConfirmDialog`; revalidate detail |
| Create credential | `POST /api/users/{id}/credentials` `{}` | `CredentialCreated` **(sensitive)** | identical one-time flow; raw `secret` → dialog only |

- API Keys sub-section list = **metadata only** (`ApiKeySummary`), per-row Revoke (FR-014).
- Raw `key`/`secret`: never logged/cached/stored (FR-013/FR-015/FR-023, SC-003/SC-007). See [ui-patterns.md](./ui-patterns.md) + [mutation-boundary.md](./mutation-boundary.md).

## US6 — Revoke all sessions (write)

| | |
|---|---|
| Call | `POST /api/users/{id}/sessions/revoke-all` `{}` |
| Validates | `SessionsRevoked` (`{ clientId, revokedCount }`) |
| Gate | **TypedConfirmationDialog** (fixed word) — confirm disabled until exact match (FR-017, SC-005) |
| Success | notification incl. `revokedCount`; revalidate detail (Sessions summary updates) |
| Note | `revokedCount: 0` is a valid success (still notifies) |

## US7 — Delete client (write)

| | |
|---|---|
| Call | `DELETE /api/users/{clientId}` |
| Validates | 204 (no body) |
| Gate | **TypedConfirmationDialog** (`expected = client.displayName`) — confirm disabled until exact match (FR-018/FR-019, SC-005) |
| Success | notification + navigate back to `/users` (list); revalidate list |
| Failure | envelope `message` notification; if already deleted (`404`) revalidate to true state (edge case) |

## US8 — Cross-cutting feedback + freshness

Every write above is executed through `runMutation` so that **100%** of mutations (a) show a success **or** failure notification (FR-020) and (b) revalidate the affected SWR key (FR-021) — no manual reload, no stale success (SC-006). See [mutation-boundary.md](./mutation-boundary.md).

## Status → UX mapping (mirror of users-api.md)

| BFF status | Tab UX |
|---|---|
| `200/201` | success notification + revalidate; navigate where specified |
| `204` | success notification + revalidate |
| `400 validation_failed` | inline form error / keep dialog open + input (register) |
| `404 not_found` | "not found" message + revalidate (list/detail) |
| `409 conflict` | failure notification (envelope message) + revalidate |
| `403` (denied) | failure notification (denied) |
| `502 upstream_error` / `503 upstream_unavailable` | error state + **retry** affordance (FR-022, SC-008) |
