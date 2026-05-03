---

description: "Task list for Dependency Audit Remediation (F1–F4)"
---

# Tasks: Dependency Audit Remediation (F1–F4)

**Input**: Design documents from `/specs/009-dependency-audit-remediation/`
**Prerequisites**: `plan.md` (required), `spec.md` (required for user stories), `research.md`, `data-model.md` (stub — hygiene PRD, no new entities), `contracts/spec-pg-version-check.md`, `quickstart.md`

**Tests**: This is a dependency-hygiene PRD. Per plan §Constitution Check Principle I PASS rationale and spec §US-1/§US-2/§US-3 "System Test Requirement", no new stored Go or shell test files are introduced. The coverage-layer mapping is:

- **US-1 (F1 + F3)** — existing `make test-unit` (bcrypt + `crypto/ssh` wrapper paths in `pkg/session/credentials/*`, `internal/session/credentials/*`, `pkg/jwtissuer/*`) + existing `make test-system` (Testcontainers suites against the bumped `alpine:3.23` runtime) are re-run against the bumped dependencies. No new test file.
- **US-2 (F2 + F4 + FR-022)** — existing `make test-system` run via the unchanged hardened `pgcontainer.Start` helper (combined log + listening-port wait, 90 s startup budget, 3-attempt outer retry, narrow `isRetryableStartErr` substring classifier) pulling `postgres:18-alpine`. No new test file; the harness literal changes only.
- **US-3 (FR-043 tripwire)** — the test artifact is the triple `(Makefile target + contract document + CI gate)` per `contracts/spec-pg-version-check.md` §11 (AC-1 clean tree, AC-2 dirty tree, AC-3 PR CI gate). The AC-1/AC-2 author-time rehearsal lives in `quickstart.md` Step 7; AC-3 runs automatically on every PR because `spec-pg-version-check` is a prerequisite of `lint` (Makefile:150) which is on the PR gate. No new stored Go/shell test file. The rehearsal MUST be executed AND MUST FAIL (target does not yet exist) before the target is implemented, per plan §Constitution Check Principle I "Test creation precedes the tripwire Makefile target (TDD for the single new behaviour)."

**Organization**: Tasks are grouped by user story and mapped to the two board-authorised PR bundles. Bundle A (F1 + F3) is self-contained across Phase 2.5 (baseline normalization — `plan.md` §"F0 — Baseline Normalization (Phase 2.5)") + Phase 3 (F1/F3 bumps), landing as a single rebase-merged PR with the Phase 2.5 and Phase 3 commits preserved (FR-051 atomicity is per-PR, not per-commit). Bundle B (F2 + F4 + F4 tripwire) spans Phases 4–6 as a single atomic PR (FR-051, SC-008): the primary sweep (Phase 4), the paired tripwire (Phase 5), and the end-to-end validation + commit (Phase 6) all land in one PR per CQ-3 Option B / FR-043 / SC-007.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: User-story tag (US1 = Bundle A / F1 + F3; US2 = Bundle B primary / F2 + F4 sweep + FR-022; US3 = Bundle B tripwire / FR-043)
- Include exact file paths and FR anchors in descriptions
- Authoritative FR → edit-surface → test-artifact mapping lives in `plan.md` §Traceability (the table at the bottom of `plan.md`). Every task below cites that row.

## Path Conventions

Single-module Go repository; four microservice packages share one `go.mod`, one `Dockerfile` (single shared `runtime` stage + four service-specific stages), and one `Makefile`. No new packages are introduced by this PRD. Edit surfaces are enumerated in `plan.md` §Project Structure (lines 91–107) and re-cited on every task below.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Pre-flight checks so the Bundle A and Bundle B runbooks in `quickstart.md` can proceed without environment drift.

- [X] T001 Pre-flight check: confirm HEAD is on branch `009-dependency-audit-remediation` cut from `main @ ef82327` with a clean working tree; confirm pinned toolchain installed via `make tools` (populates `.cache/tools/bin/` with `goimports`, `golangci-lint`, `govulncheck`, `kustomize`); confirm `rg` (ripgrep) is on `$PATH` (required by FR-042 verification and the FR-043 tripwire per `contracts/spec-pg-version-check.md` §2); confirm Docker daemon is reachable for `docker build` and Testcontainers (per `quickstart.md` §Prerequisites).

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Establish a green-gate baseline on the feature branch before any bump lands so failures introduced by Bundle A or Bundle B are unambiguously attributable to the bump rather than to pre-existing drift.

**⚠️ CRITICAL**: Every user story below assumes a green baseline. Do not start US-1 implementation until this phase is complete.

- [X] T002 Baseline green: run `make fmt && make lint && make test-unit && make test-system && make vulncheck` on the unmodified feature branch; confirm every command exits `0` and `make vulncheck` reports zero reachable CVEs (FR-060, constitution Principle I + V baseline; per `plan.md` §Risks & Mitigations row "Developer forgets to run `make vulncheck`"). If any gate fails on the baseline, STOP and escalate — Bundle A / Bundle B regressions must not be masked by pre-existing red.

**Checkpoint**: Baseline green gate satisfied — Phase 2.5 (baseline normalization) can begin.

---

## Phase 2.5: Baseline Normalization (pre-Bundle-A hygiene)

**Purpose**: Resolve the latent `go.mod` drift inherited from the
008-openbao-provider merge at `ef82327` so Phase 3's T007
`go mod tidy` step produces a clean single-direct-dep-line `go.mod`
delta against the current (post-2.5) baseline. Detected at T007
execution on Phase 3 Bundle A (feature branch HEAD `f82a355`): bare
`go mod tidy` (no version bumps, no code changes) produces a
deterministic 4-line `go.mod` diff + ~10-line `go.sum` diff because
`github.com/openbao/openbao/api/v2` and `github.com/moby/moby/api`
are classified `// indirect` in `go.mod` at `f82a355` but are
directly imported from `pkg/openbao/*.go` (12 files, including
`pkg/openbao/provider.go:19`, `pkg/openbao/auth.go:13`,
`pkg/openbao/token_lifecycle.go:12`) and `tests/system/*.go` (4
files, including `tests/system/openbao_helpers_test.go:24, :31`).
Full rationale, alternatives considered, and FR-032 compatibility
analysis are in `plan.md` §"F0 — Baseline Normalization (Phase
2.5)".

**⚠️ CRITICAL**: Phase 2.5 MUST land on the feature branch BEFORE
Phase 3 begins (see §Dependencies & Execution Order). Phase 2.5 is
**not** a standalone PR — its commit rides inside the Bundle A
rebase-merged PR alongside the Phase 3 F1/F3 commit (FR-051 per-PR
atomicity — see `plan.md` §"Bundle Sequencing & PR Shape"). Bundle
A and Bundle B remain the only two permitted PR shapes for this PRD.

- [X] T002a Phase 2.5 baseline-tidy diff-shape assertion: on the
  unmodified feature branch HEAD (`f82a355` or the current branch
  HEAD after T002), run `go mod tidy` as the sole command (no `go
  get`, no version bump). Capture the diff via
  `git --no-pager diff --stat go.mod go.sum` and
  `git --no-pager diff go.mod` and confirm the following invariants:
  (a) the `go.mod` diff contains EXACTLY two additions in the
  direct `require (` block — `github.com/moby/moby/api v1.54.1` and
  `github.com/openbao/openbao/api/v2 v2.5.1` — and EXACTLY two
  removals from the indirect `require (` block for the same two
  modules (the `// indirect` classifications); (b) NO version
  numbers change (e.g., `v2.5.1` and `v1.54.1` remain their
  `f82a355` values; the `x/crypto v0.48.0` line MUST NOT move); (c)
  NO Go source files show any diff (`git diff --stat` reports only
  `go.mod` and `go.sum`); (d) the `go.sum` diff consists of mechanical
  hash-line additions for the newly-visible transitive modules —
  expected set includes `fatih/color`, `go-test/deep`,
  `hashicorp/go-hclog`, `mattn/go-colorable`, `mattn/go-isatty` (per
  `plan.md` §Project Structure `go.sum` annotation and §"F0"
  analysis) — with no removals; (e) `go build ./...` still succeeds
  on the post-tidy tree. If ANY invariant fails (e.g., a third
  module gets promoted, or a version number changes, or a Go file
  shows a diff), STOP and escalate to the Principal Engineer with
  the full `git diff` output — Phase 2.5 is expected to be
  deterministic and any drift from the expected shape is a PE
  plan-defect bounce (per `plan.md` §"F0").
- [X] T002b Phase 2.5 baseline-tidy commit + re-baseline gates:
  after T002a confirms the expected diff shape, commit the
  normalization using the reviewable commit-message shape:

  ```
  chore(009-dependency-audit-remediation): normalize go.mod/go.sum — indirect→direct promotions from 008 merge

  - openbao/openbao/api/v2 v2.5.1: promoted indirect → direct (used from pkg/openbao/*.go and tests/system/*.go).
  - moby/moby/api v1.54.1: promoted indirect → direct (used from tests/system/openbao_helpers_test.go).
  - go.sum: transitive hash additions for the newly-visible transitives (fatih/color, go-test/deep, hashicorp/go-hclog, mattn/go-colorable, mattn/go-isatty).
  - No version changes, no Go source changes, no Dockerfile changes — pure `go mod tidy` classification correction for latent drift inherited from 008-openbao-provider merge at ef82327.
  - Phase 2.5 hygiene for Bundle A (see specs/009-dependency-audit-remediation/plan.md §"F0 — Baseline Normalization (Phase 2.5)").
  ```

  Stage ONLY `go.mod` + `go.sum` (`git add go.mod go.sum`; confirm
  `git status` reports no other staged or unstaged changes before
  `git commit`). Then re-run the baseline gates:
  `make fmt && make lint && make test-unit && make test-system && make vulncheck`;
  every command MUST exit `0` and `make vulncheck` MUST remain
  zero-CVE (SC-002 preservation — Phase 2.5 exposes 5 transitive
  `go.sum` entries that were already materially present in the
  resolved build graph; `vulncheck` already scans them). If any
  gate fails, escalate to the Principal Engineer (the Phase 2.5
  normalization is expected to be a no-op on runtime behaviour).

**Checkpoint — Phase 2.5 landed**: post-2.5 baseline is green and
the feature-branch `go.mod` direct `require (` block now lists
`openbao/openbao/api/v2` and `moby/moby/api` alongside `x/crypto`;
Phase 3 Bundle A can begin with T007's 1-line `go.mod` delta
assertion becoming physically achievable on the post-2.5 baseline.

---

## Phase 3: User Story 1 — Bundle A: F1 + F3 (Priority: P1) 🎯 MVP

**Goal**: CISO Dependency Audit reports F1 (Alpine EOL) and F3 (`golang.org/x/crypto` ≥ 2 minors behind) as RESOLVED on the next post-merge sweep against [AGE-304](/AGE/issues/AGE-304). Supply-chain posture net-positive (spec §US-1 "Why this priority").

**Independent Test**: spec §US-1 "Independent Test" (lines 53–59) — apply the Bundle A runbook on a clean `main` working tree; four runtime service images build; `make fmt`, `make lint`, `make test`, `make test-system`, `make vulncheck` all pass; `go list -m -u golang.org/x/crypto` reports no newer minor update; `git grep -n 'alpine:3\.21' Dockerfile` returns zero matches.

### Tests for User Story 1 ⚠️ (existing suites — no new test file introduced)

> **NOTE**: Per plan §Constitution Check Principle I PASS rationale and spec §US-1 "System Test Requirement" (lines 61–69), US-1 coverage is carried by the existing unit-test and Testcontainers system-test suites running against the bumped images. No new Go test file is added. The rehearsals below confirm the coverage layer is exercised end-to-end against the bumped runtime.

- [X] T003 [P] [US1] Rehearse US-1 unit-test coverage of the FR-030 consumer surfaces on the baseline BEFORE the `x/crypto` bump: `go test ./pkg/session/credentials/... ./internal/session/credentials/... ./pkg/jwtissuer/...` — confirm the bcrypt wrapper, the `crypto/ssh` wrappers, and the JWT PEM key-parsing paths (`plan.md` §Design Overview F3 "Consumer surfaces") are green; this anchors FR-061 "unit-level coverage for any behavioural change" before the `x/crypto` minor-bump touches those paths.
- [X] T004 [P] [US1] Rehearse US-1 system-test coverage on the baseline BEFORE the Bundle A bumps: `make test-system` — confirm the four Testcontainers suites (`client-auditor`, `client-admin`, `session-manager`, `secret-broker`) pass end-to-end against the unmodified runtime (spec §US-1 "System Test Requirement" lines 61–69; plan §Technical Context "Testing").

### Implementation for User Story 1

- [X] T005 [US1] FR-010: rewrite `Dockerfile:16` — `FROM alpine:3.21 AS runtime` → `FROM alpine:3.23 AS runtime` via the idempotent `sed` in `quickstart.md` §Bundle A Step 1; verify `! git grep -n 'alpine:3\.21\b' Dockerfile` and `! git grep -n 'alpine:3\.22\b' Dockerfile` both exit `0` (board-amended CQ-1 prohibits `3.22` even as an interim target; `plan.md` §Traceability row FR-010).
- [X] T006 [US1] FR-011: build all four service images via `make docker-build` (fans to `docker-build-auditor`, `docker-build-admin`, `docker-build-session`, `docker-build-broker`); confirm each resolves the shared `runtime` stage from `alpine:3.23` with no `apk add --no-cache ca-certificates tzdata` failure (`plan.md` §Design Overview F1 "Validation" + §Traceability row FR-011; research.md R-1).
- [X] T007 [US1] FR-030 + FR-032: on the post-Phase-2.5 baseline (Phase 2.5 T002b commit already landed on the feature branch), run `go get golang.org/x/crypto@latest && go mod tidy`; verify the `go.mod` delta is confined to the single direct-dep line for `golang.org/x/crypto` (expected line `:31` on the post-2.5 baseline; the stable identifier is the module name, not the line number — see `plan.md` §Project Structure `go.mod` annotation) — the change is `golang.org/x/crypto v0.48.0` → `≥ v0.50.0`; NO other `go.mod` line may change (in particular, the two promotions from Phase 2.5 — `github.com/openbao/openbao/api/v2`, `github.com/moby/moby/api` — MUST remain in the direct `require (` block unchanged; the `x/crypto` line MUST be the only delta); verify `go.sum` churn is mechanical `go mod tidy` output on transitive deps driven by the `x/crypto` version bump only (e.g., `golang.org/x/sys`, `golang.org/x/term`, `golang.org/x/net`, `golang.org/x/sync`, `golang.org/x/text`) — no unrelated module edits (`quickstart.md` §Bundle A Step 2; `plan.md` §Traceability rows FR-030 / FR-032; `plan.md` §"F0 — Baseline Normalization (Phase 2.5)"). If T007 produces a `go.mod` delta containing the two Phase-2.5 promotions alongside the `x/crypto` line, Phase 2.5 did not land — STOP and escalate to the Principal Engineer (Phase 2.5 T002b missing from history).
- [X] T008 [US1] FR-030 + SC-004 verification: run `go list -m -u golang.org/x/crypto`; confirm the printed version is `≥ v0.50.0` and the `(newer: ...)` annotation is absent (a trailing patch bump is acceptable per FR-031); no silent downgrade (`quickstart.md` §Bundle A Step 2; `plan.md` §Traceability row FR-030).
- [X] T009 [US1] FR-060 + FR-061 + SC-002 local gates: run `make fmt && make lint && make test-unit && make test-system && make vulncheck`; confirm each command exits `0`; confirm `make vulncheck` reports zero reachable CVEs against the bumped base + bumped `x/crypto` (spec §US-1 "System Test Requirement"; `quickstart.md` §Bundle A Step 3; plan §Traceability rows FR-060 + FR-061).
- [ ] T010 [US1] FR-031 escape-hatch branch (conditional — only if T009 fails on the `x/crypto` bump): pin `golang.org/x/crypto` to the nearest green minor (e.g., `go get golang.org/x/crypto@v0.49.0 && go mod tidy`); file a follow-up issue on the CISO audit tracker re-raising F3 for the failing minor (reference [AGE-304](/AGE/issues/AGE-304) and [AGE-407](/AGE/issues/AGE-407)); call out the escape-hatch exercise explicitly in the Bundle A PR body; silent downgrade is prohibited (`quickstart.md` §FR-031 escape hatch; spec §US-1 acceptance scenario 4; `plan.md` §Traceability row FR-031).
- [X] T011 [US1] SC-003 post-bump verification for Bundle A: `! git grep -n 'alpine:3\.21' Dockerfile && ! git grep -n 'alpine:3\.22' Dockerfile` — both exit `0` (spec §US-1 "Independent Test"; `quickstart.md` §Bundle A Step 1; `plan.md` §Traceability row FR-010 → SC-003).
- [X] T012 [US1] FR-051 + SC-008 atomic-PR commit (Phase 3 commit — second commit of the Bundle A rebase-merged PR; the first commit is Phase 2.5 T002b): stage and commit the Phase 3 F1/F3 diff set — `Dockerfile` (1 line at `:16`), `go.mod` (1 line — the `x/crypto` direct-dep line only; the Phase 2.5 promotions MUST already be part of T002b's commit, NOT this one), `go.sum` (transitive churn on `x/sys`/`x/term`/`x/net`/`x/sync`/`x/text` driven by the `x/crypto` bump only) — with the reviewable commit-message shape in `quickstart.md` §Bundle A Step 4; confirm no unrelated churn, no `deploy/kustomize/**` touches, no `tests/system/openbao_helpers_test.go` touches (FR-050 scope envelope; `plan.md` §Traceability row FR-051 / §"Bundle Sequencing & PR Shape" per-commit split). If T012's `go.mod` diff contains the two Phase-2.5 promotions alongside the `x/crypto` line, STOP — Phase 2.5 was not committed separately; reset and re-run Phase 2.5 (T002a/T002b) with the correct commit boundary.

**Checkpoint — Bundle A MVP**: US-1 delivered as a self-contained PR. SC-001 (F1 + F3 RESOLVED) and SC-004 (currency compliance) are satisfied after merge + the next audit sweep. Bundle B can now begin.

---

## Phase 4: User Story 2 — Bundle B primary: F2 + F4 spec sweep + FR-022 evidence alignment (Priority: P1)

**Goal**: Repository uniformly runs on `postgres:18-alpine`; `rg -c 'postgres`:`16' specs/` returns `0` across all of `specs/`; speckit-integrity gap in `specs/002-client-admin/tasks.md` T206/T207/T217 is closed by landing the code change in the same PR.

**Independent Test**: spec §US-2 "Independent Test" (lines 114–121) — apply Bundle B to a clean tree that already has Bundle A landed (or directly on `main`); verify `git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/` returns zero matches; verify `rg -c 'postgres`:`16' specs/` returns `0` across ALL of `specs/` (the five legacy files AND the seven self-reference files per T022); verify `make test-system` passes end-to-end on PG18 containers.

### Tests for User Story 2 ⚠️ (existing suite — no new test file introduced)

> **NOTE**: Per spec §US-2 "System Test Requirement" (lines 123–130), US-2 coverage is carried by the existing Testcontainers suites running against `postgres:18-alpine` via the unchanged hardened `pgcontainer.Start` helper. No new Go test file is added. The rehearsals below confirm the harness preservation invariant AND execute the PG18 system-test matrix.

- [X] T013 [P] [US2] Hardened-harness preservation read-only assertion: confirm `internal/testutil/pgcontainer/pgcontainer.go` retains (a) `wait.ForAll(wait.ForLog(...) + wait.ForListeningPort(...))` combined strategy, (b) `postgresStartupTimeout = 90 * time.Second`, (c) `postgresStartAttempts = 3` outer retry, and (d) the narrow substring-matched `isRetryableStartErr` classifier unchanged — only the image-tag literal and its three co-located comments may change in Bundle B (FR-021; `plan.md` §Design Overview F2 "Hardened wait strategy preservation" + §Traceability row FR-021).
- [X] T014 [P] [US2] Rehearse US-2 system-test coverage on the baseline BEFORE the PG18 flip: `make test-system` on the pre-Bundle-B tree — confirm every suite (`client-auditor`, `client-admin`, `session-manager`, `secret-broker`) passes end-to-end against PG16 via `pgcontainer.Start` (baseline for the FR-021 comparison; spec §US-2 "System Test Requirement" lines 123–130).

### Implementation for User Story 2

- [X] T015 [US2] FR-020 part 1 — authoritative pin: rewrite `internal/testutil/pgcontainer/pgcontainer.go:141` — `tcpostgres.Run(ctx, "postgres`:`16-alpine", …)` → `tcpostgres.Run(ctx, "postgres:18-alpine", …)` (`quickstart.md` §Bundle B Step 1; `plan.md` §Design Overview F2 "Edit surfaces" bullet 1 + §Traceability row FR-020).
- [X] T016 [US2] FR-020 part 2 — narrative refresh inside the harness: rewrite the three narrative comments in `internal/testutil/pgcontainer/pgcontainer.go:2, 22, 110` (package godoc, "cold image pull" line, `Start` godoc) from `postgres`:`16`/`postgres`:`16-alpine` → PG18 equivalents (`plan.md` §Design Overview F2 "Edit surfaces" bullet 2; `quickstart.md` §Bundle B Step 1).
- [X] T017 [P] [US2] FR-020 part 3 — co-located narrative refresh: rewrite PG16 references in the three co-located files — the comment at `tests/system/postgres_helpers_test.go:33`, the init-script comment at `deploy/postgres-init/01-create-admin-db.sh:6`, and the `docker run` example at `docs/development.md:34` — from `postgres`:`16-alpine` / `postgres`:`16 image` → `postgres:18-alpine` / `postgres:18 image` (`quickstart.md` §Bundle B Step 1; `plan.md` §Design Overview F2 "Edit surfaces" bullets 3–5).
- [X] T018 [US2] FR-020 verification — outside-`specs/` grep: `! git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/` exits `0` (SC-003; spec §US-2 acceptance scenario 1; `quickstart.md` §Bundle B Step 1; `plan.md` §Traceability row FR-020).
- [X] T019 [US2] FR-021 + SC-005 system-test matrix on PG18: `make test-system` — every suite passes end-to-end against `postgres:18-alpine` via the unchanged `pgcontainer.Start`; confirm `gen_random_uuid()` + `initdb`-script bootstrap + `pgx/v5 v5.9.1` connection-pool paths all work on PG18 (spec §US-2 acceptance scenario 3; `quickstart.md` §Bundle B Step 2; research.md R-3; `plan.md` §Traceability row FR-021).
- [X] T020 [US2] FR-021 surfacing-risk branch (conditional — only if T019 fails): do NOT proceed to T021 (spec-tree sweep); document the failing surface in the PR thread (which service test, which query/`initdb` hook, which pool path); the paired bundle is reversible on the feature branch only while the sweep has not landed; no partial merge permitted (spec §"Edge Cases" bullet 2; FR-051; `quickstart.md` §"PG18 surfacing behaviour risk"; `plan.md` §Risks & Mitigations row "PG18 behavioural incompatibility").
- [X] T021 [US2] FR-040 + FR-042 primary sweep — blanket prescriptive rewrite: run the order-sensitive `sed -i '' -e 's/postgres`:`16-alpine/postgres:18-alpine/g' -e 's/postgres`:`16/postgres:18/g'` across the five legacy spec files — `specs/002-client-admin/plan.md` (4 matches, lines 1495/1821/1824/1827), `specs/002-client-admin/tasks.md` (2 matches, lines 555/556), `specs/003-session-manager/quickstart.md` (1 match, line 92), `specs/008-openbao-provider/quickstart.md` (5 matches, lines 78/81/554/561/570), `specs/008-openbao-provider/tasks.md` (6 matches, lines 1419/1845/2620/4632/4677/5079) — 18 matches total; the `-alpine` substitution MUST run first so the suffix is preserved (board-amended CQ-2 prescriptive, no historical-narrative exception; `quickstart.md` §Bundle B Step 3; `plan.md` §Traceability row FR-040; research.md R-5).
- [X] T022 [US2] FR-042 self-reference rewrite — zero-allow-list posture: rewrite every `postgres`:`16` literal in the SEVEN PRD narrative files under `specs/009-dependency-audit-remediation/` to a non-matching form per `quickstart.md` §Bundle B Step 4. The file set is the six authoritative files enumerated by `plan.md` §Traceability row FR-042 (cross-referenced by `research.md` R-5 §"Self-reference handling" and `quickstart.md` §Bundle B Step 4) — `spec.md`, `plan.md`, `research.md`, `quickstart.md`, `contracts/spec-pg-version-check.md`, `checklists/requirements.md` — PLUS this `tasks.md` file itself, which becomes the 7th narrative file after `/speckit-tasks` runs (plan.md §Traceability was authored before tasks.md existed and therefore could not enumerate it; the post-condition `! rg -q 'postgres`:`16' specs/` from `contracts/spec-pg-version-check.md` §5 "Exclusion at launch: none" applies uniformly to all seven files). Canonical rewrite technique is splitting the tag across two inline code spans separated by a literal colon (`` `postgres`:`16-alpine` ``) or a line-break split inside a fenced code block; narrative meaning MUST be preserved; the contiguous 11-character `postgres`:`16` substring MUST NOT appear in the raw markdown of any of the seven files; trailing-glob rewrites (`postgres`:`16*`) are PROHIBITED because the tripwire matches the 11-character prefix regardless of suffix.
- [X] T023 [US2] FR-042 + SC-006 verification — zero-allow-list grep: `! rg -q 'postgres`:`16' specs/` exits `0` across ALL of `specs/` including `009-dependency-audit-remediation/` (spec §US-2 acceptance scenario 2; `contracts/spec-pg-version-check.md` §5 "Exclusion at launch: none"; `quickstart.md` §Bundle B Step 3 + Step 4 verify commands; `plan.md` §Traceability row FR-042 → SC-003/SC-006).
- [X] T024 [US2] FR-022 evidence alignment — speckit-integrity gap closure: re-review `specs/002-client-admin/tasks.md` T206/T207/T217 (the `[X]`-checked items around lines 555–556 + the T217 block) AFTER T015 + T021 have landed; confirm each item accurately reflects landed state (code change from T015 + spec prose from T021); no evidence-update-only commit is permitted — the checkbox repair is satisfied by the code landing (spec §US-2 acceptance scenario 4; `quickstart.md` §Bundle B Step 5; `plan.md` §Design Overview F2 "FR-022 speckit-integrity repair" + §Traceability row FR-022).

**Checkpoint (interlock gate)**: US-2 primary sweep complete on the feature branch. Per board-amended CQ-3 Option B / FR-043 / SC-007, the FR-043 tripwire MUST land in the SAME PR as the F2 + F4 sweep. Do NOT commit-and-push Bundle B yet — Phase 5 (tripwire) feeds into the same atomic PR finalised by Phase 6.

---

## Phase 5: User Story 3 — Bundle B tripwire: `make spec-pg-version-check` (Priority: P1)

**Goal**: Future PG16 re-introductions anywhere under `specs/` fail CI loud via a repository-level CI gate, preserving the PG18 uniformity that US-2 establishes.

**Independent Test**: spec §US-3 "Independent Test" (lines 176–182) — with Bundle B applied, `make spec-pg-version-check` on a clean tree exits `0`; introducing a deliberate `postgres`:`16` reference in any `specs/*.md` file causes the target to exit non-zero with a human-readable message naming the offending file; `make lint` fails on the same deliberately-dirty tree because `spec-pg-version-check` is a lint prerequisite.

### Tests for User Story 3 ⚠️ (write test assertions FIRST — TDD per plan Principle I)

> **NOTE**: Per plan §Constitution Check Principle I PASS rationale ("Test creation precedes the tripwire Makefile target (TDD for the single new behaviour — the shell-target assertion is written first, then the target is implemented to pass it)") and `contracts/spec-pg-version-check.md` §11, US-3's test artifact is the triple `(Makefile target + contract + CI gate)`. No new stored Go or shell test file is introduced; the AC-1/AC-2/AC-3 acceptance rehearsal is executed author-time per `quickstart.md` Step 7. The three rehearsal tasks below MUST run BEFORE the target is implemented (T028) and MUST FAIL (the target does not yet exist — `make spec-pg-version-check` prints `make: *** No rule to make target 'spec-pg-version-check'. Stop.`).

- [X] T025 [P] [US3] FR-043 AC-2 rehearsal (dirty-tree FAIL path — MUST FAIL before T028): introduce a deliberate `postgres`:`16-alpine` reference in `specs/002-client-admin/plan.md` (or any `specs/*.md` file); run `make spec-pg-version-check`; expected behaviour per `contracts/spec-pg-version-check.md` §4/§5 is non-zero exit with a `>> FAIL:` / `ERROR:` / `spec-pg-version-check:` prefixed stderr line naming the offending file(s) AND the PG18 remediation instruction; revert the deliberate introduction immediately after the rehearsal; this assertion MUST fail with a "no rule to make target" error before T028 lands (TDD for FR-043; `quickstart.md` §Bundle B Step 7 dirty-tree assertion).
- [X] T026 [P] [US3] FR-043 AC-3 rehearsal (CI-gate / lint-blocking — MUST FAIL before T028 + T029): introduce the same deliberate `postgres`:`16` reference as T025 in `specs/002-client-admin/plan.md`; run `make lint`; expected behaviour per `contracts/spec-pg-version-check.md` §6 is non-zero exit because `lint` has `spec-pg-version-check` as a prerequisite; revert the deliberate introduction; this assertion MUST fail before T028 + T029 land (TDD for FR-043 CI-gate wiring; `quickstart.md` §Bundle B Step 7 CI-gate assertion).
- [X] T027 [P] [US3] FR-043 AC-1 rehearsal (clean-tree PASS path — MUST FAIL before T028): on a clean tree, run `make spec-pg-version-check`; expected behaviour per `contracts/spec-pg-version-check.md` §4 AC-1 is exit `0` with silent-or-`OK`-shaped stdout and NO `FAIL`/`ERROR`/`WARN` tokens; this assertion MUST fail with a "no rule to make target" error before T028 lands (TDD for FR-043; `quickstart.md` §Bundle B Step 7 clean-tree assertion).

### Implementation for User Story 3

- [X] T028 [US3] FR-043 target implementation — add the `spec-pg-version-check` target to `Makefile` per the canonical recipe in `quickstart.md` §Bundle B Step 6 and the normative error-handling contract in `contracts/spec-pg-version-check.md` §9. The recipe MUST: (a) check `rg` is on `$PATH` and fail with an actionable message pointing to ripgrep install if absent; (b) capture `rg -l 'postgres`:`16' specs/`'s exit code into a shell variable; (c) dispatch via `case` (or an equivalent `if`/`elif`/`else` chain) so the three raw `rg` branches — `0` (match), `1` (no match), `>1` (internal error) — remain distinguishable; (d) NEVER suppress `rg`'s stderr (no `2>/dev/null`); (e) emit `>> FAIL:` on the dirty-tree branch with the offending file list AND the PG18 remediation instruction; (f) propagate `rg`'s `>1` exit code to the caller rather than collapsing the error branch into the clean branch (the naïve `if rg -l …; then FAIL; fi` pattern is explicitly prohibited — `contracts/spec-pg-version-check.md` §9).
- [X] T029 [US3] FR-043 `.PHONY` + `lint` wiring — add `spec-pg-version-check` to the `.PHONY` list at `Makefile:19`; add `spec-pg-version-check` as a prerequisite of the `lint` target at `Makefile:150`; confirm `make all` (the default target `fmt lint test build` at `Makefile:47`) transitively invokes `spec-pg-version-check` via its `lint` dependency; do NOT rewrite `all:` to bypass `lint` (`contracts/spec-pg-version-check.md` §1 + §6; `plan.md` §Traceability row FR-043 → SC-007).
- [X] T030 [US3] FR-043 AC-1/AC-2/AC-3 re-rehearsal (MUST PASS after T028 + T029): re-run T025/T026/T027 rehearsals; expected post-conditions are (AC-1) clean tree exits `0` silently; (AC-2) dirty tree exits non-zero with the offending file named and the `>> FAIL:` prefixed remediation message on stderr; (AC-3) `make lint` exits non-zero on dirty tree and exits `0` on clean tree; all three match `contracts/spec-pg-version-check.md` §11 (SC-007; spec §US-3 acceptance scenarios 1/2/3).

**Checkpoint**: US-3 tripwire implemented and rehearsed; AC-1/AC-2/AC-3 PASS. Bundle B is now feature-complete on the feature branch; proceed to Phase 6 for end-to-end validation and atomic PR commit.

---

## Phase 6: Bundle B final validation & atomic commit

**Purpose**: End-to-end re-validation of Bundle B on the integrated tree (primary sweep + tripwire + evidence alignment all landed together) followed by a single atomic commit that forms the Bundle B PR.

- [X] T031 FR-060 + FR-061 Bundle B final local gates: run `make fmt && make lint && make test-unit && make test-system && make vulncheck`; confirm each command exits `0`; the `make lint` run now transitively invokes the new `spec-pg-version-check` target and confirms it exits `0` on the clean post-sweep tree (`quickstart.md` §Bundle B Step 8; `plan.md` §Traceability rows FR-060 / FR-061).
- [X] T032 SC-003 post-bundle negative-grep sweep: confirm each of the following exits `0` — `! git grep -n 'alpine:3\.21' Dockerfile`, `! git grep -n 'alpine:3\.22' Dockerfile`, `! git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/`, `! rg -q 'postgres`:`16' specs/` (the last one covers both the five legacy files AND all seven `009-dependency-audit-remediation/` self-reference files per T022 — zero-allow-list posture; `quickstart.md` §Bundle B Step 8; `plan.md` §Traceability rows FR-040 / FR-042 → SC-003 / SC-006).
- [X] T033 SC-004 x/crypto currency re-verification: `go list -m -u golang.org/x/crypto` reports no newer minor update (patch-bump-only is acceptable per FR-031); informational — Bundle A already established the pin, but Bundle B must not regress it via an unrelated `go.mod` touch (`quickstart.md` §Bundle B Step 8).
- [X] T034 FR-050 + FR-051 scope-envelope self-review: confirm the Bundle B diff does NOT touch `deploy/kustomize/**`, does NOT touch `tests/system/openbao_helpers_test.go`, does NOT touch `go.mod` (Bundle A already landed the sole permitted `go.mod` change; FR-032 prohibits further `go.mod` edits in this PRD), does NOT touch the hardened `pgcontainer.Start` wait strategy (only the image-tag literal + three narrative comments), and does NOT bundle unrelated docs churn, refactors, or feature work (`quickstart.md` §"Out-of-scope checks"; `plan.md` §Traceability rows FR-050 / FR-051).
- [X] T035 FR-051 + SC-007 + SC-008 atomic Bundle B commit: stage and commit the Bundle B diff set per `quickstart.md` §Bundle B Step 9 — `internal/testutil/pgcontainer/pgcontainer.go` (~4 lines), `tests/system/postgres_helpers_test.go` (1 line), `deploy/postgres-init/01-create-admin-db.sh` (1 line), `docs/development.md` (1 line), `Makefile` (new target + `.PHONY` update + `lint:` dependency addition ~12 lines), the five legacy spec files (18 lines total), the six `009-dependency-audit-remediation` self-reference rewrites (line counts per `quickstart.md` §Bundle B Step 9 PR diff set) — with the reviewable commit-message shape in `quickstart.md` §Bundle B Step 9; this commit forms the single atomic Bundle B PR (FR-051, SC-008); the tripwire deliverable is present (SC-007 — no separate follow-up sub-issue for FR-043).

**Checkpoint — Bundle B PR ready**: US-2 + US-3 delivered as a single atomic PR. SC-001 (F2 + F4 RESOLVED) is satisfied after merge + the next audit sweep.

---

## Phase 7: Polish & Cross-Cutting Verification

**Purpose**: Final cross-artifact consistency and traceability checks that span both bundles; run AFTER Bundle A has merged AND Bundle B has merged (or on the final feature-branch HEAD if bundles are being prepared back-to-back before the first merge).

- [X] T036 [P] SC-001 post-merge verification (informational — owned by CISO audit pipeline, not the SE): after both Bundle A and Bundle B merge to `main`, the next Dependency Analyser post-merge sweep on [AGE-304](/AGE/issues/AGE-304) reports F1/F2/F3/F4 as RESOLVED and subsequent daily sweeps do not re-introduce them; no SE action required beyond merge — call out the expected sweep outcome in each bundle's PR body (`plan.md` §Traceability rows FR-011 / FR-021 → SC-001).
- [X] T037 [P] SC-008 atomic-PR shape retrospective: confirm both Bundle A and Bundle B landed as single atomic PRs with no partial merges, no unrelated churn, no `deploy/kustomize/**` edits, no `tests/system/openbao_helpers_test.go` edits (`plan.md` §Bundle Sequencing & PR Shape; spec §"Edge Cases" bullet 5 / bullet 6).
- [X] T038 Traceability cross-check: walk `plan.md` §Traceability table and confirm every FR (FR-010, FR-011, FR-012, FR-020, FR-021, FR-022, FR-030, FR-031, FR-032, FR-040, FR-042, FR-043, FR-050, FR-051, FR-060, FR-061) is covered by a task row above and every Success Criterion (SC-001..SC-008) maps back to a verification task; no orphan FRs or unverified SCs; retracted FR-041 is documented as retracted in spec §Requirements F4 and not referenced by any task.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)** — no dependencies; runs immediately on checkout.
- **Foundational (Phase 2)** — depends on Setup; BLOCKS every user-story phase because it establishes the baseline-green invariant.
- **Baseline Normalization (Phase 2.5)** — depends on Foundational; BLOCKS Phase 3 (Bundle A) because T007's 1-line `go.mod` delta assertion is physically achievable only on the post-2.5 baseline. Phase 2.5's commit rides INSIDE Bundle A's rebase-merged PR (not a separate PR — FR-051 per-PR atomicity preserved). Phase 2.5 does NOT block Phase 4 (Bundle B) because Bundle B's `go.mod` edit-surface is empty (FR-032 prohibits further `go.mod` edits in Bundle B); however, for audit-trail coherence Phase 2.5 lands before any Bundle B work touches the branch.
- **User Story 1 / Bundle A (Phase 3)** — depends on Phase 2.5; self-contained; MVP; commits as T012 inside the Bundle A rebase-merged PR (which also contains the Phase 2.5 commit T002b).
- **User Story 2 / Bundle B primary (Phase 4)** — depends on Foundational (Phase 2) and on Phase 2.5 being landed on the feature branch (audit-trail coherence; see above); runs on a tree that either has Bundle A merged (policy-preferred sequencing per `plan.md` §Bundle Sequencing) or directly on `main` if A has not yet landed (both are independently testable per spec §US-2 "Independent Test"). On the policy-preferred path, Phase 4 executes on `main` post-Bundle-A-merge, so the post-2.5 `go.mod` state is already baseline by construction.
- **User Story 3 / Bundle B tripwire (Phase 5)** — depends on Phase 4 being feature-complete on the feature branch (the tripwire's clean-tree AC-1 assertion requires the post-sweep tree from Phase 4 to have `rg -c 'postgres`:`16' specs/` == 0 before T030 passes); TDD: T025/T026/T027 rehearsals run BEFORE T028/T029 target implementation.
- **Bundle B final validation + commit (Phase 6)** — depends on Phase 4 AND Phase 5; single atomic PR per FR-051 + SC-008 + CQ-3 Option B + SC-007.
- **Polish (Phase 7)** — depends on both Bundle A and Bundle B commits (T012 + T035); partially depends on post-merge audit-pipeline output (T036).

### User Story Dependencies

- **US-1 (Bundle A — P1 / MVP)**: independently deliverable against `main @ ef82327`; no dependency on US-2 or US-3.
- **US-2 (Bundle B primary — P1)**: independently deliverable (spec §US-2 "Independent Test") though policy-preferred to land second per `plan.md` §Bundle Sequencing; no technical dependency on US-1 — both Bundle A-first and Bundle B-first (on `main`, before A has merged) are acceptable.
- **US-3 (Bundle B tripwire — P1)**: coupled to US-2 via CQ-3 Option B / FR-043 / SC-007 (board-mandated single-PR delivery); Phase 5 depends on Phase 4 being feature-complete on the feature branch; the combined Bundle B is one atomic PR.

### Within Each User Story

- US-1: Phase 2.5 baseline-tidy assertion (T002a) → Phase 2.5 commit + post-tidy gates (T002b) → existing-test rehearsals (T003/T004) → Dockerfile bump (T005/T006) → `x/crypto` bump on the post-2.5 baseline (T007/T008) → local gates (T009, escape-hatch T010) → SC-003 grep verify (T011) → atomic Bundle A commit (T012). Bundle A's rebase-merged PR preserves BOTH the Phase 2.5 commit (T002b) and the Phase 3 commit (T012); per-PR atomicity is honored by FR-051.
- US-2: harness-preservation assertion (T013) + baseline system-test rehearsal (T014) → pin-flip (T015/T016/T017) → outside-`specs/` grep verify (T018) → PG18 system-test matrix (T019, surfacing-risk branch T020) → spec-tree sweep primary (T021) → self-reference rewrite (T022) → zero-allow-list grep verify (T023) → FR-022 evidence alignment (T024).
- US-3: rehearsals FAIL before target implementation (T025/T026/T027) → target implementation (T028) → lint wiring (T029) → rehearsals PASS after implementation (T030).

### Parallel Opportunities

- **Within Phase 3 (US-1)**: T003 and T004 are `[P]` — different invocations (`go test ./…` vs `make test-system`), no file conflicts; both are pre-bump rehearsals and independently runnable.
- **Within Phase 4 (US-2)**: T013 (read-only harness assertion) and T014 (`make test-system` baseline rehearsal) are `[P]` — different file reads / different test invocations. T017 (three co-located narrative refreshes) is `[P]` with T015/T016 in principle because it touches different files, but in practice T015+T016+T017 are a single mechanical pass per `quickstart.md` §Bundle B Step 1 and are typically landed in one edit session; the `[P]` marker reflects the file-independence, not a recommended parallelisation.
- **Within Phase 5 (US-3)**: T025, T026, T027 are `[P]` — three independent rehearsals against the same dirty-vs-clean tree state; sequencing among them doesn't matter as long as all three FAIL before T028 and all three PASS in T030.
- **Within Phase 7 (Polish)**: T036 and T037 are `[P]` — different verification surfaces (audit-sweep outcome vs PR-shape retrospective). T038 is a cross-cutting walk and is not marked `[P]` because it aggregates T036/T037 findings.

**Cross-phase parallelism is PROHIBITED** per the Task Owner's SEQUENTIAL PHASES POLICY (`docs/organization/agents/task-owner/AGENTS.md` §2 + §"Mandatory Policies"). Phases execute one at a time in `tasks.md` order; only intra-phase `[P]` tasks may fan out.

---

## Parallel Example: User Story 1 pre-bump rehearsal

```bash
# Launch both rehearsals for Bundle A in parallel (Phase 3, Tests for US-1):
Task: "Rehearse US-1 unit-test coverage of the FR-030 consumer surfaces (T003): go test ./pkg/session/credentials/... ./internal/session/credentials/... ./pkg/jwtissuer/..."
Task: "Rehearse US-1 system-test coverage on the baseline (T004): make test-system"
```

## Parallel Example: User Story 3 TDD rehearsals (all three MUST FAIL before T028)

```bash
# Launch all three FR-043 rehearsals in parallel (Phase 5, Tests for US-3):
Task: "AC-2 dirty-tree FAIL rehearsal (T025)"
Task: "AC-3 CI-gate blocking rehearsal (T026)"
Task: "AC-1 clean-tree PASS rehearsal (T027)"
```

---

## Implementation Strategy

### MVP First (Bundle A Only)

1. Complete Phase 1: Setup (T001).
2. Complete Phase 2: Foundational baseline-green (T002).
3. Complete Phase 2.5: Baseline Normalization (T002a / T002b).
4. Complete Phase 3: US-1 / Bundle A (T003–T012) — single atomic PR that rebase-merges preserving BOTH the Phase 2.5 (T002b) and Phase 3 (T012) commits.
5. **STOP and VALIDATE**: CI green on Bundle A; CISO audit-sweep marks F1 + F3 RESOLVED on the next post-merge run.
6. Deploy / ship Bundle A as the MVP. Currency-clock on F3 is stopped; EOL-clock on F1 is stopped.

### Incremental Delivery (Bundle A → Bundle B)

1. Setup + Foundational (Phases 1–2) — feature-branch green.
2. Baseline Normalization (Phase 2.5) — T002a / T002b; feature-branch `go.mod` direct `require (` block now lists `openbao/openbao/api/v2` and `moby/moby/api` alongside `x/crypto`.
3. Bundle A (Phase 3) — commit T012, open PR, merge; audit-sweep verifies SC-001 for F1 + F3. PR contains the Phase 2.5 commit (T002b) + the Phase 3 commit (T012), rebase-merged.
4. Bundle B primary (Phase 4) — on post-merge `main` (or directly on the feature branch), complete T013–T024.
5. Bundle B tripwire (Phase 5) — TDD: T025/T026/T027 FAIL, T028/T029 land, T030 PASS.
6. Bundle B final validation + commit (Phase 6) — T031–T035; single atomic PR opened and merged.
7. Polish (Phase 7) — T036–T038; audit-sweep verifies SC-001 for F2 + F4; retrospective confirms SC-008 atomic-PR posture.

### Parallel Team Strategy

This PRD is structured for a single Software Engineer executing phases sequentially under Task Owner coordination. Parallel staffing is not meaningful here — Bundle A is ~30 minutes of mechanical edits + CI; Bundle B is ~2 hours of sweep + tripwire + system-test matrix. Phase ordering is the binding constraint, not developer capacity.

---

## Notes

- `[P]` markers within a phase mean "different files, no sibling dependency" — they are NOT an instruction to run phases in parallel (the Task Owner's SEQUENTIAL PHASES POLICY binds phase execution to strict `tasks.md` order).
- `[Story]` labels (`US1`/`US2`/`US3`) map to spec.md user-story priorities — all three are P1 in this PRD.
- Every file-path reference in every task is cross-validated against `plan.md` §Project Structure (lines 91–107) and `plan.md` §Design Overview (lines 141–181). If a subsequent edit reveals a line-number drift (e.g., `Dockerfile:16` is not `FROM alpine:3.21 …`), the PE owns the re-plan per the Task Owner's re-plan ledger policy; the SE MUST bounce back to the PE rather than "guess and fix" the location.
- The FR-031 escape hatch (T010) and the FR-021 surfacing-risk branch (T020) are conditional — they execute only on failure of the preceding gate. Unconditional execution of the escape-hatch path would violate the "silent downgrade prohibited" clause.
- Commit after each completed phase at the Software Engineer's discretion OR accumulate Phase 4 + Phase 5 edits on the feature branch and commit them together in T035; the FR-051 / SC-008 atomicity invariant is enforced at PR-merge time (one PR per bundle), not at per-commit granularity. **Exception for Phase 2.5 ↔ Phase 3**: Phase 2.5 (T002b) MUST be committed as a standalone commit BEFORE Phase 3 begins; Phase 3 (T012) MUST be a separate commit that does NOT include the Phase 2.5 promotions. Both commits ride inside the Bundle A rebase-merged PR. This commit boundary is what preserves FR-032's literal "single-direct-dep-line `go.mod` delta" reading on the F1/F3 commit.
- Neither bundle introduces runtime telemetry, new interfaces, new packages, new CLI flags, new HTTP endpoints, new MCP tools, or schema changes. Any task touching those surfaces is out of scope and bounces back to the PE as a plan defect.

*End of tasks.*
