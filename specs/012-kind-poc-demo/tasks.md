---
description: "Task list for 012-kind-poc-demo"
---

# Tasks: Kind POC Demo Experience

**Input**: Design documents from `/specs/012-kind-poc-demo/`
**Prerequisites**: `plan.md` (required), `spec.md` (required for user stories), `research.md`, `data-model.md`, `contracts/`, `quickstart.md`

**Tests**: Test tasks are MANDATORY (constitution §I — Test-First Delivery). Each user story has at least one `//go:build kind` system test plus relevant unit tests for new Go code. Tests MUST be written before implementation and MUST fail before implementation begins.

**Organization**: Tasks are grouped by user story (US1–US4) to enable independent implementation and testing. US1, US2, US3 are co-priority P1 (they form the inseparable demo unit). US4 (background port-forward) is P2 and may be deferred.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Maps task to a user story (US1–US4)
- All paths are repository-relative from `/Users/eliran.bivas/projects/personal/agentkeeper`

## Path Conventions

- Go source: `cmd/`, `internal/`, `pkg/`
- Kustomize manifests: `deploy/kustomize/`
- Kind toolchain: `kind/scripts/`
- Demo data: `examples/data/`
- System tests: `tests/system/kind/` (`//go:build kind`)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Workspace scaffolding for the new top-level directory + bookkeeping that all subsequent phases depend on.

- [X] T001 Create top-level directory `examples/data/` and add a placeholder `examples/data/.gitkeep` so the directory exists in git even before seeds.yaml lands
- [X] T002 [P] Add `examples/data/README.md` describing the directory's purpose, the YAML schema reference (link to `specs/012-kind-poc-demo/contracts/seeds-yaml-schema.md`), the `agentkeeper.io/dev-only` invariant, and the security warning (no production secrets)
- [X] T003 [P] Extend root `.gitignore` to ignore `.cache/kind/port-forward/` so background port-forward bookkeeping is never committed
- [X] T004 [P] Pre-flight verify all paths in `plan.md` §Project Structure are valid against current repo layout — run `ls -la` of every NEW/EDITED path listed and resolve any drift before any implementation task begins

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Verify the assumed HTTP API surface used by `kind/scripts/example.sh` against the current handler implementations. This is the cross-cutting blocker called out in `contracts/example-script.md` — a single mistaken field name or route would break US-1, US-3, and the final validation gate simultaneously.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T005 Verify `POST /v1/clients` handler in `internal/admin/transport/http/handler.go` accepts `displayName` (not `name`), `description`, and returns `{id, displayName, status, createdAt, updatedAt}`. Update `specs/012-kind-poc-demo/contracts/example-script.md` step 1 if any field shape differs.
- [ ] T006 [P] Verify `POST /v1/roles` handler in `internal/admin/transport/http/handler.go` accepts the documented request body and returns `{id}`. Update contract if differs.
- [ ] T007 [P] Verify `POST /v1/clients/{clientId}/roles` handler in `internal/admin/transport/http/handler.go` accepts `{roleId}`. Update contract if differs.
- [ ] T008 [P] Verify `POST /v1/clients/{clientId}/path-rules` handler in `internal/admin/transport/http/handler.go` accepts `{roleId, pathPattern, verbs}`. Update contract if differs.
- [ ] T009 [P] Verify `POST /v1/credentials` handler in `internal/session/transport/http/handler.go` accepts `{clientId}` and returns `{credentialId, clientId, secret, createdAt}`. Update contract if differs.
- [ ] T010 [P] Verify `POST /v1/sessions` handler in `internal/session/transport/http/handler.go` accepts `{clientId, secret}` and returns `{sessionId, token, expiresAt, clientId}`. Update contract if differs.
- [ ] T011 [P] Verify `POST /v1/secrets/access` handler in `internal/broker/transport/http/handler.go` accepts `Authorization: Bearer <token>` + body `{path}` and returns `{value (base64), correlationId}`. Confirm the error codes the broker emits when path is unknown vs. unauthorised (so the example-script.md "secret missing vs auth denied" distinction is implementable).
- [ ] T012 Verify `GET /v1/events?session_id=<token>` handler in `internal/auditor/transport/http/handler.go` returns at least the documented JSON shape, OR — if no such endpoint exists — update `contracts/example-script.md` step 8 with the actual auditor query surface (and reflect any change in `docs/kind.md` §4).
- [ ] T013 Snapshot every contract update from T005–T012 into a short delta note appended to `specs/012-kind-poc-demo/contracts/example-script.md` (so reviewers can see exactly which fields differ from the spec-time draft).

**Checkpoint**: Foundation ready — every HTTP shape used by US-1, US-3, and the validation gate is verified against current production code.

---

## Phase 3: User Story 2 — Pre-seeded demo secret (Priority: P1) 🎯 MVP

**Goal**: A fresh `make kind-up` produces a broker capable of serving `demo/example` to an authorised caller, with the encryption-at-rest invariant preserved through the seeding path.

**Independent Test**: After `make kind-up`, `kubectl get job/secret-seeder -n agentkeeper` reports `Complete=True`, and a direct authorised `POST /v1/secrets/access` (with `path: demo/example`) returns 200 with a non-empty base64 value that decodes to the configured seed value. The file `/var/lib/agentkeeper/secrets/demo/example` on the broker pod begins with the encrypted-format version byte (`0x02`) and does NOT contain plaintext.

**Why US-2 is implemented first**: US-1 (the demo orchestrator) and US-3 (the doc) both depend on the seeded secret existing. Without US-2, US-1 always fails at step 7 (read-secret) and US-3's curl walkthrough fails at the same step. US-2 is the dependency that unblocks the rest.

### Tests for User Story 2 (write FIRST, verify FAIL)

- [ ] T014 [P] [US2] Create unit test `cmd/secret-seeder/seeds_test.go` covering: `EMPTY_SEED_LIST`, `DUPLICATE_PATH`, `INVALID_PATH`, `MISSING_VALUE`, `BOTH_VALUES`, `INVALID_BASE64`, `VALUE_TOO_LARGE`, valid `value` path, valid `value_base64` path
- [ ] T015 [P] [US2] Create unit test `cmd/secret-seeder/config_test.go` covering: flag parsing, env-var override, every error code from `contracts/seeder-cli.md` (`BASE_DIR_INVALID`, `KEY_FILE_INVALID`, `SEEDS_FILE_MISSING`, `INVALID_LOG_LEVEL`, `INVALID_LOG_ENCODING`)
- [ ] T016 [P] [US2] Create unit test `cmd/secret-seeder/main_test.go::TestSeederNeverLogsValue` enforcing the security invariant from `contracts/seeder-cli.md` §"Log shape" — no log event ever carries a `value` field
- [ ] T017 [P] [US2] Create unit test `cmd/secret-seeder/main_test.go::TestSeederIdempotentOverwrite` — running seeder twice on the same base dir + key results in identical readable values and Job exit 0 both times (R7)
- [ ] T018 [P] [US2] Create system test `tests/system/kind/us2_seed_job_test.go` (`//go:build kind`) asserting: (a) `Job/secret-seeder` reaches `Complete=True` within 60s of `kind-up`, (b) a direct broker-pod `cat` shows the file's first byte is `0x02` and plaintext does not appear, (c) re-running `kubectl apply -k deploy/kustomize/dev/kind/` re-runs the Job and exits Complete
- [ ] T019 [P] [US2] Create system test `tests/system/kind/us2_seed_job_test.go::TestSeedJobFailedDiagnostic` — corrupt the encryption-key Secret, re-run the Job, assert `kind-wait` emits the `seed-job-failed` diagnostic class with the documented `next:` hint

### Implementation for User Story 2

- [ ] T020 [US2] Create `cmd/secret-seeder/seeds.go` defining `SeedSpec` and `SeedEntry` structs (yaml tags), the `LoadSeeds(path) (*SeedSpec, error)` loader using `gopkg.in/yaml.v3`, and the validator that returns the error codes T014 asserts. Reuse `pkg/secret.ValidName` for path validation. Make T014 PASS.
- [ ] T021 [US2] Create `cmd/secret-seeder/config.go` defining `SeederConfig` with `viper` binding, flag definitions, env-var prefix `AGENTKEEPER_SEEDER_`, and the validator returning the error codes T015 asserts. Make T015 PASS.
- [ ] T022 [US2] Create `cmd/secret-seeder/main.go`: wires logger (`zap`), loads config, loads seeds, instantiates `pkg/secret.FileProvider` with `WithEncryptionKeyFile(...)`, iterates seeds in order calling `provider.Write(ctx, path, value)`, emits the four log events from `contracts/seeder-cli.md` §"Log shape", propagates exit codes 0/64/65/70/78 per the contract. Make T016 + T017 PASS.
- [ ] T023 [US2] Add `secret-seeder` Dockerfile stage to `Dockerfile`: copy the binary from the `builder` stage into a `FROM scratch` stage with the same non-root UID 65534 the broker uses; set `ENTRYPOINT ["/secret-seeder"]`
- [ ] T024 [US2] Add `docker-build-seeder` target to `Makefile` (mirrors existing `docker-build-broker`); add it to the `docker-build` aggregate target; add the `secret-seeder:latest` build line to `kind-build`; add `kind load docker-image secret-seeder:latest --name $(KIND_CLUSTER_NAME)` to `kind-load`. Also add `build-seeder` Go-binary target to `build` aggregate.
- [ ] T025 [US2] Create `examples/data/seeds.yaml` with the reference content from `contracts/seeds-yaml-schema.md` §"Reference example" (at minimum the `demo/example` entry that US-1 reads)
- [ ] T026 [US2] Create `deploy/kustomize/dev/kind/seed-job.yaml` defining the `Job/secret-seeder`: mount `secret-broker-secrets` PVC at `/var/lib/agentkeeper/secrets` (rw), `secret-broker-encryption-key` Secret at `/etc/agentkeeper/keys/encryption.key` (ro), the soon-to-be-generated `secret-seeder-seeds` ConfigMap at `/etc/agentkeeper/seeds/seeds.yaml` (ro). Container runs as UID 65534 with the same `securityContext` baseline as the broker. Apply `agentkeeper.io/dev-only: "true"` label per FR-016. Set `backoffLimit: 2` so the Job retries on transient PVC mount races.
- [ ] T027 [US2] Edit `deploy/kustomize/dev/kind/kustomization.yaml`: (a) add `seed-job.yaml` to `resources:`, (b) add a `configMapGenerator` entry named `secret-seeder-seeds` sourcing `../../examples/data/seeds.yaml` as `seeds.yaml` (use relative path that resolves correctly from the kustomization file location — verify with `kustomize build` before T029). Keep `disableNameSuffixHash: true` so the Job mount reference is stable.
- [ ] T028 [US2] Edit `kind/scripts/wait.sh`: append the sixth ordered-readiness step calling `kubectl wait --for=condition=complete --timeout=60s job/secret-seeder -n $(KB_NAMESPACE)`. On failure, emit the diagnostic with `reason: seed-job-failed` and `next: kubectl --context kind-$(KIND_CLUSTER_NAME) -n $(KB_NAMESPACE) logs job/secret-seeder`. Wire into the existing FR-026 label-correctness post-check ordering so it runs after pod-readiness but before the function returns. Make T018 + T019 PASS.
- [ ] T029 [US2] Run `make kind-down && make kind-up && make kind-status` locally; confirm the seed Job reaches `Complete=True` and `kubectl exec deploy/secret-broker -- xxd /var/lib/agentkeeper/secrets/demo/example | head -1` shows the `0x02` first byte (manual verification of the encryption invariant — documented in plan.md §Validation Gate #4)

**Checkpoint**: US-2 complete. The cluster always produces a seeded `demo/example` secret on bring-up. US-1 and US-3 can now read it.

---

## Phase 4: User Story 1 — One-command end-to-end demo (Priority: P1) 🎯 MVP

**Goal**: A single `make kind-example` invocation drives the full register → role+rule → credentials → session → secret-read → audit-verify flow against port-forwarded endpoints, exits 0 in ≤30s.

**Independent Test**: With US-2 complete, port-forwards active, run `make kind-example`. Expect exit 0, ≤30s duration, and the documented step boundary sequence on stdout ending with `kind-example: ✓ all steps complete`.

### Tests for User Story 1 (write FIRST, verify FAIL)

- [ ] T030 [P] [US1] Create system test `tests/system/kind/us1_example_e2e_test.go` (`//go:build kind`) `TestExampleScriptHappyPath` asserting full happy path: bring up cluster (if not present), start background port-forwards, run `bash kind/scripts/example.sh`, assert exit 0 + every `✓ <step>` line present + final summary line
- [ ] T031 [P] [US1] Create system test `tests/system/kind/us1_example_e2e_test.go::TestExampleScriptPreflightFailsWithoutPortForward` asserting: with no port-forwards, the script exits 2 within 5s and prints the documented `next: make kind-port-forward` diagnostic (FR-003)
- [ ] T032 [P] [US1] Create system test `tests/system/kind/us1_example_e2e_test.go::TestExampleScriptDistinguishesSecretMissing` — manually delete the seeded file inside the broker pod, run the script, assert exit 1 with `secret_not_found` diagnostic (NOT `authorization_denied`) per US-1 acceptance scenario 3
- [ ] T033 [P] [US1] Create system test `tests/system/kind/us1_example_e2e_test.go::TestExampleScriptIdempotent` — run the script twice in succession, assert both runs exit 0 and produce distinct fresh client/role IDs each time (FR-005)

### Implementation for User Story 1

- [ ] T034 [US1] Edit `kind/scripts/preflight.sh` adding a `check_jq` function (called after `check_kubectl`) that emits the per-OS install hint from `research.md` R8 and exits 127 if `jq` is absent. Also add `check_curl` for completeness.
- [ ] T035 [US1] Create `kind/scripts/example.sh` implementing the eight-step orchestrator per `contracts/example-script.md`: env defaults, preflight (four `/healthz` `--ipv6` probes + `jq` check), `set -euo pipefail`, one bash function per step, the `▶`/`✓`/`✗` stdout pattern, the failure-mode diagnostic block including the `secret_not_found` vs `authorization_denied` distinction (FR-004, US-1 acc #3). Source `kind/scripts/lib.sh` for shared helpers. Honour `EXAMPLE_TIMEOUT_S` with a wrapping `timeout` invocation. Make T030/T031/T032/T033 PASS.
- [ ] T036 [US1] Add `make kind-example` target to `Makefile` invoking `bash kind/scripts/example.sh` with the four `KIND_PORT_*` env vars exported (matches the `KIND_ENV` block of existing targets). Add to the `.PHONY` list. Document the dependency-free contract — MUST NOT depend on any other `kind-*` target (FR-025).
- [ ] T037 [US1] Run `make kind-example` locally against the running cluster from T029 (with `make kind-port-forward` in another terminal) and confirm wall-clock ≤30s (SC-001) plus exit 0

**Checkpoint**: US-1 complete. The full demo runs in one command.

---

## Phase 5: User Story 3 — Documented demo flow that actually works (Priority: P1)

**Goal**: `docs/kind.md` §4 curl blocks match the implementation exactly; doc and script cross-reference each other.

**Independent Test**: Copy-paste each curl block from the updated `docs/kind.md` §4 verbatim into a shell against the port-forwarded cluster. Every command returns 2xx; final secret read returns the seeded `demo/example` value.

### Tests for User Story 3 (write FIRST, verify FAIL)

- [ ] T038 [P] [US3] Create system test `tests/system/kind/us3_doc_parity_test.go` (`//go:build kind`) `TestDocSection4Parity` that: parses every `curl` invocation from `docs/kind.md` §4 ("Walk the full HTTP demo"), executes each in order against the port-forwarded cluster, asserts each returns 2xx, and asserts the final secret-read returns a value decoding to non-empty bytes
- [ ] T039 [P] [US3] Create system test `tests/system/kind/us3_doc_parity_test.go::TestDocStepsMatchScriptSteps` ensuring every step name present in `kind/scripts/example.sh` stdout output is referenced in `docs/kind.md` §4 prose (cross-reference invariant — FR-007, FR-008)

### Implementation for User Story 3

- [ ] T040 [US3] Rewrite `docs/kind.md` §4 ("Walk the full HTTP demo") with the verified API shapes from T005–T012: correct `displayName` field, correct nested `/v1/clients/{id}/roles` and `/v1/clients/{id}/path-rules` routes, correct `/v1/credentials` and `/v1/sessions` shapes, correct `POST /v1/secrets/access` body, correct auditor query. Cross-reference `kind/scripts/example.sh` as the canonical executable form (FR-007).
- [ ] T041 [US3] Add a top-of-script comment block to `kind/scripts/example.sh` cross-referencing `docs/kind.md` §4 as the explanatory form (FR-008). Make T038 + T039 PASS.
- [ ] T042 [P] [US3] Edit `docs/kind.md` §1 (Prerequisites): add `jq` to the tool table with `brew install jq` reference; add a prominent macOS callout about Docker Desktop ≥ 4 GiB allocated memory (FR-031); link to `kind-port-forward-bg` once US-4 lands (or add a TODO if US-4 deferred)
- [ ] T043 [P] [US3] Edit `docs/kind.md` §6 (Troubleshooting matrix) to add the `seed-job-failed` diagnostic class with cause ("seed Job did not reach Complete=True — usually a corrupt encryption-key Secret or invalid seeds.yaml") and first-step recovery (`kubectl --context kind-agentkeeper -n agentkeeper logs job/secret-seeder`)
- [ ] T044 [P] [US3] Edit `docs/kind.md` §10 (Make-target reference) to list `kind-example` in the "contributor daily" table. Add `kind-port-forward-bg`/`kind-port-forward-stop` in the same table once US-4 lands (or add a TODO row).

**Checkpoint**: US-3 complete. The doc is reliable; the demo flow is dual-sourced (script + doc, both authoritative for their format).

---

## Phase 6: User Story 4 — Background-friendly port-forward variant (Priority: P2)

**Goal**: `make kind-port-forward-bg` / `make kind-port-forward-stop` provide scripted-friendly port-forward lifecycle without regressing the existing foreground supervisor.

**Independent Test**: `make kind-port-forward-bg` returns control in ≤5s with `/healthz` 2xx on all four ports; `make kind-port-forward-stop` reaps all children leaving zero orphan listeners (verifiable by `lsof`).

### Tests for User Story 4 (write FIRST, verify FAIL)

- [ ] T045 [P] [US4] Create system test `tests/system/kind/us4_port_forward_bg_test.go` (`//go:build kind`) `TestPortForwardBgStartStopHappyPath` — start bg, assert PIDs file + log files + all four `/healthz` 2xx within 10s; stop bg, assert PIDs file removed + zero processes from the recorded PIDs alive + no listener on the four host ports
- [ ] T046 [P] [US4] Create system test `tests/system/kind/us4_port_forward_bg_test.go::TestPortForwardBgRefusesDoubleStart` — start bg, attempt to start bg again, assert second invocation exits 1 with diagnostic pointing at `kind-port-forward-stop`; cleanup
- [ ] T047 [P] [US4] Create system test `tests/system/kind/us4_port_forward_bg_test.go::TestPortForwardBgRefusesPortCollision` — bind one of the four ports with a stub listener, attempt to start bg, assert exit 1 with diagnostic naming the conflicting port; cleanup stub + bg
- [ ] T048 [P] [US4] Create system test `tests/system/kind/us4_port_forward_bg_test.go::TestPortForwardStopIdempotent` — call stop when no bg is running, assert exit 0 + the documented "no background forwards running, no-op" message
- [ ] T049 [P] [US4] Create system test `tests/system/kind/us4_port_forward_bg_test.go::TestPortForwardStopHandlesDeadPIDs` — start bg, manually `kill -9` one child, then run stop, assert exit 0 with no error on the dead PID (FR-022 idempotency clause)
- [ ] T050 [P] [US4] Create system test `tests/system/kind/us4_port_forward_bg_test.go::TestForegroundPortForwardUnchanged` regression check — invoke the existing `kind/scripts/port-forward.sh`, send `SIGINT` after readiness, assert clean shutdown matching the previous-release behaviour (FR-024, SC-006)

### Implementation for User Story 4

- [ ] T051 [US4] Create `kind/scripts/port-forward-bg.sh` implementing `contracts/make-targets-delta.md` §`kind-port-forward-bg`: refuse double-start, refuse port collision, create `.cache/kind/port-forward/{pids,logs/}`, fork four `kubectl port-forward` children with per-child log redirection, poll `/healthz` per port (250 ms inter-poll, 10 s total budget), cleanup-on-failure, emit the documented stdout. Source `kind/scripts/lib.sh`. Make T045/T046/T047 PASS.
- [ ] T052 [US4] Create `kind/scripts/port-forward-stop.sh` implementing the companion stop contract: idempotent, no-op message when no `pids` file, `SIGTERM` then `SIGKILL` after 300 ms, removes `.cache/kind/port-forward/` entirely, emits the documented stdout. Make T048 + T049 PASS.
- [ ] T053 [US4] Add `kind-port-forward-bg` and `kind-port-forward-stop` targets to `Makefile` (use `$(KIND_ENV)` like sibling targets); add both to the `.PHONY` list. Wire `KIND_PORT_*` overrides through.
- [ ] T054 [US4] Verify the existing `kind-port-forward` (foreground) target is untouched in Makefile and `kind/scripts/port-forward.sh`. Make T050 PASS (regression check).

**Checkpoint**: US-4 complete. Background port-forward lifecycle ships without regressing the interactive foreground supervisor.

---

## Phase 7: Polish, Cross-Cutting & Validation Gate

**Purpose**: Final cross-cutting concerns and the seven-item validation gate from `plan.md` §Validation Gate (the user's explicit completion-validation requirement from the chat).

- [ ] T055 [P] Update `docs/kind.md` §1 macOS Docker-Desktop memory note final wording (after US-3 lands) and remove any TODOs T042–T044 left for the US-4 cross-references
- [ ] T056 [P] Update root `Makefile` `clean` target to also remove `.cache/kind/` (matches T003 gitignore addition)
- [ ] T057 [P] Update `AGENTS.md` "Recent Changes" section (top of file under "Active Technologies") to include a one-liner for feature 012 — mirrors how 010-kind-up-dev recorded its delta
- [ ] T058 [P] Update `docs/kind.md` §2 ("Sixty-second smoke test") to reference `make kind-example` as the third command in the recommended smoke sequence (after `make kind-up` and `make kind-status`)
- [ ] T059 [P] Update `docs/kind.md` §3 ("Port-forward to localhost") with a sub-section describing the background variant (one paragraph + the two-command lifecycle)

### Validation Gate (MANDATORY for feature completion — plan.md §Validation Gate)

These seven gate items are first-class tasks per the user's explicit instruction. They MUST all pass before the feature is declared complete.

- [ ] T060 **Gate item 1**: `make kind-down && make kind-up && make kind-status` — confirm clean cold bring-up with all rows healthy AND the seed Job reporting `Complete=True`
- [ ] T061 **Gate item 2**: With `make kind-port-forward-bg` active, run `make kind-example` and confirm exit 0 within 30 s wall-clock with the documented step-boundary stdout (SC-001)
- [ ] T062 **Gate item 3**: Reviewer copy-paste verification — walk every curl block in the updated `docs/kind.md` §4 against the port-forwarded cluster, every command returns the documented 2xx (SC-002)
- [ ] T063 **Gate item 4**: `kubectl exec deploy/secret-broker -- xxd /var/lib/agentkeeper/secrets/demo/example | head -1` — first byte MUST be `0x02`; plaintext seed value MUST NOT appear in any line of `xxd` output (SC-004)
- [ ] T064 **Gate item 5**: `make kind-port-forward-bg && make kind-port-forward-stop && lsof -iTCP -sTCP:LISTEN -P | grep -E '8080|8081|8082|8088'` — MUST return zero matches (SC-005)
- [ ] T065 **Gate item 6a**: `make all` (= `make fmt lint test build`) MUST exit 0 (constitution §Technical Standards)
- [ ] T066 **Gate item 6b**: `make test-system` MUST exit 0 (kustomize-check + Testcontainers full suite)
- [ ] T067 **Gate item 6c**: `make vulncheck` MUST exit 0 (constitution §Delivery Workflow & Quality Gates)
- [ ] T068 **Gate item 6d**: `make test-kind` MUST exit 0 (covers the new US1/US2/US3/US4 system tests plus the existing US1–US5 of feature 010)
- [ ] T069 **Gate item 7**: Foreground `make kind-port-forward` regression check — invoke, send `SIGINT`, assert clean shutdown (covered by T050 system test, but the gate item explicitly re-verifies it as a final manual check matching FR-024 / SC-006)

**Final checkpoint**: All seven gate items green → feature is complete and the POC is demonstrable per SC-007 (under 15 minutes from clean clone to working demo).

---

## Dependencies & Execution Order

### Phase Dependencies

| Phase | Depends on | Notes |
|---|---|---|
| Phase 1 (Setup) | — | Can start immediately |
| Phase 2 (Foundational) | Phase 1 | Verifies HTTP contracts before any script/test work |
| Phase 3 (US-2 — Seed) | Phase 1 + Phase 2 | MUST be first user-story phase — unblocks US-1 and US-3 |
| Phase 4 (US-1 — Example) | Phase 3 | Needs the seeded secret to read |
| Phase 5 (US-3 — Docs) | Phase 4 | Doc + script cross-reference; script must exist before doc references it |
| Phase 6 (US-4 — Bg port-forward) | Phase 1 + Phase 2 ONLY | Independent of US-1/US-2/US-3; can run in parallel with Phase 3–5 if staffed |
| Phase 7 (Polish + Gate) | All preceding | Gate items require everything in place |

### Within Each User Story

- Tests (Phase 2.5 within each story) MUST be written and FAIL before implementation tasks begin (constitution §I)
- Within US-2: T020 (seeds.go) and T021 (config.go) before T022 (main.go); T022 before T023 (Dockerfile); T023 before T024 (Makefile + image build); T025 (seeds.yaml) before T027 (kustomization wires it); T026 + T027 before T028 (wait.sh asserts Job exists)
- Within US-1: T034 (preflight extension) before T035 (script depends on jq preflight); T035 before T036 (Make target wraps script)
- Within US-3: T040 (doc rewrite) before T041 (script cross-reference); T042/T043/T044 are parallel
- Within US-4: T051 (bg script) before T053 (Make target); T052 (stop script) before T053 (Make target wires both); T054 is independent regression check

### Parallel Opportunities

**Phase 1 (Setup)** — T002, T003, T004 parallel.

**Phase 2 (Foundational)** — T005 must run first (sets the contract authority); T006–T012 then parallel; T013 last (aggregates).

**Phase 3 (US-2 tests)** — T014, T015, T016, T017, T018, T019 all parallel (separate files).

**Phase 3 (US-2 impl)** — T020 + T021 parallel; T025 parallel with T020+T021; T026 parallel with T020+T021; rest sequential per dep graph above.

**Phase 4 (US-1 tests)** — T030, T031, T032, T033 all parallel.

**Phase 5 (US-3)** — T042, T043, T044 parallel after T040+T041.

**Phase 6 (US-4 tests)** — T045–T050 all parallel.

**Phase 6 (US-4 impl)** — T051 + T052 parallel; T053 sequential.

**Phase 7 (Polish)** — T055–T059 all parallel; T060–T069 sequential (gate items often cascade — e.g. T061 requires T060 to have run first).

### Cross-story parallel opportunity

US-4 (Phase 6) shares no code with US-1/US-2/US-3 (separate scripts, separate Makefile targets, separate tests). If two developers are available, one can pick up US-4 in parallel with the other working through Phase 3 → Phase 4 → Phase 5.

---

## Parallel Example: Phase 3 (US-2) Tests

```bash
# Launch all six US-2 test files together (all separate files, no impl yet):
Task: "Create unit test cmd/secret-seeder/seeds_test.go covering schema errors"
Task: "Create unit test cmd/secret-seeder/config_test.go covering config validation"
Task: "Create unit test cmd/secret-seeder/main_test.go::TestSeederNeverLogsValue"
Task: "Create unit test cmd/secret-seeder/main_test.go::TestSeederIdempotentOverwrite"
Task: "Create system test tests/system/kind/us2_seed_job_test.go (happy path)"
Task: "Create system test tests/system/kind/us2_seed_job_test.go::TestSeedJobFailedDiagnostic"
```

All six are expected to FAIL because none of the seeder code exists yet — that is the TDD invariant.

---

## Implementation Strategy

### MVP First (US-2 + US-1 + US-3 — all three are P1)

This feature's MVP is unusual: three user stories share P1 because they form an inseparable demo unit. The recommended sequence:

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL — blocks everything)
3. Complete Phase 3: US-2 (seeds the demo target) → STOP & VALIDATE the seed Job in isolation
4. Complete Phase 4: US-1 (the orchestrator) → STOP & VALIDATE `make kind-example` end-to-end
5. Complete Phase 5: US-3 (doc parity) → STOP & VALIDATE the doc copy-paste test
6. **MVP complete** — POC is demonstrable

### Incremental Delivery

7. Add US-4: background port-forward variant — independent of MVP, ships value to scripted/CI workflows
8. Run Phase 7 validation gate before declaring the feature done

### Solo developer (most likely path)

Follow the sequence above strictly. Each phase produces a meaningful checkpoint.

### Parallel team strategy

- Developer A: Phase 1 → Phase 2 → Phase 3 (US-2) → Phase 4 (US-1) → Phase 5 (US-3)
- Developer B (joining after Phase 2): Phase 6 (US-4) in parallel
- Both: Phase 7 gate items together

---

## Notes

- `[P]` tasks = different files, no dependencies on incomplete tasks in the same phase
- `[Story]` label maps task to specific user story for traceability against `spec.md`
- Each user story is independently completable AND testable per the constitution's TDD principle
- Verify tests fail before implementing (TDD invariant)
- Commit after each task or logical group (the `after_implement` git hook will offer this automatically)
- Stop at any checkpoint to validate the story independently
- Phase 7 gate items (T060–T069) are NOT optional — they are the user's explicit completion criteria captured in `plan.md` §Validation Gate
- Avoid: vague tasks (every task above names a file), same-file conflicts (parallel tasks operate on different files), cross-story dependencies that break independence (US-4 is fully orthogonal; US-1 + US-3 share an HTTP contract surface but are sequenced explicitly)
