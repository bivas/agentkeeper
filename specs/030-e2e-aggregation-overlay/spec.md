# Feature Specification: End-to-End Kubernetes Aggregation Overlay — Dashboard + 4 Services + Postgres, File (default) or OpenBao Secret Provider

**Feature Branch**: `030-e2e-aggregation-overlay`

**Created**: 2026-07-02

**Status**: Draft

**Input**: GitHub issue #40 — `[deploy] End-to-end k8s aggregation overlay — dashboard + 4 services + Postgres, file (default) or OpenBao secret provider` (Parent epic #16 — completion / end-to-end integration). Depends on #37 (dashboard base, already specified as `specs/029-dashboard-kustomize-overlay/`) and #27–#36. Goal: run the whole platform on **real data, all in Kubernetes**, with a **swappable secret provider — file by default, OpenBao opt-in**.

## Overview

Every other sub-issue of epic #16 ships a component; **none brings the whole stack up together**. Today no overlay composes the operator dashboard, the four backend services (client-admin, session-manager, client-auditor, secret-broker), a secret provider, and Postgres into a single namespace that runs on real data. This feature delivers that end-to-end aggregation.

The platform MUST support **both** secret providers, with the **default deployment using the file provider** and **OpenBao opt-in**:

- The `secret-broker` already supports both at the code/config level via `provider.type: "file" | "openbao"` (issue #15). **No code change is needed** — this is purely a **deployment / overlay** concern.
- **Default (file provider):** lightweight — no OpenBao server and no cert-manager. Mirrors how the existing DEV-only `deploy/kustomize/dev/kind/` already runs the four services + Postgres + seed-job on the file provider, but **additionally includes the dashboard**.
- **OpenBao (opt-in):** swaps the broker to its `secret-broker/overlays/openbao` overlay **and** adds a net-new OpenBao server workload plus cert-manager (≥ v1.13).

This is a **deployment-topology and integration** feature. It does not build container images, does not change service application code, and does not introduce new secret-provider behavior; it composes the already-existing service bases, the dashboard base (#37), and Postgres into an end-to-end deployable stack with a clean deployment-time provider switch, a one-command bring-up on kind, and a live-data end-to-end smoke check. Single replica per container is acceptable in this version.

## User Scenarios & Testing *(mandatory)*

### User Story 1 — Platform engineer brings the full stack up on the file default (Priority: P1)

A platform engineer runs the default one-command bring-up (`make e2e-up`) against a local kind cluster. The default aggregation overlay composes the dashboard, all four backend services, and Postgres in a single namespace on the **file** secret provider — with no OpenBao server and no cert-manager required. Every workload reaches Ready as a single replica, and the dashboard is reachable through its entrypoint.

**Why this priority**: This is the headline deliverable — the first time the whole platform runs together in Kubernetes on real data. Without a default overlay that renders, applies, and comes up cleanly, there is nothing to exercise end-to-end, no provider to switch, and no live-data smoke to run. It is the minimum viable slice.

**Independent Test**: From a clean checkout, run a kustomize build of the default (file) aggregation overlay and confirm it exits 0 and emits the composed resource set for the dashboard + four services + Postgres with no missing or unreferenced resources; then run `make e2e-up` against a kind cluster and confirm every workload reaches Ready with a single replica each and the dashboard responds through its entrypoint — all without any OpenBao server or cert-manager present.

**Acceptance Scenarios**:

1. **Given** a clean checkout, **When** the engineer builds the default (file) aggregation overlay, **Then** it exits 0 and renders the composed stack — Postgres, client-admin, session-manager, client-auditor, secret-broker (file provider), and the dashboard — with every on-disk resource listed and no missing or unreferenced resources.
2. **Given** a kind cluster with the required images loaded, **When** the engineer runs `make e2e-up`, **Then** the full stack is applied, every workload reaches Ready with a single replica, and no OpenBao server or cert-manager is required on this path.
3. **Given** the stack is up, **When** the engineer opens the dashboard through its entrypoint, **Then** the dashboard is reachable and served.
4. **Given** the default overlay, **When** it is built, **Then** the secret-broker is configured for the **file** provider (`provider.type: file`) with no OpenBao coordinates.

---

### User Story 2 — Operator performs an end-to-end mutation and the audit trail is verifiable on the file default (Priority: P1)

With the default (file) stack running, an operator registers a client through the dashboard UI / BFF, creates credentials (an API key) for it — the resulting secret is stored via the secret-broker into the active (file) provider — and the secret can then be resolved back through the secret-broker. The action produces a **paired operator + service audit event** in client-auditor sharing a single `correlation_id`. This is the live-data analogue of the #38 Testcontainers end-to-end test.

**Why this priority**: A stack that comes up but cannot complete a real mutation-to-audit round trip proves nothing about integration. Demonstrating "dashboard action → secret stored via broker → secret resolved → correlated audit pair present" is what turns "pods are Ready" into "the platform works end-to-end on real data". It is co-equal with US1 as the MVP.

**Independent Test**: On the running file-default stack, register a client through the dashboard/BFF, create an API key for it, resolve the resulting secret through the secret-broker, and then query client-auditor to confirm a paired operator-initiated and service-initiated audit event exists with a matching `correlation_id`.

**Acceptance Scenarios**:

1. **Given** the file-default stack is running, **When** an operator registers a client and creates an API key through the dashboard/BFF, **Then** the credential's secret is stored via the secret-broker into the file provider.
2. **Given** a stored secret, **When** it is requested through the secret-broker, **Then** the secret-broker resolves and returns it from the active provider.
3. **Given** the operator-initiated mutation and the downstream service action, **When** client-auditor is queried, **Then** it contains a paired operator audit event and service audit event that share a single `correlation_id`.

---

### User Story 3 — Platform engineer opts into the OpenBao provider variant (Priority: P2)

A platform engineer selects the OpenBao provider as a clean deployment-time switch (`make e2e-up PROVIDER=openbao`). The OpenBao variant overlay swaps the secret-broker to its `secret-broker/overlays/openbao` overlay and **additionally** stands up a net-new OpenBao server workload (the workload behind the `openbao` Service the overlay targets), initializes and unseals it, and configures its JWT auth backend and policy so it accepts the broker's cert-manager-issued JWT. The cert-manager ≥ v1.13 prerequisite is declared and documented. The same end-to-end smoke round trip is validated on this variant.

**Why this priority**: Supporting OpenBao is an explicit platform requirement, but it is opt-in and rides on top of the working default stack. It ranks below the MVP because the platform is deployable, usable, and demonstrable on the file default before OpenBao is proven — yet the switch and the OpenBao server must work before the feature is complete.

**Independent Test**: On a cluster with cert-manager ≥ v1.13, run `make e2e-up PROVIDER=openbao`, confirm the OpenBao server workload comes up and is initialized/unsealed with a JWT auth mount and policy, confirm the secret-broker uses the OpenBao overlay, and run the same mutation → store → resolve → correlated-audit-pair smoke check against the OpenBao-backed stack.

**Acceptance Scenarios**:

1. **Given** a cluster with cert-manager ≥ v1.13, **When** the engineer runs `make e2e-up PROVIDER=openbao`, **Then** the OpenBao variant overlay is applied: the secret-broker uses its OpenBao overlay and a net-new OpenBao server workload is deployed.
2. **Given** the OpenBao server workload, **When** bring-up completes, **Then** OpenBao is initialized and unsealed and its JWT auth backend and policy are configured to accept the broker's cert-manager-issued JWT.
3. **Given** the OpenBao-backed stack, **When** the end-to-end smoke check runs, **Then** the mutation → secret stored/resolved → correlated audit-pair round trip succeeds against OpenBao.
4. **Given** the two provider paths, **When** the engineer selects a provider, **Then** provider selection is a single deployment-time switch that defaults to the file provider when no provider is specified.

---

### User Story 4 — Security engineer verifies NetworkPolicies compose with no connectivity gaps (Priority: P2)

A security engineer confirms that when the component overlays are composed, their NetworkPolicies interoperate with no gaps and no over-permission: the dashboard's egress policy (#37), the service ingress policies, and — on the OpenBao variant — the broker→OpenBao egress policy all compose so that every required connection is permitted and everything else remains denied, on both the file and OpenBao variants.

**Why this priority**: Composing multiple independently-authored NetworkPolicies is where connectivity silently breaks (a required path denied) or silently over-permits (a path that should be denied). Verifying the composed posture is a first-class security gate, but it ranks below the MVP because the stack is demonstrable before the composition is formally proven — and it must be verified before completion.

**Independent Test**: On a policy-enforcing CNI, bring up each variant and confirm from the relevant pods that every required connection (dashboard→backends, nginx→BFF, services→Postgres, and on the OpenBao variant broker→OpenBao) succeeds while representative disallowed connections are refused — with no required path broken by policy composition.

**Acceptance Scenarios**:

1. **Given** the composed file-default stack on a policy-enforcing CNI, **When** the required connections are exercised, **Then** every required connection (dashboard egress to its backends, ingress from nginx to the BFF, and service-to-Postgres) is permitted and other connections are denied.
2. **Given** the composed OpenBao variant, **When** the required connections are exercised, **Then** the broker→OpenBao egress path is additionally permitted and composes with the existing policies without opening any unintended path.
3. **Given** the composed overlays, **When** they are built and applied, **Then** no required connectivity path is dropped by policy composition (no silent gap).

---

### User Story 5 — Operator identity is wired for dev and documented for production (Priority: P3)

An operator interacts with the dashboard in the local/dev deployment where identity is supplied by the dashboard-api's `--dev-operator=<name>` mechanism, and the deployment documents how to switch to a real `oauth2-proxy` that sets `X-Forwarded-User` in production. Throughout, nginx preserves the `X-Forwarded-*` headers end-to-end so operator identity is not lost at the proxy hop.

**Why this priority**: The end-to-end smoke needs an acting operator identity, and the platform must have a credible production identity story — but a single dev-operator default is sufficient to demonstrate the stack, so the production oauth2-proxy path can be a documented reference rather than a deployed component in this version.

**Independent Test**: On the running stack, confirm the dashboard resolves an operator identity via the `--dev-operator` value in dev, confirm `X-Forwarded-*` headers set upstream arrive intact at the BFF, and confirm the deployment documents the oauth2-proxy reference for a real `X-Forwarded-User`.

**Acceptance Scenarios**:

1. **Given** the dev deployment, **When** an operator acts through the dashboard, **Then** the acting operator identity is resolved from the dashboard-api `--dev-operator=<name>` value.
2. **Given** a request traversing the entrypoint and nginx to the BFF, **When** upstream `X-Forwarded-*` headers are present, **Then** nginx preserves them unchanged so identity reaches the BFF.
3. **Given** the deployment documentation, **When** a platform team plans production, **Then** the reference for wiring `oauth2-proxy` to supply a real `X-Forwarded-User` is documented.

---

### Edge Cases

- **Provider switch leakage**: Selecting the file provider MUST NOT pull in any OpenBao server, cert-manager dependency, or OpenBao broker configuration; selecting OpenBao MUST NOT leave the broker pointed at the file provider. The switch must be all-or-nothing per variant, with the file provider as the default when none is specified.
- **OpenBao not initialized/unsealed**: If the OpenBao server workload is present but not yet initialized/unsealed (or its JWT auth mount/policy is not yet configured), the broker cannot resolve secrets; bring-up MUST sequence init/unseal/auth-config before the smoke check runs rather than racing it.
- **cert-manager absent on the OpenBao path**: The OpenBao variant requires cert-manager ≥ v1.13; if it is absent, the variant's mTLS/JWT issuance cannot be provisioned — this prerequisite MUST be declared and documented so the failure is understood rather than mysterious.
- **NetworkPolicy composition gap**: When independently-authored policies are composed, a required path (e.g., dashboard→a backend, or broker→OpenBao) MUST NOT be silently denied, and no unintended path may be opened; the composed posture must be verifiable in both variants.
- **Images not loaded into kind**: `make e2e-up` depends on the required images being available to the cluster; if an image is missing, bring-up MUST fail loudly at load/apply rather than leave a partially-Ready stack.
- **Dependencies absent (dashboard/services/Postgres bases)**: This feature composes existing bases; if a referenced base is missing or renders dirty, the aggregation build MUST fail loudly rather than ship an incomplete stack.
- **Kustomize resource-list drift**: A resource file present on disk but not listed in an overlay's kustomization (or vice versa) MUST cause the build/verification to fail rather than silently ship an incomplete deployment.

## Requirements *(mandatory)*

### Functional Requirements

Each requirement notes the issue "Done when" item or task-breakdown reference it satisfies.

- **FR-001** *(Done-when: default (file) aggregation overlay; issue task A)*: The feature MUST provide a default aggregation overlay that composes the dashboard (#37), all four backend services (client-admin, session-manager, client-auditor, secret-broker on the file provider), and Postgres into a single namespace, reusing the existing service bases rather than duplicating them.
- **FR-002** *(Done-when: `kustomize build` clean; issue task A)*: `kustomize build` of the default aggregation overlay MUST succeed with a zero exit code and render every composed resource, with every on-disk resource listed in its kustomization and no unreferenced or missing resources.
- **FR-003** *(Done-when: no OpenBao/cert-manager on default; issue task A)*: The default (file) path MUST NOT require an OpenBao server or cert-manager; the secret-broker on this path MUST be configured for the file provider (`provider.type: file`).
- **FR-004** *(issue task A / PRD FR-009)*: Each workload in the aggregated stack MUST run as a single replica in this version; multi-replica / high-availability topologies are out of scope here.
- **FR-005** *(Done-when: dashboard reachable)*: The dashboard MUST be reachable through its entrypoint when the aggregated stack is running.
- **FR-006** *(Done-when: OpenBao variant overlay; issue task B)*: The feature MUST provide an opt-in OpenBao variant overlay that swaps the secret-broker to its `secret-broker/overlays/openbao` overlay and **adds a net-new OpenBao server workload** (the workload behind the `openbao` Service the broker overlay targets).
- **FR-007** *(Done-when: OpenBao init/unseal + JWT auth mount/policy; issue task B)*: The OpenBao variant MUST initialize and unseal the OpenBao server and configure its JWT auth backend and policy so it accepts the secret-broker's cert-manager-issued JWT.
- **FR-008** *(Done-when: cert-manager prerequisite documented; issue task B)*: The OpenBao variant MUST declare and document its cert-manager ≥ v1.13 prerequisite.
- **FR-009** *(Done-when: clean deployment-time provider switch, default = file)*: Provider selection MUST be a clean deployment-time switch that defaults to the file provider and selects the OpenBao variant only when explicitly requested, with no cross-contamination between the two paths.
- **FR-010** *(Done-when: `--dev-operator` / oauth2-proxy wired; issue task C)*: The deployment MUST wire operator identity for local/dev via the dashboard-api `--dev-operator=<name>` mechanism and MUST document the `oauth2-proxy` reference for supplying a real `X-Forwarded-User` in production.
- **FR-011** *(Done-when: `X-Forwarded-*` preserved; issue task C)*: The request path from the entrypoint through nginx to the BFF MUST preserve the `X-Forwarded-*` operator-identity headers so the acting operator is resolvable end-to-end.
- **FR-012** *(Done-when: NetworkPolicies compose with no gaps; issue task C)*: The composed NetworkPolicies across the component overlays MUST interoperate with no connectivity gaps and no unintended open paths, on both the file and OpenBao variants (including the dashboard egress, service ingress, and — on OpenBao — the broker→OpenBao egress).
- **FR-013** *(Done-when: `make e2e-up` brings the stack up on kind; issue task C)*: The feature MUST provide a one-command bring-up (`make e2e-up`, default = file) with an opt-in variant selector (e.g. `make e2e-up PROVIDER=openbao`) that loads images into kind, applies the selected overlay, waits for readiness, (on OpenBao) unseals, and seeds.
- **FR-014** *(Done-when: end-to-end smoke on file default; issue task C)*: The feature MUST provide an end-to-end smoke check that, on the file default, registers a client through the dashboard/BFF, creates a credential/API key (secret stored via the secret-broker in the active provider), resolves the secret via the secret-broker, and confirms a paired operator + service audit event in client-auditor sharing a single `correlation_id`.
- **FR-015** *(Done-when: OpenBao variant validated; issue task C)*: The end-to-end smoke check MUST also be validated against the OpenBao variant.
- **FR-016** *(issue "Current state" / scope)*: The feature MUST NOT modify service application code or introduce new secret-provider behavior; it composes existing bases and configuration, treating the file/OpenBao provider support already shipped in the secret-broker (issue #15) as given.
- **FR-017** *(issue "To build" / repository convention)*: The aggregation overlays MUST leave the repository's existing kustomize verification gate green and follow the established `deploy/kustomize/` composition convention.

### Key Entities

- **Default (file) aggregation overlay** — the source of truth for the end-to-end stack on the file provider: composes the dashboard, four services, and Postgres in one namespace; no OpenBao/cert-manager.
- **OpenBao variant overlay** — the opt-in composition that swaps the broker to its OpenBao overlay and adds the OpenBao server workload; requires cert-manager ≥ v1.13.
- **OpenBao server workload** — the net-new workload (behind the `openbao` Service) that must be initialized, unsealed, and configured with a JWT auth mount and policy accepting the broker's cert-manager-issued JWT.
- **Provider switch** — the deployment-time selector (default = file; `PROVIDER=openbao` opt-in) that determines which variant is applied, with no cross-contamination.
- **`make e2e-up` bring-up** — the one-command orchestration: load images → apply overlay → wait-ready → (OpenBao) unseal → seed.
- **End-to-end smoke check** — the live-data round trip: dashboard mutation → secret stored via broker → secret resolved → correlated operator + service audit pair present; validated on both variants.
- **Composed NetworkPolicy posture** — the union of the component overlays' NetworkPolicies that must permit every required path and deny everything else, in both variants.
- **Operator identity wiring** — `--dev-operator=<name>` for dev plus the documented oauth2-proxy reference for production; nginx preserves `X-Forwarded-*`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Building the default (file) aggregation overlay exits 0 and emits the complete composed resource set (dashboard + four services + Postgres) with no missing or unreferenced resources — 100% of the composed bases present.
- **SC-002**: `make e2e-up` (default file) brings the full stack up on kind with every workload reaching Ready at a single replica within a standard rollout timeout, using no OpenBao server and no cert-manager.
- **SC-003**: On the running file-default stack, the end-to-end smoke round trip — register a client through the dashboard → create a credential (secret stored via the broker) → resolve the secret via the broker → observe a correlated operator + service audit pair in client-auditor — passes with a single matching `correlation_id`.
- **SC-004**: `make e2e-up PROVIDER=openbao` brings the OpenBao variant up on a cert-manager ≥ v1.13 cluster with the OpenBao server initialized, unsealed, and JWT-auth-configured, the broker using its OpenBao overlay, and the same end-to-end smoke round trip passing.
- **SC-005**: Selecting a provider is a single deployment-time switch: the default (no selector) is the file provider, `PROVIDER=openbao` selects OpenBao, and neither path leaks the other's dependencies (no OpenBao/cert-manager on the file path; no file-provider broker config on the OpenBao path).
- **SC-006**: On a policy-enforcing CNI, every required connection in both variants is permitted (dashboard→backends, nginx→BFF, services→Postgres, and broker→OpenBao on the OpenBao variant) and representative disallowed connections are refused — no required path is dropped by policy composition.
- **SC-007**: The dashboard is reachable through its entrypoint, the acting operator identity is resolved via `--dev-operator` in dev, the `oauth2-proxy` production reference is documented, and `X-Forwarded-*` headers set upstream arrive at the BFF intact.
- **SC-008**: The repository's existing kustomize verification gate remains green after this feature lands.

## Assumptions

- **No service code changes**: The secret-broker already supports both providers via `provider.type: "file" | "openbao"` (issue #15); this feature is a deployment/overlay concern only and introduces no new provider behavior or application code changes.
- **Existing bases are reused, not rebuilt**: The four service bases (`deploy/kustomize/{client-admin,session-manager,client-auditor,secret-broker}/base/`), the Postgres base, the `secret-broker/overlays/openbao` overlay, and the dashboard base (#37) already exist and are composed by this feature rather than re-authored.
- **Overlay layout is a planning decision**: The exact directory layout for the aggregation overlays (e.g. a new `deploy/kustomize/e2e/{file,openbao}/` tree vs. extending `deploy/kustomize/dev/kind/` to include the dashboard) is settled during planning; this spec references the overlays by role, not by pinned path.
- **kind + kustomize + kubectl tooling**: Bring-up follows the repository's existing kind-based flow (`make` targets, `kubectl apply -k` / `kustomize build`); no new deployment tooling (Helm, an operator) is introduced.
- **Policy-enforcing CNI at verification time**: NetworkPolicy composition is verified on a CNI that enforces policies; on a non-enforcing CNI the restrictions are declarative-only.
- **cert-manager availability for OpenBao**: The OpenBao variant assumes cert-manager ≥ v1.13 is (or can be) installed; it is not required on the file default path.
- **Single replica is acceptable**: Single replica per container is acceptable in this version (PRD FR-009); HA/autoscaling is out of scope.
- **Dev-operator identity for the smoke check**: The end-to-end smoke uses the `--dev-operator` identity in dev; the production oauth2-proxy path is a documented reference, not a deployed component in this version.
- **Live-data analogue of #38**: The end-to-end smoke is the live-cluster analogue of the #38 Testcontainers test and asserts the same mutation → store/resolve → correlated audit-pair invariant.

## Dependencies

- **#37 (dashboard base)** — already specified as `specs/029-dashboard-kustomize-overlay/`; provides the dashboard (nginx + `dashboard-api` BFF) base, its egress NetworkPolicy, and the `X-Forwarded-*` / operator-identity handling this overlay composes. *(Note: this feature and #37 share the numeric prefix `029` on disk because #37's spec was created in a linked worktree and was not visible to the sequential-numbering scan when this feature branch was created; the two are distinct features with distinct branches, spec directories, and worktrees.)*
- **#27–#36** — the dashboard-api BFF, the service overlays, and the supporting chunks this stack composes.
- **#15 (secret-broker file/OpenBao provider support)** — the `provider.type: "file" | "openbao"` capability this feature selects between at deploy time (no code change required here).
- **Existing `deploy/kustomize/dev/kind/`** — the DEV-only file-provider aggregation of the four services + Postgres + seed-job that this feature builds on (adding the dashboard) or mirrors.
- **Existing `secret-broker/overlays/openbao`** — configures the broker to reach OpenBao at `https://openbao:8200` (configmap + cert-manager mTLS + egress NetworkPolicy); the OpenBao variant pairs this with the net-new OpenBao server workload.
- **#38 (end-to-end Testcontainers test)** — the invariant this feature's live-cluster smoke check mirrors.
- **cert-manager ≥ v1.13** — prerequisite for the OpenBao variant only.
- **Parent epic #16** — the completion / end-to-end integration goal this feature satisfies.

## Out of Scope

- Building or changing any container images, and any change to service application code or secret-provider behavior (provider support already shipped in #15).
- Authoring the dashboard base, the service bases, the Postgres base, or the `secret-broker/overlays/openbao` overlay (owned by #37, #27–#36, and prior features); this feature only composes them.
- Multi-replica / high-availability topologies, autoscaling, and pod-disruption budgets (single replica acceptable per FR-004).
- Deploying a production `oauth2-proxy` (only the reference wiring is documented in this version) and any production identity-provider integration.
- Production-grade OpenBao operations beyond init/unseal and JWT auth mount/policy needed for the smoke (e.g. HA OpenBao, auto-unseal via a cloud KMS, backup/restore).
- Non-kind target environments and any cloud-specific ingress/TLS issuance beyond providing the entrypoint.
