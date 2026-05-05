# Feature Specification: Dependency Audit Remediation (F1–F4)

> **Cycle 2 amendment — 2026-05-05 (post-PR-20 review).** Per direct human
> direction, the **F4 CI tripwire (`make spec-pg-version-check`) and US-3
> are WITHDRAWN** from this PRD. Codex review on PR #20 flagged a
> soundness gap in the `rg`-based scan (default `rg` skips hidden /
> ignored files, allowing fixture placement to bypass the gate); rather
> than harden the target, the human chose to remove it entirely. The
> withdrawal is surgical:
>
> - **FR-043** is withdrawn — see `~~FR-043~~` strike below.
> - **US-3** is withdrawn — see `~~### User Story 3~~` strike below.
> - **SC-005** US-3 sub-clause is withdrawn; F1/F2 (US-1/US-2) Testcontainers coverage is preserved.
> - **SC-007** is withdrawn (no tripwire deliverable to enforce).
> - **Key Entities** "Repository `Makefile` + CI gate wiring" entry is withdrawn.
> - The Cycle 1 V1 stored Go system test (`tests/system/spec_pg_version_check_test.go`) and the `contracts/spec-pg-version-check.md` contract are removed.
> - F1, F2, F3, F4 (the prescriptive 18-ref spec sweep) and the
>   speckit-integrity gap closure (FR-022) all remain in scope and
>   unchanged.
>
> Cycle 1 prose below that references the tripwire is preserved as a
> historical record; the canonical scope envelope for the
> post-Cycle-2 PRD is this amendment block.

**Feature Branch**: `009-dependency-audit-remediation`
**Created**: 2026-04-21
**Status**: Draft
**Input**: Remediate four MEDIUM-severity repository-level findings surfaced by
the CISO Dependency Audit (AGE-304 / GH #18): F1 — `alpine:3.21` runtime base
is near End-Of-Life; F2 — `postgres`:`16-alpine` runtime drift vs. the
spec-complete PG18 target; F3 — `golang.org/x/crypto v0.48.0` is two minor
versions behind `v0.50.0`; F4 — 18 stale `postgres`:`16` references in
`specs/`. Board-amended on 2026-04-21: Alpine target is **3.23** (CQ-1);
the spec-tree sweep is **prescriptive** — blanket rewrite of all 18 refs,
no per-hunk historical preservation (CQ-2); the
`make spec-pg-version-check` CI tripwire is folded into the paired
Bundle B PR (CQ-3). Scope is strictly F1–F4; F5 (Kubernetes `:latest`)
and F6 (`openbao:latest` in system-tests helper) are explicitly out of
scope per board direction.

**Parent PRD**: [AGE-407](/AGE/issues/AGE-407) ·
[GH #18](https://github.com/bivas/agentkeeper/issues/18) · Board approval
[9c15cdb0](/AGE/approvals/9c15cdb0-ba0f-451e-9536-1ca65eb5e930) (GRANTED +
AMENDED 2026-04-21).

## User Scenarios & Testing *(mandatory)*

<!--
  Stories are ordered by priority. Each story is independently testable
  (can be delivered and verified on its own without blocking the others).
  The two board-approved PR bundles map to the two P1 stories:

  - US-1 — CISO audit-clean baseline + SE green builds (Bundle A: F1 + F3)
  - US-2 — Speckit-integrity + PG18 uniformity (Bundle B: F2 + F4 + tripwire)
  - US-3 — Future-spec drift prevention (the tripwire deliverable inside
           Bundle B — runs on its own as a structural guarantee)
-->

### User Story 1 — CISO Dependency Audit reports F1 & F3 as RESOLVED (Priority: P1)

The CISO runs the Dependency Analyser on a `main` branch that has received
the Bundle A remediation PR. The rolling audit tracker
([AGE-304](/AGE/issues/AGE-304)) reports F1 (Alpine EOL) and F3
(`x/crypto` ≥ 2 minors behind) as RESOLVED. No reachable CVEs are
introduced; the supply-chain posture is **net positive** — the repo is
back within policy for both the Alpine-EOL window and the
`≤ 1 minor behind` direct-dependency rule.

**Why this priority**: Bundle A is the mechanically low-risk,
CISO-pre-approved sweep. Landing it first closes the two most
time-sensitive findings (EOL pressure on F1, currency policy on F3)
and unblocks the higher-risk Bundle B by leaving only one active
dependency delta in flight at a time.

**Independent Test**: Apply the Bundle A runbook (one-line `Dockerfile`
bump to `alpine:3.23`, `go get golang.org/x/crypto@latest && go mod
tidy`) on a clean `main` working tree. Verify the four runtime service
images build; verify `make fmt`, `make lint`, `make test`,
`make test-system`, and `make vulncheck` all pass. Verify
`go list -m -u golang.org/x/crypto` reports no newer minor update, and
`git grep -n 'alpine:3\.21' Dockerfile` returns no match.

**System Test Requirement**: On the feature branch, run
`make test-system` (Testcontainers-backed) with the bumped runtime images
pulled from the local build, so the full service flow is exercised
against the 3.23-derived base. The Testcontainers suite must pass
end-to-end; the existing hardened `pgcontainer.Start` helper (90s startup
budget, combined log + listening-port wait, outer retry) remains in
effect with PG16 containers (US-2 swaps the PG runtime — US-1 does not).
A `make vulncheck` run inside CI must report zero reachable
vulnerabilities.

**Acceptance Scenarios**:

1. **Given** a clean working tree at `main`, **When** Bundle A is applied
   and `docker build --target client-auditor .` (and the equivalent for
   `client-admin`, `session-manager`, `secret-broker`) is run,
   **Then** all four images build successfully from the
   `alpine:3.23` runtime base with no `apk` failures for `ca-certificates`
   or `tzdata`.
2. **Given** Bundle A has been applied, **When** `go list -m -u
   golang.org/x/crypto` runs, **Then** the reported version is ≥ `v0.50.0`
   and the `(newer: ...)` annotation is absent (or, under the FR-031
   escape hatch, shows only a patch bump).
3. **Given** the Bundle A PR has merged to `main`, **When** the
   Dependency Analyser runs its next post-merge sweep on
   [AGE-304](/AGE/issues/AGE-304), **Then** F1 and F3 are marked RESOLVED
   and do not re-appear in subsequent daily sweeps.
4. **Given** `v0.50.0` adoption breaks `bcrypt` or `crypto/ssh` wrappers
   in session-manager or the OpenBao provider, **When** the escape hatch
   is exercised, **Then** `golang.org/x/crypto` is pinned to the nearest
   green minor (e.g., `v0.49.0`) and a follow-up issue re-raising F3
   for the failing minor is filed in the same cycle.

---

### User Story 2 — Repository uniformly runs on `postgres:18-alpine` with zero `postgres`:`16` in `specs/` (Priority: P1)

A Software Engineer landing the Bundle B remediation PR — the paired
runtime/test pin bump (F2) plus the prescriptive spec-tree sweep (F4) —
observes that every runtime and test-harness reference is
`postgres:18-alpine`, and `rg -c 'postgres`:`16' specs/` returns **zero**.
The speckit-integrity gap in `specs/002-client-admin/tasks.md`
(T206/T207/T217 previously checked `[X]` against an un-landed PG16→PG18
migration) is closed in the same PR. Future Spec Writers inherit PG18 as
the canonical repo pin.

**Why this priority**: Co-equal with US-1. PG18 is already the
spec-declared target (completed T206/T207/T217); leaving the runtime pin
on PG16 corrodes the speckit-integrity signal for every subsequent
completion claim in the repo, and stacks rebase risk on every new spec
that forks from the PG16-heavy 002/003/008 specs. The paired sweep is
the only way to avoid a regression where a PG18 runtime re-acquires a
PG16 reference via a new spec or test helper.

**Independent Test**: Apply the Bundle B runbook to a clean working tree
that already has Bundle A landed (or directly on `main`, if A has
merged): rewrite the four runtime/doc `postgres`:`16-alpine` pins to
`postgres:18-alpine`; rewrite every `postgres`:`16`/`postgres`:`16-alpine`
reference across the 18 matches in the five `specs/` files (prescriptive,
no historical exception); correct the T206/T207/T217 checkbox evidence
to match landed reality. Verify `make test-system` passes end-to-end on
PG18 containers.

**System Test Requirement**: On the feature branch, `make test-system`
must complete successfully with `pgcontainer.Start` pulling and starting
`postgres:18-alpine` containers. The hardened wait strategy (combined
log + listening-port, 90s startup budget, outer retry) must remain
unchanged. The client-auditor, client-admin, session-manager, and
secret-broker integration tests must all pass against the PG18 container
(including `gen_random_uuid()` and `initdb`-script-based schema bootstrap
as exercised by `deploy/postgres-init/01-create-admin-db.sh`).

**Acceptance Scenarios**:

1. **Given** Bundle B is applied, **When**
   `git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/` runs,
   **Then** no match is returned.
2. **Given** Bundle B is applied, **When** `rg -c 'postgres`:`16' specs/`
   runs, **Then** the result is `0` across all five previously-affected
   files (`specs/002-client-admin/plan.md`,
   `specs/002-client-admin/tasks.md`,
   `specs/003-session-manager/quickstart.md`,
   `specs/008-openbao-provider/tasks.md`,
   `specs/008-openbao-provider/quickstart.md`).
3. **Given** Bundle B is applied, **When** `make test-system` runs,
   **Then** every system test in the suite passes end-to-end against
   `postgres:18-alpine` containers with the existing hardened
   `pgcontainer.Start` wait strategy.
4. **Given** Bundle B is applied, **When** `specs/002-client-admin/tasks.md`
   T206/T207/T217 are re-reviewed, **Then** each item accurately reflects
   the landed state — the completed-task-vs-landed-code gap (F2
   speckit-integrity observation) is closed, either by the remediation
   PR landing the previously-claimed change or by a matched evidence
   update in the same PR.
5. **Given** the Bundle B PR has merged to `main`, **When** the
   Dependency Analyser runs its next post-merge sweep on
   [AGE-304](/AGE/issues/AGE-304), **Then** F2 and F4 are marked RESOLVED.

---

### ~~User Story 3 — Future PG16 re-introductions in `specs/` fail CI loud~~ *(WITHDRAWN — Cycle 2)*

*Withdrawn per direct human direction post-PR-20 review. Original story preserved below as historical record; not part of the post-Cycle-2 scope envelope.*

### ~~User Story 3 — Future PG16 re-introductions in `specs/` fail CI loud~~ (Priority: P1)

A future Spec Writer drafting `specs/NNN-…` reaches for a `postgres`:`16`
image tag out of muscle memory or copy-paste from a historical branch.
When they push the spec, CI fails non-zero with a human-readable
message pointing to `make spec-pg-version-check`. The drift is caught
before it can propagate to any new plan or task file, preserving the
PG18-uniform spec tree that US-2 establishes.

**Why this priority**: Without the tripwire, the PG18 uniformity
guaranteed by US-2 is one stale copy-paste away from regressing. The
board folded the tripwire into Bundle B (CQ-3 Option B) precisely so
that US-3 is a structural, CI-enforced property of the spec tree —
not a convention that relies on reviewer memory. P1 priority matches
its role as the durable guarantee behind US-2.

**Independent Test**: With Bundle B applied, run
`make spec-pg-version-check` on a clean tree — it exits `0`. Introduce
a deliberate `postgres`:`16` reference in any `specs/*.md` file, run
`make spec-pg-version-check` again — it exits non-zero with a
human-readable error message that names the offending file(s) or at a
minimum the `postgres`:`16` marker. The same target is wired into
`make lint` (or a dedicated blocking CI gate) so CI fails loud on PR.

**System Test Requirement**: A repository-level CI gate is invoked from
the standard PR pipeline. In the system-test suite (or the equivalent
lint/CI layer), an end-to-end check confirms that a new commit
introducing `postgres`:`16` under `specs/` causes the gate to fail, and
that a clean tree causes the gate to succeed. This verifies the
structural guarantee, not just the Makefile target.

**Acceptance Scenarios**:

1. **Given** Bundle B is applied on a clean tree, **When**
   `make spec-pg-version-check` runs, **Then** the command exits `0`.
2. **Given** Bundle B is applied, **When** any `postgres`:`16` reference
   is introduced under `specs/` and `make spec-pg-version-check` is
   re-run, **Then** the command exits non-zero with a human-readable
   message identifying that `postgres`:`16` has been re-introduced.
3. **Given** Bundle B is applied, **When** the PR CI pipeline runs,
   **Then** `make spec-pg-version-check` executes as part of
   `make lint` (or an equivalent blocking CI gate) and a failure of the
   target blocks PR merge.

---

### Edge Cases

- **`x/crypto v0.50.0` regression (FR-031 escape hatch).** If
  `v0.50.0` breaks `bcrypt` or `crypto/ssh` wrappers, the Bundle A PR
  pins to the nearest green minor (e.g., `v0.49.0`) and opens a
  follow-up issue re-raising F3 for the failing minor. The escape
  hatch is explicit — no silent downgrade, no skipped acceptance
  criterion.
- **PG18 behavioural incompatibility (F2 surfacing).** If `make
  test-system` fails on `postgres:18-alpine` (e.g., `initdb` script,
  `gen_random_uuid()`, pool configuration), Bundle B pauses and the
  failing surface is documented in the PR thread before any rewrite
  lands. The paired sweep is reversible on a single feature branch; no
  partial merge is permitted.
- **Historical narrative recovery for F4.** Because the board chose
  the prescriptive sweep (CQ-2), the PG16→PG18 migration audit trail is
  no longer visible in spec prose. Auditors recover the history via
  `git log -p specs/002-client-admin/plan.md` or `git blame` rather
  than in-file narrative. This trade-off is explicit in the PRD §12 /
  §0 board-amendment block.
- **Tripwire surfaces a legitimate `postgres`:`16` reference.** If a
  future spec *must* reference `postgres`:`16` (e.g., describing a
  historical migration), the author updates `make spec-pg-version-check`
  to permit a narrowly-scoped allow-list entry alongside the spec PR.
  The tripwire is not permitted to be silently disabled or weakened
  via a commit that only removes the target.
- **Scope-boundary violation (F5/F6 drift).** A PR that touches
  `deploy/kustomize/**` image-tag keys, `tests/system/openbao_helpers_test.go`,
  or any other out-of-scope file is rejected at code review regardless
  of reviewer consensus on the change's merit; F5 and F6 are explicitly
  out of scope for this PRD and require a separate PRD.
- **Scope-boundary violation (unrelated churn).** A PR that bundles
  docs churn, refactors, or feature work alongside F1–F4 is rejected
  at code review. Bundle A and Bundle B are the only two permitted PR
  shapes for this PRD.

## Requirements *(mandatory)*

### Functional Requirements

**F1 — Alpine 3.21 EOL**

- **FR-010**: The runtime `Dockerfile` MUST set
  `FROM alpine:3.23 AS runtime` for the `runtime` stage shared by all
  four service images (board-amended CQ-1). `alpine:3.22` MUST NOT
  appear as an interim target.
- **FR-011**: All four service images (`client-auditor`, `client-admin`,
  `session-manager`, `secret-broker`) MUST build successfully from the
  bumped Alpine base via `make docker-build` or
  `docker build --target <service> .`.
- **FR-012**: The builder stage MAY remain on `golang:1.26-alpine` or
  later; no Go-version bump is in scope for this PRD.

**F2 — `postgres`:`16-alpine` runtime drift**

- **FR-020**: Every active `postgres`:`16-alpine` runtime pin in the repo
  MUST be replaced with `postgres:18-alpine`. The `pgcontainer` helper,
  the system-test helper, the Postgres init hook, and the developer docs
  MUST all reference PG18.
- **FR-021**: `make test-system` MUST pass end-to-end on PG18 containers
  via the hardened `pgcontainer.Start` helper (combined log +
  listening-port wait, 90 s startup budget, outer retry).
- **FR-022**: The speckit-integrity gap in
  `specs/002-client-admin/tasks.md` T206/T207/T217 MUST be closed in the
  same PR: either by landing the previously-claimed PG16→PG18 change or
  by a matched evidence-update commit that reflects landed reality.

**F3 — `golang.org/x/crypto` two minors behind**

- **FR-030**: `go.mod` MUST pin `golang.org/x/crypto` to a version
  ≥ `v0.50.0`, keeping the direct dependency within one minor version
  of the latest upstream release at merge time.
- **FR-031**: If `v0.50.0` adoption breaks `bcrypt` or `crypto/ssh`
  wrappers in session-manager or the OpenBao provider, the remediation
  MAY pin to the nearest green minor (e.g., `v0.49.0`) and MUST open a
  follow-up issue re-raising F3 for the failing minor. Silent
  downgrades are prohibited.
- **FR-032**: `go mod tidy` MUST run after the bump. `go.sum` churn is
  expected; no unrelated `go.mod` modifications may ride along.

**F4 — Spec-tree `postgres`:`16` drift (prescriptive sweep)**

- **FR-040**: All `postgres`:`16` / `postgres`:`16-alpine` references in the
  `specs/` tree MUST be rewritten to `postgres:18` / `postgres:18-alpine`.
  The sweep is blanket and prescriptive (board-amended CQ-2) — no
  per-hunk classification, no historical-narrative preservation in
  spec prose.
- ~~FR-041~~: *(Retracted by board amendment CQ-2.)* The LLD MUST NOT
  introduce a prescriptive-vs-historical classification step; all 18
  references are in scope for rewrite.
- **FR-042**: After the sweep, `rg -c 'postgres`:`16' specs/` MUST return
  **zero**. There is no permitted historical-narrative exception
  (board-amended CQ-2).
- ~~**FR-043**~~ *(WITHDRAWN — Cycle 2 — see top-of-file amendment block)*: A CI tripwire `make spec-pg-version-check` MUST be added
  in the same PR as the Bundle B sweep (board-amended CQ-3 Option B).
  The target MUST fail non-zero with a human-readable message when
  `rg 'postgres`:`16' specs/` matches (raw `rg` exit `0`); it MUST also
  propagate non-zero when `rg` itself errors (raw `rg` exit `>1`,
  e.g., permission denied, invalid glob, I/O failure), surfacing
  `rg`'s stderr to the caller rather than suppressing it. The target
  MUST NOT collapse the `>1` error branch into the "clean tree"
  branch — a naïve `if rg -l …; then FAIL; fi` pattern is prohibited
  (see `contracts/spec-pg-version-check.md` §9). The target MUST be
  wired into `make lint` (or a dedicated CI gate with lint-equivalent
  blocking posture) so silent reintroduction cannot land.

**Scope envelope**

- **FR-050**: Scope is strictly F1–F4. F5 (Kubernetes `:latest` tags)
  and F6 (`openbao:latest` in `tests/system/openbao_helpers_test.go`)
  are explicitly OUT OF SCOPE. Any PR filed against this PRD that
  modifies `deploy/kustomize/**` image-tag keys or
  `tests/system/openbao_helpers_test.go` MUST be rejected at code
  review.
- **FR-051**: No unrelated feature work, refactors, or docs churn may
  ride along. Bundle A (F1 + F3) and Bundle B (F2 + F4 + F4 tripwire)
  are the only two permitted PR shapes for this PRD.

**Process / quality gates**

- **FR-060**: `make fmt`, `make lint`, `make test`, `make test-system`,
  and `make vulncheck` MUST all pass locally and in CI before the PR
  is filed, per the constitution's mandatory delivery rules (Principles
  I and V).
- **FR-061**: `make test` MUST cover unit-level coverage for any
  behavioural change introduced by the dependency bumps (e.g., bcrypt
  wrapper path if `x/crypto` minor-bump touches it); `make test-system`
  MUST cover end-to-end coverage for PG18 containers per US-2.
  (Constitution Principle I — unit AND system tests MUST both be
  present.)

**Observation (not itself a FR — documented for traceability)**

- The speckit-integrity gap in `specs/002-client-admin/tasks.md`
  T206/T207/T217 is surfaced as an FR (FR-022) — it is not a stand-alone
  Functional Requirement of F2, but a mandatory deliverable of the
  remediation PR that touches the PG16 pin.

### Key Entities

This PRD introduces no new runtime entities, no new data stores, and no
new persistent records. The artifacts modified are purely build-time
/ repository-level:

- **Runtime Dockerfile image** — the single `runtime` stage shared by
  all four service images (`client-auditor`, `client-admin`,
  `session-manager`, `secret-broker`); sole base-image change surface
  for F1.
- **Go module manifest (`go.mod` / `go.sum`)** — direct dependency
  `golang.org/x/crypto`; sole surface for F3.
- **PG container pin (`internal/testutil/pgcontainer/pgcontainer.go`
  and co-located doc / test / init-script files)** — the 4-file set
  that carries the runtime and test-harness `postgres`:`16-alpine`
  pin; sole surface for F2.
- **Spec-tree PG references (`specs/002-client-admin/plan.md`,
  `specs/002-client-admin/tasks.md`,
  `specs/003-session-manager/quickstart.md`,
  `specs/008-openbao-provider/tasks.md`,
  `specs/008-openbao-provider/quickstart.md`)** — 5 files / 18 refs;
  sole surface for F4 prescriptive sweep.
- ~~**Repository `Makefile` + CI gate wiring**~~ *(WITHDRAWN — Cycle 2)*: new
  `spec-pg-version-check` target and its wiring into `make lint` (or an
  equivalent blocking CI gate); sole surface for FR-043 (CQ-3 Option B).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The Dependency Analyser's next post-merge sweep on
  [AGE-304](/AGE/issues/AGE-304) after Bundle A and Bundle B both
  merge reports F1, F2, F3, and F4 as RESOLVED, and subsequent daily
  sweeps do not re-introduce them.
- **SC-002**: `make vulncheck` reports zero reachable CVEs on the
  merged `main` branch after both bundles land. The pre-existing
  `govulncheck` clean baseline is preserved.
- **SC-003**: After both bundles merge, `git grep -n 'alpine:3\.21'
  Dockerfile`, `git grep -n 'alpine:3\.22' Dockerfile`,
  `git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/`, and
  `rg -c 'postgres`:`16' specs/` each return zero matches.
- **SC-004**: After both bundles merge,
  `go list -m -u golang.org/x/crypto` reports no newer minor update
  available (or, under the FR-031 escape hatch, reports only a patch
  bump and references the filed follow-up issue).
- **SC-005** *(amended — Cycle 2)*: Each of the **two** in-scope user
  stories (US-1, US-2) has at least one passing end-to-end system test
  using Testcontainers on the feature branch (per constitution
  Principle I); US-1 and US-2 are covered by the existing
  Testcontainers suites running against the bumped Alpine / PG18
  bases. The original US-3 sub-clause is **withdrawn** along with US-3
  itself (see top-of-file amendment block).
- **SC-006**: 100 % of the 18 `postgres`:`16` references in the five
  spec files are rewritten by the Bundle B sweep. No historical-narrative
  exception is preserved; no allow-list entry is added.
- ~~**SC-007**~~ *(WITHDRAWN — Cycle 2)*: The Bundle B PR contains the `make spec-pg-version-check`
  deliverable (Makefile target + CI gate wiring) — there is no separate
  follow-up sub-issue for the tripwire. [AGE-410](/AGE/issues/AGE-410)
  remains `cancelled` as superseded by CQ-3 Option B.
- **SC-008**: Bundle A and Bundle B each land as a single atomic PR
  consistent with FR-051. No PR filed against this PRD bundles
  unrelated feature work or docs churn, and no PR touches
  `deploy/kustomize/**` image tags or
  `tests/system/openbao_helpers_test.go`.

## Assumptions

- **Sequencing with 008-openbao-provider is already satisfied.** The
  `008-openbao-provider` PRD has merged to `main` (squash commit
  `ef82327`, 2026-04-21T18:38:30Z). The hard sequencing gate from PRD
  §11 is cleared and this spec's branch (`009-dependency-audit-remediation`)
  is cut from the post-merge `main` HEAD.
- **No API / UI surface change.** This PRD introduces no new HTTP or
  MCP endpoints, no new CLI flags, no new schema changes, and no UI
  surfaces (Agentkeeper has no UI today). PRD §6 (API Reference) and
  §8 (UI Mockups) are explicitly `Not applicable` with rationale.
- **PG18 is wire-compatible for all pgx/v5 usage in the repo.**
  `gen_random_uuid()` is a Postgres-core function in both PG16 and
  PG18; existing initdb scripts (`deploy/postgres-init/*`) and pool
  configuration are expected to work unchanged. Any behavioural
  incompatibility surfaced by `make test-system` on PG18 is
  remediated in the Bundle B PR, not deferred.
- **`x/crypto` API is stable across v0.48 → v0.50.** The bcrypt and
  `crypto/ssh` wrappers in session-manager and the OpenBao provider
  are expected to compile and run unchanged. The FR-031 escape hatch
  exists for the one non-zero risk case; it is not an expected path.
- **The repository-level CI gate is the only blocking-layer for
  FR-043.** The tripwire does not need to appear as a pre-commit hook
  or a local developer linter; `make lint` (or a CI-only equivalent)
  is sufficient per board direction.
- **Historical audit trail for PG16→PG18 is recoverable from git.**
  The board's CQ-2 prescriptive choice consciously trades in-spec
  narrative preservation for blanket uniformity. Reviewers and
  auditors who need the migration history use `git log -p specs/…`
  and `git blame` rather than in-file prose.
- **Existing Testcontainers harness remains authoritative for
  system-test coverage.** The hardened `pgcontainer.Start` helper
  (spec-002) already covers the 90 s startup budget / combined wait /
  outer retry pattern; this PRD does not change the harness, only
  the container image tag it pulls.

## Dependencies

- **PRD tracker:** [AGE-407](/AGE/issues/AGE-407) (this feature) with
  sub-issues [AGE-408](/AGE/issues/AGE-408) (Bundle A — F1 + F3) and
  [AGE-409](/AGE/issues/AGE-409) (Bundle B — F2 + F4 + tripwire).
  [AGE-410](/AGE/issues/AGE-410) is `cancelled` as superseded by CQ-3
  Option B.
- **Board approval:**
  [9c15cdb0](/AGE/approvals/9c15cdb0-ba0f-451e-9536-1ca65eb5e930) —
  GRANTED + AMENDED on 2026-04-21. CQ-1 → `alpine:3.23`. CQ-2 →
  prescriptive sweep. CQ-3 → tripwire folded into Bundle B.
- **Parent audit tracker:** [AGE-304](/AGE/issues/AGE-304) — CISO
  Dependency Audit rolling tracker (post-merge verification surface).
- **Upstream merge baseline:** `main @ ef82327` (post-008 merge) —
  the feature branch is cut from this SHA and all runbook commands
  reference it as the starting point.
- **Constitution:** `.specify/memory/constitution.md` (Principles I,
  II, V; Technical Standards; Delivery Workflow & Quality Gates).
- **Existing harness:**
  `internal/testutil/pgcontainer/pgcontainer.go` (hardened PG wait
  strategy from spec-002) remains the PG18 Testcontainers entry point.

## Out of Scope

- **F5 — Kubernetes `:latest` tags in `deploy/kustomize/**`.** Tracked
  separately; not touched by this PRD. Any PR filed here that modifies
  a Kustomize image-tag key is rejected at code review.
- **F6 — `openbao:latest` in `tests/system/openbao_helpers_test.go`.**
  Tracked separately; not touched by this PRD.
- **Go toolchain bump.** The builder stage (`golang:1.26-alpine`) and
  module `go` directive are unchanged. FR-012 explicitly carves this
  out.
- **OpenBao client bump.** `github.com/openbao/openbao/api/v2` remains
  at `v2.5.1`; no re-pinning is part of this PRD.
- **Bcrypt cost factor change.** Security considerations remain
  unchanged; no cost-factor tuning is part of this PRD.
- **CVE triage.** `govulncheck` is clean today; this PRD is hygiene
  and policy-compliance, not incident response.

*End of specification.*
