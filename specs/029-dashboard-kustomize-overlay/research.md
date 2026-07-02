# Phase 0 Research: Dashboard Kustomize Overlay + NetworkPolicy

**Feature**: `029-dashboard-kustomize-overlay` | **Date**: 2026-07-02

The spec contains **no `[NEEDS CLARIFICATION]` markers**. It does, however, explicitly
defer several planning decisions to `/speckit-plan` (directory layout, backend coordinates,
example-overlay customization). This document resolves each by reading the established
repository conventions directly. All findings are grounded in files under
`deploy/kustomize/`, `web/dashboard/`, and `cmd/dashboard-api/`.

---

## D1 — Final directory layout (reconcile vs. duplicate)

**Decision**: Create one reconciled base at `deploy/kustomize/dashboard/base/` shipping
**both** workloads, and **remove** the pre-existing `deploy/kustomize/dashboard-api/base/`.
Add the example overlay at `deploy/kustomize/dashboard/overlays/example/`.

**Rationale**:
- The repository convention is one `deploy/kustomize/<service>/base/` per deployable unit
  with `overlays/` siblings (`client-admin`, `session-manager`, `client-auditor`,
  `secret-broker` + `secret-broker/overlays/openbao/`, `postgres`). The issue names the
  unit "dashboard", and the SPA + BFF are one product deployed together, so a single
  `dashboard/base` matches the convention better than two sibling bases.
- FR-014 forbids leaving two divergent NetworkPolicy definitions. Folding
  `dashboard-api/base` into `dashboard/base` yields exactly one consistent definition.
- Safety verified: `dashboard-api/base` is a **standalone** base. It is *not* referenced by
  `deploy/kustomize/dev/kind/kustomization.yaml` (which composes only postgres + the four
  backend bases + db-secrets + seed-job), by any overlay, or by any `tests/system/kind`
  fixture. Removing it therefore breaks no wiring, and `make kustomize-check` (which renders
  only `secret-broker/overlays/openbao`) stays green.

**Alternatives considered**:
- *Keep `dashboard-api/base` reconciled + add a separate `dashboard-nginx/base` + a
  composite* — rejected: three directories for one product violates YAGNI (Principle II)
  and reintroduces the very split-definition risk FR-014 exists to prevent.
- *Keep `dashboard-api/base` and only add nginx/ingress there* — rejected: the directory
  name would no longer describe its contents (it would hold nginx too), and the issue's
  deliverable is explicitly a "dashboard" base.

---

## D2 — Backend service coordinates (ports/DNS the ConfigMap + NetworkPolicy reference)

**Decision**: Settle the three backend coordinates as in-namespace ClusterIP Services:
- `client-admin` → `http://client-admin:8081`
- `session-manager` → `http://session-manager:8082`
- `client-auditor` → `http://client-auditor:8088`

**Rationale**: Read from the deployed Service definitions —
`deploy/kustomize/client-admin/base/service.yaml` (port 8081),
`deploy/kustomize/session-manager/base/service.yaml` (port **8082**),
`deploy/kustomize/client-auditor/base/service.yaml` (port 8088). The existing
`dashboard-api/base/configmap.yaml` points session-manager at `http://session-manager:8083`,
which does **not** match the deployed Service (8082) — a latent misconfiguration. The
reconciliation (FR-014) corrects it to `:8082`. The pre-existing egress NetworkPolicy also
matches: it already permits client-admin:8081 + client-auditor:8088 but is **missing
session-manager:8082** — added here (FR-006).

**Alternatives considered**:
- *Preserve `:8083` to avoid touching the existing config* — rejected: it is wrong; a BFF
  pointed at :8083 cannot reach session-manager, defeating US4/SC-005 and the aggregation.

---

## D3 — NetworkPolicy posture (the FR-006 / FR-007 / FR-008 reconciliation)

**Decision**: Rewrite the `dashboard-api` NetworkPolicy to:
- `podSelector: {app: dashboard-api}`, `policyTypes: [Ingress, Egress]`.
- **Egress**: client-admin:8081, session-manager:8082, client-auditor:8088, and cluster DNS
  (`kube-system` / `k8s-app: kube-dns`, UDP+TCP 53). Deny all other egress.
- **Ingress**: from `podSelector: {app: dashboard-web}` on port 8084 only. Deny all other
  ingress.

**Rationale**: Mirrors the established two-way policy shape in
`deploy/kustomize/secret-broker/base/networkpolicy.yaml` (Ingress+Egress, per-destination
`to` blocks, explicit DNS block) and `client-auditor/base/networkpolicy.yaml`. The prior
`dashboard-api` policy was **Egress-only** and lacked session-manager — this adds the
missing egress leg and the nginx-only ingress leg (FR-006/FR-007). Label consistency
(FR-008): the BFF pod template already carries `app: dashboard-api` (policy podSelector) and
`agentkeeper.io/role: internal-service` (which `client-auditor`'s own ingress admits, so the
egress leg is not silently blocked by the auditor side); the nginx pod must carry
`app: dashboard-web` (the ingress `from` selector). All selectors resolve to labels the
base actually sets — no silent no-op on a default-deny CNI.

**Alternatives considered**:
- *Select nginx by a bespoke `role:` label instead of `app:`* — rejected: `app:` is the
  repository's primary workload selector and keeps the policy readable and consistent with
  the other bases.

---

## D4 — nginx ↔ BFF wiring and the `DASHBOARD_API_URL` env

**Decision**: The nginx container reads its proxy target from the `DASHBOARD_API_URL`
environment variable set on the nginx Deployment to `http://dashboard-api:8084` (the
in-namespace BFF Service). The BFF's own config (upstream backend URLs, identity header
names, telemetry) is sourced from the `dashboard-api-config` ConfigMap (FR-009).

**Rationale**: The #33 nginx image (`web/dashboard/docker-entrypoint.sh`) runs
`envsubst '${DASHBOARD_API_URL}'` over `nginx.conf.template` at startup, defaulting to
`http://dashboard-api:8084` when unset. Setting the env explicitly on the Deployment makes
the proxy target visible and overlay-patchable without an image rebuild. The nginx→BFF
coordinate is a stable in-namespace Service DNS name, distinct from the BFF's *own* upstream
config which FR-009 scopes to the ConfigMap; keeping them separate avoids conflating the two
config layers (Principle III).

**Alternatives considered**:
- *Put `DASHBOARD_API_URL` in the dashboard ConfigMap and `envFrom`/`configMapKeyRef` it*
  — acceptable but heavier; the single in-namespace value doesn't warrant a ConfigMap round
  trip. Left as a trivial overlay option if an environment ever needs it.
- *Rely on the image default and set nothing* — rejected: an implicit default is less
  auditable and not obviously overlay-patchable.

---

## D5 — Forwarded-identity-header preservation (FR-005)

**Decision**: Rely on the #33 nginx image's `nginx.conf` header handling and ensure the
deployment does not interfere; document the contract in `contracts/configmap.md`.

**Rationale**: `web/dashboard/nginx.conf` already sets `Host`, `X-Forwarded-For`,
`X-Forwarded-Proto`, `X-Forwarded-Host`, `X-Forwarded-Uri` from the *incoming* request
values (pass-through, not clobber) on the `location /api/` proxy block. nginx forwards all
other incoming request headers to the upstream by default, and the operator-identity headers
(`X-Agentkeeper-Operator-Name` / `-Email`) use hyphens — not underscores — so they are not
dropped by nginx's default `underscores_in_headers off`. This satisfies FR-005 end-to-end
at the image layer; the deployment's only responsibility is to deploy that image unmodified
and route the entrypoint through it. Absent-header behavior is well-defined (the BFF's
`operator.dev.enabled: false` default means no synthetic identity is injected — a
non-production entrypoint simply yields no operator, not a crash), matching the edge case.

**Alternatives considered**:
- *Re-declare header handling in a deployment-side ConfigMap-mounted nginx config* —
  rejected: header handling belongs to the image (#33); duplicating it in the deploy layer
  would create a second source of truth and risk drift.

---

## D6 — nginx container security context & filesystem writability

**Decision**: nginx container security context: `allowPrivilegeEscalation: false`,
`capabilities: {drop: [ALL]}`, `runAsNonRoot: true`, and **`readOnlyRootFilesystem: false`**
(no forced `runAsUser`). The BFF container keeps the existing hardened context
(`runAsNonRoot`, `runAsUser: 65534`, `readOnlyRootFilesystem: true`, `drop: [ALL]`).

**Rationale**: The #33 image already declares `USER appuser` (a non-root system user that
owns `/var/cache/nginx`, `/var/run`, `/var/log/nginx`, `/etc/nginx/conf.d`, and the SPA
root). The entrypoint writes the rendered config to `/etc/nginx/conf.d/default.conf` at
startup and nginx writes cache/pid at runtime, so `readOnlyRootFilesystem: true` would break
boot unless those paths are backed by `emptyDir` mounts. The simplest production-grade choice
is to trust the image's non-root user and leave the root FS writable for nginx while still
dropping all capabilities and forbidding privilege escalation. Forcing `runAsUser: 65534`
would fight the image's `appuser` ownership and break writes.

**Alternatives considered**:
- *`readOnlyRootFilesystem: true` + `emptyDir` for `/var/cache/nginx`, `/var/run`,
  `/etc/nginx/conf.d`* — a valid hardening upgrade; noted as an optional follow-up but not
  required for this chunk (keeps the base minimal, Principle II). Recorded in tasks scope
  discussion, deferred.

---

## D7 — nginx reachability under a default-deny CNI

**Decision**: The base NetworkPolicy governs the **BFF only** (FR-006/FR-007). It does
**not** add an ingress policy for the nginx pod; nginx reachability from the cluster's
ingress controller is left to the environment/overlay because the ingress-controller's
namespace/pod labels are environment-specific.

**Rationale**: FR-006/FR-007 scope the least-privilege policy to `dashboard-api`. Adding a
nginx ingress rule would require selecting the ingress controller by a namespace label that
varies per cluster (e.g. `ingress-nginx`, `traefik`, a cloud LB), which would either be
wrong-by-default or overly permissive. Consistent with the repo's other public-edge-free
bases, nginx is left without a restrictive ingress policy in the base; an environment that
runs default-deny for *all* pods can add the controller-specific allow rule in its overlay.
This is documented as an assumption so it is not a silent gap.

**Alternatives considered**:
- *Add a permissive `podSelector: {app: dashboard-web}` ingress allowing all sources* —
  rejected: contradicts least-privilege and adds a policy the spec did not ask for.
- *Guess the ingress-controller namespace label in the base* — rejected: environment-
  specific; belongs in an overlay.

---

## D8 — Example overlay customization (FR-012 / US5)

**Decision**: `dashboard/overlays/example/` composes the base via `resources: [../../base]`
and applies an environment-specific customization: a strategic-merge / JSON patch that sets
the Ingress `host` (e.g. `dashboard.example.com`) plus an illustrative ingress annotation.

**Rationale**: Mirrors `secret-broker/overlays/openbao/kustomization.yaml`
(`resources: [../../base, ...]` + `patches:`). The Ingress host is the canonical
per-environment value (each environment has a distinct entrypoint hostname), so patching it
is the clearest demonstration that the base is overlay-friendly and reused (not duplicated),
satisfying US5's "at least one environment-specific customization" without inventing scope.

**Alternatives considered**:
- *Override a ConfigMap value (e.g. an upstream URL) via `configMapGenerator … behavior:
  merge`* (as `dev/kind` does) — also valid and can be shown as a second example, but the
  Ingress host is the most representative per-environment knob and keeps the overlay small.

---

## D9 — Ingress shape and host-collision avoidance

**Decision**: Base `ingress.yaml` = a single `networking.k8s.io/v1` Ingress named
`dashboard`, routing `pathType: Prefix` `/` to the `dashboard-web` Service on port 8080,
with a base default host placeholder that the example overlay overrides. Position it behind
the platform's trusted reverse proxy (which sets `X-Forwarded-*`).

**Rationale**: FR-011 requires an Ingress entrypoint to nginx. A single prefix rule to the
nginx Service is the minimal correct entrypoint. Making the host an overlay-owned value
(D8) avoids host/path collisions with other namespaced services' entrypoints (edge case),
because each environment picks a non-colliding host in its overlay.

**Alternatives considered**:
- *Hostless (catch-all) Ingress in the base* — workable but risks colliding with other
  catch-all ingresses in a shared namespace; a placeholder host overridden per overlay is
  safer and still renders cleanly.

---

## D10 — Kustomize schema & verification gate

**Decision**: Author manifests for Kustomize v5 (`resources:` list; overlay `patches:` with
`path`/`target`). Keep `make kustomize-check` green (OpenBao-only golden untouched).
Optionally (deferred to tasks) extend `kustomize-check` / add a `//go:build kind` structural
test asserting the dashboard base renders the full resource set.

**Rationale**: The repo pins `kustomize` at `.cache/tools/bin/kustomize` and uses the v5
`labels`/`patches` schema (`dev/kind/kustomization.yaml`, `secret-broker/overlays/openbao`).
`make kustomize-check` diffs only the OpenBao overlay against its golden, so a new,
independent dashboard base cannot regress it. Adding a dashboard golden/render test is a
natural US1/SC-001 gate but is an implementation task, not a plan-time change.

**Alternatives considered**:
- *Wire the dashboard base into `dev/kind` now* — rejected: out of scope (FR-013 — the
  dashboard is deployed alongside, not bundled with, the backend data plane); integration
  composition is owned by epic #16.

---

## Resolved unknowns summary

| # | Question | Resolution |
|---|----------|-----------|
| D1 | Directory layout | Single `dashboard/base` + `overlays/example`; remove `dashboard-api/base` |
| D2 | Backend coordinates | client-admin:8081, session-manager:8082 (fix from 8083), client-auditor:8088 |
| D3 | NetworkPolicy posture | Ingress+Egress; egress→3 backends+DNS; ingress←`app: dashboard-web` only |
| D4 | nginx→BFF wiring | `DASHBOARD_API_URL=http://dashboard-api:8084` env on nginx Deployment |
| D5 | Forwarded headers | Image (#33) preserves them; deploy unmodified; document contract |
| D6 | nginx security context | non-root + drop ALL + no-priv-esc; `readOnlyRootFilesystem: false` |
| D7 | nginx CNI ingress | Base policy governs BFF only; nginx controller-ingress is an overlay concern |
| D8 | Example overlay | Patch Ingress host (+annotation); `resources: [../../base]` |
| D9 | Ingress shape | Single `/` Prefix rule → `dashboard-web:8080`; host overridden per overlay |
| D10 | Kustomize/verification | v5 schema; keep `kustomize-check` green; dashboard render-test deferred to tasks |

No open `NEEDS CLARIFICATION` remain. Ready for Phase 1.
