# Tasks: Operator Dashboard — Kubernetes Deployment (nginx + BFF) + NetworkPolicy

**Input**: Design documents from `specs/029-dashboard-kustomize-overlay/`
**Prerequisites**: `plan.md` (Technical Context, Project Structure, Constitution Check),
`spec.md` (User Stories US1–US5, FR-001–FR-014, SC-001–SC-006), `research.md` (D1–D10),
`data-model.md` (7 resource entities + label/selector contract), `contracts/configmap.md`
(BFF config keys + `DASHBOARD_API_URL`), `quickstart.md` (Scenarios A–F),
`.specify/memory/constitution.md`

**Tests**: REQUIRED per Constitution Principle I ("every user story MUST also have at
least one system test that exercises the story end-to-end") and per `plan.md`'s Testing
section: `kustomize build` structural assertions (no cluster, `//go:build system`, land in
the default `make test-system` gate) for the build-time properties, plus
`//go:build kind` system tests (opt-in `make test-kind` gate) for the runtime properties
that need a live cluster. This is a documented Testcontainers-substitution, not a gap:
`specs/010-kind-up-dev/tasks.md` (Constitution Principle I row) established the same
pattern in this repo for US-1/US-3/US-4/US-5 — a stored host-Kind Go test substitutes for
Testcontainers when the property under test is Kubernetes-native and cannot be modeled by
a single-container Docker fixture. US1–US4 here qualify for the identical substitution:
NetworkPolicy allow/deny enforcement (US3), Ingress/Service routing (US1/US2), and
Deployment rollout-readiness (US1) are scheduler/CNI-level properties that only a real
(or Kind) cluster can exercise. Each user story below owns its **own** test file(s) — no
story appends to another story's test file — so stories stay independently
addable/removable.

**Organization**: Tasks are grouped by user story (P1 → P1 → P2 → P2 → P3, per spec.md
priorities) so each phase is an independently testable increment. This is a
deployment-topology feature (Kubernetes manifests, not application code): the full,
already-researched-and-decided manifest set ships in **US1** (Phase 3) because US1's own
"kustomize build renders every declared resource" test requires all 7 resources to exist
simultaneously; US2–US4 then each add a **dedicated** test proving a distinct property of
that already-shipped manifest set (entrypoint wiring, NetworkPolicy enforcement,
ConfigMap-driven retarget) plus a small "verify-and-fix" task if the test surfaces a gap.
US5 is the only story that ships new, unique resources (the example overlay).

## Format: `- [ ] [TaskID] [P?] [Story?] Description with file path`

- **[P]**: parallelizable — different files, no dependency on incomplete tasks in the same
  phase
- **[USx]**: REQUIRED for user-story phase tasks; Setup/Foundational/Polish phases carry no
  story label
- Every task names a concrete file path (or, for verification tasks, the exact command and
  the paths it inspects)
- File **moves** (`git mv`) and the final **removal** (`git rm -r`) of the superseded
  `deploy/kustomize/dashboard-api/base/` are called out explicitly with concrete
  source → destination paths per FR-014 — this is not folded into a vague "create the
  overlay" task

## Path Conventions

Multi-service Go monorepo; paths are repository-root-relative:

- New kustomize base: `deploy/kustomize/dashboard/base/`
- New example overlay: `deploy/kustomize/dashboard/overlays/example/`
- Superseded base being reconciled away: `deploy/kustomize/dashboard-api/base/`
  (`deployment.yaml`, `service.yaml`, `configmap.yaml`, `networkpolicy.yaml`,
  `kustomization.yaml`)
- Structural (no-cluster) system tests: `tests/system/us{1,2,3,4,5}_dashboard_*_test.go`
  (`//go:build system`, default `make test-system` gate) — reuse the existing
  `kustomizeBuild` / `repoRoot` / `findResource` helpers already defined in
  `tests/system/us8_broker_deploy_test.go` (same `system` package); do **not** redeclare
  them
- Runtime (cluster) system tests: `tests/system/kind/us{1,2,3,4}_dashboard_*_test.go`
  (`//go:build kind`, opt-in `make test-kind` gate)
- Non-kustomize hygiene fix: `deploy/dashboard-api-config.yaml` (standalone example config
  referenced by `docs/development.md`, outside `deploy/kustomize/`)

---

## Phase 1: Setup

**Purpose**: Establish the target directory layout (D1) before any manifest lands.

- [X] T001 [P] Create the scaffold directories `deploy/kustomize/dashboard/base/` and
  `deploy/kustomize/dashboard/overlays/example/` (empty; FR-001; research.md D1). No files
  yet — concrete manifests land in Phase 3 / Phase 7.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Note on scope**: Unlike the template's usual "Foundational blocks all user stories"
semantics, this phase's single task (T002) gates **only** T012 (Phase 3's
`dashboard-api/base` directory removal) — it does not block the rest of Phase 3 or any of
Phases 4–7. This is a deliberate, documented deviation (see Dependencies & Execution Order
below for the full breakdown), not an oversight.

**Purpose**: Gate the safety of the FR-014 reconciliation before any move/removal task in
Phase 3 executes.

**⚠️ CRITICAL**: T002 MUST complete (and its zero-hit result confirmed) before T012
(directory removal) runs in Phase 3.

- [X] T002 Run `rg -n "kustomize/dashboard-api" deploy/ Makefile docs/ tests/` from the
  repo root and confirm the **only** hits are files physically inside
  `deploy/kustomize/dashboard-api/base/` itself (i.e., zero hits in `dev/kind/`, any
  overlay, any `tests/system/kind` fixture, or the `Makefile`). This re-confirms
  research.md D1's "Safety verified" claim on the current tree before T012 deletes the
  directory. Record the command output in the commit message for T012.

**Checkpoint**: Removal of `deploy/kustomize/dashboard-api/base/` is confirmed safe;
Phase 3 may proceed.

---

## Phase 3: User Story 1 — Platform engineer deploys the dashboard to a namespace (Priority: P1) 🎯 MVP

**Goal**: `deploy/kustomize/dashboard/base/` ships all 7 resources (2 Deployments, 2
Services, ConfigMap, NetworkPolicy, Ingress), `kustomize build` renders cleanly with no
resource-list drift, and — on a cluster that already has the three backend services —
both dashboard containers reach Ready with one replica each. The pre-existing
`deploy/kustomize/dashboard-api/base/` is folded in and removed (FR-014).

**Independent Test**: `kustomize build deploy/kustomize/dashboard/base` exits 0 and emits
exactly the 7 expected resources with no drift; applied into a namespace with the backend
services present, `dashboard-web` and `dashboard-api` Deployments both report
`readyReplicas=1`.

### Tests for User Story 1 ⚠️

> **Write these tests FIRST; confirm they FAIL (directory doesn't exist yet) before any
> implementation task below.**

- [X] T003 [P] [US1] Add failing structural test `tests/system/us1_dashboard_deploy_test.go`
  (`//go:build system`, reuse `kustomizeBuild`/`repoRoot`/`findResource` from
  `tests/system/us8_broker_deploy_test.go` — do not redefine them) with functions:
  - `TestDashboardUS1_KustomizeRendersAllResources` — `kustomize build
    deploy/kustomize/dashboard/base` exits 0; exactly 7 documents render; kinds present:
    `Deployment`×2 (`dashboard-web`, `dashboard-api`), `Service`×2 (`dashboard-web`,
    `dashboard-api`), `ConfigMap` (`dashboard-api-config`), `NetworkPolicy`
    (`dashboard-api`), `Ingress` (`dashboard`) — no missing, no extra (FR-001/FR-002;
    SC-001); additionally assert **no** rendered resource is named `client-admin`,
    `session-manager`, `client-auditor`, `secret-broker`, or `postgres` (or carries a
    `postgres`-prefixed name), proving the base does not bundle the backend
    services/secret provider/Postgres it is explicitly scoped to exclude (FR-013).
  - `TestDashboardUS1_DeploymentsAreSingleReplicaAndNamespaced` — both Deployments have
    `spec.replicas == 1` and `metadata.namespace == "agentkeeper"` (FR-003; assumption
    "Namespace convention").
  - `TestDashboardUS1_PodLabelsMatchPolicySelectors` — `dashboard-web`'s pod template
    carries `app: dashboard-web`; `dashboard-api`'s pod template carries `app:
    dashboard-api`, `role: dashboard-bff`, `agentkeeper.io/role: internal-service`
    (FR-008; data-model.md label contract).
  - `TestDashboardUS1_ContainerSecurityContexts` — mirroring
    `TestUS8_DeploymentSecuritySettings` in `tests/system/us8_broker_deploy_test.go`:
    `dashboard-web`'s container `securityContext` has `runAsNonRoot: true`,
    `allowPrivilegeEscalation: false`, `capabilities.drop` containing `ALL`, and
    `readOnlyRootFilesystem: false`; `dashboard-api`'s container `securityContext` has
    `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem:
    true`, `capabilities.drop` containing `ALL`, and its pod-level `securityContext` has
    `runAsUser`/`runAsGroup`/`fsGroup` all `65534` (data-model.md "D6" security-context
    values).
  - `TestDashboardUS1_KustomizationListsEveryOnDiskFile` — `os.ReadDir` the base
    directory, exclude `kustomization.yaml`, parse the `resources:` array out of
    `kustomization.yaml`, and assert the two file-name sets are exactly equal (FR-002 /
    spec Edge Case "Kustomize resource-list drift MUST cause build/verification to fail
    loudly").

### Implementation for User Story 1

- [X] T004 [US1] Create `deploy/kustomize/dashboard/base/kustomization.yaml` —
  `namespace: agentkeeper`; `resources:` listing exactly `deployment-web.yaml`,
  `deployment-api.yaml`, `service-web.yaml`, `service-api.yaml`, `configmap.yaml`,
  `networkpolicy.yaml`, `ingress.yaml` (FR-002/FR-014; data-model.md "Kustomization"
  entity). Keep this list in sync as T005–T011 land their files.
- [X] T005 [P] [US1] Create **new** file `deploy/kustomize/dashboard/base/deployment-web.yaml`
  — nginx `Deployment/dashboard-web` per data-model.md: `replicas: 1`; pod labels
  `app: dashboard-web`; container `dashboard-web`, `image: dashboard-web:latest`,
  `imagePullPolicy: IfNotPresent`, `containerPort: 8080` (name `http`); env
  `DASHBOARD_API_URL=http://dashboard-api:8084` (D4); `securityContext`:
  `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: [ALL]`,
  `readOnlyRootFilesystem: false` (D6); liveness/readiness `httpGet` on `/` port `http`.
- [X] T006 [US1] **Move** `deploy/kustomize/dashboard-api/base/deployment.yaml` →
  `deploy/kustomize/dashboard/base/deployment-api.yaml` via `git mv` (content already
  matches the data-model.md `dashboard-api` Deployment entity verbatim — `replicas: 1`,
  pod labels `app: dashboard-api` / `role: dashboard-bff` /
  `agentkeeper.io/role: internal-service`, `runAsUser/runAsGroup/fsGroup: 65534`,
  `readOnlyRootFilesystem: true`, `/healthz` + `/readyz` probes, `config` ConfigMap
  volume — **no content edits** in this task) (FR-014; research.md D1).
- [X] T007 [P] [US1] Create **new** file `deploy/kustomize/dashboard/base/service-web.yaml`
  — `Service/dashboard-web`, `type: ClusterIP`, `selector: {app: dashboard-web}`, port
  `http` 8080 → `targetPort: http` (data-model.md "Service dashboard-web" entity).
- [X] T008 [US1] **Move** `deploy/kustomize/dashboard-api/base/service.yaml` →
  `deploy/kustomize/dashboard/base/service-api.yaml` via `git mv` (content unchanged —
  `ClusterIP`, `selector: {app: dashboard-api}`, port `http` 8084) (FR-014).
- [X] T009 [US1] **Move + fix** `deploy/kustomize/dashboard-api/base/configmap.yaml` →
  `deploy/kustomize/dashboard/base/configmap.yaml` via `git mv`, then edit
  `upstream.session_manager.base_url` from `http://session-manager:8083` to
  `http://session-manager:8082` (the only content change — corrects the latent
  misconfiguration identified in research.md D2). All other keys (`operator.*`,
  `downstreams.auditor.base_url`, `otel.*`, `audit.*`, `bff.*`) are preserved unchanged
  (FR-009/FR-014; contracts/configmap.md §1.1).
- [X] T010 [US1] **Move + rewrite** `deploy/kustomize/dashboard-api/base/networkpolicy.yaml`
  → `deploy/kustomize/dashboard/base/networkpolicy.yaml` via `git mv`, then rewrite per
  data-model.md "NetworkPolicy dashboard-api" entity / research.md D3: keep
  `policyTypes: [Egress]` and **add** `Ingress`; keep the existing egress rules to
  `{app: client-admin}:8081` and `{app: client-auditor}:8088` + the DNS rule; **add** the
  missing egress rule `{app: session-manager}:8082` (FR-006/D2); **add** a new `ingress:`
  block: `from: [{podSelector: {matchLabels: {app: dashboard-web}}}]`, `ports:
  [{protocol: TCP, port: 8084}]` (FR-007). Net result: 4 egress rules + 1 ingress rule
  (FR-006/FR-007/FR-008/FR-014).
- [X] T011 [P] [US1] Create **new** file `deploy/kustomize/dashboard/base/ingress.yaml` —
  `networking.k8s.io/v1` `Ingress/dashboard`, single rule `pathType: Prefix`, `path: /` →
  `Service/dashboard-web` port 8080, base placeholder `host` (e.g.
  `dashboard.local.invalid`) that Phase 7's example overlay overrides (FR-011;
  data-model.md "Ingress dashboard" entity; D9).
- [X] T012 [US1] **Remove** the superseded directory
  `deploy/kustomize/dashboard-api/base/` via `git rm -r deploy/kustomize/dashboard-api/base/`
  (deletes the now-empty-of-unique-content `kustomization.yaml` — `deployment.yaml`,
  `service.yaml`, `configmap.yaml`, `networkpolicy.yaml` were already moved by T006/T008/
  T009/T010). **Depends on**: T002 (safety check confirmed) AND T006 + T008 + T009 + T010
  (all four files moved) completing first (FR-014; research.md D1).
- [X] T013 [US1] Run `kubectl kustomize deploy/kustomize/dashboard/base` (or
  `.cache/tools/bin/kustomize build ...`) locally; confirm T003's five test functions now
  PASS (red → green per Constitution Principle I). Fix any mismatch between T004–T011's
  manifests and T003's assertions before proceeding — do not edit the test to fit a wrong
  manifest.
- [X] T014 [US1] Add failing-then-passing kind-tagged test
  `tests/system/kind/us1_dashboard_ready_test.go` (`//go:build kind`) —
  `TestDashboardUS1_BothContainersReachReady`: in test setup, `kubectl apply -k` the
  three existing backend bases (`deploy/kustomize/client-admin/base`,
  `.../session-manager/base`, `.../client-auditor/base` — per spec Assumption "Backends
  ... assumed present at integration time") into an isolated test namespace/cluster,
  then `kubectl apply -k deploy/kustomize/dashboard/base`; poll
  `kubectl rollout status deploy/dashboard-web` and `deploy/dashboard-api` with a bounded
  timeout; assert both report `readyReplicas=1` (US1 Acceptance Scenario 2; SC-002;
  quickstart.md Scenario C). Mirrors the ordered-readiness pattern already used in
  `tests/system/kind/us1_kind_up_smoke_test.go`.

**Checkpoint**: User Story 1 is fully functional and independently testable — the base
renders cleanly with no drift, and (on a kind cluster with backends present) both
containers reach Ready.

---

## Phase 4: User Story 2 — Operator reaches the dashboard through the entrypoint (Priority: P1)

**Goal**: The SPA is served through the entrypoint, `/api/*` is reverse-proxied to the
BFF, and `X-Forwarded-*` / operator-identity headers survive the entrypoint → nginx → BFF
hop intact.

**Independent Test**: Request the SPA root through the entrypoint (served); request
`/api/*` (proxied to the BFF, BFF response returned); send forwarded/identity headers
through the entrypoint and confirm the BFF receives them unchanged.

### Tests for User Story 2 ⚠️

- [X] T015 [P] [US2] Add failing structural test `tests/system/us2_dashboard_wiring_test.go`
  (`//go:build system`, reuse the shared helpers) —
  `TestDashboardUS2_NginxProxyTargetWired`: the rendered `dashboard-web` Deployment's
  container `env` includes `DASHBOARD_API_URL=http://dashboard-api:8084` (D4);
  `TestDashboardUS2_BFFProbesWired`: the rendered `dashboard-api` Deployment's container
  has `livenessProbe.httpGet.path == "/healthz"` and
  `readinessProbe.httpGet.path == "/readyz"`, both on port `http` (FR-010).
- [X] T016 [P] [US2] Add failing kind-tagged test
  `tests/system/kind/us2_dashboard_entrypoint_test.go` (`//go:build kind`, builds on the
  US1 kind fixture — backends + dashboard base already applied):
  `TestDashboardUS2_SPAServedAndProxied` — GET the `dashboard-web` Service root `/`,
  assert 2xx + HTML body; GET `/api/healthz` through `dashboard-web`, assert it matches
  a direct call to the `dashboard-api` Service `/healthz` (FR-004; SC-003 first clause).
  `TestDashboardUS2_ForwardedHeadersPreserved` — issue a request through
  `dashboard-web` with `X-Forwarded-For`, `X-Agentkeeper-Operator-Name`,
  `X-Agentkeeper-Operator-Email` set, hit a BFF endpoint that surfaces resolved operator
  identity (e.g. the `/api/me`-style endpoint from `022-bff-meta-identity`), and assert
  the identity resolved matches the header values sent (FR-005; SC-003 second/third
  clause; quickstart.md Scenario D).

### Implementation for User Story 2

- [X] T017 [US2] Run T015/T016 against the manifests already shipped in Phase 3
  (T005/T006/T011). Per research.md D5, no deploy-layer nginx config change is expected —
  the `web/dashboard/nginx.conf` header pass-through and `DASHBOARD_API_URL` proxy_pass
  are owned by the #33 image. If either test reveals a gap (wrong env value, missing
  Ingress backend reference), fix `deploy/kustomize/dashboard/base/deployment-web.yaml`
  or `deploy/kustomize/dashboard/base/ingress.yaml` accordingly — do not touch
  `web/dashboard/nginx.conf` (out of this feature's scope; owned by #33).

**Checkpoint**: User Story 2 is independently testable — entrypoint → nginx → BFF works
end-to-end with identity headers intact.

---

## Phase 5: User Story 3 — Security engineer verifies the BFF's network is locked down (Priority: P2)

**Goal**: `dashboard-api` egresses only to the three backends + DNS and accepts ingress
only from `dashboard-web`; every other direction is denied; the policy's selectors match
real workload labels (not a silent no-op).

**Independent Test**: Allow+deny check in both directions (egress to backends succeeds,
egress elsewhere fails; ingress from nginx succeeds, ingress from anywhere else fails).

### Tests for User Story 3 ⚠️

- [X] T018 [P] [US3] Add failing structural test
  `tests/system/us3_dashboard_networkpolicy_test.go` (`//go:build system`) —
  `TestDashboardUS3_NetworkPolicyShape`, mirroring `TestUS8_NetworkPolicyRestrictions` in
  `tests/system/us8_broker_deploy_test.go`: `podSelector == {app: dashboard-api}`;
  `policyTypes` contains both `Ingress` and `Egress`; exactly 4 egress rules whose ports
  are `{8081, 8082, 8088, 53}` (client-admin, session-manager, client-auditor, DNS); the
  DNS rule targets `namespaceSelector: kube-system` + `podSelector: k8s-app=kube-dns`;
  exactly 1 ingress rule with `from: [{podSelector: {app: dashboard-web}}]` and port 8084
  (FR-006/FR-007/FR-008).
- [X] T019 [P] [US3] Add failing kind-tagged test
  `tests/system/kind/us3_dashboard_networkpolicy_test.go` (`//go:build kind`, requires a
  policy-enforcing CNI; builds on the US1 kind fixture) implementing quickstart.md
  Scenario E's full allow+deny matrix as 4 sub-tests: (a) egress allow — `dashboard-api`
  pod reaches each of the 3 backend `/healthz` endpoints; (b) egress deny —
  `dashboard-api` pod cannot reach an arbitrary 4th service (e.g. `secret-broker`); (c)
  ingress allow — `dashboard-web` pod reaches `dashboard-api:8084/readyz`; (d) ingress
  deny — a non-nginx pod (e.g. `client-admin`) cannot reach `dashboard-api:8084` (SC-004).

### Implementation for User Story 3

- [X] T020 [US3] Run T018/T019 against the NetworkPolicy shipped in Phase 3 (T010). If
  either test fails (e.g., a selector/label mismatch), fix
  `deploy/kustomize/dashboard/base/networkpolicy.yaml` and/or the pod labels in
  `deploy/kustomize/dashboard/base/deployment-web.yaml` /
  `deploy/kustomize/dashboard/base/deployment-api.yaml` until both pass (FR-008
  label-consistency gate — the policy must not be a silent no-op on a default-deny CNI).

**Checkpoint**: User Story 3 is independently testable — least-privilege NetworkPolicy
proven with both allow and deny evidence in each direction.

---

## Phase 6: User Story 4 — Operator platform team retargets backends and identity headers via config (Priority: P2)

**Goal**: Every BFF-facing config value (upstream URLs, identity header names, telemetry
endpoint) is sourced from the ConfigMap; editing it and rolling the BFF adopts the new
value with no image rebuild.

**Independent Test**: Change an upstream URL / header name in the ConfigMap only, roll
the BFF, confirm the new value takes effect.

### Tests for User Story 4 ⚠️

- [X] T021 [P] [US4] Add failing structural test
  `tests/system/us4_dashboard_configmap_test.go` (`//go:build system`) —
  `TestDashboardUS4_ConfigMapKeys`, mirroring `TestUS8_ConfigMapContainsRequiredKeys`:
  the rendered ConfigMap's `data["config.yaml"]` string contains
  `http://client-admin:8081`, `http://session-manager:8082` (the corrected port — assert
  the stale `:8083` value is **absent**), `http://client-auditor:8088`,
  `X-Agentkeeper-Operator-Name`, `X-Agentkeeper-Operator-Email`, and `otel.enabled: true`
  (FR-009; contracts/configmap.md §1.1–§1.3).
- [X] T022 [P] [US4] Add failing kind-tagged test
  `tests/system/kind/us4_dashboard_configmap_retarget_test.go` (`//go:build kind`, builds
  on the US1 kind fixture) — `TestDashboardUS4_RetargetWithoutRebuild`: `kubectl patch
  configmap dashboard-api-config` to change `operator.name_header` (or an upstream URL)
  to a distinguishable test value, `kubectl rollout restart deploy/dashboard-api`, wait
  for the rollout, then assert (via a BFF endpoint whose behavior/response reflects the
  configured header name or upstream, or via reading back the pod's mounted
  `/etc/agentkeeper/config.yaml` post-restart) that the new value is in effect with **no**
  image change (FR-009; SC-005; quickstart.md Scenario F).

### Implementation for User Story 4

- [X] T023 [US4] Run T021/T022 against the ConfigMap shipped in Phase 3 (T009). Fix
  `deploy/kustomize/dashboard/base/configmap.yaml` if any required key is missing or the
  session-manager port fix from T009 did not take effect.

**Checkpoint**: User Story 4 is independently testable — ConfigMap-only retarget proven
without a rebuild.

---

## Phase 7: User Story 5 — Release engineer promotes the dashboard across environments (Priority: P3)

**Goal**: At least one example overlay composes the base (not a duplicate) and applies an
environment-specific customization, proving the base is overlay-friendly.

**Independent Test**: Build the example overlay on the base; confirm it renders cleanly
and customizes at least one value relative to the base.

### Tests for User Story 5 ⚠️

- [X] T024 [P] [US5] Add failing structural test `tests/system/us5_dashboard_overlay_test.go`
  (`//go:build system`) — `TestDashboardUS5_OverlayRendersOnBase`: `kustomize build
  deploy/kustomize/dashboard/overlays/example` exits 0. `TestDashboardUS5_OverlayReusesBase`:
  the overlay's `kustomization.yaml` `resources:` list is exactly `["../../base"]` (no
  duplicated resource files). `TestDashboardUS5_IngressHostCustomized`: the rendered
  `Ingress/dashboard`'s `spec.rules[0].host` differs from the base's placeholder host
  (FR-012; SC-006).

### Implementation for User Story 5

- [X] T025 [US5] Create `deploy/kustomize/dashboard/overlays/example/kustomization.yaml`
  — `resources: [../../base]` plus a `patches:` entry (strategic-merge or JSON6902)
  targeting `Ingress/dashboard` that overrides `spec.rules[0].host` to an example value
  (e.g. `dashboard.example.com`) and adds one illustrative ingress annotation (FR-012;
  research.md D8/D9).
- [X] T026 [US5] Run `make kustomize-check` and confirm it still exits 0 — this feature's
  new `dashboard` base/overlay is independent of the OpenBao golden the check renders, so
  it MUST stay green untouched (FR-014's "leave the existing kustomize verification
  green" clause; SC-006).

**Checkpoint**: User Story 5 is independently testable — the example overlay composes the
base without duplication.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Close a hygiene gap surfaced during research, confirm no stale path
references remain, and run the full validation gate matrix across all five stories.

- [X] T027 [P] Edit `deploy/dashboard-api-config.yaml` (the standalone example/dev config
  referenced by `docs/development.md`, outside `deploy/kustomize/`) — fix
  `upstream.session_manager.base_url` from `http://session-manager:8083` to
  `http://session-manager:8082` to match the reconciled kustomize ConfigMap (T009) and
  eliminate the second stale-port source of truth identified in research.md D2. This file
  is not exercised by any kustomize build test, so it would otherwise silently keep the
  wrong value after T009 lands.
- [X] T028 [P] Sanity grep — `rg -n "kustomize/dashboard-api" deploy/ Makefile docs/ tests/`
  from the repo root MUST return **zero** hits (confirms T012's removal is complete and no
  stale path reference to the superseded base remains anywhere in the tree).
- [X] T029 Run `make fmt && make lint && make test-unit && make test-system && make
  vulncheck` from a clean checkout of the feature branch; confirm all five exit 0,
  including the four new `tests/system/us{1,2,3,4,5}_dashboard_*_test.go` structural
  files now compiled into the default `-tags=system` gate (Constitution Principle V;
  SC-001/SC-006).
- [X] T030 [P] Run `make test-kind` against a clean kind cluster with the three backend
  bases applied; confirm all four new `tests/system/kind/us{1,2,3,4}_dashboard_*_test.go`
  files pass (SC-002/SC-003/SC-004/SC-005).
- [X] T031 [P] Walk `quickstart.md` Scenarios A–F end-to-end and record pass/fail against
  its "Pass/fail summary" table; note any scenario that cannot be fully exercised in the
  available environment (e.g., no policy-enforcing CNI available) as a follow-up rather
  than silently skipping it. Also record, as an accepted environment limitation (inherited
  from research.md D7/D9 and quickstart.md, not a task-authoring gap), that the
  `Ingress/dashboard` resource's live routing is never exercised end-to-end by this
  feature's tests: T016 reaches `dashboard-web` by port-forwarding its Service directly,
  because the kind cluster used for `//go:build kind` tests has no default ingress
  controller installed.

**T031 quickstart pass/fail summary** (2026-07-02):

| Scenario | Result | Evidence |
|----------|--------|----------|
| A (SC-001) | PASS | `kustomize build` → 7 resources; `TestDashboardUS1_*` system tests green |
| B (SC-006) | PASS | overlay builds on `../../base`; `make kustomize-check` green; `TestDashboardUS5_*` green |
| C (SC-002) | PASS | `TestDashboardUS1_BothContainersReachReady` (kind, 123s) |
| D (SC-003) | PASS | `TestDashboardUS2_SPAServedAndProxied` + `TestDashboardUS2_ForwardedHeadersPreserved` (kind) |
| E (SC-004) | PASS | `TestDashboardUS3_NetworkPolicyEnforcement` all 6 subtests (kind, policy-enforcing CNI) |
| F (SC-005) | PASS | `TestDashboardUS4_RetargetWithoutRebuild` (kind, 113s) |

Accepted limitation: `Ingress/dashboard` live routing not exercised end-to-end (no ingress
controller in kind; T016/US2 tests reach `dashboard-web` Service directly via port-forward).

**T030 note**: all four `us{1,2,3,4}_dashboard_*_test.go` kind files passed; `make test-kind`
overall exited non-zero due to unrelated pre-existing kind tests
(`TestExampleScript*`, `TestSeedJob*`, `TestDocSection4Parity`, `TestUS5_ManifestRegressionMatrix/row4`).

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies; can start immediately.
- **Foundational (Phase 2)**: depends on Setup. **BLOCKS** T012 in Phase 3 (the directory
  removal) but not the rest of Phase 3 — T003–T011 and T013 do not depend on T002.
- **User Story 1 (Phase 3, P1)**: depends on Phase 1 (T001) and, for T012 only, Phase 2
  (T002). MVP delivery.
- **User Story 2 (Phase 4, P1)**: depends on Phase 3 completing (consumes
  `deployment-web.yaml` from T005, `deployment-api.yaml` from T006, `ingress.yaml` from
  T011).
- **User Story 3 (Phase 5, P2)**: depends on Phase 3 completing (consumes
  `networkpolicy.yaml` from T010 and the pod labels from T005/T006).
- **User Story 4 (Phase 6, P2)**: depends on Phase 3 completing (consumes
  `configmap.yaml` from T009).
- **User Story 5 (Phase 7, P3)**: depends on Phase 3 completing (consumes the whole base
  via `resources: [../../base]`).
- **Polish (Phase 8)**: depends on every user story (Phases 3–7) being complete. T027 is
  independent of the others and could technically run any time after T009, but is
  sequenced last as a hygiene sweep.

### User Story Dependencies

- **US1 (P1)**: no dependency on other stories — the foundation.
- **US2 (P1)**: depends on US1's manifests (`deployment-web.yaml`, `deployment-api.yaml`,
  `ingress.yaml`); independently testable once US1 is done.
- **US3 (P2)**: depends on US1's manifests (`networkpolicy.yaml`, pod labels);
  independently testable once US1 is done. Does **not** depend on US2 or US4.
- **US4 (P2)**: depends on US1's manifests (`configmap.yaml`); independently testable once
  US1 is done. Does **not** depend on US2 or US3.
- **US5 (P3)**: depends on US1's full base; does **not** depend on US2/US3/US4.
- US2, US3, and US4 are mutually independent once US1 lands — they touch disjoint files
  (`deployment-web.yaml`+`ingress.yaml` / `networkpolicy.yaml` / `configmap.yaml`
  respectively) and disjoint test files, so they may be implemented in any order or in
  parallel by different engineers after Phase 3's checkpoint.

### Within Each User Story

- Tests MUST be written and FAIL before the corresponding fix/verification task runs
  (TDD; Constitution Principle I). For US1 this means T003 is written against a
  nonexistent `deploy/kustomize/dashboard/base/` (guaranteed to fail) before T004–T012
  create it.
- File moves (T006, T008, T009, T010) precede the directory removal (T012).
- The directory removal (T012) precedes the local build confirmation (T013).
- Story complete (checkpoint) before moving to the next priority, though US2/US3/US4 may
  run in parallel per the note above.

### Parallel Opportunities

- Phase 1: T001 is a single task, no parallel siblings.
- Phase 2: T002 is a single gating task.
- Phase 3 (US1): T005, T007, T011 are `[P]` (new, disjoint files: nginx Deployment,
  nginx Service, Ingress). T006, T008, T009, T010 are sequential-safe among themselves
  (each touches a different file) but are listed without `[P]` because each is a
  `git mv` + edit that the drift-guard test (T003) will check in combination — running
  them in any order is fine, but they are not marked `[P]` to keep the move/rewrite
  narrative linear for reviewers. T004 (kustomization.yaml) is written first and updated
  as files land. T012 depends on T002+T006+T008+T009+T010. T013 depends on T004–T012.
  T014 depends on T013.
- Phase 4 (US2): T015 and T016 are `[P]` (different files, no cluster vs. kind tag).
- Phase 5 (US3): T018 and T019 are `[P]`.
- Phase 6 (US4): T021 and T022 are `[P]`.
- Phase 7 (US5): only T024 is a test task (single file); T025/T026 are sequential
  (overlay must exist before `kustomize-check` is meaningfully re-run, though
  `kustomize-check` itself only ever touches the OpenBao golden and cannot regress from
  this feature).
- Phase 8: T027, T028, T030, T031 are `[P]` (independent verifications/fixes); T029 is the
  full local gate run.
- **Across stories**: once Phase 3's checkpoint is reached, Phase 4 (US2), Phase 5 (US3),
  and Phase 6 (US4) can be worked in parallel by different engineers — each owns disjoint
  base files and disjoint test files.

---

## Parallel Example: User Story 1

```bash
# New, disjoint files — launch together after T004 (kustomization.yaml) exists:
Task: "Create deploy/kustomize/dashboard/base/deployment-web.yaml"  # T005 [P]
Task: "Create deploy/kustomize/dashboard/base/service-web.yaml"     # T007 [P]
Task: "Create deploy/kustomize/dashboard/base/ingress.yaml"         # T011 [P]
```

## Parallel Example: Cross-Story (after Phase 3 checkpoint)

```bash
# Different engineers, disjoint files, all depend only on US1 being done:
Task: "US2 — nginx/BFF wiring tests + verification"        # Phase 4 (T015-T017)
Task: "US3 — NetworkPolicy shape + allow/deny tests"        # Phase 5 (T018-T020)
Task: "US4 — ConfigMap keys + retarget tests"               # Phase 6 (T021-T023)
```

---

## Implementation Strategy

### MVP First (User Story 1 only)

1. Complete Phase 1 (T001) and Phase 2 (T002).
2. Complete Phase 3 (T003–T014) — MVP delivery: base renders cleanly, `dashboard-api/base`
   is reconciled away, both containers reach Ready on a kind cluster with backends.
3. **STOP and VALIDATE**: run T013's local build check and, if a kind cluster is
   available, T014.

### Incremental Delivery

1. Phase 1 + Phase 2 → prerequisites done.
2. Phase 3 (US1) → MVP. Demo/merge increment.
3. Phase 4 (US2) → entrypoint reachability proven. Demo/merge increment.
4. Phase 5 (US3) → NetworkPolicy least-privilege proven. Demo/merge increment.
5. Phase 6 (US4) → ConfigMap-driven retarget proven. Demo/merge increment.
6. Phase 7 (US5) → example overlay proven. Demo/merge increment.
7. Phase 8 (Polish) → hygiene fix + full validation gate. Ship.

### Parallel Team Strategy

With multiple engineers: one completes Phase 1 + Phase 2 + Phase 3 (US1, the MVP
foundation). Once Phase 3's checkpoint is reached, up to three engineers can take Phase 4
(US2), Phase 5 (US3), and Phase 6 (US4) in parallel — they touch disjoint manifest files
and disjoint test files. Phase 7 (US5) and Phase 8 (Polish) wait for all of Phases 3–6.

---

## Notes

- `[P]` tasks operate on different files with no dependency on other incomplete tasks in
  the same phase.
- `[USx]` story labels appear ONLY on user-story phase tasks (Phases 3–7). Setup,
  Foundational, and Polish carry no story label.
- Every user story has at least one dedicated system test file (Constitution Principle
  I): US1/US2/US3/US4/US5 each get a `//go:build system` structural file, and
  US1/US2/US3/US4 additionally get a `//go:build kind` runtime file (US5's "runtime"
  behavior — overlay renders cleanly — is fully covered by the structural test; no
  cluster is needed to prove overlay composition).
- Reuse `kustomizeBuild`/`repoRoot`/`findResource` from `tests/system/us8_broker_deploy_test.go`
  in every new `//go:build system` dashboard test file — they live in the same `system`
  package; redeclaring them is a compile error.
- Verify each story's tests FAIL before the corresponding manifests exist / before the
  fix task runs, per Constitution Principle I.
- After T009/T010 (ConfigMap/NetworkPolicy edits) or T012 (directory removal), the
  `deploy/kustomize/` tree has changed — re-run `make kustomize-check` (T026) to confirm
  the OpenBao golden (an unrelated overlay) is untouched.
- Commit after each task or logical group (e.g., T006+T008+T009+T010 as one "move +
  reconcile" commit, T012 as its own "remove superseded base" commit, so the history
  reads cleanly against FR-014).
- Stop at any checkpoint to validate a story independently.
- Avoid: vague tasks, same-file conflicts on `[P]` tasks, treating the file moves (T006/
  T008/T009/T010) or the removal (T012) as an implicit side-effect of "create the
  overlay" — they are explicit, separately reviewable steps.

---

**End of tasks.**
