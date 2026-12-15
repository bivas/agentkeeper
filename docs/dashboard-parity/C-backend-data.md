# Agent C — Backend / API / Data-Layer Gap Analysis

Scope: whether every datum the mockup (`examples/mockup/`) displays can be served by the real backend today, exists upstream but unexposed, or is missing entirely. Frontend/mockup-spec concerns are explicitly out of scope (covered by other agents).

---

## 1. dashboard-api HTTP surface (as-built)

All routes are mounted by `internal/dashboard/transport/http/router.go`. Everything under `/api/*` sits behind `IdentityMiddleware` (operator name/email headers or dev-operator fallback), request logging, and panic recovery. `/healthz` and `/readyz` are unauthenticated.

| Method | Path | Handler | Purpose | Response shape (top-level) |
|---|---|---|---|---|
| GET | `/healthz` | `HealthzHandler` | Liveness | `{status}` |
| GET | `/readyz` | `ReadyzHandler` | Readiness (probes client-admin `/healthz`) | `{status, reason?}` |
| GET | `/api/me` | `MeHandler` | Acting operator identity from context | `{name, email}` |
| GET | `/api/roles` | `RolesHandler` | Role catalog (read-through to client-admin) | `{roles: [{id, name, createdAt}]}` |
| GET | `/api/users` | `UsersHandler.ListClients` | Paginated/filtered client list | `{clients: [ClientSummary], nextCursor}` |
| POST | `/api/users` | `UsersHandler.CreateClient` | Register a client | `ClientCreated` |
| GET | `/api/users/{clientId}` | `UsersHandler.GetClientDetail` | Composite client hub view | `ClientDetail{client, roles[], pathRules[], apiKeys[], activeSessionCount, activeSessionCountCapped}` |
| DELETE | `/api/users/{clientId}` | `UsersHandler.DeleteClient` | Soft-delete a client | 204 |
| POST | `/api/users/{clientId}/roles` | `UsersHandler.AssignRole` | Assign a role | `{clientId, roleId}` |
| DELETE | `/api/users/{clientId}/roles/{roleId}` | `UsersHandler.RevokeRole` | Revoke a role assignment | 204 |
| POST | `/api/users/{clientId}/path-rules` | `UsersHandler.GrantPathRule` | Grant a path rule | `PathRuleCreated` |
| DELETE | `/api/users/{clientId}/path-rules/{ruleId}` | `UsersHandler.RevokePathRule` | Revoke a path rule | 204 |
| POST | `/api/users/{clientId}/api-keys` | `UsersHandler.CreateAPIKey` | Mint an API key (raw key returned once) | `APIKeyCreated` |
| DELETE | `/api/users/{clientId}/api-keys/{keyId}` | `UsersHandler.RevokeAPIKey` | Revoke an API key | 204 |
| POST | `/api/users/{clientId}/credentials` | `UsersHandler.CreateCredential` | Mint a session-auth credential (raw secret returned once) | `CredentialCreated` |
| POST | `/api/users/{clientId}/sessions/revoke-all` | `UsersHandler.RevokeAllSessions` | Revoke every active session for a client | `{clientId, revokedCount}` |
| GET | `/api/sessions` | `sessions.groupedSessionsHandler` | Grouped-by-client session summary (default), OR flat per-client list when `client_id` + `group=false` | `GroupedSessionsPage{groups:[ClientSessionGroup]}` or `ClientSessionsPage{sessions:[ClientSessionItem]}` |
| DELETE | `/api/sessions/{sessionId}` | `sessions.revokeSessionHandler` | Revoke one session | `{sessionId, status}` |
| GET | `/api/audit/events` | `audit.QueryHandler` | Transparent fan-out/relay to client-auditor `GET /v1/events` (supports live-tail via `after_id`) | relayed verbatim (client-auditor `EventPage`) |
| GET | `/api/audit/events/export` | `audit.ExportHandler` | Streaming relay to client-auditor `GET /v1/events/export` (csv/jsonl) | streamed file |

**Not exposed by dashboard-api at all:** anything about providers, environments, secrets (listing, metadata, permission matrix), role CRUD (create/delete — see §2), and any aggregation/metrics endpoint (overview stats, sparklines, most-accessed secrets, request-rate leaderboard).

### 1.1 Field-level shape notes that matter for parity

- `ClientSummary` (list row): `id, displayName, status, createdAt, updatedAt, activeSessionCount, activeSessionCountCapped`. **No `roles[]`, no `apiKeys` count, no `lastSeen`, no `env`.**
- `ClientDetail` (detail view): adds `roles: [{id, name, createdAt}]`, `pathRules: [{id, clientId, pattern, patternType, effect, createdAt}]`, `apiKeys: [{id, clientId, keyPrefix, status, createdAt, expiresAt?, lastValidatedAt?}]`. **`pathRules[].grantedBy` is dropped in the wire response even though it is captured on write and persisted (see §3.1).** No per-client `env`.
- `ClientSessionItem` / `ClientSessionGroup`: has `sessionId, clientId, status, createdAt, expiresAt, lastActivityAt, apiKeyPrefix?` (flat) or aggregated min/max timestamps (grouped). **No `source` field** (mockup wants `"MCP / pod-broker-7d8c4"`-style origin string) and **no `tokenHash`** (the SHA-256 `token_hash` is persisted by session-manager but never serialized).
- `APIKeySummary`: `id, clientId, keyPrefix, status, createdAt, expiresAt?, lastValidatedAt?`. **No `createdBy`** (mockup wants who minted the key).

---

## 2. Upstream service APIs consumed / available

### 2.1 client-admin (`internal/admin`, consumed via `internal/dashboard/upstream/admin`)

| Method | Path | Consumed by dashboard-api? |
|---|---|---|
| POST `/v1/clients` | create client | Yes (`CreateClient`) |
| GET `/v1/clients` | list clients (cursor/offset, status/name filter, sort) | Yes (`ListClients`) |
| GET `/v1/clients/{clientId}` | client profile + roles + path rules | Yes (`GetClientProfile`) |
| DELETE `/v1/clients/{clientId}` | delete client | Yes |
| POST `/v1/clients/{clientId}/roles` | assign role | Yes |
| DELETE `/v1/clients/{clientId}/roles/{roleId}` | revoke role | Yes |
| POST `/v1/clients/{clientId}/path-rules` | grant path rule | Yes |
| DELETE `/v1/clients/{clientId}/path-rules/{ruleId}` | revoke path rule | Yes |
| POST `/v1/authorize` | check authorization (used by secret-broker, not dashboard) | **No** |
| POST `/v1/roles` | **create role** | **No — not proxied by dashboard-api** |
| GET `/v1/roles` | list roles | Yes (`RolesHandler`/`ListRoles`) |
| DELETE `/v1/roles/{roleId}` | **delete role** | **No — not proxied by dashboard-api** |

`domain.Role` (admin) = `{ID, Name, CreatedAt}` only. **No `description`, no `builtin` flag, no `scope`.**

### 2.2 session-manager (`internal/session`, consumed via `internal/dashboard/upstream/session` + `internal/dashboard/sessions`)

| Method | Path | Consumed by dashboard-api? |
|---|---|---|
| POST `/v1/sessions` | create session | No (not a dashboard operation) |
| GET `/v1/sessions` | list sessions (start/end/status/client_id/cursor) | Yes (session lister, active-count fan-out) |
| POST `/v1/sessions/validate` | validate | No |
| POST `/v1/sessions/{id}/refresh` | refresh | No |
| GET `/v1/sessions/{id}` | get one session | No |
| DELETE `/v1/sessions/{id}` | revoke session | Yes |
| DELETE `/v1/sessions/by-client/{clientId}` | revoke all client sessions | Yes |
| POST `/v1/credentials` | mint credential | Yes |
| POST `/v1/api-keys` | mint API key | Yes |
| GET `/v1/api-keys` | list API keys (`client_id` filter) | Yes |
| DELETE `/v1/api-keys/{id}` | revoke API key | Yes |
| POST `/v1/api-keys/resolve` | resolve key → client (internal auth path) | No |

`DownstreamSession` wire shape = `sessionId, clientId, status, createdAt, expiresAt, lastActivityAt, rotatedAt?, revokedAt?, apiKeyPrefix?`. **No session "source"/origin field exists at session-manager either** — `apiKeyPrefix` is explicitly documented in code as always `nil` today ("sessions are keyed by a random session token, not linked to an api_keys row").

### 2.3 secret-broker (`internal/broker`) — **not consumed by dashboard-api at all**

dashboard-api has zero client/wiring to secret-broker. Its only HTTP surface is:

| Method | Path | Purpose |
|---|---|---|
| POST `/v1/secrets/access` | session/identity-authenticated single-secret read (the actual MCP/agent-facing broker path) |
| GET `/healthz` | liveness only — unconditional `{"status":"alive"}`, no dependency or provider data |
| GET `/readyz` | readiness — aggregates session-manager, client-admin, provider, audit; returns the health report with **503** when any dependency (including the provider) is unhealthy |

There is **no list-secrets, no list-providers, no list-environments, no permission-matrix, no per-secret metadata endpoint** anywhere in `internal/broker`. The broker is a single-provider, single-secret-at-a-time access-check proxy, not a secrets-management CRUD API.

`secret.SecretProvider` interface = `Get(ctx, name) (SecretValue, error)`, `Name() string`, `Health() HealthStatus`. No `List`, no versioning/metadata accessor on the interface, for either the file provider (`pkg/secret/file_provider.go`) or the OpenBao provider (`pkg/openbao/provider.go`) — even though OpenBao's KV v2 backend natively tracks version/updated-time server-side, nothing in this codebase calls or exposes that.

Provider *configuration* (type, address, `kv.mount`, `kv.version`, `kv.path_prefix`, `auth.method`, `namespace`, TLS) exists as static Viper config on the secret-broker process (`cmd/secret-broker/config.go`) — one provider per broker deployment, not a queryable/multi-tenant registry. `domain.HealthReport.Provider` (`{Healthy, Reason}`) is the only "health" signal, and it's only surfaced via the broker's own `/readyz` (`/healthz` is process liveness only), which dashboard-api never calls.

### 2.4 client-auditor (`internal/auditor`)

| Method | Path | Consumed by dashboard-api? |
|---|---|---|
| POST `/v1/events` | ingest one event | No (dashboard-api uses `pkg/audit` file/HTTP sink directly, not this) |
| POST `/v1/events/batch` | ingest batch | No |
| GET `/v1/events` | query (time-window required, actor/action/target/result/source/correlation filters, cursor **and** `after_id` live-tail mode) | Yes, transparently relayed |
| GET `/v1/events/export` | streaming CSV/JSONL export | Yes, transparently relayed |
| GET `/healthz` | liveness | No |

`audit.Event` schema = `{id, timestamp, schemaVersion, action, actor:{id,type,name,roles[]}, target:{id,type,name}, result:{status,reason}, source:{service,instance}, correlationId, metadata}`. Query filters (`internal/auditor/query/filter.go`) cover `start/end, action, actor_id/type/name, target_id/type/name, result_status, source_service, correlation_id`. **No server-side aggregation** (counts, group-by, rate) — only raw event pages.

**Critically: secret-broker already emits an `audit.Event` with `Target{Type:"secret", ID:<secretPath>}` and `Metadata["provider_type"]` on every `secret.access` (success/denied/error).** This is the only existing signal that could drive "most-accessed secrets" and "top clients by request rate" — via client-side/BFF aggregation of raw events, not a purpose-built endpoint.

---

## 3. Data-availability matrix

Legend: **AVAILABLE** = dashboard-api already exposes it as-is · **AVAILABLE\*** = exposed but shape/name differs from mockup (needs mapping, not new backend work) · **UPSTREAM-ONLY** = an upstream service has it but dashboard-api doesn't proxy/serialize it (BFF wiring gap) · **MISSING** = does not exist anywhere in the backend (needs new storage/service/endpoint).

### 3.1 CLIENTS

| Field | Status | Source / notes |
|---|---|---|
| `id`, `status`, `created` (createdAt) | AVAILABLE | `GET /api/users` (`ClientSummary`) |
| `displayName` | AVAILABLE | same |
| `roles[]` | UPSTREAM-ONLY | Present on `ClientDetail` (per-client `GET /api/users/{id}`) via client-admin's `GetClientProfile`, but **not on the list row** (`ClientSummary`). Listing "roles chips" per row in a table requires either N+1 detail calls or extending `ClientSummary`/client-admin's list wire response to include roles. |
| `sessions` (count) | AVAILABLE\* | `ClientSummary.activeSessionCount` (+ `activeSessionCountCapped`) is fanned out per row from session-manager already — name differs (`sessions` vs `activeSessionCount`), semantics match. |
| `apiKeys` (count) | MISSING (list) / AVAILABLE (detail) | `GetClientDetail` returns the full `apiKeys[]` array (so `len()` is free), but the list endpoint does **not** fan out to session-manager's `GET /v1/api-keys` per row — would need the same N+1-bounded pattern already used for session counts. |
| `lastSeen` | MISSING | No "last activity" concept at the client level anywhere. Closest proxy is `ClientSessionGroup.LatestActivityAt` from `GET /api/sessions` (grouped), but that's a separate call/endpoint, not merged into the client list, and is session-level not client-level (a client with zero sessions has none). |
| `env` | MISSING | No environment concept exists anywhere in the Go codebase (confirmed by full-repo search — only "environment variable" hits, nothing product-domain). |

### 3.2 ROLES

| Field | Status | Source / notes |
|---|---|---|
| `id`, `name`, `created` (createdAt) | AVAILABLE | `GET /api/roles` → client-admin `GET /v1/roles` |
| `description` | MISSING | `domain.Role` (client-admin) has no `description` column/field at all. |
| `builtin` | MISSING | No such concept; all roles are rows in one table with no seed/system flag. |
| `scope` (env list or `*`) | MISSING | Depends entirely on the (also missing) environment concept. |
| Create role | UPSTREAM-ONLY | client-admin has `POST /v1/roles` (`CreateRole`) fully implemented and tested; dashboard-api's router never mounts it. |
| Delete role | UPSTREAM-ONLY | client-admin has `DELETE /v1/roles/{roleId}`; same gap. |
| Edit role | MISSING | No update/rename endpoint exists in client-admin either (only create/list/delete). |

### 3.3 PROVIDERS

| Field | Status | Source / notes |
|---|---|---|
| `type`, `address`, `kvMount`, `kvVersion`, `pathPrefix`, `authMethod`, `namespace` | MISSING (as API data) | These exist only as **static Viper config** on the secret-broker process (`cmd/secret-broker/config.go` / `pkg/openbao/config.go`). No endpoint reads them back; no service other than the broker process itself even holds this config in memory. |
| `id`, `name` | MISSING | No provider registry/identity concept — one provider per broker deployment, unnamed beyond its `Name()` string ("file" or the OpenBao client's identifier). |
| `health` (ok/warn/error) | MISSING (as exposed data) | `secret.HealthStatus{Healthy bool, Reason string}` exists per-provider and is aggregated into `domain.HealthReport.Provider` inside secret-broker's own `/readyz` (503 when unhealthy; `/healthz` carries no provider data) — dashboard-api never calls secret-broker, so this never reaches the dashboard. Also broker health is binary (healthy/unhealthy + reason string), not a 3-state ok/warn/error enum — mapping would need a convention. |
| `secrets` (count) | MISSING | No secret listing/count capability exists (see §3.5). |
| `active` (flag) | MISSING | No multi-provider registry, so no "active" toggle concept. |

### 3.4 ENVIRONMENTS

| Field | Status | Source / notes |
|---|---|---|
| Everything (`id, name, description, color, providers[], createdAt`) | MISSING | Zero backend representation. This is a net-new domain concept (grouping clients/roles/providers by environment) that doesn't exist in any service, table, or config schema today. |

### 3.5 SECRETS (listing + permission matrix)

| Field | Status | Source / notes |
|---|---|---|
| List of secret paths | MISSING | Neither `secret.SecretProvider` (file or OpenBao) nor secret-broker's HTTP surface has a "list" operation — only point `Get(path)`. OpenBao's KV v2 API does support `LIST`, but nothing in `pkg/openbao` calls it. |
| `provider` (per secret) | MISSING | Depends on secret listing existing first; today's single-provider-per-broker design also means there's no per-secret provider attribution beyond "whichever provider this broker instance points at." |
| `updatedAt`, `rotated`, `version` | MISSING | Neither provider tracks/exposes these. OpenBao KV v2 tracks version + time internally server-side (fetchable via its metadata endpoint) but the codebase never calls it; the file provider has no such metadata at all (would need to add it to the encrypted-file format or store sidecar metadata). |
| Per-role permission matrix (`allow: {role: bool}` per secret) | MISSING | Authorization is evaluated per-request (`POST /v1/authorize`, path-rule pattern matching against one client at a time) — there is no reverse index ("which roles/clients can read secret X") and no batch/matrix evaluation endpoint. Building the matrix shown in the mockup would require either (a) a new endpoint that lists all path rules across all clients/roles and cross-references secret paths client-side, or (b) a new admin-side aggregation endpoint. |

### 3.6 PATH_RULES (per client)

| Field | Status | Source / notes |
|---|---|---|
| `pattern`, `type` (patternType) | AVAILABLE | `ClientDetail.pathRules[]` |
| `grantedAt` (createdAt) | AVAILABLE | same |
| `grantedBy` | UPSTREAM-ONLY | `domain.PathRule.CreatedBy` is captured on `POST /v1/clients/{id}/path-rules` (`createdBy` request field, validated, persisted in Postgres — confirmed in `path_rule_repo.go` and tests) but the client-admin **and** dashboard-api response DTOs (`pathRuleResponse` / `domain.PathRule` on the dashboard side) both omit it. Purely a wire-serialization gap, not a storage gap — cheap to close. |
| Grant / revoke mutations | AVAILABLE | `POST/DELETE /api/users/{clientId}/path-rules[/{ruleId}]` |

### 3.7 SESSIONS (per client)

| Field | Status | Source / notes |
|---|---|---|
| `id`, `createdAt`, `expiresAt`, `lastActivity`, `status` | AVAILABLE | `GET /api/sessions?client_id={id}&group=false` (`ClientSessionItem`) |
| `tokenHash` | PERSISTED, NOT EXPOSED | session-manager already stores a SHA-256 of the session token: `Session.TokenHash` (`internal/session/domain/session.go`), computed at creation in `internal/session/service/session_service.go`, persisted as `sessions.token_hash TEXT NOT NULL UNIQUE` (`internal/session/postgres/migrations/001_initial.up.sql`). No new column is needed — this is a wire/display gap: derive a display-safe truncated fingerprint (e.g. first/last 4 hex chars) from the existing hash and add it to `DownstreamSession` + `ClientSessionItem`. |
| `source` (e.g. `"MCP / pod-broker-7d8c4"`) | MISSING | No transport/origin/pod-identity field is captured at session creation time in session-manager. (Secret-broker *does* tag audit events with a `transport` metadata key — "http"/"mcp" — at access time, but that's a broker-audit-event property, not a session-record property, and isn't joined back onto the session.) |
| Revoke (single / revoke-all) | AVAILABLE | `DELETE /api/sessions/{sessionId}`, `POST /api/users/{clientId}/sessions/revoke-all` |

### 3.8 API_KEYS (per client)

| Field | Status | Source / notes |
|---|---|---|
| `id`, `prefix` (keyPrefix), `createdAt`, `status` | AVAILABLE | `ClientDetail.apiKeys[]` / session-manager `GET /v1/api-keys` |
| `lastUsed` (lastValidatedAt) | AVAILABLE | same (nullable) |
| `createdBy` | MISSING | Neither the session-manager `apiKeyWire`/domain model nor the dashboard DTO carries a creator identity for API keys (unlike path rules / role assignments, which do capture an actor). Would need a new column + threading the operator identity through `CreateAPIKey`. |
| Create / rotate / revoke | AVAILABLE\* | Create (`POST .../api-keys`) and revoke (`DELETE .../api-keys/{id}`) exist. **"Rotate" as a distinct primitive does not exist** — the mockup's rotate action would need to be implemented as revoke-then-create (client-side composition), since there's no `POST /v1/api-keys/{id}/rotate` anywhere. |

### 3.9 AUDIT events

| Field | Status | Source / notes |
|---|---|---|
| `timestamp`, `action`, `result.status/reason`, `source.service`, `correlationId` | AVAILABLE | `GET /api/audit/events` (relayed to client-auditor) |
| `actor.name`, `actor.type` | AVAILABLE | `audit.Actor{ID, Type, Name}` |
| `actor.role` (single) | AVAILABLE\* | Schema has `Actor.Roles []string` (plural), not a single `role` string as the mockup models it — and in practice **most emitters never populate `Roles` at all** (checked `dashboard/service/users_service.go`, broker's `AuditEmitter` — neither sets it). Mapping/backfill needed, not new storage. |
| `target` (single display string, e.g. `"payments/stripe-secret"`) | AVAILABLE\* | Schema has `Target{ID, Type, Name}` — mockup collapses this to one string; a frontend formatting concern, not a backend gap. |
| Live tail / streaming | AVAILABLE\* | `GET /api/audit/events?after_id=...` supports forward/live-tail **polling** (client-auditor `Query.Forward()`); there is no push/WebSocket/SSE channel — the mockup's `LiveTail` component simulates a push stream with `setInterval`, so the real integration must poll `after_id` on an interval instead. |
| Export | AVAILABLE | `GET /api/audit/events/export` (CSV/JSONL streaming) |

### 3.10 OVERVIEW aggregate metrics

| Metric | Status | Source / notes |
|---|---|---|
| Active-clients count | AVAILABLE\* | Derivable client-side from `GET /api/users?status=active` (paginate + count, or a `status`-filtered count if one existed — today you'd sum page sizes across pages). No dedicated count endpoint. |
| Live-sessions count | AVAILABLE\* | Derivable from `GET /api/sessions` grouped page (`sum(group.sessionCount)`), paginated; no single aggregate-count endpoint. |
| Secrets-under-management count | MISSING | Depends entirely on secrets listing (§3.5), which doesn't exist. |
| Denied/error events (24h) count | AVAILABLE\* | Derivable by querying `GET /api/audit/events?start=...&end=...&result_status=denied` (and again for `error`) and counting page items / summing across pages — no server-side count/aggregate endpoint, so a 24h window with many events means multiple paginated round-trips. |
| Sparkline time series (per stat) | MISSING | No metrics backend retains time series. `otel.metric_exporter` supports only `stdout` or `none` (`cmd/dashboard-api/otel.go`, and identically in client-admin/session-manager/secret-broker/client-auditor) — **there is no Prometheus/OTLP metrics sink anywhere in the stack**, so OTel counters/histograms are emitted to process stdout logs and are gone forever, not queryable. The only durable, queryable time-stamped signal in the system is the audit-event log itself (`pkg/audit` file sink + client-auditor's queryable store), so any sparkline would have to be built by bucketing audit-event query results into time buckets — there is no existing bucketing/histogram endpoint for this. |
| "Most-accessed secrets last 24h" (path, provider, read count, last access) | MISSING (as an endpoint) | The raw signal exists: secret-broker emits `audit.Event{Action:"secret.access", Target:{Type:"secret", ID:<path>}, Metadata:{provider_type}}` on every read (`internal/broker/service/broker.go`). But there is no `GROUP BY target_id, COUNT(*), MAX(timestamp)` capability in client-auditor's `Querier` — only flat, filtered, paginated event lists. Computing this today would mean pulling every `secret.access` event in the window client-side and aggregating in the BFF (expensive/unbounded for a busy broker) or adding a real aggregation endpoint to client-auditor. |
| "Top clients by request rate" (client, roles, req/min, sparkline) | MISSING (as an endpoint) | Same raw signal (audit events, `Actor.ID`/`Actor.Name` = client), same gap: no group-by/rate aggregation exists anywhere. `roles` per client for this widget would additionally need the CLIENTS `roles[]` gap (§3.1) closed. The req/min *rate* and its sparkline compound the "no metrics backend" gap above. |

---

## 4. Hardest gaps — explicit call-outs

1. **No metrics/time-series backend exists anywhere in the stack.** All five services default `otel.metric_exporter` to `stdout` (with `none` as the only alternative); there is no Prometheus, OTLP collector, or any persistent metrics store wired into any `docker-compose`/Kustomize deployment reviewed. Every OTel counter/histogram in the codebase (session counts, call durations, audit emit totals, broker access totals, export rows, etc.) is write-only telemetry to logs — none of it is queryable after the fact. **Every sparkline in the mockup (`Stat` component's `spark` prop, and the req/min sparkline in "Top clients by request rate") requires either (a) standing up a real metrics backend (Prometheus + remote-write/scrape + a query endpoint dashboard-api can hit) or (b) deriving bucketed time series purely from the durable audit-event log via new aggregation logic** — there is no third option available today.

2. **"Most-accessed secrets" and "top clients by request rate" need new aggregation, not just new plumbing.** The underlying facts are captured (every secret access and every actor is an audit event), but `client-auditor`'s `Querier` interface only supports flat filtered/paginated reads — no `GROUP BY`, no `COUNT`, no `TOP N`, no rate-over-window. This needs either a new client-auditor endpoint (e.g. `GET /v1/events/aggregate?group_by=target_id&window=24h`) backed by a real query capability (the underlying store would need to support it efficiently — worth checking whether the file-based JSONL store can do this without a full scan per request), or exporting audit events into something query-friendly (e.g. a time-series/OLAP store) and querying that instead.

3. **Per-secret role-permission matrix has no reverse index.** Client-admin's authorization model is "given one client + one path, is it allowed?" (`POST /v1/authorize`, backed by per-client path-rule pattern matching). The mockup's matrix is the *transpose* — "for this secret path, which of the N roles can read it?" — which requires either a new admin-side endpoint that returns all path rules across all clients (then cross-referencing role membership per client), or fundamentally rethinking authorization data to be role-scoped rather than purely client-scoped (path rules today are granted to *clients*, not *roles* — worth flagging to the spec agent, since the mockup's `allow: {role: bool}` model implies role-scoped grants that may not map 1:1 onto today's client-scoped `path_rules` table at all).

4. **Providers and Environments are 100% net-new domain concepts with zero backend representation.** Provider identity/address/kv-config/health/secret-count and the entire environment grouping concept (id/name/description/color/providers[]/createdAt) exist nowhere — not as API responses, not as domain structs beyond broker-local static config, not as database tables. This is the largest true "new backend work" item: it likely needs a new persisted registry (which service owns it — client-admin? a new admin surface? secret-broker extended to be multi-provider-aware?) plus new CRUD endpoints, before the dashboard can show anything beyond a single hardcoded provider derived from one broker's own config.

5. **Providers health, as a *dashboard-visible* signal, is blocked by a missing upstream call, not missing data.** Secret-broker already computes `domain.HealthReport.Provider{Healthy, Reason}` (and OpenBao's provider even has granular `HealthWithContext` reasons via `*api.ResponseError.StatusCode`). The gap is purely that dashboard-api has no HTTP client for secret-broker at all — closing this specific sub-gap is comparatively cheap (new upstream client + `/api/providers` (or similar) endpoint) *once* the multi-provider/environment registry question above is resolved, since today's `/readyz` only reports the one provider the broker process happens to be configured with. The integration must call `/readyz` (not `/healthz`, which is unconditional liveness) and treat its **503** responses as a valid health report carrying `Healthy=false` + `Reason`, not as a transport failure — otherwise the dashboard loses provider-health data exactly when the provider is down.

6. **Roles CRUD is a pure BFF-wiring gap, not a missing capability.** `client-admin` fully implements `POST /v1/roles` and `DELETE /v1/roles/{roleId}` (validated, tested) — dashboard-api's router simply never mounts proxying handlers for them (only `GET /api/roles` exists). This is one of the cheapest gaps to close in the entire matrix. Role `description`/`builtin`/`scope`, however, are genuinely missing at the client-admin domain-model/schema level (`domain.Role{ID, Name, CreatedAt}` only) and would need a migration + model changes.

7. **Session `source` and `tokenHash`, API-key `createdBy`, path-rule `grantedBy` (response only) are small, well-bounded gaps.** `grantedBy` is the cheapest (data already persisted, just not serialized). `createdBy` on API keys needs a new column + threading operator identity through `CreateAPIKey` (the pattern already exists for path rules/role assignments — `assignedBy`/`createdBy` request fields — so this is a known, low-risk extension). On sessions, `tokenHash` needs no storage change (a truncated fingerprint can be derived from the already-persisted SHA-256 `token_hash`, so it is serialization + display only), while `source` needs a new column captured at session-creation time; both are lower priority/cosmetic relative to the aggregation and provider/environment gaps above.

8. **Client-list `roles[]`, `apiKeys` count, and `lastSeen` are N+1-fan-out gaps, not missing data.** All three are already computable per-client (roles via client-admin's per-client profile, apiKeys via session-manager's per-client list, lastSeen via session-manager's grouped/flat session list) — the existing `ListClients` service already does exactly this pattern today for `activeSessionCount` (bounded-concurrency fan-out, degrade-to-zero on per-row failure). Extending that same pattern to roles/apiKeys/lastSeen is mechanical, bounded-risk backend work, distinctly easier than the aggregation/provider items above.
