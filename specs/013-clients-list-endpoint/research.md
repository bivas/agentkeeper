# Phase 0 Research: Paginated, Filterable Client List

**Feature**: `013-clients-list-endpoint` | **Date**: 2026-06-21

This document resolves every open question implied by the spec's Technical Context. The
spec contained no `NEEDS CLARIFICATION` markers; the items below are design decisions
required to translate the spec + constitution into an implementable plan. Each decision
records the choice, the rationale, and the alternatives considered.

---

## D1 — List-item representation: full profile vs. lean client

**Decision**: Each list item uses the **full single-client profile** shape
(`clientProfileResponse`: `id, displayName, status, metadata, roles, pathRules, createdAt,
updatedAt, deletedAt`), identical to the body returned by `GET /v1/clients/{clientId}`.

**Rationale**: FR-004 and Acceptance Scenario 1.3 explicitly require each item to "use the
same representation as the existing single-client fetch" so "the dashboard reuses one
client shape." The existing fetch-by-id handler (`GetClient`) serializes
`clientProfileResponse`, which includes `roles` and `pathRules`. Honoring the spec
literally means list items must carry those fields.

**Alternatives considered**:
- *Lean `clientResponse` (no roles/pathRules)* — simpler and maps 1:1 to a `clients` row,
  but contradicts FR-004 / AS-1.3. Rejected. (Flagged for `/speckit-clarify` only if the
  dashboard later confirms it needs core fields only; this plan implements the literal spec.)

**Consequence**: drives D2 (batched loading) to avoid an N+1 query pattern.

---

## D2 — Avoiding N+1 when building per-item profiles

**Decision**: `ClientRepository.List` executes a **bounded set of 3 queries per page**:
1. The page of clients (filtered + ordered + limited).
2. `SELECT cr.client_id, r.id, r.name, r.created_at FROM roles r JOIN client_roles cr ON cr.role_id = r.id WHERE cr.client_id = ANY($1) ORDER BY cr.client_id, r.name` — roles for the page's client IDs.
3. `SELECT id, client_id, pattern, pattern_type, effect, created_at, created_by FROM path_rules WHERE client_id = ANY($1) ORDER BY client_id, pattern` — path rules for the page's client IDs.

Results from (2) and (3) are grouped in memory by `client_id` and assembled into one
`ClientProfile` per row from (1). Each query is wrapped in the existing
`r.inst.observe(ctx, "SELECT", table, fn)` instrumentation helper.

**Rationale**: Reuses the exact column sets and join already proven in `GetProfile`'s
`queryClientRoles` / `queryClientPathRules`, but with `= ANY($ids)` batching so total DB
round-trips are constant (3) regardless of page size, and total rows scanned are
proportional to page size (SC-005).

**Alternatives considered**:
- *Call `GetProfile(id)` per row* — literal reuse, but `1 + 2N` round-trips → violates SC-005.
- *Single query with `json_agg` of roles/rules* — fewer round-trips but more complex SQL and
  a divergent scan path; rejected for YAGNI/simplicity (constitution II). The 3-query batch
  is simple, readable, and bounded.

---

## D3 — Pagination model (dual mode per FR-002)

**Decision**: Support **both** an opaque keyset cursor and offset paging, selectable by the
caller via query params:
- **Cursor (keyset) mode**: default and preferred. Orders by the composite key
  `(created_at ASC, id ASC)` and pages via a row-value predicate
  `WHERE (created_at, id) > ($cursorCreatedAt, $cursorId)`. The repository fetches
  `pageSize + 1` rows to detect whether a next page exists; the extra row is dropped and its
  predecessor's `(created_at, id)` becomes the `nextCursor`.
- **Offset mode**: `... ORDER BY created_at, id LIMIT $pageSize OFFSET $offset`. Provided as
  a caller convenience per FR-002.

`cursor` and `offset` are **mutually exclusive** in a single request.

**Rationale**: FR-002 mandates both modes. Keyset on a unique, immutable composite key gives
the stable, gap/duplicate-free ordering required by FR-008 / SC-001 even under concurrent
create/delete, and bounded per-request work (SC-005). `id` (the UUID PK) is the unique
tiebreaker that makes the order total even when `created_at` values collide.

**Trade-off documented**: Offset mode does **not** provide SC-005's bounded-work guarantee
for large offsets (Postgres still scans `offset + limit` rows). SC-005 and SC-001 are
satisfied via the **cursor** path, which is what the success criteria exercise ("by
following the returned cursor across pages"). Offset is the explicitly-requested alternate
mode and carries the standard offset trade-off.

**Alternatives considered**:
- *Order by `id` only* — simplest (PK index, no new migration) but UUID-v4 order is visually
  random for operators; chronological `(created_at, id)` is more useful and equally
  deterministic. Chosen with a small additive index (D5).
- *Cursor-only (drop offset)* — simpler, but FR-002 explicitly requires offset too. Rejected.

---

## D4 — Cursor encoding & validation (FR-012)

**Decision**: The `nextCursor` is an **opaque** string = `base64url( JSON{"c":"<RFC3339Nano
created_at>","i":"<uuid>"} )`, produced and parsed by a small codec in the HTTP transport
layer (`internal/admin/transport/http/cursor.go`). Decoding validates base64, JSON, the
timestamp, and the UUID. Any failure → `400 validation_failed` with message "invalid cursor".

**Rationale**: Keeps the wire cursor opaque (callers must not construct it), keeps
encode/decode out of the domain/repository (Principle III — transport concern), and uses only
stdlib (`encoding/base64`, `encoding/json`, `time`, `google/uuid`). A well-formed cursor
pointing past the end of data is **not** an error — it yields an empty page with an empty
`nextCursor` (the keyset predicate simply matches no rows). "Invalid/stale" in the spec's
edge case means *unparseable/tampered*, which is the 400 path.

**Alternatives considered**:
- *Plain `(created_at,id)` query params* — leaks the sort key and invites clients to craft
  cursors; rejected in favor of an opaque token.
- *Signed/encrypted cursor* — unnecessary; the cursor exposes no secret (it is a public
  ordering position) and the endpoint is already access-controlled. YAGNI.

---

## D5 — Index strategy

**Decision**: Add migration `002_add_clients_list_index`:
`CREATE INDEX idx_clients_created_at_id ON clients (created_at, id);` (down: `DROP INDEX`).

**Rationale**: Backs the `ORDER BY created_at, id` + keyset predicate so the cursor path reads
only the page it returns (SC-005). Additive, online-safe for the expected fleet size, and the
only schema delta. Migrations run on startup via the existing embedded `golang-migrate` FS.

**Alternatives considered**:
- *No index* — Postgres sorts the full filtered set per request; breaks SC-005 at scale.
- *Partial/filtered index per status* — premature optimization; the composite index serves
  all status/name filter combinations adequately at this scale. YAGNI (constitution II).

---

## D6 — Status filter semantics (FR-005)

**Decision**: Accept the `status` query param **repeated** (`?status=active&status=suspended`).
Each value is validated with the existing `domain.IsValidClientStatus`; any invalid value →
`400 validation_failed`. Multiple values map to `status = ANY($statuses)` (OR semantics).
**Absent `status` ⇒ no status constraint** (all of `active`, `suspended`, `deleted` returned).

**Rationale**: FR-005 requires accepting multiple statuses and returning clients matching any
selected value. Reusing `IsValidClientStatus` keeps validation in one place (the domain enum
is the source of truth). Defaulting to "all statuses" matches FR-005's plain wording and is
predictable; operators narrow to `active` explicitly when triaging.

**Resolved (2026-06-21 clarification)**: The spec now states explicitly (FR-005, see
Clarifications) that the default view (no status filter) returns clients of **all** statuses,
**including `deleted`** — no implicit filter is applied. This research decision (all statuses
by default) is unchanged; the spec was made explicit to match it.

---

## D7 — Name search semantics (FR-006)

**Decision**: `name` query param performs a **case-insensitive substring** match on
`display_name` via `display_name ILIKE '%' || $1 || '%'`, with LIKE metacharacters (`%`, `_`,
`\`) in the user input **escaped** so they are matched literally. Absent or empty `name` ⇒ no
name constraint. A non-matching substring ⇒ empty list + success (FR-011, edge case). (Param
named `name` — not `q` — to match the spec's "name substring" wording.)

**Rationale**: The spec's Assumptions state case-insensitive substring on the display name.
Escaping metacharacters preserves true substring semantics and avoids accidental wildcard
injection. Combines additively with the status filter (AS US3-2).

**Alternatives considered**:
- *Full-text search (`tsvector`)* — heavier; substring is what the spec asks for. YAGNI.
- *Unescaped `ILIKE`* — lets `%`/`_` in input act as wildcards, contradicting "substring".

---

## D8 — Page-size policy (FR-007) & input validation

**Decision**: `pageSize` query param — **default 50**, **hard maximum 200**. A value `> 200`
is **capped to 200** (success, per the edge case), not rejected. A non-integer or `< 1`
`pageSize`, a non-integer or `< 0` `offset`, or both `cursor` and `offset` present →
`400 validation_failed` (FR-012). Defaults/limits are code constants in the handler
(matching how `maxDisplayNameLen`, `maxRequestBodyBytes` are defined), not new config.

**Rationale**: Directly encodes FR-007 + the "cap, don't reject, oversized page" edge case
while treating genuinely malformed pagination input as a 400 (FR-012). Constants-as-code keeps
Kubernetes config unchanged (constitution: deployable, explicit assumptions).

---

## D9 — Read-only, no audit, standard middleware (FR-009, FR-010)

**Decision**: `clientService.List` mirrors `clientService.Get` — it forwards to the
repository and **does not** call the `AuditEmitter`. The route is registered under the
existing `/v1` group, inheriting RealIP → RequestID → PanicRecovery → RequestLogging → OTel
HTTP instrumentation with zero extra wiring. Authorization reuses the same model already
applied to client-admin read routes; no new authz is introduced.

**Rationale**: FR-009 forbids audit on this read path (the existing `Get` and
`RoleService.List` already emit nothing — established precedent). FR-010 is satisfied for free
by route placement. Confirmed by code inspection of `service/client_service.go` and
`transport/http/routes.go`.

---

## Summary of resolved unknowns

| # | Topic | Decision |
|---|-------|----------|
| D1 | Item shape | Full `clientProfileResponse` (roles + pathRules) |
| D2 | N+1 avoidance | 3 batched queries/page via `= ANY($ids)` |
| D3 | Pagination | Dual mode: keyset `(created_at,id)` + offset, mutually exclusive |
| D4 | Cursor | Opaque base64url(JSON); unparseable → 400, past-end → empty page |
| D5 | Index | New `idx_clients_created_at_id` migration |
| D6 | Status filter | Repeated `?status=`; `ANY()`; absent ⇒ all statuses |
| D7 | Name search | Escaped case-insensitive `ILIKE` substring on `display_name` |
| D8 | Page size | Default 50, cap at 200; malformed paging → 400 |
| D9 | Audit/middleware | No audit (mirror `Get`); inherit `/v1` middleware chain |

All Technical Context items are resolved. No `NEEDS CLARIFICATION` remain. Ready for Phase 1.
