# Contract: Downstream Fan-out (BFF → Wave 1 services)

**Feature**: `024-bff-sessions`

The sessions slice consumes three pre-existing Wave 1 endpoints. It is a
**consumer** contract — it pins exactly what the BFF sends and relies on, so the
fan-out clients can be built and unit-tested against fakes that honour these
shapes. The authoritative producer contracts are referenced, not duplicated.

---

## 1. session-manager `GET /v1/sessions` (grouped read source)

**Producer contract**: `specs/014-sessions-list-endpoint/contracts/session-list-api.md`.

The BFF calls this to obtain the flat, client-ordered session list it groups.

**Request the BFF issues per downstream page**:

| Query param | Value |
|---|---|
| `start`, `end` | the resolved window (RFC 3339; window ≤ 7 days enforced) |
| `status` | resolved status set (default `active`), repeated |
| `client_id` | passed through when the caller supplied it |
| `limit` | downstream page size (BFF chooses; ≤ 200) |
| `cursor` | the downstream `nextCursor` carried inside the BFF `GroupCursor` |

**Relied-upon response guarantees** (from the producer contract):
- Ordering `client_id ASC, created_at DESC, id ASC` — all of a client's sessions
  are contiguous (enables single-pass grouping, R3).
- `nextCursor == ""` marks the last page; the BFF stops there.
- Item fields: `sessionId, clientId, status, createdAt, expiresAt,
  lastActivityAt, rotatedAt, revokedAt`. **No client name** — hence the
  client-admin fan-out (§3). `rotatedAt` (nullable) was added by
  `032-session-rotated-at`; the BFF now computes `latestRotationAt =
  max(rotatedAt)` over non-null values (empty when none rotated), superseding
  the original `max(lastActivityAt)` proxy (R4 / Assumption A1, now CLOSED).

**Headers**: `X-Request-Id` propagated (the shared correlation id). Operator
identity headers MAY be threaded but are not required for a read.

---

## 2. session-manager `DELETE /v1/sessions/{sessionId}` (revoke source)

**Producer contract**: `specs/015-session-revoke-endpoint/contracts/http-api.md`.

**Request the BFF issues**:

| Header | Value | Why |
|---|---|---|
| `X-Agentkeeper-Operator-Name` | operator display name from request context | downstream attributes its `session.revoke` event to the operator (FR-007, `019`) |
| `X-Agentkeeper-Operator-Email` | operator email from request context | same |
| `X-Request-Id` | the shared correlation id (inbound or minted) | pairs the operator-intent event with the underlying event (R6) |

> Header **names** are the `019` defaults; if the foundation exposes a
> downstream-threading helper with configurable names, the BFF uses it rather than
> hard-coding header strings (R9).

**Relied-upon response semantics**:

| Downstream | BFF interpretation (R8) |
|---|---|
| `200 {status:"revoked"}` (fresh or idempotent) | success → BFF `200` |
| `404 not_found` | unknown target → BFF `404`, **no** operator-intent event |
| `400 validation_failed` | should not occur (BFF validates UUID first) |
| `503` / timeout / transport error | upstream failure → BFF `502`/`504`, operator-intent event with `result=error` |

The BFF **never** turns a downstream failure into a `200` (Principle V).

---

## 3. client-admin `GET /v1/clients` (display-name resolution)

**Producer contract**: `specs/013-clients-list-endpoint/contracts/list-clients.md`.

Used to resolve `clientId → displayName` for the groups on the current page (R5).
Each item exposes `id` + `displayName` (plus roles/path-rules the BFF ignores).

**Behaviour**:
- The BFF builds an `id → displayName` map for the page's clients and joins it.
- **Best-effort**: client-admin being unavailable, slow (exceeding the bounded
  name-resolution timeout — config `dashboard.sessions.name_resolution_timeout`,
  default `2s`), or omitting a client → the affected group's `clientName` falls
  back to its `clientId`. The grouped read still returns `200` (FR-008; edge case:
  read must not error on enrichment failure).
- No identity headers are required (read); `X-Request-Id` propagated.

---

## Fan-out client interfaces (narrow seams — Principle IV)

The slice defines minimal interfaces so the application service is unit-testable
with fakes and the concrete HTTP clients (modelled on
`internal/session/registry.Client`) stay thin:

```text
SessionLister  : List(ctx, params) (downstreamPage, error)            // §1
SessionRevoker : Revoke(ctx, sessionID, identity, correlationID) (RevokeOutcome, error) // §2
ClientNamer    : Names(ctx, ids []uuid.UUID) (map[uuid.UUID]string, error)  // §3 (best-effort)
```

Each carries OTel spans + a call-duration metric (mirroring the existing registry
client) and a bounded `http.Client` timeout.
