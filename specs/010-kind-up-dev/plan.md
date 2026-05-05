# Implementation Plan: One-Command Kind Bring-Up (`make kind-up`) for Agentkeeper

**Branch**: `010-kind-up-dev` | **Date**: 2026-05-05 | **Spec**: `specs/010-kind-up-dev/spec.md`
**Input**: Feature specification from `/specs/010-kind-up-dev/spec.md`

## Revision History

| Cycle | Date | Trigger | HEAD | Summary |
|------:|------|---------|------|---------|
| LLD-0 | 2026-05-05 | Initial LLD authoring under `/speckit-plan` (PE post-PRD board approval `71d6ab1a-bf66-4898-9ebe-ae21542a0307`). | `e8a705183be7299be953b4827b826acd09dcbf4b` | Three-layer LLD landed (Make/Kind contract + 6 manifest fixes + audit `MultiAuditor` + HTTP sink); Track A (PO) and Track B (Codex LLD Reviewer) fanned out in same batch (AGE-12 / AGE-13). |
| LLD-1 | 2026-05-05 | **Both LLD review tracks returned FAIL in the same heartbeat.** Track A (Product Owner) on `AGE-12` posted FAIL with 7 findings (1 CRITICAL, 3 HIGH, 2 MEDIUM, 1 LOW) at 2026-05-05T16:08:23Z. Track B (Codex LLD Reviewer) on `AGE-13` posted FAIL with 4 findings (3 HIGH, 1 MEDIUM) at 2026-05-05T16:03:06Z. The two finding sets overlap on F-T2A↔B-2 (FR-080 AGE-7/AGE-10 traceability), F-T4A↔B-3 (kustomize-layout vs plan layout drift), and F-T5A↔B-1 (duplicate make-target contracts) but Track A added a CRITICAL US-2 test-gating drift (F-T1A) and reconciliation requirements on the audit pipeline design surface (F-T3A) + test file names (F-T6A) + kind-deploy-stack effect (F-T7A) that Track B did not separately call out. | _this cycle_ | Single consolidated re-plan addressing the union of both tracks' findings. Per PE AGENTS.md §3 + LLD REVIEW POLICY (Policy 9): LLD-stage re-plans on either track do NOT consume the post-implementation 5-cycle re-plan ledger cap and require no `re-plan-ledger` append. The per-finding remediation tables follow the Revision History (see "LLD-1 remediations" below); the closure addendum at the end of this file (renamed "LLD Closure Scope & Gating Policy") provides bidirectional linkage to BOTH `AGE-12` (Track A) and `AGE-13` (Track B). |

### LLD-1 remediations (per finding)

The following changes were applied in this single LLD-1 commit. Per
the PE Approval Creation Policy this addendum is the closure-hygiene
artifact (Track B Finding 4); no board approval is created here.

**F-T1A (Track A · CRITICAL · SC-005 / Constitution Principle I drift on US-2 test gating).** US-2 system test placement reconciled to the default `make test-system` Testcontainers gate across all artefacts, satisfying SC-005 + Principle I literal compliance:

- `plan.md` Project Structure (`tests/system/` block): `tests/system/us2_audit_http_sink_test.go` (`//go:build system`) — already correct in LLD-0; preserved.
- `plan.md` Constitution Check Principle I rationale: preserved.
- `data-model.md` Cross-Entity Invariant 4: preserved (already specifies "a Testcontainers test in the existing system suite — NOT in `tests/system/kind/`").
- `contracts/audit-http-sink.md` §8 — REWRITTEN: replaced the §8 "System (in `tests/system/kind/`)" block (which named `tests/system/kind/us2_demo_flow_audit_test.go` under the opt-in `make test-kind` gate) with a §8 "System (default `make test-system` Testcontainers gate)" block specifying `tests/system/us2_audit_http_sink_test.go` (`//go:build system`) and the full Testcontainers fixture (postgres + auditor + broker, demo-flow + counter + JSONL assertions + restart-safety case via container teardown).

**F-T2A (Track A · HIGH) and B-2 (Track B · HIGH) — FR-080 `PROVIDER=openbao` follow-up issue ID standardised to AGE-7.** Per the Paperclip issue map verified by both reviewers (`AGE-7` = `AGE-1.D: PROVIDER=openbao path` = FR-082 OpenBao bring-up; `AGE-10` = `AGE-1.G: Follow-up issue creation — operator (long-term)` = FR-081 operator follow-up), `AGE-7` is the canonical FR-082 / FR-G2 citation. PE took the spec correction in this cycle (it is unambiguously a typo, not a PRD scope change) so all five LLD artefacts now agree:

- `spec.md`: lines 51 (US-3 OOS comment) and 511 (FR-080 normative text) updated AGE-10 → AGE-7.
- `plan.md`: §Summary, §Constraints (Q3=B scope envelope), §Decision 6 (literal diagnostic text), §Constitution Check (post-design) Principle V rationale all carry AGE-7.
- `research.md`: §R6 literal diagnostic text carries AGE-7.
- `quickstart.md`: §Header note + §8 (Provider switch) + §11 carry AGE-7 for the OpenBao follow-up; AGE-10 references for the FR-081 operator (§9 / §11) and `kustomize-layout.md` §8 are unchanged.
- `data-model.md`: no AGE-7/AGE-10 references in this file (the PROVIDER switch entity was a notional reference; nothing to update here).

**F-T3A (Track A · HIGH) — Audit pipeline design surface reconciled DOWN to `contracts/audit-http-sink.md` (the contract is the explicit "Source of truth" per its preamble).** The plan and research are now conformed to the contract on:

- **Public Go API** (contract §3): the new exports are `audit.NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)` and `audit.NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)`. The `audit.Auditor` interface is unchanged. The earlier-drafted `audit.NewAuditor(cfg Config, httpCfg HTTPSinkConfig, logger) (Auditor, error)` top-level constructor is dropped — each calling service's `cmd/<service>/main.go` instead defines a small private `newAuditor(cfg, logger)` helper that branches on `cfg.Auditor.BaseURL == ""` (per contract §5).
- **Config struct** (contract §3 + §5): `audit.HTTPConfig{BaseURL, Timeout, MaxAttempts, Backoffs []time.Duration, HTTPClient *http.Client}` (5 fields including the optional test override). Per-service `AuditorConfig{BaseURL, Timeout, MaxAttempts}` (3 fields). The earlier-drafted `BackoffInitial`/`BackoffMax` knobs are dropped in favour of the explicit `Backoffs []time.Duration` slice.
- **Retry policy** (contract §2): `MaxAttempts = 4` (1 initial + 3 retries — was 5 in LLD-0 plan/research), `Backoffs = [100 ms, 500 ms, 2 s]` with `±20%` symmetric jitter (was exponential `100 ms · 2^n` capped at `1.6 s` with full jitter), per-attempt `HTTPTimeout = 5 s` (was `2 s`).
- **OTel surface** (contract §6): metric `audit_http_emit_total` carries `status ∈ {success, retry, failure, rejected}` (LLD-0 plan said `accepted/failed/retried/dropped`); `audit_http_emit_duration_seconds` is labelled by `status` (LLD-0 plan said unlabelled); `audit_http_emit_attempts` histogram is added (LLD-0 plan had `audit_http_retry_attempts_total` counter); `audit_multi_sink_failures_total{sink_index, error_kind}` is the multi-auditor failure counter (LLD-0 plan had no equivalent); the `audit_http_sink_healthy` gauge is dropped (LLD-0 plan had it; the contract uses `MultiAuditor.Health()` composition instead).
- **Sentinel errors** (contract §3): `pkg/audit/errors.go` gains `ErrAuditorRejected` (4xx terminal) and `ErrEmissionFailed` (bounded retries exhausted). The plan's project-structure tree updated to list `errors.go` as EDIT.
- Updated artefacts: `plan.md` (§Performance Goals, §Constraints, §Constitution Check row V rationale, §Project Structure `pkg/audit/` and `cmd/*/` blocks, §Decision 3, §Decision 4) and `research.md` (§R3, §R4).

**F-T4A (Track A · HIGH) and B-3 (Track B · HIGH) — `deploy/kustomize/dev/` shape pinned to the subdirectory layout.** The canonical layout (per `contracts/kustomize-layout.md` §1 + §6 + §7 + §4) is now consistently described across `plan.md` / `data-model.md` / `kustomize-layout.md` / `quickstart.md`:

- DB-credential Secrets live under `deploy/kustomize/dev/db-secrets/base/{client-admin-db.yaml, session-manager-db.yaml}` + `kustomization.yaml` (NOT directly under `dev/`).
- Postgres credentials Secret lives under `deploy/kustomize/postgres/base/secret-credentials.yaml` (the postgres base owns its own credentials, not the `dev/` tree).
- Broker encryption-key Secret stub lives under `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml` — kept inside the broker base so the broker Deployment's `secretRef` resolves in-base for `make kustomize-check` / OpenBao golden regeneration. The `agentkeeper.io/dev-only: "true"` label + `# DEV-ONLY` header keep FR-042's production-vs-DEV separation grep-visible.
- Single Kind aggregation overlay `deploy/kustomize/dev/kind/{kustomization.yaml, auditor-config-patch.yaml}` composes `postgres/base` + the four service bases + `dev/db-secrets/base` via `resources:` and propagates `agentkeeper.io/dev-only: "true"` via `commonLabels`. `make kind-deploy-stack` applies this single overlay (`kubectl apply -k deploy/kustomize/dev/kind/`).
- No separate `deploy/kustomize/agentkeeper/` aggregation root is introduced — the `dev/kind/` overlay is the SINGLE Kind aggregation root.
- Updated artefacts: `plan.md` (§Project Structure, §Decision 5, §Constitution Check II rationale, §Structure Decision narrative, §Constraints "No production-path regressions" bullet, §Entities list); `research.md` (§R5).

**F-T5A (Track A · MEDIUM) and B-1 (Track B · HIGH) — Phase 1 contracts listing and on-disk contract set.** The on-disk contract set is now exactly `audit-http-sink.md`, `kustomize-layout.md`, `make-target-contract.md` (the speculative `contracts/make-targets.md` and `contracts/service-config.md` files are no longer present in the working tree). `plan.md` §Documentation block + §Phase 1 Contracts subsection now list those three contracts and ONLY those three; `kustomize-layout.md` is now explicitly enumerated as the authoritative reference for FR-020…FR-027 and FR-040…FR-043. The per-service `auditor.*` config block (FR-060) is authoritatively documented in `audit-http-sink.md` §5 (the package that owns the wire format also owns the configuration surface) — no separate `service-config.md` exists.

**F-T6A (Track A · MEDIUM) — Test file names pinned across plan, research, contracts, and data-model.** LLD-0 had a name drift: the plan's `tests/system/kind/` block used the longer, narrative names `us3_kind_wait_recovery_test.go` / `us4_kind_down_idempotent_test.go` / `us5_manifest_regression_matrix_test.go` while `contracts/make-target-contract.md` and `contracts/kustomize-layout.md` used the shorter `us3_wait_diagnostics_test.go` / `us4_idempotent_down_test.go` / `us5_manifest_regression_test.go`; `data-model.md` followed the contract names. LLD-1 chose the **plan's narrative names** as canonical (they are more descriptive of what each test asserts and the `_matrix_` suffix on US-5 is informative for a six-row regression fixture) and reconciled the contracts + data-model **up** to that choice:

| Story | Canonical name (LLD-1) | LLD-0 sources of drift |
|-------|------------------------|------------------------|
| US-1 | `tests/system/kind/us1_kind_up_smoke_test.go` | (no drift — both plan + contracts agreed) |
| US-2 | `tests/system/us2_audit_http_sink_test.go` (`//go:build system`, default gate — see F-T1A) | plan + data-model said `tests/system/us2_audit_http_sink_test.go`; `contracts/audit-http-sink.md` §8 said `tests/system/kind/us2_demo_flow_audit_test.go` (rejected — see F-T1A) |
| US-3 | `tests/system/kind/us3_kind_wait_recovery_test.go` | plan said `us3_kind_wait_recovery_test.go`; contracts said `us3_wait_diagnostics_test.go` |
| US-4 | `tests/system/kind/us4_kind_down_idempotent_test.go` | plan said `us4_kind_down_idempotent_test.go`; contracts said `us4_idempotent_down_test.go` |
| US-5 | `tests/system/kind/us5_manifest_regression_matrix_test.go` | plan said `us5_manifest_regression_matrix_test.go`; contracts + data-model said `us5_manifest_regression_test.go` |

Updated artefacts in this cycle: `contracts/make-target-contract.md` (Diagnostic Format footer + Cross-target invariants + Test mapping table — all LLD-0 short names → canonical long names), `contracts/kustomize-layout.md` §9 (US-5 row), `data-model.md` §Validation rules (US-5 reference). `plan.md` §Project Structure and `research.md` §R7 are already canonical from LLD-0.

**F-T7A (Track A · LOW/MEDIUM) — `kind-deploy-stack` effect.** Pinned to a single `kubectl apply -k deploy/kustomize/dev/kind/` against the aggregation overlay (which composes `postgres/base` + four service bases + `dev/db-secrets/base` via `resources:`). This is the single canonical shape across `plan.md` §Decision 1 + §Project Structure narrative and `contracts/make-target-contract.md` §`kind-deploy-stack`. The earlier-drafted multi-apply variant was dropped together with the speculative `agentkeeper/` aggregation root.

**B-4 (Track B · MEDIUM) — Closure addendum / Revision History hygiene.** This Revision History section + the per-finding remediation tables above + the "LLD Closure Scope & Gating Policy" addendum at the bottom of this file (which now references both AGE-12 and AGE-13) are jointly the closure-hygiene artifact Track B Finding 4 asked for. No board approval is created here per the PE Approval Creation Policy.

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
| **IV. Interface-Driven Composition** | PASS | The single new seam is at `pkg/audit/auditor.go`'s `Auditor` interface, which already exists; the HTTP sink and the `MultiAuditor` both implement it. No speculative interface is introduced in `cmd/*` — service-side wiring is a per-service private `newAuditor(cfg, logger)` helper that builds `audit.NewFileAuditor(...)` and (when `cfg.Auditor.BaseURL` is set) wraps it with `audit.NewHTTPAuditor(...)` via `audit.NewMultiAuditor(...)`. There is **no** new top-level `audit.NewAuditor(...)` constructor — see `contracts/audit-http-sink.md` §3 + §5 for the canonical Go API. The `PROVIDER` knob is a Make-level switch backed by helper-script branching, not a Go interface seam (the `openbao` follow-up will plug in at the manifest layer, not at any Go interface). |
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
# Per contracts/audit-http-sink.md §8 + contracts/make-target-contract.md
# §"Test mapping" — single canonical filename per user story.
tests/system/us2_audit_http_sink_test.go                 # NEW (//go:build system) — US-2 audit-pipeline Testcontainers test (postgres + client-auditor + broker, end-to-end); runs in default `make test-system`
tests/system/kind/                                       # NEW dir (//go:build kind) — gated by new opt-in `make test-kind`
├── us1_kind_up_smoke_test.go                            # NEW — assert `make kind-up` exits 0 on a clean cluster, four /healthz return 2xx, dev/kind/ overlay applies cleanly
├── us3_kind_wait_recovery_test.go                       # NEW — assert `make kind-wait` exits 0 after `kubectl delete pod` and non-zero with per-class diagnostic block on the four root-cause classes (image-pull-backoff, pending-pvc, missing-secret, crashloop) per make-target-contract.md §"Diagnostic Format"
├── us4_kind_down_idempotent_test.go                     # NEW — assert `make kind-down` followed by re-run both exit 0 and leave no residue (FR-008)
└── us5_manifest_regression_matrix_test.go               # NEW — six-row regression matrix; each row deliberately regresses one of the FR-B / FR-C gaps (image name, namespace, /readyz, broker PVC + Secret listing, FR-026 labels, OpenBao golden) and asserts non-zero exit + per-class diagnostic substring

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
   business logic. The new public Go API surface is exactly two
   constructors per `contracts/audit-http-sink.md` §3 —
   `audit.NewHTTPAuditor(HTTPConfig, *zap.Logger) (Auditor, error)`
   and `audit.NewMultiAuditor(*zap.Logger, ...Auditor) (Auditor, error)`.
   There is **no** new top-level `audit.NewAuditor(...)` constructor;
   each calling service's `cmd/<service>/main.go` instead defines a
   private `newAuditor(cfg, logger)` helper (per
   `contracts/audit-http-sink.md` §5) that builds `FileWriter` first
   and wraps it with `HTTPAuditor` via `MultiAuditor` only when
   `cfg.Auditor.BaseURL != ""`. This is the only Go-source touch
   outside `pkg/audit` itself.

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

> **Source of truth.** The HTTP request shape, retry policy, public
> Go API, fan-out semantics, observability surface, forbidden patterns,
> and unit-test contract are pinned in
> `contracts/audit-http-sink.md` (§§1–8). This decision summarises;
> the contract governs.

**Decision**: Two new files under `pkg/audit`:

1. **`http_sink.go`** — a `HTTPSink struct` implementing `audit.Auditor`.
   Public constructor (per contract §3):

   ```go
   func NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)
   ```

   `HTTPConfig` carries `BaseURL`, `Timeout` (per-attempt; default
   `5s`), `MaxAttempts` (default `4`), `Backoffs []time.Duration`
   (default `[100ms, 500ms, 2s]`; `len(Backoffs)` MUST equal
   `MaxAttempts-1`), and an optional `HTTPClient *http.Client`
   override for tests. `Write(ctx, event)` runs the existing
   `audit.Validate` + `audit.Sanitize`, sends the body byte-identical
   to `audit.Event` JSON serialisation (ID empty, Timestamp zero —
   the auditor populates them server-side per contract §1),
   POSTs to `{BaseURL}/v1/events`, retries on the contract §1
   retry-eligible status set with `±20%` symmetric jitter applied at
   sleep time, returns sentinel errors `ErrAuditorRejected` (4xx
   terminal) or `ErrEmissionFailed` (bounded retries exhausted).
2. **`multi.go`** — a `MultiAuditor struct` with `sinks []Auditor`.
   Public constructor (per contract §3):

   ```go
   func NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)
   ```

   The first sink (index 0) MUST be the durable sink (typically
   `FileWriter`); errors from sinks at index ≥ 1 are logged +
   counted via `audit_multi_sink_failures_total{sink_index, error_kind}`
   but NOT returned to the caller. Errors from index 0 propagate.
   `Close` is **LIFO** (reverse declaration order — HTTP first, file
   last) and returns the first non-nil error.

There is **no** new top-level `audit.NewAuditor(...)` constructor.
Per contract §5, each calling service's `cmd/<service>/main.go`
defines a small private helper:

```go
func newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error) {
    file, err := audit.NewFileAuditor(cfg.Audit.Config, logger)
    if err != nil {
        return nil, fmt.Errorf("audit file sink: %w", err)
    }
    if cfg.Auditor.BaseURL == "" {
        return file, nil
    }
    httpAud, err := audit.NewHTTPAuditor(audit.HTTPConfig{
        BaseURL:     cfg.Auditor.BaseURL,
        Timeout:     cfg.Auditor.Timeout,
        MaxAttempts: cfg.Auditor.MaxAttempts,
    }, logger)
    if err != nil {
        _ = file.Close(context.Background())
        return nil, fmt.Errorf("audit http sink: %w", err)
    }
    return audit.NewMultiAuditor(logger, file, httpAud)
}
```

This satisfies FR-061: when `auditor.base_url` is unset the existing
`FileWriter` behaviour is bit-identical (no `MultiAuditor` wrap, no
HTTP client construction). The per-service `AuditorConfig{BaseURL,
Timeout, MaxAttempts}` block is added to each of `cmd/{client-admin,
session-manager, secret-broker}/config.go` (the `client-auditor`
service does NOT add this block — it IS the central auditor).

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

> **Source of truth.** The retry policy table lives in
> `contracts/audit-http-sink.md` §2; this decision restates it for
> the LLD reviewers' convenience.

**Decision**: `MaxAttempts = 4` (1 initial + 3 retries) with the
explicit backoff schedule `Backoffs = [100 ms, 500 ms, 2 s]` and
`±20%` symmetric jitter applied independently at each sleep. Per-
attempt `HTTPTimeout = 5 s`. The cumulative pure-backoff budget is
`(100 ms + 500 ms + 2 s) × 1.2` ≈ `3.12 s` worst case; the worst-case
end-to-end budget (including all 4 attempts at the per-attempt
timeout) is ≈ `4 × 5 s + 3.12 s = 23.1 s`. The sink MUST respect
`ctx.Done()` between attempts and MUST NOT sleep past `ctx` deadline,
so the caller's `ctx` (typically 5–10 s on broker / session-manager
request paths) is the operational ceiling. Retry is enabled on:

- `http.StatusRequestTimeout` (408) — transient.
- `http.StatusTooManyRequests` (429) — transient. Honour
  `Retry-After` header when present, clamped to ≤ next scheduled
  backoff so the bounded budget still applies.
- `http.StatusServiceUnavailable` (503) — transient.
- All other 5xx — transient (the contract narrows the retry-eligible
  5xx set in §1).
- `net.Error` connection / timeout / DNS errors — transient.

NOT retried: 4xx other than 408 / 429 (caller errors — return
`ErrAuditorRejected`); `context.Cancelled` /
`context.DeadlineExceeded`; 5xx responses the contract explicitly
excludes (e.g., 501 — the auditor lacks `/v1/events`, a configuration
error not a transient failure).

**Rationale**: 4 attempts at this schedule covers a single auditor
pod restart (~3–5 s `kubectl rollout restart` window) within the
caller's typical HTTP timeout. The explicit `Backoffs []time.Duration`
shape (vs `BackoffInitial`/`BackoffMax`) lets reviewers and operators
read the schedule directly off the `HTTPConfig` instance.

**Alternatives considered**:

- *Infinite retry with backoff cap* — rejected. Blocks the calling
  goroutine indefinitely when the auditor is genuinely down and
  violates SC-002's 1-second `/healthz` budget under cascading
  restart.
- *No retry, fail-fast on first error* — rejected. Loses transient
  auditor restart events and would degrade SC-003.
- *5-attempt exponential `100 ms · 2^n` schedule with `1.6 s` cap*
  — initial LLD-0 design; rejected at LLD-2 in favour of the
  explicit 4-attempt `[100 ms, 500 ms, 2 s]` schedule pinned in
  the contract because (a) the explicit slice is easier to reason
  about in code review than a generator function and (b) the
  contract owns the wire-level retry shape, not the plan.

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
  `session-manager-db`) live under
  **`deploy/kustomize/dev/db-secrets/base/`** (per
  `contracts/kustomize-layout.md` §1 + §7), NOT directly under
  `deploy/kustomize/dev/` and NOT under any service's `base/`. Both
  carry the `agentkeeper.io/dev-only: "true"` label (also propagated
  via the base's `commonLabels`) AND a `# DEV-ONLY` header comment at
  the top of each manifest (FR-042). Their `url` keys resolve to
  `postgres://agentkeeper:agentkeeper-dev-only@postgres.agentkeeper.svc.cluster.local:5432/<db>?sslmode=disable`.
- The kind-only encryption-key `Secret` for the broker
  (`secret-broker-encryption-key`) lives under
  **`deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`**
  (per `contracts/kustomize-layout.md` §1 + §2.4) — alongside the
  broker's `pvc-audit.yaml` and `pvc-secrets.yaml`. The base lists it
  so the broker base remains in-base resolvable; production overlays
  override the Secret value through their own overlay layer (the DEV
  stub carries the `agentkeeper.io/dev-only: "true"` label + a
  `# DEV-ONLY` header so a misapply is grep-visible). The 32-byte AES
  DEV value is a fixed documented constant (production uses
  cert-manager + a real KMS).
- The kind-only Postgres credentials Secret
  (`postgres-credentials`) lives under
  **`deploy/kustomize/postgres/base/secret-credentials.yaml`** (per
  `contracts/kustomize-layout.md` §6) and carries the same DEV-only
  label.
- The single Kind aggregation overlay
  **`deploy/kustomize/dev/kind/`** (per
  `contracts/kustomize-layout.md` §4) composes the
  `postgres/base` + the four service bases + the `dev/db-secrets/base`
  via `resources:` and propagates `agentkeeper.io/dev-only: "true"`
  via `commonLabels`. It is the SINGLE Kustomize root
  `make kind-deploy-stack` applies (`kubectl apply -k
  deploy/kustomize/dev/kind/`).

**Rationale**:

- Putting the DEV-only DB-Secrets in their own
  `dev/db-secrets/base/`, the kind-only Postgres credentials Secret
  inside `postgres/base/`, and aggregating both via the
  `dev/kind/` overlay makes the production / dev boundary physically
  obvious and enforced by Kustomization composition, not by overlay
  convention. A reviewer can grep for
  `agentkeeper.io/dev-only: "true"` (or for any path under
  `deploy/kustomize/dev/` plus `deploy/kustomize/postgres/`) to find
  every DEV-only artifact in one sweep.
- The broker's `secret-encryption-key` lives in the broker base (not
  in `dev/`) because the broker Deployment's `secretRef` MUST resolve
  in the base for `make kustomize-check` to pass (the OpenBao overlay
  golden is generated against the broker base alone, with no `dev/`
  composition). Keeping a labelled DEV-only stub in the base satisfies
  the "in-base resolvability" invariant from
  `contracts/kustomize-layout.md` §2.4 while preserving FR-042's
  production-vs-DEV separation through the explicit
  `agentkeeper.io/dev-only: "true"` label and header comment.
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
- **DEV-only DB-credential Secrets** — `client-admin-db` and
  `session-manager-db` under
  `deploy/kustomize/dev/db-secrets/base/` (per
  `contracts/kustomize-layout.md` §7).
- **DEV-only Postgres credentials Secret** —
  `postgres-credentials` under `deploy/kustomize/postgres/base/`
  (per `contracts/kustomize-layout.md` §6).
- **DEV-only broker encryption-key Secret stub** —
  `secret-broker-encryption-key` under
  `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`
  (per `contracts/kustomize-layout.md` §1 + §2.4); production
  overlays replace the value via overlay layering.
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

## LLD Closure Scope & Gating Policy (addendum, LLD-1)

This addendum is the bidirectional linkage required by the LLD
review-hygiene gates (Track B `Hygiene` checks 3 + 11 — see CTO
AGENTS.md §10 and PE AGENTS.md §3 + §LLD REVIEW POLICY) and is the
closure-scope companion to the Revision History row LLD-1 + the
per-finding remediation tables above. It is intentionally sited at the
bottom of `plan.md` so the file's first table (Revision History) and
its last section (this addendum) bracket the LLD with a discoverable
cycle ledger.

LLD-1 is a **consolidated re-plan addressing the union of Track A
(`AGE-12`, Product Owner — 7 findings) and Track B (`AGE-13`, Codex
LLD Reviewer — 4 findings) returns** in a single commit. The
remediation tables above name the per-finding artefact deltas; the
on-disk diff is the durable record.

### Closure-scope artifacts on this branch (`010-kind-up-dev`)

| Artifact | Role | Status at LLD-1 |
|----------|------|-----------------|
| `plan.md` (this file) | Phase 2 LLD — entry point | LLD-1 (Track A + Track B consolidated re-plan) — see Revision History above |
| `spec.md` | Phase 0 spec (PRD-aligned) | Updated this cycle — F-T2A FR-080 / FR-G2 typo fix (AGE-10 → AGE-7); no scope change |
| `research.md` | Phase 0 research log (R1…R9 decisions) | Updated this cycle — F-T3A audit pipeline reconciliation (R3 + R4 conformed to `contracts/audit-http-sink.md`); F-T4A layout reconciliation (R5 conformed to `contracts/kustomize-layout.md`); F-T6A test name reconciliation (R7 footer); F-T2A AGE-10 → AGE-7 (R6 diagnostic body) |
| `data-model.md` | Phase 1 entities | Already canonical against `contracts/kustomize-layout.md` (Entities 2.b/2.c/2.d/2.e); already correct on F-T1A US-2 default-gate placement (Cross-Entity Invariant 4); no edit required this cycle |
| `quickstart.md` | Phase 1 contributor run sheet | Already authoritative for AGE-7 OpenBao + AGE-10 operator + subdirectory layout + `make kind-deploy-stack` shape from LLD-0; no edit required this cycle |
| `contracts/make-target-contract.md` | Phase 1 — sole canonical Make-target contract | Unchanged this cycle (F-T6A test names + F-T7A `kind-deploy-stack` effect already authoritative here) |
| `contracts/audit-http-sink.md` | Phase 1 — HTTP sink + per-service config block (FR-060 §5) | Updated this cycle — §8 rewritten to land US-2 in default `make test-system` Testcontainers gate (F-T1A) |
| `contracts/kustomize-layout.md` | Phase 1 — sole canonical manifest layout contract | Unchanged this cycle (F-T4A layout already authoritative here) |
| `tasks.md` | Phase 2 task breakdown — generated by `/speckit-tasks` AFTER board LLD approval | NOT YET CREATED (gated by Track A PASS + Track B PASS + board LLD approval, per LLD REVIEW POLICY) |

### Gating policy reaffirmed (PE AGENTS.md §LLD REVIEW POLICY)

This LLD is gated on **parallel two-track review followed by board
approval**. The PE may not hand off to Task Owner or run
`/speckit-tasks` until **all three** of the following are true:

1. **Track A — Product Owner** (`AGE-12 — LLD Review: kind-up-dev`)
   has posted PASS with zero findings against this `plan.md` HEAD.
2. **Track B — Codex LLD Reviewer** (`AGE-13 — LLD Audit: kind-up-dev`)
   has posted PASS with zero findings against this `plan.md` HEAD.
3. **Board LLD approval** has been GRANTED. CTO is the only agent
   authorised to file `POST /api/companies/{companyId}/approvals` for
   the LLD gate; PE files only the readiness comment + reassigns the
   parent PRD to the CTO.

LLD-stage re-plans on either track (this LLD-1 entry is one such
cycle) are **NOT** counted against the 5-cycle post-implementation
re-plan cap (PE AGENTS.md §3 — Policy 9 governs the LLD gate; the
`re-plan-ledger` document is created on the first
post-implementation four-reviewer finding, not on LLD-stage cycles).

### Track linkage

| Track | Sub-issue | Audit checklist | First verdict | Gate |
|-------|-----------|-----------------|---------------|------|
| A | [`AGE-12 — LLD Review: kind-up-dev`](/AGE/issues/AGE-12) | PRD/PO alignment vs. spec.md FR/SC matrix and the spec→plan story coverage | FAIL · 7 findings (1 CRITICAL, 3 HIGH, 2 MEDIUM, 1 LOW) at 2026-05-05T16:08:23Z | Product Owner returns PASS or comments |
| B | [`AGE-13 — LLD Audit: kind-up-dev`](/AGE/issues/AGE-13) | 11-item engineering-rigor audit (Traceability + Consistency + Test Coverage + Scope Discipline + Hygiene) vs. `.specify/memory/constitution.md` + `.specify/templates/plan-template.md` | FAIL · 4 findings (3 HIGH, 1 MEDIUM) at 2026-05-05T16:03:06Z | Codex LLD Reviewer returns PASS or NEEDS RE-PLANNING |
| Parent PRD | [`AGE-1` — `feat(dev): make kind-up`](/AGE/issues/AGE-1) — board approval `71d6ab1a-bf66-4898-9ebe-ae21542a0307` GRANTED 2026-05-05 | n/a | n/a | n/a |
| LLD authoring | [`AGE-11` — `LLD: kind-up-dev`](/AGE/issues/AGE-11) | n/a | n/a | n/a |

### Re-request cadence

The LLD-1 commit on this branch will be followed by two PE-authored
comments — one on `AGE-12` re-requesting Track A review, one on
`AGE-13` re-requesting the Track B audit — both pointing at the same
new HEAD. The two tracks remain independent: a single-track PASS does
not advance the LLD gate; Track A and Track B may report PASS in any
order.

---

**End of plan.**
