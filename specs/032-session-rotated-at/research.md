# Phase 0 Research: Real Per-Session Rotation Timestamp (`rotatedAt`)

**Feature**: `032-session-rotated-at` | **Date**: 2026-07-02 | **Spec**: [`spec.md`](./spec.md)

This document resolves every unknown in the plan's Technical Context. The single
open design question the spec explicitly delegated to planning — *"the precise
mechanics of which session record carries the rotation timestamp and exactly when
it is written"* (spec §Assumptions, "Stamping semantics resolved in planning") —
is settled in **R1**. Each entry records the **Decision**, its **Rationale**, and
the **Alternatives considered**. All decisions are constrained by the spec's fixed
observable contract: `rotatedAt` reflects real rotation, is empty until a rotation
occurs, and `max(rotatedAt)` per client reflects that client's most recent
rotation.

---

## R1 — Which session record carries `rotatedAt`, and when it is written

**Decision**: A **rotation** is the README's *Ephemeral Session Rotation*: the
atomic swap of an old session for a new one at the ~80% TTL threshold. In the
live system this swap is performed by the secret-broker rotation loop
(`internal/broker/identity/session_rotator.go` → `rotate()`), which mints a
**brand-new session** via `POST /v1/sessions` (a fresh token, for forward
secrecy) and swaps to it client-side; the **old session is abandoned** to expire
naturally (it is not revoked or refreshed).

session-manager therefore stamps `rotated_at` on the **newly-created successor
session**, set equal to that session's creation time, **when — and only when —
the create is signalled as a rotation**. The signal is a new **optional**
`rotatesFromSessionId` (UUID) field on the create request:

- **Rotation create** (`rotatesFromSessionId` present): the new session is a
  successor produced by a rotation → `rotated_at = created_at`.
- **Initial create** (`rotatesFromSessionId` absent): first/standalone session,
  no rotation has occurred → `rotated_at = NULL`.

Mapping to the spec's fixed contract:

| Session state | `rotated_at` | Spec |
|---|---|---|
| Initial / never-rotated session | `NULL` (empty) | FR-005; US1-AS2; edge "Newly created / Never-rotated" |
| Successor session produced by a rotation | rotation (= creation) time | FR-001, FR-002; US1-AS1 |
| The current active successor (last one created) | carries the **most recent** rotation time | FR-011 |
| Failed / incomplete rotation | no successor created → nothing stamped | edge "Rotation that fails / does not complete" |

`max(rotatedAt)` across a client's sessions is then the creation time of its most
recent successor — i.e. the client's most recent rotation event (FR-011) — and
because the most recent successor is the **current, active** session, that value
survives the default *active-only* grouped view (see R4).

**Rationale**:
- **Faithful, not hollow (FR-012).** The stamp is written on the exact operation
  the live rotation performs (`POST /v1/sessions`), so real broker rotations
  surface end-to-end through the list read into the dashboard — not a proxy.
- **Stable under the active-only default (US2 / FR-011).** The successor is the
  current session and stays `active`, so its `rotated_at` (= last rotation time)
  is present in the default `status=active` grouped view. Stamping the
  *rotated-out* session instead would be defensible semantically but that session
  is at ~20% remaining TTL when rotated (threshold ~80% TTL) and expires shortly
  after, so under the active-only view `latestRotationAt` would be empty almost
  all the time — defeating US2.
- **Literal FR-005 compliance.** The initial/never-rotated session is empty; only
  a session that "has undergone a rotation" (i.e. was created *as* a rotation
  successor) carries a value. This matches US1-AS1/AS2 exactly.
- **Additive & backward compatible (FR-006).** `rotatesFromSessionId` is an
  optional request field; existing callers (and the existing initial-create path)
  are unchanged and yield `rotated_at = NULL`.

**Alternatives considered**:
- **Stamp the outgoing (rotated-out) session** (`old.rotated_at = now()` at swap):
  semantically clean ("that session was rotated out"), and `max` still equals the
  last swap time. Rejected as primary because the rotated-out session expires
  within ~20% of a TTL of the swap, so the default active-only grouped view would
  show empty `latestRotationAt` in the steady state — undermining US2/FR-011 for
  the common case. (It also needs the same broker signal.)
- **Map rotation onto the existing `Refresh` endpoint** (`POST /v1/sessions/{id}/refresh`,
  stamp `rotated_at` there): would keep changes to session-manager + BFF only.
  Rejected — the broker rotation loop **never calls Refresh**; it mints a new
  token via Create. Real rotations would record nothing → a hollow feature failing
  FR-012.
- **Infer rotation server-side** ("a create for a client that already has an
  active session ⇒ rotation"): rejected — the domain permits multiple concurrent
  active sessions per client (`RevokeByClient` revokes *all* active sessions), so
  the heuristic would mis-stamp ordinary concurrent creates.
- **A dedicated `POST /v1/sessions/{id}/rotate` verb** returning the successor and
  stamping atomically: cleaner as a first-class verb, but a larger API surface and
  still requires the broker to switch calls. The additive optional field on the
  existing create is simpler (Principle II) and equally truthful; the dedicated
  verb is a viable future refactor, not needed now.
- **Stamp the successor at create but with a boolean `rotation:true`** instead of
  `rotatesFromSessionId`: functionally sufficient for the timestamp, but the
  session-id form lets session-manager (a) validate the reference belongs to the
  same client (R5), and (b) record the old→new lineage in the audit metadata.
  Chosen for the added truthfulness at trivial extra cost.

---

## R2 — Schema change & migration convention

**Decision**: Add a **nullable** column to the existing `sessions` table:

```sql
-- 004_sessions_rotated_at.up.sql
ALTER TABLE sessions ADD COLUMN rotated_at TIMESTAMPTZ;
-- 004_sessions_rotated_at.down.sql
ALTER TABLE sessions DROP COLUMN rotated_at;
```

No default and no `NOT NULL` (NULL = "never rotated"). **No new index** — the
column is neither filtered nor ordered on (list keyset ordering stays
`client_id ASC, created_at DESC, id ASC`). The migration is a new numbered pair
(`004_*`) added under `internal/session/postgres/migrations/`, applied by the
existing embedded golang-migrate path (`migrate.go`, `//go:embed migrations/*.sql`,
`iofs`), mirroring `001`–`003`.

**Rationale**: Adding a nullable column is an online, backward-compatible schema
change; existing rows read as `NULL` (correct: pre-existing sessions predate the
feature and are "never rotated" from the system's perspective). Reusing the
established migration mechanism keeps deployment behavior unchanged (K8s startup
migration). Convention verified against `001_initial`, `002_api_keys`,
`003_sessions_list_index`.

**Alternatives considered**:
- *`NOT NULL DEFAULT now()`* — rejected: falsely marks every existing/initial
  session as rotated, violating FR-005.
- *Add an index on `rotated_at`* — rejected (YAGNI, Principle II): no query
  filters/sorts by it; aggregation happens in the BFF over already-fetched rows.

---

## R3 — API versioning & nullable-field representation

**Decision**: The change is **additive within the existing `/v1` API** — no
version bump — consistent with `014-sessions-list-endpoint` / `024-bff-sessions`
conventions (additive fields do not rev the version). `rotatedAt` is represented
exactly like the existing `revokedAt`:

- **Domain**: `RotatedAt *time.Time` on `domain.Session` (nil = not rotated).
- **Wire (session-manager)**: `rotatedAt` as a nullable RFC 3339 string —
  serialized via a `*string` field that is `null`/omitted when unset — on both
  `GET /v1/sessions` items and `GET /v1/sessions/{sessionId}`.
- **Wire (create request)**: `rotatesFromSessionId` as an optional `string`
  (UUID) on `POST /v1/sessions`.

All other fields keep their name, type, and position (FR-006, SC-003).

**Rationale**: Mirroring `revokedAt` reuses a proven, already-tested nullable
pattern in the same handlers; consumers that ignore the field are unaffected
(FR-006). Additive-within-`/v1` matches the platform's established practice and
lets the BFF switch its source with no API change on the BFF side (the exact
scenario `024` A1 anticipated).

**Alternatives considered**:
- *Emit `rotatedAt: ""` (empty string) instead of `null`* — rejected: `revokedAt`
  already establishes `*string`/`null` for absent timestamps in these responses;
  consistency wins. (The **BFF group row**, by contrast, keeps `latestRotationAt`
  as a non-nullable string with `""` when empty — see R4 — because that is the
  existing group-row shape that must not change.)
- *New `/v2` sessions endpoints* — rejected: additive field needs no breaking
  version; would fragment the API for no benefit.

---

## R4 — BFF aggregation switch (`latestRotationAt = max(rotatedAt)`)

**Decision**: In `internal/dashboard/sessions`:

- `DownstreamSession` gains `RotatedAt *string` (`json:"rotatedAt"`) — decodes to
  `nil` when the downstream omits/null-s it (so old session-manager builds and
  never-rotated sessions both decode to `nil` safely).
- The `groupAccumulator` tracks the max over **populated** `rotatedAt` values
  only (parsed RFC 3339), plus a "seen any rotation" flag. `finalize()` sets
  `ClientSessionGroup.LatestRotationAt` to that max formatted as RFC 3339, or to
  the **empty string `""`** when no session in the group carried a rotation
  timestamp. The previous proxy line (`LatestRotationAt = max(lastActivityAt)`) is
  removed.
- `latestActivityAt` continues to be `max(lastActivityAt)` (unchanged); the two
  are now independent.

Response **shape is unchanged** (FR-008 / SC-003): `latestRotationAt` remains a
present string field; empty (`""`) means "no rotation" (FR-009, US3-AS3), and is
**never** back-filled from activity (FR-009). Mixed groups take the max over
populated values only (FR-010).

**Rationale**: This is the minimal, in-memory switch the BFF was designed for
(`024` R4/A1). Keeping `LatestRotationAt` a non-nullable `string` with `""` for
empty preserves the exact existing group-row shape (the field stays present),
satisfying US3-AS3 and SC-003 without introducing a nullable wire change on the
grouped read. Nulls are ignored in the max (order-independent, well-defined for a
single-session group).

**Alternatives considered**:
- *Make `latestRotationAt` nullable (`null`) on the grouped read* — rejected:
  would change the group-row shape (FR-008/SC-003 forbid it); `""` already
  expresses "empty" while keeping the field present.
- *Fall back to `max(lastActivityAt)` when no rotation exists* — rejected:
  explicitly prohibited (FR-009); reintroduces the proxy this feature removes.

---

## R5 — Security & observability of the rotation stamp

**Decision**:
- **Validation (no cross-client stamping)**: when `rotatesFromSessionId` is
  present, session-manager stamps the new session as a rotation only after the
  create is authenticated for `clientId`; the referenced prior session, if
  looked up, must belong to the **same authenticated client**. A mismatched or
  unknown reference does not let one client stamp another's rotation. (The stamp
  is written on the *new* session, which is already the authenticated client's, so
  the invariant is naturally preserved; the reference is used for validation +
  audit lineage, not to mutate another row.)
- **Observability**: the existing `session.create` audit event is enriched with a
  `rotated_from_session_id` metadata entry on a rotation create, and the create
  metric records a `rotation` label (or a dedicated `session_rotate_total`
  counter) so rotation rate is visible. Structured logs on create already include
  `session_id`/`client_id`; add `rotated_from` on rotations.
- **Explicit nullability**: every layer treats `rotated_at` as explicitly
  nullable — never coerced to activity/creation/expiry (FR-005); the BFF never
  masks empty with the proxy (FR-009). No silent failure paths (Principle V).

**Rationale**: Principle V requires security, error handling, and observability
to be designed in. The invariant "a client can only affect its own sessions"
already holds (Create authenticates the client and writes its own new row); the
`rotatesFromSessionId` reference is validated so it cannot be abused to imply a
cross-client rotation. Rotation is a security-relevant lifecycle event, so it is
made observable in audit + metrics.

**Alternatives considered**:
- *Skip validation and trust the caller* — rejected: violates Principle V; a
  reference field must not be usable to attribute a rotation across clients.
- *No audit/metric enrichment* — rejected: rotation is a lifecycle event the
  operator dashboard exists to observe; silent stamping fails Principle V.

---

## R6 — Testing strategy (TDD + Testcontainers per story)

**Decision**: TDD across all layers. **Unit tests** (table-driven, `testify`)
cover: nullable `RotatedAt` on the domain entity; repo persist/scan of
`rotated_at` and the rotation-create stamping (`rotated_at = created_at` when
`rotatesFromSessionId` present, `NULL` otherwise); service rotation-vs-initial
create behavior + audit/metric enrichment; transport JSON (`rotatedAt` present on
list + get, `null` when unset; `rotatesFromSessionId` accepted); and the BFF
`groupAccumulator` (`max(rotatedAt)`, empty `""` when none, mixed populated/empty,
single-session). **System tests** (`//go:build system`, Testcontainers) — one per
user story:

- **US1** — drive a rotation against a real session-manager + Postgres (create a
  session, then create a successor with `rotatesFromSessionId`), read the list
  and single-session endpoints, assert the successor carries `rotatedAt`
  reflecting the rotation and distinct from `lastActivityAt`, and the initial
  session's `rotatedAt` is empty.
- **US2** — with the BFF + session-manager + client-admin + client-auditor, seed
  a client with rotated sessions and assert the grouped `latestRotationAt` equals
  `max(rotatedAt)` and differs from `max(lastActivityAt)` when they diverge, with
  the response shape unchanged and **no** audit event on the read.
- **US3** — seed a client whose sessions were never rotated and assert the group's
  `latestRotationAt` is empty (not the activity proxy), field still present.

**Rationale**: Constitution Principle I mandates TDD plus one end-to-end
Testcontainers system test per story with realistic dependencies. The value of
this feature is the propagation *through* real persistence and fan-out, which only
a real-dependency system test proves (FR-012, SC-006). Existing
`internal/dashboard/sessions/group_test.go` proxy assertions
(`latestRotationAt == max(lastActivityAt)`) are updated to the real semantics as
part of the failing-test-first step.

**Alternatives considered**:
- *Only unit tests* — rejected: cannot prove end-to-end propagation (SC-006).
- *Mock downstreams in system tests* — rejected: the constitution requires
  realistic runtime dependencies.

---

## Resolved unknowns summary

| Technical Context unknown | Resolved by |
|---|---|
| Which record carries `rotatedAt` and when it is written (spec's delegated mechanic) | R1 |
| Schema change + migration convention | R2 |
| API versioning + nullable-field representation | R3 |
| BFF aggregation switch + empty/mixed handling | R4 |
| Security (no cross-client stamping) + observability | R5 |
| Testing strategy (TDD + per-story system tests) | R6 |

**Residual [NEEDS CLARIFICATION]**: none. The one delegated mechanic is resolved
in R1; the only cross-component consequence (broker wiring for the production
rotation path) is recorded as Complexity Tracking C1 in [`plan.md`](./plan.md).
