# Contract: Dashboard Configuration Surface

**Feature**: `029-dashboard-kustomize-overlay` | **Date**: 2026-07-02

The dashboard's externalized configuration is the interface between this deployment feature
and the two container images. It has two parts: the **BFF `config.yaml`** (delivered via the
`dashboard-api-config` ConfigMap, FR-009) and the **nginx `DASHBOARD_API_URL`** env
(delivered on the nginx Deployment, D4). Both are changeable without an image rebuild
(SC-005). This contract pins the keys the deployment MUST supply and the settled values;
field *semantics* are owned by #27–#30 (BFF) and #33 (nginx).

---

## 1. BFF ConfigMap — `dashboard-api-config` › `config.yaml`

Mounted read-only at `/etc/agentkeeper/config.yaml`; the BFF is started with
`--config /etc/agentkeeper/config.yaml`. The keys below are the contract this feature is
responsible for; the full file follows the existing `cmd/dashboard-api` config schema.

### 1.1 Upstream backend URLs (FR-009 — retargetable)

| Key | Settled value | Source of truth |
|-----|---------------|-----------------|
| `upstream.client_admin.base_url` | `http://client-admin:8081` | `client-admin` Service |
| `upstream.session_manager.base_url` | `http://session-manager:8082` | `session-manager` Service (**corrected from `:8083`** — FR-014/D2) |
| `downstreams.auditor.base_url` | `http://client-auditor:8088` | `client-auditor` Service (read-path query client) |

`auditor.base_url` (the **write-path** MultiAuditor HTTP sink) stays `""` in the base
(durable file sink only), matching the existing default; an environment may opt in via
overlay.

### 1.2 Operator-identity header names (FR-005 / FR-009 — retargetable)

| Key | Settled value |
|-----|---------------|
| `operator.name_header` | `X-Agentkeeper-Operator-Name` |
| `operator.email_header` | `X-Agentkeeper-Operator-Email` |
| `operator.downstream.name_header` | `X-Agentkeeper-Operator-Name` |
| `operator.downstream.email_header` | `X-Agentkeeper-Operator-Email` |
| `operator.dev.enabled` | `false` (no synthetic identity injected in-cluster) |

These are the header names nginx must preserve end-to-end (they use hyphens, so nginx does
not drop them) and the BFF reads to resolve the acting operator.

### 1.3 Observability (FR-010)

| Key | Settled value |
|-----|---------------|
| `otel.enabled` | `true` |
| `otel.service_name` | `dashboard-api` |
| `otel.metric_exporter` / `otel.trace_exporter` | telemetry exporter/endpoint (base default `stdout`; overlay-tunable) |

### 1.4 Server / health

| Key | Settled value |
|-----|---------------|
| `server.address` | `:8084` (matches container port + Service `dashboard-api`) |
| health endpoints | `/healthz` (liveness), `/readyz` (readiness) — wired to the pod probes |

### 1.5 Change contract (SC-005)

Editing any value in §1.1–§1.3 and rolling the BFF (`kubectl rollout restart deploy/dashboard-api`)
MUST make the running BFF adopt the new value with **no image rebuild**. This is the US4
acceptance behavior.

---

## 2. nginx env — `DASHBOARD_API_URL`

| Field | Settled value | Notes |
|-------|---------------|-------|
| `DASHBOARD_API_URL` | `http://dashboard-api:8084` | Set on the `dashboard-web` Deployment container env. The #33 entrypoint runs `envsubst '${DASHBOARD_API_URL}'` over the nginx template at startup; unset defaults to the same value. Overlay-patchable. |

nginx `location /api/` reverse-proxies to `${DASHBOARD_API_URL}` and passes through
`Host`, `X-Forwarded-For`, `X-Forwarded-Proto`, `X-Forwarded-Host`, `X-Forwarded-Uri` from
the incoming request (FR-005 preservation). This behavior is owned by the #33 image; the
deployment supplies only the env value.

---

## 3. What this feature does NOT own

- The BFF's internal config schema and defaults beyond the keys above (#27–#30).
- The nginx server block / template contents (#33).
- Backend service config (each backend base owns its own ConfigMap).
- TLS material / cert issuance (per-overlay / platform concern, Out of Scope).
