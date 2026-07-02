# Implementation Plan: End-to-End Kubernetes Aggregation Overlay — Dashboard + 4 Services + Postgres, File (default) or OpenBao Secret Provider

**Branch**: `030-e2e-aggregation-overlay` | **Date**: 2026-07-02 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/030-e2e-aggregation-overlay/spec.md` (GitHub #40; parent epic #16)

## Summary

Deliver the first overlay that brings the **whole agentkeeper platform up together in Kubernetes on real data**: the operator dashboard (#37), the four backend services (client-admin, session-manager, client-auditor, secret-broker), a secret provider, and Postgres — in one namespace, with a clean deployment-time **provider switch (file by default, OpenBao opt-in)**, a one-command bring-up on kind (`make e2e-up`), and a live-data end-to-end smoke that proves a dashboard mutation stores a secret via the broker, resolves it back, and produces a correlated operator+service audit pair.

**Technical approach** (from [research.md](./research.md)): purely a **deployment/topology + orchestration** feature — no service application code and no secret-provider behaviour changes (FR-016). Add a new `deploy/kustomize/e2e/` tree with two variant overlays that **reuse the existing bases**: `e2e/file` layers the `#37` dashboard base onto the proven `dev/kind` aggregation; `e2e/openbao` composes the same services with the broker's existing `secret-broker/overlays/openbao` overlay plus a **net-new OpenBao server workload** (`deploy/kustomize/openbao/base/`) initialised/unsealed/JWT-configured by an init Job, backed by cert-manager (self-signed dev CA). A new `e2e-*` make surface (reusing the `kind-*` primitives and `kind/scripts/lib.sh`) orchestrates bring-up, provider selection, wait/unseal/seed, and the BFF-path smoke — leaving the frozen `010-kind-up-dev` `kind-up` contract and its golden/system tests untouched.

## Technical Context

**Language/Version**: No new application language. Go 1.26+ (per `go.mod`) only for `//go:build kind` system tests (`tests/system/kind/`) and any small smoke helper; primary deliverables are Kustomize YAML + Bash orchestration + Make targets.

**Primary Dependencies**: Kustomize `v5.7.1` (pinned in `Makefile`), `kubectl` ≥ v1.29, `kind` ≥ v0.20, GNU make, `bash` ≥ 4, `jq`, `curl`. OpenBao variant only: **cert-manager ≥ v1.13** (cluster add-on), `ghcr.io/openbao/openbao:latest` (GHCR per FR-101), optional Stakater Reloader (rotation only). No new Go module dependencies.

**Storage**: No new persistent data model. Reuses in-cluster Postgres (`postgres:18-alpine` StatefulSet, DEV-only) for the services and PVCs for the secret-broker (file provider) / OpenBao server (openbao variant). Secret material: file provider = encrypted files on the broker PVC (seeded by `secret-seeder`); openbao variant = KV v2 in the OpenBao server.

**Testing**: (1) offline **render gate** — `kustomize build` of both e2e overlays exits 0 + resource-list-drift check, mirroring `make kustomize-check`; (2) **kind system tests** (`//go:build kind`, `make test-kind`) — one per user story mirroring `tests/system/kind/us*_test.go`; (3) the live **`make e2e-smoke`** BFF round trip asserting the correlated audit pair (live analogue of `tests/system/us_bff_users_onboarding_e2e_test.go` / #38).

**Target Platform**: Local `kind` Kubernetes cluster (single node), single replica per workload (FR-004). Not targeting cloud/production environments (Out of Scope).

**Project Type**: Deployment / infrastructure feature — Kustomize overlays + Make orchestration + Bash scripts + kind system tests. No web/mobile/library app structure.

**Performance Goals**: `make e2e-up` (file) reaches full readiness within a standard rollout timeout (`KIND_TIMEOUT` default 5m; SC-002). `make e2e-smoke` completes the round trip in a bounded budget (mirror `example.sh`'s 30s SC-001 budget). Not latency/throughput-bound.

**Constraints**: All-or-nothing provider switch with no cross-contamination (SC-005); file path uses **no** OpenBao server and **no** cert-manager (FR-003/SC-002); reuse existing bases, never re-author them (FR-016); keep the existing kustomize verification gate green (FR-017/SC-008); fail loudly on missing images/bases or un-initialised OpenBao (edge cases). `#37` dashboard base is an **assumed upstream** interface (research §7) to re-verify at integration.

**Scale/Scope**: One namespace (`agentkeeper`), ~7–9 workloads (dashboard/nginx + dashboard-api + 4 services + postgres [+ openbao server]), 2 overlay variants, ~4 new make targets, ~5 kind system tests. Single replica; no HA/autoscaling (Out of Scope).

## Constitution Check

*GATE: evaluated before Phase 0 and re-evaluated after Phase 1 design. Constitution v1.0.0.*

| Principle | Assessment | Verdict |
|-----------|------------|---------|
| **I. Test-First Delivery** | No new Go domain logic ⇒ "unit-test-before-code" is satisfied vacuously for the (essentially absent) production Go; TDD is honoured at the **system-test-per-story** level (kind `//go:build kind` tests) plus an offline **render gate**, both authored before the overlays/scripts they cover. Each of US1–US5 gets ≥1 system test (research §9). Any new Go helper follows unit-first. | **PASS** (test shape justified, not waived) |
| **II. Simple, Production-Grade Design** | File default = one-line composition of two existing artifacts (`dev/kind` + `dashboard/base`); only the OpenBao server + init Job are net-new, and they are the minimum to satisfy FR-006/FR-007. No speculative abstraction; reuses bases (FR-016). | **PASS** |
| **III. Explicit Layer Boundaries** | No application code touched; the deployment concern is isolated in `deploy/kustomize/e2e/` + `deploy/kustomize/openbao/` and the `e2e-*` make/script surface, kept separate from the frozen `kind-*`/`dev/kind` surface. | **PASS** |
| **IV. Interface-Driven Composition** | No new code interfaces. The "interface" is the deployment-time provider switch (overlay-directory selection) and the broker↔OpenBao contract (Service `openbao:8200`, JWT issuer/audience/role), both already defined by existing overlays/config — reused verbatim. | **PASS** |
| **V. Security, Errors, Observability** | Security is first-class: NetworkPolicy composition is an explicit user story (US4) with a documented required/denied matrix; OpenBao variant uses cert-manager mTLS + JWT (no plaintext); dev-only labels preserve prod separation; secrets/tokens never logged (smoke reuses `example.sh`'s rule). Errors: bring-up fails loudly on missing images/bases, unknown provider (EX_USAGE 64), or un-initialised/sealed OpenBao (init Job must Complete before smoke). Observability: composed services already emit OTel/structured logs; the paired-audit smoke verifies the audit trail end-to-end. | **PASS** |

**Technical Standards**: Go latest / `make` build system / Kustomize pinned — honoured; new targets added to `.PHONY`, kept out of `make all`'s critical path (they need a live cluster, like `test-kind`). Runtime is Kubernetes-native by construction. Existing `make kustomize-check` golden gate stays green (broker openbao golden unchanged; new e2e overlays get their own render assertions). **No gate violations. Complexity Tracking is empty.**

### Post-Design Re-Check (after Phase 1)

Re-evaluated after `research.md`, `data-model.md`, `contracts/`, and `quickstart.md`. The Phase 1 design **introduces no new violations**:
- Design stayed within **reuse-existing-bases** (file = `dev/kind` + `dashboard/base`; broker openbao overlay reused verbatim) — no re-authoring (II, FR-016).
- The only net-new artifacts are the OpenBao **server** base + `openbao-init` Job + a dev CA/issuer — each the minimum to satisfy FR-006/FR-007, each render- and system-test-gated (I, V).
- Contracts pin loud-failure semantics (unknown `PROVIDER` → 64; missing images/bases → non-zero; `openbao-init` must Complete before smoke), satisfying the "no silent failure" mandate (V).
- No new Go domain code, interfaces, or persistent data model emerged in design ⇒ III/IV remain N/A and I's test shape (render gate + system-test-per-story) is unchanged.

**Verdict: all gates PASS post-design. Complexity Tracking remains empty.**

## Project Structure

### Documentation (this feature)

```text
specs/030-e2e-aggregation-overlay/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 output — all decisions resolved
├── data-model.md        # Phase 1 output — deployment-topology entities & config contract
├── quickstart.md        # Phase 1 output — make e2e-up bring-up + smoke on both variants
├── contracts/           # Phase 1 output — make-target, openbao-init, smoke, overlay-render contracts
│   ├── make-e2e-target-contract.md
│   ├── openbao-server-contract.md
│   ├── e2e-smoke-contract.md
│   └── overlay-render-contract.md
├── checklists/
│   └── requirements.md  # (pre-existing)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root)

```text
deploy/kustomize/
├── e2e/                          # NEW — the two aggregation variants
│   ├── file/
│   │   └── kustomization.yaml         # resources: [../../dev/kind, ../../dashboard/base] (+ optional dashboard-api dev-operator config merge)
│   └── openbao/
│       ├── kustomization.yaml         # postgres + admin + session + auditor + secret-broker/overlays/openbao + dashboard/base + db-secrets + ../../openbao/base + seed-job + configMap merges
│       ├── configs/                    # auditor.base_url merges for the 3 calling services (mirrors dev/kind/configs)
│       ├── clusterissuer.yaml          # self-signed agentkeeper-ca (DEV-only) — applied by orchestration, not vendored into broker overlay
│       └── openbao-server-cert.yaml    # cert-manager Certificate for the openbao server TLS (SANs openbao[.agentkeeper.svc[.cluster.local]])
├── openbao/                      # NEW — net-new OpenBao SERVER workload base (DEV-only)
│   └── base/
│       ├── kustomization.yaml
│       ├── statefulset.yaml           # app: openbao, single replica, PVC-backed
│       ├── service.yaml               # openbao:8200 (broker overlay already targets this)
│       ├── pvc.yaml
│       ├── config.yaml                # server HCL/config (file storage + TLS listener)
│       ├── networkpolicy.yaml         # ingress from app: secret-broker :8200; DNS egress
│       └── init-job.yaml              # openbao-init: init → unseal → KV v2 → jwt auth + policy + role (broker)
│   # (existing, reused unchanged) deploy/kustomize/dashboard/base/  ← #37 (assumed upstream)

kind/
├── scripts/
│   ├── lib.sh                    # (reused)
│   ├── wait.sh                   # (reused UNCHANGED — NOT modified/extended; frozen by the 010-kind-up-dev contract, TOTAL_STEPS=6 asserted by its golden/system tests)
│   └── e2e/                      # NEW — e2e orchestration (own provider gate; does NOT reuse 010 assert_provider)
│       ├── up.sh                 # make e2e-up — owns dashboard + openbao-init readiness-ordering, calling wait.sh's existing helper functions (does not edit wait.sh itself)
│       ├── smoke.sh              # make e2e-smoke (BFF-path round trip + correlated audit pair)
│       └── openbao-bootstrap.sh  # cert-manager install + ClusterIssuer + wait for openbao-init (openbao path)

Makefile                         # NEW targets: e2e-up, e2e-smoke (+ e2e-down alias to kind-down); .PHONY additions

tests/system/kind/               # NEW — one //go:build kind test per user story (US1–US5)

docs/
└── e2e.md                       # NEW — operator walkthrough (mirrors docs/kind.md), incl. cert-manager prereq + oauth2-proxy production reference
```

**Structure Decision**: Deployment-feature layout. New overlays under `deploy/kustomize/e2e/{file,openbao}/` and a reusable OpenBao **server** base under `deploy/kustomize/openbao/base/`. Orchestration under a new `kind/scripts/e2e/` subtree reusing `kind/scripts/lib.sh`, exposed via new `e2e-*` Make targets. The existing `deploy/kustomize/dev/kind/`, the `kind-*` targets, and their `010` golden/system tests are **not modified** (research §1/§5). The `#37` dashboard base (`deploy/kustomize/dashboard/base/`) is composed by reference as an assumed upstream (research §7).

## Complexity Tracking

> No Constitution Check violations. No entries required.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|--------------------------------------|
| — | — | — |
