# Phase 1 Data Model: Per-Session Revocation

**Feature**: `015-session-revoke-endpoint` | **Date**: 2026-06-21

This feature introduces **no new persistent entities and no schema migration**. It
reuses the existing `sessions` table and audit event schema, and adds one in-memory
value object (`OperatorIdentity`). Entities below are described as they relate to this
feature; fields not relevant to revocation are summarized.

---

## Entity: Session (existing — reused)

Source: `internal/session/domain/session.go`, table `sessions`
(`internal/session/postgres/migrations/001_initial.up.sql`).

| Field | Type | Notes for this feature |
|-------|------|------------------------|
| `ID` | `uuid.UUID` (PK) | The `{sessionId}` path parameter resolves to this. |
| `ClientID` | `uuid.UUID` | Used for audit metadata and (MVP) cache eviction scope. |
| `TokenHash` | `string` (64 hex) | Not used by revoke (revoke is by ID, not token). |
| `Status` | `SessionStatus` enum | Target of the transition (`active`/`expired` → `revoked`). |
| `CreatedAt` | `time.Time` | Unchanged. |
| `ExpiresAt` | `time.Time` | Unchanged. |
| `LastActivityAt` | `time.Time` | Unchanged. |
| `RevokedAt` | `*time.Time` | Set to `now()` on first revoke; preserved (not re-stamped) on idempotent repeat. |

### State transitions (revocation)

```
active   ──revoke──▶ revoked      (FR-001, FR-002; sets revoked_at)
expired  ──revoke──▶ revoked      (allowed; revoking an expired session is valid)
revoked  ──revoke──▶ revoked      (FR-007 idempotent; revoked_at preserved, success)
(absent) ──revoke──▶ ErrNotFound  (FR-006; no state change, no audit event)
```

Validation rules (existing `Session.Validate`) are unchanged; revocation does not create
sessions, so the constructor validation path is not exercised.

**Invariants enforced by this feature**:
- Revoking session *S* MUST NOT modify any session *S′ ≠ S*, including siblings sharing `ClientID` (FR-002).
- After a successful revoke, `Status == revoked` and a later `Validate` of that session's token fails with reason `session revoked` (FR-003) — already enforced by `evaluateSession`/`evaluateCacheEntry`.

---

## Entity: Audit Event (existing — reused)

Source: `internal/session/domain/service.go` (`domain.AuditEvent`) → `pkg/audit.Event`
via `service/audit_emitter.go`.

For a per-session revocation, the emitted event MUST have:

| Field | Value | Requirement |
|-------|-------|-------------|
| `Action` | `"session.revoke"` | Matches existing revoke action (FR-004). |
| `TargetType` | `"session"` | FR-004, US2-AC3, SC-002. |
| `TargetID` | revoked session's `ID` (string) | FR-004, US2-AC3. |
| `ActorType` | `"operator"` when operator identity present; else `"system"` | FR-005, US2-AC1/AC2. |
| `ActorID` | operator id/email when present; else `"system"` | FR-005, SC-003. |
| `Result.Status` | `"success"` on revoke (fresh or idempotent) | SC-002, SC-004. |
| `Metadata["client_id"]` | revoked session's `ClientID` | Traceability (consistent with `RevokeByClient`). |
| `Metadata["idempotent"]` | `"true"` when the session was already revoked | Optional diagnostic; distinguishes repeat from first revoke. |

**Emission rules**:
- Exactly **one** event per revoke call that targets an existing session (SC-002).
- **No** event when the target session does not exist (FR-006 edge case) or the id is malformed (FR-008).
- Emission failures are recorded (metric + error log) and never silently mask the operation outcome (FR-009, Principle V).

---

## Value Object: OperatorIdentity (new — in-memory only)

Source (new): `internal/session/domain/` (e.g. `operator.go`). Carried on
`context.Context`; never persisted.

| Field | Type | Notes |
|-------|------|-------|
| `ID` | `string` | Operator name/email when present; `"system"` default. |
| `Type` | `string` | `"operator"` when an operator is attributed; `"system"` default. |

Accessors:
- `WithOperator(ctx context.Context, op OperatorIdentity) context.Context`
- `OperatorFromContext(ctx context.Context) OperatorIdentity` — returns `{ID:"system", Type:"system"}` when none is set.

**Population**: the transport layer (an `OperatorIdentity` middleware reading the
incoming request, e.g. the provisional header `X-Operator-Identity`) sets it; authenticated
population is owned by feature #32 (`019-operator-identity`), and the provisional header
name will align with #32 when it lands. Default-to-system guarantees FR-005 holds even
before #32 lands.

---

## Interfaces touched (contracts, not data)

| Interface | Change |
|-----------|--------|
| `domain.SessionService` | + `Revoke(ctx, sessionID uuid.UUID) (*Session, error)` |
| `domain.SessionRepository` | + `RevokeByID(ctx, id uuid.UUID) (*Session, error)` |
| `domain.SessionCache` | **No change in MVP** — `Revoke` reuses the existing `InvalidateByClient(clientID)` for post-revoke eviction (research Decision 4). |

> **Deferred (out of scope for MVP)**: a dedicated per-session eviction method
> (`SessionCache.InvalidateBySession(sessionID uuid.UUID)`) is intentionally **not** added
> in this feature. The MVP reuses `InvalidateByClient` (already implemented and
> race-tested); a per-session reverse index is deferred under YAGNI (research Decision 4)
> until cache churn is a measured problem. There is **no `SessionCache` interface change**
> in the MVP.

No PostgreSQL migration is required; `status` and `revoked_at` already exist on
`sessions`.
