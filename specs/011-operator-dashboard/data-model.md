# Data Model: Operator Dashboard

**Branch**: `011-operator-dashboard` | **Date**: 2026-05-06 | **Plan**: `plan.md`

This feature introduces **no new persistent stores and no new tables or columns**. It adds:

- One **server-side type set** (Go) inside `internal/dashboard/` describing the in-memory request/response shapes and the operator-intent audit event.
- One **client-side type set** (TypeScript) inside `web/dashboard/src/types/` describing the API contracts the SPA consumes.
- One **browser-local storage schema** for the saved-view feature.
- A small set of **additive composite indexes** required to make the new list endpoints (FR-120, FR-121) cursor-stable; these land via the existing `golang-migrate` toolchain in each service's `migrations/` directory.

The persistent stores `client-admin.clients`, `session-manager.sessions`, `client-auditor` JSONL partitions retain their existing column shapes. Net schema delta:

| Surface | Tables | Columns | Indexes | Migration file |
|---------|-------:|--------:|--------:|----------------|
| `client-admin` (Postgres) | 0 | 0 | +1 (`idx_clients_created_at_id` composite — `(created_at DESC, id DESC)`, FR-120) | `internal/admin/postgres/migrations/002_clients_list_indexes.{up,down}.sql` |
| `session-manager` (Postgres) | 0 | 0 | +2 (`idx_sessions_client_created_id` — `(client_id, created_at DESC, id DESC)` for the `client_created` order; `idx_sessions_created_id` — `(created_at DESC, id DESC)` for the `created_desc` order, FR-121) | `internal/session/postgres/migrations/003_sessions_list_indexes.{up,down}.sql` |
| `client-auditor` (filesystem) | n/a | n/a | n/a — file-scan engine + JSONL partitions, no DB | none |
| `dashboard-api` | 0 | 0 | 0 | none — BFF is stateless |

All migrations are **up-only safe** (drops are no-ops on rollback because the new composites are strictly additive over the existing single-column indexes). See `contracts/client-admin-additions.md` §1.5 / §5 and `contracts/session-manager-additions.md` §1.6 / §6 for the per-service rationale.

---

## 1. Server-side types (Go)

### 1.1 `internal/dashboard/identity` — Operator identity

```go
package identity

// Operator is the per-request operator identity.
// Lives in context.Context under a private key (operatorContextKey{}).
// Read in any handler via FromContext(ctx).
type Operator struct {
    Name  string  // X-Forwarded-User (required, non-empty)
    Email string  // X-Forwarded-Email (optional)
}

// Source identifies how the Operator was extracted (for startup logging).
type Source int

const (
    SourceHeader     Source = iota // production: configured X-Forwarded-* headers
    SourceDevFlag                  // dev: --dev-operator flag
)
```

**Invariants**:

- `Operator.Name` is REQUIRED non-empty when present in context.
- An absent Operator in context means the middleware rejected the request (401) — handlers downstream of the middleware never see an absent Operator.
- `Email` is best-effort attribution; downstream attribution falls back to `Name` if `Email` is empty.

### 1.2 `internal/dashboard/operatorintent` — Operator-intent event

```go
package operatorintent

// Intent is the high-level shape the BFF service-layer
// passes to the emitter. The emitter wraps it in pkg/audit.Event.
type Intent struct {
    Action       string         // "operator.<verb>" — see Catalogue below
    TargetType   string         // mirrors pkg/audit.Target.Type
    TargetID     string         // mirrors pkg/audit.Target.ID
    TargetName   string         // mirrors pkg/audit.Target.Name (optional)
    ResultStatus string         // "success" | "error" | "denied"
    ResultReason string         // optional, free-form (truncated to 256B)
    Metadata     map[string]any // FR-108 redaction-discipline-checked
}

// Emitter wraps pkg/audit.Auditor for the BFF layer.
type Emitter interface {
    Emit(ctx context.Context, intent Intent)
}
```

**Action catalogue** (FR-102 namespace `operator.<verb>`):

| Action | Target | UI surface |
|--------|--------|-----------|
| `operator.client.create` | `target.type=client` | Users tab — Register Client modal |
| `operator.client.delete` | `target.type=client` | Users tab — Delete Client modal |
| `operator.role.assign` | `target.type=client` (with `metadata.role_id`) | Users tab — Roles section |
| `operator.role.revoke` | `target.type=client` (with `metadata.role_id`) | Users tab |
| `operator.pathrule.grant` | `target.type=client` (with `metadata.path_rule_id`) | Users tab |
| `operator.pathrule.revoke` | `target.type=client` (with `metadata.path_rule_id`) | Users tab |
| `operator.apikey.create` | `target.type=client` (with `metadata.api_key_id`, `metadata.api_key_prefix`) | Users tab — Create API Key modal |
| `operator.apikey.revoke` | `target.type=api_key` (`target.id=<api_key_id>`) | Users tab |
| `operator.credential.create` | `target.type=client` (with `metadata.credential_id`) | Users tab — Create Credential modal |
| `operator.credential.revoke` | `target.type=credential` (`target.id=<credential_id>`) | Users tab |
| `operator.session.revoke` | `target.type=session` (`target.id=<session_id>`) | Sessions tab |
| `operator.sessions.revoke_all` | `target.type=client` (with `metadata.revoked_count`) | Sessions tab — Revoke-all-for-client |
| `operator.audit.export` | `target.type=audit_query` (with `metadata.format`, `metadata.filter_summary`) | Audit tab — Export button |

**Metadata schema (per action)** — all fields below are **non-secret**.

| Field | Used in actions | Type | Constraints |
|-------|-----------------|------|-------------|
| `role_id` | `operator.role.{assign,revoke}` | string (UUID) | non-empty |
| `path_rule_id` | `operator.pathrule.{grant,revoke}` | string (UUID) | non-empty |
| `api_key_id` | `operator.apikey.{create,revoke}` | string (UUID) | non-empty |
| `api_key_prefix` | `operator.apikey.create` | string | first 8 chars of the raw key (FR-108-allowed display prefix; not the secret) |
| `credential_id` | `operator.credential.{create,revoke}` | string (UUID) | non-empty |
| `session_id` | `operator.session.revoke` | string (UUID) | non-empty |
| `revoked_count` | `operator.sessions.revoke_all` | int | ≥1 |
| `format` | `operator.audit.export` | string | one of `csv` `jsonl` |
| `filter_summary` | `operator.audit.export` | string | redacted, ≤512B summary string |
| `correlation_id` | (all) | string | the BFF request_id (FR-101) — also stored in `pkg/audit.Event.CorrelationID` |

**Forbidden metadata fields (FR-108)**:

| Forbidden | Allowed alternative |
|-----------|---------------------|
| Raw API-key string | `api_key_id` (UUID) + `api_key_prefix` (first 8 chars) |
| Credential password / secret | `credential_id` (UUID) only |
| Bearer token | not emitted at all |

A unit test at `internal/dashboard/operatorintent/redaction_test.go` MUST round-trip every `Action` value through the emitter with a fixture metadata map and assert that no value matches the regex `^[A-Za-z0-9_-]{20,}$` (i.e. no opaque secret-shaped string in metadata) when the field name is not in the allow-list above. (Catching test for FR-108 / FR-152.)

### 1.3 `internal/dashboard/downstream` — Backend client types

```go
package downstream

// ClientAdmin proxies client-admin's HTTP API.
type ClientAdmin interface {
    ListClients(ctx context.Context, filter ClientListFilter) (ClientList, error)
    GetClient(ctx context.Context, id string) (Client, error)
    CreateClient(ctx context.Context, req CreateClient) (Client, error)
    DeleteClient(ctx context.Context, id string) error
    AssignRole(ctx context.Context, clientID, roleID string) error
    RevokeRole(ctx context.Context, clientID, roleID string) error
    GrantPathRule(ctx context.Context, clientID string, req GrantPathRule) (PathRule, error)
    RevokePathRule(ctx context.Context, clientID, ruleID string) error
}

// SessionManager proxies session-manager's HTTP API.
type SessionManager interface {
    ListSessions(ctx context.Context, filter SessionListFilter) (SessionList, error)
    RevokeSession(ctx context.Context, id string) error
    RevokeSessionsForClient(ctx context.Context, clientID string) (revokedCount int, err error)
    CreateAPIKey(ctx context.Context, req CreateAPIKey) (CreatedAPIKey, error)
    RevokeAPIKey(ctx context.Context, id string) error
    CreateCredential(ctx context.Context, req CreateCredential) (CreatedCredential, error)
    RevokeCredential(ctx context.Context, id string) error
}

// ClientAuditor proxies client-auditor's HTTP API.
type ClientAuditor interface {
    Query(ctx context.Context, filter EventFilter) (EventPage, error)
    Export(ctx context.Context, filter EventFilter, format ExportFormat) (io.ReadCloser, error)
}
```

**Constraints / invariants**:

- All methods take `context.Context` first (Go convention).
- Every method propagates the `Operator` and the request-id from `ctx` via the `headers.Stamp(req, ctx)` helper before sending.
- `Create*` methods that return secret-material (`CreatedAPIKey`, `CreatedCredential`) carry the secret string ONLY in the response struct — they MUST NOT log it, MUST NOT span-attribute it, MUST NOT pass it to the operator-intent emitter.
- The `CreatedAPIKey.RawKey` field is consumed exactly once by the SPA-bound transport handler that returns the one-time-display response, and is dropped from the goroutine local frame on return.

### 1.4 `internal/dashboard/transport/http` — Public BFF API DTOs

These mirror what the SPA's TypeScript types reference (§2). Per FR-024 the BFF's responses preserve the upstream response shapes; the BFF's job is to forward + augment, not to remap. The few transport-layer DTOs that exist are for:

- The "create one-time secret" responses (one-time-display contract for both `/api/users/{id}/api-keys` and `/api/users/{id}/credentials`):

  ```go
  type CreatedAPIKeyResponse struct {
      ID        string    `json:"id"`
      ClientID  string    `json:"client_id"`
      Prefix    string    `json:"prefix"`     // safe to display & log (8 chars)
      RawKey    string    `json:"raw_key"`    // the one-time secret
      CreatedAt time.Time `json:"created_at"`
  }
  ```

- The "operator profile" lite endpoint (`GET /api/me`) used by the SPA header:

  ```go
  type MeResponse struct {
      Name  string `json:"name"`
      Email string `json:"email,omitempty"`
  }
  ```

---

## 2. Client-side types (TypeScript)

### 2.1 `web/dashboard/src/types/api.ts`

The TypeScript types are the SOURCE OF TRUTH for the SPA's API contracts and are derived directly from `contracts/dashboard-api.md`. They are validated at runtime via Zod schemas in `web/dashboard/src/api/schemas.ts`.

```ts
// Operator
export interface Operator {
  name: string;
  email?: string;
}

// Client lifecycle
export type ClientStatus = "active" | "suspended" | "deleted";

export interface Client {
  id: string;
  display_name: string;
  status: ClientStatus;
  created_at: string;       // RFC3339
  updated_at: string;       // RFC3339
  metadata?: Record<string, unknown>;
}

export interface ClientListResponse {
  items: Client[];
  next_cursor: string;      // empty string means no more pages
}

// Role / Path rule / API key / Credential mirror the existing
// client-admin and session-manager response shapes 1:1.

// Session
export type SessionStatus = "active" | "expired" | "revoked";

export interface Session {
  id: string;
  client_id: string;
  status: SessionStatus;
  created_at: string;
  expires_at: string;
  last_activity_at: string;
  api_key_prefix?: string;
  metadata?: Record<string, unknown>;
}

export interface SessionListResponse {
  items: Session[];
  next_cursor: string;
}

// One-time secret display (the only frontend type that touches raw secrets;
// the value lives only in component-local React state and is dropped on close)
export interface CreatedAPIKey {
  id: string;
  client_id: string;
  prefix: string;
  raw_key: string;
  created_at: string;
}

// Audit Event mirrors pkg/audit.Event (server-canonical) for read-only views
export interface AuditEvent {
  id: string;
  schema_version: number;
  timestamp: string;
  action: string;
  actor: { type: string; id?: string; name?: string };
  target?: { type: string; id?: string; name?: string };
  result: { status: "success" | "error" | "denied"; reason?: string };
  source: { service: string; version?: string; instance?: string };
  correlation_id?: string;
  metadata?: Record<string, unknown>;
}

export interface AuditQueryResponse {
  items: AuditEvent[];
  next_cursor: string;
  query_duration_ms: number;
}
```

### 2.2 Zod schemas (runtime validation)

Every fetch result is parsed by the corresponding Zod schema before the SPA consumes it. On parse failure, the SPA surfaces a Mantine notification with a generic message and logs the raw payload to the browser console (no PII / no tokens).

```ts
export const ClientStatusSchema = z.enum(["active", "suspended", "deleted"]);
export const ClientSchema = z.object({
  id: z.string().uuid(),
  display_name: z.string().min(1),
  status: ClientStatusSchema,
  created_at: z.string().datetime({ offset: true }),
  updated_at: z.string().datetime({ offset: true }),
  metadata: z.record(z.string(), z.unknown()).optional(),
});
// (and so on for the other types)
```

---

## 3. Browser-local storage schema

### 3.1 Saved-view storage

**Storage key** (per FR-087): `agentkeeper.dashboard.savedViews.<operator-name-hash>`. The hash is a SHA-256 hex of the `Operator.Name` string truncated to the first 16 hex chars; the namespacing is per-operator-per-browser.

**Stored value** (JSON):

```json
{
  "version": 1,
  "saved_at": "RFC3339",
  "items": [
    {
      "id": "<uuid v4 generated client-side>",
      "name": "Last 24h critical errors",
      "filters": {
        "time_range": "24h",
        "actor_type": "system",
        "result_status": "error"
      },
      "created_at": "RFC3339"
    }
  ]
}
```

**Invariants**:

- `version` MUST equal `1`. Future bumps are handled by a `parseVersion` shim that returns an empty list on mismatch (graceful degradation; no crash).
- `name` MUST be non-empty and ≤80 chars. Length enforced at the form level.
- `filters` MUST be a valid AuditQueryFilter object (validated via Zod before save).
- The list is capped at 50 saved views per operator (UI-enforced; `localStorage` quota is well within budget).
- Read-on-startup MUST be wrapped in try/catch so a corrupt local storage entry does NOT crash the SPA.

### 3.2 UI preferences

A separate key `agentkeeper.dashboard.prefs.<operator-name-hash>` stores:

```json
{
  "version": 1,
  "sessions_polling_enabled": true,
  "sessions_polling_interval_seconds": 15,
  "audit_live_tail_interval_seconds": 2,
  "audit_live_tail_auto_disable_seconds": 600,
  "default_audit_time_range": "24h",
  "table_density": "comfortable"
}
```

Defaults are taken straight from the spec — Sessions tab polls every
15 s by default with operator-selectable 5/15/30/60/manual options
(FR-053); Audit live tail polls every 2 s and auto-disables after 10
minutes (FR-079, FR-082). The two polling modes are independently
configured in this prefs blob; there is no shared `live_polling_*`
field. Same versioning shim and try/catch posture.

---

## 4. State transitions

The dashboard does NOT introduce new server-side state machines. The two state machines it interacts with are:

### 4.1 Client status (existing in `client-admin`)

```
[active] --suspend?--> [suspended]
[active] --delete--> [deleted]
[suspended] --reactivate?--> [active]    (out of scope for this dashboard)
[suspended] --delete--> [deleted]
```

**Dashboard surface**: filter on `status`; delete via Users-tab Delete modal (typed confirmation per FR-040).

### 4.2 Session status (existing in `session-manager`)

```
[active] --time-up--> [expired]
[active] --explicit revoke--> [revoked]
[active] --revoke-all-for-client--> [revoked] (FR-055)
[expired] --(terminal)--> [expired]
[revoked] --(terminal)--> [revoked]
```

**Dashboard surface**: filter on `status`; revoke via Sessions-tab actions.

---

## 5. Audit-event canonical schema

Already defined in `pkg/audit/event.go`. The dashboard does not change it. The only addition is the **operator-intent action namespace** (FR-102) — `pkg/audit/event.go`'s validation does NOT constrain `Action` to a fixed enum (it's a string), so the new `operator.<verb>` values pass existing validation unchanged.

The `correlation_id` field of `pkg/audit.Event` is the join key that pairs the operator-intent event (BFF-emitted) with the service-primitive event (backend-emitted). `correlation_id` is the BFF's chi `RequestID` for the originating dashboard request.

---

## 6. Volumetrics

| Surface | Cardinality | Bytes / record (approx.) | Notes |
|---------|-------------|-------------------------|-------|
| `Client` | 100s–1000s (persona A) | <500 B | Existing — no change |
| `Session` | 1000s active at peak | <500 B | Existing — no change |
| `Audit Event` | ≤200,000 / day | ~600 B | Existing — no change |
| Operator-intent events | One per operator mutation | ~500 B | Adds ~5–10% to daily audit volume (operator clicks ≪ system events) |
| Saved views | ≤50 per operator | ~400 B each | Browser-local only |

Total annual disk pressure on `client-auditor` from operator-intent events: **negligible** (well under the 10 GB FR-141 default).

---

## 7. Constitution alignment

- **Principle II (Simple Design)** — no new persistent stores, no new tables, no new columns. The schema delta is bounded to the **smallest cursor-stability set required by FR-120 / FR-121**: +1 composite index on `client_admin.clients(created_at DESC, id DESC)` and +2 composite indexes on `session-manager.sessions` (`(client_id, created_at DESC, id DESC)` for the `client_created` order; `(created_at DESC, id DESC)` for the `created_desc` order). Each index lands via the existing `golang-migrate` toolchain; drops are no-ops on rollback because the additions are strictly additive over existing single-column indexes (see `contracts/client-admin-additions.md` §1.5 and `contracts/session-manager-additions.md` §1.6 for the per-service rationale and the §0 schema-delta table for the migration files). Reuse existing types and add the smallest set of new types required.
- **Principle III (Explicit Layer Boundaries)** — three clean type sets: server-side Go, client-side TS, browser-local. The Go types are bounded by `internal/dashboard/`. The TS types are bounded by `web/dashboard/src/types/`. There is no leakage across layers.
- **Principle IV (Interface-Driven)** — `ClientAdmin`, `SessionManager`, `ClientAuditor`, `Emitter`, `OperatorExtractor` all are interfaces; concrete implementations are unit-test-replaceable.
- **Principle V (Security)** — operator-intent metadata is FR-108-allowlisted with a redaction unit test at the type boundary.
