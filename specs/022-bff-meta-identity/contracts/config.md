# Contract: `dashboard-api` Configuration Schema

**Feature**: `022-bff-meta-identity` | **File**: `cmd/dashboard-api/config.go` | **Loader**: viper (YAML + `AGENTKEEPER_` env overrides, `.`→`_` replacer) — mirrors `cmd/client-admin/config.go`

The BFF is stateless: **no `database` and no `audit`/`auditor` blocks** (it owns no data and emits no audit events in this slice).

---

## YAML schema (defaults shown)

```yaml
server:
  address:          ":8084"
  read_timeout:     10s
  write_timeout:    10s
  idle_timeout:     120s
  shutdown_timeout: 30s

operator:
  name_header:  "X-Agentkeeper-Operator-Name"    # inbound (FR-002)
  email_header: "X-Agentkeeper-Operator-Email"   # inbound (FR-002)
  downstream:
    name_header:  "X-Agentkeeper-Operator-Name"  # outbound (FR-009/010)
    email_header: "X-Agentkeeper-Operator-Email" # outbound (FR-009/010)
  dev:
    enabled: false   # false = production mode (reject identity-less requests)
    name:    ""      # REQUIRED non-blank when enabled (FR-005)
    email:   ""      # optional

upstream:
  client_admin:
    base_url: "http://client-admin:8081"   # REQUIRED non-blank (FR-007)
    timeout:  5s                            # clamp/validate to [1s, 30s]

log:
  level:    info
  encoding: json

otel:
  enabled:         true
  service_name:    dashboard-api
  metric_exporter: stdout
  trace_exporter:  stdout
```

---

## Environment overrides

| Key | Env var | Default |
|---|---|---|
| `server.address` | `AGENTKEEPER_SERVER_ADDRESS` | `:8084` |
| `operator.name_header` | `AGENTKEEPER_OPERATOR_NAME_HEADER` | `X-Agentkeeper-Operator-Name` |
| `operator.email_header` | `AGENTKEEPER_OPERATOR_EMAIL_HEADER` | `X-Agentkeeper-Operator-Email` |
| `operator.downstream.name_header` | `AGENTKEEPER_OPERATOR_DOWNSTREAM_NAME_HEADER` | `X-Agentkeeper-Operator-Name` |
| `operator.downstream.email_header` | `AGENTKEEPER_OPERATOR_DOWNSTREAM_EMAIL_HEADER` | `X-Agentkeeper-Operator-Email` |
| `operator.dev.enabled` | `AGENTKEEPER_OPERATOR_DEV_ENABLED` | `false` |
| `operator.dev.name` | `AGENTKEEPER_OPERATOR_DEV_NAME` | `""` |
| `operator.dev.email` | `AGENTKEEPER_OPERATOR_DEV_EMAIL` | `""` |
| `upstream.client_admin.base_url` | `AGENTKEEPER_UPSTREAM_CLIENT_ADMIN_BASE_URL` | `http://client-admin:8081` |
| `upstream.client_admin.timeout` | `AGENTKEEPER_UPSTREAM_CLIENT_ADMIN_TIMEOUT` | `5s` |
| `log.level` / `log.encoding` | `AGENTKEEPER_LOG_LEVEL` / `_ENCODING` | `info` / `json` |
| `otel.*` | `AGENTKEEPER_OTEL_*` | see above |

---

## Startup validation (fail-fast)

| Rule | Error |
|---|---|
| `operator.dev.enabled=true` ⇒ `operator.dev.name` non-blank | `dev operator enabled but operator.dev.name is blank` |
| `upstream.client_admin.base_url` non-blank & parseable URL | `upstream.client_admin.base_url is required` |
| `1s ≤ upstream.client_admin.timeout ≤ 30s` | `upstream.client_admin.timeout out of range` |

---

## Sample files shipped with this feature

- `deploy/dashboard-api-config.yaml` — local/sample config.
- `deploy/kustomize/dashboard-api/base/configmap.yaml` — the same schema as a ConfigMap.
- `deploy/kustomize/dashboard-api/base/{deployment,service,kustomization}.yaml` — Deployment (EXPOSE 8084, `/healthz` liveness, `/readyz` readiness) + Service on 8084 named `dashboard-api` (the name the SPA nginx proxies to).
