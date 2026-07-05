# Data Model: Operator Dashboard BFF — Sessions Endpoints

**Feature**: `024-bff-sessions` | **Date**: 2026-06-22

This feature introduces **no persistent schema**. The BFF is stateless (spec
Assumption: "stores no data; session state remains in the session management
service"). All entities below are in-memory, request-scoped values that flow
`transport → application service → downstream clients → audit`. The only
persisted artifact is the existing audit JSONL record emitted via `pkg/audit`
(shape unchanged).

---

## Entity: DownstreamSession (mirror of the session-list item)

The flat session as returned by session-manager `GET /v1/sessions`
(`specs/014-sessions-list-endpoint/contracts/session-list-api.md`). The BFF
decodes it but stores nothing.

| Field | Type | Source | Notes |
|---|---|---|---|
| `sessionId` | string (UUID) | downstream | session identifier |
| `clientId` | string (UUID) | downstream | owning client (group key) |
| `status` | string | downstream | `active` / `expired` / `revoked` |
| `createdAt` | RFC 3339 | downstream | feeds `earliestCreatedAt` |
| `expiresAt` | RFC 3339 | downstream | feeds `latestExpiresAt` |
| `lastActivityAt` | RFC 3339 | downstream | feeds `latestActivityAt` only (R4 / A1 CLOSED — no longer feeds `latestRotationAt`) |
| `rotatedAt` | RFC 3339 \| null | downstream (added by `032-session-rotated-at`) | feeds `latestRotationAt`; null when the session has never rotated, excluded from the group's max |
| `revokedAt` | RFC 3339 \| null | downstream | not surfaced in the group row |

The downstream never returns the token hash; the BFF never requests or stores it.

---

## Entity: ClientSessionGroup (the grouped-read output row — NEW)

One aggregated summary row per client (US1 / FR-001, FR-002). Computed in memory
from the contiguous run of `DownstreamSession`s sharing a `clientId`.

| Field | Type | Derivation | Rules |
|---|---|---|---|
| `clientId` | string (UUID) | group key | non-empty |
| `clientName` | string | client-admin `displayName` for `clientId` (R5) | best-effort; **falls back to `clientId`** when unresolved |
| `sessionCount` | integer | `count(sessions in group)` | `>= 1` (a group only exists if it has ≥1 session) |
| `earliestCreatedAt` | RFC 3339 | `min(createdAt)` | always present |
| `latestExpiresAt` | RFC 3339 | `max(expiresAt)` | always present |
| `latestActivityAt` | RFC 3339 | `max(lastActivityAt)` | always present |
| `latestRotationAt` | RFC 3339 \| `""` | `max(rotatedAt)` over non-null values (R4 / A1 CLOSED by `032-session-rotated-at`) | empty string when no session in the group has ever rotated |

**Aggregation invariants**:
- A group is emitted only when **complete** (all of that client's sessions in the
  current window/filters have been observed) — see `GroupCursor` (R3).
- For a one-session client, all four timestamps equal that session's
  corresponding fields (edge case: single session).
- Timestamps are computed only over the sessions matching the resolved filters
  (e.g. `status=active` by default), so aggregates reflect the requested view.

---

## Entity: GroupedSessionsPage (grouped-read response envelope — NEW)

| Field | Type | Notes |
|---|---|---|
| `groups` | array of `ClientSessionGroup` | up to `limit` complete groups; `[]` when none match (edge case: empty result, FR/AS) |
| `nextCursor` | string | opaque `GroupCursor`; **empty string `""`** on the last page (mirrors the downstream convention) |

---

## Entity: GroupCursor (opaque BFF pagination token — NEW)

Internal value, base64url-encoded JSON, never interpreted by the client. Encodes
enough to resume group paging deterministically over the session-level downstream
cursor (R3).

| Field | Type | Purpose |
|---|---|---|
| `downstreamCursor` | string | the session-manager `nextCursor` to resume from |
| `lastEmittedClientId` | string (UUID) | boundary client already fully emitted; guards against re-emitting a split group |
| `window` | `{start, end}` RFC 3339 | the resolved time window, pinned for stable iteration |
| `filters` | `{status[], clientId?}` | the resolved filters, pinned so every page applies the same constraints |

**Validation**: a malformed/undecodable `cursor` → `400 validation_failed`
(`field: cursor`), mirroring the downstream cursor behaviour. A well-formed cursor
past the end yields `groups: [], nextCursor: ""` (not an error).

---

## Entity: RevokeOutcome (revoke-action result — NEW, in-memory)

The mapped result of fanning out to session-manager `DELETE /v1/sessions/{id}`.

| Field | Type | Notes |
|---|---|---|
| `sessionId` | string (UUID) | echoed target |
| `status` | string | `revoked` on downstream `200` (fresh or idempotent) |
| `downstreamStatus` | int | raw downstream HTTP status (drives outcome + audit result) |
| `outcome` | enum | `success` \| `not_found` \| `invalid` \| `upstream_error` |

**Status mapping** (R8): `200 → revoked` (200); downstream `404 → not_found` (404);
malformed UUID → `invalid` (400, no downstream call); downstream `503`/timeout →
`upstream_error` (`502`/`504`). Never `200` on a real failure.

---

## Entity: OperatorIntentAuditEvent (the BFF-side audit record — emitted, not stored by BFF)

Built for US2 (FR-005/FR-006/FR-007) and written via `pkg/audit` (file sink +
best-effort HTTP sink to client-auditor, per the platform's `MultiAuditor`
pattern). Maps onto the existing `audit.Event`; **no schema change**.

| `audit.Event` field | Value |
|---|---|
| `Action` | `session.revoke` (BFF operator-intent verb) |
| `Actor` | `operator.FromContext(ctx).Attribution()` → `{Type, ID, Name}` (`operator`/`system`) |
| `Target` | `{Type: "session", ID: sessionId}` |
| `Result.Status` | `success` (downstream `200`) / `error` (downstream `5xx`/timeout) — R7 |
| `Result.Reason` | populated on `error` (e.g. `upstream_unavailable`) |
| `CorrelationID` | request correlation id (= inbound/minted `X-Request-Id`), shared downstream — R6 |
| `Source.Service` | the BFF service name (`dashboard-api`) |
| `Metadata` | `downstream_status` (string), and `idempotent="true"` when reflected by the downstream body |

**Emission rules** (R7): emitted for every well-formed revoke that reaches the
downstream call (success **and** failure); **not** emitted for BFF `400` (malformed
id) or downstream `404` (no real target), mirroring `015`.

---

## Data flow

```text
GET /api/sessions
  │ resolve window (default now-7d..now) + status (default active) + filters + cursor   (R2)
  ▼
session-manager GET /v1/sessions  (paged, client_id ASC,…)                              (R3)
  │ accumulate sessions per clientId → emit COMPLETE ClientSessionGroup rows
  ▼
client-admin GET /v1/clients  → id→displayName map (best-effort join; fallback=id)      (R5)
  ▼
GroupedSessionsPage { groups[], nextCursor }      ── NO audit event (FR-008)

DELETE /api/sessions/{sessionId}
  │ validate UUID (400 on malformed; no downstream call)                                (R8)
  │ thread X-Agentkeeper-Operator-* + shared X-Request-Id downstream                    (R6/R9)
  ▼
session-manager DELETE /v1/sessions/{sessionId}  → RevokeOutcome
  ▼
emit OperatorIntentAuditEvent (result reflects real outcome; correlation shared)        (R6/R7)
  ▼
map outcome → BFF HTTP status (200 / 404 / 502 / 504)                                   (R8)
```

## State transitions

None held by the BFF. Session state transitions occur entirely in
session-manager; the BFF observes and attributes, never persists.
