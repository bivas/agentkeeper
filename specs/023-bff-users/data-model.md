# Phase 1 Data Model: Operator Dashboard BFF — Users Endpoints

**Feature**: `023-bff-users` | **Date**: 2026-06-22 | **Spec**: [spec.md](./spec.md)

The BFF **stores no data**. The "entities" here are (a) the request/response
DTOs the BFF exposes to the dashboard, (b) the in-memory composite the BFF
assembles from downstream reads, and (c) the operator-intent audit event the BFF
emits. All persistence stays in `client-admin` and `session-manager`. Field
shapes reuse the downstream representations verified in
`internal/admin/transport/http/handler.go` and
`internal/session/transport/http/{handler,apikey_handler,session_list_handler}.go`.

See [contracts/](./contracts/) for the wire-level HTTP and downstream-call
contracts; this file is the conceptual model + validation + lifecycle.

---

## 1. Exposed entities (BFF ⇄ dashboard)

### 1.1 ClientSummary (list item — US1)

Lean projection for the Users list.

| Field | Type | Notes |
|---|---|---|
| `id` | string (UUID) | from client-admin |
| `displayName` | string | |
| `status` | enum `active`\|`suspended`\|`deleted` | |
| `createdAt` | RFC3339 | |
| `updatedAt` | RFC3339 | |

**Source**: `GET {client-admin}/v1/clients` (`clientProfileResponse[]`). The BFF
projects each profile down to the summary fields for the list (roles/path-rules
are omitted from the list to keep payloads small; they appear in the detail).

> Decision: the list returns the **lean summary**, not the full profile. This is a
> BFF presentation choice and does not change the downstream call.

### 1.2 ClientDetail (composite — US2)

The aggregated hub view (FR-003, SC-005). Assembled in `internal/bff/service`.

| Field | Type | Source |
|---|---|---|
| `client` | `ClientCore` (id, displayName, status, metadata, createdAt, updatedAt, deletedAt?) | client-admin profile |
| `roles` | `RoleRef[]` (id, name, createdAt) | client-admin profile `roles` |
| `pathRules` | `PathRule[]` (id, clientId, pattern, patternType, effect, createdAt) | client-admin profile `pathRules` |
| `apiKeys` | `ApiKeySummary[]` (id, clientId, keyPrefix, status, createdAt, expiresAt?, lastValidatedAt?) | session-manager `GET /v1/api-keys?client_id=` |
| `activeSessionCount` | int (≥0) | derived by summing active sessions across consecutive **≤7-day `created_at` windows** (mandatory `start`/`end`, 7-day cap) back to the lookback horizon, paging each window (research R8) |
| `activeSessionCountCapped` | bool | `true` when a per-window page cap was hit **or** the oldest (horizon) window still returned active rows — i.e. the count is a lower bound (research R8) |

**Invariants**:
- All five parts present on success (SC-005); on any sub-fetch failure the whole
  detail fails (research R6) — never a partial object.
- Empty collections + `activeSessionCount = 0` are valid success (US2 AS-2).
- `apiKeys[*]` NEVER contains a raw key (only `keyPrefix`).

### 1.3 Secret-bearing creation responses (US5)

#### ApiKeyCreated — returned **once** by `POST .../api-keys`

| Field | Type | Notes |
|---|---|---|
| `id` | string (UUID) | key id |
| `clientId` | string (UUID) | |
| `key` | string | **raw key — returned exactly once, never logged/traced/audited** (FR-009/013) |
| `keyPrefix` | string | non-secret identifier |
| `status` | string | |
| `createdAt` | RFC3339 | |
| `expiresAt` | RFC3339? | optional |

#### CredentialCreated — returned **once** by `POST .../credentials`

| Field | Type | Notes |
|---|---|---|
| `credentialId` | string (UUID) | |
| `clientId` | string (UUID) | |
| `secret` | string | **raw secret — returned exactly once, never logged/traced/audited** (FR-009/013) |
| `createdAt` | RFC3339 | |

> The `key` / `secret` fields are pass-through from the downstream response and
> are the **only** place the raw value ever appears. See research R9 for the
> redaction + sanitizer-interaction rules.

### 1.4 Mutation acknowledgements

| Response | Fields | Endpoint |
|---|---|---|
| `ClientCreated` | client core fields | `POST /api/users` |
| `RoleAssignment` | `clientId`, `roleId` | `POST .../roles` |
| (no body, 204) | — | role/path-rule/api-key revoke, client delete |
| `PathRuleCreated` | path-rule fields | `POST .../path-rules` |
| `SessionsRevoked` | `clientId`, `revokedCount` (int ≥0) | `POST .../sessions/revoke-all` |

---

## 2. Operator-Intent Audit Event (BFF-side)

Built on `pkg/audit.Event` (schema `1.0`) and emitted via the foundation's
operator-intent emitter for **every mutating action** (FR-010/011).

| `audit.Event` field | Value |
|---|---|
| `SchemaVersion` | `"1.0"` |
| `Action` | action verb (see §2.1) |
| `Actor` | from `operator.Identity.Attribution()` — `Type=operator`, `ID`/`Name` = operator name (else email); `system` fallback when absent |
| `Target` | per action (see §2.1) |
| `Result.Status` | `success` \| `error` \| `denied` (research R4) |
| `Result.Reason` | short, non-secret failure reason when not success |
| `Source.Service` | `"dashboard-api"` |
| `CorrelationID` | trace ID of the request (research R3) |
| `Metadata` | per action, **non-secret only** (see §2.1 + research R9) |

### 2.1 Per-action verbs, targets, metadata

| Action (`Action`) | Target.Type / Target.ID | Metadata (non-secret) |
|---|---|---|
| `client.create` | `client` / new clientId | `{displayName}` |
| `client.delete` | `client` / clientId | — |
| `role.assign` | `client` / clientId | `{role_id}` |
| `role.revoke` | `client` / clientId | `{role_id}` |
| `path_rule.grant` | `client` / clientId | `{path_rule_id?, pattern}` |
| `path_rule.revoke` | `client` / clientId | `{path_rule_id}` |
| `api_key.create` | `api_key` / keyId | `{prefix}` ← **not** `key_prefix` (sanitizer redacts `*key*`) |
| `api_key.revoke` | `api_key` / keyId | — |
| `credential.create` | `client` / clientId | `{credential_id}` |
| `session.revoke_all` | `client` / clientId | `{revoked_count}` |

**Allowed target types** are constrained by `pkg/audit` (`client`, `session`,
`role`, `api_key`, `secret`, `provider`). There is no `credential`/`path_rule`
target type, so credential and path-rule actions target the `client`
(`Target.Type=client`) and carry the specific id in metadata. (If a dedicated
`path_rule`/`credential` target type is desired, that is a `pkg/audit` change
tracked separately — out of scope for this slice.)

**Redaction invariants** (research R9, enforced + tested):
- `Metadata` keys never contain `secret`/`token`/`password`/`key` for values we
  need to retain → use `prefix`, `credential_id`, `role_id`, `path_rule_id`,
  `revoked_count`, `displayName`, `pattern`.
- Raw `key`/`secret` values never appear in `Actor.Name`, `Target.Name`,
  `Result.Reason`, or `Metadata`.

### 2.2 Two-event linkage

| Event | Emitted by | `CorrelationID` |
|---|---|---|
| operator-intent (`Source=dashboard-api`) | BFF | trace ID |
| service event (`Source=client-admin`/`session-manager`) | downstream | same trace (propagated context); field-level via forwarded `X-Correlation-Id` if downstream stamps it |

SC-001: both events are correlated under one trace ID. (See research R3 for why
the trace is the durable link given downstream emitters don't yet stamp a
correlation field.)

---

## 3. Validation rules (BFF input)

| Input | Rule | On failure |
|---|---|---|
| `{clientId}`, `{roleId}`, `{ruleId}`, `{keyId}` path params | valid UUID | `400 validation_failed` |
| list `pageSize` | int ≥1; capped at 200 (forwarded to client-admin which also caps) | `400` on non-int/<1 |
| list `status` (repeatable) | each ∈ `active`\|`suspended`\|`deleted` | `400` |
| list `name` | free substring; empty ⇒ no name filter | — |
| list `cursor` / `offset` | mutually exclusive; opaque cursor forwarded as-is | `400` |
| create client `displayName` | non-empty (delegated to client-admin) | downstream `400` surfaced |
| role assign body `roleId` | valid UUID | `400` |
| path-rule grant body `pattern` | non-empty (delegated) | downstream `400` surfaced |
| api-key create `expiresAt` | optional RFC3339 | `400` on bad format |

`assignedBy` / `createdBy` are **not** taken from the client; the BFF sets them
from the operator identity (research R7).

---

## 4. State & lifecycle

The BFF holds **no state** and performs **no transitions** itself; lifecycle
state (client `active`/`suspended`/`deleted`, session `active`/`expired`/
`revoked`, api-key status) is owned downstream. The only BFF-scoped lifecycle is
the per-request flow:

```
parse+validate → resolve operator identity + correlation
   → [read]  fan-out read(s) → compose → respond            (no audit)
   → [write] downstream call → emit operator-intent event   (success|error|denied)
             → respond (success status | upstream-failure status)
```

Reads (`GET /api/users`, `GET /api/users/{clientId}`) emit **no** audit event
(FR-014, SC-006).
