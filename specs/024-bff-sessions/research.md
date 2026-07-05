# Phase 0 Research: Operator Dashboard BFF — Sessions Endpoints

**Feature**: `024-bff-sessions` | **Date**: 2026-06-22 | **Spec**: [`spec.md`](./spec.md)

This document resolves every unknown in the plan's Technical Context. Each entry
records the **Decision**, its **Rationale**, and the **Alternatives considered**.
All decisions are constrained by the spec's central framing: the BFF is a *thin,
stateless fan-out* over services that already exist, and this slice adds only
**client-grouping** (US1) and **operator-intent auditing** (US2).

---

## R1 — Where the sessions slice lives and how it composes onto the BFF foundation (#30)

**Decision**: This slice is implemented as a self-contained package
`internal/dashboard/sessions/` (transport handlers, an application-layer
grouping/revoke service, and two downstream HTTP clients) plus its routes
(`GET /api/sessions`, `DELETE /api/sessions/{sessionId}`) registered into the
**existing** BFF service skeleton delivered by the meta/identity foundation
(`#30` / `022-bff-meta-identity`). The BFF binary is `cmd/dashboard-api` listening
on `:8084` under the `/api/` route prefix (the port + prefix are already pinned
by the frontend scaffold `020`, which proxies same-origin `/api/*` to
`DASHBOARD_API_URL` default `http://<bff>:8084`).

**Rationale**:
- The foundation owns the chi router, server lifecycle, config, OTel/logging
  bootstrap, operator-identity extraction (`X-Forwarded-*` → `operator.Identity`),
  the downstream identity-threading helper, and `/api/me`. Re-creating any of that
  here would duplicate the foundation and violate Principle II (simplicity).
- Keeping the slice in one package with a thin `RegisterRoutes(r chi.Router, …)`
  seam lets it drop onto the foundation router with no edits to foundation code,
  matching how Wave 1 endpoints were added to existing service routers.

**Foundation dependency (sequencing)**: `#30` is **not merged into this branch**
(`specs/` here contains `013`–`021` but no `022`). Implementation and the
Testcontainers system suite for this slice therefore require the foundation branch
to be merged/rebased into the working branch **first** (or the slice developed
against the foundation's published interfaces). This is recorded as an explicit
dependency in `plan.md` and will be sequenced as a Foundational phase in
`tasks.md`. The plan is written *as if* the foundation's seams are available.

**Alternatives considered**:
- *New standalone service for sessions* — rejected: the dashboard has one BFF; a
  second process fragments identity extraction, deployment, and the `/api/*`
  proxy contract.
- *Put grouping in `internal/session` (session-manager)* — rejected: grouping is a
  presentation concern for the dashboard, not session-manager domain logic, and
  session-manager must stay a generic API (Principle III, layer boundaries).

---

## R2 — Grouped-read request surface, default time window, and default status

**Decision**: `GET /api/sessions` accepts optional, pass-through filters
`start`, `end` (RFC 3339), `status` (repeatable), `client_id`, plus `limit`
(group page size) and `cursor` (opaque group cursor). When `start`/`end` are
absent the BFF supplies a **default trailing 7-day window** (`end = now`,
`start = now − 7d`) so the mandatory downstream window constraint is always
satisfied. When `status` is absent the BFF defaults to `status=active` (the
Sessions tab shows *active* sessions per US1).

**Rationale**:
- Downstream `GET /v1/sessions` **requires** `start`+`end` and rejects windows
  `> 7 days` (014 contract). The BFF must always provide a valid window; defaulting
  to the maximum 7-day trailing window is the least-surprising behaviour for an
  "active sessions now" view and keeps callers simple.
- Defaulting `status=active` matches the user story ("see active sessions grouped
  by client") while still allowing the dashboard to widen the view by passing
  `status` explicitly.

**Alternatives considered**:
- *Require the client to always pass start/end* — rejected: pushes downstream
  contract details into the dashboard and breaks the "open the tab and see active
  sessions" scenario.
- *No status default (return all statuses)* — rejected: contradicts US1's "active
  sessions" framing and inflates group counts with expired/revoked rows.

---

## R3 — Group pagination over a session-level downstream cursor

**Decision**: The BFF paginates **by client group** while the downstream
paginates **by session**. Because downstream rows are ordered
`client_id ASC, created_at DESC, id ASC` (014 contract), all sessions for one
client are contiguous. The BFF reads downstream pages, accumulating sessions into
the current client's aggregate, and **emits a group only once it is known
complete** — i.e. when a session for a *different* (later) `client_id` is seen, or
the downstream stream ends (`nextCursor == ""`). The BFF fills up to `limit`
complete groups per page. The BFF's own `cursor` is an **opaque base64 token**
encoding: the downstream continuation cursor, the resolved time window + filters,
and the last fully-emitted `client_id` boundary, so the next page resumes without
gaps or duplicates.

**Rationale**:
- Reusing the downstream's stable keyset ordering means the BFF never has to load
  the entire dataset; per-page work is bounded (Principle II + the downstream's
  own SC-005 bounded-work guarantee).
- Emitting only complete groups guarantees each group's aggregates
  (count + timestamps) are correct and that a client never appears on two pages.

**Alternatives considered**:
- *Fetch the whole window into memory and group once* — rejected: unbounded memory
  for busy windows; defeats the downstream's pagination design.
- *Expose session-level pages and group in the frontend* — rejected: the spec
  assigns grouping to the BFF precisely because the flat list is not what the tab
  needs (spec Assumptions).

---

## R4 — Per-group aggregate semantics, and the "latest rotation time" source

**Status: superseded (Assumption A1 CLOSED by `032-session-rotated-at`).** The
decision below documents the original (Wave 1-era) design; see the closure note
at the end of this section for the current behavior.

**Original decision**: For each client group the BFF computes, across that client's
included sessions: `sessionCount` (count), `earliestCreatedAt` (min `createdAt`),
`latestExpiresAt` (max `expiresAt`), `latestActivityAt` (max `lastActivityAt`).
For **`latestRotationAt`** the BFF uses the max `lastActivityAt` of the group as
the rotation surface, because the downstream session-list item exposes no
dedicated rotation timestamp (its fields are `createdAt`, `expiresAt`,
`lastActivityAt`, `revokedAt` only) and the session-manager updates
`lastActivityAt` on token refresh/rotation. **Assumption A1 (confirm with
downstream owner):** if/when the session-list contract exposes a distinct
`rotatedAt`, the BFF switches `latestRotationAt` to it without an API change on
the BFF side. This is the single residual assumption carried out of planning.

**Rationale** (as originally decided):
- FR-002 enumerates four group timestamps but the Wave 1 list contract supplies
  only three distinct time sources plus `revokedAt`. Sourcing rotation from
  `lastActivityAt` keeps the BFF a pure fan-out (no downstream change), consistent
  with the spec Assumption "fan out only".
- Min/max aggregation is order-independent and well-defined even for a single
  session (edge case: one-session group → all four timestamps come from that one
  session), satisfying the spec edge cases.

**Alternatives considered** (as originally decided):
- *Add a `rotatedAt` column + expose it downstream* — rejected for this slice:
  it's a downstream (session-manager / foundation) change, explicitly out of scope
  ("the downstream … already exist; this slice fans out to them"). **Superseded —
  implemented by `032-session-rotated-at`.**
- *Omit `latestRotationAt`* — rejected: FR-002 requires it; surfacing the best
  available proxy with a flagged assumption is preferable to dropping the field.

**Closure note (`032-session-rotated-at`)**: The downstream session-manager list
now exposes a dedicated, nullable `rotatedAt` field per session (see
`specs/032-session-rotated-at`). Assumption A1 is **closed**: the BFF computes
`latestRotationAt = max(rotatedAt)` over the group's non-null `rotatedAt` values,
returning `""` when none of the group's sessions have ever rotated. The
`lastActivityAt` proxy described above is no longer used for rotation; it
continues to feed only `latestActivityAt`. FR-002, the response shape, and the
rest of this section's rationale for *why* a rotation field exists are unchanged.

---

## R5 — Client display-name resolution (second fan-out)

**Decision**: The downstream session list carries only `clientId`, never a name,
so the BFF resolves each group's **display name** from client-admin
`GET /v1/clients` (Wave 1 / feature `013`), which returns `id` + `displayName`.
The BFF builds an `id → displayName` map for the clients on the current page and
joins it onto the groups. Name resolution is **best-effort**: if client-admin is
unavailable or a client is absent from the map, the group's `clientName` falls
back to the `clientId` string and the grouped read still succeeds.

**Rationale**:
- FR-002 lists "the client's name **and** identifier" as distinct fields; the name
  has no source on the session path, so a second read fan-out is unavoidable.
- Making it best-effort honours the edge case "empty result is returned (not an
  error)" and the broader rule that a *read* must not fail because a non-essential
  enrichment is degraded (Principle V — explicit, graceful degradation, not silent
  wrong data: the fallback value is unambiguously the id).

**Alternatives considered**:
- *Per-client `GET /v1/clients/{id}` for each group* — rejected as the default:
  N round-trips per page; the list endpoint resolves many names in one call.
  (Per-id lookup remains an acceptable fallback for ids missing from the list.)
- *Treat `clientId` as the name* — rejected: violates FR-002's name/identifier
  distinction; only used as the degraded fallback.

---

## R6 — Two-event audit trail and the shared correlation surface

**Status: closed (Assumption A2 CLOSED by `031-revoke-correlation-id` (issue #42)).**
The decision below documents the original (Wave 2-era) design; see the closure
note at the end of this section for the current behavior.

**Decision**: The revoke action records **one BFF operator-intent audit event**
(`action = session.revoke`, `target.type = session`, `target.id = {sessionId}`,
actor derived from `operator.FromContext(ctx).Attribution()`) via `pkg/audit`,
carrying a **`CorrelationID`**. The BFF mints the correlation id from the inbound
`X-Request-Id` (generating one when absent) and **propagates that same id
downstream** as `X-Request-Id` on the session-manager revoke call. The
session-manager emits its own `session.revoke` event (the "underlying service
event"); the two events are paired by the shared correlation id.

**Original Assumption A2 (dependency):** For the *underlying* event to literally
carry the same value in its `correlationId` field, session-manager must stamp
`correlationId` from the inbound request id. At Wave 2 planning time the Wave 1
emitter did **not** do this (verified: `internal/session/service/audit_emitter.go`
set no `CorrelationID`). This slice's enforceable, in-scope guarantee was
therefore: (a) the BFF operator-intent event carries the correlation id, and
(b) the identical id is conveyed to session-manager as `X-Request-Id`. Closing
the join at the audit-record level on the downstream event was owned by the
foundation/downstream (a one-line emitter enrichment) and was flagged as a
dependency, not implemented here.

**Rationale**:
- `audit.Event` already has a `CorrelationID` field and the events-query layer
  (`016`) can filter by it, so correlation is the established join key.
- Minting from `X-Request-Id` reuses the request-id the whole platform already
  propagates "to logs/audit" (014/015 contracts), avoiding a bespoke header.

**Alternatives considered**:
- *Dedicated `X-Agentkeeper-Correlation-ID` header* — there is precedent
  (`pkg/openbao`), but session-manager doesn't consume it either, so it offers no
  advantage over reusing `X-Request-Id` for this slice. Noted as an option for the
  foundation.
- *BFF emits both events itself* — rejected: the underlying event is genuinely
  session-manager's; duplicating it would fabricate an event the BFF did not
  perform.

**Closure note (`031-revoke-correlation-id`)**: session-manager now stamps Event
B's `CorrelationID` from the propagated request id. `pkg/httpmw/correlation.go`
resolves the inbound correlation id (`X-Correlation-Id`, falling back to
`X-Request-Id`) and stores it in request context; `internal/session/service/audit_emitter.go`
sets `CorrelationID: operator.CorrelationIDFromContext(ctx)` on revoke audit
events. Assumption A2 is **closed**: both Event A and Event B carry the same
correlation id end-to-end, fully satisfying SC-002.

---

## R7 — Operator-intent event on downstream failure, and outcome mapping

**Decision**: The operator-intent event is **always** emitted for a well-formed
revoke request that reaches the downstream call, including when the downstream
fails. Its `Result.Status` reflects the real outcome:
`success` when session-manager returns `200`; `error` (with `Result.Reason` and a
`downstream_status` metadata entry) on downstream `5xx`/timeout/transport failure.
For a downstream `404` (unknown session) and a BFF-side `400` (malformed
`sessionId`), the BFF mirrors the downstream's "no target ⇒ no event" rule and
emits **no** operator-intent event (there is no real session to attribute).

**Rationale**:
- FR-006 / SC-003 require the operator-intent event to be recorded even on
  downstream failure with a truthful result — never silent success (Principle V).
- Suppressing the event for 400/404 mirrors the downstream contract
  (`015`: "no audit event is emitted for an unknown target") so the paired trail
  stays consistent and we never attribute an action against a non-existent session.

**Alternatives considered**:
- *Emit even for 404/400* — rejected: there is no real target; it would pollute the
  trail and diverge from the downstream's own auditing rule.
- *Emit before the downstream call (intent-first)* — rejected: we want the result
  status to reflect the actual outcome; a single post-call event with the true
  result is simpler and sufficient.

---

## R8 — Revoke outcome → BFF HTTP status mapping (idempotency)

**Decision**: `DELETE /api/sessions/{sessionId}` maps the downstream response
through unchanged-in-spirit: `200` revoked (fresh or idempotent already-revoked) →
`200` with `{sessionId, status:"revoked"}`; downstream `404` → `404 not_found`;
BFF-side malformed UUID → `400 validation_failed` (no downstream call);
downstream `503`/timeout → `502/504` surfaced as an explicit upstream error
(never success). Already-revoked therefore returns `200` (idempotent), matching the
downstream and resolving the spec's open edge case.

**Rationale**: Mirroring the downstream's idempotent `200` keeps the BFF a faithful
fan-out and resolves the spec's "exact already-revoked behavior … finalized in
planning" note. Surfacing upstream failures as `5xx` (not `200`) honours
"surface the real outcome rather than fabricating success".

**Alternatives considered**: *BFF-invented `409 already revoked`* — rejected:
contradicts the downstream's idempotent success contract and the spec edge case.

---

## R9 — Downstream identity threading for attribution

**Decision**: On the revoke fan-out the BFF sets the session-manager operator
headers `X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email` from the
request-scoped `operator.Identity` (extracted by the foundation), using the
foundation's downstream-threading helper. This makes the downstream `session.revoke`
event operator-attributed (FR-007 / SC-004). The grouped read is a pure read and
threads identity harmlessly but emits no audit (FR-008).

**Rationale**: `019` defines session-manager as the **consumer** of these headers
and the BFF (`#27–#30`) as the **producer**; this slice is simply the producer for
the revoke call. Reusing the foundation helper avoids duplicating header logic.

**Alternatives considered**: *Forward raw `X-Forwarded-*` downstream* — rejected:
session-manager consumes `X-Agentkeeper-Operator-*`, not `X-Forwarded-*`; the
foundation owns the translation.

---

## R10 — Testing strategy (TDD + Testcontainers per story)

**Decision**: Unit tests (table-driven, `testify`) cover grouping/aggregation, the
group-cursor encode/decode round-trip, time-window/status defaulting, name-map
join + fallback, outcome→status mapping, and operator-intent emission (incl. the
failure path) using fake downstream clients and a fake auditor. Two Testcontainers
**system tests** (one per user story) stand up real session-manager + client-admin
+ PostgreSQL + client-auditor (and the BFF process): US1 seeds several clients with
several sessions each and asserts one correct summary row per client with working
group paging and **zero** audit events; US2 revokes a session and asserts it is
revoked downstream, the operator-intent event is recorded with the session target +
shared correlation, and a downstream-failure variant still records an `error`-result
operator-intent event.

**Rationale**: Constitution Principle I mandates TDD + one end-to-end Testcontainers
system test per story with realistic dependencies. The BFF's value is integration
(fan-out + grouping + paired audit), which only a real-dependency system test proves.

**Alternatives considered**: *Mock downstreams in system tests* — rejected: the
constitution requires realistic runtime dependencies; mocking would not prove the
fan-out contract.

---

## Resolved unknowns summary

| Technical Context unknown | Resolved by |
|---|---|
| Service placement / composition on #30 | R1 |
| Grouped-read request surface + window/status defaults | R2 |
| Group pagination over session cursor | R3 |
| Aggregate semantics + rotation source (Assumption A1 — CLOSED by `032`) | R4 |
| Client name source (second fan-out) | R5 |
| Shared-correlation mechanism (Assumption A2 — CLOSED by `031`) | R6 |
| Operator-intent event on failure + outcome mapping | R7 |
| Revoke HTTP status / idempotency mapping | R8 |
| Downstream identity threading | R9 |
| Test strategy | R10 |

**Residual [NEEDS CLARIFICATION] carried forward**: none blocking. Of the two
documented assumptions, **A1 (rotation-timestamp source) is CLOSED** —
`032-session-rotated-at` delivered the dedicated downstream `rotatedAt` field
and the BFF sources `latestRotationAt` from it directly (see R4 closure note).
**A2 (downstream-event correlation population) is CLOSED** —
`031-revoke-correlation-id` (issue #42) stamps Event B's correlation id from
the propagated request id via `pkg/httpmw/correlation.go` and
`internal/session/service/audit_emitter.go` (see R6 closure note).
