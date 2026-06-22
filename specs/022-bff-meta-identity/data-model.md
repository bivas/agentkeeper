# Phase 1 Data Model: Operator Dashboard BFF — Meta Endpoints & Operator Identity

**Feature**: `022-bff-meta-identity` | **Date**: 2026-06-22

The BFF is **stateless** — it owns no database and persists nothing. The "entities" below are in-memory request-scoped values, wire DTOs, and configuration shapes. The authoritative role data lives in client-admin (read-through). Source for the spec entities: spec §Key Entities.

---

## 1. Operator Identity (request-scoped)

Reuses the existing `pkg/operator.Identity` — **not** redefined by this feature.

```go
// pkg/operator/identity.go (existing)
type Identity struct {
    Name  string
    Email string
}
```

| Field | Type | Source | Validation / rules |
|---|---|---|---|
| `Name` | `string` | inbound `operator.name_header` (default `X-Agentkeeper-Operator-Name`), **or** synthetic `operator.dev.name` | trimmed; ≤128 bytes; printable ASCII `0x20..0x7E`; blank/whitespace ⇒ absent |
| `Email` | `string` | inbound `operator.email_header` (default `X-Agentkeeper-Operator-Email`) | trimmed; ≤128 bytes; printable ASCII; blank ⇒ absent/`""` |

**Sanitization (single-sourced)**: name/email values are sanitized with the **exported** `pkg/httpmw.SanitizeOperatorValue`, promoted from the current unexported `sanitizeOperatorValue` (see `contracts/operator-identity.md` §Sanitization and `tasks.md` T017). The BFF calls that shared function directly rather than re-implementing the rule, so the trim / ≤128-byte / printable-ASCII `0x20..0x7E` logic stays single-sourced with `pkg/httpmw` (feature 019).

**Presence rule**: an identity is *usable* iff `Name != "" || Email != ""` after sanitization (matches `pkg/httpmw`).

**Lifecycle (per request)**:

```text
request in
  │
  ▼
[identity middleware]
  │  read + sanitize name/email headers
  ├─ usable identity present ──────────────► WithIdentity(ctx, {Name,Email})  → handler
  │
  ├─ absent AND operator.dev.enabled=true ─► WithIdentity(ctx, {dev.name,dev.email}) → handler
  │
  └─ absent AND operator.dev.enabled=false ► 401 Unauthorized (short-circuit; no handler, no downstream call)
```

Stored via `operator.WithIdentity(ctx, …)`; read via `operator.FromContext(ctx)`. Not serialized to storage; lives only for the request lifetime.

**Relationships**: consumed by `MeHandler` (→ `/api/me` response) and by the downstream injector (→ outbound headers).

---

## 2. Role Catalog Entry (read-through DTO)

An assignable role as exposed by client-admin. The BFF does not store roles; it mirrors them per request.

| Field | Type | Source (client-admin `GET /v1/roles`) | Notes |
|---|---|---|---|
| `id` | `string` (UUID) | `roles[].id` | opaque identifier for the role-assignment control (AC-02) |
| `name` | `string` | `roles[].name` | lowercase role name |
| `createdAt` | `string` (RFC 3339) | `roles[].createdAt` | passed through unchanged (optional for the dropdown) |

**Validation rules**: none added by the BFF — the catalog is faithfully mirrored (SC-004). The BFF does not invent, filter, reorder, or default entries. If the upstream payload cannot be decoded, the request fails (502) rather than returning a partial set (FR-013).

**Relationships**: produced by the `RoleCatalog` source (upstream admin client) → returned by `RolesHandler`.

---

## 3. Downstream Operator Attribution Headers (outbound)

The agreed identity fields the BFF sets on outgoing backend requests so services attribute audit events to the operator (spec §Key Entities; FR-009/010).

| Header (default name) | Config key | Value |
|---|---|---|
| `X-Agentkeeper-Operator-Name` | `operator.downstream.name_header` | `Identity.Name` (when present) |
| `X-Agentkeeper-Operator-Email` | `operator.downstream.email_header` | `Identity.Email` (when present) |

**Rules**: set only when an identity is present in context; a synthetic (dev) identity is threaded identically to a proxy-supplied one (US5 AC#2). Header names are the canonical 019 constants by default and are configurable independently of the inbound names (research R7). Empty fields are omitted (an empty value is "absent," per the 019 contract).

---

## 4. Configuration shapes (viper `AppConfig`)

Bound under `cmd/dashboard-api/config.go`. Full schema in `contracts/config.md`.

```go
type OperatorConfig struct {
    NameHeader  string              `mapstructure:"name_header"`   // inbound; default X-Agentkeeper-Operator-Name
    EmailHeader string              `mapstructure:"email_header"`  // inbound; default X-Agentkeeper-Operator-Email
    Downstream  DownstreamHeaders   `mapstructure:"downstream"`
    Dev         DevOperatorConfig   `mapstructure:"dev"`
}

type DownstreamHeaders struct {
    NameHeader  string `mapstructure:"name_header"`   // outbound; default X-Agentkeeper-Operator-Name
    EmailHeader string `mapstructure:"email_header"`  // outbound; default X-Agentkeeper-Operator-Email
}

type DevOperatorConfig struct {
    Enabled bool   `mapstructure:"enabled"`  // default false (= production mode)
    Name    string `mapstructure:"name"`     // required (non-blank) when Enabled
    Email   string `mapstructure:"email"`    // optional
}

type UpstreamConfig struct {
    ClientAdmin ServiceEndpoint `mapstructure:"client_admin"`
}

type ServiceEndpoint struct {
    BaseURL string        `mapstructure:"base_url"` // e.g. http://client-admin:8081
    Timeout time.Duration `mapstructure:"timeout"`  // default 5s
}
```

**Config validation (fail-fast at startup)**:

| Rule | Reason |
|---|---|
| `operator.dev.enabled=true` ⇒ `operator.dev.name` non-blank | a blank synthetic name is an unusable identity (FR-005) |
| `upstream.client_admin.base_url` non-blank | `/api/roles` cannot read-through without it (FR-007) |
| `upstream.client_admin.timeout` within `[1s, 30s]` (clamp/validate) | bound BFF latency; avoid unbounded hangs |

---

## 5. Wire DTOs (BFF → SPA)

| Endpoint | Response shape (200) |
|---|---|
| `GET /api/me` | `{"name": string, "email": string}` (email `""` when absent) |
| `GET /api/roles` | `{"roles": [{"id": string, "name": string, "createdAt": string}, …]}` |
| `GET /healthz` | `{"status": "healthy"}` (always 200 while serving) |
| `GET /readyz` | `{"status":"ready"}` (200) or `{"status":"not_ready","reason":string}` (503) |

Error envelope (mirrors `internal/admin/transport/http` `errorResponse`):

```json
{ "error": "unauthorized", "message": "operator identity required" }
```

| Condition | Status | `error` code |
|---|---|---|
| production mode, no usable identity | `401` | `unauthorized` |
| upstream client-admin failure on `/api/roles` | `502` | `upstream_unavailable` |
| method not allowed / route not found | `405` / `404` | `method_not_allowed` / `not_found` |

---

## 6. State transitions

The only stateful element is the **per-request identity resolution** (the truth table in §1). There are no persisted state machines, no entity lifecycles, and no migrations in this feature. The role catalog's state lives entirely in client-admin.
