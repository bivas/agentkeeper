# Contract: aggregation overlay render gate (offline)

Offline verification that both e2e overlays render correctly and leak nothing across the provider boundary. Mirrors the existing `make kustomize-check` golden pattern (Kustomize pinned `v5.7.1`). Runs without a cluster.

## `deploy/kustomize/e2e/file` render

- **RC-1**: `kustomize build deploy/kustomize/e2e/file` exits `0`.
- **RC-2**: renders the complete composed set — `postgres`, `client-admin`, `session-manager`, `client-auditor`, `secret-broker`, `dashboard-api` + dashboard entrypoint (nginx, #37), `secret-seeder` Job — in namespace `agentkeeper` (FR-001/FR-002/SC-001).
- **RC-3 (no leakage)**: contains **no** `cert-manager.io/*` resource, **no** `openbao` workload/Service, and the broker ConfigMap has `provider.type: "file"` (FR-003/SC-005).
- **RC-4**: every Deployment/StatefulSet has `replicas: 1` (FR-004).

## `deploy/kustomize/e2e/openbao` render

- **RC-5**: `kustomize build deploy/kustomize/e2e/openbao` exits `0`.
- **RC-6**: renders the same services + dashboard **plus** the `openbao` StatefulSet + `openbao:8200` Service + `openbao-init` Job + cert-manager `agentkeeper-ca` ClusterIssuer + 3 `Certificate`s (`broker-jwt-signing-key`, `broker-openbao-client`, `openbao-server`) (FR-006/FR-007).
- **RC-7 (no leakage)**: broker ConfigMap has `provider.type: "openbao"` with `address: https://openbao:8200`; **no** `provider.type: file` broker config present (FR-009/SC-005).
- **RC-8**: broker→openbao egress netpol + openbao ingress-from-broker netpol both present (FR-012).

## Resource-list drift (both variants + new bases)

- **RC-9**: every resource file on disk under the new overlay/base directories is listed in its `kustomization.yaml`, and vice-versa — a file present-but-unreferenced (or referenced-but-absent) fails the build/gate (edge case "Kustomize resource-list drift"; FR-002/FR-017).

## Existing gate stays green

- **RC-10**: `make kustomize-check` (the broker openbao golden) remains **green** — this feature does not modify `deploy/kustomize/secret-broker/overlays/openbao/` (FR-017/SC-008). New render assertions for the e2e overlays are added alongside, not by mutating the existing golden.

> **Note**: whether the e2e overlays get their own pinned golden(s) or a lighter structural assertion is a `/speckit-tasks` decision; both satisfy RC-1..RC-9.
