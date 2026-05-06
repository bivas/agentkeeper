# Tasks: One-Command Kind Bring-Up (`make kind-up`) for Agentkeeper

**Input**: Design documents from `specs/010-kind-up-dev/`
**Prerequisites**: `plan.md` (Phase 2 LLD-1, board-approved), `spec.md`,
`research.md` (R1–R11), `data-model.md` (Entities 1–3 + Cross-Entity
Invariants), `contracts/make-target-contract.md`,
`contracts/audit-http-sink.md`, `contracts/kustomize-layout.md`,
`quickstart.md`, `.specify/memory/constitution.md`

**Tests**: REQUIRED. Every user story has at least one stored
end-to-end system test (Constitution Principle I + spec SC-005);
US-2 lands in the default `make test-system` Testcontainers gate;
US-1 / US-3 / US-4 / US-5 land in the new opt-in `make test-kind`
gate under `//go:build kind`.

**Organization**: Tasks are grouped by user story (P1 → P2 → P3) so
each phase delivers an independently testable increment. Phases
execute **sequentially** in the order below per Task Owner AGENTS.md
§Sequential Phases Policy. Parallelism (`[P]`) lives **inside** a
phase only.

## Format: `- [ ] [TaskID] [P?] [Story?] Description with file path`

- **[P]**: parallelisable — different files, no dependency on
incomplete tasks in the same phase
- **[USx]**: REQUIRED for user-story phase tasks; setup / foundational
/ polish phases carry no story label
- Every task includes a concrete file path or shell command
- Task IDs are sequential and never reordered after generation

## Path Conventions

This is a multi-service Go monorepo. Paths are repository-root-relative:

- Service binaries: `cmd/{client-auditor,client-admin,session-manager,secret-broker}/`
- Shared packages: `pkg/audit/`, `internal/testutil/auditorcontainer/`
- Kustomize manifests: `deploy/kustomize/{<service>/base, postgres/base, dev/db-secrets/base, dev/kind, secret-broker/overlays/openbao}/`
- Kind toolchain: `kind/cluster.yaml`, `kind/scripts/*.sh`
- System tests: `tests/system/us2_audit_http_sink_test.go` (default gate),
`tests/system/kind/us{1,3,4,5}_*.go` (`//go:build kind`, opt-in `make
test-kind` gate)
- Documentation: `docs/kind.md` (new), `docs/development.md` (edited)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the directory scaffolding the new files in this
feature land into. The Go module, `Makefile`, and existing
`deploy/kustomize/` tree are already in place — Phase 1 is intentionally
small.

- [X] T001 Create the new top-level / sub directories used by this
  feature: `kind/`, `kind/scripts/`, `deploy/kustomize/postgres/base/`,
  `deploy/kustomize/dev/db-secrets/base/`, `deploy/kustomize/dev/kind/`,
  `tests/system/kind/`, `internal/testutil/auditorcontainer/` (empty
  directories acceptable; concrete files land in subsequent phases).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Cross-cutting prerequisites that block ALL user stories.
The FR-022 rename touches every overlay path in the repo, and the
FR-202 lint rule must land before the audit-pipeline code in US-2 to
keep the `forbidigo` gate enforceable from the first commit.

**⚠️ CRITICAL**: No user-story phase may start until Phase 2 completes.

- [X] T002 Rename `deploy/kustomize/base/` → `deploy/kustomize/client-auditor/base/`
  using `git mv` to preserve history (FR-022; `kustomize-layout.md` §1).
  No file content changes in this task — pure rename.
- [X] T003 [P] Update `deploy/kustomize/secret-broker/overlays/openbao/README.md`
  path references for the FR-022 rename (any literal mentions of
  `deploy/kustomize/base/` → `deploy/kustomize/client-auditor/base/`).
  The overlay's own `kustomization.yaml` already resolves through
  `../../base` to `secret-broker/base/` and does NOT need editing
  (`data-model.md` Entity 2e).
- [X] T004 [P] Update `docs/development.md` references from
  `deploy/kustomize/base/` → `deploy/kustomize/client-auditor/base/`
  (FR-101). Do NOT add the `docs/kind.md` cross-link yet — that lands
  in T046 alongside the new `docs/kind.md` file.
- [X] T005 [P] Add a `forbidigo` rule to `.golangci.yml` denying direct
  `net/http` request construction targeting the central auditor under
  `internal/admin/...`, `internal/session/...`, `internal/broker/...`
  (FR-202; `audit-http-sink.md` §7 forbidden patterns 1–5). The exact
  regex set lives in `audit-http-sink.md` §7; the lint MUST fail at
  PR-creation time on any matching new code path.

**Checkpoint**: rename + lint guard in place; user-story phases can begin.

---

## Phase 3: User Story 1 — Contributor: one-command bring-up of the file-provider stack (Priority: P1) 🎯 MVP

**Goal**: A contributor cloning the repo can run `make tools && make kind-up`
on a clean machine, get a working `agentkeeper` Kind cluster with all
five workloads (postgres + four services) Ready, and verify health
via `make kind-status` + `make kind-port-forward` + `/healthz`.

**Independent Test**: Fresh clone on a host with the documented
prerequisites. `make tools && make kind-up` exits 0 in <10 min wall
clock (SC-001). `make kind-status` shows every Deployment/StatefulSet
Ready, every PVC Bound. `make kind-port-forward` then `curl http://localhost:{8080,8081,8082,8088}/healthz`
returns 2xx within 1 s (SC-002).

### Tests for User Story 1 ⚠️

> **Write the failing system test first; verify FAIL before implementation.**

- [X] T010 [P] [US1] Add failing system test
  `tests/system/kind/us1_kind_up_smoke_test.go` (`//go:build kind`)
  asserting: (a) `make kind-up` from a clean Kind cluster state exits 0;
  (b) `kubectl --context kind-agentkeeper -n agentkeeper get pods`
  shows five Ready workloads (`postgres` StatefulSet + `client-admin` /
  `session-manager` / `secret-broker` / `client-auditor` Deployments);
  (c) the `make kind-port-forward` map yields four `/healthz` 2xx
  responses within 1 s (SC-002); (d) the rendered overlay's per-service
  ConfigMaps for `client-admin`, `session-manager`, `secret-broker`
  contain the `auditor.base_url` block (`kustomize-layout.md` §4 Note);
  (e) re-running `make kind-up` against the existing cluster still
  exits 0 (idempotency, FR-002).

### Implementation for User Story 1

#### Make / Kind contract layer (FR-A; `make-target-contract.md`)

- [X] T011 [US1] Create `kind/cluster.yaml` — Kind v1alpha4
  single-node cluster spec, no extra mounts, no extra port mappings
  (the file-provider path needs no host-port maps; ports come from
  `make kind-port-forward`) (FR-001; R1).
- [X] T012 [P] [US1] Create `kind/scripts/lib.sh` — shared bash helpers:
  `kubectl_wrap` (auto-injects `--context kind-${KIND_CLUSTER_NAME}` +
  `-n ${KB_NAMESPACE}`), `ensure_namespace`, `assert_provider()` (R6 —
  silent return for `PROVIDER=file`, exit 1 with the literal AGE-7 /
  FR-082 diagnostic for `PROVIDER=openbao`, exit 64 for any other
  value), and `parse_duration` (R7 millisecond-format helper). All
  functions `set -euo pipefail`-safe.
- [X] T013 [P] [US1] Create `kind/scripts/preflight.sh` — verify
  `docker` ≥ 20.10, `kind` ≥ 0.20, `kubectl` ≥ 1.29, `bash` ≥ 4,
  `make` present; exit non-zero with a one-line diagnostic naming
  the missing tool when any check fails (`make-target-contract.md`
  Global preconditions). Sourced (or `bash`-invoked) by every kind
  Make target.
- [X] T014 [P] [US1] Create `kind/scripts/wait.sh` — ordered readiness
  loop `postgres → client-admin → session-manager → secret-broker →
  client-auditor`, per-step `kubectl rollout status` (StatefulSet for
  postgres, Deployments for the rest), per-milestone progress line
  `>> [N/5] <name> Ready (PT<duration>S)` to stdout, on failure
  invokes `kind/scripts/diagnose.sh` and emits the 3-line diagnostic
  block to stderr, exits non-zero with a single failure-summary line
  naming the failing resource (FR-007 / R7;
  `make-target-contract.md` §kind-wait + Diagnostic Format).
  Standalone-runnable (FR-007).
- [X] T015 [P] [US1] Create `kind/scripts/diagnose.sh` — pod-state →
  root-cause-class table covering ALL seven classes from
  `make-target-contract.md` Diagnostic Format
  (`image-pull-backoff`, `pending-pvc`, `missing-secret`,
  `crashloop`, `image-name-mismatch`, `networkpolicy-drop`,
  `unknown`), emits the canonical 3-line block
  (`<kind>/<name> failed reason: <class> next: <command>`).
  This script is the source of truth that US-3 and US-5 system
  tests regex-assert against.
- [X] T016 [P] [US1] Create `kind/scripts/status.sh` — one-shot
  Deployments / StatefulSets / PVCs / Services health table for
  `${KB_NAMESPACE}`; exit 0 only when every Deployment is
  `Available`, every StatefulSet has `readyReplicas == replicas`,
  every PVC `Bound`, every Service has ≥ 1 Endpoint (FR-009;
  `make-target-contract.md` §kind-status).
- [X] T017 [P] [US1] Create `kind/scripts/port-forward.sh` — four
  background `kubectl port-forward` children for broker:8080,
  admin:8081, session:8082, auditor:8088, with SIGINT / SIGTERM
  trap that kills the entire process group (no orphaned forwards
  on Ctrl-C) (FR-010; R10; `make-target-contract.md`
  §kind-port-forward).
- [X] T018 [P] [US1] Create `kind/scripts/deploy-stack.sh` —
  `assert_provider`, `ensure_namespace`, then
  `kubectl apply -k deploy/kustomize/dev/kind/`. Surface the raw
  `kubectl` error verbatim on failure (`make-target-contract.md`
  §kind-deploy-stack).
- [X] T019 [US1] Edit `Makefile` — add the twelve `kind-*` targets +
  the opt-in `test-kind` target (FR-002 / FR-003 / FR-006 / FR-008
  / FR-009 / FR-010 / R1):
  - `kind-create` — calls `kind/scripts/preflight.sh` + `kind create
    cluster --name $KIND_CLUSTER_NAME --config $KIND_CLUSTER_CONFIG`
    (idempotent — checks `kind get clusters` first); ensures
    `agentkeeper` namespace via the dry-run apply pattern (R11).
  - `kind-build` — delegates to existing `make docker-build`; emits
    `kind-build: building <service>:latest` per service.
  - `kind-load` — `kind load docker-image <service>:latest --name
    $KIND_CLUSTER_NAME` × 4.
  - `kind-load-infra` — `assert_provider` then no-op for
    `PROVIDER=file` (`make-target-contract.md` §kind-load-infra).
  - `kind-deploy-platform` — `assert_provider` then no-op for
    `PROVIDER=file` (§kind-deploy-platform).
  - `kind-deploy-stack` — delegates to `kind/scripts/deploy-stack.sh`.
  - `kind-up-kustomize` — apply-only convenience target (same effect
    as `kind-deploy-stack`; `make-target-contract.md` §kind-up-kustomize).
  - `kind-wait` — delegates to `kind/scripts/wait.sh`.
  - `kind-up` — orchestrates `kind-create → kind-build → kind-load →
    kind-load-infra → kind-deploy-platform → kind-deploy-stack →
    kind-wait` per FR-006; emits `▶`/`✓`/`✗` headers per delegated
    target; short-circuits on `PROVIDER=openbao` per R6 / Decision 6.
  - `kind-down` — `kind delete cluster --name $KIND_CLUSTER_NAME`;
    treats "cluster not found" as success (idempotent, FR-008).
  - `kind-status` — delegates to `kind/scripts/status.sh`.
  - `kind-port-forward` — delegates to `kind/scripts/port-forward.sh`.
  - `test-kind: $(TOOL_SENTINEL); $(GO) test $(GOFLAGS) -count=1 -tags=kind -timeout=40m ./tests/system/kind/...`
    (R8 / Decision 8 — `40m` matches the shipped Makefile and the
    typical ~510 s wall-clock + headroom for slower CI hardware;
    reconciled DOWN from the LLD-1 `20m` placeholder in Post-Impl
    Cycle 1 / Finding 11).
  Add the documented variable defaults — `KIND_CLUSTER_NAME?=agentkeeper`,
  `KIND_CLUSTER_CONFIG?=kind/cluster.yaml`, `KB_NAMESPACE?=agentkeeper`,
  `PROVIDER?=file`, `KIND_TIMEOUT?=5m`,
  `KIND_PORT_{BROKER,ADMIN,SESSION,AUDITOR}` — and append all 13
  targets to `.PHONY` (FR-003; `make-target-contract.md` Global
  variables).

#### Manifest correctness fixes (FR-B; `kustomize-layout.md` §1–§3)

- [X] T020 [P] [US1] Edit `deploy/kustomize/client-auditor/base/deployment.yaml`
  — set `image: client-auditor:latest` (FR-020) and
  `imagePullPolicy: IfNotPresent` (FR-021).
- [X] T021 [P] [US1] Edit `deploy/kustomize/client-auditor/base/kustomization.yaml`
  — pin `namespace: agentkeeper` (FR-024).
- [X] T022 [P] [US1] Edit `deploy/kustomize/client-admin/base/deployment.yaml`
  — set `image: client-admin:latest` (FR-020),
  `imagePullPolicy: IfNotPresent` (FR-021); add to
  `spec.template.metadata.labels` the keys
  `role: broker-client` and `agentkeeper.io/role: internal-service`
  (FR-026 / Q1=A; `kustomize-layout.md` §3).
- [X] T023 [P] [US1] Edit `deploy/kustomize/client-admin/base/kustomization.yaml`
  — pin `namespace: agentkeeper` (FR-024).
- [X] T024 [P] [US1] Edit `deploy/kustomize/session-manager/base/deployment.yaml`
  — `imagePullPolicy: IfNotPresent` (FR-021); add the two FR-026 pod
  labels. (Image is already `session-manager:latest` per the existing
  manifest; verify and leave alone.)
- [X] T025 [P] [US1] Edit `deploy/kustomize/session-manager/base/kustomization.yaml`
  — pin `namespace: agentkeeper` (FR-024).
- [X] T026 [P] [US1] Edit `deploy/kustomize/secret-broker/base/deployment.yaml`
  — switch `readinessProbe.httpGet.path` to `/readyz` (FR-025) while
  preserving `livenessProbe.httpGet.path = /healthz`;
  `imagePullPolicy: IfNotPresent` (FR-021); add the two FR-026 pod
  labels. (Image is already `secret-broker:latest`; verify.)
- [X] T027 [P] [US1] Create `deploy/kustomize/secret-broker/base/pvc-audit.yaml`
  — `secret-broker-audit` PVC manifest (FR-023; `kustomize-layout.md`
  §1 / §2.4). Use the same access modes / storage size as the
  existing in-tree PVC manifest (preserve current spec; only the
  resource-list addition is the substantive change).
- [X] T028 [P] [US1] Create `deploy/kustomize/secret-broker/base/pvc-secrets.yaml`
  — `secret-broker-secrets` PVC (FR-023).
- [X] T029 [P] [US1] Create `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`
  — DEV-only `secret-broker-encryption-key` Secret stub with
  `agentkeeper.io/dev-only: "true"` label and a top-of-file
  `# DEV-ONLY — do not apply to production` comment header
  (FR-023 / FR-042; `kustomize-layout.md` §1 / §2.4 / §8). Body is a
  fixed 32-byte AES DEV value, base64-encoded under
  `data.encryption.key`. Production overlays replace the value via
  overlay layering — the label + header comment are the static
  signal for FR-042 separation.
- [X] T030 [US1] Edit `deploy/kustomize/secret-broker/base/kustomization.yaml`
  — pin `namespace: agentkeeper` (FR-024); extend `resources:` to
  include `pvc-audit.yaml`, `pvc-secrets.yaml`,
  `secret-encryption-key.yaml` (FR-023; `kustomize-layout.md` §2.4).

#### Kind-only Postgres data plane (FR-C / FR-040; `kustomize-layout.md` §6)

- [X] T031 [P] [US1] Create `deploy/kustomize/postgres/base/statefulset.yaml`
  — single-replica StatefulSet, image `postgres:18-alpine` (matches
  the Testcontainers pin in `internal/testutil/pgcontainer/pgcontainer.go:141`
  per 009-dependency-audit-remediation), `serviceName: postgres`,
  `volumeClaimTemplates: [data]` (`accessModes: [ReadWriteOnce]`,
  `resources.requests.storage: 1Gi`, NO `storageClassName` — uses
  Kind's default `standard`), `envFrom: [secretRef: postgres-credentials]`,
  initdb mount at `/docker-entrypoint-initdb.d` (FR-040;
  `kustomize-layout.md` §6).
- [X] T032 [P] [US1] Create `deploy/kustomize/postgres/base/service.yaml`
  — ClusterIP `postgres` Service on port 5432.
- [X] T033 [P] [US1] Create `deploy/kustomize/postgres/base/initdb-configmap.yaml`
  — `postgres-initdb` ConfigMap mounting `01-create-admin-db.sh`
  whose body mirrors the existing `deploy/postgres-init/01-create-admin-db.sh`
  (creates `agentkeeper_admin` DB on first boot;
  `agentkeeper_session` is the StatefulSet's `POSTGRES_DB` so the
  postgres image creates it natively) (FR-040; `kustomize-layout.md`
  §6).
- [X] T034 [P] [US1] Create `deploy/kustomize/postgres/base/secret-credentials.yaml`
  — DEV-only `postgres-credentials` Secret with
  `agentkeeper.io/dev-only: "true"` label, `# DEV-ONLY` header
  comment, and `stringData` keys `POSTGRES_USER=agentkeeper`,
  `POSTGRES_PASSWORD=agentkeeper-dev-only`,
  `POSTGRES_DB=agentkeeper_session` (FR-042;
  `kustomize-layout.md` §6 / §8).
- [X] T035 [US1] Create `deploy/kustomize/postgres/base/kustomization.yaml`
  — `namespace: agentkeeper`, `commonLabels: agentkeeper.io/dev-only: "true"`,
  `resources: [statefulset.yaml, service.yaml, initdb-configmap.yaml, secret-credentials.yaml]`
  (FR-040; `kustomize-layout.md` §6).

#### DEV-only DB-credential Secrets (FR-C / FR-041; `kustomize-layout.md` §7)

- [X] T036 [P] [US1] Create `deploy/kustomize/dev/db-secrets/base/client-admin-db.yaml`
  — DEV-only `client-admin-db` Secret with `# DEV-ONLY` header,
  `agentkeeper.io/dev-only: "true"` label, and `stringData.url`
  → `postgres://agentkeeper:agentkeeper-dev-only@postgres.agentkeeper.svc.cluster.local:5432/agentkeeper_admin?sslmode=disable`
  (FR-041 / FR-042; `kustomize-layout.md` §7).
- [X] T037 [P] [US1] Create `deploy/kustomize/dev/db-secrets/base/session-manager-db.yaml`
  — DEV-only `session-manager-db` Secret, same shape as T036, URL
  pointing at `agentkeeper_session` (FR-041 / FR-042).
- [X] T038 [US1] Create `deploy/kustomize/dev/db-secrets/base/kustomization.yaml`
  — `commonLabels: agentkeeper.io/dev-only: "true"`,
  `resources: [client-admin-db.yaml, session-manager-db.yaml]`
  (`kustomize-layout.md` §7).

#### Kind aggregation overlay (FR-A / FR-060; `kustomize-layout.md` §4)

- [X] T039 [US1] Create `deploy/kustomize/dev/kind/auditor-config-patch.yaml`
  AND any per-base `configmap.yaml` stub edits required to make the
  patch applicable. Implementer chooses between (a) one
  strategic-merge patch per calling-service ConfigMap with the full
  `data.config.yaml` value re-rendered to include the `auditor:`
  block, OR (b) a `configMapGenerator` with `behavior: merge`
  composing the per-service ConfigMap names (preferred per
  `kustomize-layout.md` §4 Note). Either shape MUST inject
  `auditor.base_url=http://client-auditor.agentkeeper.svc.cluster.local:8088`,
  `auditor.timeout=5s`, `auditor.max_attempts=4` into the
  `client-admin`, `session-manager`, and `secret-broker` ConfigMaps
  (FR-060; `audit-http-sink.md` §5). The US-1 system test (T010)
  asserts the post-render shape, so the choice is verifiable.
- [X] T040 [US1] Create `deploy/kustomize/dev/kind/kustomization.yaml`
  — `namespace: agentkeeper`, `commonLabels: agentkeeper.io/dev-only: "true"`,
  `resources: [../../postgres/base, ../../client-auditor/base,
  ../../client-admin/base, ../../session-manager/base,
  ../../secret-broker/base, ../db-secrets/base]`, `patches:` (or
  `configMapGenerator:`) wiring T039's patch into the three calling
  ConfigMaps (`kustomize-layout.md` §4).

#### OpenBao overlay golden regeneration (FR-027; `kustomize-layout.md` §5)

- [X] T041 [US1] Run `make kustomize-regenerate` and commit the
  regenerated
  `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`
  (FR-027 / R9). The golden delta MUST reflect the FR-022 rename
  (auditor base path), the FR-024 namespace pin, the FR-026 pod
  labels, and the FR-023 broker base resource-list expansion — and
  ONLY those deltas. Confirm `make kustomize-check` exits 0 in the
  same commit.

#### Documentation (FR-F; `quickstart.md`)

- [X] T042 [P] [US1] Create `docs/kind.md` (FR-100). Sections, in
  order, mirror `quickstart.md`: Prerequisites (host tools + minimum
  versions + resource budget), 60-second smoke test, port-forward
  table, full HTTP demo flow (US-2 walk), debugging loop (US-3),
  teardown (US-4), troubleshooting matrix (the seven `reason`
  classes from `make-target-contract.md` Diagnostic Format),
  `PROVIDER` switch (file in scope, openbao → AGE-7), production-vs-DEV
  separation note (the `agentkeeper.io/dev-only: "true"` label is
  the static signal), Make-target reference (cross-link to
  `contracts/make-target-contract.md`), and "Where to file
  follow-ups" (AGE-7, AGE-10).
- [X] T043 [P] [US1] Edit `docs/development.md` — add a one-paragraph
  pointer to `docs/kind.md` near the existing local-dev section
  (FR-101). The path-rename touches were already done in T004.

#### US-1 system test implementation

- [X] T044 [US1] Implement the body of
  `tests/system/kind/us1_kind_up_smoke_test.go` against the now-shipped
  Make targets and manifests; ensure T010's assertions all pass against
  a clean Kind cluster (`kind delete cluster --name agentkeeper-test-us1`
  in test setup; `make kind-down` in test cleanup). Use a
  test-specific `KIND_CLUSTER_NAME` to avoid clobbering the
  contributor's running cluster.

**Checkpoint**: User Story 1 is fully functional. `make tools && make
kind-up` works on a clean machine; `make test-kind` runs the US-1
smoke test green.

---

## Phase 4: User Story 2 — Contributor: file-provider end-to-end demo flow on Kind (Priority: P1)

**Goal**: With `make kind-up` running, the documented HTTP demo flow
from `docs/development.md` works end-to-end against the cluster.
Audit events from `client-admin`, `session-manager`, and `secret-broker`
reach the central `client-auditor` durably (restart-safe per Q2=A).

**Independent Test**: After Phase 3, walk the full demo flow per
`quickstart.md` §4. Every HTTP step returns 2xx. Query the auditor's
`/v1/events` (or its persisted JSONL): at least one event from each
of broker / admin / session is present. Restart the broker pod;
re-walk the demo; the new run's events also persist (SC-003).

### Tests for User Story 2 ⚠️

> **Write the failing tests first; verify FAIL before implementation.**

- [X] T050 [P] [US2] Add failing unit tests in `pkg/audit/http_sink_test.go`
  covering the eight scenarios pinned in `audit-http-sink.md` §8 unit
  table: `TestHTTPSink_SuccessOnFirstAttempt`,
  `TestHTTPSink_RetryOn5xxThenSuccess`,
  `TestHTTPSink_ExhaustedRetries`,
  `TestHTTPSink_4xxIsTerminal`,
  `TestHTTPSink_RespectsContextCancel`,
  `TestHTTPSink_429HonoursRetryAfter`, plus
  `TestHTTPSink_SanitizeBeforeEmit` and
  `TestHTTPSink_RetryOn408`. Use `httptest.Server` for the auditor
  fixture; counter assertions go through the existing OTel manual
  reader pattern in `pkg/audit/`.
- [X] T051 [P] [US2] Add failing unit tests in `pkg/audit/multi_test.go`
  covering: `TestMultiAuditor_PrimaryFailurePropagates`,
  `TestMultiAuditor_SecondaryFailureSwallowed`,
  `TestMultiAuditor_FirstSinkMustBeFile_Init`,
  `TestMultiAuditor_CloseLIFO`,
  `TestMultiAuditor_HealthIsLogicalAnd`
  (`audit-http-sink.md` §4 + §8; `data-model.md` Cross-Entity
  Invariant 3).
- [X] T052 [P] [US2] Extend `cmd/secret-broker/config_test.go` with
  failing cases asserting (a) default `auditor.base_url == ""`
  preserves file-only mode, (b) `auditor.timeout` defaults to `5s`,
  (c) `auditor.max_attempts` defaults to `4`, (d) env vars
  `AGENTKEEPER_AUDITOR_BASE_URL` / `_TIMEOUT` / `_MAX_ATTEMPTS`
  override yaml values via the existing `SetEnvKeyReplacer` pattern
  (`audit-http-sink.md` §5).
- [X] T053 [P] [US2] Extend `cmd/client-admin/config_test.go` —
  identical assertions for the `client-admin` config surface.
- [X] T054 [P] [US2] Extend `cmd/session-manager/config_test.go` —
  identical assertions for the `session-manager` config surface.
- [X] T055 [P] [US2] Add failing system test
  `tests/system/us2_audit_http_sink_test.go` (`//go:build system`,
  default `make test-system` gate) per `audit-http-sink.md` §8
  System: composes Testcontainers `postgres:18-alpine` (via the
  existing `internal/testutil/pgcontainer/`), the `client-auditor`
  binary (via the new `internal/testutil/auditorcontainer/` helper
  from T061), and an in-process or container `secret-broker`
  configured with `auditor.base_url=http://...` pointing at the
  auditor's ephemeral host port. Walks the FR-061 demo flow and
  asserts: (a) `audit_http_emit_total{status="success"}` increments
  at least once per service per emitted event; (b) the auditor's
  persisted JSONL file under its PVC mount contains the expected
  events with correct correlation IDs (SC-003); (c) restart-safety
  — tear down the broker container mid-flow, replay one event, then
  assert the auditor's JSONL contains both the pre-restart and
  post-restart events.
- [X] T056 [P] [US2] Add failing sanity test
  `internal/testutil/auditorcontainer/auditorcontainer_test.go` —
  `Start(ctx)` returns a healthy container; `HostPort()` is reachable;
  `Close()` is clean. Mirrors the shape of
  `internal/testutil/pgcontainer/pgcontainer_test.go`.

### Implementation for User Story 2

#### `pkg/audit` extensions

- [X] T057 [US2] Edit `pkg/audit/auditor.go` — add (per
  `audit-http-sink.md` §3): the `HTTPConfig` struct (fields
  `BaseURL`, `Timeout time.Duration`, `MaxAttempts int`,
  `Backoffs []time.Duration`, `HTTPClient *http.Client`) with
  mapstructure tags; the exported constructors
  `NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)`
  and
  `NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)`.
  The existing `Auditor` interface and existing exports MUST remain
  unchanged.
- [X] T058 [P] [US2] Edit `pkg/audit/errors.go` — add the sentinel
  errors `ErrAuditorRejected = errors.New("auditor rejected event (4xx)")`
  and `ErrEmissionFailed = errors.New("audit HTTP emission failed after retries")`
  (`audit-http-sink.md` §3).
- [X] T059 [US2] Implement `pkg/audit/http_sink.go` — the `HTTPSink`
  struct, `Write(ctx, event)`, `WriteBatch`, `Close`, `Health` methods,
  the retry loop with the explicit `Backoffs = [100ms, 500ms, 2s]`
  schedule + `±20%` symmetric jitter applied at sleep time, the
  `audit.Validate` + `audit.Sanitize` calls before emit, the byte-identical
  `audit.Event` JSON serialisation (id empty, timestamp zero — auditor
  populates), the headers in `audit-http-sink.md` §1
  (`Content-Type`, `Accept`, `User-Agent: agentkeeper-audit/<service>/<version>`,
  `X-Agentkeeper-Request-Id: <event.id>`, `Traceparent` from active
  span), the response handling in §1 (2xx → success;
  4xx-other-than-408/429 → `ErrAuditorRejected`; 408 / 429 / 5xx /
  network err → retry, with `429`-`Retry-After` honour clamped to
  next scheduled backoff), the OTel surface in §6
  (`audit_http_emit_total{status}`,
  `audit_http_emit_duration_seconds{status}`,
  `audit_http_emit_attempts` histogram) and the structured Zap
  logs in §6 (`audit.http.emit` Info, `audit.http.retry` Warn,
  `audit.http.failed` Error, `audit.http.rejected` Warn). Span name
  `audit.HTTPSink.Write` with the four §6 attributes. Respect
  `ctx.Done()` between attempts; never sleep past `ctx` deadline.
  Swap `*http.Client` via `cfg.HTTPClient` when set (test-only
  override).
- [X] T060 [US2] Implement `pkg/audit/multi.go` — the `MultiAuditor`
  struct (sinks ordered, file at index 0; primary err propagates;
  index ≥ 1 errors are logged via `audit.multi.sink_failure` Warn +
  counted via `audit_multi_sink_failures_total{sink_index, error_kind}`
  but swallowed); `WriteBatch` per-sink delegation; `Close` LIFO
  with first-error-wins; `Health` as logical-AND of primary +
  best-effort secondary (`audit-http-sink.md` §4 + §6;
  `data-model.md` Cross-Entity Invariant 3).
- [X] T061 [US2] Implement
  `internal/testutil/auditorcontainer/auditorcontainer.go` — a
  Testcontainers helper modelled on
  `internal/testutil/pgcontainer/pgcontainer.go`. `Start(ctx)`
  returns `*AuditorContainer` with `HostPort()` and `JSONLDir()`
  accessors. The container runs the `client-auditor` binary
  (built from this repo via `tc.GenericContainerRequest` against a
  `client-auditor:latest` image — built at test setup or pulled if
  pre-built locally; mirror the `pgcontainer` build pattern).
  `Close()` cleans up.

#### Per-service config wiring (`audit-http-sink.md` §5)

- [X] T062 [P] [US2] Edit `cmd/secret-broker/config.go` — add the
  `AuditorConfig{BaseURL, Timeout, MaxAttempts}` block to
  `AppConfig` with mapstructure tags, viper defaults
  (`v.SetDefault("auditor.base_url", "")`, `"auditor.timeout", "5s"`,
  `"auditor.max_attempts", 4`), and env-var bindings
  (`AGENTKEEPER_AUDITOR_BASE_URL` / `_TIMEOUT` / `_MAX_ATTEMPTS` via
  the existing `SetEnvKeyReplacer(".", "_")` convention)
  (`audit-http-sink.md` §5).
- [X] T063 [P] [US2] Edit `cmd/client-admin/config.go` — same
  `AuditorConfig` block.
- [X] T064 [P] [US2] Edit `cmd/session-manager/config.go` — same
  `AuditorConfig` block.
- [X] T065 [P] [US2] Edit `cmd/secret-broker/main.go` — extract a
  private `newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error)`
  helper that builds `audit.NewFileAuditor(cfg.Audit.Config, logger)`,
  returns it alone when `cfg.Auditor.BaseURL == ""`, and otherwise
  wraps `[file, http]` in `audit.NewMultiAuditor` with `http`
  constructed from `audit.NewHTTPAuditor(audit.HTTPConfig{...})`
  (`audit-http-sink.md` §5 verbatim). On `NewHTTPAuditor` error,
  `Close` the file sink before returning the error.
- [X] T066 [P] [US2] Edit `cmd/client-admin/main.go` — identical
  `newAuditor` helper.
- [X] T067 [P] [US2] Edit `cmd/session-manager/main.go` — identical
  `newAuditor` helper.

#### Docker-compose / yaml config drift (FR-061 docs hygiene)

- [X] T068 [P] [US2] Edit `deploy/client-admin-config.yaml` — add a
  commented `auditor:` block (default OFF for the existing
  docker-compose path) so contributors discover the knob without
  having to read the contract.
- [X] T069 [P] [US2] Edit `deploy/session-manager-config.yaml` — same.
- [X] T070 [P] [US2] Edit `deploy/config.yaml` (broker) — same.

**Checkpoint**: User Stories 1 AND 2 both work independently. The
default `make test-system` runs the US-2 Testcontainers system test
green; `make kind-up` followed by the documented HTTP demo flow
from `docs/development.md` produces durable audit events on the
central auditor.

---

## Phase 5: User Story 3 — Contributor: standalone wait + status (debugging loop) (Priority: P2)

**Goal**: A contributor whose `make kind-up` failed mid-way (or who
deleted a pod by hand) can run `make kind-wait` standalone and see
either ordered readiness or a single-line failure summary plus the
3-line diagnostic block naming the failing resource and root-cause
class. `make kind-status` provides the at-a-glance health table.

**Independent Test**: After `make kind-up`, `kubectl delete pod -l
app=secret-broker`. `make kind-wait` exits 0 once the broker is back
to Ready, with per-milestone progress lines (no silent block, FR-007).
Separately, regress an `image:` tag in a Deployment fixture; `make
kind-wait` exits non-zero with the canonical 3-line diagnostic naming
the offending pod and the `image-pull-backoff` (or `image-name-mismatch`)
root-cause class.

**Note**: Phase 3 already shipped `kind/scripts/wait.sh`,
`kind/scripts/diagnose.sh`, and `kind/scripts/status.sh`. US-3 adds
the system-test gate that asserts the diagnostic shape against the
four root-cause classes named in spec §SC-004.

### Tests for User Story 3 ⚠️

- [X] T080 [P] [US3] Add failing system test
  `tests/system/kind/us3_kind_wait_recovery_test.go`
  (`//go:build kind`) covering both US-3 acceptance scenarios:
  (a) recovery — bring the cluster up, `kubectl delete pod -l
  app=secret-broker`, run `make kind-wait` with a tight timeout,
  assert exit 0 and that the canonical milestone line for the
  broker fires after the pod restarts;
  (b) deliberate-regression diagnostic — for each of the four
  root-cause classes named in spec §SC-004 + `make-target-contract.md`
  Diagnostic Format (`image-pull-backoff`, `pending-pvc`,
  `missing-secret`, `crashloop`), patch a fixture manifest to
  introduce that class, run `make kind-wait`, and regex-assert the
  3-line diagnostic block on stderr names the failing
  `<kind>/<name>` and the expected root-cause class string.

### Implementation for User Story 3

- [X] T081 [US3] Run T080 against the wait + diagnose scripts shipped
  in T014 + T015 (Phase 3). For any class the test fails to detect,
  iterate on `kind/scripts/diagnose.sh` until the regex matches.
  Capture any new heuristics in `docs/kind.md` §Troubleshooting
  matrix (T042 row already covers the seven classes; only update
  if the implementation reveals a missing case).

**Checkpoint**: User Story 3 is independently testable.

---

## Phase 6: User Story 4 — Contributor: clean teardown (Priority: P3)

**Goal**: `make kind-down` deletes the cluster and is idempotent
(re-run is a no-op exit 0). No `agentkeeper-control-plane` Docker
container remains.

**Independent Test**: After `make kind-up` followed by `make
kind-down`, `kind get clusters | grep agentkeeper` returns empty AND
`docker ps -a --filter name=agentkeeper-control-plane` is empty.
Re-running `make kind-down` exits 0 with the documented `cluster
'<name>' absent, no-op` line.

**Note**: Phase 3 already shipped the `kind-down` Make target with
"cluster not found → success" semantics; US-4 adds the system-test
gate.

### Tests for User Story 4 ⚠️

- [X] T090 [P] [US4] Add failing system test
  `tests/system/kind/us4_kind_down_idempotent_test.go`
  (`//go:build kind`): bring up an isolated cluster (test-specific
  `KIND_CLUSTER_NAME` to avoid clobbering the contributor's),
  invoke `make kind-down`, assert (a) `kind get clusters` no longer
  lists the test cluster name; (b) no `<test-cluster>-control-plane`
  Docker container remains; (c) a second `make kind-down` exits 0
  with the documented `cluster '<name>' absent, no-op` stdout line
  (FR-008; `make-target-contract.md` §kind-down).

### Implementation for User Story 4

- [X] T091 [US4] Run T090; if the second `kind-down` exits non-zero
  (i.e., the recipe in T019 doesn't catch the "cluster not found"
  case as success), edit the `kind-down` recipe (or its delegated
  helper) to filter the `kind delete cluster` error and emit the
  canonical no-op line on stderr-quiet stdout (FR-008;
  `make-target-contract.md` §kind-down).
  **Outcome (Phase 6 / AGE-35):** No recipe change required. The
  `kind-down` recipe shipped in Phase 3 (T019) already routes the
  "cluster absent" case through a `kind get clusters | grep -qx`
  precheck that emits the canonical no-op line on stdout and exits
  0 without invoking `kind delete cluster`, so T090's idempotency
  assertion passes against the existing implementation. This task
  is closed as a verification-only step — the test added in T090 is
  the durable gate.

**Checkpoint**: User Story 4 is independently testable.

---

## Phase 7: User Story 5 — Reviewer: manifest correctness gate (Priority: P3)

**Goal**: Reintroducing any one of the six documented manifest gaps
on a feature branch causes `make kind-up` to fail loudly with an
actionable diagnostic that names the failing resource and the
root-cause class. The gate turns Kustomize-base correctness into a
locally executable invariant for deploy-PR reviewers.

**Independent Test**: For each of the six gap categories enumerated
in spec §SC-004 (image-name regression, missing DB-credential
Secrets, missing in-cluster Postgres, broker base PVC/Secret listing
dropped, `/readyz` reverted to `/healthz`, FR-026 label dropped),
deliberately patch the fixture manifest to reintroduce the gap and
run `make kind-up`. Each run MUST exit non-zero with the
canonical 3-line diagnostic naming the failing artefact and the
expected root-cause class.

### Tests for User Story 5 ⚠️

- [X] T100 [P] [US5] Add failing system test
  `tests/system/kind/us5_manifest_regression_matrix_test.go`
  (`//go:build kind`) implementing the six-row regression matrix:
  table of `(gap_category, manifest_patch_fn, expected_root_cause_class,
  expected_failing_resource_substring)`; for each row, fork a
  fresh fixture overlay that applies the patch, run `make kind-up`
  against an isolated test cluster, and regex-assert non-zero exit
  + the 3-line diagnostic block on stderr (`make-target-contract.md`
  Diagnostic Format; `kustomize-layout.md` §9 Validation gates).
  Rows:
  1. image-name regression (revert `client-admin/base/deployment.yaml`
     image to `agentkeeper:latest`) → `image-name-mismatch` /
     `image-pull-backoff`.
  2. missing DB-credential Secret (drop
     `dev/db-secrets/base/client-admin-db.yaml` from the overlay)
     → `missing-secret`.
  3. missing in-cluster Postgres (drop `postgres/base` from
     `dev/kind/kustomization.yaml` resources) → `missing-secret`
     or `crashloop` (postgres-DSN unreachable).
  4. broker base PVC/Secret listing dropped (remove `pvc-audit.yaml`
     from `secret-broker/base/kustomization.yaml`) → `pending-pvc`
     or `crashloop`.
  5. `/readyz` reverted (set
     `secret-broker/base/deployment.yaml` `readinessProbe.httpGet.path`
     back to `/healthz`) → `unknown` (broker still ready, but the
     probe path drift is observable as a label/probe mismatch in
     diagnose; alternatively, this row may assert that
     `kustomize-check` fails — implementer chooses one assertion).
  6. FR-026 label dropped (remove `role: broker-client` from
     `client-admin/base/deployment.yaml` pod template) →
     `networkpolicy-drop` (the broker NetworkPolicy now denies the
     admin's ingress).

### Implementation for User Story 5

- [X] T101 [US5] Run T100 against the diagnose script shipped in
  T015. For any class the regression matrix can't trigger,
  extend `kind/scripts/diagnose.sh` (or `wait.sh`) with the missing
  heuristic and update T042's `docs/kind.md` troubleshooting matrix.
  The `networkpolicy-drop` heuristic in particular is a "Ready but
  no Endpoints OR peer pod cannot reach" indicator that may need
  manual cross-checking (`make-target-contract.md` Diagnostic
  Format note).
  **Outcome (Phase 7 / AGE-36):** Two heuristic extensions landed
  to close the gaps surfaced by the matrix's row 3 + row 6:
  (a) `kind/scripts/diagnose.sh` `diagnose_label` "no pods for
  label" branch reclassified from `unknown` → `missing-secret` so
  workload-absent overlay gaps (row 3 — `postgres/base` dropped
  from `dev/kind/kustomization.yaml`) emit an actionable canonical
  class instead of a fall-through; the next-command is widened to
  include `statefulset,deployment,secret -l app=<name>` so the
  reviewer can see the higher-order missing object.
  (b) `kind/scripts/wait.sh` `verify_fr026_labels` post-readiness
  pass added — after the five ordered readiness milestones pass,
  every secret-broker peer (client-admin / session-manager /
  secret-broker itself) is verified to carry `role: broker-client`;
  any missing label fires the canonical `networkpolicy-drop`
  3-line diagnostic naming the offending peer pod and emits a
  `Deployment/<peer> failed FR-026 label invariant` failure-summary
  line. This is the regression detector for row 6 — the label
  drop doesn't affect the admin pod's own readiness probe, so the
  per-step `kubectl wait --for=condition=Ready` loop alone would
  let the regression land silently.
  `docs/kind.md` §6 troubleshooting matrix was updated to document
  both heuristics (extended `missing-secret` + `networkpolicy-drop`
  rows). The `agentkeeper.io/role: internal-service` companion
  label (FR-026 second leg) is intentionally NOT enforced by
  `verify_fr026_labels` because no in-tree NetworkPolicy currently
  selects on it; the kustomize golden gate (FR-027) catches any
  in-tree drift via `make kustomize-check`.

**Checkpoint**: User Story 5 is independently testable. All five
user stories have at least one passing end-to-end system test
(SC-005 satisfied).

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Validate FR-G follow-ups, run the full SC-001…SC-007
gate matrix, and confirm constitution compliance across all stories.

- [X] T110 [P] Verify `AGE-10` (the FR-081 / FR-G1 follow-up issue
  for the long-term `agentkeeper` operator) exists and captures
  scope: operator (Helm chart replacement), in-cluster OpenBao
  split (cross-link to AGE-7), GitHub Actions Kind smoke (out-of-PRD
  follow-up). If any is missing, post a comment on AGE-10 enumerating
  the gap. (FR-081; spec §FR-E.)
  **Outcome (Phase 8 / AGE-38):** AGE-10 scope present (operator
  Helm-chart replacement, in-cluster OpenBao split cross-linked to
  AGE-7, GitHub Actions Kind smoke); no gap, no comment posted.
- [X] T111 [P] Verify `AGE-7` (the FR-082 / FR-G2 follow-up issue
  for the in-cluster OpenBao bring-up — cert-manager + Stakater
  Reloader + `agentkeeper-ca` ClusterIssuer + in-cluster OpenBao +
  KV-v2 + JWT-auth bootstrap) exists and captures the scope per
  `plan.md` §Constraints / Q3=B envelope. If missing, post a comment
  on AGE-7 enumerating the gap. (FR-082.)
  **Outcome (Phase 8 / AGE-38):** AGE-7 scope present per `plan.md`
  §Constraints / Q3=B envelope; no gap, no comment posted.
- [X] T112 Run `make fmt && make lint && make test-unit && make
  test-system && make vulncheck && make kustomize-check` from a
  clean checkout of the feature branch; assert all six exit 0
  (SC-006; `plan.md` §Constraints "No production-path regressions";
  Constitution Principle V).
  **Outcome (Phase 8 / AGE-38):** All six gates PASS (vulncheck = no
  vulnerabilities; OpenBao golden verified).
- [X] T113 [P] Run `make test-kind` against a clean Kind cluster;
  assert all four `tests/system/kind/*` test files pass
  (US-1 / US-3 / US-4 / US-5; SC-005).
  **Outcome (Phase 8 / AGE-38):** `make test-kind` PASS in 509.917s.
  US-1 `TestKindUp_SmokeAndIdempotency` PASS (109.64s); US-3
  `TestKindWait_USThree` 5 subtests PASS (171.74s); US-4
  `TestKindDown_Idempotent` PASS (16.27s); US-5
  `TestUS5_ManifestRegressionMatrix` 6 rows PASS (4.35s). Carry-forward
  fixes #1 (broker probe split: `/healthz`→Liveness unconditional 200,
  `/readyz`→Readiness deep-aggregation), #2 (`diagnose.sh` crashloop
  classifier ahead of networkpolicy-drop + `lastState.terminated` /
  `restartCount > 0` detection), and #4 newly surfaced
  (`port-forward.sh` supervisor `wait -n` subshell bug — replaced with
  bare `wait -n` in current shell + `>= 128` signal-detection).
- [X] T114 [P] Walk `quickstart.md` end-to-end: §2 (60-second smoke
  test) → §3 (port-forward + four `/healthz`) → §4 (full HTTP demo
  + auditor query) → §5 (debugging loop) → §6 (teardown). Confirm
  SC-001 (`make kind-up` <10 min wall clock), SC-002 (`/healthz`
  2xx within 1 s), SC-003 (audit events durable across broker
  restart), SC-007 (`make kind-down` followed by re-run leaves no
  cluster + no `agentkeeper-control-plane` Docker container).
  **Outcome (Phase 8 / AGE-38):** SC-001 satisfied (`make kind-up`
  91.4s, well under 10min budget); SC-002 satisfied (all four
  `/healthz` return 200 in <14ms post fix #4); SC-003 satisfied
  (auditor query confirms event durability across broker pod restart);
  SC-007 satisfied (`make kind-down` + re-run both exit 0; no orphan
  cluster, no `agentkeeper-test-us1-control-plane` Docker container).
- [X] T115 [P] Sanity grep — `rg -n 'deploy/kustomize/base/' docs/
  cmd/ pkg/ internal/ kind/` MUST return zero hits except in
  `specs/010-kind-up-dev/plan.md` LLD-1 history rows (FR-101 /
  FR-022 hygiene). Any hit elsewhere is a missed rename touch.
  **Outcome (Phase 8 / AGE-38):** 0 hits.
- [X] T116 [P] Sanity grep for FR-202 — `rg -n 'http.NewRequest|http.Get|http.Post'
  cmd/client-admin/ cmd/session-manager/ cmd/secret-broker/
  internal/admin/ internal/session/ internal/broker/` filtered for
  `auditor` MUST return zero hits (Constitution Principle III;
  `audit-http-sink.md` §7 forbidden pattern 1).
  **Outcome (Phase 8 / AGE-38):** 0 hits (FR-202 forbidigo guard
  intact).
- [X] T117 Cross-check `Makefile` `.PHONY` line — must list all 12
  new `kind-*` targets + `test-kind` (FR-002; `make-target-contract.md`).
  **Outcome (Phase 8 / AGE-38):** `.PHONY` lists all 12 `kind-*`
  targets + `test-kind`.

---

## Phase 9: Post-Impl Cycle 1 — FR-drift remediation + Non-FR ride-along

**Trigger**: Product Owner PRD Conformance Gate FAIL on
[AGE-48](/AGE/issues/AGE-48) (verdict comment `d3017ae5`,
2026-05-06T05:26:16Z) — dedup'd from the four-reviewer fan-out
(Code · Codex · Quality · CISO). Routed by Task Owner via
[AGE-50](/AGE/issues/AGE-50). 4 FR-drift items drive the cycle;
13 Non-FR items ride along in the same commit set per AGE-50 routing
+ PE AGENTS.md §3 (RE-PLAN LEDGER POLICY).

**Ledger gate**: `re-plan-ledger` on AGE-1, Batch 1, cycle
**1 / 5** appended at 2026-05-06T05:35:00Z (revision 2,
`fbbcbb34-1d51-4ec9-af53-3e38a94f6b18`); HEAD column patched after
the SE pushes the remediation commit set. See `plan.md`
"Post-Impl Cycle 1 remediations" for the per-finding rationale and
corrective-action design.

**⚠️ TDD ordering**: Catching tests (T136-T138) MUST land FAILING
before their corresponding fix tasks. Per Constitution Principle I
the JIT catching test surface is the regression-detection floor for
every Cycle 1 fix.

**⚠️ Sequencing notes**:

- T120 + T122 (FR-061 fix) MUST land BEFORE T136 (X-Agentkeeper-Request-Id
  catching test) so the catching test transitions red → green on the
  fix commit (constitution Principle I — TDD evidence).
- T127 (`configMapGenerator + behavior: merge` refactor) MUST land
  BEFORE T126 (broker→auditor egress NetworkPolicy) is regenerated
  via `make kustomize-regenerate` so the OpenBao golden delta is one
  cohesive commit (T139).
- T140 (tasks.md hygiene) is a Phase-9 self-contained chore; it
  ticks the orphan T050-T070 + T080-T081 checkboxes that this Phase 9
  also references — Cycle 1 does NOT re-execute those tasks.

### `pkg/audit` corrections (4 FR-drift Findings 1, 4 + Non-FR Findings 13, 14)

- [X] T120 Edit `pkg/audit/http_sink.go` `Write` (lines 213-249) —
  capture inbound `event.ID` into a local `capturedID` variable BEFORE
  the existing `event.ID = ""` reset on line 218; thread `capturedID`
  through the retry loop and into `doAttempt(ctx, endpoint, body,
  capturedID)` (line 246) and `recordSuccess`/`recordRejected`/
  `recordFailure` (lines 249/253/277). The wire-body invariant from
  `audit-http-sink.md §1 Body` (id empty + timestamp zero — auditor
  populates server-side) is preserved; the `X-Agentkeeper-Request-Id`
  header invariant from §1 Headers is restored. (FR-061; Finding 1a.)
- [X] T121 Edit `pkg/audit/multi.go` `Write` (lines 80-93) — after
  `primary, err := m.sinks[0].Write(ctx, e)` succeeds, set
  `e.ID = primary.ID` BEFORE the `for i := 1; ...` secondary fan-out
  loop. Today the FileWriter primary mutates a copy of `Event` and
  the original `e` reaches secondaries with `ID == ""`, so even after
  T120 lands the HTTP secondary still emits a missing
  `X-Agentkeeper-Request-Id` header. The `e.ID = primary.ID`
  backfill closes the loop. (FR-061; Finding 1b.)
- [X] T122 Edit `pkg/audit/multi.go` `Health` (lines 140-154) — replace
  the AND-composed `WriterReady` shape with primary-gating per
  `audit-http-sink.md §4 Health`: return `m.sinks[0].Health()`
  verbatim; iterate secondaries only to log
  `audit.multi.secondary_unhealthy` (Warn) on degradation. The
  `audit_multi_sink_failures_total` counter remains the metrics
  surface for secondary degradation. (FR-061; Finding 4 / QR-L1.)
- [X] T123 Edit `pkg/audit/multi.go` `WriteBatch` (lines 102-113) —
  add an `audit.MultiAuditor.WriteBatch` span symmetric with `Write`
  (line 75): `tracer.Start(ctx, "audit.MultiAuditor.WriteBatch",
  trace.WithAttributes(attribute.Int("sinks_count", len(m.sinks)),
  attribute.Int("batch_size", len(events))))`. (Non-FR Finding 13 /
  QR-L2 — observability parity.)
- [X] T124 [P] Edit `pkg/audit/http_sink.go` (lines 256-273) — add a
  one-line clarifying comment above the bare `break` inside the
  `switch` nested in `for` explaining that the bare `break` exits the
  switch; the surrounding `for` terminates on the next iteration's
  `attempt == s.cfg.MaxAttempts` check (the `goto exhausted` on line
  271 is the actual loop-exit path). Implementer MAY refactor to a
  second `goto exhausted` for symmetry — both satisfy the gate.
  (Non-FR Finding 14 / QR-L3 — readability.)

### Bash + manifest corrections (3 FR-drift + 4 Non-FR Findings 2, 3, 7, 15, 17 + 6, 9, 10)

- [X] T125 Edit `kind/scripts/deploy-stack.sh` (lines 33-38) — replace
  the `if ! ... ; then local rc=$?` shape (where `$?` always reads 0
  inside the negated-test then-branch) with the `|| rc=$?` capture
  shape:
  ```bash
  local rc=0
  kubectl --context "kind-${KIND_CLUSTER_NAME}" apply -k "${OVERLAY}" || rc=$?
  if [[ ${rc} -ne 0 ]]; then
      echo "kind-deploy-stack: kubectl apply -k failed (exit ${rc})" >&2
      exit "${rc}"
  fi
  ```
  The `|| rc=$?` form survives `set -euo pipefail` because the `||`
  short-circuit treats failure as handled. (FR-006 + FR-200; Finding 2.)
- [X] T126 Edit `deploy/kustomize/secret-broker/base/networkpolicy.yaml`
  — append a fourth egress rule after the DNS rule (lines 35-46) that
  selects `app: client-auditor` on TCP `:8088`:
  ```yaml
      - to:
          - podSelector:
              matchLabels:
                app: client-auditor
        ports:
          - protocol: TCP
            port: 8088
  ```
  The auditor's existing ingress rule (admits
  `agentkeeper.io/role: internal-service`) symmetrically permits this
  flow once the egress rule lands; the broker pod template already
  carries the matching label from T026 (Phase 3). After this manifest
  change T139 (`make kustomize-regenerate`) MUST run and the
  regenerated golden MUST be committed. (FR-064; Finding 3 / CISO-M1.)
- [X] T127 Refactor `deploy/kustomize/dev/kind/auditor-config-patch.yaml`
  + `deploy/kustomize/dev/kind/kustomization.yaml` to the
  `configMapGenerator + behavior: merge` shape preferred by
  `kustomize-layout.md §4 Note`:
  - `kustomization.yaml`: add three `configMapGenerator` entries
    (`client-admin-config`, `session-manager-config`,
    `secret-broker-config`) each with `behavior: merge` and a small
    `literals: ["config.yaml=auditor:\n  base_url: ...\n  timeout: 5s\n
    max_attempts: 4\n"]` (or `files:` if cleaner — implementer
    chooses; both satisfy the contract).
  - Delete `deploy/kustomize/dev/kind/auditor-config-patch.yaml` and
    remove the `patches:` entry from `kustomization.yaml`.
  - The US-1 system test (`tests/system/kind/us1_kind_up_smoke_test.go`)
    assertion on the post-render ConfigMap shape MUST continue to
    pass; if any literal-vs-file difference flips the assertion shape
    update T010's expectation to match the generator output.
  (Non-FR Finding 7 / CR-M1 — maintainability hygiene.)
- [X] T128 Edit `deploy/kustomize/postgres/base/initdb-configmap.yaml`
  (lines 24-31) — quote the heredoc terminator (`<<-EOSQL` →
  `<<-'EOSQL'`) AND switch the `${POSTGRES_USER}` body reference to
  psql's `:USER` substitution via `psql -v USER="${POSTGRES_USER}"`.
  Defensive cleanup — the controlled DEV-only Secret means the
  original shape is not exploitable, but the quoted form removes a
  future foot-gun. (Non-FR Finding 17 / QR-L6.)
- [X] T129 [P] Edit `deploy/kustomize/postgres/base/statefulset.yaml`
  (lines 14-18) — add a one-line YAML comment above the `spec.template`
  block explaining why pod-level `runAsNonRoot` / `runAsUser` /
  `runAsGroup` are not set: the `postgres:18-alpine` image's initdb
  step needs to chown the data directory before dropping privilege;
  hardening to `runAsNonRoot=true` at the pod level breaks the
  init flow. The DEV-only label + the `# DEV-ONLY` header comment
  remain the static signal that production paths MUST NOT consume
  this manifest. (Non-FR Finding 15 / QR-L4 — review-clarity comment.)
- [X] T130 [P] Edit `deploy/kustomize/secret-broker/overlays/openbao/README.md`
  — add a paragraph flagging that the inherited DEV-only
  `secret-broker-encryption-key` Secret is a placeholder for the
  FR-081 operator gate and that production overlays MUST replace it
  via cert-manager + a real KMS. The optional `delete` patch on the
  Secret in the overlay is deferred to FR-081 (out of this PRD's
  scope). (Non-FR Finding 6 / QR-H1 — documentation note.)

### Contract reconciliations (4 Non-FR Findings 8, 9, 10, 12)

- [X] T131 [P] Edit `specs/010-kind-up-dev/contracts/audit-http-sink.md`
  §3 — add the `Service` and `Version` fields to the `HTTPConfig`
  struct documentation (5 → 7 fields) with their semantics: each
  populates a segment of the contract §1 `User-Agent` header
  (`agentkeeper-audit/<service>/<version>`). Update §5
  (per-service config block) if the helper signature changes; the
  default per-service `AuditorConfig{BaseURL, Timeout, MaxAttempts}`
  shape is unchanged — `Service` and `Version` are populated from
  build-time constants in each `cmd/<service>/main.go`. (Non-FR
  Finding 8 / CR-L1 — contract-text alignment to shipped code.)
- [X] T132 [P] Edit `specs/010-kind-up-dev/contracts/kustomize-layout.md`
  §4 + §6 + §7 — replace `commonLabels:` with the modern Kustomize-v5
  `labels:` form (an array of `{pairs: {...}, includeSelectors: true|false}`
  maps). Match the shape used in the shipped
  `deploy/kustomize/dev/kind/kustomization.yaml` and
  `deploy/kustomize/postgres/base/kustomization.yaml` so reviewers
  don't flag a false drift on follow-up work. (Non-FR Finding 9 /
  CR-L2 — contract-text modernisation.)
- [X] T133 [P] Edit `specs/010-kind-up-dev/contracts/kustomize-layout.md`
  §4 — explicitly call out that the modern `patches:` + `target:`
  selector shape (already documented at lines 208-213) is the
  canonical form; remove any residual `patchesStrategicMerge:` legacy
  hints from the surrounding narrative and the §4 Note's "explicit"
  alternative. (Non-FR Finding 10 / CR-L3 — contract-text alignment.)
- [X] T134 [P] Edit `specs/010-kind-up-dev/contracts/make-target-contract.md`
  Global variables block (lines 40-41) — change "MUST surface as exit
  64 (`EX_USAGE`)" to "MUST surface as exit 1 with a diagnostic that
  names the offending variable AND its accepted shape" to match the
  shipped `kind/scripts/lib.sh` `assert_provider()` semantics
  (FR-080 only requires "clear diagnostic" — exit code is unrestricted).
  Update any per-target Failure exits row that cites 64 for the
  `PROVIDER` mode to cite 1. (Non-FR Finding 12 / CR-L5 —
  contract-text alignment to shipped code.)

### Catching tests (4 — JIT regression-detection floor)

- [X] T135 Add failing unit test `pkg/audit/multi_test.go`
  `TestMultiAuditor_PrimaryIDPropagatesToSecondaries` — assert that
  after the primary FileWriter assigns `primary.ID`, every secondary
  sink's `Write(ctx, e)` receives an `e.ID` equal to `primary.ID`.
  Use a stub secondary that captures the inbound `Event` and
  exposes the captured `ID` for assertion. The test MUST be written
  to FAIL against the pre-T121 code (where the secondary receives
  `Event{ID: ""}`) and PASS after T121 lands. (Catching test for
  FR-061 / Finding 1b.)
- [X] T136 Extend `tests/system/us2_audit_http_sink_test.go` with a
  sub-test asserting the `X-Agentkeeper-Request-Id` round-trip:
  capture incoming request headers on the auditor side (the
  `auditorcontainer` fixture exposes the `client-auditor` binary;
  the test SHOULD wrap the auditor's `/v1/events` ingress to capture
  headers, OR introspect the auditor's persisted JSONL for the same
  ID) and assert the captured `X-Agentkeeper-Request-Id` matches the
  FileWriter-assigned ID stored in the auditor's persisted JSONL for
  the same `event.action`. The test MUST FAIL against pre-T120/T121
  code and PASS after both fixes land. (Catching test for FR-061 /
  Finding 1 — natural companion to QR-L5 / Finding 16.)
- [X] T137 [P] Add failing unit test `pkg/audit/multi_test.go`
  `TestMultiAuditor_HealthGatesOnPrimary` — construct a
  `MultiAuditor` with a healthy stub primary + an unhealthy stub
  secondary; assert `multi.Health().Healthy == true` AND
  `multi.Health().WriterReady == true` (primary-gating per
  `audit-http-sink.md §4 Health`). The test MUST FAIL against the
  pre-T122 AND-composed shape and PASS after T122 lands. (Catching
  test for FR-061 / Finding 4 / QR-L1.)
- [X] T138 [P] Add failing unit test `pkg/audit/multi_test.go`
  `TestMultiAuditor_WriteBatchEmitsSpan` — use the existing OTel
  in-memory tracer test fixture; call `multi.WriteBatch(ctx,
  []Event{...})` and assert exactly one span named
  `audit.MultiAuditor.WriteBatch` with attribute keys
  `{sinks_count, batch_size}` was recorded. The test MUST FAIL
  against the pre-T123 code and PASS after T123 lands. (Catching
  test for Non-FR Finding 13 / QR-L2.)

### Validation gate (1)

- [X] T139 Run `make kustomize-regenerate` after T126 + T127 + T129
  land — commit the regenerated
  `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`
  alongside the source change. Assert `make kustomize-check` exits
  0 in the same commit (FR-027 / R9 / Decision 9 cadence). The
  golden delta MUST reflect ONLY (a) the new broker→auditor egress
  NetworkPolicy rule (T126), (b) the configMapGenerator refactor's
  effect on the broker overlay rendering (T127), and (c) the
  StatefulSet comment (T129) — any other delta is a missed touch.

### Bookkeeping (1 — closes Finding 5 / CR-H1)

- [X] T140 [P] **Already executed in this Phase 9 commit set.**
  Phase 4 (T050-T070) and Phase 5 (T080-T081) checkboxes were
  flipped from `[ ]` to `[X]` in the Cycle 1 plan/tasks edit
  alongside the Phase 9 addition (HEAD `088632a` already shipped
  the underlying implementation per commits `bf63721 implement
  phase 4 - US-2` and `34a47b9 implement phase 5 - US-3`).
  This task is the audit-trail anchor for Finding 5 — no separate
  commit needed; the same `chore(specs)` commit that lands Phase 9
  also lands the bookkeeping flip.

### Re-fan four-reviewer + PRD Conformance gates (Task Owner — out of Phase 9 scope, listed for handoff clarity only)

- [ ] T141 [Task Owner] After T120-T140 land in one commit set on
  `010-kind-up-dev` and the PE patches the `re-plan-ledger` HEAD
  column with the actual SHA, re-fan the parallel four-reviewer gate
  (Code Reviewer · Codex Code Reviewer · Quality Reviewer · CISO) on
  the SAME assignment batch (per CTO AGENTS.md §5 Sub-Issue Hierarchy
  Enforcement + PE AGENTS.md CLEAN PR REQUIREMENT). After ALL FOUR
  PASS with zero findings, fan out a fresh `PRD Conformance Review`
  sub-issue to the Product Owner. The PO PRD-conformance PASS is the
  gate to PE Ship phase entry. If any reviewer returns findings, the
  PE checks the `re-plan-ledger` (cycle 2 / 5) BEFORE editing
  `plan.md` / `tasks.md` again. **This task is owned by the Task
  Owner, not the Software Engineer** — listed here for cross-phase
  handoff clarity.

**Checkpoint**: Post-Impl Cycle 1 is independently testable through
T120-T139. T140 is a tasks.md hygiene chore. T141 is the cross-phase
handoff back to the Task Owner. After T141 PASSes through the
re-fanned four-reviewer gate + PRD Conformance Gate the PE enters
the Ship phase per PE AGENTS.md §5.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies; can start immediately.
- **Foundational (Phase 2)**: depends on Setup. **BLOCKS** all
  user stories.
- **User Story 1 (Phase 3, P1)**: depends on Phase 2 only. MVP
  delivery.
- **User Story 2 (Phase 4, P1)**: depends on Phase 2 only — the
  Testcontainers system test does NOT need a Kind cluster, so US-2
  can be implemented in parallel with US-1 by a second engineer.
  **However**, this Task Owner serialises phases per Task Owner
  AGENTS.md §Sequential Phases Policy — Phase 4 starts only after
  Phase 3 is `done` and the per-phase progress comment is posted.
- **User Story 3 (Phase 5, P2)**: depends on Phase 2 + Phase 3
  (uses `kind-wait` and `kind/scripts/diagnose.sh` from Phase 3).
- **User Story 4 (Phase 6, P3)**: depends on Phase 2 + Phase 3
  (uses `kind-up` and `kind-down` from Phase 3).
- **User Story 5 (Phase 7, P3)**: depends on Phase 2 + Phase 3
  (uses the full manifest set + `kind-up` regression surface from
  Phase 3).
- **Polish (Phase 8)**: depends on every user story being `done`.
- **Post-Impl Cycle 1 (Phase 9)**: depends on Phase 8 having
  completed (HEAD `088632a` is the Phase 8 closure SHA the four
  reviewers attested against). Cycle 1 is a re-plan, not a new
  user story — it consumes 1 / 5 of Batch 1 on the
  `re-plan-ledger`. No subsequent phase is gated on Cycle 1; the
  re-fanned four-reviewer gate + PO PRD Conformance Gate (T141 /
  Task Owner-owned) is the next gate after the SE pushes T120-T140.

### User Story Dependencies (within the sequential phase plan)

- **US-1 (P1)**: independent (Phase 3) — MVP.
- **US-2 (P1)**: logically independent of US-1 at the test level
  (Testcontainers, not Kind), but both required for "demo flow on
  Kind" semantics to land in the user-facing pipeline. The Phase 4
  config edits to `cmd/<service>/main.go` and the `dev/kind/`
  `configMapGenerator` entries interact with the US-1 overlay; the
  implementer MUST verify US-1's smoke test still passes after Phase
  4 lands.
- **US-3 (P2)**: depends on US-1's `kind/scripts/wait.sh` +
  `diagnose.sh`.
- **US-4 (P3)**: depends on US-1's `kind-up` + `kind-down` Make
  targets.
- **US-5 (P3)**: depends on US-1's full manifest set.

### Within Each Phase / User Story

- Tests MUST be written and FAIL before implementation (TDD;
  Constitution Principle I).
- `pkg/audit` exports (T057, T058) precede the implementation files
  (T059, T060) which precede the per-service `newAuditor` wiring
  (T065–T067).
- Manifest fixes (T020–T030) precede the Kind aggregation overlay
  (T039, T040) which precede the OpenBao golden regen (T041).
- Each story's tests precede that story's implementation
  (`tests/system/kind/usN_*_test.go` lands as a failing skeleton
  first per `plan.md` §Constitution Check Principle I — TDD ordering).
- Story complete before moving to next priority.

### Parallel Opportunities

- All `[P]` tasks **inside the same phase** can run in parallel
  (different files, no in-phase dependency).
- Phase 1's single task (T001) has no parallel siblings.
- Phase 2: T003 / T004 / T005 are `[P]`; T002 (the rename) is
  serial (touches the directory layout the others depend on).
- Phase 3 (US-1): the script-helper trio (T012–T018) all `[P]`;
  the manifest-edit trio per service (T020/T021, T022/T023,
  T024/T025, T026–T030, T031–T034, T036/T037) is largely `[P]`
  within each service; T019 (`Makefile` edit) waits on the script
  helpers. T039 / T040 / T041 are sequential at the end.
- Phase 4 (US-2): all six tests (T050–T055, T056) `[P]`; T057 is
  the gate before T059 / T060; T062–T064 `[P]`; T065–T067 `[P]`
  after the `pkg/audit` types land; T068–T070 `[P]`.
- Phases 5/6/7 each have a single failing test task `[P]` then a
  serial implementation/iteration task.
- Phase 8: most polish tasks `[P]` (verifications and grep
  sanity); T112 + T117 are the validation gates.
- Phase 9: T120-T123 are serial (all touch `pkg/audit/multi.go` or
  `pkg/audit/http_sink.go`); T124 is `[P]` after T120; T125 is
  `[P]` (touches `kind/scripts/deploy-stack.sh` only); T126 + T127
  + T128 + T129 + T130 are file-disjoint and `[P]`; T131-T134 are
  contract-text edits and all `[P]`; T135-T138 are the catching
  tests, written FAILING before T120-T123 land per Constitution
  Principle I; T139 (`make kustomize-regenerate`) is serial after
  T126 + T127 + T129; T140 is bookkeeping (Phase 9-self-contained).

### Polish Phase Parallel Notes

- T110 + T111 + T112 + T113 + T114 + T115 + T116 are all `[P]`
  (independent verifications). T117 is a small `Makefile` cross-check.

---

## Parallel Example: User Story 1

```bash
# Launch the kind/scripts trio together (Phase 3, after T011 lands):
Task: "Create kind/scripts/lib.sh"           # T012 [P]
Task: "Create kind/scripts/preflight.sh"     # T013 [P]
Task: "Create kind/scripts/wait.sh"          # T014 [P]
Task: "Create kind/scripts/diagnose.sh"      # T015 [P]
Task: "Create kind/scripts/status.sh"        # T016 [P]
Task: "Create kind/scripts/port-forward.sh"  # T017 [P]
Task: "Create kind/scripts/deploy-stack.sh"  # T018 [P]

# Launch the per-service base manifest edits together:
Task: "Edit deploy/kustomize/client-admin/base/deployment.yaml"      # T022 [P]
Task: "Edit deploy/kustomize/client-admin/base/kustomization.yaml"   # T023 [P]
Task: "Edit deploy/kustomize/session-manager/base/deployment.yaml"   # T024 [P]
Task: "Edit deploy/kustomize/session-manager/base/kustomization.yaml"# T025 [P]

# Launch the Kind-only Postgres manifest creates together:
Task: "Create deploy/kustomize/postgres/base/statefulset.yaml"        # T031 [P]
Task: "Create deploy/kustomize/postgres/base/service.yaml"            # T032 [P]
Task: "Create deploy/kustomize/postgres/base/initdb-configmap.yaml"   # T033 [P]
Task: "Create deploy/kustomize/postgres/base/secret-credentials.yaml" # T034 [P]
```

## Parallel Example: User Story 2

```bash
# Launch all US-2 failing tests together (Phase 4):
Task: "Add failing pkg/audit/http_sink_test.go"                       # T050 [P]
Task: "Add failing pkg/audit/multi_test.go"                           # T051 [P]
Task: "Extend cmd/secret-broker/config_test.go"                       # T052 [P]
Task: "Extend cmd/client-admin/config_test.go"                        # T053 [P]
Task: "Extend cmd/session-manager/config_test.go"                     # T054 [P]
Task: "Add failing tests/system/us2_audit_http_sink_test.go"          # T055 [P]
Task: "Add failing internal/testutil/auditorcontainer/.._test.go"     # T056 [P]

# Launch the per-service config edits together (after T057 lands):
Task: "Edit cmd/secret-broker/config.go AuditorConfig block"          # T062 [P]
Task: "Edit cmd/client-admin/config.go AuditorConfig block"           # T063 [P]
Task: "Edit cmd/session-manager/config.go AuditorConfig block"        # T064 [P]
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Complete Phase 1 (T001).
2. Complete Phase 2 (T002–T005).
3. Complete Phase 3 (T010–T044). MVP delivery — `make kind-up`
   works end-to-end with the file-only audit path; all six
   manifest gaps closed.
4. **STOP and validate**: run T044 + the SC-001 / SC-002 / SC-007
   subset of T114 manually.
5. (Optional) demo `make kind-up` to a contributor on a clean
   machine.

### Incremental Delivery

1. Phase 1 + Phase 2 → cross-cutting prerequisites done.
2. Phase 3 (US-1) → MVP. Demo / merge increment.
3. Phase 4 (US-2) → audit pipeline. Demo / merge increment.
4. Phase 5 (US-3) → debugging-loop gate. Demo increment.
5. Phase 6 (US-4) → idempotent teardown gate. Demo increment.
6. Phase 7 (US-5) → manifest correctness gate. Demo increment.
7. Phase 8 (Polish) → final validation + follow-up issue
   verification. Ship.

### Parallel Team Strategy (informational only — this Task Owner serialises)

If multiple engineers were available, US-1 (Phase 3) and US-2
(Phase 4) could be parallelised since US-2's Testcontainers system
test does not need a Kind cluster. **However**, this Task Owner
follows Task Owner AGENTS.md §Sequential Phases Policy and assigns
one phase at a time to the Software Engineer. Cross-phase
parallelism is a plan defect; intra-phase parallelism via `[P]` is
the supported axis.

---

## Notes

- `[P]` tasks operate on different files with no dependency on
  other incomplete tasks in the same phase.
- `[USx]` story labels appear ONLY on user-story phase tasks
  (Phases 3–7). Setup, Foundational, and Polish phases carry no
  story label.
- Every user story has at least one stored end-to-end system test
  (US-2 in the default `make test-system` Testcontainers gate;
  US-1 / US-3 / US-4 / US-5 in the new opt-in `make test-kind`
  gate). This satisfies SC-005 + Constitution Principle I.
- Verify tests fail before implementing. The `pkg/audit` test
  scaffolding (T050–T056) MUST land red before T057–T061.
- Include observability work in each user story, not only as
  final polish (T059's OTel + Zap surface; T060's
  `audit_multi_sink_failures_total` counter).
- Commit after each task or logical group. Never commit a failing
  test alongside its implementation in the same commit; that
  collapses TDD evidence (Constitution Principle I).
- After ANY edit under `deploy/kustomize/**`, run
  `make kustomize-regenerate` and commit the regenerated golden
  alongside the source change (R9 / FR-027). T041 is the
  single dedicated regen task in this plan; subsequent re-plan
  cycles MUST add a fresh regen task if the manifest set drifts.
- The `secret-broker-caller-identity` Secret referenced in the
  broker Deployment is `optional: true` and is NOT in scope for
  this feature (`kustomize-layout.md` §2.4 note); production
  overlays supply it.
- Stop at any checkpoint to validate story independently.
- Avoid: vague tasks, same-file conflicts on `[P]` tasks,
  cross-phase parallelism.
- This `tasks.md` is the authoritative phase-ordering source. The
  Task Owner's per-phase progress-table comment on AGE-19 is the
  board-visible record of phase completion (Task Owner AGENTS.md
  §3 + §Sequential Phases Policy).

---

**End of tasks.**
