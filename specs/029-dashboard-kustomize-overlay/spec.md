# Feature Specification: Operator Dashboard — Kubernetes Deployment (nginx + BFF) + NetworkPolicy

**Feature Branch**: `029-dashboard-kustomize-overlay`

**Created**: 2026-07-02

**Status**: Draft

**Input**: GitHub issue #37 — `[deploy] Kustomize overlay + NetworkPolicy for dashboard (chunk 7.8a)` (Parent epic #16, chunk 7.8, PRD refs FR-005, FR-006, FR-009). Depends on #33 (dashboard Dockerfile / nginx image) and #27–#30 (the `dashboard-api` Go BFF). Deploys **only** the two dashboard containers; running against real data additionally requires the existing backend service overlays plus a secret provider and Postgres in the same namespace (see the end-to-end integration note on #16).

## Overview

This feature adds the Kubernetes deployment for the Operator Dashboard's two containers, following the repository's established `deploy/kustomize/<service>/base/` + `overlays/` convention:

- a **static web server (nginx)** that serves the dashboard single-page app (SPA) and reverse-proxies `/api/*` requests to the dashboard's backend-for-frontend, and
- the **`dashboard-api` Go BFF**, the read-only aggregation service the SPA calls.

The deliverable is a self-contained kustomize base for the dashboard plus at least one example per-environment overlay. The base ships both workloads, a Service for each, a ConfigMap that drives the BFF's upstream backend URLs and operator-identity header names, a NetworkPolicy that tightly constrains the BFF's network reach (egress to only the three backend services, ingress only from the nginx pod), and an Ingress that provides the external entrypoint behind the platform's trusted reverse proxy.

This is a **deployment-topology** feature: it does not build the container images (that is `#33` for nginx and `#27–#30` for the BFF) and it does not deploy the backend services, the secret provider, or Postgres — those are separate, already-existing overlays deployed alongside this one in the same namespace. Single replica per container is acceptable in this version.

## User Scenarios & Testing *(mandatory)*

### User Story 1 — Platform engineer deploys the dashboard to a namespace (Priority: P1)

A platform engineer applies the dashboard kustomize base (or an environment overlay) into the target namespace. `kustomize build` renders cleanly, every resource the base references is present, and both containers — the nginx static server and the `dashboard-api` BFF — come up and reach Ready as single-replica workloads. The engineer now has a running dashboard deployment in the cluster.

**Why this priority**: This is the headline deliverable and the foundation for every other story. Without a base that renders and applies cleanly and brings both containers to Ready, there is nothing to reach, secure, configure, or promote across environments. It is the minimum viable slice.

**Independent Test**: From a clean checkout, run a kustomize build of the dashboard base and of the example overlay and confirm both succeed (exit 0) and emit the full expected resource set (both Deployments, both Services, the ConfigMap, the NetworkPolicy, and the Ingress) with no dangling or unlisted resources. Apply the base into a namespace that already contains the backend services and confirm both dashboard containers reach Ready with one replica each.

**Acceptance Scenarios**:

1. **Given** a clean checkout, **When** the engineer runs a kustomize build of the dashboard base, **Then** it exits 0 and renders every resource the base declares — the nginx Deployment, the `dashboard-api` Deployment, a Service for each, the ConfigMap, the NetworkPolicy, and the Ingress — with no missing or unreferenced resources.
2. **Given** a namespace that already contains the backend services, **When** the engineer applies the dashboard base, **Then** both the nginx and the `dashboard-api` workloads reach Ready with a single replica each.
3. **Given** the base follows the repository convention, **When** it is built, **Then** every resource is pinned to the same namespace as the other service bases and no resource is silently dropped from the kustomization resource list.

---

### User Story 2 — Operator reaches the dashboard through the entrypoint (Priority: P1)

An operator opens the dashboard through its external entrypoint. The nginx server returns the SPA's static assets, and every `/api/*` call the SPA makes is reverse-proxied to the `dashboard-api` BFF. The operator-identity headers that the platform's trusted upstream reverse proxy attaches (`X-Forwarded-*` and the operator name/email headers) are preserved end-to-end so the BFF can resolve who is acting.

**Why this priority**: A deployment that no one can reach — or that loses operator identity at the proxy hop — delivers no value. Wiring the entrypoint → nginx → BFF path and preserving forwarded identity headers is what turns "pods are Ready" into "the dashboard works". It is co-equal with US1 as the MVP.

**Independent Test**: With the dashboard deployed, request the SPA root through the entrypoint and confirm the static app is served; issue an `/api/*` request and confirm it is proxied to the BFF and returns the BFF's response; inspect the request the BFF receives and confirm the `X-Forwarded-*` and operator-identity headers set upstream arrive intact.

**Acceptance Scenarios**:

1. **Given** the dashboard is deployed, **When** an operator requests the SPA root through the entrypoint, **Then** the nginx server returns the SPA static assets.
2. **Given** the SPA is loaded, **When** it issues an `/api/*` request, **Then** nginx reverse-proxies it to the `dashboard-api` BFF and returns the BFF's response.
3. **Given** the platform's trusted upstream reverse proxy has set `X-Forwarded-*` and operator-identity headers, **When** a request traverses the entrypoint and nginx to the BFF, **Then** those headers are preserved unchanged so the BFF resolves the operator identity.
4. **Given** the BFF exposes health and readiness endpoints, **When** the platform probes them, **Then** liveness and readiness are reported so orchestration can gate traffic on Ready.

---

### User Story 3 — Security engineer verifies the BFF's network is locked down (Priority: P2)

A security engineer confirms the dashboard's NetworkPolicy enforces least privilege for the BFF: `dashboard-api` may make egress connections only to the three backend services it aggregates (client-admin, session-manager, client-auditor) plus cluster DNS, and may receive ingress only from the nginx pod. Any other egress from the BFF and any other ingress to it is denied.

**Why this priority**: The BFF holds a privileged position — it fans out to multiple backends on behalf of operators — so constraining its blast radius is a first-class requirement (FR-006) and a constitution security gate. It ranks just below the MVP because the dashboard is deployable and usable before the policy is proven, but it must be verified before the feature is complete.

**Independent Test**: In a cluster whose CNI enforces NetworkPolicies, confirm from the `dashboard-api` pod that connections to each of the three backend services and to DNS succeed, that a connection to any other pod/namespace is refused, and that a connection to `dashboard-api` from a pod other than nginx is refused while the connection from nginx succeeds.

**Acceptance Scenarios**:

1. **Given** the NetworkPolicy is applied, **When** the `dashboard-api` pod initiates egress to client-admin, session-manager, or client-auditor, **Then** the connection is permitted.
2. **Given** the NetworkPolicy is applied, **When** the `dashboard-api` pod initiates egress to any destination other than the three backend services and DNS, **Then** the connection is denied.
3. **Given** the NetworkPolicy is applied, **When** the nginx pod connects to `dashboard-api`, **Then** the connection is permitted; **And** when any other pod connects to `dashboard-api`, the connection is denied.
4. **Given** the policy and the pod labels it selects on, **When** the base is built, **Then** the labels the policy requires are present on the workloads it targets so the policy is internally consistent (not a silent no-op).

---

### User Story 4 — Operator platform team retargets backends and identity headers via config (Priority: P2)

A platform team points the dashboard at a different set of backend endpoints, or renames the operator-identity headers, by editing the dashboard's ConfigMap — with no image rebuild. The BFF reads its upstream backend URLs, its operator-identity header names, and its telemetry endpoint from the ConfigMap.

**Why this priority**: Environment portability depends on configuration being externalized. Hard-coding upstream URLs or header names into an image would make every environment a rebuild. This is important but ranks below the MVP because a single default configuration is enough to demonstrate the dashboard working.

**Independent Test**: Change an upstream backend URL and an operator-identity header name in the ConfigMap only (no image change), roll the BFF, and confirm the BFF uses the new upstream and the new header name.

**Acceptance Scenarios**:

1. **Given** the dashboard base, **When** the platform team inspects it, **Then** the BFF's upstream backend URLs (client-admin, session-manager, client-auditor), its operator-identity header names, and its telemetry endpoint are all sourced from the ConfigMap.
2. **Given** a running dashboard, **When** the team edits only the ConfigMap to change an upstream URL or an identity header name and rolls the BFF, **Then** the BFF adopts the new value without any image rebuild.

---

### User Story 5 — Release engineer promotes the dashboard across environments (Priority: P3)

A release engineer uses at least one provided example overlay to customize the dashboard base for a specific environment (for example, an environment-specific entrypoint host or configuration value), demonstrating the base is overlay-friendly and ready to be promoted across environments.

**Why this priority**: Per-environment overlays are the intended long-term operating model, but a single example overlay is sufficient to prove the base composes correctly. It is the least essential slice because the base alone (US1) is already deployable.

**Independent Test**: Build the example overlay on top of the base, confirm it renders cleanly (exit 0), and confirm it customizes at least one environment-specific value relative to the base.

**Acceptance Scenarios**:

1. **Given** the dashboard base, **When** the release engineer builds the provided example overlay, **Then** it renders cleanly and applies at least one environment-specific customization on top of the base.
2. **Given** the example overlay, **When** it is built, **Then** it reuses the base's resources rather than duplicating them, following the repository's `overlays/` pattern.

---

### Edge Cases

- **Existing `dashboard-api` base reconciliation**: A `deploy/kustomize/dashboard-api/base/` already exists whose egress NetworkPolicy today permits client-admin and client-auditor (plus DNS) but **not** session-manager, and which has no nginx-only ingress restriction. This feature MUST reconcile that prior state into a single, consistent dashboard deployment matching the FR-006 posture (egress to all three backends; ingress only from nginx) rather than leaving two divergent definitions.
- **Default-deny CNI / label drift**: On a cluster with a default-deny CNI, a NetworkPolicy that selects on labels the workloads do not carry silently blocks all traffic. The base MUST keep the policy's selectors and the workloads' labels internally consistent so the dashboard is reachable and the BFF can reach its backends.
- **Forwarded-header integrity**: nginx MUST preserve the operator-identity / `X-Forwarded-*` headers set by the trusted upstream reverse proxy (neither strip nor blindly clobber them) so identity is not lost or forgeable at the proxy hop; behavior when those headers are absent (e.g., a non-production entrypoint) is well-defined rather than a crash.
- **Kustomize resource-list drift**: A resource file present on disk but not listed in the kustomization (or vice versa) MUST cause the build/verification to fail loudly rather than silently ship an incomplete deployment.
- **Backends absent from the namespace**: If the three backend services are not deployed in the same namespace, the BFF still starts but its aggregated API calls fail; this is an integration-composition concern owned by the parent epic, and this feature's scope is the dashboard topology only.
- **Entrypoint host/path collisions**: The Ingress entrypoint MUST route the dashboard without colliding with other services' entrypoints in the same namespace.

## Requirements *(mandatory)*

### Functional Requirements

Each requirement notes the issue "Done when" item or PRD reference it satisfies.

- **FR-001** *(Done-when: all base resources present)*: The feature MUST provide a kustomize base for the dashboard that ships both dashboard workloads — the nginx static server and the `dashboard-api` BFF — plus a Service for each workload, a ConfigMap, a NetworkPolicy, and an Ingress entrypoint, following the repository's `deploy/kustomize/<service>/base/` + `overlays/` convention.
- **FR-002** *(Done-when: `kustomize build` clean)*: `kustomize build` of the dashboard base MUST succeed with a zero exit code and MUST render every resource the base ships, with every on-disk resource listed in the kustomization and no unreferenced or missing resources.
- **FR-003** *(PRD FR-009)*: Each dashboard container MUST run as a single replica in this version; multi-replica / high-availability topologies are out of scope here.
- **FR-004** *(Done-when: nginx → dashboard-api proxy wired)*: The nginx workload MUST serve the SPA static assets and MUST reverse-proxy `/api/*` requests to the `dashboard-api` service.
- **FR-005** *(Done-when: `X-Forwarded-*` preserved; PRD FR-005)*: The request path from the external entrypoint through nginx to the BFF MUST preserve the `X-Forwarded-*` and operator-identity headers set by the platform's trusted upstream reverse proxy, so the BFF can resolve the acting operator; nginx MUST NOT drop or blindly overwrite those headers.
- **FR-006** *(PRD FR-006)*: The NetworkPolicy MUST restrict `dashboard-api` **egress** to only the three backend services it aggregates — client-admin, session-manager, and client-auditor — plus cluster DNS, and MUST deny all other egress from `dashboard-api`.
- **FR-007** *(PRD FR-006)*: The NetworkPolicy MUST restrict `dashboard-api` **ingress** to only the nginx pod, and MUST deny ingress from any other source.
- **FR-008**: The workload labels that the NetworkPolicy selects on MUST be present on the workloads the policy targets, so the policy is internally consistent and not a silent no-op on a default-deny CNI.
- **FR-009** *(Done-when: ConfigMap drives upstream URLs + identity header names)*: The BFF's upstream backend URLs (client-admin, session-manager, client-auditor), its operator-identity header names, and its telemetry (OTel) endpoint MUST be sourced from the ConfigMap, changeable without rebuilding any container image.
- **FR-010**: The `dashboard-api` workload MUST expose liveness (`/healthz`) and readiness (`/readyz`) endpoints wired to the platform's probes, and MUST be configured for OpenTelemetry observability, so orchestration gates traffic on readiness and the service is observable in production (PRD FR-007 / constitution Principle V).
- **FR-011** *(Build list: `ingress.yaml`)*: The base MUST provide an Ingress that is the dashboard's external entrypoint, routing external traffic to the nginx service and sitting behind the platform's trusted reverse proxy that sets `X-Forwarded-*`.
- **FR-012** *(Done-when: at least one example overlay)*: The feature MUST provide at least one per-environment example overlay that builds cleanly on top of the base and applies at least one environment-specific customization, reusing the base's resources rather than duplicating them.
- **FR-013** *(issue Note / scope)*: The dashboard base MUST deploy only the nginx and `dashboard-api` workloads; it MUST NOT bundle the backend services, the secret provider, or Postgres, which are deployed as separate overlays in the same namespace.
- **FR-014**: The feature MUST reconcile the pre-existing `dashboard-api` deployment definition into the dashboard base so there is a single, consistent dashboard deployment matching FR-006/FR-007 (rather than two divergent NetworkPolicy definitions), and MUST leave the repository's existing kustomize verification (e.g. `make kustomize-check`) green.

### Key Entities

- **Dashboard kustomize base** — the source of truth for the dashboard's in-cluster topology; ships both workloads, both Services, the ConfigMap, the NetworkPolicy, and the Ingress, following the repository's `deploy/kustomize/<service>/base/` shape.
- **nginx static server (workload)** — serves the SPA static assets and reverse-proxies `/api/*` to the BFF; the only permitted ingress source for `dashboard-api`.
- **`dashboard-api` BFF (workload)** — the read-only aggregation service the SPA calls; egress-restricted to the three backend services + DNS; exposes health/readiness and emits telemetry.
- **Dashboard ConfigMap** — externalized configuration for the BFF: upstream backend URLs, operator-identity header names, and telemetry endpoint; the unit of per-environment configuration change without image rebuilds.
- **Dashboard NetworkPolicy** — the least-privilege posture for `dashboard-api`: egress to only client-admin, session-manager, client-auditor, and DNS; ingress only from nginx.
- **Dashboard Ingress (entrypoint)** — the external entrypoint routing to the nginx service, positioned behind the platform's trusted reverse proxy that sets `X-Forwarded-*`.
- **Example environment overlay** — a per-environment overlay that composes on top of the base and demonstrates environment-specific customization.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: `kustomize build` of both the dashboard base and the example overlay exits 0 and emits the complete expected resource set (both Deployments, both Services, the ConfigMap, the NetworkPolicy, and the Ingress) with no missing or unreferenced resources — 100% of the "Done when" base resources present.
- **SC-002**: After applying the base into a namespace that contains the backend services, both dashboard containers reach Ready with a single replica each within a standard rollout timeout.
- **SC-003**: A request to the SPA root through the entrypoint returns the static app, an `/api/*` request is proxied to the BFF and returns the BFF's response, and the `X-Forwarded-*` / operator-identity headers set upstream arrive at the BFF intact in 100% of proxied requests.
- **SC-004**: With the NetworkPolicy applied on a policy-enforcing CNI, the `dashboard-api` pod reaches exactly the three backend services and DNS (allowed), every other egress destination is refused, ingress to `dashboard-api` succeeds only from the nginx pod, and every other ingress source is refused — verified by both an allowed-connection and a denied-connection test for each direction.
- **SC-005**: Changing an upstream backend URL or an operator-identity header name requires editing only the ConfigMap (no image rebuild), and the running BFF reflects the changed value after a roll.
- **SC-006**: At least one example overlay builds cleanly on the base and applies at least one environment-specific customization, and the repository's existing kustomize verification gate remains green after this feature lands.

## Assumptions

- **Images already exist (not built here)**: The nginx image (with the SPA assets and proxy configuration) is delivered by #33, and the `dashboard-api` image is delivered by #27–#30. This feature only defines how those images are deployed, not how they are built.
- **Existing `dashboard-api` base is reconciled, not duplicated**: A `deploy/kustomize/dashboard-api/base/` already exists (deployment, service, configmap, networkpolicy). This feature consolidates the dashboard deployment into the `dashboard` base described by the issue and reconciles the NetworkPolicy to the FR-006/FR-007 posture; the exact final directory layout (a single `dashboard/base/` vs. retaining a reconciled `dashboard-api` base plus an nginx sibling) is a planning decision, provided the end state is a single consistent deployment that satisfies the requirements.
- **Backends, secret provider, and Postgres are deployed separately**: Running the dashboard against real data requires the existing client-admin, session-manager, client-auditor, and secret-broker overlays plus a secret provider and Postgres in the same namespace (per the issue Note and epic #16). Those are out of scope for this feature and assumed present at integration time.
- **Policy-enforcing CNI**: The target cluster runs a CNI that enforces NetworkPolicies (a default-deny posture, consistent with the existing service bases). On a cluster that ignores NetworkPolicies, the egress/ingress restrictions are declarative-only.
- **Trusted upstream reverse proxy sets identity**: A trusted reverse proxy in front of the Ingress sets `X-Forwarded-*` and the operator-identity headers; the dashboard consumes those forwarded headers per the established operator-identity foundation. The identity header names are configurable (FR-009).
- **Namespace convention**: The dashboard base pins the same namespace as the other service bases (the repository's `agentkeeper` namespace), consistent with the existing kustomize convention.
- **Backend service coordinates settled in planning**: The exact backend service ports/DNS names the ConfigMap and NetworkPolicy reference are settled during planning to match the deployed backend services; this spec references the three backends by role, not by pinned port.
- **Kustomize + kubectl are the deployment tooling**: Deployment follows the repository's existing kustomize-based flow (`kubectl apply -k` / `kustomize build`); no new deployment tooling (Helm chart, operator) is introduced here.

## Dependencies

- **#33 (dashboard Dockerfile / nginx image)** — provides the nginx image and SPA assets this base deploys.
- **#27–#30 (`dashboard-api` BFF)** — provides the BFF image, its config surface (upstream URLs, identity header names, telemetry), and its `/healthz` / `/readyz` endpoints.
- **Existing `deploy/kustomize/<service>/base/` + `overlays/` convention** (established in `010-kind-up-dev`) — the pattern this base and overlay follow, including the namespace pin and the existing kustomize verification gate.
- **Existing `deploy/kustomize/dashboard-api/base/`** — the prior partial definition this feature reconciles into a single consistent dashboard deployment.
- **Operator-identity foundation** (forwarded `X-Forwarded-*` / operator headers) — the identity mechanism nginx must preserve and the BFF resolves.
- **Parent epic #16 / PRD FR-005, FR-006, FR-009** — the requirements this chunk (7.8a) satisfies.

## Out of Scope

- Building the nginx or `dashboard-api` container images (owned by #33 and #27–#30).
- Deploying the backend services, the secret provider, or Postgres (separate existing overlays; integration composition is owned by epic #16).
- The dashboard SPA and BFF application logic itself (owned by the dashboard/BFF feature chunks).
- Multi-replica / high-availability topologies, autoscaling, and pod-disruption budgets for the dashboard (single replica is acceptable in this version per FR-009).
- TLS certificate issuance / termination policy beyond providing the entrypoint (any environment-specific TLS is a per-overlay concern settled outside this base).
- A production Helm chart or an `agentkeeper` operator for the dashboard.
