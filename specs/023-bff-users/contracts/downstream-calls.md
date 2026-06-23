# Contract: BFF → Downstream Service Calls

**Feature**: `023-bff-users` | **Consumers**: `internal/bff/client/admin`, `internal/bff/client/session`

This is the **outbound** contract the BFF depends on. Every shape below is
verified against the current downstream handlers (no downstream change required
by this slice). Base URLs + timeouts come from BFF config
([bff-config.md](./bff-config.md)).

## Common outbound request rules

Every downstream call MUST:
1. Use `http.NewRequestWithContext(ctx, …)` so trace context + cancellation
   propagate (otelhttp transport injects `traceparent` — research R3).
2. For **mutations**, set operator-identity headers from the request's
   `operator.Identity` (foundation #30 outbound helper, `019-operator-identity`
   receive-side contract):
   - `X-Agentkeeper-Operator-Name`
   - `X-Agentkeeper-Operator-Email`
3. Forward `X-Correlation-Id: <trace-id>` (research R3, convergence aid).
4. Set `Content-Type: application/json` for bodies; cap response reads
   (`io.LimitReader`, 1 MiB) as in `internal/broker/client/*`.
5. Map transport errors / non-2xx to a typed BFF error
   (`ErrUpstreamUnavailable` vs `ErrUpstreamRejected`) so handlers map status
   per [users-api.md](./users-api.md).

---

## client-admin (`{client_admin.base_url}`, default `http://client-admin:8081`)

| BFF method | Downstream | Req body | Success | Used by |
|---|---|---|---|---|
| `ListClients(ctx, q)` | `GET /v1/clients?{q}` | — | `200 {clients[], nextCursor}` | US1 |
| `GetClientProfile(ctx, id)` | `GET /v1/clients/{id}` | — | `200 clientProfileResponse` | US2 |
| `CreateClient(ctx, displayName, metadata)` | `POST /v1/clients` | `{displayName, metadata}` | `201 clientResponse` | US3 |
| `DeleteClient(ctx, id)` | `DELETE /v1/clients/{id}` | — | `204` | US3 |
| `AssignRole(ctx, clientId, roleId, assignedBy)` | `POST /v1/clients/{clientId}/roles` | `{roleId, assignedBy}` | `200 {clientId, roleId}` | US4 |
| `RevokeRole(ctx, clientId, roleId)` | `DELETE /v1/clients/{clientId}/roles/{roleId}` | — | `204` | US4 |
| `GrantPathRule(ctx, clientId, pattern, createdBy)` | `POST /v1/clients/{clientId}/path-rules` | `{pattern, createdBy}` | `201 pathRuleResponse` | US4 |
| `RevokePathRule(ctx, clientId, ruleId)` | `DELETE /v1/clients/{clientId}/path-rules/{ruleId}` | — | `204` | US4 |

`clientProfileResponse` (anchor for US2) already embeds `roles[]` and
`pathRules[]` — no extra calls needed for those parts.

`assignedBy` / `createdBy` are populated by the BFF from the operator identity
(research R7), NOT supplied by the dashboard.

---

## session-manager (`{session_manager.base_url}`, default `http://session-manager:8083`)

| BFF method | Downstream | Req body | Success | Used by |
|---|---|---|---|---|
| `ListAPIKeys(ctx, clientId)` | `GET /v1/api-keys?client_id={clientId}` | — | `200 {keys[]}` | US2 |
| `CreateAPIKey(ctx, clientId, expiresAt?)` | `POST /v1/api-keys` | `{client_id, expires_at?}` | `201 {id, client_id, key, key_prefix, status, created_at, expires_at?}` | US5 |
| `RevokeAPIKey(ctx, keyId)` | `DELETE /v1/api-keys/{keyId}` | — | `204` | US5 |
| `CreateCredential(ctx, clientId)` | `POST /v1/credentials` | `{clientId}` | `201 {credentialId, clientId, secret, createdAt}` | US5 |
| `CountActiveSessions(ctx, clientId)` | `GET /v1/sessions?client_id={clientId}&status=active&start={windowStart}&end={windowEnd}&limit=50&cursor={nextCursor}` (paged, repeated per ≤7-day `created_at` window) | — | `200 {sessions[], nextCursor}` ×N | US2 |
| `RevokeClientSessions(ctx, clientId)` | `DELETE /v1/sessions/by-client/{clientId}` | — | `200 {clientId, revokedCount}` | US6 |

Notes:
- `CreateAPIKey` / `CreateCredential` responses carry the **raw secret**
  (`key` / `secret`). The client method returns it to the service which passes it
  straight to the HTTP response; it is never logged/traced/stored (research R9).
- **`CountActiveSessions` window contract (research R8 — the C1 constraint)**: the
  `session-manager` list endpoint **requires** `start` **and** `end` (RFC3339
  UTC), **rejects** any span > **7 days** (`MaxListWindow`, `400
  "time range must not exceed 7 days"`), and filters/orders on **`created_at`**
  (keyset cursor `(client_id, created_at DESC, id)`). A call **without**
  `start`/`end` returns **`400 validation_failed`**. Therefore `CountActiveSessions`
  MUST iterate consecutive **non-overlapping ≤7-day `created_at` windows** from
  `now` back to the lookback horizon
  (`bff.active_session_count_lookback`, default `720h`), with each window span =
  `bff.active_session_count_window` (default `168h`, must be ≤ 7d); within each
  window it pages via `nextCursor` (`limit=50`) up to
  `bff.active_session_count_max_pages` (default `20`) and sums active sessions
  across all windows. It reports `capped=true` when a per-window page cap is hit
  **or** the oldest window still returns active rows (count is then a documented
  lower bound).
- The session-manager api-key routes are only registered when the service has
  api-keys enabled (`handler.apiKeys != nil`); BFF treats a `404`/`405` on
  api-key routes as an upstream error surfaced to the operator.

---

## Error classification

| Downstream signal | BFF typed error | BFF HTTP (per users-api.md) |
|---|---|---|
| transport error / timeout / connection refused | `ErrUpstreamUnavailable` | `503` |
| `404` | (sentinel) `ErrUpstreamNotFound` | `404` |
| `409` | `ErrUpstreamConflict` | `409` |
| `403` | `ErrUpstreamDenied` | `403` (+ intent `denied`) |
| other non-2xx / unparseable body | `ErrUpstreamRejected` | `502` |

For mutations, the operator-intent event is emitted on **all** of the above with
`Result.Status` = `error` (or `denied` for `403`) before the BFF responds
(FR-012).
