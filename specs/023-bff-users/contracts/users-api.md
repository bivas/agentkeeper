# Contract: `dashboard-api` Users HTTP API (`/api/users/*`)

**Feature**: `023-bff-users` | **Service**: `dashboard-api` (BFF, `:8084`)

The operator-facing HTTP surface for the Users tab. All routes are served by the
BFF and reverse-proxied same-origin under `/api/*` by the dashboard nginx sidecar
(`020-frontend-scaffold`, pass-through — research R2). Request/response bodies are
JSON unless noted. Error envelope reuses the repo convention
(`{ "error": <code>, "message": <text>, "details"?: [...] }`).

Inbound requests carry the operator's forwarded identity (extracted by the BFF
foundation #30). Mutations are operator-attributed and paired-audited
(see [audit-events.md](./audit-events.md)); reads emit no audit (FR-014).

---

## US1 — List clients

```
GET /api/users?pageSize=&cursor=&offset=&status=&status=&name=
```

| Query | Type | Notes |
|---|---|---|
| `pageSize` | int | default 50, max 200 |
| `cursor` | string | opaque; mutually exclusive with `offset` |
| `offset` | int | ≥0; mutually exclusive with `cursor` |
| `status` | enum (repeatable) | `active`\|`suspended`\|`deleted`; absent ⇒ all |
| `name` | string | case-insensitive substring on display name |

**200**
```json
{
  "clients": [
    { "id": "…", "displayName": "acme", "status": "active",
      "createdAt": "2026-06-22T10:00:00Z", "updatedAt": "2026-06-22T10:00:00Z" }
  ],
  "nextCursor": ""
}
```
- Empty match ⇒ `200` with `clients: []`, `nextCursor: ""` (not an error).
- **400** `validation_failed` on bad `pageSize`/`status`/`cursor`/`offset` combo.
- No audit event (FR-014).

Downstream: `GET {client-admin}/v1/clients` (query forwarded 1:1; response
projected to the lean summary — data-model §1.1).

---

## US2 — Get composite client detail

```
GET /api/users/{clientId}
```

**200**
```json
{
  "client": { "id": "…", "displayName": "acme", "status": "active",
              "metadata": {}, "createdAt": "…", "updatedAt": "…" },
  "roles": [ { "id": "…", "name": "reader", "createdAt": "…" } ],
  "pathRules": [ { "id": "…", "clientId": "…", "pattern": "secret/acme/*",
                   "patternType": "glob", "effect": "allow", "createdAt": "…" } ],
  "apiKeys": [ { "id": "…", "clientId": "…", "keyPrefix": "ak_live_abc",
                 "status": "active", "createdAt": "…", "expiresAt": null,
                 "lastValidatedAt": null } ],
  "activeSessionCount": 3,
  "activeSessionCountCapped": false
}
```
- **404** `not_found` when the client does not exist (anchor profile 404).
- **502** `upstream_error` / **503** `upstream_unavailable` if any sub-fetch
  fails — never a partial body (research R6).
- Empty `roles`/`pathRules`/`apiKeys` and `activeSessionCount: 0` are valid `200`.
- No audit event (FR-014).

Downstream (concurrent — research R5):
- `GET {client-admin}/v1/clients/{clientId}` → client + roles + pathRules
- `GET {session-manager}/v1/api-keys?client_id={clientId}` → apiKeys
- `GET {session-manager}/v1/sessions?client_id={clientId}&status=active&start={windowStart}&end={windowEnd}` → count (bounded ≤7-day `created_at` windows, mandatory `start`/`end`, paged per window — research R8; `activeSessionCountCapped` flags a lower bound)

---

## US3 — Create / delete client

```
POST /api/users
{ "displayName": "acme", "metadata": { "team": "payments" } }
```
**201** → client core fields. Audit `client.create` (R4).
Downstream: `POST {client-admin}/v1/clients`.

```
DELETE /api/users/{clientId}
```
**204**. Audit `client.delete`. Downstream: `DELETE {client-admin}/v1/clients/{clientId}`.

On downstream failure: BFF surfaces the upstream status **and still emits** the
operator-intent event with `Result.Status=error` (FR-012, US3 AS-3).

---

## US4 — Manage roles & path-rules

```
POST   /api/users/{clientId}/roles            { "roleId": "<uuid>" }   → 200 {clientId, roleId}   audit role.assign
DELETE /api/users/{clientId}/roles/{roleId}                            → 204                       audit role.revoke
POST   /api/users/{clientId}/path-rules       { "pattern": "secret/x/*" } → 201 {pathRule}        audit path_rule.grant
DELETE /api/users/{clientId}/path-rules/{ruleId}                       → 204                       audit path_rule.revoke
```

- The BFF sets the downstream `assignedBy` (role) / `createdBy` (path-rule) from
  the **operator identity** (research R7); the dashboard does not send them.

Downstream:
- `POST {client-admin}/v1/clients/{clientId}/roles` `{ "roleId", "assignedBy" }`
- `DELETE {client-admin}/v1/clients/{clientId}/roles/{roleId}`
- `POST {client-admin}/v1/clients/{clientId}/path-rules` `{ "pattern", "createdBy" }`
- `DELETE {client-admin}/v1/clients/{clientId}/path-rules/{ruleId}`

---

## US5 — Mint & revoke secrets

```
POST /api/users/{clientId}/api-keys        { "expiresAt": "2026-12-31T00:00:00Z" }   (expiresAt optional)
```
**201**
```json
{ "id": "…", "clientId": "…", "key": "ak_live_abc…RAWONCE",
  "keyPrefix": "ak_live_abc", "status": "active",
  "createdAt": "…", "expiresAt": "2026-12-31T00:00:00Z" }
```
- `key` returned **exactly once**; never logged/traced/audited (FR-009/013).
- Audit `api_key.create` → `Target{api_key,<keyId>}`, metadata `{prefix}` only.
- Downstream: `POST {session-manager}/v1/api-keys` `{ "client_id", "expires_at"? }`.

```
DELETE /api/users/{clientId}/api-keys/{keyId}     → 204    audit api_key.revoke
```
Downstream: `DELETE {session-manager}/v1/api-keys/{keyId}`.

```
POST /api/users/{clientId}/credentials            → 201
{ "credentialId": "…", "clientId": "…", "secret": "RAWONCE", "createdAt": "…" }
```
- `secret` returned **exactly once**; never logged/traced/audited.
- Audit `credential.create` → `Target{client,<clientId>}`, metadata `{credential_id}` only.
- Downstream: `POST {session-manager}/v1/credentials` `{ "clientId" }`.

**Body-logging opt-out**: these three secret-bearing routes MUST suppress any
request/response body logging (research R9).

---

## US6 — Revoke all sessions

```
POST /api/users/{clientId}/sessions/revoke-all     → 200
{ "clientId": "…", "revokedCount": 5 }
```
- Audit `session.revoke_all` → `Target{client,<clientId>}`, metadata `{revoked_count}`.
- Zero active sessions ⇒ `revokedCount: 0` and the operator-intent event is still
  emitted (US6 AS-2).
- Downstream: `DELETE {session-manager}/v1/sessions/by-client/{clientId}`
  (returns `{ clientId, revokedCount }`).

---

## Status-code mapping (BFF)

| Condition | BFF status |
|---|---|
| read/list success | `200` |
| create success | `201` |
| revoke/delete success (no body) | `204` |
| revoke-all / role-assign success (body) | `200` |
| invalid input (UUID, query, body) | `400 validation_failed` |
| downstream `404` (resource missing) | `404 not_found` |
| downstream `409` | `409 conflict` |
| downstream auth denial (`403`) | `403` + intent `Result.Status=denied` |
| downstream other non-2xx / decode error | `502 upstream_error` |
| downstream unreachable / timeout | `503 upstream_unavailable` |
