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
  - `test-kind: $(TOOL_SENTINEL); $(GO) test $(GOFLAGS) -count=1 -tags=kind -timeout=20m ./tests/system/kind/...`
    (R8 / Decision 8).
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

- [ ] T050 [P] [US2] Add failing unit tests in `pkg/audit/http_sink_test.go`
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
- [ ] T051 [P] [US2] Add failing unit tests in `pkg/audit/multi_test.go`
  covering: `TestMultiAuditor_PrimaryFailurePropagates`,
  `TestMultiAuditor_SecondaryFailureSwallowed`,
  `TestMultiAuditor_FirstSinkMustBeFile_Init`,
  `TestMultiAuditor_CloseLIFO`,
  `TestMultiAuditor_HealthIsLogicalAnd`
  (`audit-http-sink.md` §4 + §8; `data-model.md` Cross-Entity
  Invariant 3).
- [ ] T052 [P] [US2] Extend `cmd/secret-broker/config_test.go` with
  failing cases asserting (a) default `auditor.base_url == ""`
  preserves file-only mode, (b) `auditor.timeout` defaults to `5s`,
  (c) `auditor.max_attempts` defaults to `4`, (d) env vars
  `AGENTKEEPER_AUDITOR_BASE_URL` / `_TIMEOUT` / `_MAX_ATTEMPTS`
  override yaml values via the existing `SetEnvKeyReplacer` pattern
  (`audit-http-sink.md` §5).
- [ ] T053 [P] [US2] Extend `cmd/client-admin/config_test.go` —
  identical assertions for the `client-admin` config surface.
- [ ] T054 [P] [US2] Extend `cmd/session-manager/config_test.go` —
  identical assertions for the `session-manager` config surface.
- [ ] T055 [P] [US2] Add failing system test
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
- [ ] T056 [P] [US2] Add failing sanity test
  `internal/testutil/auditorcontainer/auditorcontainer_test.go` —
  `Start(ctx)` returns a healthy container; `HostPort()` is reachable;
  `Close()` is clean. Mirrors the shape of
  `internal/testutil/pgcontainer/pgcontainer_test.go`.

### Implementation for User Story 2

#### `pkg/audit` extensions

- [ ] T057 [US2] Edit `pkg/audit/auditor.go` — add (per
  `audit-http-sink.md` §3): the `HTTPConfig` struct (fields
  `BaseURL`, `Timeout time.Duration`, `MaxAttempts int`,
  `Backoffs []time.Duration`, `HTTPClient *http.Client`) with
  mapstructure tags; the exported constructors
  `NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error)`
  and
  `NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error)`.
  The existing `Auditor` interface and existing exports MUST remain
  unchanged.
- [ ] T058 [P] [US2] Edit `pkg/audit/errors.go` — add the sentinel
  errors `ErrAuditorRejected = errors.New("auditor rejected event (4xx)")`
  and `ErrEmissionFailed = errors.New("audit HTTP emission failed after retries")`
  (`audit-http-sink.md` §3).
- [ ] T059 [US2] Implement `pkg/audit/http_sink.go` — the `HTTPSink`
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
- [ ] T060 [US2] Implement `pkg/audit/multi.go` — the `MultiAuditor`
  struct (sinks ordered, file at index 0; primary err propagates;
  index ≥ 1 errors are logged via `audit.multi.sink_failure` Warn +
  counted via `audit_multi_sink_failures_total{sink_index, error_kind}`
  but swallowed); `WriteBatch` per-sink delegation; `Close` LIFO
  with first-error-wins; `Health` as logical-AND of primary +
  best-effort secondary (`audit-http-sink.md` §4 + §6;
  `data-model.md` Cross-Entity Invariant 3).
- [ ] T061 [US2] Implement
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

- [ ] T062 [P] [US2] Edit `cmd/secret-broker/config.go` — add the
  `AuditorConfig{BaseURL, Timeout, MaxAttempts}` block to
  `AppConfig` with mapstructure tags, viper defaults
  (`v.SetDefault("auditor.base_url", "")`, `"auditor.timeout", "5s"`,
  `"auditor.max_attempts", 4`), and env-var bindings
  (`AGENTKEEPER_AUDITOR_BASE_URL` / `_TIMEOUT` / `_MAX_ATTEMPTS` via
  the existing `SetEnvKeyReplacer(".", "_")` convention)
  (`audit-http-sink.md` §5).
- [ ] T063 [P] [US2] Edit `cmd/client-admin/config.go` — same
  `AuditorConfig` block.
- [ ] T064 [P] [US2] Edit `cmd/session-manager/config.go` — same
  `AuditorConfig` block.
- [ ] T065 [P] [US2] Edit `cmd/secret-broker/main.go` — extract a
  private `newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error)`
  helper that builds `audit.NewFileAuditor(cfg.Audit.Config, logger)`,
  returns it alone when `cfg.Auditor.BaseURL == ""`, and otherwise
  wraps `[file, http]` in `audit.NewMultiAuditor` with `http`
  constructed from `audit.NewHTTPAuditor(audit.HTTPConfig{...})`
  (`audit-http-sink.md` §5 verbatim). On `NewHTTPAuditor` error,
  `Close` the file sink before returning the error.
- [ ] T066 [P] [US2] Edit `cmd/client-admin/main.go` — identical
  `newAuditor` helper.
- [ ] T067 [P] [US2] Edit `cmd/session-manager/main.go` — identical
  `newAuditor` helper.

#### Docker-compose / yaml config drift (FR-061 docs hygiene)

- [ ] T068 [P] [US2] Edit `deploy/client-admin-config.yaml` — add a
  commented `auditor:` block (default OFF for the existing
  docker-compose path) so contributors discover the knob without
  having to read the contract.
- [ ] T069 [P] [US2] Edit `deploy/session-manager-config.yaml` — same.
- [ ] T070 [P] [US2] Edit `deploy/config.yaml` (broker) — same.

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

- [ ] T080 [P] [US3] Add failing system test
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

- [ ] T081 [US3] Run T080 against the wait + diagnose scripts shipped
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

### User Story Dependencies (within the sequential phase plan)

- **US-1 (P1)**: independent (Phase 3) — MVP.
- **US-2 (P1)**: logically independent of US-1 at the test level
  (Testcontainers, not Kind), but both required for "demo flow on
  Kind" semantics to land in the user-facing pipeline. The Phase 4
  config edits to `cmd/<service>/main.go` and the
  `dev/kind/auditor-config-patch.yaml` interact with the US-1
  overlay; the implementer MUST verify US-1's smoke test still
  passes after Phase 4 lands.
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
