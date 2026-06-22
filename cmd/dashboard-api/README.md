# dashboard-api

Operator Dashboard BFF (`:8084`). The sessions slice (`024-bff-sessions`) adds:

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/sessions` | Grouped active sessions by client (read-only; **no audit**) |
| `DELETE` | `/api/sessions/{sessionId}` | Revoke one session; emits operator-intent `session.revoke` audit |

Routes are registered by `internal/dashboard/sessions.RegisterRoutes` under the foundation middleware stack (request-id, operator identity, OTel HTTP).

## Sessions slice config

Viper keys (env prefix `AGENTKEEPER_`, nested with `_`):

| Key | Default | Purpose |
|-----|---------|---------|
| `dashboard.sessions.default_window` | `168h` | Trailing session-list window (must be 7d) |
| `dashboard.sessions.default_group_limit` | `50` | Default client-group page size |
| `dashboard.sessions.max_group_limit` | `200` | Maximum client-group page size |
| `dashboard.sessions.name_resolution_timeout` | `2s` | Best-effort client-admin name lookup; on failure names degrade to `clientId` |
| `upstream.session_manager.base_url` | `http://session-manager:8083` | Session-manager base URL |
| `upstream.session_manager.timeout` | `5s` | Session-manager HTTP timeout |
| `upstream.client_admin.base_url` | `http://client-admin:8081` | Client-admin base URL |
| `upstream.client_admin.timeout` | `5s` | Client-admin HTTP timeout (general upstream calls) |

## Operator-intent audit delivery

Revoke mutations persist audit events via `pkg/audit`:

| Key | Default | Purpose |
|-----|---------|---------|
| `audit.output_dir` | `/var/lib/agentkeeper/audit` | Durable JSONL file sink |
| `audit.max_file_size` | `1073741824` | Rotate when a file exceeds this size |
| `audit.rotate_day_boundary` | `true` | Day-boundary rotation |
| `audit.fsync_per_event` | `true` | Fsync after each event |
| `audit.drain_timeout` | `30s` | Shutdown drain timeout |
| `auditor.base_url` | *(empty)* | When set, wraps file sink with best-effort HTTP sink to client-auditor via `audit.NewMultiAuditor` |
| `auditor.timeout` | `5s` | HTTP sink per-attempt timeout |
| `auditor.max_attempts` | `4` | HTTP sink retry budget |

See `specs/024-bff-sessions/contracts/operator-intent-audit.md` for Event A field rules and emission decision table.
