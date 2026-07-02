# Data Model: Real Per-Session Rotation Timestamp (`rotatedAt`)

**Feature**: `032-session-rotated-at` | **Date**: 2026-07-02

This feature adds **one nullable column** to session-manager's existing
`sessions` table and threads it as a nullable field through the domain, the
session-manager read APIs, and the (stateless, in-memory) BFF aggregation. The
BFF persists nothing. Decisions are grounded in [`research.md`](./research.md).

---

## Entity: Session (session-manager — MODIFIED)

The persisted session owned by session-manager (`internal/session/domain`,
`internal/session/postgres`). Only the delta is shown; all existing fields keep
their name, type, and semantics (FR-006).

| Field | Type (domain) | Column | Nullable | Derivation / Rule |
|---|---|---|---|---|
| … existing fields … | (unchanged) | (unchanged) | — | `id`, `clientId`, `tokenHash`, `status`, `createdAt`, `expiresAt`, `lastActivityAt`, `revokedAt` — **unchanged** |
| **`RotatedAt`** *(NEW)* | `*time.Time` | `rotated_at` | **yes** (NULL = never rotated) | Set to the session's `createdAt` **iff** the create was a rotation (`rotatesFromSessionId` supplied); otherwise `NULL`. Never overwritten with an activity/creation/expiry value (FR-005). |

### Column (migration `004_sessions_rotated_at`)

```sql
-- up
ALTER TABLE sessions ADD COLUMN rotated_at TIMESTAMPTZ;   -- nullable, no default
-- down
ALTER TABLE sessions DROP COLUMN rotated_at;
```

- Nullable, **no default** → pre-existing rows and initial creates read as `NULL`
  (correct "never rotated" meaning).
- **No new index** (not filtered/ordered on; keyset order unchanged) — R2.
- Applied by the existing embedded golang-migrate path (`postgres/migrate.go`).

### Field rules & invariants

- **INV-1 (write-once-per-rotation, at creation)**: `rotated_at` is written only
  at `Create`, equal to `created_at`, and only when the create is a rotation.
  There is no separate later "touch" of `rotated_at` (a session is created *by* a
  rotation; it is not re-rotated in place). — R1
- **INV-2 (independent of activity)**: `rotated_at` and `last_activity_at` evolve
  independently; after a rotation create, `last_activity_at` continues to advance
  on validation while `rotated_at` stays pinned to the rotation moment — so the
  two are observably distinct (US1 Independent Test).
- **INV-3 (nullable, never proxied)**: `NULL` is a first-class value meaning
  "never rotated"; it is never rendered as an activity/creation/expiry time
  (FR-005).
- **INV-4 (same-client)**: the rotation reference is validated against the
  authenticated client; a rotation stamp is only ever written on the
  authenticated client's own new session (R5).

### State (creation paths)

```text
POST /v1/sessions                         → new Session, rotated_at = NULL      (initial create)
POST /v1/sessions {rotatesFromSessionId}  → new Session, rotated_at = created_at (rotation successor)
```

Existing lifecycle transitions (`active → expired`, `active → revoked`, refresh
extends `expires_at`) are **unchanged** and do **not** touch `rotated_at`.

---

## Value: `rotatesFromSessionId` (create-request input — NEW, transient)

| Field | Type | Required | Meaning |
|---|---|---|---|
| `rotatesFromSessionId` | string (UUID) | no | When present, marks this create as a **rotation successor**; the outgoing session id being swapped away. Presence is the rotation signal (R1). Validated for UUID form + same-client ownership (R5). Not persisted as a column in this feature — it drives the `rotated_at` stamp and audit lineage. |

---

## Entity: DownstreamSession (BFF mirror — MODIFIED)

`internal/dashboard/sessions/types.go` — the BFF's decode of a session-manager
`GET /v1/sessions` item. Delta only:

| Field | Type | Source | Notes |
|---|---|---|---|
| … existing fields … | (unchanged) | downstream | `sessionId`, `clientId`, `status`, `createdAt`, `expiresAt`, `lastActivityAt`, `revokedAt`, `apiKeyPrefix` |
| **`RotatedAt`** *(NEW)* | `*string` (`json:"rotatedAt"`) | downstream | `nil` when the item omits/null-s it (old builds and never-rotated sessions decode safely). Feeds `latestRotationAt`. |

---

## Entity: ClientSessionGroup (BFF grouped-read output row — SOURCE CHANGED)

`internal/dashboard/sessions/types.go` + `group.go`. **The row shape is
unchanged** (FR-008 / SC-003) — only the derivation of `latestRotationAt` changes.

| Field | Type | Derivation | Rule |
|---|---|---|---|
| `clientId` | string | group key | unchanged |
| `clientName` | string | client-admin name; fallback to id | unchanged |
| `sessionCount` | int | `count(sessions)` | unchanged |
| `earliestCreatedAt` | RFC 3339 string | `min(createdAt)` | unchanged |
| `latestExpiresAt` | RFC 3339 string | `max(expiresAt)` | unchanged |
| `latestActivityAt` | RFC 3339 string | `max(lastActivityAt)` | unchanged |
| **`latestRotationAt`** | RFC 3339 string | **`max(rotatedAt)` over populated values** (was `max(lastActivityAt)` proxy) | `""` (empty) when no session in the group has a `rotatedAt`; **never** the activity proxy (FR-007, FR-009, FR-010). Field always present (US3-AS3). |

### Aggregation invariants (accumulator `group.go`)

- **AGG-1**: `latestRotationAt` = the maximum parsed `rotatedAt` across the
  group's sessions **that have one**; sessions with `nil` `rotatedAt` are ignored
  (FR-010).
- **AGG-2**: when **no** session in the group has a `rotatedAt`, `latestRotationAt`
  is the empty string `""` — present but empty (FR-009, US3-AS3). No proxy.
- **AGG-3**: `latestActivityAt` remains `max(lastActivityAt)` and is now fully
  independent of `latestRotationAt`.
- **AGG-4 (single-session group)**: `latestRotationAt` equals that session's
  `rotatedAt` if present, else `""`.

---

## Data flow

```text
(a) session-manager
    POST /v1/sessions {clientId, secret, [ttlSeconds], [rotatesFromSessionId]}
      │ authenticate client → mint token → build Session
      │ rotated_at = created_at  IFF rotatesFromSessionId present  (else NULL)     (R1)
      ▼
    INSERT sessions(… , rotated_at) ; audit session.create (+rotated_from metadata) (R5)

    GET /v1/sessions            → items include rotatedAt (nullable RFC3339)        (FR-003)
    GET /v1/sessions/{id}       → includes rotatedAt (nullable RFC3339)             (FR-004)

(b) dashboard-api BFF (stateless)
    GET /api/sessions
      │ fan out to session-manager GET /v1/sessions (paged)                         (024 R3)
      │ per client group: latestRotationAt = max(rotatedAt over populated), else "" (FR-007/009/010)
      ▼
    GroupedSessionsPage { groups[], nextCursor }   — shape unchanged, NO audit      (FR-008)
```

## Backward compatibility

- **session-manager**: additive nullable column + additive nullable response
  field + additive optional request field → existing consumers unaffected
  (FR-006); no `/v1` version bump (R3).
- **BFF**: grouped-read response shape identical; only the *source* of
  `latestRotationAt` changes (FR-008 / SC-003). A BFF built after this feature
  but pointed at an **older** session-manager (no `rotatedAt`) decodes `nil` for
  every session → every group reports empty `latestRotationAt` (safe, no proxy),
  which self-heals once session-manager (a) is deployed first (plan A2 ordering).
