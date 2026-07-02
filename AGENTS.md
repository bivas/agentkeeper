# Spec Kit Context

This project is bootstrapped with Spec Kit v0.6.1. Use the installed `speckit-*` skills from the repository root.

## Active Technologies
- Go 1.26+ (per go.mod; latest stable per constitution) + existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies (004-secret-provider)
- Local filesystem — secret files under a configurable base directory on PVC-backed volumes (004-secret-provider)
- Go 1.26+ (per go.mod; latest stable per constitution) + chi (HTTP router), cobra (CLI), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission), golang.org/x/crypto (bcrypt — existing, not used for API keys), mcp-go (MCP server) (007-caller-identity)
- PostgreSQL 16+ — new `api_keys` table in session-manager's database (007-caller-identity)
- Go 1.26+ (per go.mod) + existing (chi, viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + new: `github.com/openbao/openbao/api/v2`, `github.com/golang-jwt/jwt/v5` (008-openbao-provider)
- OpenBao KV v2/v1 (external, network-accessed) (008-openbao-provider)
- Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards). + no **new** Go deps. `golang.org/x/crypto` direct-dep pinned from `v0.48.0` → `≥ v0.50.0` (FR-030). All other repo deps (`chi`, `viper`, `zap`, `cobra`, OpenTelemetry SDK, `testify`, `Testcontainers-go`, `google/uuid`, `pgx/v5`, `golang-migrate/v4`, `openbao/api/v2`, `golang-jwt/jwt/v5`, `mark3labs/mcp-go`) are untouched. `go mod tidy` MUST run and may bump indirect `go.sum` lines — that churn is in-scope and is the only permitted mod file delta (FR-032). (009-dependency-audit-remediation)
- PostgreSQL 18 via `postgres:18-alpine` in Testcontainers (F2). Wire-compatible substitution; no schema or driver-version change (spec §"Assumptions"). Runtime services are not containerised against Postgres — pin lives only in the test harness + docs/init-script co-located references. (009-dependency-audit-remediation)
- Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards) + no **new** external Go dependencies. New in-tree deltas: `pkg/audit` HTTP sink + `MultiAuditor` composition (additive — file-sink default preserved); per-service `auditor.base_url` config block in `cmd/{client-admin,session-manager,secret-broker}`; new `kind/` shell-helper tree (Bash); 12 `kind-*` Make targets; new `deploy/kustomize/postgres/base/` (DEV-only, `postgres:18-alpine` StatefulSet) + `deploy/kustomize/dev/{db-secrets,kind}/` aggregation overlay (DEV-only); 6 manifest fixes (image-name, FR-024 namespace pin, FR-025 `/readyz`, FR-023 broker base resource list, FR-026 pod labels, FR-027 OpenBao golden regen). No new Go module imports. (010-kind-up-dev)
- No new application language. Go 1.26+ (per `go.mod`) only for `//go:build kind` system tests (`tests/system/kind/`) and any small smoke helper; primary deliverables are Kustomize YAML + Bash orchestration + Make targets. + Kustomize `v5.7.1` (pinned in `Makefile`), `kubectl` ≥ v1.29, `kind` ≥ v0.20, GNU make, `bash` ≥ 4, `jq`, `curl`. OpenBao variant only: **cert-manager ≥ v1.13** (cluster add-on), `ghcr.io/openbao/openbao:latest` (GHCR per FR-101), optional Stakater Reloader (rotation only). No new Go module dependencies. (030-e2e-aggregation-overlay)
- No new persistent data model. Reuses in-cluster Postgres (`postgres:18-alpine` StatefulSet, DEV-only) for the services and PVCs for the secret-broker (file provider) / OpenBao server (openbao variant). Secret material: file provider = encrypted files on the broker PVC (seeded by `secret-seeder`); openbao variant = KV v2 in the OpenBao server. (030-e2e-aggregation-overlay)

## Recent Changes
- 030-e2e-aggregation-overlay: End-to-end Kubernetes aggregation overlays (`deploy/kustomize/e2e/{file,openbao}`) composing dashboard + four services + Postgres with a deployment-time provider switch (file default, OpenBao opt-in); net-new OpenBao server base (`deploy/kustomize/openbao/base/`); `make e2e-up` / `make e2e-smoke` / `make e2e-down` orchestration (`kind/scripts/e2e/`); offline render gate with RC-9 resource-list drift (`kind/scripts/e2e/render-check.sh`); five `//go:build kind` system tests (`us*_e2e_*_test.go`); `docs/e2e.md`. No new Go module dependencies.
- 012-kind-poc-demo: Added one-command demo orchestrator (`make kind-example` / `kind/scripts/example.sh`), Kubernetes secret-seeder Job (`cmd/secret-seeder`) writing pre-seeded `demo/example` secret via the production AES-GCM codec, background port-forward lifecycle (`make kind-port-forward-bg` / `kind-port-forward-stop`), and `docs/kind.md` §1/§2/§3/§4 doc-parity fixes. New system tests cover all four user stories (`//go:build kind`). No new external Go dependencies.
- 008-openbao-provider (AGE-341 closure / AGE-342): Reshaped OpenBao
  provider config to nested schema (FR-090 — `kv.mount`/`kv.version`/
  `kv.path_prefix`, per-method `auth.{jwt,approle,token}.mount_path`,
  top-level `namespace`); dropped the canonical pre-closure flat keys
  sourced from `specs/008-openbao-provider/contracts/broker-config.md`
  §Removed vs. Old Schema: `kv_mount`, `kv_version`, `path_prefix`,
  `timeout`, `health_timeout`, shared `auth.mount_path`,
  `auth.jwt.signing_key_file` (renamed to `auth.jwt.key_file`),
  `auth.jwt.subject`, `tls.ca_cert_file`, `tls.client_cert_file`, and
  `tls.client_key_file`. Added OTel counter
  `openbao_token_renewal_errors_total` (FR-041), granular
  `HealthWithContext` reasons from `*api.ResponseError.StatusCode`
  (FR-060), GHCR image pin in Testcontainers (FR-101), Kustomize
  overlay renamed to `deploy/kustomize/secret-broker/overlays/openbao/`
  (FR-103), and cert-manager `Certificate` manifests + overlay README
  for JWT signing key + OpenBao mTLS client (FR-104 / FR-105). No new
  external Go dependencies.
- 004-secret-provider: Added Go 1.26+ (per go.mod; latest stable per constitution) + existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies

<!-- SPECKIT START -->
For additional context about technologies to be used, project structure,
shell commands, and other important information, read the current plan:
`specs/030-e2e-aggregation-overlay/plan.md`.
<!-- SPECKIT END -->
