# Phase 1 Data Model: HTML Design-Reference Prototype

**Feature**: `021-html-prototype` | **Date**: 2026-06-21

This "data model" describes the **mock-data shapes** the prototype renders, not a database. All shapes are defined in `web/dashboard/data.js` and exposed read-only as `window.AK_DATA`. Pages consume these; simulated mutations (revoke/delete/export) live in component state only and never persist (research D3).

## Top-level container: `window.AK_DATA`

| Key | Type | Used by (page) |
|---|---|---|
| `ROLES` | `Role[]` | roles, clients, secrets |
| `CLIENTS` | `Client[]` | clients, sessions, overview, sidebar |
| `PROVIDERS` | `Provider[]` | provider, secrets, overview |
| `ENVIRONMENTS` | `Environment[]` | environments, sidebar |
| `PATH_RULES` | `{ [clientId]: PathRule[] }` | clients (credentials/access sub-section) |
| `SESSIONS` | `{ [clientId]: Session[] }` | sessions, clients, overview, sidebar |
| `API_KEYS` | `{ [clientId]: ApiKey[] }` | clients (credentials sub-section) |
| `SECRETS` | `Secret[]` | secrets, overview |
| `AUDIT` | `AuditEvent[]` | audit, sessions/clients drill-down |
| `trailFor(client)` | `(Client) => AuditTrailEntry[]` | clients (per-client recent activity) |

## Entities

### Role
| Field | Type | Notes |
|---|---|---|
| `id` | string (uuid) | deterministic seeded uuid |
| `name` | string | e.g. `admin`, `reader`, `payments-svc` |
| `description` | string | |
| `created` | string (date) | |
| `builtin` | boolean | built-in vs. custom role |
| `scope` | `"*"` \| string[] | `*` = all envs, else list of env ids |

### Client
| Field | Type | Notes |
|---|---|---|
| `id` | string (uuid) | key into `SESSIONS`, `API_KEYS`, `PATH_RULES` |
| `displayName` | string | also the **typed-confirm expected value** for delete (research D7) |
| `status` | `"active"` \| `"suspended"` \| `"deleted"` | drives badge + allowed actions |
| `roles` | string[] | role names |
| `sessions` | number | display count (authoritative live list is `SESSIONS[id]`) |
| `apiKeys` | number | display count (authoritative list is `API_KEYS[id]`) |
| `lastSeen` | string | humanized relative time |
| `created` | string (date) | |
| `env` | string | environment id or `"—"` |

### Provider
| Field | Type | Notes |
|---|---|---|
| `id` | string | e.g. `openbao-prod` |
| `type` | `"openbao"` \| `"file"` | |
| `name` | string | |
| `health` | `"ok"` \| `"warn"` \| (error) | drives `SystemHealth` + badge |
| `address` | string | |
| `kvMount`, `kvVersion`, `pathPrefix`, `authMethod`, `namespace` | string | OpenBao config display |
| `secrets` | number | count |
| `active` | boolean | |

### Environment
| Field | Type | Notes |
|---|---|---|
| `id` | string | `prod` / `stg` / `dev` |
| `name` | string | |
| `description` | string | |
| `color` | `"danger"` \| `"warn"` \| `"info"` | badge styling |
| `providers` | string[] | provider ids |
| `createdAt` | string (date) | |

### PathRule  (`PATH_RULES[clientId][]`)
| Field | Type | Notes |
|---|---|---|
| `pattern` | string | e.g. `payments/*` |
| `type` | `"prefix_wildcard"` \| `"exact"` | |
| `grantedBy` | string (email) | |
| `grantedAt` | string (date) | |

### Session  (`SESSIONS[clientId][]`)
| Field | Type | Notes |
|---|---|---|
| `id` | string (uuid) | drawer target + per-session revoke target |
| `tokenHash` | string | **masked** (e.g. `9f4e2…7b3a`) — security-UX display |
| `apiKeyPrefix` | string | links a session to an `ApiKey.prefix` |
| `createdAt`, `expiresAt`, `lastActivity` | string | humanized |
| `source` | string | e.g. `MCP / pod-broker-7d8c4` |
| `status` | `"active"` \| `"expired"` \| `"revoked"` | grouping + revoke eligibility |

### ApiKey  (`API_KEYS[clientId][]`)
| Field | Type | Notes |
|---|---|---|
| `id` | string (uuid) | |
| `prefix` | string | e.g. `agk_live_8N2P` (joins to `Session.apiKeyPrefix`) |
| `createdAt`, `lastUsed` | string | |
| `createdBy` | string (email) | |
| `status` | `"active"` \| `"revoked"` | |

### Secret  (`SECRETS[]`)
| Field | Type | Notes |
|---|---|---|
| `path` | string | e.g. `payments/stripe-secret` |
| `provider` | string | provider id |
| `updatedAt`, `rotated` | string | |
| `version` | number | |
| `allow` | `{ [roleName]: boolean }` | per-role access matrix |

### AuditEvent  (`AUDIT[]`)
| Field | Type | Notes |
|---|---|---|
| `t` | string (HH:MM:SS) | event time |
| `actor` | `{ name, type, role }` | `type` ∈ `agent`/`client`/`operator` |
| `action` | string | e.g. `secret.read`, `session.create`, `operator.client.create` |
| `target` | string | resource acted on |
| `result` | `"success"` \| `"denied"` \| `"error"` | drives row styling + export |
| `source` | string | emitting service (`secret-broker`, `session-manager`, `client-admin`) |
| `cid` | string | **correlation id** — key for Group-by-correlation (§3) |
| `reason` | string (optional) | present on `denied`/`error` |

### AuditTrailEntry  (`trailFor(client)[]`)
| Field | Type | Notes |
|---|---|---|
| `t` | string | |
| `action` | string | |
| `target` | string | |
| `result` | string | |

## Derived / simulated (component-state only — not in `AK_DATA`)

| Concept | Where | Notes |
|---|---|---|
| Selected session / open drawer | sessions.jsx, audit.jsx | local `useState`; closing returns to list (no dead-end, FR-002) |
| Simulated revoke result | sessions.jsx, clients.jsx | flips a row to `revoked` in local state; not persisted |
| Typed-confirm input + match | clients.jsx | `input === Client.displayName` (or sentinel) gates the button (FR-007/SC-003) |
| "I have saved this key" gate | clients.jsx | boolean checkbox unblocking key acknowledgement (FR-004) |
| Live-tail buffer + on/off + auto-off deadline | audit.jsx | synthetic rows prepended on interval; off after ~10 min (FR-006/SC-004) |
| Group-by-correlation grouping | audit.jsx | groups `AUDIT` rows by `cid` |
| Saved views | audit.jsx | named filter presets in local state (FR-006) |
| Export blob (CSV/JSONL) | audit.jsx | serialized from filtered rows, downloaded via `Blob` (FR-006/SC-005) |
| Polling selector | sessions.jsx | UI control selecting a refresh cadence for the grouped view (FR-005) |

## Relationships

```text
Client ──(id)──┬──> SESSIONS[id]   : Session[]   (1 client : N sessions, grouped by status)
               ├──> API_KEYS[id]   : ApiKey[]    (1 client : N api keys)
               └──> PATH_RULES[id] : PathRule[]  (1 client : N path rules)

Session.apiKeyPrefix ──> ApiKey.prefix          (session attributed to a key)
Client.roles[name]   ──> Role.name              (client granted roles)
Secret.allow[roleName] ──> Role.name            (per-role access matrix)
Secret.provider      ──> Provider.id
Provider.id          ──> Environment.providers[]
AuditEvent.cid       ──> AuditEvent.cid         (self-group for correlation drill-down)
AuditEvent.target/actor ──> Session/Client/Secret (drill-down from sessions §2 → audit §3)
```
