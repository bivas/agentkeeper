# Implementation Plan: One-Command Kind Bring-Up (`make kind-up`) for Agentkeeper

**Branch**: `010-kind-up-dev` | **Date**: 2026-05-05 | **Spec**: `specs/010-kind-up-dev/spec.md`
**Input**: Feature specification from `/specs/010-kind-up-dev/spec.md`

## Revision History

| Cycle | Date | Trigger | HEAD | Summary |
|------:|------|---------|------|---------|
| LLD-0 | 2026-05-05 | Initial LLD authoring under `/speckit-plan` (PE post-PRD board approval `71d6ab1a-bf66-4898-9ebe-ae21542a0307`). | `e8a705183be7299be953b4827b826acd09dcbf4b` | Three-layer LLD landed (Make/Kind contract + 6 manifest fixes + audit `MultiAuditor` + HTTP sink); Track A (PO) and Track B (Codex LLD Reviewer) fanned out in same batch (AGE-12 / AGE-13). |
| LLD-1 | 2026-05-05 | **Track B return — FAIL** with 4 cross-artifact consistency findings (Codex LLD Reviewer comment on AGE-13 at 2026-05-05T16:03:06Z). | _this cycle_ | Re-plan in place per PE AGENTS.md §3 (LLD-stage Track B return — NOT counted against the 5-cycle post-implementation cap; no `re-plan-ledger` append per Policy 9). Remediations: (a) **Finding 1 / Consistency — duplicate make-target contract** — the duplicate `contracts/make-targets.md` file is gone from disk (only `contracts/make-target-contract.md` remains as the single canonical Make-target contract); `plan.md` references updated from the speculative `make-targets.md` to the actual on-disk `make-target-contract.md`. The speculative `contracts/service-config.md` is also gone from disk; the per-service `auditor.*` config block (FR-060) is authoritatively documented in `contracts/audit-http-sink.md` §5 (Per-service config block — YAML, Go struct, defaults, env var bindings, constructor wiring), so no separate service-config file is needed. (b) **Finding 2 / Traceability — AGE-7 vs AGE-10 for the OpenBao follow-up** — verified against the Paperclip API: **AGE-7** is the actual issue tracking the OpenBao bring-up ("AGE-1.D: PROVIDER=openbao path — cert-manager + Stakater Reloader + agentkeeper-ca + in-cluster OpenBao"); AGE-10 is a placeholder reference for the future `agentkeeper` operator (FR-081, no Paperclip issue exists yet). All FR-082 / FR-080 / FR-G2 OpenBao references in `plan.md` (Summary, Constraints, Decision 6 diagnostic body), `data-model.md` (Entity 8 PROVIDER switch table), `research.md` (Decision R6 diagnostic body), and `spec.md` (US-3 OOS comment, FR-080) standardised to **AGE-7**. AGE-10 references for the FR-081 operator (`quickstart.md` §9 / §11 and `kustomize-layout.md` §8) are unchanged. (c) **Finding 3 / Consistency — kustomize-layout vs plan/data-model layout drift** — `plan.md` §Project Structure reconciled to match `contracts/kustomize-layout.md` as the authoritative manifest contract: `secret-broker/base/` now lists `pvc-audit.yaml` + `pvc-secrets.yaml` + `secret-encryption-key.yaml` (three files per `kustomize-layout.md` §1/§2.4, replacing the previous combined `pvc.yaml` + `encryption-key-secret.yaml`); the DEV-only overlay root is split into `dev/db-secrets/base/{client-admin-db.yaml,session-manager-db.yaml,kustomization.yaml}` (per kustomize-layout.md §7) + `dev/kind/{kustomization.yaml,auditor-config-patch.yaml}` (per kustomize-layout.md §4); the speculative `deploy/kustomize/agentkeeper/` aggregation root is removed in favour of the single `dev/kind/` aggregation overlay (one Kustomize root per Kind apply, matching the Make-target-contract `kind-deploy-stack` recipe). The Constitution Check II + V rationale, Constraints, and Scale/Scope blocks are updated to match. `data-model.md` already follows the canonical layout (Entities 2.b/2.c/2.d/2.e), so only `plan.md` required reconciliation. (d) **Finding 4 / Hygiene — Revision History + closure addendum** — this LLD-1 row is the Revision History entry; the trailing **Track B Closure Scope addendum** at the end of this file is the bidirectional linkage to the AGE-13 audit and the gating policy. |

## Summary

Ship a single-command Kind bring-up of the Agentkeeper file-provider stack
that contributors can run from a clean machine in under 10 minutes
(SC-001). The deliverable is three layers cut along the spec's FR-A / FR-B
/ FR-C / FR-D / FR-E / FR-F partitioning:

1. **A new `make kind-*` contract** (FR-A, twelve targets) decomposed into
   small, idempotent Bash helpers under a new `kind/` directory. The
   Make recipes are thin orchestrators; the helpers (`kind/scripts/*.sh`)
   carry the conditional logic, ordered-readiness loop, diagnostics, and
   the `PROVIDER` switch (FR-080). `kind-wait` is standalone-runnable
   (FR-007) so the contributor's debugging loop is "re-run a target"
   rather than "tear down and redo".
2. **Six concrete manifest fixes** (FR-B, FR-C) inside `deploy/kustomize/`
   that make `kubectl apply -k deploy/kustomize/**` actually apply on
   Kind: image-name regression on the two `agentkeeper:latest`
   Deployments, the rename `deploy/kustomize/base/` →
   `deploy/kustomize/client-auditor/base/` (FR-022), the missing PVCs +
   encryption-key Secret on the broker base (FR-023), the namespace pin
   (FR-024), the broker readiness-probe path (FR-025), the broker- and
   auditor-NetworkPolicy / pod-label gap (FR-026, Q1=A), a new kind-only
   `deploy/kustomize/postgres/base/` manifest set (FR-040), kind-only
   DB-credential Secrets + a kind-only encryption-key Secret (FR-041,
   FR-042), and a regenerated OpenBao overlay golden (FR-027).
3. **Restart-safe central audit ingest** (FR-D, Q2=A board override).
   `pkg/audit` gains an additive HTTP sink (`pkg/audit/http_sink.go`)
   plus a small composing `MultiAuditor` (`pkg/audit/multi.go`) that
   keeps the existing FileWriter as the per-pod fallback while POSTing
   each event to the central `client-auditor` `/v1/events` endpoint.
   Every calling service (`client-admin`, `session-manager`,
   `secret-broker`) gets a new `auditor.base_url` ConfigMap key; when
   set, the multi-auditor is wired; when unset (today's docker-compose
   path), the FileWriter behaviour is preserved unchanged. The
   reconciled NetworkPolicies (FR-064) permit service → auditor traffic.
   Layer-boundary (FR-202): the HTTP client lives in `pkg/audit`, not in
   service business logic.

`PROVIDER=file` is the only path that lands in this feature (Q3=B);
`PROVIDER=openbao` exits with a clear diagnostic pointing at the
follow-up issue (FR-082 / AGE-7). The `PROVIDER` knob exists in the
Make contract from day one so the follow-up is a drop-in delta. The
OpenBao overlay golden file (FR-027) is regenerated in the same change
so `make kustomize-check` stays green after the rename, the namespace
pin, and the new pod-template labels.

Test strategy honours Constitution Principle I and spec SC-005: each of
US-1…US-5 ships with at least one stored end-to-end system test
(`//go:build system` for the Testcontainers-resident US-2 audit-pipeline
test, `//go:build kind` for the four Kind-host tests). `make test-kind`
is added as an opt-in gate for the Kind-host tests; `make test-system`
remains the default Testcontainers gate (no regressions). Validation
gates `make fmt`, `make lint`, `make test-unit`, `make test-system`,
`make vulncheck`, AND `make kustomize-check` MUST continue to exit 0
post-merge (FR-G3 / SC-006).

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per
constitution §Technical Standards). No Go version bump is introduced.

**Primary Dependencies**: no **new** Go dependencies. The HTTP sink uses
the standard library (`net/http`, `encoding/json`, `context`, `time`,
`go.uber.org/zap`, `go.opentelemetry.io/otel`) — all already direct
dependencies of `pkg/audit`. The `client-auditor` ingress contract
(`POST /v1/events`, `POST /v1/events/batch`) already exists at
`internal/auditor/transport/http/routes.go:21` and `:22`; the broker /
admin / session services consume it as HTTP clients only. New
host-side tooling: `kind` v0.20+, `kubectl` v1.29+, `bash` 4+, `make`,
`docker` 20.10+ (documented in `docs/kind.md` per FR-100). No
host-side `helm` or `cert-manager` is required for the file path
(spec §Edge Cases — "Cluster-wide platform add-ons not present").

**Storage**:

- **Kind-only Postgres** (FR-040 / FR-C): an in-cluster
  `StatefulSet` ships under `deploy/kustomize/postgres/base/` with one
  `PersistentVolumeClaim` (default `standard` StorageClass, Kind's
  Rancher local-path provisioner per spec §Assumptions) and an
  `initdb` ConfigMap that creates both `agentkeeper_admin` and
  `agentkeeper_session` on first boot (mirroring the existing
  `deploy/postgres-init/01-create-admin-db.sh` semantics).
- **Existing PVCs preserved**: `secret-broker-audit`,
  `secret-broker-secrets`, and `client-auditor-data` already exist as
  PVC manifests on disk; the broker base just needs to *list* them in
  its `kustomization.yaml` (FR-023).
- **No new persistent stores** outside the kind-only Postgres set and
  the broker base PVC listings.

**Testing**: Go `testing` + `testify` + `Testcontainers-go` for the
existing system suite. Two new test surfaces:

- **Stored Testcontainers system test** for US-2 (Q2=A audit pipeline)
  under `tests/system/us2_audit_http_sink_test.go` (`//go:build
  system`). Spins up: (a) `postgres:18-alpine` via the existing
  `pgcontainer.Start` helper; (b) the `client-auditor` binary via
  `internal/testutil/auditorcontainer/` (new helper, mirrors the
  existing `pgcontainer` shape); (c) one in-process `secret-broker` (or
  the broker binary, decided in tasks) configured with the auditor's
  ephemeral host port; walks the FR-061 demo flow; asserts the
  auditor's `/v1/events` ingest fires (counter increments) AND the
  auditor's persisted JSONL file contains the expected events. This
  satisfies SC-003 + SC-005 for US-2 *via Testcontainers* (constitution
  Principle I literal compliance).
- **Stored Kind-host system tests** for US-1 / US-3 / US-4 / US-5 under
  `tests/system/kind/` (`//go:build kind`). They invoke the real
  host-side `make kind-*` targets via `os/exec` and assert exit codes
  + diagnostic substrings. They are NOT gated by `make test-system`
  (Docker-in-Docker spinning Kind is materially more complex without
  changing the test signal — see Complexity Tracking row 1). They are
  gated by a new `make test-kind` target documented in `docs/kind.md`
  and run in the contributor's local loop and an opt-in CI workflow
  (the CI workflow is *not* added in this PRD per spec §Out of Scope).

**Target Platform**: Linux containers on Kubernetes for the runtime
services (no change). New contributor-facing Kind path runs on
macOS / Linux / WSL2 hosts with Docker Desktop or Docker Engine.

**Project Type**: Multi-service Go repository (existing) plus a new
manifest set + a new contributor-facing Make/Kind toolchain. No new
service binary is introduced.

**Performance Goals**:

- SC-001: `make tools && make kind-up` completes in **< 10 min**
  wall-clock on a typical developer laptop with the documented
  prerequisites met. This budget covers Kind cluster create (~30 s),
  four `docker build` invocations (~3–5 min cold cache), `kind load
  docker-image` x4 (~30–60 s), Kustomize apply (~15 s), and ordered
  readiness wait (~60 s).
- SC-002: every `/healthz` returns 2xx within **1 s** via
  `make kind-port-forward` after `kind-up` returns 0.
- HTTP-sink emission latency: p99 < 50 ms steady-state when the
  auditor is co-located in the same cluster. Bounded retry budget
  caps end-to-end emission per the contract in
  `contracts/audit-http-sink.md` §2: **MaxAttempts = 4** (1 initial +
  3 retries), explicit backoff schedule **[100 ms, 500 ms, 2 s]** with
  ±20 % symmetric jitter, per-attempt **HTTP timeout 5 s**. Worst-case
  total ≈ 4 × 5 s + (100 ms + 500 ms + 2 s) × 1.2 ≈ 23.1 s, but the
  sink MUST respect `ctx.Done()` between attempts so the calling
  goroutine's context (typically 5–10 s for broker / session-manager
  request paths) bounds wall time well below the worst case.

**Constraints**:

- **Layer separation (FR-202, Constitution Principle III)** —
  `pkg/audit` is the only package that may import `net/http` for the
  audit egress path. Service business logic (`internal/admin/...`,
  `internal/session/...`, `internal/broker/...`) MUST consume the
  `audit.Auditor` interface only.
- **No silent failure (FR-200, Constitution Principle V)** — the
  HTTP sink, the Make-target diagnostics (`kind-wait`, `kind-up`),
  and the `PROVIDER=openbao` exit path all fail loudly with an
  actionable diagnostic line. The HTTP sink's "drop after retry
  exhaustion" is logged at `Error` level (`audit.http.failed`) and
  bumps the `audit_http_emit_total{status="failure"}` counter
  (per contract §6) — drop is loud, not silent.
- **Existing `make kustomize-check` stays green (FR-027 / SC-006)**
  — the OpenBao overlay golden file is regenerated in the same
  change. Any future LLD review or implementation must run
  `make kustomize-regenerate` after touching `deploy/kustomize/**`
  paths and commit the regenerated golden.
- **Q3=B scope envelope** — no cert-manager, no Stakater Reloader,
  no `agentkeeper-ca` ClusterIssuer, no in-cluster OpenBao
  Deployment, no KV-v2 / JWT-auth bootstrap. Those are explicitly
  the FR-082 / AGE-7 follow-up.
- **No production-path regressions** — the kind-only Postgres
  StatefulSet + its `postgres-credentials` Secret, the two
  DEV-only DB-credential Secrets (`client-admin-db`,
  `session-manager-db`), and the broker-base
  `secret-broker-encryption-key` DEV stub all carry the
  `agentkeeper.io/dev-only: "true"` label AND a top-of-file
  `# DEV-ONLY — do not apply to production` comment in every
  manifest (FR-042). The DEV-only Secrets and Postgres live under
  `deploy/kustomize/postgres/base/` and
  `deploy/kustomize/dev/db-secrets/base/`; the `dev/kind/`
  aggregation overlay propagates the dev-only label via
  `commonLabels` so production overlays remain physically separated
  (per `contracts/kustomize-layout.md` §8).

**Scale/Scope**:

- 12 new Make targets (FR-002 contract).
- 1 new top-level `kind/` directory (1 cluster spec + 6 helper
  scripts).
- 6 manifest gaps closed across 4 service bases + 1 new
  `postgres/base/` + 1 new `dev/db-secrets/base/` + 1 new
  `dev/kind/` aggregation overlay.
- ~150 LOC of new Go production code split across `pkg/audit`
  (HTTP sink + multi-auditor + constructor) and `cmd/{client-admin,
  session-manager, secret-broker}` (config-loading wiring for the
  new `auditor.base_url` knob).
- ~600 LOC of new Go test code (1 Testcontainers-based US-2 system
  test, 4 Kind-host system tests under a new build tag, plus unit
  tests for the HTTP sink, the multi-auditor, and the
  `auditor.base_url` config parsing on each service).
- 1 new `docs/kind.md` (~250 lines) covering FR-100's matrix.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Rationale |
|-----------|--------|-----------|
| **I. Test-First Delivery** | PASS | Each of US-1…US-5 has at least one stored end-to-end system test. **US-2 (audit pipeline)** is fully Testcontainers-based at `tests/system/us2_audit_http_sink_test.go` (`//go:build system`, runs inside `make test-system`) — Postgres + the `client-auditor` binary + the new HTTP sink end-to-end. **US-1 / US-3 / US-4 / US-5** are stored Go tests at `tests/system/kind/` (`//go:build kind`, gated by the new `make test-kind` opt-in target) that invoke the real host `make kind-*` targets via `os/exec` against a real Kind cluster — Testcontainers-style discipline (stored Go test, realistic dependency, asserts behavioural outcome) but with the host's `kind` binary as the dependency rather than a Testcontainers container, because Kind itself *is* a Docker-in-Docker tool and standing it up inside another Testcontainer is materially more complex without changing the test signal (see Complexity Tracking row 1). TDD ordering: every new file is preceded by a failing unit test (HTTP sink, multi-auditor, `auditor.base_url` parsing on each service config), and each Kind-host system test lands as a failing skeleton before its underlying Make target / manifest fix is implemented (Phase 4 §Tasks ordering). |
| **II. Simple, Production-Grade Design** | PASS | No new packages or interfaces are introduced beyond the minimum needed to satisfy FR-061 + FR-202. The audit HTTP sink is a single Go file (`pkg/audit/http_sink.go`) implementing the existing `audit.Auditor` interface; the `MultiAuditor` (`pkg/audit/multi.go`) is a 30-line composer that fans `Write` / `WriteBatch` / `Close` / `Health` to an ordered `[]Auditor`. Two simpler alternatives considered and rejected: (a) **Wrap `FileWriter` directly with HTTP-emit-on-write** — rejected because it forces every consumer to take the HTTP behaviour and breaks the "additive when configured" semantics in FR-061; (b) **Add a separate goroutine pump that tails the JSONL file** — rejected because it adds a fan-out asynchrony layer (channel + buffer + worker) and would lose the synchronous "events arrive at the auditor in the same order they're recorded locally" property that SC-003 leans on. The Make/Kind contract is twelve thin recipes that delegate to single-responsibility Bash helpers under `kind/scripts/` — no Go orchestrator, no operator, no Helm chart. The kind-only Postgres set is a single `StatefulSet` + `Service` + `initdb` ConfigMap (no operator, no high-availability, no chart). |
| **III. Explicit Layer Boundaries** | PASS | The audit HTTP sink is sited in `pkg/audit` (infrastructure layer). Service business logic (`internal/admin/...`, `internal/session/...`, `internal/broker/...`) consumes the existing `audit.Auditor` interface only; no new HTTP client is acquired in any business package (FR-202 asserted by a `golangci-lint` `forbidigo` rule documented in `contracts/audit-http-sink.md` §6). The Kind manifests live entirely under `deploy/kustomize/**` and `kind/`; no Go code references manifest paths or assumes Kind-vs-production execution context. The `PROVIDER` switch is a Make-level binary (`PROVIDER=file` vs `PROVIDER=openbao`); the value is read by `kind/scripts/lib.sh` only — no runtime Go code branches on it. |
| **IV. Interface-Driven Composition** | PASS | The single new seam is at `pkg/audit/auditor.go`'s `Auditor` interface, which already exists; the HTTP sink and the `MultiAuditor` both implement it. No speculative interface is introduced in `cmd/*` — service-side wiring is a single concrete `audit.NewAuditor(cfg, logger)` constructor call. The `PROVIDER` knob is a Make-level switch backed by helper-script branching, not a Go interface seam (the `openbao` follow-up will plug in at the manifest layer, not at any Go interface). |
| **V. Security, Errors, and Observability** | PASS | **Security**: kind-only DB-credential Secrets (under `deploy/kustomize/dev/db-secrets/base/`), the kind-only Postgres credentials Secret (under `deploy/kustomize/postgres/base/`), and the broker-base DEV-only encryption-key Secret all carry the `agentkeeper.io/dev-only: "true"` label so production overlays cannot consume them by accident (FR-042). NetworkPolicies are reconciled (FR-026 / Q1=A) instead of dropped on Kind — strict broker + auditor ingress rules are exercised. The HTTP sink rejects non-2xx responses and never silently drops events without an Error log + counter bump. **Errors**: every Make target has an explicit non-zero exit + a one-line diagnostic naming the failing resource (FR-007, FR-200). The `PROVIDER=openbao` path exits with a clear pointer at the follow-up issue (FR-080) — no silent fallback. **Observability** (per `contracts/audit-http-sink.md` §6 — single source of truth): the HTTP sink emits `audit_http_emit_total{status=success\|retry\|failure\|rejected}` counter, `audit_http_emit_duration_seconds` histogram (labelled by `status` ∈ {`success`, `failure`, `rejected`}), `audit_http_emit_attempts` histogram (no labels — distribution of attempts per Write), and `audit_multi_sink_failures_total{sink_index, error_kind}` counter on the composing `MultiAuditor`. Structured Zap logs use the keys `audit.http.emit` (Info), `audit.http.retry` (Warn), `audit.http.failed` (Error), `audit.http.rejected` (Warn), and `audit.multi.sink_failure` (Warn). Span names: `audit.HTTPSink.Write` and `audit.MultiAuditor.Write`. The `client-auditor`'s existing `/healthz` and emitted-events counter are unchanged. |
| **Toolchain (Technical Standards)** | PASS | Required Make targets unchanged (`build`, `test`, `test-unit`, `test-system`, `lint`, `fmt`, `vulncheck`, `all`, `kustomize-check`, `kustomize-regenerate`). New targets are *additive*: `kind-create`, `kind-build`, `kind-load`, `kind-load-infra`, `kind-deploy-platform`, `kind-deploy-stack`, `kind-up-kustomize`, `kind-wait`, `kind-up`, `kind-down`, `kind-status`, `kind-port-forward`, plus the opt-in `test-kind`. `cobra`, `viper`, `zap`, OpenTelemetry, `testify`, `golangci-lint`, `gofmt`, `goimports` are all already wired and unchanged. |

**Complexity Tracking**: one justified deviation (Kind-host system tests
are not Testcontainers-resident). All other principles pass clean.

## Project Structure

### Documentation (this feature)

```text
specs/010-kind-up-dev/
├── plan.md              # This file (Phase 2 output of /speckit-plan)
├── research.md          # Phase 0 output — kind cluster spec, audit-sink design, manifest fix decisions
├── data-model.md        # Phase 1 output — entities (kind cluster, manifest set, audit pipeline, etc.)
├── quickstart.md        # Phase 1 output — contributor-facing run sheet (the runnable §6 of FR-100)
├── contracts/
│   ├── make-target-contract.md  # Phase 1 output — twelve Make targets: inputs, outputs, exit codes, idempotency, diagnostic format, test mapping
│   ├── audit-http-sink.md       # Phase 1 output — HTTP sink contract (POST /v1/events, retry, metrics) + per-service `auditor.*` config block (§5)
│   └── kustomize-layout.md      # Phase 1 output — post-feature `deploy/kustomize/` layout, per-base resource lists, FR-026 label matrix, `dev/kind/` aggregation overlay, postgres + dev/db-secrets bases
├── checklists/
│   └── requirements.md          # Created at /speckit-specify time (PO phase)
└── tasks.md             # Phase 2 output (NOT created by /speckit-plan — generated by /speckit-tasks after board LLD approval)
```

### Source Code (repository root — edit + new surfaces)

```text
# --- New top-level Make/Kind toolchain ---
kind/                                                    # NEW dir (FR-A scaffolding)
├── cluster.yaml                                         # NEW (FR-001 — Kind v1alpha4 cluster spec; single-node, default StorageClass)
└── scripts/
    ├── lib.sh                                           # NEW — shared bash helpers (kubectl wrapper, namespace ensure, PROVIDER guard)
    ├── wait.sh                                          # NEW (FR-007 — standalone-runnable ordered readiness with per-milestone log lines + diagnostic on failure)
    ├── status.sh                                        # NEW (FR-009 — one-shot Deployments/PVCs/Services health table)
    ├── port-forward.sh                                  # NEW (FR-010 — multiplex broker:8080, admin:8081, session:8082, auditor:8088)
    ├── deploy-stack.sh                                  # NEW (FR-A — Kustomize apply orchestration; PROVIDER-aware)
    └── diagnose.sh                                      # NEW (FR-B/SC-004 — failure-mode → suggested-command map for kind-wait)

# --- Makefile (extended; existing targets preserved) ---
Makefile                                                 # EDIT — add 13 new targets (12 kind-* + test-kind); preserve `all`, existing recipes, `kustomize-check`

# --- Manifest fixes (FR-B / FR-C / FR-D) ---
deploy/kustomize/base/                                   # RENAME to deploy/kustomize/client-auditor/base/ (FR-022)
deploy/kustomize/client-auditor/base/
├── deployment.yaml                                      # EDIT (FR-020 — image: agentkeeper:latest → client-auditor:latest; FR-021 — imagePullPolicy: IfNotPresent)
├── networkpolicy.yaml                                   # PRESERVED (already permits agentkeeper.io/role: internal-service ingress; no edit)
├── service.yaml, configmap.yaml, pvc.yaml               # PRESERVED (moved with rename)
└── kustomization.yaml                                   # PRESERVED (FR-024 namespace: agentkeeper added)

deploy/kustomize/client-admin/base/
├── deployment.yaml                                      # EDIT (FR-020 — image: agentkeeper:latest → client-admin:latest; FR-021 — imagePullPolicy: IfNotPresent; FR-026 — pod-template labels role: broker-client + agentkeeper.io/role: internal-service; new env AGENTKEEPER_AUDIT_BASE_URL via configmap)
└── kustomization.yaml                                   # EDIT (FR-024 — namespace: agentkeeper)

deploy/kustomize/session-manager/base/
├── deployment.yaml                                      # EDIT (FR-026 — pod-template labels role: broker-client + agentkeeper.io/role: internal-service; new env AGENTKEEPER_AUDIT_BASE_URL via configmap)
└── kustomization.yaml                                   # EDIT (FR-024 — namespace: agentkeeper)

deploy/kustomize/secret-broker/base/
├── deployment.yaml                                      # EDIT (FR-025 — readinessProbe → /readyz; FR-026 — pod-template labels role: broker-client + agentkeeper.io/role: internal-service; new env AGENTKEEPER_AUDITOR_BASE_URL via configmap)
├── configmap.yaml                                       # EDIT (FR-060 — auditor.base_url config key; final value injected by the dev/kind/ overlay's auditor-config-patch.yaml)
├── networkpolicy.yaml                                   # EDIT (FR-064 — egress to client-auditor:8088; dev/kind/ overlay adds egress to postgres:5432)
├── pvc-audit.yaml                                       # NEW (FR-023 — secret-broker-audit PVC; per kustomize-layout.md §1)
├── pvc-secrets.yaml                                     # NEW (FR-023 — secret-broker-secrets PVC; per kustomize-layout.md §1)
├── secret-encryption-key.yaml                           # NEW (FR-023 — secret-broker-encryption-key DEV-only stub; satisfies the in-base resolvability invariant from kustomize-layout.md §2.4; production overlays replace this Secret value)
└── kustomization.yaml                                   # EDIT (FR-023 — list pvc-audit.yaml + pvc-secrets.yaml + secret-encryption-key.yaml; FR-024 — namespace: agentkeeper)

deploy/kustomize/secret-broker/overlays/openbao/
├── overlay-rendered.golden.yaml                        # REGENERATED (FR-027 — `make kustomize-regenerate` after rename + namespace pin + label additions)
└── README.md                                           # EDIT — update path references after FR-022 rename

# --- New kind-only Postgres base (FR-C / FR-040) ---
# Per contracts/kustomize-layout.md §6.
deploy/kustomize/postgres/base/                          # NEW dir (DEV-only)
├── statefulset.yaml                                     # NEW — postgres:18-alpine StatefulSet, 1 PVC via volumeClaimTemplates, envFrom postgres-credentials Secret (POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB)
├── service.yaml                                         # NEW — ClusterIP postgres:5432
├── initdb-configmap.yaml                                # NEW — CREATE DATABASE agentkeeper_admin (mirrors deploy/postgres-init/01-create-admin-db.sh)
├── secret-credentials.yaml                              # NEW (DEV-ONLY) — postgres-credentials Secret (POSTGRES_USER/PASSWORD/DB)
└── kustomization.yaml                                   # NEW — namespace: agentkeeper, commonLabels: agentkeeper.io/dev-only: "true"

# --- New DEV-only DB-credential Secrets (FR-C / FR-041) ---
# Per contracts/kustomize-layout.md §7. Lives under dev/db-secrets/base/
# (NOT under each service's base/) so production overlays cannot consume
# DEV credentials by accident (FR-042).
deploy/kustomize/dev/db-secrets/base/                    # NEW dir (DEV-only)
├── client-admin-db.yaml                                 # NEW (FR-041, DEV-ONLY) — Secret client-admin-db, key url → postgres://…/agentkeeper_admin
├── session-manager-db.yaml                              # NEW (FR-041, DEV-ONLY) — Secret session-manager-db, key url → postgres://…/agentkeeper_session
└── kustomization.yaml                                   # NEW — commonLabels: agentkeeper.io/dev-only: "true"

# --- New Kind aggregation overlay (FR-A / FR-060) ---
# Per contracts/kustomize-layout.md §4. This is the SINGLE Kustomize root
# `make kind-deploy-stack` applies (`kubectl apply -k deploy/kustomize/dev/kind/`).
# It composes the postgres base + the four service bases + the dev/db-secrets
# base, AND patches each calling service's ConfigMap to inject auditor.base_url.
# No separate `deploy/kustomize/agentkeeper/` aggregation root is introduced;
# the dev/kind/ overlay is the contributor-facing entry point for Kind.
deploy/kustomize/dev/kind/                               # NEW dir (DEV-only Kind aggregation)
├── kustomization.yaml                                   # NEW — namespace: agentkeeper; commonLabels: agentkeeper.io/dev-only: "true"; resources: ../../postgres/base + ../../{client-auditor,client-admin,session-manager,secret-broker}/base + ../db-secrets/base; patches: auditor-config-patch.yaml
└── auditor-config-patch.yaml                            # NEW (FR-060) — strategic-merge patch (or configMapGenerator behavior: merge) injecting auditor.base_url=http://client-auditor.agentkeeper.svc.cluster.local:8088 into each calling service's ConfigMap

# --- Audit pipeline (FR-D) ---
# All field names, defaults, and constructor signatures pinned by
# contracts/audit-http-sink.md §3 (Public Go API additions) + §5
# (Per-service config block) — that contract is the single source of truth.
pkg/audit/
├── http_sink.go                                         # NEW — HTTPSink struct implementing Auditor; POST /v1/events; bounded backoff (MaxAttempts=4 default, Backoffs=[100ms,500ms,2s] ±20% jitter, HTTPTimeout=5s/attempt); OTel counters per contract §6
├── http_sink_test.go                                    # NEW — unit tests (httptest.Server fixture, retry-on-503, retry-on-408/429, 4xx-terminal, drop-after-exhaustion, sanitize-before-emit, ctx-cancel-respects-Done, 429-honours-Retry-After) — see contract §8 unit-test table
├── multi.go                                             # NEW — MultiAuditor; ordered sinks (file at index 0); Write fan-out (primary err propagates, secondary err logged + counted via audit_multi_sink_failures_total{sink_index, error_kind}); Close in reverse declaration order (LIFO); Health composition
├── multi_test.go                                        # NEW — unit tests (file-only, file+http, primary-failure-propagates, secondary-failure-swallowed, file-sink-must-be-index-0 invariant, Close LIFO order) — see contract §8
├── errors.go                                            # EDIT — add ErrAuditorRejected (4xx terminal), ErrEmissionFailed (bounded retries exhausted) per contract §3
└── auditor.go                                           # EDIT — add HTTPConfig{BaseURL, Timeout, MaxAttempts, Backoffs []time.Duration, HTTPClient *http.Client}; export NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error); export NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error); existing Auditor interface and existing exports UNCHANGED

# --- Service-side audit wiring (FR-D — config only; no business-logic touches) ---
# Per contract §5: each calling service adds a separate AuditorConfig block
# (NOT extending the existing Audit FileWriter struct). The service's
# constructor branches on AuditorConfig.BaseURL == "".
cmd/secret-broker/config.go                              # EDIT — add AuditorConfig{BaseURL, Timeout, MaxAttempts} field on AppConfig (defaults BaseURL="", Timeout=5s, MaxAttempts=4); env bindings AGENTKEEPER_AUDITOR_BASE_URL/_TIMEOUT/_MAX_ATTEMPTS via existing SetEnvKeyReplacer
cmd/secret-broker/config_test.go                         # EDIT — cover the new auditor.* env + yaml surface (default empty preserves file-only path; populated BaseURL routes through MultiAuditor)
cmd/secret-broker/main.go                                # EDIT — extract newAuditor(cfg, logger) helper per contract §5: builds NewFileAuditor; if cfg.Auditor.BaseURL=="" returns file alone; else builds NewHTTPAuditor and returns NewMultiAuditor(logger, file, http)
cmd/client-admin/config.go                               # EDIT — same AuditorConfig block
cmd/client-admin/main.go                                 # EDIT — same newAuditor(cfg, logger) helper
cmd/session-manager/config.go                            # EDIT — same AuditorConfig block
cmd/session-manager/main.go                              # EDIT — same newAuditor(cfg, logger) helper

deploy/client-admin-config.yaml                          # EDIT — add auditor.base_url/timeout/max_attempts example (commented, OFF by default for non-Kind path)
deploy/session-manager-config.yaml                       # EDIT — same
deploy/config.yaml (broker)                              # EDIT — same

# --- Documentation (FR-F) ---
docs/kind.md                                             # NEW — prerequisites, full Make-target table, PROVIDER scope, port-forward map, troubleshooting matrix, resource budget
docs/development.md                                      # EDIT (FR-101) — fix stale references to deploy/kustomize/base/ → deploy/kustomize/client-auditor/base/; add a one-paragraph pointer to docs/kind.md

# --- System tests (Constitution Principle I + SC-005) ---
tests/system/us2_audit_http_sink_test.go                 # NEW (//go:build system) — US-2 audit-pipeline Testcontainers test (postgres + client-auditor + broker, end-to-end)
tests/system/kind/                                       # NEW dir (//go:build kind) — gated by new `make test-kind`
├── us1_kind_up_smoke_test.go                            # NEW — assert `make kind-up` exits 0 on a clean cluster, four /healthz return 2xx
├── us3_kind_wait_recovery_test.go                       # NEW — assert `make kind-wait` exits 0 after `kubectl delete pod` and non-zero with diagnostic on a deliberate ImagePullBackOff fixture
├── us4_kind_down_idempotent_test.go                     # NEW — assert `make kind-down` followed by re-run both exit 0 and leave no residue
└── us5_manifest_regression_matrix_test.go               # NEW — six-row regression matrix, each row deliberately regresses one of the FR-B / FR-C gaps and asserts non-zero exit + diagnostic substring

internal/testutil/auditorcontainer/                      # NEW dir — Testcontainers helper for client-auditor binary
├── auditorcontainer.go                                  # NEW — mirrors pgcontainer shape; Start(ctx) returns *AuditorContainer with HostPort + JSONLDir methods
└── auditorcontainer_test.go                             # NEW — sanity test (Start + Close + healthz)

# --- Optional: golangci-lint configuration enforcement (FR-202) ---
.golangci.yml                                            # EDIT — add `forbidigo` rule denying `net/http` imports under `internal/admin/...`, `internal/session/...`, `internal/broker/...` for the `/auditor` path
```

**Structure Decision**: This repository is already organised as four
Go microservices (`client-auditor`, `client-admin`, `session-manager`,
`secret-broker`) sharing one Go module, one `Dockerfile` (single
shared runtime stage with four service-specific stages), one
`Makefile`, and per-service Kustomize bases under `deploy/kustomize/`.
This feature *extends* that layout in three places:

1. A new top-level `kind/` directory holds the cluster spec and the
   helper Bash scripts that the Make recipes delegate to. The Make
   recipes themselves stay in the existing `Makefile` (no per-feature
   Makefile fragmentation).
2. The Kustomize tree is normalised to a uniform
   `deploy/kustomize/<service>/base/` shape (FR-022 rename), gains a
   new `postgres/base/` service-shaped manifest set (DEV-only,
   FR-040), a new `dev/db-secrets/base/` (DEV-only DB-credential
   Secrets, FR-041), and a single new Kind aggregation overlay
   `dev/kind/` that composes the four service bases + the postgres
   base + the dev/db-secrets base AND injects the per-service
   `auditor.base_url` ConfigMap patch (FR-060). Contributors run
   `kubectl apply -k deploy/kustomize/dev/kind/` (or, equivalently,
   `make kind-deploy-stack`) to bring up the entire Kind topology
   from a single command. No separate `deploy/kustomize/agentkeeper/`
   aggregation root is introduced — the `dev/kind/` overlay is the
   one and only Kind aggregation root, and the `agentkeeper.io/dev-only`
   commonLabel on it is the static signal that production overlays
   MUST NOT consume the DEV-only Postgres / Secrets / patches
   (FR-042). The full layout, per-base resource lists, and the
   FR-026 label matrix are pinned authoritatively in
   `contracts/kustomize-layout.md`.
3. `pkg/audit` is extended with two small files (`http_sink.go`,
   `multi.go`) that satisfy FR-061 + FR-202 without touching service
   business logic. The service `cmd/*/main.go` files swap their
   single existing `audit.NewFileAuditor(...)` call for the new
   `audit.NewAuditor(...)` constructor — this is the only Go-source
   touch outside `pkg/audit` itself.

The `tests/system/kind/` subdirectory and the new `//go:build kind`
build tag isolate Kind-host tests from the default
Testcontainers-resident system suite so `make test-system` continues
to run in CI without a host `kind` binary requirement.

## Phase 0: Outline & Research

### Decision 1 — Make/Kind contract decomposition (FR-A / FR-002)

**Decision**: Twelve Make targets (the contract is the unit of
stability) implemented as thin wrappers that delegate to
single-responsibility Bash helpers under `kind/scripts/`. The orchestrator
target `make kind-up` calls the others in the documented sequence
(`kind-create` → `kind-build` → `kind-load` → `kind-load-infra` →
`kind-deploy-platform` → `kind-deploy-stack` → `kind-wait`), with
`kind-load-infra` and `kind-deploy-platform` no-ops on the
`PROVIDER=file` path (reserved for the FR-082 follow-up).
`kind-wait` lives in `kind/scripts/wait.sh` and is standalone-runnable
(FR-007). `kind-port-forward` is a single `kubectl port-forward`
multiplex written so SIGINT cleans up child processes (FR-010).

**Rationale**: Bash + `make` is the simplest tool that satisfies the
spec (Constitution Principle II). A Go orchestrator binary or an
operator was considered and rejected — both add a build/test surface
that this feature does not need (FR-081 already tracks the longer-term
operator). The 12-target contract maps 1:1 to FR-002 so reviewers can
verify FR-002 by reading the `Makefile` `.PHONY` line.

**Alternatives considered**:

- *Single monolithic `kind-up` recipe* — rejected because it violates
  FR-007 (standalone wait) and FR-002 (idempotent composability).
- *Go-binary orchestrator under `cmd/agentkeeperctl/`* — rejected
  because it duplicates `kubectl` + `kind` + `kustomize` for no
  feature benefit and creates a new release surface.
- *Tilt or Skaffold* — rejected because they would introduce a new
  external tool dependency for contributors and conflict with the
  spec's "Make is the contributor-facing API" framing.

### Decision 2 — `kind-load` strategy (FR-005)

**Decision**: `make kind-load` invokes `kind load docker-image
<tag>` four times (one per service image) against the cluster name
from `KIND_CLUSTER_NAME`. `imagePullPolicy: IfNotPresent` is set on
every Deployment (FR-021) so kubelet uses the loaded image instead of
attempting a registry pull.

**Rationale**: `kind load docker-image` is the canonical Kind
mechanism for moving locally-built images into the cluster's
containerd. The alternative (push to a local registry +
`imagePullPolicy: Always`) adds a registry container to the Kind
topology for no benefit on a single-node dev cluster.

**Alternatives considered**:

- *Local registry sidecar* — rejected, adds infrastructure for no dev
  benefit.
- *Bind-mount images via `kind` extra-mounts* — rejected, requires
  cluster-spec gymnastics and is not idiomatic.

### Decision 3 — Audit HTTP sink design (FR-061 / FR-202 / Q2=A)

**Decision**: Two new files under `pkg/audit`:

1. **`http_sink.go`** — a `HTTPSink struct` implementing `audit.Auditor`.
   Constructor `NewHTTPSink(cfg HTTPSinkConfig, logger *zap.Logger) (*HTTPSink, error)`.
   `Write(ctx, event)` validates + sanitises (re-using `audit.Validate`
   + `audit.Sanitize`), assigns the same `event.ID` (uuidv4) +
   `event.Timestamp` the FileWriter would, then POSTs the JSON body to
   `{BaseURL}/v1/events` with bounded exponential backoff
   (configurable, default 5 attempts, 100 ms initial, 1.6 s cap).
   On final failure logs at `Error` and bumps
   `audit_http_emit_total{status="dropped"}`. Returns the same
   `WriteResult{ID, Timestamp}` shape FileWriter returns.
2. **`multi.go`** — a `MultiAuditor struct` with `sinks []Auditor`.
   `Write(ctx, event)` iterates the sinks in order; if the first sink
   (FileWriter) fails, the error is returned immediately and the HTTP
   sink is *not* called (the file sink is the durable record);
   otherwise the HTTP sink's error is logged + counter-bumped but does
   NOT fail the call (the file sink already persisted the event, so
   the caller succeeds). `WriteBatch` / `Close` / `Health` follow the
   same fan-out semantics.

The exported constructor `audit.NewAuditor(cfg Config, httpCfg HTTPSinkConfig, logger *zap.Logger) (Auditor, error)` returns a
`MultiAuditor{File, HTTP}` when `httpCfg.BaseURL != ""`; otherwise it
returns the existing `FileWriter` alone (FR-061 — additive when
configured, file-sink behaviour preserved otherwise).

**Rationale**:

- The existing `Auditor` interface is the right seam (FR-202 / IV);
  introducing a `MultiAuditor` rather than embedding HTTP into
  `FileWriter` keeps the file path's behaviour bit-identical when
  `auditor.base_url` is unset — that's what FR-061 ("when no
  `auditor.base_url` is configured, the existing file-sink behaviour
  MUST be preserved") demands.
- File-sink-first ordering means the local JSONL is always durable
  before the HTTP attempt, which matches the spec's
  restart-safety framing ("audit is restart-safe by design (Q2=A
  property)") — even if the auditor is unreachable for the entire
  retry budget, the per-pod file remains as the source of truth.
- HTTP-on-write (synchronous) was chosen over a background pump so
  the same goroutine that records the event also emits it, preserving
  ordering semantics and avoiding a buffer that could be lost on pod
  termination.

**Alternatives considered**:

- *Async background pump that tails the JSONL file* — rejected. Adds
  a background goroutine + buffer + worker, breaks ordering on retry,
  and violates Constitution Principle II (simplicity).
- *Wrap `FileWriter` directly with HTTP-emit* — rejected. Forces
  every consumer to take the HTTP behaviour and complicates the
  "additive when configured" constructor surface (FR-061).
- *Drop the file sink entirely when HTTP is configured* — rejected.
  Loses the per-pod debugging artifact and violates the
  restart-safety framing if the auditor is unreachable mid-flow.

### Decision 4 — Bounded backoff parameters

**Decision**: 5 attempts total (1 initial + 4 retries), exponential
`100 ms · 2^n` with full jitter, capped at 1.6 s. Total worst-case
budget ≈ 100+200+400+800+1600 = 3.1 s plus jitter. Retry on:

- `http.StatusServiceUnavailable` (503)
- `http.StatusTooManyRequests` (429)
- `http.StatusRequestTimeout` (408)
- 5xx responses other than 501 (a 501 means the auditor has no `/v1/events` route, which is a configuration error not a transient failure)
- `net.Error` connection / timeout / DNS errors

NOT retried: `4xx` other than 408 / 429 (those are caller errors —
event was rejected, no retry will help) and any explicit `context`
cancellation.

**Rationale**: 5 attempts at this backoff covers a single auditor
restart (~3–5 s `kubectl rollout restart` window). Any longer budget
would block the calling goroutine more than the broker's 5 s default
HTTP timeout (`SessionManagerConfig.Timeout`).

**Alternatives considered**:

- *Infinite retry with backoff cap* — rejected. Blocks the calling
  goroutine indefinitely when the auditor is genuinely down and
  violates SC-002's 1-second `/healthz` budget under cascading
  restart.
- *No retry, fail-fast on first error* — rejected. Loses transient
  auditor restart events and would degrade SC-003.

### Decision 5 — Kind-only Postgres + DB Secrets (FR-040 / FR-041 / FR-042)

**Decision**:

- A single `StatefulSet` under `deploy/kustomize/postgres/base/`
  using `postgres:18-alpine` (matches the existing pin in
  `internal/testutil/pgcontainer/pgcontainer.go:141` per
  009-dependency-audit-remediation), one `volumeClaimTemplates` PVC
  on the default `standard` StorageClass, ClusterIP `Service` on port
  5432, and an `initdb` ConfigMap mounted at
  `/docker-entrypoint-initdb.d/01-create-admin-db.sh` whose body is
  a copy of the existing `deploy/postgres-init/01-create-admin-db.sh`.
- The two DB-credential `Secret`s (`client-admin-db`,
  `session-manager-db`) live under `deploy/kustomize/dev/` (the new
  DEV-only kustomization root), not under any service's `base/`. They
  carry the `agentkeeper.io/dev-only: "true"` label AND a
  `# DEV-ONLY` comment at the top of each manifest (FR-042). Their
  `url` keys point at
  `postgres://agentkeeper:agentkeeper@postgres.agentkeeper.svc.cluster.local:5432/<db>`.
- The kind-only encryption-key `Secret` for the broker
  (`secret-broker-encryption-key`) is the third resource under
  `deploy/kustomize/dev/`, also DEV-only-labelled. The 32-byte AES
  value is a fixed documented constant (DEV ONLY — production uses
  cert-manager + a real KMS).

**Rationale**:

- Putting the DEV-only Secrets and the kind-only Postgres under a
  separate kustomization root (`deploy/kustomize/dev/`) makes the
  production / dev boundary physically obvious and enforced by
  Kustomization composition, not by overlay convention. A reviewer
  can grep for `deploy/kustomize/dev/` to find every DEV-only
  artifact in one place.
- StatefulSet (vs Deployment) gives the in-cluster Postgres stable
  network identity (`postgres-0.postgres`) and ensures the PVC stays
  bound across pod restarts.

**Alternatives considered**:

- *Postgres in a dev/overlay/postgres/ overlay of the four service
  bases* — rejected. Postgres is a service of its own, not an overlay
  of another service; treating it as a service-shaped manifest set is
  cleaner.
- *Inline the DEV Secrets under each service's `base/`* — rejected.
  Mixes production and dev artifacts in the same directory and
  violates FR-042's "production deployments do not consume them by
  accident" framing.

### Decision 6 — `PROVIDER=openbao` exit path (FR-080)

**Decision**: `kind/scripts/lib.sh` exposes `assert_provider()` that:

1. Reads `${PROVIDER:-file}`.
2. If `file`, returns 0 silently.
3. If `openbao`, prints `>> ERROR: PROVIDER=openbao is reserved for
   the in-cluster OpenBao bring-up tracked under issue
   AGE-7 (FR-082). Set PROVIDER=file (default) for this feature's
   in-scope file-provider path.` to stderr and exits 1.
4. Any other value: prints an "invalid PROVIDER" diagnostic listing
   the valid values, exits 1.

Every Make target whose semantics depend on `PROVIDER` calls
`assert_provider` first.

**Rationale**: A loud, named-issue exit avoids the silent fallback
that FR-080 explicitly forbids and keeps the `PROVIDER` knob in the
contract from day one so the FR-082 follow-up is a drop-in delta.

**Alternatives considered**:

- *Silent fallback to `file`* — rejected (forbidden by FR-080).
- *Skip the `PROVIDER` knob entirely until FR-082 lands* — rejected,
  forces a Make-contract change in the follow-up issue.

### Decision 7 — `kind-wait` ordered readiness + diagnostic (FR-007 / SC-004)

**Decision**: `kind/scripts/wait.sh` implements the ordered readiness
loop:

```text
postgres (StatefulSet)
  → client-admin (Deployment)
  → session-manager (Deployment)
  → secret-broker (Deployment)
  → client-auditor (Deployment)
```

For each step it runs `kubectl rollout status` with a per-step
timeout (default `KIND_TIMEOUT/N`, configurable per step via
`KIND_TIMEOUT_<STEP>`). Per-milestone progress lines are emitted to
stdout (`>> [1/5] postgres Ready (3.2s)`). On failure, the script
calls `kind/scripts/diagnose.sh <resource>` which inspects pod state
and prints a human-readable cause + suggested-next-command line:

| Pod state | Suggested diagnostic |
|-----------|----------------------|
| `ImagePullBackOff` | "image not loaded into Kind: rerun `make kind-build kind-load`; if `image:` ref drift, see Deployment <name>" |
| `Pending` (no PVC) | "PVC unbound: check default StorageClass — `kubectl get storageclass`" |
| `CreateContainerConfigError` (envFrom Secret missing) | "DB-credential Secret missing: rerun `kubectl apply -k deploy/kustomize/dev`" |
| `Running` but not Ready | "readiness probe failing: `kubectl logs <pod>` + `kubectl describe pod <pod>`" |
| Otherwise | "see `kubectl describe pod <pod>` and `kubectl logs <pod>`" |

The script returns non-zero with a single-line failure summary
naming the failing resource (FR-007 / SC-004).

**Rationale**: A static diagnostic table covers the four most-likely
failure modes (the same four documented in FR-100's troubleshooting
matrix) and trivialises the contributor's debugging loop. The
diagnostic table is the same one the regression-matrix system test
(US-5) asserts substring matches against, so a reviewer-facing change
to the table will fail US-5's test loudly.

**Alternatives considered**:

- *Stream `kubectl events` into the diagnostic* — rejected as
  noisier than helpful; the per-pod-state map is more actionable.
- *Use a Go binary instead of Bash* — rejected, adds a build/test
  surface for a 200-LOC orchestrator.

### Decision 8 — Stored Kind-host system tests (`//go:build kind`)

**Decision**: Add a new `tests/system/kind/` subdirectory with the
`//go:build kind` build tag for the four Kind-host stories (US-1 /
US-3 / US-4 / US-5). The tests invoke real `make kind-*` targets via
`os/exec` and assert exit codes + diagnostic substrings. They are
gated by a new opt-in Make target `make test-kind`:

```makefile
test-kind: $(TOOL_SENTINEL)
	$(GO) test $(GOFLAGS) -count=1 -tags=kind -timeout=20m ./tests/system/kind/...
```

The default `make test-system` target is unchanged and continues to
run only Testcontainers-resident tests.

**Rationale**: Per Constitution Principle I and SC-005, every user
story needs an end-to-end system test. Kind itself is a host-Docker
artifact (containerd-in-Docker); standing it up inside a
Testcontainers container would require Docker-in-Docker via
`kindest/node` plus a privileged container, which materially
complicates the test harness without changing the test signal — see
Complexity Tracking row 1. A stored Go test that invokes the real
host `kind` binary preserves the same Test-First discipline (failing
test before implementation, asserts behavioural outcome on a
realistic dependency) without taking on the Docker-in-Docker
complexity. The opt-in `make test-kind` gate keeps the default
`make test-system` runtime stable.

**Alternatives considered**:

- *Docker-in-Docker Testcontainers + `kindest/node`* — rejected, see
  above (complexity without signal change).
- *Skip Kind-specific tests and rely on manual contributor
  verification* — rejected, violates Constitution Principle I and
  SC-005.

### Decision 9 — `make kustomize-check` regeneration cadence (FR-027)

**Decision**: Run `make kustomize-regenerate` after EVERY commit that
touches `deploy/kustomize/**`, including this PRD's rename + namespace
pin + label + PVC additions. The regenerated golden file is committed
alongside the source change; the PR reviewer (Track A + Track B + the
four post-implementation reviewers) verify the golden matches by
running `make kustomize-check` locally.

**Rationale**: The existing `kustomize-check` recipe gates
`test-system` so a forgotten regen would fail the next system run.
Making the regen a documented step in `tasks.md` for every overlay
touch closes the loop loudly.

## Phase 1: Design & Contracts

**Prerequisites:** Phase 0 (`research.md`) complete. Outputs of this
phase: `data-model.md`, `contracts/make-target-contract.md`,
`contracts/audit-http-sink.md`, `contracts/kustomize-layout.md`,
`quickstart.md`, plus the agent-context update.

### Entities (full detail in `data-model.md`)

- **Kind cluster (`agentkeeper`)** — single-node local Kubernetes
  cluster; lifecycle is per-contributor-session; state ephemeral.
- **Make-target contract** — twelve targets (FR-002), the
  contributor-facing API of this feature.
- **Kustomize manifest set** — uniform `deploy/kustomize/<service>/base/`
  shape, internally consistent (every mounted resource listed; every
  NetworkPolicy satisfied by labels; every readiness probe targets
  the right endpoint).
- **In-cluster Postgres (DEV-only)** — kind-only StatefulSet +
  Service + initdb ConfigMap + volumeClaimTemplate.
- **DB-credential Secrets (DEV-only)** — `client-admin-db`,
  `session-manager-db`, `secret-broker-encryption-key`.
- **Audit pipeline** — per-service `audit.MultiAuditor`
  (FileWriter + HTTPSink), `auditor.base_url` ConfigMap key, central
  `client-auditor` Deployment + PVC, NetworkPolicies that permit
  service → auditor egress + auditor ingress.
- **NetworkPolicy + pod-label posture** — strict broker + auditor
  ingress rules satisfied by `role: broker-client` and
  `agentkeeper.io/role: internal-service` labels (Q1=A).
- **`PROVIDER` switch** — Make-level binary knob; `file` (in scope)
  vs `openbao` (loud-exit pointer at FR-082 follow-up).

### Contracts (full detail under `contracts/`)

- **`contracts/make-target-contract.md`** — twelve Make targets with
  inputs (env vars), outputs (stdout/stderr shape, exit codes),
  idempotency properties, helper-script delegation, the shared
  diagnostic format (root-cause classes for `kind-wait`), and the
  per-target test-mapping table. This is the authoritative reference
  for FR-002, FR-007, and SC-004. **Single canonical contract** for
  the Make-target surface — no other `make-targets*.md` exists.
- **`contracts/audit-http-sink.md`** — `HTTPSink` JSON contract
  (POST `/v1/events` body shape, response codes, retry-eligible
  status set, OTel metric names + units, the `forbidigo` lint rule
  that enforces FR-202). **§5 of this contract** is also the
  authoritative reference for FR-060: the per-service
  `auditor.base_url` / `auditor.timeout` / `auditor.max_attempts`
  ConfigMap + env-var bindings on each of the three calling services
  (no separate `service-config.md` is shipped — the per-service
  config block lives inside the audit-http-sink contract because
  `Auditor` is the package that owns the wire-format AND the
  configuration shape).
- **`contracts/kustomize-layout.md`** — post-feature
  `deploy/kustomize/` layout (per-service `<service>/base/` shape,
  the new `postgres/base/`, the new `dev/db-secrets/base/`, and the
  new `dev/kind/` aggregation overlay), per-base required-resource
  lists (FR-023), the FR-026 pod-template label matrix (Q1=A), the
  Kind aggregation overlay's `auditor-config-patch.yaml` shape
  (FR-060), the OpenBao golden regeneration cadence (FR-027), and
  the production-vs-DEV separation invariant (FR-042). This is the
  authoritative reference for FR-020…FR-027 and FR-040…FR-043.

### Re-Plan Ledger Hook

Per CTO AGENTS.md §10, the PE owns the `re-plan-ledger` document on
the parent PRD (AGE-1 / GH #19). This plan establishes the initial
implicit batch (batch 1, cycles used = 0/5, authorisation = implicit
LLD grant once the board approves). The ledger document will be
**created** on the first post-implementation four-reviewer finding
that requires a re-plan; LLD-stage Track A / Track B re-plans do
NOT count against the cap and do NOT require a ledger append (Policy
9 governs the LLD gate).

## Constitution Check (post-design)

Re-evaluation after Phase 1. All five principles still PASS with the
same rationale as the pre-research check:

- **I. Test-First Delivery** — PASS. Every story has a stored system
  test (one Testcontainers-resident, four Kind-host gated by opt-in
  `make test-kind`); every new Go file is preceded by a failing
  unit test in the tasks ordering.
- **II. Simple, Production-Grade Design** — PASS. Two new Go files
  in `pkg/audit`, six new Bash helpers in `kind/scripts/`, twelve
  new Make targets, three new Kustomize bases
  (`deploy/kustomize/postgres/base/`,
  `deploy/kustomize/dev/db-secrets/base/`,
  `deploy/kustomize/dev/kind/` aggregation overlay). The
  `dev/kind/` overlay is the single Kustomize root contributors
  apply for the Kind path; no separate
  `deploy/kustomize/agentkeeper/` aggregation root is introduced
  (one fewer layer, per kustomize-layout.md). No new operator, no
  new chart, no new Go package, no new external Go dependency.
- **III. Explicit Layer Boundaries** — PASS. The audit HTTP sink
  is sited in `pkg/audit` (infrastructure layer); a `forbidigo`
  rule enforces that `internal/{admin,session,broker}` cannot
  acquire `net/http` clients targeting the auditor.
- **IV. Interface-Driven Composition** — PASS. The single seam is
  the existing `audit.Auditor` interface. The new `MultiAuditor`
  composes ordered `[]Auditor` and is the simplest fan-out.
- **V. Security, Errors, and Observability** — PASS. DEV-only
  Secrets are physically separated under
  `deploy/kustomize/dev/db-secrets/base/` (and the postgres
  credentials Secret under `deploy/kustomize/postgres/base/`),
  every DEV manifest carries the `agentkeeper.io/dev-only: "true"`
  label, and the `dev/kind/` aggregation overlay propagates the
  same label via `commonLabels` so production overlays never
  consume any of these resources by accident (FR-042).
  NetworkPolicies are reconciled (Q1=A). HTTP sink emits four OTel
  signals + structured Zap logs at three levels. `PROVIDER=openbao`
  exits with a loud, named-issue diagnostic naming AGE-7 / FR-082
  (FR-080).

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|--------------------------------------|
| US-1 / US-3 / US-4 / US-5 system tests are stored Go tests with `//go:build kind` rather than Testcontainers-resident (Constitution Principle I literal) | Kind itself is a host-Docker tool (containerd-in-Docker); Testcontainers spawns a containerized test fixture, so making US-1's `make kind-up` smoke run inside Testcontainers requires Docker-in-Docker via `kindest/node` plus a privileged container, which is materially more complex than running the same Go test against the host `kind` binary. The spec acknowledges this tension explicitly in §Out of Scope: "The Testcontainers gates remain authoritative for system test coverage; the Kind path is a contributor-experience layer, not a CI substitute." The Kind-host tests preserve the same Test-First discipline (failing test before implementation, realistic dependency) and are gated by an opt-in `make test-kind` so the default `make test-system` runtime is unaffected. | (a) **Skip Kind tests entirely** — rejected: violates Constitution Principle I and SC-005. (b) **Docker-in-Docker via `kindest/node` + Testcontainers** — rejected: requires privileged container + bind-mounting `/var/run/docker.sock` or nested-DinD, both of which complicate the harness, increase test runtime, and depend on host kernel features. (c) **Manual contributor verification only** — rejected: violates SC-005's "passing end-to-end system test" requirement. |
| **US-2 audit-pipeline test introduces a new `internal/testutil/auditorcontainer/` helper** | The existing `tests/system/` suite has no helper for spinning up the `client-auditor` binary as a Testcontainer. The US-2 test needs the auditor *and* Postgres *and* the broker wired together against the new HTTP sink — a non-trivial fixture that deserves a small reusable helper rather than an inline `exec.Command` in the test file. The helper mirrors the existing `internal/testutil/pgcontainer/` shape so the addition is symmetric. | (a) **Inline `exec.Command` for the auditor in the test file** — rejected: makes the test file ~100 LOC longer and cannot be re-used by future audit-pipeline tests. (b) **Use httptest.Server in-process for the auditor** — rejected: skips the JSONL persistence path that SC-003 ("audit history survives individual service-pod restarts") leans on; an in-process auditor cannot be restarted to verify durability. |

---

## Track B Closure Scope & Gating Policy (addendum, LLD-1)

This addendum is the bidirectional linkage required by the Track B
audit checklist (`Hygiene` checks 3 + 11 — see CTO AGENTS.md §10 and
PE AGENTS.md §3 + §LLD REVIEW POLICY) and is the closure-scope
companion to the Revision History row LLD-1 above. It is intentionally
sited at the bottom of `plan.md` so the file's first table (Revision
History) and its last section (this addendum) bracket the LLD with a
discoverable cycle ledger.

### Closure-scope artifacts on this branch (`010-kind-up-dev`)

| Artifact | Role | Status at LLD-1 |
|----------|------|-----------------|
| `plan.md` (this file) | Phase 2 LLD — entry point | LLD-1 (Track B re-plan) — see Revision History above |
| `spec.md` | Phase 0 spec (PRD-aligned) | Cycle 1 — AGE-7/AGE-10 traceability sweep applied |
| `research.md` | Phase 0 research log (R1…R9 decisions) | Cycle 1 — AGE-7/AGE-10 traceability sweep applied (R6) |
| `data-model.md` | Phase 1 entities | Cycle 1 — already canonical against `kustomize-layout.md`; AGE-7/AGE-10 traceability sweep applied |
| `quickstart.md` | Phase 1 contributor run sheet | Authoritative for the AGE-7 OpenBao reference and the AGE-10 operator reference (no edit required this cycle) |
| `contracts/make-target-contract.md` | Phase 1 — sole canonical Make-target contract | Unchanged this cycle |
| `contracts/audit-http-sink.md` | Phase 1 — HTTP sink + per-service config block (FR-060 §5) | Unchanged this cycle |
| `contracts/kustomize-layout.md` | Phase 1 — sole canonical manifest layout contract (`dev/kind/` aggregation, per-base resource lists, FR-026 label matrix) | Unchanged this cycle |
| `tasks.md` | Phase 2 task breakdown — generated by `/speckit-tasks` AFTER board LLD approval | NOT YET CREATED (gated by Track A PASS + Track B PASS + board LLD approval, per LLD REVIEW POLICY) |

### Gating policy reaffirmed (PE AGENTS.md §LLD REVIEW POLICY)

This LLD is gated on **parallel two-track review followed by board
approval**. The PE may not hand off to Task Owner or run
`/speckit-tasks` until **all three** of the following are true:

1. **Track A — Product Owner** (`AGE-12 — LLD Review: kind-up-dev`) has
   posted PASS with zero findings against this `plan.md` HEAD.
2. **Track B — Codex LLD Reviewer** (`AGE-13 — LLD Audit: kind-up-dev`)
   has posted PASS with zero findings against this `plan.md` HEAD.
3. **Board LLD approval** has been GRANTED (CTO is the only agent
   authorised to file `POST /api/companies/{companyId}/approvals`
   for the LLD gate; PE files only the readiness comment + reassigns
   the parent PRD to the CTO).

LLD-stage re-plans on either track (this LLD-1 entry is one such
cycle) are **NOT** counted against the 5-cycle post-implementation
re-plan cap (PE AGENTS.md §3 — Policy 9 governs the LLD gate; the
`re-plan-ledger` document is created on the first
post-implementation four-reviewer finding, not on LLD-stage cycles).

### Track linkage

| Track | Sub-issue | Audit checklist | Gate |
|-------|-----------|-----------------|------|
| A | [`AGE-12 — LLD Review: kind-up-dev`](/AGE/issues/AGE-12) | PRD/PO alignment vs. spec.md FR/SC matrix | Product Owner returns PASS or comments |
| B | [`AGE-13 — LLD Audit: kind-up-dev`](/AGE/issues/AGE-13) | 11-item engineering-rigor audit (Traceability + Consistency + Test Coverage + Scope Discipline + Hygiene) vs. `.specify/memory/constitution.md` + `.specify/templates/plan-template.md` | Codex LLD Reviewer returns PASS or NEEDS RE-PLANNING |

### Re-request cadence

Each LLD-1 commit on this branch (Track B remediations) will be
followed by a single PE-authored comment on `AGE-13` re-requesting the
audit at the new HEAD. Track A is independently in flight on `AGE-12`
and is not blocked by Track B re-cycles (and vice versa).

---

**End of plan.**
