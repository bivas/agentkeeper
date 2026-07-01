# Contract: BFF Endpoints Consumed by the Sessions Tab

**Feature**: `027-sessions-tab` — the tab is a **consumer** (no server code). All
calls are **same-origin `/api/*`**, proxied by the scaffold's nginx to
`dashboard-api` (scaffold R6). Every response is validated at the fetch boundary
against the Zod schemas in [`../data-model.md`](../data-model.md); components never
see unvalidated data (scaffold fetch-boundary contract).

Sources: `specs/024-bff-sessions/contracts/bff-sessions-api.md` (grouped read +
single revoke), `specs/023-bff-users/contracts/users-api.md` §US6 (per-client
revoke-all). Error bodies use the platform envelope
`{ "error", "message", "details"? }`.

---

## 1. GET /api/sessions — grouped read (US1 / FR-001…FR-003, FR-008) — DELIVERED (024)

### Request query parameters (as used by the tab)

| Param | Set by | Value |
|---|---|---|
| `status` (repeatable) | view toggle (R3) | active-only → `active`; recent-24h → `active`,`expired`,`revoked` (intersected with the 24h status multi-select when set) |
| `start` / `end` | view toggle (R3) | recent-24h → `now−24h` / `now` (RFC 3339); active-only → omitted (BFF default `now−7d`/`now`) |
| `client_id` | client filter (R6) | UUID; omitted when "all" |
| `limit` / `cursor` | paging | BFF default `50`; follow `nextCursor` for "load more" |

### Response 200 — `GroupedSessionsPage`

```json
{ "groups": [ { "clientId": "…", "clientName": "billing-service", "sessionCount": 3,
  "earliestCreatedAt": "…", "latestExpiresAt": "…", "latestActivityAt": "…", "latestRotationAt": "…" } ],
  "nextCursor": "" }
```

- Validated by `GroupedSessionsPageSchema`. `groups: []` → **empty state**, not an error (FR-020, edge case). `nextCursor: ""` → last page.
- **Read-only; emits no audit event** (024 FR-008).

### Errors → tab behavior

| Status | Tab behavior |
|---|---|
| 400 `validation_failed` | Should not occur with tab-built queries; if it does, show error state + retry (never a blank). |
| 502 `upstream_error` / 504 `gateway_timeout` | Error state with retry (FR-020); persistent failure **not** masked by auto-refresh (Risk R6). |

---

## 2. GET /api/sessions?client_id={id}&group=false — individual sessions (US2 / US6) — **ASSUMED (Risk R2)**

> **Dependency (Research R2 / Risk R2):** the merged Sessions BFF does **not**
> expose this yet. It is the recommended flat mode of the existing endpoint,
> pinned so the tab is buildable/testable now. Reconcile the exact route/flag and
> the `apiKeyPrefix` field with the `#28` owner. The tab isolates the URL in
> `useClientSessions` so a route change touches one file.

### Request

`client_id` (required, the expanded/opened client), `status`/`start`/`end` mirroring the active view (R3), `limit`/`cursor` for paging.

### Response 200 — `ClientSessionsPage`

```json
{ "sessions": [ { "sessionId": "…", "clientId": "…", "status": "active",
  "createdAt": "…", "expiresAt": "…", "lastActivityAt": "…", "apiKeyPrefix": "ak_live_abc" } ],
  "nextCursor": "" }
```

- Validated by `ClientSessionsPageSchema`. `apiKeyPrefix` optional/nullable → **blank** when absent (FR-005/FR-007/FR-021). No token hash ever present.
- `sessions: []` → per-group empty state (edge case). Same error handling as §1.

---

## 3. DELETE /api/sessions/{sessionId} — revoke one (US3 / FR-011) — DELIVERED (024)

No request body (operator identity comes from forwarded headers at the BFF; the tab sends none — FR: attribution downstream).

| Downstream outcome | BFF status | Tab behavior |
|---|---|---|
| revoked (fresh or idempotent) | 200 `{ sessionId, status: "revoked" }` | success notification + `mutate()` affected read keys (FR-019) |
| unknown id | 404 `not_found` | failure notification "session no longer exists"; revalidate to real state (edge case "revoke of an already-ended session") |
| malformed id | 400 `validation_failed` | should not occur (ids come from data); guard client-side |
| downstream failure | 502 / 504 | failure notification with the envelope `message`; **no** stale "revoked" state (FR-019) |

Validated by `RevokeSessionResultSchema` on 200.

---

## 4. POST /api/users/{clientId}/sessions/revoke-all — revoke all (US3 / FR-012, FR-013) — DELIVERED (023)

Reconciles the spec's open per-client route (Research R1). No request body.

| Outcome | BFF status | Tab behavior |
|---|---|---|
| success (incl. zero remaining) | 200 `{ clientId, revokedCount }` | "**Revoked N sessions**" notification (`N = revokedCount`, may be 0) + `mutate()` (FR-013/FR-019) |
| validation | 400 `validation_failed` | failure notification (guard client-side) |
| not found | 404 `not_found` | failure notification; revalidate |
| denied | 403 (`Result.Status=denied`) | failure notification (authz) |
| downstream | 502 / 503 | failure notification with envelope `message`; no stale state |

Validated by `RevokeAllResultSchema` on 200. Gated by the typed-confirmation word = client display name (R7).

---

## Consumption invariants

- The tab **only** calls the four endpoints above (all `/api/*`, same-origin). It never calls session-manager/client-admin directly.
- Every read goes through `useValidatedSWR` (Zod-validated); every mutation through `apiMutate` (see [`mutation-boundary.md`](./mutation-boundary.md)) then SWR `mutate()`.
- No raw secret is requested, rendered, or logged; only `apiKeyPrefix` is surfaced (FR-021 / SC-009).
