<!-- SPECKIT START -->
For additional context about technologies to be used, project structure,
shell commands, and other important information, read the current plan:
`specs/030-e2e-aggregation-overlay/plan.md`.
<!-- SPECKIT END -->

## Active Technologies
- No new application language. Go 1.26+ (per `go.mod`) only for `//go:build kind` system tests (`tests/system/kind/`) and any small smoke helper; primary deliverables are Kustomize YAML + Bash orchestration + Make targets. + Kustomize `v5.7.1` (pinned in `Makefile`), `kubectl` ≥ v1.29, `kind` ≥ v0.20, GNU make, `bash` ≥ 4, `jq`, `curl`. OpenBao variant only: **cert-manager ≥ v1.13** (cluster add-on), `ghcr.io/openbao/openbao:latest` (GHCR per FR-101), optional Stakater Reloader (rotation only). No new Go module dependencies. (030-e2e-aggregation-overlay)
- No new persistent data model. Reuses in-cluster Postgres (`postgres:18-alpine` StatefulSet, DEV-only) for the services and PVCs for the secret-broker (file provider) / OpenBao server (openbao variant). Secret material: file provider = encrypted files on the broker PVC (seeded by `secret-seeder`); openbao variant = KV v2 in the OpenBao server. (030-e2e-aggregation-overlay)

## Recent Changes
- 030-e2e-aggregation-overlay: Added No new application language. Go 1.26+ (per `go.mod`) only for `//go:build kind` system tests (`tests/system/kind/`) and any small smoke helper; primary deliverables are Kustomize YAML + Bash orchestration + Make targets. + Kustomize `v5.7.1` (pinned in `Makefile`), `kubectl` ≥ v1.29, `kind` ≥ v0.20, GNU make, `bash` ≥ 4, `jq`, `curl`. OpenBao variant only: **cert-manager ≥ v1.13** (cluster add-on), `ghcr.io/openbao/openbao:latest` (GHCR per FR-101), optional Stakater Reloader (rotation only). No new Go module dependencies.
