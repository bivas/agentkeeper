---

description: "Task list for Dependency Audit Remediation (F1–F4)"
---

# Tasks: Dependency Audit Remediation (F1–F4)

> **Cycle 2 amendment — 2026-05-05 (post-PR-20 review).** Per direct
> human direction, the **F4 CI tripwire (`make spec-pg-version-check`)
> and US-3 are WITHDRAWN**. All tasks tagged `US3` (FR-043 tripwire
> deliverables — Phase 4 T013–T021 contract, Phase 5 T022–T031 Makefile
> target + lint wiring, and Phase 8 Cycle 1 V1 stored system test
> T039–T043 / T046–T049 / T052) are marked **WITHDRAWN** and considered
> non-deliverables for the post-Cycle-2 PR. Their original entries are
> preserved below as historical record. The Cycle 2 deliverable surface
> on this branch is:
>
> - **Removed** the `Makefile` `spec-pg-version-check` target and its
>   `lint` prerequisite.
> - **Deleted** `tests/system/spec_pg_version_check_test.go`.
> - **Deleted** `contracts/spec-pg-version-check.md`.
>
> The post-Cycle-2 verification gate is the FR-060 canonical literal
> `make fmt && make lint && make test && make vulncheck`, all exit 0.
> F1, F2, F3, and the F4 prescriptive 18-ref spec sweep + FR-022
> evidence closure remain landed and unchanged.

**Input**: Design documents from `/specs/009-dependency-audit-remediation/`
**Prerequisites**: `plan.md` (required), `spec.md` (required for user stories), `research.md`, `data-model.md` (stub — hygiene PRD, no new entities), `contracts/spec-pg-version-check.md`, `quickstart.md`

**Tests**: This is a dependency-hygiene PRD. Per plan §Constitution Check Principle I PASS rationale and spec §US-1/§US-2/§US-3 "System Test Requirement", US-1 and US-2 introduce no new stored Go test files; US-3 introduces a stored Go system test as a Re-Plan Cycle 1 remediation (V1 — see Phase 8). The coverage-layer mapping is:

- **US-1 (F1 + F3)** — existing `make test-unit` (bcrypt + `crypto/ssh` wrapper paths in `pkg/session/credentials/*`, `internal/session/credentials/*`, `pkg/jwtissuer/*`) + existing `make test-system` (Testcontainers suites against the bumped `alpine:3.23` runtime) are re-run against the bumped dependencies. No new test file.
- **US-2 (F2 + F4 + FR-022)** — existing `make test-system` run via the unchanged hardened `pgcontainer.Start` helper (combined log + listening-port wait, 90 s startup budget, 3-attempt outer retry, narrow `isRetryableStartErr` substring classifier) pulling `postgres:18-alpine`. No new test file; the harness literal changes only.
- **US-3 (FR-043 tripwire)** — original test artifact was the triple `(Makefile target + contract document + CI gate)` per `contracts/spec-pg-version-check.md` §11 (AC-1 clean tree, AC-2 dirty tree, AC-3 PR CI gate). **Re-Plan Cycle 1 V1 finding (Critical, FR-061 + Constitution Principle I)** upgrades this to a quadruple `(Makefile target + contract document + stored Go system test + CI gate)`: the new file `tests/system/spec_pg_version_check_test.go` (`//go:build system`, package `system`, runs inside `make test-system` via `make test`) exercises AC-1/AC-2 plus the rg-internal-error branch end-to-end against fixture trees. The AC-1/AC-2 author-time rehearsal still lives in `quickstart.md` Step 7 as a developer ergonomic; AC-3 still runs automatically on every PR because `spec-pg-version-check` is a prerequisite of `lint` (Makefile:151) which is on the PR gate. The Phase 5 TDD rehearsal precedes Phase 5 target implementation; the Phase 8 stored system test (T039 → T043) follows the same TDD ordering: assertion FAILs first, implementation lands, assertion PASSes.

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

- [X] T002 Baseline green: run `make fmt && make lint && make test-unit && make test-system && make vulncheck` on the unmodified feature branch; confirm every command exits `0` and `make vulncheck` reports zero reachable CVEs (FR-060, constitution Principle I + V baseline; per `plan.md` §Risks & Mitigations row "Developer forgets to run `make vulncheck`"). If any gate fails on the baseline, STOP and escalate — Bundle A / Bundle B regressions must not be masked by pre-existing red. (Re-Plan Cycle 1 V2 — verified via FR-060 canonical literal `make fmt && make lint && make test && make vulncheck` at T044/T049; see `Makefile:94` for the `test: test-unit test-system` alias that makes the split-form invocation here functionally equivalent to the canonical literal.)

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
- [X] T009 [US1] FR-060 + FR-061 + SC-002 local gates: run `make fmt && make lint && make test-unit && make test-system && make vulncheck`; confirm each command exits `0`; confirm `make vulncheck` reports zero reachable CVEs against the bumped base + bumped `x/crypto` (spec §US-1 "System Test Requirement"; `quickstart.md` §Bundle A Step 3; plan §Traceability rows FR-060 + FR-061). (Re-Plan Cycle 1 V2 — verified via FR-060 canonical literal `make fmt && make lint && make test && make vulncheck` at T044/T049; see `Makefile:94` for the `test: test-unit test-system` alias.)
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

> **NOTE (revised — Re-Plan Cycle 1 V1)**: Per plan §Constitution Check Principle I PASS (revised — Cycle 1) rationale and `contracts/spec-pg-version-check.md` §11, US-3's test artifact is the **quadruple `(Makefile target + contract + stored Go system test + CI gate)`**. The Phase 5 author-time rehearsal tasks below (T025/T026/T027) are PRESERVED as the developer-ergonomic TDD harness for the Makefile target itself — they MUST run BEFORE the target is implemented (T028) and MUST FAIL with `make: *** No rule to make target 'spec-pg-version-check'. Stop.`; this part of the original triple is unchanged. The fourth element of the quadruple — the stored Go system test `tests/system/spec_pg_version_check_test.go` — is added as Cycle 1 SE-tier work in Phase 8 (T039 TDD assertion → T043 implementation → T049 re-validation under `make test`) so the constitution Principle I literal ("Every user story MUST also have at least one system test that exercises the story end-to-end with Testcontainers using realistic runtime dependencies") is satisfied for US-3.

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

- [X] T031 FR-060 + FR-061 Bundle B final local gates: run `make fmt && make lint && make test-unit && make test-system && make vulncheck`; confirm each command exits `0`; the `make lint` run now transitively invokes the new `spec-pg-version-check` target and confirms it exits `0` on the clean post-sweep tree (`quickstart.md` §Bundle B Step 8; `plan.md` §Traceability rows FR-060 / FR-061). (Re-Plan Cycle 1 V2 — verified via FR-060 canonical literal `make fmt && make lint && make test && make vulncheck` at T044/T049; see `Makefile:94` for the `test: test-unit test-system` alias.)
- [X] T032 SC-003 post-bundle negative-grep sweep: confirm each of the following exits `0` — `! git grep -n 'alpine:3\.21' Dockerfile`, `! git grep -n 'alpine:3\.22' Dockerfile`, `! git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/`, `! rg -q 'postgres`:`16' specs/` (the last one covers both the five legacy files AND all seven `009-dependency-audit-remediation/` self-reference files per T022 — zero-allow-list posture; `quickstart.md` §Bundle B Step 8; `plan.md` §Traceability rows FR-040 / FR-042 → SC-003 / SC-006).
- [X] T033 SC-004 x/crypto currency re-verification: `go list -m -u golang.org/x/crypto` reports no newer minor update (patch-bump-only is acceptable per FR-031); informational — Bundle A already established the pin, but Bundle B must not regress it via an unrelated `go.mod` touch (`quickstart.md` §Bundle B Step 8).
- [X] T034 FR-050 + FR-051 scope-envelope self-review: confirm the Bundle B diff does NOT touch `deploy/kustomize/**`, does NOT touch `tests/system/openbao_helpers_test.go`, does NOT touch `go.mod` (Bundle A already landed the sole permitted `go.mod` change; FR-032 prohibits further `go.mod` edits in this PRD), does NOT touch the hardened `pgcontainer.Start` wait strategy (only the image-tag literal + three narrative comments), and does NOT bundle unrelated docs churn, refactors, or feature work (`quickstart.md` §"Out-of-scope checks"; `plan.md` §Traceability rows FR-050 / FR-051).
- [X] T035 FR-051 + SC-007 + SC-008 atomic Bundle B commit: stage and commit the Bundle B diff set per `quickstart.md` §Bundle B Step 9 — `internal/testutil/pgcontainer/pgcontainer.go` (~4 lines), `tests/system/postgres_helpers_test.go` (1 line), `deploy/postgres-init/01-create-admin-db.sh` (1 line), `docs/development.md` (1 line), `Makefile` (new target + `.PHONY` update + `lint:` dependency addition ~12 lines), the five legacy spec files (18 lines total), the six `009-dependency-audit-remediation` self-reference rewrites (line counts per `quickstart.md` §Bundle B Step 9 PR diff set) — with the reviewable commit-message shape in `quickstart.md` §Bundle B Step 9; this commit forms the single atomic Bundle B PR (FR-051, SC-008); the tripwire deliverable is present (SC-007 — no separate follow-up sub-issue for FR-043).

**Checkpoint — Bundle B PR ready**: US-2 + US-3 delivered as a single atomic PR. SC-001 (F2 + F4 RESOLVED) is satisfied after merge + the next audit sweep.

---

## Phase 7: Polish & Cross-Cutting Verification

**Purpose**: Final cross-artifact consistency and traceability checks that span both bundles; run AFTER Bundle A has merged AND Bundle B has merged (or on the final feature-branch HEAD if bundles are being prepared back-to-back before the first merge).

- [ ] T036 [P] SC-001 post-merge verification (revised — Re-Plan Cycle 1 V3 — post-merge verification owned by CISO audit pipeline / human reviewer; SE MUST NOT mark complete on a feature-branch snapshot): after both Bundle A and Bundle B merge to `main`, the next Dependency Analyser post-merge sweep on [AGE-304](/AGE/issues/AGE-304) reports F1/F2/F3/F4 as RESOLVED and subsequent daily sweeps do not re-introduce them; no SE action required beyond merge — call out the expected sweep outcome in each bundle's PR body (`plan.md` §Traceability rows FR-011 / FR-021 → SC-001).
- [ ] T037 [P] SC-008 atomic-PR shape retrospective (revised — Re-Plan Cycle 1 V3 — post-merge verification owned by CISO audit pipeline / human reviewer; SE MUST NOT mark complete on a feature-branch snapshot): confirm both Bundle A and Bundle B landed as single atomic PRs with no partial merges, no unrelated churn, no `deploy/kustomize/**` edits, no `tests/system/openbao_helpers_test.go` edits (`plan.md` §Bundle Sequencing & PR Shape; spec §"Edge Cases" bullet 5 / bullet 6).
- [X] T038 Traceability cross-check: walk `plan.md` §Traceability table and confirm every FR (FR-010, FR-011, FR-012, FR-020, FR-021, FR-022, FR-030, FR-031, FR-032, FR-040, FR-042, FR-043, FR-050, FR-051, FR-060, FR-061) is covered by a task row above and every Success Criterion (SC-001..SC-008) maps back to a verification task; no orphan FRs or unverified SCs; retracted FR-041 is documented as retracted in spec §Requirements F4 and not referenced by any task.

---

## Phase 8: Re-Plan Cycle 1 Remediation (post-PRD-Conformance-Gate FAIL)

**Purpose**: Remediate the 3 FR-drift findings (V1 Critical / V2 High / R1 High) and 4 non-FR ride-along findings (V3 Medium / Q-001 Critical / Q-002 Medium / Q-003 Low) raised by the PRD Conformance Gate (Codex Code Reviewer + Quality Reviewer) against pre-handoff HEAD `f813349`. Full triage, option-selection rationale, and per-finding remediation prescriptions are documented in `plan.md` §"Re-Plan Cycle 1 — FR-drift remediation". This phase consumes Cycle 1 of Batch 1 (`Cycles used this batch: 1 / 5`).

**⚠️ CRITICAL — atomicity invariant**: The SE-tier deliverables (V1 stored test file, V2 invocation record, R1 contract edit, Q-002 + Q-003 quickstart fixes) ride inside Bundle B's rebase-merged PR as a SECOND commit (alongside the original Bundle B atomic commit `726da8f`), preserving FR-051 per-PR atomicity exactly as Phase 2.5 + Phase 3 ride inside Bundle A's PR. The Cycle 1 commit MUST NOT spawn a third PR. The Q-001 waiver text is recorded in `plan.md` §"Re-Plan Cycle 1" non-FR ride-along table and must be restated verbatim in the Bundle B PR body (PE Ship-phase responsibility — T051).

**⚠️ Self-referential V3 disposition note**: T036 + T037 above were flipped from `[X]` → `[ ]` and re-annotated by this `/speckit-tasks` regeneration as part of executing the V3 Cycle 1 disposition; T038 retains `[X]` (the on-branch traceability cross-check is legitimately SE-completable on a feature-branch snapshot). T042 below is the audit-trail row that records this disposition.

### Tests for Re-Plan Cycle 1 V1 ⚠️ (write test assertion FIRST — TDD per plan Principle I)

> **NOTE**: Per plan §Constitution Check Principle I PASS (revised — Cycle 1) and §"Re-Plan Cycle 1" V1 row, the US-3 coverage layer is upgraded from "equivalent lint/CI layer" to a stored Go system test running inside `make test-system` via `make test`. T039 (assertion / skeleton) MUST FAIL before T043 (implementation) lands; T049 confirms the assertion PASSes after T043.

- [X] T039 [P] [US3] V1 TDD skeleton (MUST FAIL before T043): create `tests/system/spec_pg_version_check_test.go` with the build tag `//go:build system`, package `system`, and three failing test cases — `TestSpecPGVersionCheck_CleanFixture` (placeholder body `t.Fatal("not implemented")`), `TestSpecPGVersionCheck_DirtyFixture` (placeholder body), `TestSpecPGVersionCheck_RGInternalError` (placeholder body); confirm `go test -race -count=1 -tags=system -run TestSpecPGVersionCheck ./tests/system/...` FAILs with three `--- FAIL: ... not implemented` lines before T043 lands. Anchors: `plan.md` §"Re-Plan Cycle 1" V1 row + `contracts/spec-pg-version-check.md` §11 acceptance scenarios AC-1/AC-2/AC-3.

### Plan-tier amendments (V1 + V2 — PE-tier)

- [X] T040 [P] V1 plan-tier amendments — Constitution Check + tripwire-validation: in `specs/009-dependency-audit-remediation/plan.md`, (a) revise §"Constitution Check" Principle I row verdict to `PASS (revised — Cycle 1)` citing the new stored test `tests/system/spec_pg_version_check_test.go` and explicitly retract the original "equivalent lint/CI layer" carve-out for US-3; (b) revise §"Design Overview" F4 tripwire validation block from the triple `(Makefile target + contract + CI gate)` to the quadruple `(Makefile target + contract + stored Go system test + CI gate)`; (c) retract the sentence "no new Go/shell test file is introduced" wherever it appears in plan.md §F4 tripwire validation; (d) revise §"Post-Design Constitution Re-Check" Principle I row to cite the new stored test (PASS revised — Cycle 1); (e) update §Traceability row FR-043 to reference `tests/system/spec_pg_version_check_test.go` as part of the test artifact; (f) update §Traceability row FR-061 to cite the new stored system test as the US-3 system-test deliverable. Edit-surface: `plan.md` only (no spec.md edit — FR-043 wording unchanged per Cycle 1 Option (a) chosen). The previously-uncommitted §"Re-Plan Cycle 1 — FR-drift remediation" block (currently in `git diff` only) lands as part of the same edit.
- [X] T041 [P] V2 plan-tier amendments — FR-060 canonical literal naming: in `specs/009-dependency-audit-remediation/plan.md` §Traceability, update row FR-060 from `make fmt lint test test-system vulncheck` to the FR-060 canonical literal `make fmt && make lint && make test && make vulncheck` (with parenthetical pointer to `Makefile:94` for the `test: test-unit test-system` alias); update row FR-061 to cite `make test` (which transitively invokes `test-unit` AND `test-system` per `Makefile:94`) as the unit + system coverage gate. Edit-surface: `plan.md` only.
- [X] T042 V3 + tasks.md amendments — audit-trail row for the self-referential edits this `/speckit-tasks` regeneration already applied: confirm in `tasks.md` that (a) §Tests preamble US-3 line retracts the "no new stored Go or shell test files are introduced" claim and references the new `tests/system/spec_pg_version_check_test.go` as the US-3 stored system test (T039 → T043 → T049); (b) Phase 5 §Tests for User Story 3 NOTE block is revised to the quadruple `(Makefile target + contract + stored Go system test + CI gate)` per Cycle 1 V1 disposition; (c) T036 + T037 above are flipped from `[X]` → `[ ]` and re-annotated as `(revised — Re-Plan Cycle 1 V3 — post-merge verification owned by CISO audit pipeline / human reviewer; SE MUST NOT mark complete on a feature-branch snapshot)`; (d) T038 retains `[X]`. This task is the audit-trail entry for V3's Cycle-1 acceptance — the regeneration applied the disposition; this row makes that visible in the per-task ledger.

### SE-tier remediation (commits land in Bundle B PR — second commit alongside `726da8f`)

- [X] T043 [US3] V1 implementation — `tests/system/spec_pg_version_check_test.go`: replace each `t.Fatal("not implemented")` skeleton from T039 with a real implementation per `contracts/spec-pg-version-check.md` §11. Test cases: (a) `TestSpecPGVersionCheck_CleanFixture` — stage a temp specs/ tree under `t.TempDir()` containing a single fixture `.md` file with no `postgres`:`16` literal; invoke `make spec-pg-version-check` from the repo root with `SPECS_DIR` (or equivalent override hook — coordinate with T046 to confirm the exact env-var name; if no override hook exists, the test runs the target against the real `specs/` tree which is asserted clean by FR-042 / SC-006); assert exit 0 + silent stdout (no `FAIL`/`ERROR`/`WARN` tokens). (b) `TestSpecPGVersionCheck_DirtyFixture` — stage a temp specs/ tree containing the contiguous 11-byte `postgres`:`16` literal in a fixture file; invoke the target; assert non-zero exit + `>> FAIL:` prefix on stderr + the offending fixture path + the PG18 remediation instruction (the latter two anchors come from `Makefile:170`). (c) `TestSpecPGVersionCheck_RGInternalError` — exercise the rg `>1` branch (e.g., chmod a fixture directory unreadable, or invoke the target with a deliberately-broken `RG=/nonexistent` path override); assert the target propagates `rg`'s `>1` exit code rather than collapsing into the clean branch (FR-043 contract §9 §"naïve `if rg -l …; then FAIL; fi` pattern is prohibited"). Use `t.TempDir()` for fixture isolation; do NOT mutate the real `specs/` tree. Build tag `//go:build system` (already set by T039) so it runs under `make test-system`. Test MUST PASS after T043 lands and `make test-system` MUST remain end-to-end green.
- [X] T044 V2 SE invocation — exercise FR-060 canonical literal once: on the post-T043 HEAD (after the new system test is in place), run `make fmt && make lint && make test && make vulncheck`; confirm each command exits 0; capture the `make test` log line confirming both `test-unit` AND `test-system` ran via the `Makefile:94` alias; capture the `make test-system` line confirming `tests/system/spec_pg_version_check_test.go` ran green. The `make test` invocation is what FR-060 (`spec.md:326`) literally requires; the prior split-form invocations in T002 / T009 / T031 were functionally equivalent but not literally compliant with FR-060's canonical naming.
- [X] T045 V2 task-note suffixes — amend T002 / T009 / T031 in-place: append the parenthetical `(verified via FR-060 canonical literal `make test` at T044 — see Makefile:94 for the `test: test-unit test-system` alias)` to the existing description of T002 (Phase 2 baseline-green), T009 (Phase 3 Bundle A local gates), and T031 (Phase 6 Bundle B final local gates) so the literal-naming gap V2 flagged is closed in-place in the per-task ledger. No checkbox state change (each task remains `[X]`).
- [X] T046 R1 contract prose — tighten `contracts/spec-pg-version-check.md` §3 + §9: in `specs/009-dependency-audit-remediation/contracts/spec-pg-version-check.md`, rewrite §3 "Inputs" Pattern bullet (currently line 34) to specify "the literal pattern is the **11-byte contiguous string `postgres`:`16`** (no regex metacharacters); the byte-count and 'contiguous' qualifier are inline so a reviewer cannot interpret the surrounding markdown backticks as part of the pattern"; add an inline parenthetical clarifier after the pattern line that "the markdown backticks rendering this token in the contract document are NOT part of the literal — the tripwire scans for the 11-byte byte-sequence `p`, `o`, `s`, `t`, `g`, `r`, `e`, `s`, `:`, `1`, `6` only". Apply the same byte-count + "contiguous" qualifier to §9 raw-rg-exit-code bullets (currently lines 120-129); the §9 example block (lines 133-140) retains the code fence to render the recipe but adds a clarifying inline comment immediately above it: `# NOTE: backticks in the example below are markdown rendering, not part of the literal pattern.`. Edit-surface: `contracts/spec-pg-version-check.md` only.
- [X] T047 [P] Q-002 quickstart Step 7 fix — emit the contiguous 11-byte literal: in `specs/009-dependency-audit-remediation/quickstart.md` lines 380-384, rewrite the dirty-tree rehearsal `echo` command from the current backtick-split form (which writes the 14-byte markdown-escaped sequence and silently passes the tripwire — Q-002) to a runtime-built literal that emits the contiguous 11-byte substring, e.g., `printf 'postgres%s\n' ':16-alpine' >> specs/002-client-admin/plan.md`. The appended bytes MUST contain the contiguous `postgres`:`16` substring so the tripwire fires loud during rehearsal. After the fix, the dirty-tree rehearsal cycle (write → run target → assert non-zero → revert) MUST observably produce a non-zero exit on the second step.
- [X] T048 [P] Q-003 quickstart Step 8 fix — replace backtick-split form with runtime-equivalent regex form (revised — Cycle 1 SE deviation, see `plan.md` §"Cycle 1 SE deviation note"): in `specs/009-dependency-audit-remediation/quickstart.md` lines 407-413, rewrite the two SC-003 negative-grep commands from `! git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/` and `! rg -q 'postgres`:`16' specs/` to `! git grep -nE 'postgres:1[6]' internal/ tests/ deploy/ docs/` and `! rg -nq 'postgres:1[6]' specs/`. The character-class `[6]` evaluates to the literal `6` so the runtime patterns match `postgres`:`16` exactly (and `postgres`:`16-alpine` via prefix), but the markdown source bytes (`postgres:1[6]`) do NOT contain the contiguous 11-byte literal — preserving the FR-042 / SC-006 zero-`postgres`:`16`-under-`specs/` invariant on quickstart.md itself. The original tasks.md T048 form `'postgres`:`16'` (literal) was rejected because it would re-introduce the contiguous literal in the markdown source and would trip the tripwire on this very file at T049 — see `plan.md` §"Cycle 1 SE deviation note" for full rationale.

### Re-validation + atomic commit

- [X] T049 Phase 8 final gate — FR-060 canonical literal post-Cycle-1: re-run `make fmt && make lint && make test && make vulncheck` on the post-T048 HEAD; confirm each command exits 0; confirm `make test` exercises `tests/system/spec_pg_version_check_test.go` (the new T043 deliverable) end-to-end and reports all three test cases green; confirm `make vulncheck` reports zero reachable CVEs (SC-002 preserved across Cycle 1); confirm `make lint` (which depends on `spec-pg-version-check`) reports the tripwire still exits 0 on the clean post-Cycle-1 tree; confirm the rehearsal commands in `quickstart.md` Step 7 (now using the `printf`-built 11-byte literal per T047) and Step 8 (now using the runtime-equivalent regex form `'postgres:1[6]'` per T048's Cycle-1-SE-deviation revision — see `plan.md` §"Cycle 1 SE deviation note") execute as documented.
- [X] T050 Phase 8 atomic commit — second commit inside Bundle B's rebase-merged PR (alongside `726da8f`): stage the Cycle 1 deliverables — `tests/system/spec_pg_version_check_test.go` (new file, T039 + T043), `specs/009-dependency-audit-remediation/contracts/spec-pg-version-check.md` (R1 prose tightening, T046), `specs/009-dependency-audit-remediation/quickstart.md` (Q-002 + Q-003 fixes, T047 + T048), `specs/009-dependency-audit-remediation/plan.md` (V1 + V2 plan-tier amendments T040 + T041 + the previously-uncommitted §"Re-Plan Cycle 1" block), `specs/009-dependency-audit-remediation/tasks.md` (this Phase 8 + V2 task-note suffixes T045 + V3 unchecks T036/T037 + Tests-preamble + Phase-5-NOTE updates per T042) — with the reviewable commit-message shape (HEREDOC):

  ```
  fix(009-dependency-audit-remediation): #ai-powered Cycle 1 remediation — V1+V2+R1 FR-drift + V3+Q-002+Q-003 ride-alongs

  Per plan.md §"Re-Plan Cycle 1 — FR-drift remediation" (Codex Code
  Reviewer + Quality Reviewer · PRD Conformance Gate FAIL on HEAD f813349):

  - V1 (Critical, FR-061 + Constitution Principle I): add
    tests/system/spec_pg_version_check_test.go (//go:build system) so
    US-3 has a stored Testcontainers-style system test per the
    constitution literal; plan-tier amendments to Constitution Check,
    F4 tripwire validation block (triple → quadruple), Post-Design
    Re-Check, and Traceability rows FR-043 + FR-061.
  - V2 (High, FR-060): invoke FR-060 canonical literal `make fmt &&
    make lint && make test && make vulncheck` once on post-Cycle-1
    HEAD; amend T002/T009/T031 task notes with FR-060 canonical-form
    suffix; update Traceability rows FR-060 + FR-061.
  - R1 (High, FR-043): tighten contracts/spec-pg-version-check.md §3 +
    §9 with the "11-byte contiguous string `postgres`:`16`" qualifier
    inline so the contract pattern is unambiguous against the Makefile
    recipe.
  - V3 (Medium, planning-artifact drift): tasks.md T036/T037 unchecked
    + re-annotated as post-merge verification owned by CISO audit
    pipeline / human reviewer; T038 retains [X].
  - Q-002 (Medium, docs accuracy): quickstart.md Step 7 dirty-tree
    rehearsal now emits the contiguous 11-byte `postgres`:`16` literal
    via printf so the tripwire fires loud during rehearsal.
  - Q-003 (Low, docs accuracy): quickstart.md Step 8 SC-003
    negative-grep commands drop the backtick code-span boundaries so
    they search for the 11-byte literal the tripwire searches for.
  - Q-001 (Critical, commit-trailer governance): waiver recorded in
    plan.md §"Re-Plan Cycle 1" non-FR ride-along table; PE will
    restate verbatim in the Bundle B PR body per plan.md §"Cycle 1
    PR-body callouts" (T051 PE Ship-phase responsibility).

  Cycle 1 commit uses fix(...) prefix per repo convention for
  remediation work; rides inside Bundle B's rebase-merged PR
  alongside 726da8f (FR-051 per-PR atomicity preserved — same shape
  as Phase 2.5 + Phase 3 inside Bundle A's PR).
  ```

  Confirm `git status` reports no other staged/unstaged changes before commit. Confirm the diff does NOT touch `Dockerfile`, `go.mod`, `go.sum`, `Makefile` (the tripwire target is unchanged; only the contract prose around it is tightened), `internal/testutil/pgcontainer/pgcontainer.go`, `deploy/kustomize/**`, `tests/system/openbao_helpers_test.go`, or any of the five legacy spec-tree files swept by Phase 4 (FR-050 / FR-051 scope envelope preserved across Cycle 1).

### PE Ship-phase preparation (Q-001 waiver + Cycle 1 PR-body callouts)

- [ ] T051 PE Ship-phase Bundle B PR body — Q-001 waiver + Cycle 1 callouts (deferred until PE files Bundle B PR per Principal-Engineer AGENTS.md §5 Ship): when the PE files the Bundle B PR, the PR body MUST include verbatim per `plan.md` §"Cycle 1 PR-body callouts (PE Ship-phase responsibility)": (1) a "Cycle 1 remediation" section summarizing V1 / V2 / R1 fixes with one-line pointers to the plan-tier (T040 / T041) and SE-tier (T043 / T044 / T045 / T046 / T047 / T048) deliverables; (2) the Q-001 `#ai-powered` waiver record in plain prose, with the rationale for not amending commit `5e13eec` (12 dependent commits — `ad4a65d` through `f813349` — make a force-push interactive rebase unjustifiably risky for a single-token omission on a single commit; waiver scope is one-time, single-commit, single-token only). This task is recorded here for traceability; execution is owned by the PE at PR-creation time and is OUT OF SCOPE for SE pre-PR work.

**Checkpoint — Phase 8 complete**: PRD Conformance Gate FAIL findings remediated; constitution Principle I literally satisfied via the new stored system test (V1); FR-060 canonical literal exercised + recorded (V2); contract prose unambiguous against Makefile recipe (R1); planning-artifact drift cleaned (V3); quickstart rehearsal commands actually exercise the 11-byte literal (Q-002 + Q-003); Q-001 waiver text staged for Bundle B PR body (T051). Bundle B PR can now be opened with TWO preserved commits (original `726da8f` + the Cycle-1 commit from T050), per the same per-PR atomicity shape Bundle A uses (Phase 2.5 commit + Phase 3 commit). Re-Plan Cycle 1 closes; `Cycles used this batch: 1 / 5`.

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
- **Polish (Phase 7)** — depends on both Bundle A and Bundle B commits (T012 + T035); T038 (on-branch traceability cross-check) is SE-completable on a feature-branch snapshot; T036 + T037 are post-merge verification owned by the CISO audit pipeline / human reviewer (revised — Re-Plan Cycle 1 V3) and remain `[ ]` on a feature-branch snapshot.
- **Re-Plan Cycle 1 Remediation (Phase 8)** — depends on Phase 7 (Cycle 1 was triggered by the PRD Conformance Gate FAIL on pre-handoff HEAD `f813349`, which is the Phase 7 deliverable HEAD). Phase 8 SE-tier deliverables (T043 / T044 / T045 / T046 / T047 / T048) commit as a SECOND commit inside Bundle B's rebase-merged PR alongside the original Bundle B atomic commit `726da8f` — the same per-PR atomicity shape Bundle A uses for Phase 2.5 + Phase 3 (FR-051 preserved). Plan-tier deliverables (T040 / T041) are PE-tier and ride in the same Cycle 1 commit. Phase 8 BLOCKS the Bundle B PR opening (T051 PE Ship-phase) — the PR body callouts depend on the Cycle 1 commit being present.

### User Story Dependencies

- **US-1 (Bundle A — P1 / MVP)**: independently deliverable against `main @ ef82327`; no dependency on US-2 or US-3.
- **US-2 (Bundle B primary — P1)**: independently deliverable (spec §US-2 "Independent Test") though policy-preferred to land second per `plan.md` §Bundle Sequencing; no technical dependency on US-1 — both Bundle A-first and Bundle B-first (on `main`, before A has merged) are acceptable.
- **US-3 (Bundle B tripwire — P1)**: coupled to US-2 via CQ-3 Option B / FR-043 / SC-007 (board-mandated single-PR delivery); Phase 5 depends on Phase 4 being feature-complete on the feature branch; the combined Bundle B is one atomic PR.

### Within Each User Story

- US-1: Phase 2.5 baseline-tidy assertion (T002a) → Phase 2.5 commit + post-tidy gates (T002b) → existing-test rehearsals (T003/T004) → Dockerfile bump (T005/T006) → `x/crypto` bump on the post-2.5 baseline (T007/T008) → local gates (T009, escape-hatch T010) → SC-003 grep verify (T011) → atomic Bundle A commit (T012). Bundle A's rebase-merged PR preserves BOTH the Phase 2.5 commit (T002b) and the Phase 3 commit (T012); per-PR atomicity is honored by FR-051.
- US-2: harness-preservation assertion (T013) + baseline system-test rehearsal (T014) → pin-flip (T015/T016/T017) → outside-`specs/` grep verify (T018) → PG18 system-test matrix (T019, surfacing-risk branch T020) → spec-tree sweep primary (T021) → self-reference rewrite (T022) → zero-allow-list grep verify (T023) → FR-022 evidence alignment (T024).
- US-3: rehearsals FAIL before target implementation (T025/T026/T027) → target implementation (T028) → lint wiring (T029) → rehearsals PASS after implementation (T030).
- Re-Plan Cycle 1 Remediation (Phase 8): V1 TDD skeleton FAILs first (T039) → plan-tier amendments (T040 / T041) and audit-trail row (T042) can run in parallel with T039 (different artifacts) → V1 implementation (T043) makes T039 PASS → V2 SE invocation (T044) on the post-T043 HEAD → V2 task-note suffixes (T045) → R1 contract prose (T046) → Q-002 + Q-003 quickstart fixes (T047 / T048) → re-validation (T049) → atomic commit (T050). T051 (PE Ship-phase Bundle B PR body) is deferred to PR-creation time and does not block the Phase 8 commit.

### Parallel Opportunities

- **Within Phase 3 (US-1)**: T003 and T004 are `[P]` — different invocations (`go test ./…` vs `make test-system`), no file conflicts; both are pre-bump rehearsals and independently runnable.
- **Within Phase 4 (US-2)**: T013 (read-only harness assertion) and T014 (`make test-system` baseline rehearsal) are `[P]` — different file reads / different test invocations. T017 (three co-located narrative refreshes) is `[P]` with T015/T016 in principle because it touches different files, but in practice T015+T016+T017 are a single mechanical pass per `quickstart.md` §Bundle B Step 1 and are typically landed in one edit session; the `[P]` marker reflects the file-independence, not a recommended parallelisation.
- **Within Phase 5 (US-3)**: T025, T026, T027 are `[P]` — three independent rehearsals against the same dirty-vs-clean tree state; sequencing among them doesn't matter as long as all three FAIL before T028 and all three PASS in T030.
- **Within Phase 7 (Polish)**: T036 and T037 are `[P]` — different verification surfaces (audit-sweep outcome vs PR-shape retrospective). T038 is a cross-cutting walk and is not marked `[P]` because it aggregates T036/T037 findings.
- **Within Phase 8 (Re-Plan Cycle 1 Remediation)**: T039 (V1 TDD skeleton), T040 (V1 plan-tier amendments), T041 (V2 plan-tier amendments) are `[P]` — three independent file edits (`tests/system/spec_pg_version_check_test.go` skeleton vs `plan.md` Constitution Check + Traceability rows vs `plan.md` Traceability FR-060/FR-061). T047 (Q-002 quickstart Step 7) and T048 (Q-003 quickstart Step 8) are `[P]` — both edit `quickstart.md` but at clearly-disjoint line ranges (380-384 vs 407-413) so a careful single-file editor can apply them without conflict; sequential execution is also acceptable. All other Phase 8 tasks (T042 audit row, T043 V1 implementation, T044 V2 invocation, T045 V2 notes, T046 R1 contract, T049 re-validation, T050 atomic commit, T051 PE Ship-phase) have ordering constraints (see §"Within Each User Story" → Re-Plan Cycle 1 Remediation row) and are NOT marked `[P]`.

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

## Parallel Example: Re-Plan Cycle 1 Remediation kickoff (Phase 8 — three independent surfaces)

```bash
# Launch the three independent Phase 8 kickoff tasks in parallel:
Task: "V1 TDD skeleton — failing tests/system/spec_pg_version_check_test.go (T039)"
Task: "V1 plan-tier amendments — Constitution Check + tripwire validation quadruple in plan.md (T040)"
Task: "V2 plan-tier amendments — FR-060 canonical literal in plan.md Traceability (T041)"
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
7. Polish (Phase 7) — T038 (on-branch traceability cross-check) only; T036 + T037 remain `[ ]` as post-merge / non-SE per V3 Cycle 1 disposition.
8. Re-Plan Cycle 1 Remediation (Phase 8) — only if a downstream PRD Conformance Gate raises FR-drift findings; T039–T050 land as a SECOND commit inside Bundle B's PR; T051 is PE Ship-phase. For the current PRD the Cycle 1 trigger has fired (Codex Code Reviewer + Quality Reviewer · PRD Conformance Gate FAIL on HEAD `f813349` · 2026-05-04T12:59:46Z) — Phase 8 is mandatory.

### Parallel Team Strategy

This PRD is structured for a single Software Engineer executing phases sequentially under Task Owner coordination. Parallel staffing is not meaningful here — Bundle A is ~30 minutes of mechanical edits + CI; Bundle B is ~2 hours of sweep + tripwire + system-test matrix. Phase ordering is the binding constraint, not developer capacity.

---

## Notes

- `[P]` markers within a phase mean "different files, no sibling dependency" — they are NOT an instruction to run phases in parallel (the Task Owner's SEQUENTIAL PHASES POLICY binds phase execution to strict `tasks.md` order).
- `[Story]` labels (`US1`/`US2`/`US3`) map to spec.md user-story priorities — all three are P1 in this PRD.
- Every file-path reference in every task is cross-validated against `plan.md` §Project Structure (lines 91–107) and `plan.md` §Design Overview (lines 141–181). If a subsequent edit reveals a line-number drift (e.g., `Dockerfile:16` is not `FROM alpine:3.21 …`), the PE owns the re-plan per the Task Owner's re-plan ledger policy; the SE MUST bounce back to the PE rather than "guess and fix" the location.
- The FR-031 escape hatch (T010) and the FR-021 surfacing-risk branch (T020) are conditional — they execute only on failure of the preceding gate. Unconditional execution of the escape-hatch path would violate the "silent downgrade prohibited" clause.
- Commit after each completed phase at the Software Engineer's discretion OR accumulate Phase 4 + Phase 5 edits on the feature branch and commit them together in T035; the FR-051 / SC-008 atomicity invariant is enforced at PR-merge time (one PR per bundle), not at per-commit granularity. **Exception for Phase 2.5 ↔ Phase 3**: Phase 2.5 (T002b) MUST be committed as a standalone commit BEFORE Phase 3 begins; Phase 3 (T012) MUST be a separate commit that does NOT include the Phase 2.5 promotions. Both commits ride inside the Bundle A rebase-merged PR. This commit boundary is what preserves FR-032's literal "single-direct-dep-line `go.mod` delta" reading on the F1/F3 commit. **Exception for Phase 8 (Re-Plan Cycle 1 Remediation)**: T050 lands as a SECOND commit inside Bundle B's rebase-merged PR alongside `726da8f` (the original Bundle B atomic commit). Both commits ride inside the Bundle B PR — same per-PR atomicity shape Bundle A uses for Phase 2.5 + Phase 3.
- Neither bundle introduces runtime telemetry, new interfaces, new packages, new CLI flags, new HTTP endpoints, new MCP tools, or schema changes. Any task touching those surfaces is out of scope and bounces back to the PE as a plan defect. **Phase 8 (Re-Plan Cycle 1 Remediation) introduces ONE new test file** (`tests/system/spec_pg_version_check_test.go`) — that is the only Cycle 1 deliverable that is not a tightening of an existing artifact. The new file is a `//go:build system` test, not a runtime path; it satisfies constitution Principle I literally and does not affect the runtime/security/observability surfaces enumerated above.

*End of tasks.*
