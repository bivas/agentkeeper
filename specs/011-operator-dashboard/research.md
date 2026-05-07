# Phase 0 Research: Operator Dashboard for Agentkeeper

**Branch**: `011-operator-dashboard` | **Date**: 2026-05-06 | **Plan**: `plan.md`

This document resolves every Technical Context decision in `plan.md`. Each
research item ships a **Decision**, a **Rationale**, and the **Alternatives
Considered**. There are no `[NEEDS CLARIFICATION]` markers remaining at the
end of Phase 0.

The PRD's `FR-NNN` numbering is the authoritative traceability vehicle; each
research item cross-references the relevant FR(s).

---

## R1 — BFF service placement

**Decision**: A new fifth Go service binary at `cmd/dashboard-api/`, with
internals under `internal/dashboard/`. Same shape as the four existing
binaries (`cmd/<service>/{main.go, config.go, otel.go}` +
`internal/<service>/{transport,service,...}/`).

**Rationale**:

- FR-001 names it explicitly ("A new BFF service MUST be introduced as the
  dashboard's fifth service binary, with its internals namespaced beneath
  an internal package.").
- FR-004 forbids backend-database access ("It MUST NOT access their
  databases directly.") — only an HTTP-only BFF can satisfy this.
- The dashboard's three cross-cutting responsibilities — operator-identity
  extraction, correlation-id propagation, operator-intent audit emission
  with FR-108 redaction discipline — do not belong inside any existing
  service's bounded context. Embedding them would fork the secret-redaction
  test surface across multiple binaries (high blast radius for any future
  redaction bug; rejected).

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| Embed BFF inside `client-admin` | Conflates three lifecycles (BFF, admin, downstream HTTP clients to other services); the current "each binary owns one bounded context" pattern is preserved by a new binary. |
| Drop the BFF, call backends directly from the SPA | The SPA cannot be trusted to mint operator-intent audit events or enforce FR-108 redaction; the trust boundary at the BFF is the structural compensating control for FR-017's "no in-product authZ" stance. |
| Embed BFF as a chi sub-router on `client-auditor` | Entangles the auditor's append-only durability surface with the BFF's request/response surface; breaks the auditor's `agentkeeper.io/role: internal-service` ingress NetworkPolicy posture. |
| Single-binary "all-in-one" Agentkeeper image | Constitution Principle II ("simple production-grade") + Principle III ("explicit layer boundaries") + the existing four-binary build/deploy/observe pattern would all regress. |

---

## R2 — BFF → backend HTTP client design

**Decision**: stdlib `net/http` + `otelhttp.NewTransport` only. One client
type per backend (`ClientAdminClient`, `SessionManagerClient`,
`ClientAuditorClient`), each backed by a single `*http.Client` with a
configured per-call deadline. No third-party retry library, no circuit
breaker in v1. Idempotent reads do **no** retry (the upstream caller's SPA
hook can re-fetch on `revalidateOnFocus`); destructive writes do **no**
retry (idempotency on the backend side is not guaranteed for every verb).
Per-attempt deadline: 5 s (configurable via `backends.<name>.timeout`,
default 5 s).

**Rationale**:

- §Assumptions "No new external Go dependencies for the BFF". stdlib
  `net/http` + `otelhttp` is already in the dependency tree.
- All three backend services are co-located in the same Kubernetes cluster
  (single-namespace deployment); RTT is sub-ms steady-state. Retry on
  transient network failure (the only legitimate retry case for
  in-cluster ↔ in-cluster traffic) is bounded by a single attempt because
  the SPA's SWR layer re-fetches reads on focus/reconnect (FR-027) and
  destructive writes are operator-driven (the operator can re-click).
- Constitution Principle II — no speculative resilience layer when the
  empirical failure mode does not exist.
- The 010-kind-up-dev `pkg/audit` HTTP-sink (FR-061) introduced the only
  retry layer this repo needs — for audit event emission, where the cost
  of dropping is high (audit-of-audit is out of scope FR-106). Operator-
  facing reads/writes do not have the same property.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| `hashicorp/go-retryablehttp` | Already an indirect dep but adopting it as a direct dep is a "new external Go dependency" per §Assumptions. The retry semantics it provides are not needed for the BFF's read-heavy fan-out. |
| Custom retry layer in `internal/dashboard/downstream/` | Would duplicate `pkg/audit/http_sink.go`'s retry shape; rejected as speculative (Constitution II). |
| `gobreaker` circuit breaker | YAGNI — single replica per container in v1 (FR-009); no fan-in pressure scenario. |
| gRPC instead of HTTP | The three backend services expose HTTP only; introducing gRPC would require a new contract layer + new IDL + new tooling — out of scope. |

**Detailed shape**:

```go
// internal/dashboard/downstream/client_admin.go
type ClientAdminClient interface {
    ListClients(ctx context.Context, filter ListClientsFilter) (ClientListResponse, error)
    GetClient(ctx context.Context, id string) (Client, error)
    CreateClient(ctx context.Context, req CreateClientRequest) (Client, error)
    DeleteClient(ctx context.Context, id string) error
    AssignRole(ctx context.Context, clientID, roleID string) error
    RevokeRole(ctx context.Context, clientID, roleID string) error
    GrantPathRule(ctx context.Context, clientID string, req GrantPathRuleRequest) error
    RevokePathRule(ctx context.Context, clientID, ruleID string) error
}

type httpClientAdminClient struct {
    baseURL    string
    httpClient *http.Client    // Timeout configured via backends.<name>.timeout
    logger     *zap.Logger
}
```

Operator identity + correlation_id propagation lives in
`internal/dashboard/downstream/headers.go` as a single helper that reads
the `Operator` and `RequestID` from the `context.Context` (placed there by
the chi middleware) and stamps them onto every outbound request:

- `X-Agentkeeper-Operator-Name: <Operator.Name>`
- `X-Agentkeeper-Operator-Email: <Operator.Email>` (only if non-empty)
- `X-Agentkeeper-Correlation-Id: <RequestID>` (FR-101)

---

## R3 — Operator identity middleware

**Decision**: A chi middleware in `internal/dashboard/identity/middleware.go`
that wraps an `OperatorExtractor` interface with two implementations:
`headerExtractor` (production default — reads `X-Forwarded-User` /
`X-Forwarded-Email` from configurable header names) and
`devOperatorExtractor` (localhost dev — synthesises identity from a
`--dev-operator=<name>` CLI flag). The middleware writes the extracted
`Operator` into the request `context.Context` under a private key. The
401 contract: `{"error":"missing_identity","message":"…"}` JSON body,
no `WWW-Authenticate` header (the upstream proxy is the authentication
authority — the BFF is not a challenge issuer).

**Rationale**:

- FR-010 requires configurable header names (so deployments using a different
  upstream proxy can override). The headers default to `X-Forwarded-User` +
  `X-Forwarded-Email`, but `IdentityConfig.HeaderName` and `EmailHeaderName`
  override.
- FR-011 — production mode rejects missing-header requests with 401.
- FR-012 — `--dev-operator=<name>` is the only override; its presence
  MUST be logged at startup (`dashboard-api`'s `main.go` emits an Info log
  with `mode=dev_operator name=<value>` if the flag is set).
- FR-013 — the static-asset container's nginx config preserves
  `X-Forwarded-*` from the upstream proxy via `proxy_set_header
  X-Forwarded-User $http_x_forwarded_user;` (and similar). nginx MUST NOT
  add the headers itself if they are absent — the trust boundary is the
  upstream proxy, not nginx.
- FR-014 — propagation to backends uses `X-Agentkeeper-Operator-{Name,Email}`
  (matching the pattern adopted in 007-caller-identity for service callers,
  with operator-specific names so the schema is unambiguous).
- FR-015 — no password storage, no session cookie, no login form. The BFF
  is stateless w.r.t. authentication.
- The Operator identity collision Edge Case (two operators with the same
  display name across SSO sources) is documented as a deployment-time
  guarantee from the upstream proxy — the BFF treats the header value as
  canonical (best-effort attribution per spec).

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| JWT-based identity | FR-015 explicitly forbids password storage / session cookies / login forms; JWT would cross that line and bring crypto-validation surface that the upstream proxy already handles. |
| OIDC validation in the BFF | Same reason — the upstream reverse proxy is the deployment-named SSO authority. The BFF's identity boundary is the header trust contract. |
| Refuse to start without identity headers configured | Rejected because `--dev-operator` is the dev escape hatch (FR-012); refusing to start would force every contributor to spin up an upstream proxy to run the BFF locally. |

---

## R4 — Two-event audit pattern + correlation-id propagation

**Decision**: Reuse the `pkg/audit.Auditor` interface and construct the
BFF auditor via `audit.NewHTTPAuditor(audit.HTTPConfig{BaseURL,
Timeout, Service})` directly — HTTP-only, no file sink — because the BFF
is stateless per `plan.md` §Storage (no new persistent stores, no PVC).
`audit.NewMultiAuditor(logger, file, http)` is the composition that
`cmd/client-admin/main.go::newAuditor` uses, but it is NOT applicable to
the BFF: `pkg/audit/multi.go` Cross-Entity Invariant 3 forbids non-`*FileWriter`
primaries, so a BFF MultiAuditor would require introducing a file sink and
contradict the no-new-persistent-store invariant. The BFF emits its
operator-intent event via the existing `pkg/audit` HTTP-sink path (no new
audit pipeline); the central `client-auditor` provides the durability
tier one HTTP hop away. Correlation_id reuses the
chi `RequestID` middleware value (already in the context); the BFF's chi
router uses `middleware.RequestID` from chi's stdlib middleware (mirrors
`internal/admin/transport/http/middleware.go`). The correlation_id is
propagated to every backend HTTP call as `X-Agentkeeper-Correlation-Id`.
Backend services (`client-admin`, `session-manager`, `client-auditor`)
already use chi's RequestID middleware which reads `X-Request-Id`; we add
the convention that they ALSO read `X-Agentkeeper-Correlation-Id` and use
it as the `correlation_id` field on their primitive audit events when
present (FR-101).

**Rationale**:

- FR-100 — paired event pattern. The BFF emits `operator.<verb>` (FR-102
  namespace) with `actor.type=operator`, `actor.name=<Operator.Name>`,
  `actor.id=<Operator.Name>` (we use `Name` for ID since there is no
  separate operator ID source — this is the deployment posture per
  Edge Case "Operator identity collision"). The corresponding service-
  primitive event is the existing `client-admin` / `session-manager` audit
  emission (e.g. `client.created`, `role.assigned`, `apikey.created`,
  `session.revoked`), already plumbed through `internal/<service>/service/
  audit_emitter.go`. The shared correlation_id makes them queryable as a
  pair via FR-078 (Group by correlation ID).
- FR-101 — correlation_id is reused from chi's RequestID middleware (in
  the BFF) and propagated to backends. We do NOT generate a fresh
  correlation_id at the BFF — the request_id stamped at the BFF's edge IS
  the correlation_id. This is the simplest design that satisfies the FR
  and avoids fan-out where the BFF's request_id and correlation_id would
  diverge (Constitution II).
- FR-103 — operator-intent emission via `POST /v1/events` on the central
  `client-auditor`. This is what `audit.NewHTTPAuditor` already does
  (010-kind-up-dev §R3). The BFF constructs the auditor with
  `audit.NewHTTPAuditor` directly at startup (no file sink — BFF is
  stateless per §Storage). HTTP-sink failures are best-effort: they
  increment `dashboard_operator_intent_emit_failures_total{reason}`,
  log at ERROR, and proceed without failing the operator's request
  (FR-104). The BFF deliberately does NOT mirror `cmd/client-admin/main.go`'s
  `newAuditor` helper because its `MultiAuditor(file, http)` shape requires
  a `*FileWriter` primary (`pkg/audit/multi.go` Cross-Entity Invariant 3)
  and the BFF cannot provide one without violating the no-new-persistent-store
  invariant. The durability tier for operator-intent events lives one HTTP
  hop away in the central `client-auditor`'s own file sink.
- FR-104 — failure-path emission. The `internal/dashboard/service/`
  layer wraps every downstream call in:

  ```go
  result := operatorintent.ResultSuccess
  if err := downstreamCall(); err != nil {
      result = operatorintent.ResultError
      // intent emitter still runs in defer/finally
  }
  emitter.Emit(ctx, OperatorIntent{Action: "operator.client.create",
      Target: ..., Result: result, ...})
  ```

  The emit is in a `defer` inside the service method so it runs on every
  exit path. The `result.Status=error` case is the FR-104 contract;
  unit-test assertion `TestUsersService_CreateClient_DownstreamErrorEmitsOperatorIntent`.
- FR-107 — backend services read `X-Agentkeeper-Operator-{Name,Email}` and
  set `actor.type=operator` on their primitive events. Implementation: a
  small change to each existing `internal/<service>/service/audit_emitter.go`
  to propagate the operator identity from `context.Context` (similar to how
  the BFF carries `Operator` in context, but at the backend side the
  identity is read off the inbound request headers in the transport
  layer and stashed in `context.Context`). When the headers are absent,
  the existing `actor.type=system` / `actor.type=client` shape is preserved
  unchanged (Edge Case "actor.type ambiguity").

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| Generate a fresh correlation_id at the BFF distinct from request_id | Adds a second ID without value; debugging must already start with the request_id. Single ID for the same trace edge is simpler. |
| Emit operator-intent from the SPA | Cannot enforce FR-108 redaction discipline from the browser; the BFF is the trust boundary. |
| Use OTel trace_id as the correlation_id | Trace_id is per-trace, not per-request — multiple requests can share a trace_id under sampling; not a stable correlation key for audit pairs. |
| Skip the failure-path emit when the downstream call fails | Violates FR-104 + Edge Case "Backend partial failure during a fan-out". |

---

## R5 — Frontend stack

**Decision**: Pin every dependency per FR-020..FR-022 and install the
**full PRD-pinned stack up front** in `web/dashboard/package.json`
(superseded LLD-2 / Track A F5 remediation; canonical from LLD-2 on
commit `166c0a0` forward). Concretely:

| Layer | Package | Version |
|-------|---------|---------|
| Build / dev server | `vite` | `^7.0.0` |
| Vite plugins | `@vitejs/plugin-react`, `@tailwindcss/vite` | `^5.0.0`, `^4.0.0` |
| Runtime UI | `react`, `react-dom` | `^19.0.0` |
| TypeScript | `typescript` | `~5.9.0` |
| UI components | `@mantine/core`, `@mantine/hooks`, `@mantine/dates`, `@mantine/notifications`, `@mantine/modals`, `@mantine/form` | `^8.0.0` |
| Layout / utility CSS | `tailwindcss`, `@tailwindcss/postcss` | `^4.0.0` |
| Icons | `@tabler/icons-react` | `^3.0.0` |
| Router | `react-router-dom` | `^7.0.0` |
| Data fetching | `swr` | `^2.3.0` |
| Schema validation | `zod` | `^4.0.0` |
| Date handling | `dayjs` | `^1.11.0` |
| PRD §3.3 visualisation / interaction | `framer-motion`, `recharts`, `@xyflow/react`, `dagre`, `@dnd-kit/core`, `@dnd-kit/sortable`, `@dnd-kit/utilities`, `react-markdown`, `remark-gfm` | `^11.0.0`, `^2.13.0`, `^12.0.0`, `^0.8.5`, `^6.1.0`, `^8.0.0`, `^3.2.0`, `^9.0.0`, `^4.0.0` |
| Test runner | `vitest` | `^4.0.0` |
| DOM emulation | `jsdom` | `^25.0.0` |
| Component testing | `@testing-library/react`, `@testing-library/jest-dom`, `@testing-library/user-event` | `^16.0.0`, `^6.0.0`, `^14.0.0` |
| Linting | `eslint`, `typescript-eslint`, `eslint-plugin-react-hooks`, `eslint-plugin-react-refresh` | `^9.0.0`, `^8.0.0`, `^5.0.0`, `^0.4.0` |
| Formatting | `prettier` | `^3.0.0` |

**Rationale**:

- FR-020 wording is **"MUST use this exact stack"**. Every PRD §3.3
  package — including the visualisation / interaction set (Framer
  Motion, Recharts, `@xyflow/react`, dagre, `@dnd-kit/{core,sortable,
  utilities}`, `react-markdown`, `remark-gfm`) — lands in
  `package.json` on first build so the LLD-1+ cycles do not need to
  revisit dependency state. The spec body (FR-030..FR-089) does not
  exercise the visualisation / interaction surface in v1 and the
  packages sit idle (no `import` statements added on first land); Vite
  tree-shakes unused exports out of the production bundle so the v1
  bundle remains within the FR-022 / SC-009 envelope. The first
  feature that introduces an `import` from any of these packages is
  responsible for adding the corresponding Vitest catching test (no
  free-rider exemption — Constitution Principle I still applies). See
  `contracts/frontend-stack.md` §1.5 for the per-package future-caller
  table.
- The SPA does NOT use a state-management library (no Redux, no Zustand)
  in v1 — SWR's per-key cache absorbs the read fan-out, and component-
  local state covers the rest. URL state (FR-026, FR-072) is the canonical
  filter store.
- FR-025 — React Router 7 is the recommended default; selected here. TanStack
  Router is the documented acceptable alternative for v2 if typed-routes
  become a maintenance pressure.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| Refine / React Admin | FR-020 pins Mantine + Tailwind specifically; admin frameworks impose their own component library and routing model. |
| TanStack Query instead of SWR | SWR's `revalidateOnFocus` + `revalidateOnReconnect` defaults match FR-027 exactly; SWR is one less dependency layer than TanStack Query. |
| `react-hook-form` for forms | Mantine v8's `useForm` hook (`@mantine/form`) is sufficient for the v1 form surface — three modal forms (Register Client, Grant Path Rule, Assign Role) — and avoids a second form library. |
| Tailwind v3 | FR-020 pins Tailwind v4. v4 is meaningfully different (engine in Rust, no PostCSS plugin, `@tailwindcss/vite` plugin replaces the PostCSS path) — no surprise drift if we pin v4 from the start. |

---

## R6 — Static-asset container

**Decision**: `nginx:alpine` multi-stage Dockerfile. Stage 1 builds the SPA
with `node:22-alpine` (`npm ci && npm run build`); stage 2 copies `dist/`
into `/usr/share/nginx/html` and overlays `nginx.conf.template` +
`docker-entrypoint.sh`. The entrypoint runs `envsubst < nginx.conf.template
> /etc/nginx/conf.d/default.conf` so the BFF base URL is injected at
container startup (FR-023). The nginx config preserves `X-Forwarded-*`
headers from the Ingress / upstream proxy (FR-013).

**Rationale**:

- nginx is the de-facto static-asset server; the alpine image is small
  (~25 MB) and the runtime config-substitution pattern is well-understood.
- The single-replica deployment posture (FR-009) means we don't need a
  more complex caching / sharding tier.
- The `envsubst` pattern keeps the Docker image immutable — the BFF base
  URL is configured per-environment via the Kustomize ConfigMap, not per-image.

**`nginx.conf.template` shape**:

```nginx
server {
    listen       80;
    server_name  _;

    root /usr/share/nginx/html;
    index index.html;

    location / {
        try_files $uri $uri/ /index.html;
    }

    location /api/ {
        proxy_pass ${DASHBOARD_API_BASE_URL};
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        # Preserve upstream-proxy operator identity headers (FR-013)
        proxy_set_header X-Forwarded-User  $http_x_forwarded_user;
        proxy_set_header X-Forwarded-Email $http_x_forwarded_email;
        # Streaming-safe (audit export FR-084)
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 300s;
    }
}
```

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| Caddy | Single binary, simpler config — but more deps churn on the image (FR-023 pins to `nginx`); Caddy's automatic HTTPS is unused (Ingress terminates TLS). |
| Static-asset serving from the BFF Go binary | Conflates two lifecycles (Go binary + static assets) and breaks the FR-003 split ("MUST be served as static assets by an HTTP server container"). |
| CDN-hosted SPA | Out of scope (single-cluster trusted-network posture per §Assumptions). |

---

## R7 — `client-admin` `GET /v1/clients` design (FR-120)

**Decision**: Cursor pagination on `(created_at DESC, id DESC)`. Cursor
encoding: base64 of JSON `{"created_at":"<RFC3339Nano>","id":"<uuid>"}`.
Response envelope: `{"items":[Client], "next_cursor":"<base64>"}` (empty
string when no further page). Filters: `status` (multi-value, repeated query
param `status=active&status=suspended`), `name` (case-insensitive ILIKE
substring match — `WHERE display_name ILIKE '%' || $name || '%'`),
`page_size` (default 50, max 200). Returns `400 invalid_request` if
`page_size > 200` or `status` value not in `{active, suspended, deleted}`.

**Rationale**:

- FR-120 specifies cursor or offset; cursor is preferred for stable
  pagination under concurrent inserts (operators can register a new
  client while paging).
- The single-client JSON shape is preserved unchanged (per FR-120). Only
  the envelope is new.
- Index requirement: `client_admin.clients(created_at, id)` composite —
  almost certainly already present (existing `created_at` index suffices
  with the `id` tiebreaker added). The repository file
  `internal/admin/postgres/client_repo.go` will gain `ListClients(ctx,
  filter)` using `WHERE (created_at, id) < ($cursor_ts, $cursor_id)
  ORDER BY created_at DESC, id DESC LIMIT $page_size`.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| Offset pagination | Subject to skip-on-insert; cursor is canonical for append-mostly tables. |
| Keyset on `id` only | Doesn't preserve the operator-visible "newest first" ordering. |
| Free-text search via `tsvector` | Out of scope for v1 (FR-075-style explicit deferral applies here too — substring match suffices for client name in persona-A volumes). |

---

## R8 — `session-manager` `GET /v1/sessions` + `DELETE /v1/sessions/{id}` (FR-121, FR-122)

**Decision**:

- **`GET /v1/sessions`** — required `time_range` (max 7 days, enforced
  server-side with 400 on overrun); filters `client_id` (single value),
  `status` (multi-value: `active`, `expired`, `revoked`); `order_by`
  default `(client_id ASC, created_at DESC)`; cursor pagination on the
  `order_by` tuple; `page_size` default 50 / max 200.
- **`DELETE /v1/sessions/{sessionId}`** — atomic update flipping the
  session row to `revoked`, returning `204 No Content` on success and
  `404 not_found` if the session does not exist or already revoked. On
  success the handler emits a `pkg/audit.Auditor.Write` event with
  `action=session.revoke`, `target.type=session`, `target.id=<sessionId>`,
  `actor.type=operator` if `X-Agentkeeper-Operator-Name` header is present
  on the inbound request (FR-107), `actor.type=system` otherwise.

**Rationale**:

- The 7-day time_range cap on `GET /v1/sessions` mirrors the audit-tab
  cap (FR-071) so the dashboard's "Recent (24 h)" view (FR-052) is a
  trivial subset and the SPA never has to reason about an unbounded
  query window.
- The `order_by` default `(client_id ASC, created_at DESC)` is what the
  Sessions tab needs for client-grouped rendering (FR-050) — the BFF can
  rely on the natural ordering instead of a client-side sort.
- `DELETE /v1/sessions/{id}` returns 204 (per existing
  `DELETE /v1/sessions/by-client/{clientId}` semantics) so the SPA
  handler is a simple `await delete(...)` + notification.
- Session-primitive audit on revoke uses the operator identity if
  present (FR-107). The new attribute on the existing `audit_emitter.go`
  helper is a single header read.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|--------------|
| Don't cap `time_range` on `GET /v1/sessions` | The Sessions tab only displays Active or Recent (24 h) — a 7-day cap is operator-friendly and aligns with the auditor cap. |
| Soft delete with a separate `deleted_at` column | The existing `session-manager` schema already has a `status` column (active/expired/revoked); reusing `revoked` is consistent. |

---

## R9 — `client-auditor` `GET /v1/events` query engine (FR-123, FR-124, FR-127)

**Decision**: A new `internal/auditor/query/` package that implements a
file-scan engine over the existing date-partitioned JSONL files in
`/var/lib/agentkeeper/audit/`. Public API:

```go
type Filter struct {
    ActorType, ActorID, ActorName, Action, TargetType, TargetID,
    TargetName, ResultStatus, CorrelationID, SourceService string
    TimeRange TimeRange // required; max 7 days; validated at parse time
    AfterID   string    // optional — live-tail cursor (chronological ascending)
    PageSize  int       // default 50, max 500
    Cursor    Cursor    // optional — main pagination cursor
}

type Engine interface {
    Query(ctx context.Context, filter Filter) (events []audit.Event, nextCursor Cursor, queryDuration time.Duration, err error)
    Export(ctx context.Context, filter Filter, format Format, out io.Writer) error
}

type FileScanEngine struct { /* ... */ }
```

Cursor encoding: base64 JSON `{"timestamp":"RFC3339Nano","id":"<uuid>"}`.
Forward direction (default — newest first): `(timestamp, id) < cursor`.
Reverse direction (live-tail `after_id`): `(timestamp, id) > after_id`,
chronological ascending so the SPA can prepend the new events to the
results table (FR-080).

**File-scan algorithm**:

1. Validate filter (7-day cap on time_range; reject early with sentinel
   error for FR-123).
2. Compute the partition file set covering the `time_range` (existing
   partition naming convention per `pkg/audit/writer.go`).
3. For each partition newest-first (or oldest-first for `after_id`),
   open with `os.Open`, scan line-by-line via `bufio.Scanner` with a
   raised buffer (`MaxScanTokenSize` is 64 KB by default; we set 1 MB to
   accommodate larger metadata blobs).
4. For each line, `json.Unmarshal` into `audit.Event`, apply filter
   predicates in-memory, push matching events into a fixed-size result
   slice (capacity = page_size + 1 to detect "has more").
5. Return the page + the next cursor + the query duration (`time.Since`
   from the scan start).

The engine is **NOT** a streaming iterator for `GET /v1/events`
(non-export). Result-set size is bounded by page_size (≤ 500 events),
so in-memory accumulation is acceptable. The export path (R10) is
streaming.

**Edge cases handled**:

- **Partition disappearance mid-scan** (the retention worker may unlink a
  file we have iterated past) — the file-walk picks up only files
  currently visible at scan start; if the retention worker unlinks one
  during the scan, the open `*os.File` keeps the inode alive on POSIX
  filesystems until our reader closes it. No additional locking.
- **Audit query performance under scan** (Edge Case in spec) — the
  `queryDuration` is reported back to the SPA so the operator sees how
  expensive a query was (FR-074). The contracts/client-auditor-additions.md
  documents the cap (sub-1 s p95 at persona-A volume).
- **Audit-of-audit** (FR-106) — the `GET /v1/events` handler is
  explicitly excluded from the audit emitter's scope; it does NOT call
  `auditor.Write` on its own request. Asserted in the system test
  (us3_audit_query_test.go).

**Alternatives considered**:

| Alternative | Why rejected for v1 |
|-------------|---------------------|
| SQLite FTS5 index over JSONL | Adds an index-maintenance loop, additional disk space, and a new failure mode (index drift). FR-127 documents the seam for this in v2. |
| External log backend (Loki / OpenSearch) | Out of scope (§Assumptions trust posture A; no compliance obligations). |
| In-memory bloom filter over partition headers | Premature optimisation at persona-A volume. |

---

## R10 — `client-auditor` `GET /v1/events/export` streaming (FR-125, FR-126)

**Decision**: Streaming endpoint that delegates to `query.Engine.Export(ctx,
filter, format, out)`. The handler:

1. Validates the filter (same 7-day cap as query).
2. Sets headers: `Content-Type: text/csv` or `application/x-ndjson`;
   `Content-Disposition: attachment; filename="audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}"`;
   `X-Content-Type-Options: nosniff`.
3. Calls `engine.Export(ctx, filter, format, w)` which writes chunks
   directly to the `http.ResponseWriter` (a `bufio.Writer` wrapping it
   for ~64 KB chunking + a `Flusher` invocation per N events to keep the
   browser receiving bytes).
4. The CSV encoder writes the header row first per FR-126 column contract,
   then one row per event with `metadata` JSON-encoded into the last cell.
5. The JSONL encoder writes raw on-disk JSONL bytes (lossless 1:1 per
   FR-126); for v1 the encoder reads the raw file lines and re-emits them
   after filtering — no re-marshal, no field reordering. This guarantees
   byte-identity to the on-disk format (verified by SC-006 system-test
   assertion in us3_audit_query_test.go).

**Rationale**:

- Streaming avoids buffering the full result set (FR-084, AC-12).
- CSV column header is the single source of truth — pinned in
  `contracts/client-auditor-additions.md` §CSV Schema.
- JSONL passthrough is the simplest correct shape — re-marshalling
  `audit.Event` would risk subtle field-order or whitespace changes that
  would fail SC-006.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|---------------------|
| Server-side compression (gzip) | The SPA initiates a `window.location` download, so the browser's Accept-Encoding negotiation kicks in automatically; no need for explicit encoding. |
| Excel `.xlsx` export | Out of scope (FR-083 = CSV + JSONL only). |
| Re-marshal JSONL via the `audit.Event` struct | Would lose byte-identity; SC-006 would have to be relaxed. Rejected. |

---

## R11 — Audit retention worker (FR-140..FR-145)

**Decision**: A new `internal/auditor/retention/` package owning a `Worker`
that runs a single-goroutine cleanup loop on a configurable interval
(default 24 h). Configuration: `auditor.retention.{max_age_days (default
90), max_total_size_bytes (default 10 GB), interval (default 24h)}`. The
loop:

1. List partition files under `cfg.OutputDir`. Each file is keyed by its
   date partition (e.g. `2026-04-15.jsonl`). Sort oldest-first.
2. Compute the deletion set: files older than `now() - max_age_days` (age
   eviction); plus, if the remaining total bytes still exceed
   `max_total_size_bytes`, evict oldest-first until under the size cap
   (size eviction).
3. For each file in the deletion set, call `os.Remove`. On success, emit
   a structured INFO log with `reason=max_age|max_size`,
   `partition=<date>`, `path=<full>`, `bytes_deleted=<n>`, `bytes_remaining=<n>`.
4. Increment `auditor_retention_files_deleted_total{reason}` per deletion.
5. On `os.Remove` failure: log at ERROR with the error and the file path,
   continue with the next file. Do NOT crash the worker. The next interval
   re-attempts.

**Rationale**:

- FR-140..FR-145 spell out the contract; the package design follows it
  literally.
- The single-goroutine design is simplest (Constitution II) and matches
  the persona-A scale (10 GB / 90 days = at most ~90 partition files; one
  scan per day is trivial).
- `os.Remove` is the unit of deletion (whole partition file). Mid-file
  truncation is not supported in v1 — operators export critical slices
  before they age out (Edge Case "Retention pressure during incident").
- The query engine (R9) tolerates partition disappearance mid-scan (POSIX
  inode survival), so the retention worker and the query handler can run
  concurrently without coordination.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|---------------|
| File-level fsync of the directory after unlink | Persona A trust posture does not require post-crash retention guarantees. |
| Cron-style external scheduler (Kubernetes CronJob) | Adds external orchestration; in-process goroutine is simpler and matches the existing single-binary deployment. |
| Mid-file truncation + re-write | Operationally fragile (partial-write window) and the JSONL append-only invariant would be violated. |

---

## R12 — Kustomize overlay layout

**Decision**: Single base `deploy/kustomize/dashboard/base/` with the
following resources:

```
deploy/kustomize/dashboard/base/
├── kustomization.yaml
├── dashboard-api-deployment.yaml      # BFF (replicas: 1)
├── dashboard-api-service.yaml         # ClusterIP :8083
├── dashboard-api-configmap.yaml       # config.yaml literal
├── dashboard-static-deployment.yaml   # nginx static (replicas: 1)
├── dashboard-static-service.yaml      # ClusterIP :80
├── networkpolicy-bff.yaml             # ingress: from podSelector role=dashboard-static
                                        # egress: to client-admin:8081, session-manager:8082, client-auditor:8088
├── networkpolicy-static.yaml          # ingress: from Ingress controller
                                        # egress: to dashboard-api:8083
└── ingress.yaml                       # host: dashboard.agentkeeper.local (overridable)
```

Pod-template labels:
- BFF: `app: dashboard-api`, `role: dashboard-bff`,
  `agentkeeper.io/role: internal-service` (so existing backend NetworkPolicies
  that admit `agentkeeper.io/role: internal-service` accept BFF traffic).
- Static: `app: dashboard-static`, `role: dashboard-static`.

The BFF NetworkPolicy uses `podSelector: {matchLabels: {role: dashboard-static}}`
for ingress and three named egress rules (one per backend service). The
backend NetworkPolicies don't need new ingress rules — the BFF's
`agentkeeper.io/role: internal-service` label already matches.

**Rationale**:

- Single replica per container in v1 (FR-009).
- No production overlay layer in v1 — the base IS the deployable unit.
  When a production overlay is added later, the base stays, and a new
  `overlays/production/` subtree composes it (out of scope for this PRD).
- Ingress shape is host-based (dashboard.agentkeeper.local) by default;
  production deployments override the host via Kustomize patches.
- NetworkPolicy is the trust boundary at L3/L4 (FR-006); the operator
  identity headers at L7 are the trust boundary inside the cluster.

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|---------------|
| Combine BFF + static in one Deployment as two containers | Would couple their lifecycles and break the FR-003 split (static-asset HTTP server is "an HTTP server container"). |
| Dual-stack overlays (kind + production) up-front | Over-engineering for v1. |
| Helm chart instead of Kustomize | Repository convention is Kustomize (`deploy/kustomize/<service>/base/` for every existing service). |

---

## R13 — System-test strategy

**Decision**: Six stored Testcontainers tests under
`tests/system/operator_dashboard/`, all default-gated `//go:build system`,
running inside `make test-system`. One test per user story (US-1..US-6).
Shared harness in `shared_test.go`:

1. Spin up `postgres:18-alpine` via the existing `internal/testutil/pgcontainer`.
2. Build + start the four backend service binaries via the existing
   testutil container helpers (`adminctr`, `sessionctr`, `auditorctr`,
   plus a new `dashboardctr` helper if not already present in
   `internal/testutil/`).
3. Spawn `cmd/dashboard-api/dashboard-api` as an `os/exec` subprocess for
   the BFF (testing the actual binary path, not an in-process router) so
   FR-010 / FR-011 / FR-012 are exercised end-to-end.
4. Inject the operator identity via `X-Forwarded-User` / `X-Forwarded-Email`
   headers on every test request.

Per-story test responsibilities:

- **us1_onboarding_test.go** — register → assign role → grant path rule →
  create credentials → create API key. Asserts: paired
  `operator.<verb>` + service-primitive event with shared `correlation_id`
  for every step (FR-153, SC-004); raw API-key string never appears in
  any captured log line, span attribute, audit-event metadata, or response
  body intended for logging (FR-108, SC-005).
- **us2_session_revoke_test.go** — list sessions, single revoke (FR-122,
  FR-054), revoke-all-for-client (FR-055). Asserts: `operator.session.revoke`
  + `session.revoke` paired event; `operator.sessions.revoke_all` with
  `metadata.revoked_count=N`.
- **us3_audit_query_test.go** — seed deterministic event stream, exercise
  every filter from FR-070, exercise CSV + JSONL export, assert 7-day
  cap rejection (FR-071, FR-123), assert no audit-of-audit (FR-106), assert
  CSV column header byte-identity, assert JSONL byte-identity to on-disk.
- **us4_delete_client_test.go** — typed-confirmation path through the BFF
  (the test issues the underlying `DELETE /api/users/{id}` after the typed
  confirmation has been validated client-side; the BFF is what's tested).
  Asserts paired `operator.client.delete` + `client.delete` and cascading
  invariants (existing `client-admin` semantics preserved).
- **us5_identity_propagation_test.go** — three variants: missing header
  → 401 (FR-011); header present → success + downstream audit attribution
  with `actor.type=operator`, `actor.name=<header-value>` (FR-014, FR-107);
  `--dev-operator=alice` mode → success without header + startup-log
  assertion (FR-012). NetworkPolicy ingress/egress denial assertion is a
  Kind-host smoke test under `tests/system/kind/` (a new follow-up issue;
  out of scope for v1's default gate — the Testcontainers test asserts
  the L7 contract).
- **us6_retention_test.go** — synthetic 120-day partition fixture +
  12 GB total bytes; one retention pass MUST delete partitions > 90 days
  AND get total under 10 GB; assert log lines + counter increments;
  failure-on-unlink case continues on next pass (FR-145).

**Rationale**:

- Constitution Principle I + spec SC-009 require each user story to have
  at least one stored Testcontainers system test.
- Default-gating under `//go:build system` (not `//go:build kind`) keeps
  the tests in the existing `make test-system` runtime envelope. The BFF
  is a Go binary inside the existing Testcontainers shape — no new Kind-
  specific tooling needed (010-kind-up-dev's Kind tests are for the
  cluster-bring-up toolchain, not for service behaviour).
- Each test is independently testable per Constitution: bringing up only
  the services that test needs — e.g. us6_retention_test.go does NOT need
  the BFF at all (it tests the auditor in isolation).

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|---------------|
| One mega-test that exercises every story | Violates "each user story is independently testable" + makes failure attribution hard. |
| Playwright / Cypress E2E in addition | Out of scope for v1 (FR-154 names Vitest only); SPA E2E is a v2 follow-up. |
| Default-gated under `//go:build kind` | The BFF is not a Kind-specific behaviour; gating it under `kind` would skip it from `make test-system` and risk regression. |

---

## R14 — Frontend test strategy (FR-154)

**Decision**: Vitest 4 + jsdom + RTL (React Testing Library) +
`user-event` 14 + `jest-dom` matchers. Tests are co-located with source
(`src/api/audit.test.ts`, `src/features/users/DeleteClientModal.test.tsx`,
etc.). Coverage reported via `vitest run --coverage` driven by the
`@vitest/coverage-v8` provider; threshold pinned at 70% line coverage for
components per FR-155 (enforced by `vitest.config.ts`).

The FR-154 catching surface:

| Area | Test file(s) |
|------|--------------|
| SWR + Zod fetcher boundary | `src/api/client.test.ts`, `src/api/users.test.ts`, `src/api/sessions.test.ts`, `src/api/audit.test.ts` — every endpoint round-trips a fixture; invalid payload triggers Mantine notification + raw-payload console log |
| URL filter sync | `src/lib/url-state.test.ts` — bidirectional sync; refresh-survives; invalid URL falls back to defaults |
| Session grouping collapse / expand | `src/features/sessions/SessionsPage.test.tsx`, `src/features/sessions/SessionGroup.test.tsx` |
| Saved-view localStorage round-trip | `src/lib/saved-views.test.ts` — save/list/apply/rename/delete; per-operator key collision; cross-operator isolation |
| Typed-confirmation modal | `src/components/TypedConfirmModal.test.tsx`, `src/features/users/DeleteClientModal.test.tsx` — Confirm button stays disabled until exact match; typo keeps it disabled; clear field re-disables |
| One-time secret-display modal | `src/features/users/OneTimeSecretModal.test.tsx` — Done button gated on checkbox; raw secret dropped from React state on close (`useOneTimeSecret` hook contract) |

**Rationale**:

- FR-021 pins Vitest + jsdom + RTL. The test surface in FR-154 names the
  exact catching set we need.
- Component tests, not E2E, are sufficient for SPA-side invariants
  because the BFF E2E coverage in `tests/system/operator_dashboard/`
  exercises the cross-system contract.
- The 70% line coverage target (FR-155) is the minimum gate; the
  catching surface above will likely push actual coverage higher
  (the typed-confirmation modal, the secret guard, and the URL state
  sync are all small pure functions / hooks with high coverage density).

**Alternatives considered**:

| Alternative | Why rejected |
|-------------|---------------|
| Jest 29 instead of Vitest 4 | FR-021 pins Vitest. Jest's ESM story is still rougher than Vitest's; Vitest is the canonical Vite-companion test runner. |
| Storybook-based visual regression | Out of scope for v1. |
| 100% coverage gate | Would force tests on every Mantine component re-export; FR-155's 70% gate is a coverage floor, not a ceiling. |

---

## Summary — every NEEDS CLARIFICATION resolved

| Area | Resolution | Reference |
|------|-----------|-----------|
| BFF placement | New 5th binary `cmd/dashboard-api/` + `internal/dashboard/` | R1 |
| Backend HTTP client | stdlib `net/http` + `otelhttp.Transport`, no retry, per-call deadline 5 s | R2 |
| Operator identity | Header trust + `--dev-operator` opt-in; OperatorExtractor seam | R3 |
| Two-event audit pattern | Reuse `pkg/audit.NewHTTPAuditor` (BFF stateless — no file sink, no `MultiAuditor`); correlation_id = chi RequestID | R4 |
| Frontend stack | React 19 + TS 5.9 + Vite 7 + Mantine v8 + Tailwind v4 + SWR + Zod v4 + Vitest 4 + ESLint 9 + Prettier 3 | R5 |
| Static-asset container | `nginx:alpine` multi-stage Dockerfile + `envsubst` | R6 |
| `GET /v1/clients` (FR-120) | Cursor pagination on `(created_at DESC, id DESC)` + status multi-value + name ILIKE | R7 |
| `GET /v1/sessions` + `DELETE /v1/sessions/{id}` (FR-121, FR-122) | 7-day time_range cap + cursor on `(client_id ASC, created_at DESC)`; per-session revoke emits operator-attributed audit | R8 |
| `GET /v1/events` (FR-123, FR-124, FR-127) | `internal/auditor/query.FileScanEngine`; cursor + `after_id` semantics; 7-day cap | R9 |
| `GET /v1/events/export` (FR-125, FR-126) | Streaming via `engine.Export(ctx, filter, format, out)`; CSV column contract; JSONL byte-identity | R10 |
| Retention (FR-140..FR-145) | `internal/auditor/retention.Worker`; age + size + interval; failure-contained | R11 |
| Kustomize layout | `deploy/kustomize/dashboard/base/` only in v1; single replica; NP ingress/egress restricted | R12 |
| System tests | Six default-gated Testcontainers tests under `tests/system/operator_dashboard/` | R13 |
| Frontend tests | Vitest + jsdom + RTL + user-event; co-located; 70% line coverage gate | R14 |

There are zero unresolved questions and zero `[NEEDS CLARIFICATION]`
markers. Phase 1 design follows.
