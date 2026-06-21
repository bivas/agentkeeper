# Phase 0 Research: Per-Session Revocation

**Feature**: `015-session-revoke-endpoint` | **Date**: 2026-06-21

This document resolves the open design questions implied by the spec's Technical
Context. The spec contained no `[NEEDS CLARIFICATION]` markers; the items below are
design decisions required to implement against the existing `session-manager` codebase.

---

## Decision 1 — HTTP route, method, and success status

**Decision**: Add `DELETE /v1/sessions/{sessionId}` returning `200 OK` with a small JSON
body `{ "sessionId": "...", "status": "revoked" }`. Register it in
`internal/session/transport/http/routes.go` inside the existing `/v1` group, alongside
`GET /sessions/{sessionId}` and `DELETE /sessions/by-client/{clientId}`.

**Rationale**:
- `DELETE` on the session resource is the REST-correct verb and mirrors the GitHub issue title and the existing `DELETE /v1/sessions/by-client/{clientId}` and `DELETE /v1/api-keys/{keyId}` routes.
- A `200 OK` with a tiny body (rather than `204 No Content`) is consistent with the existing revoke endpoints in this service (`RevokeByClient` returns a JSON body) and lets the dashboard confirm the final state, supporting the idempotent-success requirement (FR-007) without a separate read.
- chi already pattern-matches `{sessionId}`; `GET` and `DELETE` on the same path coexist cleanly.

**Alternatives considered**:
- `204 No Content`: rejected — loses the confirmable `status: revoked` payload and diverges from sibling revoke endpoints.
- `POST /v1/sessions/{sessionId}/revoke`: rejected — non-idiomatic vs. existing `DELETE` revoke routes.

---

## Decision 2 — Idempotency & not-found semantics at the repository

**Decision**: Add `RevokeByID(ctx, id uuid.UUID) (*Session, error)` to
`domain.SessionRepository`, implemented in `postgres/session_repo.go` as a conditional
update that returns the row, with a follow-up existence check to distinguish *unknown*
from *already-revoked*:

```sql
UPDATE sessions
   SET status = 'revoked', revoked_at = now()
 WHERE id = $1 AND status <> 'revoked'
RETURNING id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at;
```

- 1 row returned → freshly revoked; return the row.
- 0 rows → run `GetByID`; if found (already `revoked`) return that row (idempotent success); if `ErrNotFound`, propagate `ErrNotFound`.

**Rationale**:
- Satisfies FR-006 (not-found returns not-found, no side effects) and FR-007 (repeat revoke is success, stays revoked) deterministically.
- Single-statement conditional update is race-safe for the common path; the existence check only runs on the 0-row branch (already-revoked or unknown), where contention is irrelevant.
- Returning the `Session` lets the service emit an audit event with the correct `client_id` and confirm the response payload.

**Alternatives considered**:
- Unconditional `UPDATE … WHERE id=$1`: rejected — can't tell unknown from already-revoked from rows-affected alone without an extra read, and re-stamps `revoked_at` on repeats (mutating the original revocation time).
- `GetByID` then `UPDATE` in two steps without the `status <> 'revoked'` guard: rejected — wider TOCTOU window and double round-trip on the hot path.

---

## Decision 3 — Service method, cache invalidation, and metrics

**Decision**: Add `Revoke(ctx, sessionID uuid.UUID) (*Session, error)` to
`domain.SessionService`, implemented in `service/session_service.go`. It:
1. Opens an OTel span `session.revoke_by_id`.
2. Calls `sessions.RevokeByID`.
3. On `ErrNotFound`: increments `session_revoke_total{scope="session",result="not_found"}`, logs at info, returns `ErrNotFound` (no audit event, since the target does not exist — Edge Case "no event for a non-existent target").
4. On success (fresh or already-revoked): evicts the session from cache (Decision 4), emits one `session.revoke` audit event (Decision 5), increments `session_revoke_total{scope="session",result="success"}`, logs success, returns the session.
5. On infrastructure error: records span error and returns the wrapped error (→ 503).

The existing `revokeCounter` (`session_revoke_total`) is reused but given a `scope` attribute (`session` vs `client`) so per-session and by-client revocations are distinguishable; `RevokeByClient` is updated to pass `scope="client"`.

**Rationale**: Keeps business logic (idempotency outcome, attribution, observability) in the service layer per Principle III; reuses the established audit/metric/trace patterns from `Create`/`RevokeByClient`/`Refresh`.

**Alternatives considered**:
- New separate counter `session_revoke_by_id_total`: rejected — a `scope` label on the existing counter is simpler and keeps dashboards unified.
- Emitting audit for not-found: rejected — the spec's edge case explicitly says no event for a non-existent target.

---

## Decision 4 — Per-session cache eviction

**Decision**: Add `InvalidateBySession(sessionID uuid.UUID)` to the `domain.SessionCache`
interface and the in-memory `SessionCache` implementation; the service calls it after a
successful revoke so a cached token for the revoked session can no longer validate as
valid (FR-003). If a per-session reverse index is not maintained, fall back to the
already-present `InvalidateByClient(session.ClientID)` (correct but coarser).

**Rationale**:
- FR-003 requires post-revocation validation to fail even when a write-through cache is in play; the existing by-client revoke test (`TestUS4_RevokeByClient_CacheEvicted`) proves the pattern. Per-session revoke must not leave a stale "valid" cache entry for the targeted session.
- A per-session helper minimizes collateral cache churn (only the targeted session's sibling entries stay warm), but reusing `InvalidateByClient` is an acceptable, simpler fallback that still satisfies FR-002 (siblings remain *valid* — they would simply re-load from the DB on next validation) and FR-003.

**Decision detail to confirm in implementation**: the cache is keyed by `tokenHash`; the service does not hold the token at revoke time. Therefore eviction will be by client (`InvalidateByClient`) OR the cache gains a `sessionID → tokenHash` reverse index. **Chosen**: reuse `InvalidateByClient(session.ClientID)` for the MVP — it is already implemented, race-tested, and satisfies FR-002/FR-003 (siblings transparently re-warm). A dedicated reverse index is deferred (YAGNI, Principle II) unless cache-churn becomes a measured problem.

**Alternatives considered**:
- Add `sessionID → tokenHash` reverse index now: rejected for MVP — added state/complexity without a demonstrated need; siblings re-warming from DB is cheap and correct.

---

## Decision 5 — Operator-identity attribution (FR-005 / FR-107)

**Decision**: Introduce an `OperatorIdentity` value object and `context.Context`
accessors in the `domain` package:

```go
type OperatorIdentity struct { ID string; Type string } // Type is "operator" or "system"
func WithOperator(ctx, OperatorIdentity) context.Context
func OperatorFromContext(ctx) OperatorIdentity // defaults to {ID:"system", Type:"system"}
```

The transport layer extracts operator identity from the incoming request (a header,
`X-Operator-Identity` — **provisional name**, read by a small `OperatorIdentity`
middleware scoped to the service) and stores it on the request context. The header name
is a placeholder for this feature only; the authenticated operator-identity mechanism is
owned by feature #32 (`019-operator-identity`), and the header name will align with #32
when it lands. The service's `Revoke` reads it via
`OperatorFromContext` and uses it as the audit event's actor: a present operator →
`ActorType="operator"`, `ActorID=<operator>`; absent → `ActorType="system"`,
`ActorID="system"` (FR-005).

**Rationale**:
- Satisfies FR-005 with a clean transport→service seam (Principle III): the service never reads HTTP headers; the transport never makes attribution decisions.
- Keeps the feature **independently testable end-to-end now**: the middleware-populated context can be exercised by a system test that sets the header, and the service unit test injects the context value directly.
- The *authenticated/authorized* population of operator identity (proving the operator's identity, RBAC) is the responsibility of the cross-cutting operator-identity feature **#32 (`019-operator-identity`)**, as recorded in this feature's spec Assumptions and `checklists/requirements.md`. This feature provides the consumption seam and a minimal header reader so it is not blocked on #32; when #32 lands it replaces/authenticates the header population without changing the service contract.

**Alternatives considered**:
- Pass `actor` as an explicit function parameter (like admin's `assignedBy`): viable, but a context accessor matches the cross-cutting nature of operator identity and avoids threading the parameter through unrelated call sites; chosen for forward-compatibility with #32.
- Block on #32: rejected — would make this P1 feature undeliverable; the spec explicitly decouples them.

---

## Decision 6 — Malformed identifier handling (FR-008)

**Decision**: Parse `{sessionId}` with `uuid.Parse` in the handler; on failure return the
existing structured validation error (`400 validation_failed` with a `sessionId` field
detail), identical to `GetSession`/`RefreshSession`. No service or audit interaction
occurs for a malformed id (no target exists).

**Rationale**: Reuses the established validation-error path (`writeServiceError` →
`domain.NewValidationError`), satisfies FR-008 and the "no event for a non-existent
target" edge case, and is consistent with every other `{sessionId}` route.

---

## Decision 7 — Failure surfacing / no silent success (FR-009)

**Decision**: Repository/infrastructure errors propagate as wrapped `ErrInfrastructure`
and map to `503 service_unavailable` via the existing `writeServiceError`. The audit
emitter already records emission failures (metric + error log) without masking the
operation result. A revoke that cannot complete returns a non-2xx; it never returns
success.

**Rationale**: Directly enforces FR-009 and Principle V (no silent failure) by reusing
the service's existing error-wrapping and the transport's existing error mapping.

---

## Summary of resolved unknowns

| # | Topic | Decision |
|---|-------|----------|
| 1 | Route/method/status | `DELETE /v1/sessions/{sessionId}` → `200 OK` `{sessionId,status}` |
| 2 | Idempotency / not-found | Conditional `UPDATE … WHERE status<>'revoked' RETURNING` + existence check |
| 3 | Service / metrics | `SessionService.Revoke`; reuse `session_revoke_total` with `scope` label |
| 4 | Cache | Reuse `InvalidateByClient` for MVP; per-session index deferred (YAGNI) |
| 5 | Operator attribution | `OperatorIdentity` value object + context accessors; default `system`; population owned by #32 |
| 6 | Malformed id | Handler `uuid.Parse` → `400 validation_failed`, no audit |
| 7 | Failure surfacing | Infra errors → `503`; never silent success |

No `[NEEDS CLARIFICATION]` items remain.
