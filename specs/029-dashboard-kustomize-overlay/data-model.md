# Phase 1 Data Model: Dashboard Deployment Topology

**Feature**: `029-dashboard-kustomize-overlay` | **Date**: 2026-07-02

This is a deployment-topology feature, so the "entities" are Kubernetes resources in the
`dashboard/base` kustomization and the label/selector relationships that bind them. There is
no application data schema. Each entity below lists its key fields and the invariants
(validation rules) the base MUST satisfy — these invariants are the acceptance surface for
US1/US3 and the FR-002/FR-008/FR-014 gates.

All resources are pinned to namespace **`agentkeeper`** via the base kustomization.

---

## Entity: nginx static server — Deployment `dashboard-web`

| Field | Value / Rule |
|-------|--------------|
| `kind` / `apiVersion` | `Deployment` / `apps/v1` |
| `metadata.name` | `dashboard-web` |
| `spec.replicas` | `1` (FR-003) |
| `spec.selector.matchLabels` | `{app: dashboard-web}` |
| `spec.template.metadata.labels` | MUST include `app: dashboard-web` (the label the NetworkPolicy ingress `from` selects — FR-008) |
| container image | nginx image from #33 (`imagePullPolicy: IfNotPresent`), `EXPOSE 8080` |
| container port | `http` = `8080` |
| env | `DASHBOARD_API_URL = http://dashboard-api:8084` (D4) |
| securityContext | `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: [ALL]`, `readOnlyRootFilesystem: false` (D6) |
| probes | HTTP GET `/` (or the SPA index) on `:8080` for liveness/readiness (nginx serves static assets; no dedicated health path in the image) |

**Relationships**: fronted by Service `dashboard-web`; is the *only* permitted ingress
source for `dashboard-api` (NetworkPolicy). Proxies `/api/*` to Service `dashboard-api`.

---

## Entity: dashboard-api BFF — Deployment `dashboard-api`

| Field | Value / Rule |
|-------|--------------|
| `kind` / `apiVersion` | `Deployment` / `apps/v1` |
| `metadata.name` | `dashboard-api` |
| `spec.replicas` | `1` (FR-003) |
| `spec.selector.matchLabels` | `{app: dashboard-api}` |
| `spec.template.metadata.labels` | MUST include `app: dashboard-api` (NetworkPolicy podSelector), `role: dashboard-bff`, and `agentkeeper.io/role: internal-service` (admitted by `client-auditor`'s ingress so the egress leg is not blocked — FR-008) |
| container image | `dashboard-api` image from #27–#30, `command: [dashboard-api]`, `args: [--config, /etc/agentkeeper/config.yaml]` |
| container port | `http` = `8084` |
| securityContext | `runAsNonRoot: true`, `runAsUser/runAsGroup/fsGroup: 65534`, `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem: true`, `capabilities.drop: [ALL]` |
| livenessProbe | HTTP GET `/healthz` on `http` (FR-010) |
| readinessProbe | HTTP GET `/readyz` on `http` (FR-010) |
| volume | `config` ← ConfigMap `dashboard-api-config` mounted read-only at `/etc/agentkeeper` |

**Relationships**: fronted by Service `dashboard-api`; egress-restricted by the
NetworkPolicy; reads config from ConfigMap `dashboard-api-config`.

---

## Entity: Service `dashboard-web`

| Field | Value / Rule |
|-------|--------------|
| `type` | `ClusterIP` |
| `selector` | `{app: dashboard-web}` |
| port | `http` `8080` → `targetPort: http` |

**Relationships**: backend target of the Ingress; selects the nginx pod.

---

## Entity: Service `dashboard-api`

| Field | Value / Rule |
|-------|--------------|
| `type` | `ClusterIP` |
| `selector` | `{app: dashboard-api}` |
| port | `http` `8084` → `targetPort: http` |

**Relationships**: proxy target of nginx (`DASHBOARD_API_URL`); selects the BFF pod.

---

## Entity: ConfigMap `dashboard-api-config`

Single `config.yaml` key consumed by the BFF. Config surface + settled values are specified
in [`contracts/configmap.md`](./contracts/configmap.md). Invariants (FR-009):

- `upstream.client_admin.base_url` = `http://client-admin:8081`
- `upstream.session_manager.base_url` = `http://session-manager:8082` (**corrected** from the
  pre-existing `:8083` — D2/FR-014)
- `downstreams.auditor.base_url` = `http://client-auditor:8088`
- `operator.name_header` / `operator.email_header` = operator-identity header names
- `otel.*` = telemetry endpoint/exporter config (FR-010)
- Changing any value requires editing only this ConfigMap, no image rebuild (SC-005).

---

## Entity: NetworkPolicy `dashboard-api`

| Field | Value / Rule |
|-------|--------------|
| `podSelector` | `{app: dashboard-api}` |
| `policyTypes` | `[Ingress, Egress]` |
| **ingress[0].from** | `podSelector: {app: dashboard-web}` — port `8084` (FR-007) |
| **egress[0]** | `podSelector: {app: client-admin}` — port `8081` (FR-006) |
| **egress[1]** | `podSelector: {app: session-manager}` — port `8082` (FR-006; **added** — D2) |
| **egress[2]** | `podSelector: {app: client-auditor}` — port `8088` (FR-006) |
| **egress[3]** | `namespaceSelector kube-system` + `podSelector k8s-app: kube-dns` — UDP+TCP `53` |

**Invariants (FR-008 — internal consistency, no silent no-op)**:
- Every selector above resolves to a label present on a workload in the base:
  `app: dashboard-api` (BFF), `app: dashboard-web` (nginx), and the three backend `app:`
  labels (owned by the backend bases deployed alongside).
- Denies all egress except the four listed destinations, and all ingress except nginx.

---

## Entity: Ingress `dashboard`

| Field | Value / Rule |
|-------|--------------|
| `apiVersion` | `networking.k8s.io/v1` |
| `metadata.name` | `dashboard` |
| rule | `http.paths[0]`: `pathType: Prefix`, `path: /` → Service `dashboard-web` port `8080` (FR-011) |
| host | base placeholder host, overridden per environment in the overlay (D8/D9) |

**Relationships**: external entrypoint; sits behind the platform's trusted reverse proxy
that sets `X-Forwarded-*`; routes to nginx.

---

## Entity: Kustomization (base) + example overlay

| Field | Value / Rule |
|-------|--------------|
| base `namespace` | `agentkeeper` |
| base `resources` | MUST list **exactly** the 7 files above (2 Deployments, 2 Services, ConfigMap, NetworkPolicy, Ingress) — every on-disk file listed, none missing (FR-002) |
| overlay `resources` | `[../../base]` (reuse, not duplicate — US5) |
| overlay customization | ≥1 environment-specific patch (Ingress host — D8) |

---

## Cross-resource label/selector contract (the FR-008 consistency graph)

```text
Ingress dashboard ──host/path──▶ Service dashboard-web {app: dashboard-web}
                                        │ selects
                                        ▼
                              Deployment dashboard-web (pod: app=dashboard-web)
                                        │ proxy /api/* via DASHBOARD_API_URL
                                        ▼
NetworkPolicy dashboard-api.ingress.from {app: dashboard-web}  ← must match nginx pod label
                                        ▼
Service dashboard-api {app: dashboard-api} ──selects──▶ Deployment dashboard-api (pod: app=dashboard-api)
                                        │ egress (NetworkPolicy)
        ┌───────────────────────────────┼───────────────────────────────┐
        ▼                               ▼                               ▼
 client-admin:8081            session-manager:8082            client-auditor:8088  (+ DNS)
 {app: client-admin}          {app: session-manager}          {app: client-auditor}
                                                        (BFF also carries agentkeeper.io/role:
                                                         internal-service → admitted by auditor ingress)
```

Every arrow's selector label is emitted by a workload the deployment controls or by an
adjacent backend base, so the policy is internally consistent and not a default-deny no-op.
