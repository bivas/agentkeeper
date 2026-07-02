# Tasks: End-to-End Kubernetes Aggregation Overlay — Dashboard + 4 Services + Postgres, File (default) or OpenBao Secret Provider

**Input**: Design documents from `/specs/030-e2e-aggregation-overlay/` (`plan.md`, `spec.md`, `research.md`, `data-model.md`, `contracts/`, `quickstart.md`)

**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅ (`make-e2e-target-contract.md`, `openbao-server-contract.md`, `e2e-smoke-contract.md`, `overlay-render-contract.md`)

**Tests**: INCLUDED. Constitution Principle I ("Test-First Delivery") and research.md §9 mandate at least one system test per user story plus an offline render gate; both are authored before their corresponding implementation tasks (write-first, must-fail-before-implementation).

**Organization**: Tasks are grouped by user story (spec.md priorities) to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US5)
- Exact file paths are included in every task description

## ⚠️ External blocking dependency (read before starting)

**Issue #37 (`deploy/kustomize/dashboard/base/`, spec `specs/029-dashboard-kustomize-overlay/`) has not merged** — it exists only in a separate sibling worktree/branch (`029-dashboard-kustomize-overlay`) and is **not present in this worktree**. Every task below that composes `../../dashboard/base` (T011, T026) is **BLOCKED** until that base lands and renders cleanly in this branch. T002 makes this an explicit go/no-go checkpoint rather than a silent assumption. Do not start T011/T026 (or anything downstream of them) until T002 passes.

---

## Phase 1: Setup

**Purpose**: Tooling verification, upstream-dependency go/no-go check, directory skeletons

- [X] T001 Verify tooling prerequisites via `make tools` (pins `kustomize v5.7.1`, `goimports`, `golangci-lint`, `govulncheck` into `.cache/tools/bin`); confirm `kubectl` ≥ v1.29, `kind` ≥ v0.20, `bash` ≥ 4, `jq`, `curl` are on `PATH` per `specs/030-e2e-aggregation-overlay/quickstart.md` Prerequisites table. No files changed; preflight only.
- [X] T002 Verify the external upstream dependency: confirm `deploy/kustomize/dashboard/base/` exists in this worktree and `.cache/tools/bin/kustomize build deploy/kustomize/dashboard/base` exits 0. **If the directory is absent** (expected today per research.md §0 "Not present in this worktree"), STOP and record this as a blocking dependency on issue #37 / branch `029-dashboard-kustomize-overlay` — do not fabricate a placeholder base. Re-run this check before starting T011 or T026.
- [X] T003 [P] Create directory skeletons with `.gitkeep` placeholders: `deploy/kustomize/e2e/file/.gitkeep`, `deploy/kustomize/e2e/openbao/.gitkeep`, `deploy/kustomize/openbao/base/.gitkeep` (per plan.md Project Structure).
- [X] T004 [P] Create directory skeleton `kind/scripts/e2e/.gitkeep` for the new orchestration scripts (`up.sh`, `smoke.sh`, `openbao-bootstrap.sh`) added in later phases.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared orchestration scaffolding required by every story that calls `make e2e-up` / `make e2e-smoke`

**⚠️ CRITICAL**: No user-story implementation task may begin until this phase is complete (in addition to the Phase 1 upstream-dependency check for stories that touch the dashboard base)

- [X] T005 Add an e2e-specific provider gate to `kind/scripts/e2e/lib.sh` (new file) validating `PROVIDER ∈ {file, openbao}`, exiting `64` (`EX_USAGE`) with the accepted set on any other value. Per research.md §5, this is a **distinct** gate from `kind/scripts/lib.sh`'s `assert_provider` (which intentionally rejects `openbao` for the frozen `010-kind-up-dev` contract) — it MUST NOT call or modify `assert_provider`. Blocks T013/T014 (US1) and T031 (US3).
- [X] T006 [P] Add shared `make e2e-*` variables (`PROVIDER ?= file`, `E2E_PORT_DASHBOARD`, `CERT_MANAGER_VERSION ?= v1.13.5`) and `.PHONY: e2e-up e2e-smoke e2e-down` to `Makefile`, kept out of `make all`'s critical path (mirrors how `test-kind` is opt-in). Blocks T014 (US1), T019 (US2), T031 (US3).
- [X] T007 [P] Add `make e2e-down` target to `Makefile` (alias to `make kind-down` with the same `KIND_CLUSTER_NAME`; idempotent, exit 0 when the cluster is absent). Used by Scenario B4 (provider-switch hygiene) and general teardown across all stories.
- [X] T008 [P] Create `docs/e2e.md` skeleton (mirrors `docs/kind.md` section structure: Prerequisites, `make e2e-up`, `make e2e-smoke`, provider switch, teardown) with a table of contents; body sections are filled in by T015, T020, T032, T035, T039 as each story lands.

**Checkpoint**: Foundational scaffolding ready — user story implementation may begin (subject to the Phase 1 T002 upstream-dependency gate for dashboard-composing tasks).

---

## Phase 3: User Story 1 — Platform engineer brings the full stack up on the file default (Priority: P1) 🎯 MVP

**Goal**: `deploy/kustomize/e2e/file` composes the dashboard (#37) + four services + Postgres on the file provider; `make e2e-up` brings every workload Ready @1 replica on kind with no OpenBao/cert-manager.

**Independent Test**: `kustomize build deploy/kustomize/e2e/file` exits 0 with the full composed set and no OpenBao/cert-manager; `make e2e-up` (default) brings the stack up on kind and the dashboard responds through its entrypoint.

### Tests for User Story 1

- [X] T009 [P] [US1] Write kind system test `tests/system/kind/us1_e2e_file_up_test.go` (`//go:build kind`) asserting: `make e2e-up` (file, default) exits 0; every workload (postgres, client-admin, session-manager, client-auditor, secret-broker, dashboard-api, dashboard/nginx) reaches Ready at a single replica within `KIND_TIMEOUT`; the dashboard responds through its entrypoint; no `app=openbao` pod and no `cert-manager` CRD exist. Write first — MUST fail (target doesn't exist yet).
- [X] T010 [P] [US1] Create offline render-gate script `kind/scripts/e2e/render-check.sh` encoding contract RC-1..RC-4 (`overlay-render-contract.md`) for `deploy/kustomize/e2e/file`: exits 0, renders the complete composed set in namespace `agentkeeper`, contains no `cert-manager.io/*` resource and no `openbao` workload/Service, broker ConfigMap has `provider.type: "file"`, every Deployment/StatefulSet has `replicas: 1`. Write first — MUST fail (overlay doesn't exist yet).

### Implementation for User Story 1

- [X] T011 [US1] Create `deploy/kustomize/e2e/file/kustomization.yaml`: `resources: [../../dev/kind, ../../dashboard/base]`, namespace `agentkeeper` (FR-001/FR-002). **Depends on T002 passing** (external #37 blocker).
- [X] T012 [US1] Add e2e-specific readiness-ordering logic for the dashboard workloads in `kind/scripts/e2e/up.sh` (new file, this task creates the function used by T013) that calls the existing `wait_for_pod`/`wait_for_job` helpers sourced from `kind/scripts/lib.sh` for `dashboard-api` and the dashboard/nginx Deployment, run **after** the existing 6-step `kind/scripts/wait.sh` sequence completes. Do **not** edit `kind/scripts/wait.sh` itself or its `TOTAL_STEPS=6` constant — that file is frozen by the `010-kind-up-dev` golden/system-test contract (see Step 3 review finding D1 below).
- [X] T013 [US1] Create `kind/scripts/e2e/up.sh`: provider gate (T005) → `kind-create` → `kind-build` (+ `dashboard-api`/nginx images) → `kind-load` → `kubectl apply -k deploy/kustomize/e2e/file` → wait (existing `kind/scripts/wait.sh` steps + T012's dashboard-readiness extension) → seed (`secret-seeder` Job Complete). Depends on T005, T011, T012.
- [X] T014 [US1] Wire `make e2e-up` in `Makefile` to invoke `kind/scripts/e2e/up.sh` with `PROVIDER ?= file` default (contract exit codes: `0` success, `64` unknown provider, non-zero on any apply/readiness failure). Depends on T006, T013.
- [X] T015 [P] [US1] Document Scenario A (A1 render gate, A2 bring-up, A3 dashboard reachable) in `docs/e2e.md`.

**Checkpoint**: US1 independently testable — `deploy/kustomize/e2e/file` renders clean, `make e2e-up` brings the stack up, dashboard reachable, no OpenBao/cert-manager leakage.

---

## Phase 4: User Story 2 — Operator performs an end-to-end mutation and the audit trail is verifiable on the file default (Priority: P1) 🎯 MVP

**Goal**: On the running file-default stack, a dashboard-driven mutation (register client → create API key) stores a secret via the broker, resolves it back, and produces a correlated operator+service audit pair in client-auditor.

**Independent Test**: `make e2e-smoke` against the file-default stack completes S1–S4 and asserts one `correlation_id` shared by the operator-intent and downstream service audit events.

### Tests for User Story 2

- [X] T016 [P] [US2] Write kind system test `tests/system/kind/us2_e2e_smoke_file_test.go` (`//go:build kind`) asserting `make e2e-smoke` against the file-default stack exits 0 and a subsequent `client-auditor` query finds a paired operator-intent (`dashboard-api`) + downstream service event sharing one non-empty `correlation_id` (mirrors `assertPairedAuditStep`, #38). Write first — MUST fail (`e2e-smoke` doesn't exist yet).

### Implementation for User Story 2

- [X] T017 [US2] Add a `configMapGenerator` merge patch in `deploy/kustomize/e2e/file/` enabling the dashboard-api dev-operator identity (`operator.dev.enabled=true`, `operator.dev.name=<dev-operator>`) so the BFF resolves an acting operator for the smoke. Depends on T011. **Interface assumption to re-verify against #37** (research §7) once the dashboard base lands.
- [X] T018 [US2] Create `kind/scripts/e2e/smoke.sh` implementing `e2e-smoke-contract.md` steps S1–S4: S1 register client via dashboard BFF (`POST /api/users`, `X-Agentkeeper-Operator-Name/-Email`); S2 create API key via BFF (`POST /api/users/{id}/api-keys`, secret stored via secret-broker into the active provider); S3 resolve the secret via the broker (`POST /v1/secrets/access`); S4 query `client-auditor` (`GET /v1/events`) and assert the paired operator+service events share one `correlation_id`. Reuses `kind/scripts/example.sh`'s `curl_json`/step-emitter conventions; never logs tokens/secrets (contract Security clause). Depends on T017.
  - **Conditional (Constitution I)**: if `smoke.sh`'s logic requires a Go helper instead of pure bash, author `*_test.go` unit tests first per Constitution Principle I ("Test-First Delivery") before implementing the helper.
- [X] T019 [P] [US2] Wire `make e2e-smoke` in `Makefile` invoking `kind/scripts/e2e/smoke.sh` (exit `0` success / `1` step-or-assertion failure / `2` preflight / `124` wall-clock budget exceeded). Depends on T006, T018.
- [X] T020 [P] [US2] Document Scenario A4 (live-data smoke on file default) in `docs/e2e.md`.

**Checkpoint**: US1 + US2 = MVP. The file-default stack is demonstrable end-to-end on real data.

---

## Phase 5: User Story 3 — Platform engineer opts into the OpenBao provider variant (Priority: P2)

**Goal**: `make e2e-up PROVIDER=openbao` swaps the broker to its OpenBao overlay, stands up a net-new OpenBao server, initializes/unseals it, configures its JWT auth backend, and passes the same smoke round trip.

**Independent Test**: On a cert-manager ≥ v1.13 cluster, `make e2e-up PROVIDER=openbao` brings up the OpenBao server + `openbao-init` Complete, and `make e2e-smoke` (same script as US2, unmodified) passes against it.

**⚠️ Inter-story dependency**: This story reuses `kind/scripts/e2e/smoke.sh` (T018, US2) **unchanged** — per research.md §6, "the same script runs unchanged against both variants". T021 and T031 cannot be exercised end-to-end until T018/T019 (US2) are complete. This is a deliberate, spec-mandated exception to story independence (see Step 3 review below), not an oversight.

### Tests for User Story 3

- [X] T021 [P] [US3] Write kind system test `tests/system/kind/us3_e2e_openbao_up_test.go` (`//go:build kind`) asserting: `make e2e-up PROVIDER=openbao` exits 0; `job/openbao-init` reaches `Complete`; the secret-broker uses its OpenBao overlay config; `make e2e-smoke` (T018/T019, reused unchanged) exits 0 against the OpenBao-backed stack. Write first — MUST fail. **Depends on T018/T019 existing** (see inter-story dependency note above) even though it is written before the OpenBao implementation tasks below.
- [X] T022 [P] [US3] Extend `kind/scripts/e2e/render-check.sh` (T010) with RC-5..RC-8 assertions for `deploy/kustomize/e2e/openbao`: exits 0; renders services + dashboard + `openbao` StatefulSet + `openbao:8200` Service + `openbao-init` Job + `agentkeeper-ca` ClusterIssuer + 3 Certificates; broker ConfigMap has `provider.type: "openbao"` / `address: https://openbao:8200`; no `provider.type: file` config present. Write first — MUST fail (overlay doesn't exist yet).

### Implementation for User Story 3 — OpenBao server base (`deploy/kustomize/openbao/base/`)

- [X] T023a [US3] Create the OpenBao server StatefulSet + kustomization skeleton in `deploy/kustomize/openbao/base/`: `statefulset.yaml` (single replica, PVC-backed, image `ghcr.io/openbao/openbao:latest`) and `kustomization.yaml` listing it (per `openbao-server-contract.md` Server table).
- [X] T023b [US3] Add the remaining OpenBao server workload files to `deploy/kustomize/openbao/base/`: `service.yaml` (`openbao:8200`), `pvc.yaml`, `config.yaml` (file storage + TLS listener); add all three to `kustomization.yaml` (per `openbao-server-contract.md` Server table). Depends on T023a (kustomization skeleton to extend).
- [X] T024 [P] [US3] Create `deploy/kustomize/openbao/base/networkpolicy.yaml` (ingress from `app: secret-broker` on `8200`; DNS egress) and add it to `deploy/kustomize/openbao/base/kustomization.yaml` (depends on T023a for the kustomization file to patch).
- [X] T025 [US3] Create `deploy/kustomize/openbao/base/init-job.yaml` (`openbao-init` Job, `component: openbao-init`) implementing `openbao-server-contract.md` steps 1–7: `operator init` (1 share/1 threshold) → `operator unseal` → enable KV v2 at `secret` → enable JWT auth at `jwt` → configure `auth/jwt/config.jwt_validation_pubkeys` from the `broker-jwt-signing-key` Secret's `tls.crt` → write the `secret-reader` policy → create role `broker` (`role_type=jwt`, `bound_audiences=[openbao]`, `bound_issuer=agentkeeper-broker`, `user_claim=sub`, `token_policies=[secret-reader]`); idempotent re-run behavior; add to `kustomization.yaml`. **Depends on T023a, T023b** — the server StatefulSet and Service must exist before the init Job can target it.

### Implementation for User Story 3 — `e2e/openbao` aggregation overlay

- [X] T026 [US3] Create `deploy/kustomize/e2e/openbao/kustomization.yaml` composing `postgres/base`, `client-admin/base`, `session-manager/base`, `client-auditor/base`, `secret-broker/overlays/openbao`, `../../dashboard/base` (#37), `../db-secrets/base`, `../../openbao/base` (T023a, T023b, T024, T025), and the seed-job/seeds, in namespace `agentkeeper`. **Depends on T002 passing** (external #37 blocker) and on T023a, T023b, T024, T025.
- [X] T027 [P] [US3] Create `deploy/kustomize/e2e/openbao/configs/` ConfigMap merge files injecting `auditor.base_url` into the three calling services (client-admin, session-manager, secret-broker), mirroring `deploy/kustomize/dev/kind/configs/`. Depends on T026 (kustomization file to reference from).
- [X] T028 [P] [US3] Create `deploy/kustomize/e2e/openbao/clusterissuer.yaml` (self-signed `agentkeeper-ca` `ClusterIssuer`, DEV-only; applied by orchestration, not vendored into the broker overlay).
- [X] T029 [P] [US3] Create `deploy/kustomize/e2e/openbao/openbao-server-cert.yaml` (cert-manager `Certificate` `openbao-server`, SANs `openbao`, `openbao.agentkeeper.svc`, `openbao.agentkeeper.svc.cluster.local`, issued by `agentkeeper-ca` from T028).

### Implementation for User Story 3 — orchestration

- [X] T030 [US3] Create `kind/scripts/e2e/openbao-bootstrap.sh`: install cert-manager ≥ v1.13 (upstream manifest, pinned via `CERT_MANAGER_VERSION`), apply the `agentkeeper-ca` ClusterIssuer (T028), wait for cert-manager's own webhook/CRDs and the 3 Certificates to become Ready.
- [X] T031 [US3] Extend `kind/scripts/e2e/up.sh` (T013) for the `openbao` path: provider gate (T005) accepts `openbao` → load `ghcr.io/openbao/openbao:latest` → invoke `openbao-bootstrap.sh` (T030) → `kubectl apply -k deploy/kustomize/e2e/openbao` (T026) → **`kubectl wait --for=condition=Complete job/openbao-init --timeout=$(KIND_TIMEOUT)`** (T025) BEFORE declaring readiness or allowing smoke to run (VR-6, "sequenced not raced") → seed. Depends on T006, T025, T026, T030.
- [X] T032 [P] [US3] Document the cert-manager ≥ v1.13 prerequisite and Scenario B (render gate, bring-up, smoke, provider-switch hygiene) in `docs/e2e.md`.

**Checkpoint**: US3 independently testable — `make e2e-up PROVIDER=openbao` initializes/unseals OpenBao with JWT auth configured, the broker resolves secrets from it, and the reused T018 smoke script passes.

---

## Phase 6: User Story 4 — Security engineer verifies NetworkPolicies compose with no connectivity gaps (Priority: P2)

**Goal**: The composed NetworkPolicies across all component overlays permit every required path (dashboard→backends, nginx→BFF, services→Postgres, broker→OpenBao on the OpenBao variant) and deny everything else, on both variants, with no silent gap.

**Independent Test**: On a policy-enforcing CNI, exercise the required/denied connection matrix (data-model.md E6) from the relevant pods on both variants.

### Tests for User Story 4

- [ ] T033 [P] [US4] Write kind system test `tests/system/kind/us4_e2e_netpol_matrix_test.go` (`//go:build kind`, requires a policy-enforcing CNI) asserting every required path in `data-model.md` E6 is REACHABLE (dashboard-api→client-admin:8081, →client-auditor:8088, →session-manager:8082; broker-clients→secret-broker:8080; internal-service→client-auditor:8088; broker→openbao:8200 on the openbao variant) and a representative disallowed path (`client-auditor`→`secret-broker:8080`) is BLOCKED, on both variants. Write first — MUST fail until T034 lands (the dashboard-api→session-manager path is currently unpermitted, see T034).

### Implementation for User Story 4

- [ ] T034 [US4] Resolve the dashboard-api→session-manager egress composition gap identified in research.md §8 finding 2 with an **overlay-level** NetworkPolicy patch, **not** by editing `deploy/kustomize/dashboard-api/base/networkpolicy.yaml` in place — that base is owned by a prior feature (`022-bff-meta-identity`), and this feature's own spec.md "Out of Scope" section restricts scope to *composing* existing bases, not re-authoring them ("Authoring the dashboard base, the service bases, the Postgres base, or the `secret-broker/overlays/openbao` overlay (owned by #37, #27–#36, and prior features); this feature only composes them"). Add a small additive `networkpolicy-patch.yaml` under `deploy/kustomize/e2e/file/` and `deploy/kustomize/e2e/openbao/` that adds a `session-manager` `TCP:8082` egress rule to the `dashboard-api` NetworkPolicy, merged via kustomize `patches:` (targeting the existing `dashboard-api` NetworkPolicy by name), so the BFF's `api-key.create → session-manager` call path is policy-permitted from within this feature's own overlay sandbox rather than incidentally working only because `session-manager` is currently default-allow on ingress. Depends on T011 (e2e/file kustomization) and T026 (e2e/openbao kustomization) existing.
- [ ] T035 [P] [US4] Document the composed NetworkPolicy required/denied connection matrix (`data-model.md` E6) and the two documented, out-of-scope-to-fix gaps (default-allow `postgres`/`client-admin`/`session-manager`; the `dashboard-api` config's `session_manager.base_url` port-8083-vs-8082 inconsistency flagged in research.md §8 finding 3) in `docs/e2e.md` Scenario C.
- [ ] T036 [P] [US4] Verify (do not re-author) that the broker→openbao path — `secret-broker`'s existing `secret-broker-openbao-egress` NetworkPolicy plus `deploy/kustomize/openbao/base/networkpolicy.yaml` (T024) — composes into one complete, non-over-permissive path on the openbao variant; record the verification result in `docs/e2e.md` Scenario C.

**Checkpoint**: US4 independently testable — composed NetworkPolicy posture verified with no silent gap on both variants.

---

## Phase 7: User Story 5 — Operator identity is wired for dev and documented for production (Priority: P3)

**Goal**: The dev deployment resolves acting-operator identity via `dashboard-api --dev-operator=<name>`, nginx preserves `X-Forwarded-*` end-to-end, and the `oauth2-proxy` production path is documented (not deployed).

**Independent Test**: On the running stack, confirm dev-operator identity resolution, intact `X-Forwarded-*` headers at the BFF, and the documented `oauth2-proxy` reference.

### Tests for User Story 5

- [ ] T037 [P] [US5] Write kind system test `tests/system/kind/us5_e2e_operator_identity_test.go` (`//go:build kind`) asserting: the dashboard resolves the acting operator from the `--dev-operator=<name>` / `operator.dev.*` configuration (T017); a request carrying upstream `X-Forwarded-Operator-*`-style headers through the entrypoint and nginx arrives unchanged at the BFF. Write first — MUST fail until #37's nginx config is verified (T038/T040).

### Implementation for User Story 5

- [ ] T038 [US5] Verify/finalize the `--dev-operator=<name>` / `operator.dev.{enabled,name,email}` wiring in `deploy/kustomize/e2e/file/` (T017) and `deploy/kustomize/e2e/openbao/` against the landed #37 dashboard base's nginx configuration; re-verify the research.md §7 interface assumption now that #37 is available (post-T002). Also explicitly resolve the `E2E_PORT_DASHBOARD` `TBD` placeholder in `contracts/make-e2e-target-contract.md`'s Shared variables table — set it to the concrete host port-forward port for the dashboard entrypoint once #37's nginx Service/Ingress port is known, and update the `Makefile` default accordingly. Depends on T017.
- [ ] T039 [P] [US5] Document the `oauth2-proxy` production reference for supplying a real `X-Forwarded-User` in `docs/e2e.md` (FR-010 — documented only, not deployed in this version).
- [ ] T040 [P] [US5] Verify nginx (per the #37 dashboard base) preserves `X-Forwarded-*` headers unchanged from entrypoint through to the BFF; fold the assertion into T037's system test rather than a separate manual check.

**Checkpoint**: All five user stories are independently functional and testable.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Gate hygiene, doc parity, full quickstart validation

- [ ] T041 [P] Add the resource-list-drift check (RC-9) to `kind/scripts/e2e/render-check.sh` (T010/T022): every resource file on disk under `deploy/kustomize/e2e/{file,openbao}/` and `deploy/kustomize/openbao/base/` is listed in its `kustomization.yaml` and vice versa.
- [ ] T042 [P] Confirm `make kustomize-check` (the existing broker-openbao golden, `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`) remains green and byte-for-byte unmodified (RC-10/FR-017/SC-008) — this feature must not touch that overlay or its golden.
- [ ] T043 [P] Add a package-level doc comment to `tests/system/kind/` (or a `us*_doc_parity_test.go`-style addition, mirroring the existing `us3_doc_parity_test.go` convention) cross-referencing the five new `us*_e2e_*_test.go` files against `docs/e2e.md`.
- [ ] T044 Run the full `specs/030-e2e-aggregation-overlay/quickstart.md` validation (Scenarios A–D) end-to-end on a real kind cluster with a policy-enforcing CNI and record the results (pass/fail per scenario) in the PR/feature notes.
- [ ] T045 [P] Confirm the `speckit-agent-context-update` after-hook (or manual equivalent) has refreshed `AGENTS.md` / `CLAUDE.md` Active Technologies with the `030-e2e-aggregation-overlay` entry once implementation lands.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately. T002 is a **go/no-go gate**, not merely informational: T011 and T026 (and everything downstream of them) are blocked until it passes.
- **Foundational (Phase 2)**: Depends on Setup (Phase 1) completion — BLOCKS all user-story implementation tasks that touch `make e2e-*` targets or `kind/scripts/e2e/*`.
- **User Stories (Phase 3–7)**: All depend on Foundational (Phase 2). Priority order for sequential delivery: US1 → US2 → US3 → US4 → US5 (matches spec.md P1/P1/P2/P2/P3).
- **Polish (Phase 8)**: Depends on all desired user stories being complete.

### User Story Dependencies (including the two documented exceptions to independence)

- **US1 (P1)**: Depends on Foundational + **T002 (external #37 blocker)**. No dependency on other stories.
- **US2 (P1)**: Depends on Foundational + US1 (needs the running file stack and `deploy/kustomize/e2e/file/` from T011 to add the dev-operator ConfigMap merge in T017). Not independent of US1 by design (spec explicitly ranks US2 "co-equal with US1 as the MVP", not standalone).
- **US3 (P2)**: Depends on Foundational + **T002** + **US2's `smoke.sh` (T018/T019) being complete**, since research.md §6 mandates the OpenBao variant reuse the identical, unmodified smoke script. This is a documented, spec-mandated cross-story dependency, not an independence violation to fix.
- **US4 (P2)**: Depends on Foundational + US1 (needs the running file stack) and, for its openbao-variant assertions, US3 (needs `openbao/base/networkpolicy.yaml` from T024). The dashboard-api→session-manager fix (T034) is otherwise independent of the OpenBao work.
- **US5 (P3)**: Depends on Foundational + US2 (T017's dev-operator ConfigMap merge) + **T002** (nginx/`X-Forwarded-*` behavior is owned by #37).

### Within Each User Story

- Tests are written first and MUST fail before their corresponding implementation task lands.
- OpenBao server base (T023a, T023b, T024, T025) before the aggregation overlay that composes it (T026).
- The aggregation overlay (T011, T026) before the orchestration script that applies it (T013, T031).
- The orchestration script before the Makefile target that wires it (T014, T019, T031→T014-extension).
- `openbao-init` (T025) must reach `Complete` — gated by T031's `kubectl wait` — before any smoke run against the openbao variant (T021).

### Parallel Opportunities

- All Setup `[P]` tasks (T003, T004) run in parallel once T001/T002 are triaged.
- All Foundational `[P]` tasks (T006, T007, T008) run in parallel once T005 lands.
- Test-writing tasks marked `[P]` within a story (e.g., T009/T010; T021/T022) run in parallel with each other.
- T023b (openbao Service/PVC/config), T024 (openbao NetworkPolicy) can proceed in parallel once T023a lands; T027–T029 (e2e/openbao configs/clusterissuer/cert) can proceed in parallel once their respective prerequisite files exist.
- Documentation tasks (T015, T020, T032, T035, T039) are `[P]` and can trail their story's implementation without blocking the next story.

---

## Parallel Example: User Story 3

```bash
# Once T005 (provider gate) and T002 (upstream check) have passed:
Task: "Write kind system test tests/system/kind/us3_e2e_openbao_up_test.go"
Task: "Extend kind/scripts/e2e/render-check.sh with RC-5..RC-8 for deploy/kustomize/e2e/openbao"

# Once T023a (openbao server StatefulSet + kustomization skeleton) exists:
Task: "Create deploy/kustomize/openbao/base/networkpolicy.yaml"

# Once T023a and T023b (full openbao server workload) exist:
Task: "Create deploy/kustomize/openbao/base/init-job.yaml"

# Once T026 (e2e/openbao kustomization) exists:
Task: "Create deploy/kustomize/e2e/openbao/configs/ ConfigMap merges"
Task: "Create deploy/kustomize/e2e/openbao/clusterissuer.yaml"
Task: "Create deploy/kustomize/e2e/openbao/openbao-server-cert.yaml"
```

---

## Implementation Strategy

### MVP First (User Stories 1 + 2 only)

1. Complete Phase 1: Setup (including the T002 go/no-go gate on #37)
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1 — **STOP and VALIDATE**: file overlay renders, `make e2e-up` brings the stack up, dashboard reachable
4. Complete Phase 4: User Story 2 — **STOP and VALIDATE**: `make e2e-smoke` proves the correlated audit pair on the file default
5. This is the MVP — deployable/demoable platform on real data with the file provider

### Incremental Delivery

1. Setup + Foundational → foundation ready (blocked on #37 for anything dashboard-composing)
2. US1 → validate → demo (file stack up)
3. US2 → validate → demo (MVP: file stack + live smoke)
4. US3 → validate → demo (OpenBao opt-in, reusing US2's smoke script unchanged)
5. US4 → validate (NetworkPolicy composition posture, both variants)
6. US5 → validate (operator identity, dev + documented production reference)

### Notes on Sequencing vs. the Template's "stories are independent" Default

This feature has three deliberate, spec-mandated exceptions to strict user-story independence (US2→US1 dev-operator config; US3→US2 smoke-script reuse; US5→US2/US1 identity wiring) plus one hard external blocker (T002/#37). These are called out explicitly above rather than left implicit, per the Step 3 review's dependency-and-DAG analysis below.
