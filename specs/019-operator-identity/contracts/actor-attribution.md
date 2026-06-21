# Contract: Request-Context → Audit-Actor Attribution

**Feature**: `019-operator-identity` | **Applies to**: `client-admin`, `session-manager`

This contract defines how the operator identity in the request context is
mapped onto the audit event's `actor` for every emit site, and is the
authoritative companion to the **Attribution Scope** table in `plan.md`.

## Attribution Function (`pkg/operator`)

```text
Attribution() (actorType, actorID, actorName string)
```

| Request-context state | actor.type | actor.id | actor.name |
|---|---|---|---|
| operator name present (± email) | `operator` | name | name |
| operator email present, no name | `operator` | email | `""` |
| no operator identity / all blank | `system` | `system` | `""` |

Invariants:

- `actor.type ∈ {"operator", "system"}` for all converted sites.
- `actor.id` is never empty.
- `actor.name` is non-empty **iff** an operator name was present.

## Per-Action Mapping

### client-admin (`internal/admin/service/client_service.go`)

All six mutating methods derive `actor.*` from `operator.FromContext(ctx).Attribution()`:

| Action | Before | After |
|---|---|---|
| `client.create` | type=`system`, id=`system` | context-derived |
| `client.delete` | type=`system`, id=`system` | context-derived |
| `client.role.assign` | type=`operator`, id=`assignedBy` | context-derived; `assigned_by` → metadata |
| `client.role.revoke` | type=`system`, id=`system` | context-derived |
| `client.path.grant` | type=`operator`, id=`createdBy` | context-derived; `created_by` → metadata |
| `client.path.revoke` | type=`system`, id=`system` | context-derived |

`actor.name` is set from `Attribution()` on all six (empty when system).

### session-manager (`internal/session/service/`)

| Action (file) | Before | After |
|---|---|---|
| `session.revoke` (`session_service.go:523` RevokeByClient) | type=`operator`, id=`operator` | context-derived |
| `apikey.created` (`apikey_service.go:140`) | type=`system` | context-derived |
| `apikey.revoked` (`apikey_service.go:208`) | type=`system` | context-derived |

### Unchanged (NOT operator-attributable)

| Action | actor.type | Why unchanged |
|---|---|---|
| `session.create` / `session.refresh` / `session.validate` denials | `client` | genuine client-driven actions |
| `mcp.identity.*` (`apikey_service.go:315` Resolve) | `system` | broker/automated, no operator request |
| `session.expire` (SweepExpired) | `system` | background sweep, no request context |

## Emitter Mapping (both services)

`internal/{admin,session}/service/audit_emitter.go`:

```text
audit.Event{
  Actor: audit.Actor{
    ID:   evt.ActorID,
    Type: evt.ActorType,
    Name: evt.ActorName,   // NEW LINE — was never mapped before
  },
  ...
}
```

## Acceptance Mapping

| Spec criterion | Verified by |
|---|---|
| AC-01 / SC-003 (paired events carry matching `actor.name`) | both services use the same `Attribution()`; system test reads `actor.name` from each service's JSONL |
| SC-001 (operator present → operator + name) | US1 system test + per-method unit tests |
| SC-002 (no operator → system) | US2 system test + unit tests |
| SC-004 (no hardcoded type contradicting context) | Attribution Scope table converts every operator-attributable literal |
