# Contract: `dashboard-api` BFF HTTP API

**Service**: `dashboard-api` (new fifth service binary, FR-001)
**Listen port**: `8083` (cluster-internal; default; configurable via `dashboard.server.port`)
**Path prefix**: `/api/`
**Authentication**: header trust (FR-010..FR-014); upstream proxy is the SSO authority. `--dev-operator` flag is the dev opt-in (FR-012).

This contract documents the endpoints the BFF exposes to the SPA and the cross-cutting wire conventions. The endpoints proxy to backend services per the matrices below; backend additive endpoints are documented in `client-admin-additions.md`, `session-manager-additions.md`, `client-auditor-additions.md`.

---

## 1. Cross-cutting conventions

### 1.1 Required inbound headers

| Header | Required | Source | Purpose |
|--------|----------|--------|---------|
| `X-Forwarded-User` | YES (production) | upstream proxy | Operator name (FR-010) |
| `X-Forwarded-Email` | NO | upstream proxy | Operator email (FR-010) |

In `--dev-operator=<name>` mode (FR-012), neither header is required; the BFF synthesises identity from the flag.

### 1.2 Outbound headers (BFF → backend)

| Header | Source | Purpose |
|--------|--------|---------|
| `X-Agentkeeper-Operator-Name` | `Operator.Name` from context | Operator attribution for backend audit (FR-014, FR-107) |
| `X-Agentkeeper-Operator-Email` | `Operator.Email` (if non-empty) | Operator attribution metadata |
| `X-Agentkeeper-Correlation-Id` | chi `RequestID` from inbound request | Audit-pair correlation (FR-101) |
| `X-Request-Id` | same as correlation-id | Existing chi RequestID propagation convention |
| `User-Agent` | `dashboard-api/<version>` | Service attribution |

### 1.3 Response envelope

- Success: backend service shapes preserved 1:1 (per FR-024 minimal-fanout). The BFF does NOT remap field names.
- Error: JSON body `{"error":"<sentinel>","message":"<human>"}` with one of the sentinels below.

### 1.4 Error sentinel taxonomy

| HTTP status | `error` sentinel | When |
|-------------|------------------|------|
| 400 | `invalid_request` | Malformed body; invalid query param; cap exceeded (e.g. `time_range > 7d`) |
| 401 | `missing_identity` | Production mode + missing `X-Forwarded-User` (FR-011) |
| 404 | `not_found` | Target entity does not exist OR not visible (e.g. revoked session) |
| 409 | `conflict` | Idempotency violation (e.g. delete a client that has active dependents) |
| 502 | `downstream_unavailable` | Backend returned 5xx after exhausting per-call deadline |
| 504 | `downstream_timeout` | Backend exceeded per-call deadline |
| 500 | `internal_error` | Unexpected server error (audit-emit failures excluded — those are best-effort) |

### 1.5 Operator-intent emission (FR-100..FR-108)

Every mutation handler emits ONE operator-intent event after the downstream call (success OR failure path — FR-104), via `internal/dashboard/operatorintent.Emitter`. The metadata is FR-108-allowlist-validated (see `data-model.md` §1.2).

Read endpoints (FR-105) do **NOT** emit operator-intent events.

The audit-export endpoint (`POST /api/audit/exports`) is the **explicit FR-106 carve-out**: it MUST emit `operator.audit.export` on both success and failure (FR-104) because the export exfiltrates audited data outside the auditor. Metadata is restricted to the FR-108 allowlist (`format`, `filter_summary`); raw filter values and exported event bodies MUST NOT appear in the audit-event payload, structured logs, or OTel span attributes.

---

## 2. Endpoints

### 2.1 `GET /api/me` — Operator profile

| | |
|--|--|
| Description | Returns the resolved operator identity for the SPA header. |
| Operator-intent emit | NO |
| Downstream call | NONE (purely middleware-resolved) |
| Status codes | 200, 401 |

**200 OK response**:

```json
{
  "name": "alice",
  "email": "alice@example.com"
}
```

### 2.2 Users tab

#### `GET /api/users` — List clients

Proxies to `GET /v1/clients` on `client-admin` (FR-120).

| Query param | Type | Default | Notes |
|-------------|------|---------|-------|
| `status` | string (multi) | none | Repeated; one or more of `active` `suspended` `deleted` |
| `name` | string | none | ILIKE substring match |
| `page_size` | int | 50 | 1..200 |
| `cursor` | string | none | base64 cursor from previous response |

**200 OK**: `{"items":[Client], "next_cursor":"..."}`. Filter validation errors → 400 `invalid_request`.

#### `GET /api/users/{id}` — Get client

Proxies to `GET /v1/clients/{id}`. **200 OK** body is the existing `client-admin` Client shape.

#### `POST /api/users` — Register client

Proxies to `POST /v1/clients`. Body and response shapes are passed through.

- **Operator-intent**: emitted on both success and failure (FR-104). `action=operator.client.create`.
- **201 Created** mirrors backend.

#### `DELETE /api/users/{id}` — Delete client

Proxies to `DELETE /v1/clients/{id}` (cascading delete in `client-admin`).

- **Operator-intent**: `action=operator.client.delete` on success and failure.
- **204 No Content** on success.

#### `POST /api/users/{id}/roles/{roleId}` — Assign role

Proxies to `POST /v1/clients/{id}/roles/{roleId}`. Operator-intent: `operator.role.assign`.

#### `DELETE /api/users/{id}/roles/{roleId}` — Revoke role

Proxies to `DELETE /v1/clients/{id}/roles/{roleId}`. Operator-intent: `operator.role.revoke`.

#### `POST /api/users/{id}/path-rules` — Grant path rule

Proxies to `POST /v1/clients/{id}/path-rules`. Operator-intent: `operator.pathrule.grant` with `metadata.path_rule_id`.

#### `DELETE /api/users/{id}/path-rules/{ruleId}` — Revoke path rule

Operator-intent: `operator.pathrule.revoke`.

#### `POST /api/users/{id}/api-keys` — Create API key (one-time-display)

Proxies to `POST /v1/clients/{id}/api-keys` on `session-manager` (FR-031, FR-040).

- **Response 201** body:

  ```json
  {
    "id": "uuid",
    "client_id": "uuid",
    "prefix": "ak_x9k2",
    "raw_key": "ak_x9k2BB6...long_secret",
    "created_at": "2026-05-06T17:00:00Z"
  }
  ```

- The handler MUST log only `id`, `client_id`, `prefix`, `created_at`. The `raw_key` MUST NOT appear in any structured log line, span attribute, or audit event metadata. (FR-108, SC-005.)
- **Operator-intent**: `operator.apikey.create`. Metadata: `api_key_id`, `api_key_prefix`. NEVER `raw_key`.

#### `DELETE /api/users/{id}/api-keys/{keyId}` — Revoke API key

Operator-intent: `operator.apikey.revoke`.

#### `POST /api/users/{id}/credentials` — Create credential (one-time-display)

Same one-time-display contract as `api-keys`. Operator-intent: `operator.credential.create`.

#### `DELETE /api/users/{id}/credentials/{credId}` — Revoke credential

Operator-intent: `operator.credential.revoke`.

### 2.3 Sessions tab

#### `GET /api/sessions` — List sessions

Proxies to `GET /v1/sessions` on `session-manager` (FR-121).

| Query param | Type | Default | Notes |
|-------------|------|---------|-------|
| `time_range` | string | `24h` | Required at backend; max 7 days (FR-071-aligned) |
| `client_id` | string | none | UUID, single value |
| `status` | string (multi) | `active` | One or more of `active` `expired` `revoked` |
| `page_size` | int | 50 | 1..200 |
| `cursor` | string | none | base64 cursor |

**200 OK**: `{"items":[Session], "next_cursor":"..."}`.

#### `DELETE /api/sessions/{id}` — Revoke single session

Proxies to `DELETE /v1/sessions/{sessionId}` (FR-122). Operator-intent: `operator.session.revoke`. **204 No Content** on success; **404** if not found / already revoked.

#### `DELETE /api/sessions/by-client/{clientId}` — Revoke all for client

Wire shape mirrors **spec AC-10 verbatim** (`DELETE
/api/sessions/by-client/{clientId}`). Proxies to the existing
`DELETE /v1/sessions/by-client/{clientId}` on `session-manager`.
Operator-intent: `operator.sessions.revoke_all` with
`metadata.revoked_count`.

- **200 OK** body: `{"revoked_count": N}`.

  Note on response code: the spec AC-10 success criterion is
  "every member session MUST disappear from the active view AND a
  success notification stating `\"Revoked N sessions\"` MUST fire".
  We return `200 + JSON body` rather than `204 + X-Revoked-Count`
  header so the SPA can read `revoked_count` from `response.json()`
  on the same code path it uses for every other successful mutation
  (uniform fetcher boundary; the `204 + custom-header` shape would
  require a parallel branch in `src/api/client.ts`). This choice is
  recorded in `plan.md` Revision History (LLD-1) and is consistent
  with the AC-10 outcome assertions.
- **404** if `clientId` does not exist.
- **204** is NOT returned for this route.

### 2.4 Audit tab

#### `GET /api/audit/events` — Query

Proxies to `GET /v1/events` on `client-auditor` (FR-123, FR-124).

| Query param | Type | Default | Notes |
|-------------|------|---------|-------|
| `time_range` | string | required | `1h` `6h` `24h` `7d` OR `from=...&to=...` |
| `actor_type` | string (multi) | none | `operator` `system` `client` `service` |
| `actor_id` | string | none | exact match |
| `actor_name` | string | none | exact match |
| `action` | string | none | exact match (`operator.client.create`, `client.created`, etc.) |
| `target_type` | string (multi) | none | per `pkg/audit/event.go` types |
| `target_id` | string | none | exact match |
| `target_name` | string | none | exact match |
| `result_status` | string (multi) | none | `success` `error` `denied` |
| `correlation_id` | string | none | exact match — pairs operator-intent + primitive |
| `source_service` | string (multi) | none | `dashboard-api` `client-admin` `session-manager` `secret-broker` `client-auditor` |
| `after_id` | string | none | live-tail cursor (FR-080) — chronological ascending |
| `cursor` | string | none | main pagination cursor (chronological descending) |
| `page_size` | int | 50 | 1..500 |

**200 OK**: `{"items":[AuditEvent], "next_cursor":"...", "query_duration_ms": N}`.

**400 invalid_request** when `time_range > 7d` (FR-071, FR-123).

#### `POST /api/audit/exports` — Export

Proxies to `GET /v1/events/export` on `client-auditor` (FR-125, FR-126), streaming the body through unchanged. Operator-intent: `operator.audit.export`.

| Body field | Type | Notes |
|-----------|------|-------|
| `filter` | object | same shape as `GET /api/audit/events` query params |
| `format` | string | `csv` or `jsonl` |

**200 OK**: streaming body. Headers as documented in `client-auditor-additions.md` §Export.

---

## 3. Server config (`config.yaml`)

```yaml
server:
  port: 8083
  read_header_timeout: 10s
  write_timeout: 60s

identity:
  header_name: X-Forwarded-User      # FR-010 configurable
  email_header_name: X-Forwarded-Email
  dev_operator: ""                   # set via --dev-operator CLI flag (FR-012)

backends:
  client_admin:
    base_url: http://client-admin:8081
    timeout: 5s
  session_manager:
    base_url: http://session-manager:8082
    timeout: 5s
  client_auditor:
    base_url: http://client-auditor:8088
    timeout: 30s                     # higher for audit query / export

auditor:
  base_url: http://client-auditor:8088    # operator-intent emit (FR-103)
  timeout: 5s
  service: dashboard-api
  version: v0.1.0

logging:
  level: info
  format: json

otel:
  enabled: true
  endpoint: ""                        # falls through to OTEL_EXPORTER_OTLP_ENDPOINT
  service_name: dashboard-api
```

Boot order:
1. Load `config.yaml` (viper).
2. Apply CLI flag overrides (`--dev-operator`, `--config`).
3. Build `pkg/audit.NewHTTPAuditor(audit.HTTPConfig{BaseURL: cfg.auditor.base_url, Timeout: cfg.auditor.timeout, Service: cfg.auditor.service})` directly — the BFF is stateless (no `cfg.audit` block, no file sink, no PVC); operator-intent emission is HTTP-only and best-effort. `pkg/audit.MultiAuditor` is intentionally NOT used here because its constructor requires a `*FileWriter` primary (`pkg/audit/multi.go` Cross-Entity Invariant 3) and a file sink would contradict the BFF stateless invariant in `plan.md` §Storage. On `audit.NewHTTPAuditor` construction failure the BFF startup fails fast (it does NOT silently fall back to a no-op auditor — losing operator-intent emission would weaken the FR-100/FR-104 paired-audit guarantee). `cmd/client-admin/main.go::newAuditor` is NOT mirrored byte-for-byte for the same reason: `client-admin` owns service-primitive audit events that MUST be durably persisted to the file sink, whereas the BFF only emits operator-intent events whose durability is provided by the central `client-auditor`'s own file sink one HTTP hop away.
4. Build OTel resources, then chi router with the standard middleware chain.
5. Attach the identity middleware AFTER the chi `RequestID` middleware (so the request_id is available to the identity middleware's startup log path) and BEFORE the route handlers.

---

## 4. Observability

### 4.1 Metrics (OpenTelemetry)

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `dashboard_requests_total` | Counter | `route`, `method`, `status` | Inbound BFF requests |
| `dashboard_request_duration_seconds` | Histogram | `route`, `method` | Inbound latency |
| `dashboard_downstream_requests_total` | Counter | `backend`, `method`, `status` | BFF → backend |
| `dashboard_downstream_request_duration_seconds` | Histogram | `backend`, `method` | BFF → backend |
| `dashboard_operator_intent_emitted_total` | Counter | `action`, `result_status` | Operator-intent emits |
| `dashboard_operator_intent_emit_failures_total` | Counter | `reason` | Audit emit failures (best-effort, do not fail the request) |
| `dashboard_identity_rejections_total` | Counter | `reason` (`missing_header`, `dev_disabled`) | 401 emissions |

### 4.2 Spans

- `dashboard.handler.<route>` — inbound request.
- `dashboard.downstream.<backend>.<method>` — outbound BFF→backend.
- `dashboard.audit.emit_intent` — operator-intent emission.

Every span carries `dashboard.correlation_id` attribute set to the chi RequestID (FR-101).

### 4.3 Logs

Structured JSON via zap; ALL log lines carry `correlation_id` and `operator_name` fields when available. Secret-material redaction MUST be enforced at the call site — there is **no global zap encoder hook** in v1 (the FR-108 boundary is at the type system, see `data-model.md` §1.2).

---

## 5. Catching tests (FR-152, FR-153)

| Test | What it catches |
|------|-----------------|
| `internal/dashboard/identity/middleware_test.go` | Missing-header → 401; dev-flag → bypass; header-name override |
| `internal/dashboard/operatorintent/redaction_test.go` | FR-108 metadata allowlist; raw-secret regex denial |
| `internal/dashboard/transport/http/users_handler_test.go` | One-time-secret path: 1× emission, 0× log of `raw_key`, 0× span attribute of `raw_key` |
| `internal/dashboard/transport/http/sessions_handler_test.go` | Revoke + revoke-all paths emit operator-intent on both success and downstream failure (FR-104) |
| `internal/dashboard/transport/http/audit_handler_test.go` | 7-day cap rejection; export streaming; CSV/JSONL switch |
| `tests/system/operator_dashboard/us1_onboarding_test.go` | Full onboarding journey + paired audit + redaction (FR-153, SC-004, SC-005) |

---

## 6. Migration impact

- **Old dashboard binary**: there is none — this is a new feature.
- **Old dashboard frontend**: there is none.
- **Backend impact**: new endpoints only (additive). Existing endpoints unchanged. See `client-admin-additions.md`, `session-manager-additions.md`, `client-auditor-additions.md`.
- **Configuration impact**: each existing service gains an additive read of `X-Agentkeeper-Operator-Name`/`-Email` headers (no config change).
