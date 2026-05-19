# Implementation Plan: Kind POC Demo Experience

**Branch**: `012-kind-poc-demo` | **Date**: 2026-05-19 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `specs/012-kind-poc-demo/spec.md`

## Summary

Turn the existing `make kind-up` infrastructure into a true POC-ready experience by adding three artifacts and one doc-fix, all scoped to `PROVIDER=file`:

1. A **Kubernetes seed Job** built from a new dedicated Go binary (`cmd/secret-seeder`) that wraps the existing `pkg/secret.FileProvider.Write` to deposit pre-defined secrets onto the broker's secrets PVC using the production encryption envelope. Seed source-of-truth lives in `examples/data/seeds.yaml`.
2. A **one-command demo orchestrator** (`kind/scripts/example.sh` + `make kind-example`) that drives the full register → role → path-rule → credentials → session → secret-read → audit-verify flow against port-forwarded endpoints.
3. A **background port-forward variant** (`make kind-port-forward-bg` / `make kind-port-forward-stop`) for scripted / unattended runs, leaving the existing foreground supervisor untouched.
4. **Documentation fixes** to `docs/kind.md` (§1 prerequisites add `jq` and macOS memory note; §4 demo flow corrected to match actual API and cross-reference the script).

Validation gate explicitly requires running `make kind-example` end-to-end against a fresh `make kind-up` cluster, plus the full unit/system/lint/vulncheck suite, before the feature is considered complete.

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards). No language bump.
**Primary Dependencies**: No **new** Go module dependencies. The new `cmd/secret-seeder` binary reuses `pkg/secret` (existing — `FileProvider`, `Write`, encryption codec), `viper` (config), `zap` (logs), `google/uuid` (correlation IDs). Host-side: new dependency on `jq` (added to preflight); existing `kind`, `kubectl`, `docker`, `bash 4+`, `make` unchanged.
**Storage**: No new persistent storage. Reuses the existing `secret-broker-secrets` PVC (RWO, single-node Kind, mounted by both the seed Job and the broker Deployment on the same node — safe per RWO/single-node semantics). No database touched.
**Testing**: Go `testing` + `testify` for unit tests on the new `cmd/secret-seeder` binary. New `tests/system/kind/` package tests (`//go:build kind`) for US-1 (example script end-to-end), US-2 (seed Job completion + broker read), US-3 (doc parity — script step set matches doc curl set), US-4 (background port-forward start/stop lifecycle). Existing Testcontainers system suite untouched.
**Target Platform**: Linux containers running on a single-node Kind cluster (existing `kind/cluster.yaml`), host operators on macOS (Apple Silicon + Intel) and Linux. The seeder image targets `linux/amd64,linux/arm64` to match the existing service images.
**Project Type**: Single Go repository (`cmd/`, `internal/`, `pkg/`) with Kubernetes/Kustomize deployment artifacts (`deploy/`), Kind toolchain (`kind/scripts/`), and documentation (`docs/`). No new top-level project shape introduced.
**Performance Goals**:
- `make kind-example` MUST complete in ≤30 s wall-clock on a healthy port-forwarded cluster (SC-001).
- Seed Job MUST complete in ≤30 s after pod start.
- `make kind-port-forward-bg` MUST return control in ≤5 s after `/healthz` 2xx on all four ports.
**Constraints**:
- Encrypted-at-rest invariant MUST hold end-to-end through the seeding path (SC-004, FR-012) — no parallel codec implementation permitted.
- Production broker image MUST NOT gain demo-only tooling (FR-013).
- All new resources MUST carry `agentkeeper.io/dev-only: "true"` (FR-016).
- `make kind-port-forward` (foreground) behaviour MUST NOT regress (FR-024, SC-006).
- Feature scope is hard-pinned to `PROVIDER=file` (FR-040) — no OpenBao-conditional code paths.
**Scale/Scope**: Single-node Kind cluster, ≤10 seed entries in the default `examples/data/seeds.yaml`, four `kubectl port-forward` children, one new container image, one new `cmd/` binary, ~6 new files in `kind/scripts/` / `deploy/kustomize/dev/kind/` / `examples/data/`, plus updates to `Makefile`, `Dockerfile`, `docs/kind.md`, `kind/scripts/preflight.sh`, `kind/scripts/wait.sh`, and `deploy/kustomize/dev/kind/kustomization.yaml`.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Justification |
|---|---|---|
| **I. Test-First Delivery** | ✅ PASS | Each user story (US-1 through US-4) gets at least one `//go:build kind` system test under `tests/system/kind/`, plus unit tests for `cmd/secret-seeder` (config parsing, seed-list parsing, FileProvider integration). Tests are written before implementation per the constitution. |
| **II. Simple, Production-Grade Design** | ✅ PASS | The seeder is intentionally minimal — a thin CLI over the existing `pkg/secret.FileProvider.Write`. No new abstractions. The example script is plain bash + `jq`. The background port-forward variant is a small shell wrapper around the same `kubectl port-forward` invocations as the existing foreground script. No speculative complexity. |
| **III. Explicit Layer Boundaries** | ✅ PASS | The seeder binary is a transport layer (CLI) over the existing `pkg/secret` domain. No business logic is duplicated in scripts. The example script speaks only the documented HTTP API (FR-006) and never reaches into transport internals or DB state. |
| **IV. Interface-Driven Composition** | ✅ PASS | The seeder consumes the existing `secret.FileProvider` and `secret.Writer` interfaces unchanged. No new interface is introduced because no new seam is required. |
| **V. Security, Errors, and Observability** | ✅ PASS | Encryption-at-rest is preserved by reusing the production codec (FR-012, SC-004). Seeder errors propagate via Job pod exit code and structured `zap` logs. The example script fails fast and prints diagnostics (FR-003, FR-004). No silent failures: a missing port-forward, a missing seed, and a failed broker call each produce a distinct, named error. Audit verification is part of the example flow itself (US-1 acceptance #1). |

**Result: Constitution Check PASSES with zero violations.** No entries needed in Complexity Tracking.

## Project Structure

### Documentation (this feature)

```text
specs/012-kind-poc-demo/
├── plan.md              # This file (/speckit-plan output)
├── spec.md              # Existing feature specification
├── research.md          # Phase 0 output — decisions for the 7 design choices below
├── data-model.md        # Phase 1 output — SeedSpec, JobRuntimeState, PortForwardBookkeeping
├── quickstart.md        # Phase 1 output — reviewer end-to-end walkthrough
├── contracts/
│   ├── seeder-cli.md            # CLI contract for cmd/secret-seeder
│   ├── seeds-yaml-schema.md     # examples/data/seeds.yaml schema
│   ├── make-targets-delta.md    # New/changed Make targets vs. feature 010 contract
│   └── example-script.md        # kind/scripts/example.sh stdin/stdout/exit contract
├── checklists/
│   └── requirements.md  # Spec quality checklist (from /speckit-specify)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created by this command)
```

### Source Code (repository root)

Additions and edits only — existing tree is preserved.

```text
agentkeeper/
├── cmd/
│   └── secret-seeder/                       # NEW — thin CLI over pkg/secret
│       ├── main.go
│       ├── config.go
│       └── config_test.go
│
├── examples/                                # NEW top-level directory
│   └── data/
│       ├── README.md                        # NEW — explains schema + how to add seeds
│       └── seeds.yaml                       # NEW — default seed list (includes demo/example)
│
├── deploy/kustomize/dev/kind/
│   ├── kustomization.yaml                   # EDITED — add seed-job resource + configMapGenerator for seeds.yaml
│   ├── seed-job.yaml                        # NEW — Job manifest mounting PVC + key + seeds ConfigMap
│   └── configs/                             # unchanged
│
├── kind/scripts/
│   ├── preflight.sh                         # EDITED — add jq check
│   ├── wait.sh                              # EDITED — add seed Job completion gate
│   ├── example.sh                           # NEW — US-1 demo orchestrator
│   ├── port-forward-bg.sh                   # NEW — US-4 background variant
│   └── port-forward-stop.sh                 # NEW — US-4 companion stop target
│
├── tests/system/kind/                       # EDITED — add four new //go:build kind tests
│   ├── us1_example_e2e_test.go              # NEW
│   ├── us2_seed_job_test.go                 # NEW
│   ├── us3_doc_parity_test.go               # NEW
│   └── us4_port_forward_bg_test.go          # NEW
│
├── docs/
│   └── kind.md                              # EDITED — §1 prerequisites + §4 demo flow + §10 target table
│
├── Dockerfile                               # EDITED — add `secret-seeder` runtime stage
├── Makefile                                 # EDITED — docker-build-seeder, kind-example, kind-port-forward-bg, kind-port-forward-stop; wire into kind-build / kind-load
└── AGENTS.md                                # EDITED — SPECKIT block updated by update-agent-context.sh
```

**Structure Decision**: This feature is additive to the existing Go monorepo. The seeder binary lives under `cmd/secret-seeder/` to match the existing convention (`cmd/client-auditor`, `cmd/client-admin`, etc.) — making it discoverable and treated identically by the existing build/test/docker tooling. The seed *data* is intentionally separated into a new top-level `examples/data/` directory so non-Go contributors can find, read, and edit seeds without navigating Go code or kustomize layout. New shell scripts live next to existing ones in `kind/scripts/` for discoverability and to inherit the existing `kind/scripts/lib.sh` conventions. All new Kubernetes manifests live in `deploy/kustomize/dev/kind/` so the existing `agentkeeper.io/dev-only: "true"` blanket label and production/DEV separation contract (FR-016) apply automatically.

## Complexity Tracking

> No constitutional gate violations — table intentionally omitted.

The only new abstraction is the `cmd/secret-seeder` binary itself, which is justified by FR-013 (production broker image must not be polluted) and FR-012 (must use production codec). The alternative — `kubectl exec` into the broker pod with a one-off seed script — was rejected during spec authorship (A2/Opt-C in the gap analysis) because it pollutes the production image. The other rejected alternatives (plaintext mode init-container; parallel encryption implementation in shell) violate SC-004 / FR-012.

---

## Validation Gate (Feature Completion)

Beyond the constitution's standard gates (`make fmt`, `make lint`, `make test`, `make test-system`, `make vulncheck`), this feature's completion explicitly requires:

1. **Full Kind bring-up smoke (cold)**: `make kind-down && make kind-up && make kind-status` MUST exit 0 with all rows healthy *including* the seed Job reporting `Complete=True`.
2. **`make kind-example` end-to-end**: With background port-forwards active (`make kind-port-forward-bg`), `make kind-example` MUST exit 0 in ≤30 s and produce stdout matching the documented step boundaries (`▶`/`✓`).
3. **Doc parity**: A reviewer MUST verify that every curl block in the updated `docs/kind.md` §4, executed verbatim in order, returns the documented 2xx response.
4. **Encryption invariant**: A reviewer MUST `kubectl exec` into the broker pod and `xxd` the seeded file at `/var/lib/agentkeeper/secrets/demo/example`, confirming the first byte is the encrypted-format version byte (per `pkg/secret/format.go` — `0x01` = `FormatVersionEncrypted` for AES-GCM) and the plaintext demo value does NOT appear in the file.
5. **Port-forward orphan check**: `make kind-port-forward-bg && make kind-port-forward-stop && lsof -iTCP -sTCP:LISTEN -P | grep -E '8080|8081|8082|8088'` MUST return zero matches.
6. **Full validation suite**: `make all` (= `make fmt lint test build`) plus `make test-system` plus `make vulncheck` plus `make test-kind` MUST all exit 0.
7. **Foreground regression check**: `make kind-port-forward` (the existing foreground variant) MUST still pass its existing `tests/system/kind/us1_smoke_test.go` regression covering Ctrl-C cleanup (FR-024, SC-006).

The plan/tasks output for this feature will include these seven items as a Validation Gate section in `tasks.md` so they are not forgotten at implementation time.

---

## Phase 0 — Research

See `research.md` for the consolidated decisions on the seven open design questions listed in the gap analysis. Highlights:

- **R1 — PVC concurrency**: Single-node Kind + RWO is safe for Job + Deployment co-mount on the same node (Kubernetes mounts the PV at the node level once and shares across pods on that node). No multi-attach needed; no StorageClass change.
- **R2 — Seeder location**: `cmd/secret-seeder/main.go` (matches existing convention). Seed *data* in `examples/data/seeds.yaml`.
- **R3 — Seed file schema**: Minimal YAML — a top-level `seeds:` list of `{ path: string, value: string | base64 }` entries. See `contracts/seeds-yaml-schema.md`.
- **R4 — Background port-forward bookkeeping**: `.cache/kind/port-forward/{pids,logs/}` (mirrors the existing `.cache/tools/` convention for workspace-local state).
- **R5 — Seeder Docker base**: `FROM scratch` matching the existing service images (pure Go, no shell).
- **R6 — Job completion detection in `kind-wait`**: `kubectl wait --for=condition=complete --timeout=60s job/secret-seeder -n agentkeeper`.
- **R7 — Idempotency strategy**: Overwrite-by-default. Seeder writes each entry unconditionally per run; the `pkg/secret.FileProvider.Write` already handles atomic write-then-rename internally.
- **R8 — `jq` install hint in preflight**: per-OS hint (`brew install jq` on macOS, `apt-get install jq` on Debian/Ubuntu, etc.).

## Phase 1 — Design & Contracts

See:
- `data-model.md` — `SeedSpec`, `SeedEntry`, `SeederConfig`, `JobRuntimeState`, `PortForwardBookkeeping`.
- `contracts/seeder-cli.md` — `secret-seeder` CLI flags, env-var overrides, exit codes, log shape.
- `contracts/seeds-yaml-schema.md` — `examples/data/seeds.yaml` schema with examples.
- `contracts/make-targets-delta.md` — delta against `specs/010-kind-up-dev/contracts/make-target-contract.md` for the three new targets (`kind-example`, `kind-port-forward-bg`, `kind-port-forward-stop`) and the touched targets (`kind-build`, `kind-load`, `kind-wait`, `preflight`).
- `contracts/example-script.md` — `kind/scripts/example.sh` contract: required environment, step sequence, stdout format, exit codes.
- `quickstart.md` — reviewer-facing end-to-end walkthrough (matches the SC-007 ≤15-minute path).
- `AGENTS.md` SPECKIT block — updated by `.specify/scripts/bash/update-agent-context.sh` to point at this plan.

### Post-design Constitution Re-check

| Principle | Status after design | Notes |
|---|---|---|
| I. Test-First | ✅ | Each new artifact has its corresponding `//go:build kind` system test enumerated above. Unit tests for the seeder binary's config parser and seed-list loader are planned before the binary itself per TDD. |
| II. Simple | ✅ | Design adds exactly one new Go binary (~150 LoC estimated), three small shell scripts, one Job manifest, and one YAML schema. No frameworks, no DI containers, no plugin systems. |
| III. Layer Boundaries | ✅ | Seeder is transport-only over `pkg/secret`. Example script is HTTP-only. Background port-forward is a process-management script — no application logic. |
| IV. Interface-Driven Composition | ✅ | No new interfaces. Reuses `pkg/secret` interfaces. |
| V. Security/Errors/Observability | ✅ | Encryption invariant verified by validation-gate step 4. Seeder logs `seed.write.success` / `seed.write.failure` per entry with structured fields. Example script emits structured progress lines parseable by the matching system test. |

**Constitution re-check PASSES post-design.** Ready for `/speckit-tasks`.
