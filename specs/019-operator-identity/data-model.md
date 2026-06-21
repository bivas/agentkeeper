# Data Model: Operator-Identity Consumption & Actor Attribution

**Feature**: `019-operator-identity` | **Date**: 2026-06-21

This feature introduces **no persistent schema**. All entities below are
in-memory, request-scoped values that flow transport → service → audit emitter.
The persisted artifact is the existing audit JSONL record (unchanged shape;
`actor.name` field already exists in `pkg/audit`).

---

## Entity: Operator Identity (NEW — `pkg/operator.Identity`)

The acting human operator's identity, extracted from request headers and carried
in the request context for the lifetime of the request.

| Field | Type | Source | Rules |
|---|---|---|---|
| `Name` | `string` | configured name header (default `X-Agentkeeper-Operator-Name`) | trimmed; blank/whitespace ⇒ treated as absent |
| `Email` | `string` | configured email header (default `X-Agentkeeper-Operator-Email`) | trimmed; blank/whitespace ⇒ treated as absent |

**Presence**: an `Identity` is "present" when at least one of `Name`/`Email` is
non-blank after trimming. A fully-blank/absent identity yields system
attribution.

**Hardening** (R5): each raw header value must be printable ASCII
(`0x20..0x7E`) and ≤ 128 bytes; a value failing this is treated as absent.

**Context carrier**:

- `WithIdentity(ctx, Identity) context.Context` — stores under an unexported key.
- `FromContext(ctx) (Identity, bool)` — retrieves; `false` when none stored.

**Behavior — `Attribution() (actorType, actorID, actorName string)`**:

| Input state | actorType | actorID | actorName |
|---|---|---|---|
| Name + Email present | `operator` | Name | Name |
| Name only | `operator` | Name | Name |
| Email only | `operator` | Email | `""` |
| both blank / absent | `system` | `system` | `""` |

`actorType` constants are reused from `pkg/audit` (`ActorTypeOperator`,
`ActorTypeSystem`) — no new enum.

---

## Entity: Audit Command (`AuditEvent`) — MODIFIED (both services)

The internal command each service builds when emitting an event. Both
`internal/admin/domain/service.go` and `internal/session/domain/service.go`
define an identically-shaped `AuditEvent`. This feature adds **one field**.

| Field | Type | Status | Notes |
|---|---|---|---|
| `Action` | `string` | existing | e.g. `client.create`, `session.revoke` |
| `ActorID` | `string` | existing | now set from `Attribution()` for operator-attributable actions |
| `ActorType` | `string` | existing | now set from `Attribution()` (was hardcoded) |
| **`ActorName`** | `string` | **NEW** | operator name when present; empty for system |
| `TargetID` | `string` | existing | unchanged |
| `TargetType` | `string` | existing | unchanged |
| `Result` | `string` | existing | unchanged |
| `Metadata` | `map[string]string` | existing | now also carries `assigned_by` / `created_by` provenance (R6) |

---

## Entity: Audit Actor (`pkg/audit.Actor`) — UNCHANGED

Already supports everything required (FR-009). Shown for traceability only.

```text
Actor { ID string; Type string; Name string (omitempty); Roles []string }
ActorTypeOperator = "operator"
ActorTypeSystem   = "system"
```

The emitter maps the command into this model:

```text
audit.Actor{ ID: evt.ActorID, Type: evt.ActorType, Name: evt.ActorName }
```

(The `Name` mapping is the new line; `ID`/`Type` mapping already exists.)

---

## Entity: Operator Config (NEW — `cmd/*/config.go` `OperatorConfig`)

Per-service config block making header names overridable (FR-002). Keyed
`operator` to match the `pkg/operator` package and the `X-Agentkeeper-Operator-*`
headers (single canonical name — see spec Clarifications 2026-06-21).

| Field | mapstructure | Env | Default |
|---|---|---|---|
| `NameHeader` | `name_header` | `AGENTKEEPER_OPERATOR_NAME_HEADER` | `X-Agentkeeper-Operator-Name` |
| `EmailHeader` | `email_header` | `AGENTKEEPER_OPERATOR_EMAIL_HEADER` | `X-Agentkeeper-Operator-Email` |

Added to each service's top-level `AppConfig` as `Operator OperatorConfig
\`mapstructure:"operator"\``.

---

## Data Flow

```text
HTTP request
  │  headers: X-Agentkeeper-Operator-Name / -Email (config-overridable)
  ▼
OperatorIdentity middleware (transport)            ── extract + trim + harden
  │  ctx = operator.WithIdentity(ctx, Identity{Name,Email})
  ▼
handler → service method(ctx, …)                   ── ctx forwarded (already true)
  │  actorType, actorID, actorName := operator.FromContext(ctx).Attribution()
  ▼
domain.AuditEvent{ ActorType, ActorID, ActorName, … }
  ▼
auditEmitter.Emit → audit.Event{ Actor{ID,Type,Name} }   ── append-only JSONL
```

## State Transitions

None. Operator identity is immutable for the duration of a request and is never
persisted independently of the audit record.

## Validation Rules Summary

| Rule | Enforced in |
|---|---|
| Blank/whitespace header ⇒ absent ⇒ system | `pkg/operator` (trim + presence) |
| Non-printable / >128B header ⇒ absent | middleware guard (R5) |
| `actorType ∈ {operator, system}` | `Attribution()` only emits these two |
| `actor.name` empty for system | `Attribution()` returns `""` for system |
| `actor.id` never empty | `Attribution()` returns `system` or name/email |
