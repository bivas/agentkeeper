# Contract: `dashboard-api` Configuration (Users-slice surface)

**Feature**: `023-bff-users` | **Loader**: `cmd/dashboard-api/config.go` (foundation #30)

The BFF config is owned by the foundation (#30); this slice **consumes** the keys
below and adds none of its own beyond what's listed. Schema follows the repo
convention: viper, `AGENTKEEPER_` env prefix, `.`→`_` replacer, YAML defaults.
Shapes mirror `cmd/secret-broker/config.go` (the existing dual-downstream service).

```yaml
# Downstream services the BFF fans out to (research R1, downstream-calls.md)
client_admin:
  base_url: "http://client-admin:8081"   # AGENTKEEPER_CLIENT_ADMIN_BASE_URL
  timeout: "5s"                            # AGENTKEEPER_CLIENT_ADMIN_TIMEOUT

session_manager:
  base_url: "http://session-manager:8083" # AGENTKEEPER_SESSION_MANAGER_BASE_URL
  timeout: "5s"                            # AGENTKEEPER_SESSION_MANAGER_TIMEOUT

# Inbound operator-identity extraction (foundation #30 / 019 contract).
operator:
  name_header: "X-Agentkeeper-Operator-Name"
  email_header: "X-Agentkeeper-Operator-Email"

# Central auditor HTTP sink for operator-intent events (audit-http-sink.md §5).
# Empty base_url ⇒ file-only fallback (FR-061 preserved).
auditor:
  base_url: ""                             # AGENTKEEPER_AUDITOR_BASE_URL
  timeout: "5s"
  max_attempts: 4

audit:                                     # file sink (durable tier)
  output_dir: "/var/lib/agentkeeper/audit"

server:
  address: ":8084"                         # matches DASHBOARD_API_URL default
  read_timeout: "10s"
  write_timeout: "10s"
  idle_timeout: "120s"
  shutdown_timeout: "30s"

log:
  level: "info"
  encoding: "json"

otel:
  enabled: true
  service_name: "dashboard-api"
  metric_exporter: "stdout"
  trace_exporter: "stdout"

# Active-session count windowing + paging cap (research R8). Slice-specific.
# The session-manager list endpoint REQUIRES start/end and rejects spans > 7 days,
# filtering on created_at — so the count iterates consecutive ≤7-day created_at
# windows back to `lookback`, paging each window up to `max_pages`. Defaults bound
# worst-case work at ceil(720h/168h)=5 windows × 20 pages × 50 = 5000 sessions.
bff:
  active_session_count_lookback: "720h"    # AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_LOOKBACK (created_at horizon, 30d)
  active_session_count_window: "168h"      # AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_WINDOW (per-call span; MUST be ≤ 7d)
  active_session_count_max_pages: 20       # AGENTKEEPER_BFF_ACTIVE_SESSION_COUNT_MAX_PAGES (per-window page cap)
```

## Notes

- `server.address` defaults to `:8084` to match the
  `DASHBOARD_API_URL=http://dashboard-api:8084` pinned by `020-frontend-scaffold`.
- `otel.service_name = "dashboard-api"` so the operator-intent event
  `Source.Service` and trace service name agree.
- The BFF pairs a file `audit` sink (durable) with the optional `auditor` HTTP
  sink via `audit.NewMultiAuditor(file, http)` — identical to `secret-broker`,
  preserving restart safety (the file sink is primary).
- No database config: the BFF stores no data.
- Env override semantics: `AGENTKEEPER_` prefix + `.`→`_` (e.g.
  `AGENTKEEPER_CLIENT_ADMIN_BASE_URL`). `UnmarshalExact` rejects unknown keys
  (matching the broker loader), so any new key MUST be registered with a default.
