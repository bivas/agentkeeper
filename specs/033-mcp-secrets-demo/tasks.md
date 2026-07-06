---

description: "Task list template for feature implementation"
---

# Tasks: MCP Secret Access, Audit Trail & Revocation Demo on kind

**Input**: Design documents from `/specs/033-mcp-secrets-demo/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Included. `plan.md` explicitly designs an offline render gate and per-story `//go:build kind` system tests as first-class deliverables (Constitution Principle I — "at least one system test that exercises the story end-to-end" **per user story**), so test tasks are generated even though this feature has no new application/domain code. Each of US1–US5 gets its own dedicated kind system test inside its own phase (see T019, T022, T027, T032, T036) — none are lumped into Polish.

**Organization**: Tasks are grouped by user story (spec.md P1–P5) to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3, US4, US5)
- Include exact file paths in descriptions

## Path Conventions

This is a **demo/orchestration feature** (no web/mobile/library app structure — see plan.md
Project Structure): Bash orchestration under `kind/scripts/`, one thin Kustomize overlay
under `deploy/kustomize/e2e/mcp-demo/`, one Make target, seed YAML under
`deploy/kustomize/dev/kind/` + `examples/data/`, five `//go:build kind` Go tests (one per
user story, US1–US5) under `tests/system/kind/`, and one presenter doc under `docs/`.

<!--
  ============================================================================
  Tasks below are the ACTUAL tasks for feature 033-mcp-secrets-demo, derived from:
  - User stories from spec.md (P1–P5)
  - Functional requirements from spec.md
  - Design decisions from research.md (Decisions 1–8)
  - Entities from data-model.md (E1–E5)
  - Contracts from contracts/ (make-target, scenario, mcp-stdio, audit-verification, demo-overlay)
  ============================================================================
-->

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Scaffold the orchestration entrypoints before any behavior is implemented.

- [X] T001 Create `kind/scripts/mcp-demo/lib.sh` with stub functions `mcp_open`, `mcp_secret_get`, `mcp_close` (signatures only; contracts/mcp-stdio-contract.md)
- [X] T002 [P] Create `kind/scripts/mcp-demo.sh` skeleton — source `kind/scripts/lib.sh` + `kind/scripts/e2e/lib.sh` for the `▶`/`✓`/`✗` narration and `curl_json` helpers, declare the env-var defaults from contracts/make-target-contract.md (`KIND_CLUSTER_NAME`, `KB_NAMESPACE`, `KIND_TIMEOUT`, `E2E_PORT_DASHBOARD`, `KIND_PORT_SESSION`, `KIND_PORT_AUDITOR`, `MCP_DEMO_REVALIDATION_INTERVAL`, `MCP_DEMO_REVOKE_WAIT_S`, `MCP_DEMO_TIMEOUT_S`, `MCP_DEMO_SKIP_BRINGUP`)
- [X] T003 [P] Add `mcp-demo` target + `.PHONY` entry to `Makefile` invoking `kind/scripts/mcp-demo.sh` (contracts/make-target-contract.md §Target); confirmed **not** a dependency of `make all`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Deployment topology, seed data, and the MCP transport helper that every user story needs before any scenario step can run.

**⚠️ CRITICAL**: No user-story work can begin until this phase is complete.

- [X] T004 [P] Create `deploy/kustomize/e2e/mcp-demo/kustomization.yaml` composing `../file` with a `configMapGenerator` `behavior: merge` on `secret-broker-config` and `disableNameSuffixHash: true` (contracts/demo-overlay-contract.md §1)
- [X] T005 [P] Create `deploy/kustomize/e2e/mcp-demo/configs/secret-broker-config.yaml` — full re-render of the broker config with the single delta `identity.revalidation_interval: "5s"` (data-model.md E5; contracts/demo-overlay-contract.md §1)
- [X] T006 [P] Append the 3 demo secrets (`payments/db-password`, `payments/api-token`, `reporting/quarterly-report-key`) to `deploy/kustomize/dev/kind/seeds.yaml` (data-model.md E1; contracts/demo-overlay-contract.md §2; FR-003/FR-014)
- [X] T007 Extend `kind/scripts/e2e/render-check.sh` with an `e2e/mcp-demo` assertion block: overlay renders exit 0, `identity.revalidation_interval: "5s"` present, rendered resource set matches `e2e/file` (no OpenBao/cert-manager resources), base config still `"60s"` (contracts/demo-overlay-contract.md §Invariants; depends on T004, T005)
- [X] T008 Implement `mcp_open`/`mcp_secret_get`/`mcp_close` in `kind/scripts/mcp-demo/lib.sh` using a `kubectl exec -i` coprocess into `deploy/secret-broker`, driving the `initialize` → `notifications/initialized` → `tools/call agentkeeper_secret_get` JSON-RPC sequence and parsing `result.content[0].text` (contracts/mcp-stdio-contract.md; depends on T001)
- [X] T009 Implement the `preflight` step in `kind/scripts/mcp-demo.sh` — verify `jq`/`curl`/`kubectl`/`kind`/`base64`, verify/create the kind cluster, start the dashboard/session-manager/auditor port-forwards (contracts/mcp-demo-scenario-contract.md step 0; contracts/make-target-contract.md exit code `2`; depends on T002)
- [X] T010 Implement the `bring-up` step in `kind/scripts/mcp-demo.sh` — apply `deploy/kustomize/e2e/mcp-demo` (unless `MCP_DEMO_SKIP_BRINGUP`), wait for all pods Ready and the dashboard reachable, fail fast with a component-named diagnostic otherwise (contracts/mcp-demo-scenario-contract.md step 1; FR-002; edge case "Stack not ready"; depends on T004, T005, T009)
- [X] T011 Implement the `verify-seeds` step in `kind/scripts/mcp-demo.sh` — confirm the 3 demo secrets are seeded (seeder Job `Complete`) and map a missing seed to a diagnostic pointing at the seed Job (contracts/mcp-demo-scenario-contract.md step 2; FR-003; edge case "Missing/failed seeding"; depends on T006, T010)
- [X] T012 Implement the `onboard-payments` and `onboard-reporting` steps in `kind/scripts/mcp-demo.sh` — BFF `POST /api/users` → `POST .../path-rules` (`payments/*` / `reporting/*`) → `POST .../credentials` → `POST .../api-keys`, with unique per-run `displayName` suffixes (research Decision 3; contracts/mcp-demo-scenario-contract.md steps 3–4; FR-004, FR-016; depends on T009)
- [X] T013 Wrap `kind/scripts/mcp-demo.sh` in the overall `timeout "${MCP_DEMO_TIMEOUT_S}"` budget and finalize the exit-code contract (`0`/`1`/`2`/`64`/`124`) end-to-end (contracts/make-target-contract.md §Exit codes; Decision 8; depends on T009–T012)

**Checkpoint**: Foundation ready — bring-up, seeding, onboarding, and the MCP transport helper all work; user-story implementation can now begin.

---

## Phase 3: User Story 1 - One-command automated demo with happy-path MCP secret access (Priority: P1) 🎯 MVP

**Goal**: A presenter runs `make mcp-demo` and the payments-agent successfully retrieves both of its own secrets over MCP against the live broker.

**Independent Test**: Run `make mcp-demo` through the allowed reads on a clean machine; stack comes up, secrets are seeded, both agents are onboarded, and `payments-agent` reads `payments/db-password` and `payments/api-token` successfully, each step narrated pass/fail.

### Implementation for User Story 1

- [X] T014 [US1] Implement the `mcp-open-payments` step in `kind/scripts/mcp-demo.sh` — call `lib.sh`'s `mcp_open`, pre-bound to the payments-agent's API key + credential secret, complete the `initialize` handshake (contracts/mcp-demo-scenario-contract.md step 5; FR-018; depends on T008, T012)
- [X] T015 [US1] Implement the `read-db-password` step in `kind/scripts/mcp-demo.sh` — `agentkeeper_secret_get {path: payments/db-password}`, assert `isError=false` and a non-empty decodable value (contracts/mcp-demo-scenario-contract.md step 6; FR-005; depends on T014)
- [X] T016 [US1] Implement the `read-api-token` step in `kind/scripts/mcp-demo.sh` — `agentkeeper_secret_get {path: payments/api-token}`, same assertions (contracts/mcp-demo-scenario-contract.md step 7; FR-005; depends on T014)
- [X] T017 [US1] Verify/harden idempotent re-run behavior end-to-end for the MVP path (unique `displayName` suffixes from T012 + idempotent seeder from T011/T006 ⇒ two consecutive `make mcp-demo` runs both exit 0) (FR-016/SC-003; depends on T011, T012, T015, T016)
- [X] T018 [US1] Implement the closing `summary` narration (`mcp-demo: ✓ all steps complete (<elapsed>ms)`) for the MVP path in `kind/scripts/mcp-demo.sh` (contracts/mcp-demo-scenario-contract.md step 14; SC-002; depends on T015, T016)

### Tests for User Story 1

- [X] T019 [P] [US1] Write kind system test `tests/system/kind/us1_mcp_demo_happy_path_test.go` (`//go:build kind`) asserting: `make mcp-demo` (or the equivalent scripted preflight→bring-up→seed→onboard→open→read sequence) exits 0 through the `read-api-token` step; both `payments/db-password` and `payments/api-token` are returned non-empty and decodable via the MCP session; a second consecutive run also exits 0 (idempotency, FR-016/SC-003) — satisfies Constitution Principle I's per-story system-test requirement for US1 (contracts/mcp-demo-scenario-contract.md steps 0–7; depends on T014–T018)

**Checkpoint**: `make mcp-demo` is independently runnable and testable through the happy-path reads (US1 = MVP demo-able end-to-end).

---

## Phase 4: User Story 2 - Path-scoped authorization boundary demonstration (Priority: P2)

**Goal**: The demo visibly proves `payments-agent` is denied a `reporting/*` secret.

**Independent Test**: With `payments-agent` onboarded and its session open, request `reporting/quarterly-report-key` over MCP and verify the call is denied (no value), narrated as a passing step.

### Implementation for User Story 2

- [X] T020 [US2] Implement the `denied-reporting` step in `kind/scripts/mcp-demo.sh` — on the SAME payments MCP session, `agentkeeper_secret_get {path: reporting/quarterly-report-key}`, assert `isError=true` / `authorization_denied` / no value (contracts/mcp-demo-scenario-contract.md step 8; FR-006; depends on T014)
- [X] T021 [US2] Narrate the denial as an expected **passing** step (`✓ denied-reporting (authorization_denied — expected)`), distinct from a demo failure, in `kind/scripts/mcp-demo.sh` (FR-015/SC-005; contracts/mcp-demo-scenario-contract.md §Pass/fail semantics; depends on T020)

### Tests for User Story 2

- [X] T022 [P] [US2] Write kind system test `tests/system/kind/us2_mcp_demo_denial_test.go` (`//go:build kind`) asserting: with `payments-agent` onboarded and its MCP session open, `agentkeeper_secret_get {path: reporting/quarterly-report-key}` is denied (`isError=true`, `authorization_denied`, no secret value returned) and the demo script reports the denial as a **passing** step rather than a failure — satisfies Constitution Principle I's per-story system-test requirement for US2 (contracts/mcp-demo-scenario-contract.md step 8; FR-006/FR-015/SC-005; depends on T014, T020, T021)

**Checkpoint**: US1 + US2 both independently testable — allowed reads still pass, denial is now demonstrated.

---

## Phase 5: User Story 3 - Access revocation with verified enforcement (Priority: P3)

**Goal**: Revoke the payments-agent's API key and prove the previously-working read is now blocked, fast enough to present live.

**Independent Test**: After a successful `payments/db-password` read, revoke the API key, wait for the revalidation window, retry the identical MCP read, and verify it now fails with `identity_invalid`.

### Implementation for User Story 3

- [X] T023 [US3] Implement the `revoke-key` step in `kind/scripts/mcp-demo.sh` — BFF `DELETE /api/users/{paymentsId}/api-keys/{keyId}`, assert `204` (contracts/mcp-demo-scenario-contract.md step 10; FR-008; depends on T012, T015)
- [X] T024 [US3] Implement the `await-blocked` step in `kind/scripts/mcp-demo.sh` — poll the SAME MCP session's `agentkeeper_secret_get {path: payments/db-password}` up to `MCP_DEMO_REVOKE_WAIT_S`, assert `identity_invalid` / no value within ~5s, narrated as **passing** (contracts/mcp-demo-scenario-contract.md step 11; FR-009/FR-011/FR-017/SC-004; edge case "Revocation not yet propagated"; depends on T023, T014)
- [X] T025 [US3] Implement the `mcp-close-payments` step — graceful stdin close of the persistent session in `kind/scripts/mcp-demo/lib.sh` (`mcp_close`) invoked from `kind/scripts/mcp-demo.sh`, ensuring the async audit emitter drains before exit (contracts/mcp-demo-scenario-contract.md step 12; contracts/mcp-stdio-contract.md §Session teardown; depends on T024)
- [X] T026 [P] [US3] Extend `kind/scripts/e2e/render-check.sh`'s `e2e/mcp-demo` assertion (T007) to also confirm `deploy/kustomize/dev/kind/configs/secret-broker-config.yaml` (base) still renders `"60s"` — production-default non-leakage (FR-012/SC-007; depends on T005, T007)

### Tests for User Story 3

- [X] T027 [P] [US3] Write kind system test `tests/system/kind/us3_mcp_demo_revocation_test.go` (`//go:build kind`) asserting: after a successful `payments/db-password` read, revoking the `payments-agent`'s API key and retrying the identical MCP `agentkeeper_secret_get` on the SAME session fails with `identity_invalid` within `MCP_DEMO_REVOKE_WAIT_S` (~5s); and the base (production) `deploy/kustomize/dev/kind/configs/secret-broker-config.yaml` still renders `identity.revalidation_interval: "60s"` (FR-012/SC-007 non-leakage) — satisfies Constitution Principle I's per-story system-test requirement for US3 (contracts/mcp-demo-scenario-contract.md steps 10–12; FR-008/FR-009/FR-011/FR-017/SC-004; depends on T023, T024, T025, T026)

**Checkpoint**: US1 + US2 + US3 all independently testable — revocation-to-blocked transition is demonstrated and production defaults are proven unaffected.

---

## Phase 6: User Story 4 - Live audit-trail inspection via the Operator Dashboard (Priority: P4)

**Goal**: Every access/denial/revocation/blocked moment is inspectable through the Dashboard BFF audit query (and, presenter-driven, in the Dashboard UI).

**Independent Test**: After the access/denial/revocation steps, query `GET /api/audit/events` through the dashboard and confirm the corresponding events appear with correlation identifiers; confirm the same events are visible in the Dashboard UI Audit tab.

### Implementation for User Story 4

- [X] T028 [P] [US4] Add a `GET /api/audit/events` polling helper (window `now-2m`..`now+2m`, bounded retry budget) to `kind/scripts/mcp-demo/lib.sh` (or extend `kind/scripts/e2e/lib.sh`) per contracts/audit-verification-contract.md §Query shape (depends on T008)
- [X] T029 [US4] Implement the `audit-access-pair` step in `kind/scripts/mcp-demo.sh` — assert A1 (`secret.access`/success/`payments/db-password`), A2 (`secret.access`/success/`payments/api-token`), A3 (`secret.access.denied`/denied/`reporting/quarterly-report-key`) (contracts/mcp-demo-scenario-contract.md step 9; contracts/audit-verification-contract.md §Assertion A; FR-007/FR-021; depends on T028, T016, T020)
- [X] T030 [US4] Implement the `audit-revocation-pair` step in `kind/scripts/mcp-demo.sh` — assert B1 (`apikey.revoked`, session-manager) and B2 (`mcp.identity.revoked`, secret-broker, `actor_id`=payments) (contracts/mcp-demo-scenario-contract.md step 13; contracts/audit-verification-contract.md §Assertion B; FR-010/FR-021; depends on T028, T025, T023)
- [X] T031 [US4] Add the Dashboard UI callout narration after the `audit-access-pair` and `audit-revocation-pair` steps ("open the Dashboard Audit view and look for…") in `kind/scripts/mcp-demo.sh` (FR-021; US4 Acceptance Scenario 3; depends on T029, T030)

### Tests for User Story 4

- [X] T032 [P] [US4] Write kind system test `tests/system/kind/us4_mcp_demo_audit_trail_test.go` (`//go:build kind`) asserting: querying `GET /api/audit/events` through the dashboard BFF after the access/denial steps returns A1/A2/A3 (`secret.access` success ×2, `secret.access.denied`) each with a non-empty correlation identifier; and after revocation returns B1 (`apikey.revoked`) and B2 (`mcp.identity.revoked`, `actor_id`=payments) — satisfies Constitution Principle I's per-story system-test requirement for US4 (contracts/mcp-demo-scenario-contract.md steps 9, 13; contracts/audit-verification-contract.md §Assertions A/B; FR-007/FR-010/FR-021; depends on T029, T030, T031)

**Checkpoint**: US1–US4 all independently testable — the full access/denial/revocation/blocked story is now provable both programmatically and (presenter-driven) visually.

---

## Phase 7: User Story 5 - Presenter documentation and doc-parity (Priority: P5)

**Goal**: A presenter unfamiliar with the feature can run and narrate the whole scenario from a walkthrough doc, and the seed reference copy stays in sync with the deployed seed source.

**Independent Test**: A new presenter follows `docs/mcp-demo.md` and successfully runs/narrates the scenario; `examples/data/seeds.yaml` and `deploy/kustomize/dev/kind/seeds.yaml` contain the identical demo entries.

### Implementation for User Story 5

- [X] T033 [P] [US5] Mirror the 3 demo secrets into `examples/data/seeds.yaml` (doc-parity reference copy) (contracts/demo-overlay-contract.md §3; FR-020/SC-008; depends on T006)
- [X] T034 [US5] Add a doc-parity assertion (extend `kind/scripts/e2e/render-check.sh` or the existing seed-parity check) comparing the demo entries in `deploy/kustomize/dev/kind/seeds.yaml` vs `examples/data/seeds.yaml` (SC-008; depends on T033, T007)
- [X] T035 [P] [US5] Write `docs/mcp-demo.md` — presenter walkthrough mirroring `docs/kind.md` §4 / `docs/e2e.md` style: copy-paste commands, expected output per step, explicit Dashboard UI Audit-view guidance at the denial/audit/revocation/blocked steps (FR-019; US5 Acceptance Scenarios 1–2; depends on T009–T031, quickstart.md)

### Tests for User Story 5

- [X] T036 [P] [US5] Write kind system test `tests/system/kind/us5_mcp_demo_doc_parity_test.go` (`//go:build kind`), mirroring `tests/system/kind/us_e2e_doc_parity_test.go`'s cross-reference pattern, asserting: the 3 demo secret entries in `deploy/kustomize/dev/kind/seeds.yaml` and `examples/data/seeds.yaml` are identical (SC-008); and `docs/mcp-demo.md` exists, is non-empty, and references each of the US1–US4 kind test files (T019, T022, T027, T032) by name for operator discoverability — satisfies Constitution Principle I's per-story system-test requirement for US5 (contracts/demo-overlay-contract.md §3; FR-019/FR-020/SC-008; depends on T033, T034, T035)
- [X] T037 [US5] Fresh-reader dry run of `docs/mcp-demo.md`: have someone who did not build this feature follow the walkthrough doc cold (no prior context beyond the doc itself), attempt to run and narrate the full scenario, and record any friction points encountered; confirm they can complete the scenario on this attempt using only the doc, per spec.md SC-006 — fix any doc wording/ordering gaps found directly in `docs/mcp-demo.md` (not a scope-open task: fixes are limited to `docs/mcp-demo.md` content only) (spec.md SC-006; US5 Acceptance Scenario 1; depends on T035)

**Checkpoint**: All five user stories are independently functional and documented.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Automated regression coverage and final verification across all stories.

- [X] T038 Security pass over `kind/scripts/mcp-demo.sh` and `kind/scripts/mcp-demo/lib.sh` — confirm the raw API key, credential secret, and MCP session token are never written to stdout/stderr/files (contracts/make-target-contract.md §Security; depends on T012, T014, T025). **Completion note**: PASS — no `set -x`, no `curl -v`, secrets held in shell vars only; success paths print `clientId`/`keyId`/correlation IDs and decoded secret `size=` only. Fixed one failure-path gap: `step_fail` now redacts `.key`/`.secret` JSON fields via `redact_sensitive_body` before printing HTTP response bodies.
- [X] T039 Run the full `quickstart.md` validation pass — `make mcp-demo` twice (idempotency), the offline render gate (`kustomize build deploy/kustomize/e2e/mcp-demo`), and `make test-kind` — **scope is capped to running the quickstart and reporting any drift found**; do NOT fix drift inline as part of this task — file any needed fix as a new, separately file-scoped task instead (depends on T017, T034, T019, T022, T027, T032, T036). **Completion note**: `make mcp-demo` run 1 exit 0 (~45s), run 2 exit 0 (~28s); render gate exit 0; `kustomize build` exit 0. `make test-kind` exit 2 (40m package timeout) — see Phase 8 report for drift + failure detail. **Follow-up (post-T039)**: `quickstart.md` drift fixed (preflight/onboard/audit step labels, `mcp-close-payments` step, kind test file names); `verify-seeds` fixed to wait for an in-flight Job and accept GC'd Jobs when demo secrets persist on the broker PVC; `ensure_mcp_demo_broker_config` restores the demo 5s `revalidation_interval` (with rollout restart) when prior kind tests re-applied `dev/kind` — resolves US1–US4 `make test-kind` isolation failures.
- [X] T040 [P] Cross-link the new demo from `docs/e2e.md` / `docs/kind.md` where they enumerate available demos, per the existing doc-parity convention (depends on T035). **Completion note**: added cross-links in `docs/e2e.md` intro, `docs/kind.md` intro + §2 demo block + §10 make-target table.
- [X] T041 Run and confirm all five Delivery Workflow quality gates pass end-to-end: `make fmt`, `make lint`, `make test`, `make test-system`, and `make vulncheck` (or this repo's equivalent combined invocation, e.g. `make fmt lint test test-system vulncheck`) — per the constitution's Delivery Workflow & Quality Gates section; feature is not complete until all five are green (depends on T038, T039). **Completion note**: all five gates green — fmt 0, lint 0 issues, test 0 (~12m), test-system 0 (~12m), vulncheck 0 ("No vulnerabilities found").
- [X] T042 [P] Guard FR-014 ("MUST NOT introduce any new secret-write API on the broker"): run a quick sanity check (e.g. `git diff`/`grep` over the secret-broker's route registration for this feature's changes) confirming no new write/mutating secret endpoint was added to the broker; record the result inline in this task's completion note (low-ceremony, no new test file required) (spec.md FR-014; depends on T008, T012). **Completion note**: `git log 66a484e..HEAD --stat -- 'internal/broker/**'` → empty (zero broker changes in feature commits); `grep -n 'r\.\(Post\|Put\|Delete\|Patch\)' internal/broker/transport/http/routes.go internal/broker/transport/mcp/server.go` → only pre-existing `r.Post("/v1/secrets/access", handler.SecretAccess)` (read path, not write). **FR-014 guard: PASS — no new broker write/mutating secret endpoint introduced.**

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately.
- **Foundational (Phase 2)**: Depends on Setup completion — BLOCKS all user stories.
- **User Stories (Phase 3–7)**: All depend on Foundational (Phase 2) completion.
  - Within this feature the stories are **narratively sequential** (one persistent MCP session threads through US1 → US2 → US3, and US4's audit assertions read back US1–US3's events), so they are implemented **in priority order** (P1 → P2 → P3 → P4 → P5) rather than staffed fully in parallel. US5 (docs/doc-parity) is the only story whose file-level work (T033, T035) has no code dependency on the others' *files*, though its walkthrough content depends on their final behavior.
- **Polish (Phase 8)**: Depends on all desired user stories being complete.

### User Story Dependencies

- **US1 (P1)**: Starts after Foundational. No dependency on other stories — this is the MVP. Its per-story kind test (T019) depends only on US1's own implementation tasks.
- **US2 (P2)**: Starts after US1's `mcp-open-payments` (T014) exists (reuses the same open session per research Decision 2); independently testable as its own pass/fail step. Its per-story kind test (T022) depends only on US2's own implementation tasks (T019–T021).
- **US3 (P3)**: Starts after US1's successful read (T015) and Foundational onboarding (T012); independently testable as its own revoke → blocked sequence. Its per-story kind test (T027) depends only on US3's own implementation tasks (T023–T026).
- **US4 (P4)**: Starts after US2's denial (T020) and US3's revocation/blocked (T023–T025) have produced the events it queries; independently testable via the BFF audit query alone. Its per-story kind test (T032) depends only on US4's own implementation tasks (T029–T031).
- **US5 (P5)**: Seed-mirror (T033) only depends on Foundational (T006); the walkthrough doc (T035) depends on the final narration text of all prior stories. Its per-story kind test (T036) depends on T033–T035; the fresh-reader dry run (T037) depends on T035.

### Within Each User Story

- Steps are added to `kind/scripts/mcp-demo.sh` in scenario order (contracts/mcp-demo-scenario-contract.md); because most story tasks edit the same file sequentially, they are intentionally **not** marked `[P]` against each other.
- Story complete (checkpoint) before moving to the next priority.

### Parallel Opportunities

- Setup: T002 and T003 (different files) can run in parallel once T001 exists.
- Foundational: T004, T005, T006 (three different files: overlay kustomization, overlay config, seed source) can run in parallel; T008 (separate `lib.sh` functions) can proceed in parallel with T004–T007.
- US1: T019 (new test file) can run in parallel with other US1 work once T014–T018 land.
- US2: T022 (new test file) can run in parallel with other US2 work once T020–T021 land.
- US3: T026 (render-check assertion, different file) can run in parallel with T023–T025 (`mcp-demo.sh`/`lib.sh`); T027 (new test file) can run in parallel once T023–T026 land.
- US4: T028 (helper lib) can start in parallel with US1–US3 implementation once T008 lands, since it lives in a different file; T032 (new test file) can run in parallel once T029–T031 land.
- US5: T033 and T035 (different files) can run in parallel; T036 (new test file) can run in parallel once T033–T035 land.
- Polish: T040 (docs cross-links) and T042 (FR-014 guard check) can run in parallel with T038/T039/T041.

---

## Parallel Example: Foundational Phase

```bash
# Launch independent-file Foundational tasks together:
Task: "Create deploy/kustomize/e2e/mcp-demo/kustomization.yaml"
Task: "Create deploy/kustomize/e2e/mcp-demo/configs/secret-broker-config.yaml"
Task: "Append 3 demo secrets to deploy/kustomize/dev/kind/seeds.yaml"
```

## Parallel Example: User Story 5

```bash
Task: "Mirror the 3 demo secrets into examples/data/seeds.yaml"
Task: "Write docs/mcp-demo.md presenter walkthrough"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL — bring-up, seeding, onboarding, MCP transport)
3. Complete Phase 3: User Story 1 (happy-path allowed reads)
4. **STOP and VALIDATE**: `make mcp-demo` exits 0 through the read-api-token step
5. Demo the MVP live if ready

### Incremental Delivery

1. Setup + Foundational → bring-up/seed/onboard/MCP-transport all work
2. Add US1 → validate independently → demo-able MVP (allowed reads)
3. Add US2 → validate independently → demo now proves the denial
4. Add US3 → validate independently → demo now proves revocation → blocked
5. Add US4 → validate independently → demo now proves the audit trail
6. Add US5 → walkthrough doc + seed doc-parity → demo is presentable by someone else
7. Polish → security pass + quickstart-drift check + doc cross-links + full quality-gate run (`make fmt lint test test-system vulncheck`) + FR-014 guard check

### Sequential Delivery Note

Because all five stories narrate a **single persistent MCP session** and a **single ordered script**, this feature is best delivered sequentially by priority (not split across parallel developers) even though individual tasks within a phase can be parallelized by file.

---

## Notes

- `[P]` tasks = different files, no dependencies on incomplete same-file work.
- `[Story]` label maps task to specific user story for traceability.
- No new application/domain code is introduced (plan.md Technical Context) — "implementation" here means Bash orchestration, one Kustomize overlay, seed YAML, five Go system tests (one per user story), and one doc.
- Each user story phase (US1–US5) carries its own `//go:build kind` system test (T019, T022, T027, T032, T036) per Constitution Principle I — none are deferred to Polish.
- Verify the offline render gate and `make test-kind` pass before declaring Polish complete; Polish additionally gates on the full quality-gate run (T041: `make fmt lint test test-system vulncheck`).
- Avoid: vague tasks, same-file conflicts marked `[P]`, cross-story dependencies that would prevent a story's independent test from running as described in spec.md.
