# Implementation Plan: Operator Dashboard — Kubernetes Deployment (nginx + BFF) + NetworkPolicy

**Branch**: `029-dashboard-kustomize-overlay` | **Date**: 2026-07-02 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/029-dashboard-kustomize-overlay/spec.md`

## Summary

Add the Kubernetes deployment topology for the Operator Dashboard's two containers as a
self-contained kustomize base plus one example environment overlay, following the
repository's established `deploy/kustomize/<service>/base/` + `overlays/` convention.

The base ships the **nginx static server** (serves the SPA and reverse-proxies `/api/*`
to the BFF), the **`dashboard-api` Go BFF**, a Service for each workload, a ConfigMap that
drives the BFF's upstream backend URLs / operator-identity header names / telemetry
endpoint, a NetworkPolicy that constrains the BFF to egress only to the three backend
services (client-admin, session-manager, client-auditor) + DNS and ingress only from the
nginx pod, and an Ingress entrypoint routing external traffic to nginx behind the
platform's trusted reverse proxy.

Technical approach: consolidate the pre-existing, partial `deploy/kustomize/dashboard-api/base/`
into a single reconciled `deploy/kustomize/dashboard/base/` (removing the divergent
`dashboard-api` base per FR-014), add the nginx workload/Service/Ingress, tighten the
NetworkPolicy to the FR-006/FR-007 posture, and provide `deploy/kustomize/dashboard/overlays/example/`
that composes the base and applies at least one environment-specific customization. No
container images are built here and no backend/secret-provider/Postgres overlays are
bundled — this is a deployment-topology feature only.

## Technical Context

**Language/Version**: N/A for runtime code — this feature ships Kubernetes YAML manifests
authored for **Kustomize v5** (`labels`/`patches` schema, not deprecated
`commonLabels`/`patchesStrategicMerge`). The pinned `kustomize` binary lives at
`.cache/tools/bin/kustomize` (installed via `make tools`). Verification-only Go test code
uses Go 1.26+ with `testify` (matches the existing `tests/system/kind` harness).

**Primary Dependencies**: Kustomize v5 + `kubectl apply -k`; the existing repo kustomize
bases for `client-admin`, `session-manager`, `client-auditor` (backend coordinates the
ConfigMap/NetworkPolicy reference); the nginx image from #33 (`web/dashboard/` — listens
on `:8080`, reads `DASHBOARD_API_URL` env, preserves `X-Forwarded-*`) and the
`dashboard-api` image from #27–#30 (`cmd/dashboard-api` — listens on `:8084`, reads
`/etc/agentkeeper/config.yaml`, exposes `/healthz` + `/readyz`, emits OTel).

**Storage**: N/A. The dashboard workloads are stateless (nginx serves baked-in SPA assets;
the BFF is a read-only aggregator). No PVC is introduced by this feature. (Backend
services own their own Postgres/PVC via separate overlays.)

**Testing**: `kustomize build` structural assertions for US1 (base renders every declared
resource, no on-disk/resource-list drift) and US5 (example overlay renders on the base) —
runnable without a cluster; plus `//go:build kind` system tests (testify) mirroring
`tests/system/kind/` for US2 (entrypoint → nginx → BFF proxy + forwarded-header
preservation), US3 (NetworkPolicy egress/ingress allow-and-deny on a policy-enforcing
CNI), and US4 (ConfigMap-driven retarget without image rebuild). The existing
`make kustomize-check` golden gate (currently OpenBao-only) MUST remain green.

**Target Platform**: Kubernetes (namespace `agentkeeper`), consistent with the other
service bases. NetworkPolicy enforcement assumes a policy-enforcing CNI (default-deny
posture, as the existing bases already assume). On a CNI that ignores NetworkPolicies the
egress/ingress restrictions are declarative-only.

**Project Type**: Deployment / infrastructure (kustomize manifests). No application source
change; the BFF and SPA application logic are owned by other chunks.

**Performance Goals**: N/A (single replica per container per FR-003; no throughput/latency
target introduced by the deployment topology itself).

**Constraints**: Single replica per workload (FR-003); namespace pinned to `agentkeeper`
(assumption); NetworkPolicy selectors and workload labels MUST stay internally consistent
so the policy is not a silent no-op on default-deny (FR-008); every on-disk resource file
MUST be listed in its kustomization and vice-versa (FR-002); the reconciliation MUST leave
a single consistent dashboard deployment, not two divergent NetworkPolicy definitions
(FR-014).

**Scale/Scope**: One kustomize base (`dashboard/base`: 2 Deployments, 2 Services, 1
ConfigMap, 1 NetworkPolicy, 1 Ingress) + one example overlay; removal of the superseded
`dashboard-api/base`. ~9 new/moved manifest files + 1 overlay.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

Evaluated against `.specify/memory/constitution.md` v1.0.0.

| Principle | Assessment | Gate |
|-----------|------------|------|
| **I. Test-First Delivery** | Each user story is independently testable: US1/US5 via `kustomize build` structural assertions (no cluster needed); US2/US3/US4 via `//go:build kind` system tests on a policy-enforcing CNI, mirroring the established `tests/system/kind/` harness. Verification manifests/tests are authored before the manifests are considered done (the `kustomize build` gate + kind assertions fail first against an absent/partial base). | **PASS** |
| **II. Simple, Production-Grade Design** | Reuses the existing base/overlays convention verbatim; introduces no new tooling (kustomize + kubectl only, per assumption). Consolidates rather than duplicates (FR-014). No speculative abstraction. | **PASS** |
| **III. Explicit Layer Boundaries** | Deployment topology is cleanly separated from application logic (images built elsewhere) and from backend/data overlays (out of scope, FR-013). ConfigMap externalizes BFF config so config is a distinct layer from the image (FR-009). | **PASS** |
| **IV. Interface-Driven Composition** | The base exposes stable in-cluster seams: the `dashboard-web` and `dashboard-api` Services, the `dashboard-api-config` ConfigMap, and the NetworkPolicy label contract. Overlays compose the base via `resources: [../../base]` + patches (no fork). | **PASS** |
| **V. Security, Errors, and Observability** | Security is central: least-privilege NetworkPolicy (egress to exactly 3 backends + DNS; ingress only from nginx — FR-006/FR-007), forwarded-identity-header preservation end-to-end (FR-005), non-root/`drop ALL`/`allowPrivilegeEscalation:false` security contexts. Observability: BFF `/healthz` + `/readyz` probes wired and OTel enabled via ConfigMap (FR-010). Failure modes (label drift → silent no-op; resource-list drift → incomplete deploy; backends-absent) are called out as edge cases and gated by build/label checks rather than allowed to fail silently. | **PASS** |

**Technical Standards**: Kubernetes-deployable runtime with explicit config/dependency
assumptions is a constitution requirement and is exactly this feature's subject matter
(namespace pin, backend coordinates, CNI assumption all documented). No Go build-system /
cobra / viper obligations apply to a pure-manifest feature; the `make` verification targets
(`make kustomize-check`) remain the quality gate.

**Result**: Initial Constitution Check **PASS** — no violations, Complexity Tracking not
required.

**Post-Design Re-Check (after Phase 1)**: Re-evaluated against the Phase 1 artifacts
(`research.md`, `data-model.md`, `contracts/configmap.md`, `quickstart.md`). The design
holds all five principles: the resource topology is minimal and reuses the convention
(II/III/IV); the NetworkPolicy label-consistency graph in `data-model.md` and the settled
backend coordinates in `contracts/configmap.md` make the least-privilege posture explicit
and non-silent (V); `quickstart.md` gives each user story an independent, runnable
validation with allow+deny checks for the security story (I/V). No new dependencies,
abstractions, or complexity were introduced. **Constitution Check remains PASS** — no
entries in Complexity Tracking.

## Project Structure

### Documentation (this feature)

```text
specs/029-dashboard-kustomize-overlay/
├── plan.md              # This file (/speckit-plan command output)
├── research.md          # Phase 0 output (/speckit-plan command)
├── data-model.md        # Phase 1 output (/speckit-plan command)
├── quickstart.md        # Phase 1 output (/speckit-plan command)
├── contracts/           # Phase 1 output (/speckit-plan command)
│   └── configmap.md     # BFF ConfigMap config surface + nginx env contract
└── checklists/
    └── requirements.md  # Spec quality checklist (already present)
```

### Source Code (repository root)

```text
deploy/kustomize/dashboard/
├── base/
│   ├── kustomization.yaml     # namespace: agentkeeper; lists every resource below
│   ├── deployment-web.yaml    # nginx static server (app: dashboard-web), :8080
│   ├── deployment-api.yaml    # dashboard-api BFF (app: dashboard-api), :8084 — reconciled
│   ├── service-web.yaml       # dashboard-web Service → :8080
│   ├── service-api.yaml       # dashboard-api Service → :8084
│   ├── configmap.yaml         # dashboard-api-config (upstream URLs, identity headers, OTel)
│   ├── networkpolicy.yaml     # dashboard-api egress→3 backends+DNS; ingress←nginx only
│   └── ingress.yaml           # external entrypoint → dashboard-web Service
└── overlays/
    └── example/
        └── kustomization.yaml # resources: [../../base] + ≥1 env-specific customization

# Removed (reconciled into deploy/kustomize/dashboard/base per FR-014):
deploy/kustomize/dashboard-api/base/   # deployment.yaml, service.yaml, configmap.yaml,
                                       # networkpolicy.yaml, kustomization.yaml
```

**Structure Decision**: Adopt **a single reconciled `deploy/kustomize/dashboard/base/`**
that ships both dashboard workloads, following the repository's `<service>/base/` +
`overlays/` shape. The pre-existing `deploy/kustomize/dashboard-api/base/` is folded into
this base and its directory removed, so the repository has exactly one consistent dashboard
deployment (FR-014). This is safe: `dashboard-api/base` is a standalone base — it is not
referenced by `deploy/kustomize/dev/kind/kustomization.yaml`, by any overlay, or by any
`tests/system/kind` fixture (verified), so consolidating it breaks no existing wiring, and
`make kustomize-check` (which only renders the OpenBao overlay) stays green. The example
overlay lives at `dashboard/overlays/example/` mirroring `secret-broker/overlays/openbao/`.

## Complexity Tracking

> No Constitution Check violations — this section is intentionally empty.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| — | — | — |
