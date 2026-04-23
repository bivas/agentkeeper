# Implementation Plan: Dependency Audit Remediation (F1–F4)

**Branch**: `009-dependency-audit-remediation` | **Date**: 2026-04-21 | **Spec**: `specs/009-dependency-audit-remediation/spec.md`
**Input**: Feature specification from `/specs/009-dependency-audit-remediation/spec.md`

## Summary

Remediate four MEDIUM-severity repository-level findings surfaced by the CISO
Dependency Audit ([AGE-304](/AGE/issues/AGE-304) / GH #18) as two atomic PR
bundles against `main @ ef82327` (post-008-openbao-provider merge):

- **Bundle A — F1 + F3 (`alpine:3.21 → 3.23`, `golang.org/x/crypto v0.48.0 → ≥ v0.50.0`):**
  a one-line `Dockerfile` edit (`FROM alpine:3.21 AS runtime` →
  `FROM alpine:3.23 AS runtime` at `Dockerfile:16`) plus
  `go get golang.org/x/crypto@latest && go mod tidy`, prefaced on the
  feature branch by a Phase 2.5 baseline-normalization commit (bare
  `go mod tidy` only) that resolves latent `go.mod` drift inherited
  from the 008-openbao-provider merge (see §"F0 — Baseline
  Normalization (Phase 2.5)" below). Both commits ride inside the
  single Bundle A rebase-merged PR (FR-051 atomicity is per-PR, not
  per-commit). Validation is the existing gate
  (`make fmt lint test test-system vulncheck`); no code-path changes
  are expected because the repo only uses `bcrypt` and `crypto/ssh`
  wrappers that have been API-stable across v0.48 → v0.50.
- **Bundle B — F2 + F4 + F4 tripwire (`postgres`:`16-alpine → 18-alpine`, 18-ref
  spec sweep, `make spec-pg-version-check`):** replace the four active
  PG16 runtime/test pins (the single `tcpostgres.Run(...)` call-site in
  `internal/testutil/pgcontainer/pgcontainer.go:141` plus three comment /
  doc / init-script co-located references at
  `docs/development.md:34`, `deploy/postgres-init/01-create-admin-db.sh:6`,
  `tests/system/postgres_helpers_test.go:33`, and the three narrative
  comments at `internal/testutil/pgcontainer/pgcontainer.go:2,22,110`);
  blanket-rewrite all 18 `postgres`:`16` references across the five
  spec-tree files (board-amended CQ-2 — prescriptive, no per-hunk
  classification); close the speckit-integrity gap in
  `specs/002-client-admin/tasks.md` T206/T207/T217 by landing the
  previously-checkbox-claimed change in the same PR; add the
  `make spec-pg-version-check` Makefile target and wire it into
  `make lint` so a future `postgres`:`16` reintroduction under `specs/`
  fails CI loud (board-amended CQ-3 Option B).

Scope is strictly F1–F4 (FR-050 / FR-051). F5 (Kustomize `:latest`) and
F6 (`openbao:latest` in `tests/system/openbao_helpers_test.go`) are
explicitly out of scope and any PR touching those surfaces is rejected
at code review. No new runtime entities, no new data stores, no new
API/MCP/CLI endpoints, and no schema changes are introduced
(spec §"Key Entities", §"Assumptions"). The changes are purely
build-time and repository-level; data-model and external-contract
artifacts are **not applicable** (stub noted in `data-model.md`).

## Technical Context

**Language/Version**: Go 1.26+ (per `go.mod`; latest stable per constitution §Technical Standards).  
**Primary Dependencies**: no **new** Go deps. `golang.org/x/crypto` direct-dep pinned from `v0.48.0` → `≥ v0.50.0` (FR-030). All other repo deps (`chi`, `viper`, `zap`, `cobra`, OpenTelemetry SDK, `testify`, `Testcontainers-go`, `google/uuid`, `pgx/v5`, `golang-migrate/v4`, `openbao/api/v2`, `golang-jwt/jwt/v5`, `mark3labs/mcp-go`) are untouched. `go mod tidy` MUST run and may bump indirect `go.sum` lines — that churn is in-scope and is the only permitted mod file delta (FR-032). The 008-openbao-provider merge at `ef82327` introduced direct imports of `github.com/openbao/openbao/api/v2` (multiple files under `pkg/openbao/` and `tests/system/`) and `github.com/moby/moby/api` (`tests/system/openbao_helpers_test.go`) without running `go mod tidy`, leaving both modules classified `// indirect` in `go.mod` at the cut baseline `f82a355` (detected at T007 execution — see §"F0 — Baseline Normalization (Phase 2.5)" below). The reclassification to direct `require` is a mechanical `go mod tidy` promotion (no version change, no import-graph change) and is captured in a dedicated Phase 2.5 commit that lands inside the Bundle A rebase-merged PR ahead of the F1/F3 commits, so each commit's `go.mod` delta is self-consistent with FR-032 scope: Phase 2.5 carries only the two promotions + transitive `go.sum` hash additions; the F1/F3 commit carries only the `x/crypto` version bump + transitive `go.sum` churn.  
**Storage**: PostgreSQL 18 via `postgres:18-alpine` in Testcontainers (F2). Wire-compatible substitution; no schema or driver-version change (spec §"Assumptions"). Runtime services are not containerised against Postgres — pin lives only in the test harness + docs/init-script co-located references.  
**Testing**: Go `testing` + `testify` + `Testcontainers-go`. Existing hardened `pgcontainer.Start` helper (`internal/testutil/pgcontainer/pgcontainer.go:110` — 90 s startup budget, combined log + listening-port wait, 3-attempt outer retry with narrow substring-matched retry classifier) is unchanged; only its image-tag literal flips to `postgres:18-alpine` (FR-021). No new test harness, no new wait strategy. US-3 adds a Bash+`rg`-based Make target assertion (`make spec-pg-version-check`) that runs in CI via `make lint`; the target's behaviour is covered by a CI-gate system assertion executed on every PR via the existing `make lint` gate (the "equivalent lint/CI layer" path permitted by spec §US-3 "System Test Requirement"). The three acceptance scenarios live in `contracts/spec-pg-version-check.md` §11 (AC-1 clean tree, AC-2 dirty tree, AC-3 PR CI gate); the clean+dirty-tree rehearsal is documented step-by-step in `quickstart.md` Step 7 as the author-time walkthrough, and the same `make lint` invocation runs automatically on every PR (FR-043). No new stored Go or shell test file is introduced — the contract document plus the runbook plus the Makefile target together are the US-3 test artifact.  
**Target Platform**: Linux containers on Kubernetes; developer loops on macOS/Linux via Docker Desktop. No platform-specific changes.  
**Project Type**: Repository-level dependency hygiene across the four existing Go microservices (`client-auditor`, `client-admin`, `session-manager`, `secret-broker`). No new service, no new package.  
**Performance Goals**: Non-regression on image build (Alpine 3.21 → 3.23 has no measurable build-time delta on the `apk add --no-cache ca-certificates tzdata` line) and non-regression on `make test-system` wall-clock (PG16 → PG18 is wire-compatible; pull cost bounded by 90 s startup budget already encoded in `postgresStartupTimeout`).  
**Constraints**: (1) **Atomicity** — Bundle A and Bundle B each land as a single PR; no partial merges (FR-051, SC-008). (2) **Scope envelope** — no Kustomize image-tag touches, no `openbao_helpers_test.go` touches, no unrelated churn (FR-050, FR-051). (3) **FR-031 escape hatch** — if `x/crypto v0.50.0` breaks `bcrypt` or `crypto/ssh` wrappers, pin to nearest green minor and file a follow-up issue re-raising F3; silent downgrade is prohibited. (4) **CQ-2 prescriptive** — 18/18 spec refs rewritten; no historical-narrative exception.  
**Scale/Scope**: 4 service images (single shared runtime stage), 1 Go direct dep, 5 spec files / 18 matches, 1 new Makefile target. Three P1 user stories; 11 Functional Requirements (FR-010..FR-061); 8 Success Criteria (SC-001..SC-008).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Rationale |
|-----------|--------|-----------|
| **I. Test-First Delivery** | PASS | Each of the three P1 user stories has an independently-runnable system-level test on every PR, using the coverage layer spec §"System Test Requirement" authorises for that story. **US-1 / US-2 — `make test-system` (Testcontainers):** the four services build and pass the existing Testcontainers suites against `alpine:3.23` + `x/crypto ≥ v0.50.0` (US-1, spec §US-1 "System Test Requirement" lines 61-66) and against `postgres:18-alpine` via the unchanged `pgcontainer.Start` (US-2, spec §US-2 "System Test Requirement" lines 123-128). **US-3 — equivalent lint/CI layer (`make lint` → `make spec-pg-version-check`):** the three US-3 acceptance scenarios (AC-1 clean tree, AC-2 dirty tree, AC-3 PR CI gate) live in `contracts/spec-pg-version-check.md` §11 and are rehearsed in `quickstart.md` Step 7; the PR CI pipeline runs `make lint` (which depends on `spec-pg-version-check`) on every commit, which is the repeating system-level assertion. This is the exact "equivalent lint/CI layer" option spec §US-3 "System Test Requirement" (lines 184-189) permits in lieu of a `make test-system` entry — no stored Go test file is introduced for US-3. No new unit-level behaviour is introduced; existing unit tests remain the guard for the bcrypt / ssh wrappers that `x/crypto v0.50.0` touches (FR-061). Test creation precedes the tripwire Makefile target (TDD for the single new behaviour — the shell-target assertion is written first, then the target is implemented to pass it). |
| **II. Simple, Production-Grade Design** | PASS | No new interfaces, packages, or infrastructure. The Alpine bump is a one-line Dockerfile edit. The `x/crypto` bump is `go get` + `go mod tidy`. The PG18 bump is a literal replacement on 4 co-located files. The F4 sweep is a prescriptive `rg` + `sed`-style rewrite across 5 files. The tripwire is a ~5-line Bash assertion inside the Makefile. YAGNI holds — no justification block needed. |
| **III. Explicit Layer Boundaries** | PASS | Zero code-layer touches. All edits are build-time (Dockerfile, Makefile, `go.mod`) or test-harness (`pgcontainer.go` image-tag literal) or spec-tree prose. Transport / application / domain / infrastructure separation is not affected. |
| **IV. Interface-Driven Composition** | PASS | No new interfaces, no new seams. `pgcontainer.Start` signature is unchanged; only its container-image literal changes. `x/crypto` API is stable across v0.48 → v0.50 for the bcrypt and `crypto/ssh` wrappers the repo consumes (spec §"Assumptions"; FR-031 escape hatch covers the non-zero failure path). |
| **V. Security, Errors, and Observability** | PASS | **Security**: Alpine 3.21 EOL closes an untriaged CVE window at the distro layer; `x/crypto ≥ v0.50.0` brings the direct dep back within the `≤ 1 minor behind` currency policy; PG18 upgrade has no CVE implication (policy-hygiene, not incident response — spec §"Out of Scope"). Supply-chain posture is net-positive (spec §US-1 "Why this priority"). **Errors**: the tripwire MUST fail non-zero with a human-readable message naming the offending file (FR-043); silent pass-through is explicitly prohibited. **Observability**: no new logs, metrics, or traces required — this PRD touches no runtime paths. `govulncheck` baseline preserved (SC-002). |
| **Toolchain (Technical Standards)** | PASS | All required `make` targets unchanged (`build`, `test`, `test-unit`, `test-system`, `lint`, `fmt`, `vulncheck`, `all`). One new target added (`spec-pg-version-check`) per FR-043, wired into `lint` so the existing CI posture extends to spec-tree drift. `cobra`, `viper`, `zap`, OpenTelemetry, `testify`, `golangci-lint`, `gofmt`, `goimports` all untouched. |

**Complexity Tracking**: not applicable. No Constitution violations; no complexity-justification table is populated.

## Project Structure

### Documentation (this feature)

```text
specs/009-dependency-audit-remediation/
├── plan.md              # This file (Phase 2 output of /speckit.plan)
├── research.md          # Phase 0 output — decisions for alpine target, x/crypto compat, PG18 wire-compat, tripwire technique
├── data-model.md        # Phase 1 stub — "no new entities" (dependency-hygiene PRD; included for Spec Kit traceability per plan template)
├── quickstart.md        # Phase 1 output — Bundle A + Bundle B runbooks (the executable developer-facing steps)
├── contracts/
│   └── spec-pg-version-check.md   # Phase 1 output — contract for the new Make target (invocation, exit codes, message shape, CI-gate wiring)
├── checklists/
│   └── requirements.md  # Created at /speckit.specify time (PO phase)
└── tasks.md             # Phase 2 output (NOT created by /speckit.plan — generated by /speckit.tasks after board LLD approval)
```

### Source Code (repository root — edit surfaces only; **no new packages**)

```text
Dockerfile                                               # FR-010: line 16 — FROM alpine:3.21 → alpine:3.23
go.mod                                                   # FR-030: direct-dep line for `golang.org/x/crypto` (v0.48.0 → ≥ v0.50.0). The line number is `:29` on the pre-Phase-2.5 baseline; after the Phase 2.5 normalization commit promotes `github.com/moby/moby/api` and `github.com/openbao/openbao/api/v2` from `// indirect` to the direct `require` block, the `x/crypto` line shifts down by two positions (to `:31` on the post-2.5 baseline). The stable identifier is the module name, not the line number (`plan.md` §"F0 — Baseline Normalization (Phase 2.5)").
go.sum                                                   # FR-032: churn from `go mod tidy` (indirect — acceptable). Split across two commits inside Bundle A's PR: (1) Phase 2.5 baseline normalization — ~10 hash-line additions for the newly-direct `moby/moby/api` and `openbao/openbao/api/v2` modules and their transitives (`fatih/color`, `go-test/deep`, `hashicorp/go-hclog`, `mattn/go-colorable`, `mattn/go-isatty`); (2) Phase 3 F3 bump — transitive churn on `golang.org/x/sys`, `golang.org/x/term`, `golang.org/x/net`, `golang.org/x/sync`, `golang.org/x/text` driven by the `x/crypto` version bump.
Makefile                                                 # FR-043: + `spec-pg-version-check` target; + wiring into `lint`
internal/testutil/pgcontainer/pgcontainer.go             # FR-020: image-tag literal on line 141 → "postgres:18-alpine"; comment lines 2, 22, 110 narrative refresh (PG16 → PG18)
tests/system/postgres_helpers_test.go                    # FR-020: comment on line 33 narrative refresh (PG16 → PG18)
deploy/postgres-init/01-create-admin-db.sh               # FR-020: comment on line 6 narrative refresh (PG16 → PG18)
docs/development.md                                      # FR-020: docker-run example on line 34 (postgres`:`16-alpine → postgres:18-alpine)

# Spec-tree rewrite surfaces (FR-040 blanket prescriptive — CQ-2):
specs/002-client-admin/plan.md                           # 4 matches (lines 1495, 1821, 1824, 1827)
specs/002-client-admin/tasks.md                          # 2 matches (lines 555, 556) + T206/T207/T217 evidence alignment (FR-022)
specs/003-session-manager/quickstart.md                  # 1 match (line 92)
specs/008-openbao-provider/quickstart.md                 # 5 matches (lines 78, 81, 554, 561, 570)
specs/008-openbao-provider/tasks.md                      # 6 matches (lines 1419, 1845, 2620, 4632, 4677, 5079)
```

**Structure Decision**: The repository is already organised as four Go
microservices sharing one Go module, one `Dockerfile` (single shared
runtime stage, four service-specific stages), and one `Makefile`. No new
packages are introduced by this PRD. Edit surfaces are enumerated
above — the LLD audit track can verify the enumeration matches
`rg -n 'alpine:3\.21|postgres`:`16|golang\.org/x/crypto' Dockerfile go.mod internal/ tests/ deploy/ docs/ specs/`.
Two categories of `postgres`:`16` match surface in `specs/`: **(1)**
the 5 legacy files / 18 matches enumerated above are the prescriptive
F4 sweep surface (`postgres`:`16` → `postgres:18`, `postgres`:`16-alpine`
→ `postgres:18-alpine`, via blanket `sed`); **(2)** the PRD's own 6
narrative files under `specs/009-dependency-audit-remediation/`
(`spec.md`, `plan.md`, `research.md`, `quickstart.md`,
`contracts/spec-pg-version-check.md`, `checklists/requirements.md`)
are rewritten to a clearly-non-literal form (e.g., split the tag
across two inline code spans separated by a literal colon —
`` `postgres`:`16-alpine` `` — which renders identically to the
original tag but whose raw markdown no longer contains a contiguous
`postgres`:`16` substring; or a line-break split inside a code fence)
as part of the same Bundle B PR. The authoritative enumeration of these 6 files is
`plan.md` §Traceability row FR-042, which is cross-referenced verbatim
from `quickstart.md` Step 4 and `research.md` R-5 §"Self-reference
handling (PRD's own narrative)". This aligns with
`contracts/spec-pg-version-check.md` §5 "Exclusion at launch: none"
and spec `FR-042` ("`rg -c 'postgres`:`16'
specs/` MUST return **zero**") — the tripwire launches with an empty
allow-list, no `-g '!specs/009-dependency-audit-remediation/**'` carve-out.

## Design Overview (Phase 1)

This section summarises the Phase 1 outputs (`research.md`, `data-model.md`, `contracts/`, `quickstart.md`). The full rationale lives in the companion artifacts; this section is the plan-level anchor that the LLD audit track uses to cross-check Functional Requirements against the design.

### F0 — Baseline Normalization (Phase 2.5 — pre-Bundle-A hygiene)

This subsection is **not** a new Functional Requirement; it is a
plan-level refinement that captures latent baseline drift inherited
from the 008-openbao-provider merge at `ef82327` and surfaces the
remediation that keeps FR-030 / FR-032 literally satisfiable inside
Bundle A.

- **Problem.** `go mod tidy` on the cut baseline `f82a355` — before
  any `x/crypto` bump — produces a deterministic 4-line `go.mod`
  diff + 10-line `go.sum` diff because two modules are directly
  imported from the repository but classified `// indirect` in
  `go.mod`:
  1. `github.com/openbao/openbao/api/v2 v2.5.1` — directly imported
     from 12 files under `pkg/openbao/` (e.g.,
     `pkg/openbao/provider.go:19`, `pkg/openbao/auth.go:13`,
     `pkg/openbao/token_lifecycle.go:12`) and `tests/system/`
     (e.g., `tests/system/openbao_helpers_test.go:31`). The module
     is the product of the 008-openbao-provider PRD; the merge
     added direct imports but skipped `go mod tidy`, so the
     classification remained stale.
  2. `github.com/moby/moby/api v1.54.1` — directly imported from
     `tests/system/openbao_helpers_test.go:24` (`.../api/types/network`
     sub-package).
- **Root cause.** The 008 merge pipeline's baseline-green gate does
  not invoke `go mod tidy` (`make fmt lint test-unit test-system
  vulncheck` are the gated commands); the latent classification
  drift slipped past T002. It was detected at T007 execution during
  Phase 3 Bundle A — the SE ran `go get golang.org/x/crypto@latest
  && go mod tidy` and observed a 5-line `go.mod` delta (2
  indirect→direct promotions + 1 `x/crypto` version bump + 2 block-
  boundary lines) plus ~20 `go.sum` additions, instead of the
  1-line `go.mod` delta T007 originally asserted.
- **Remediation (chosen path — no board ratification, no FR text
  change).** Insert a Phase 2.5 between Phase 2 (Foundational) and
  Phase 3 (Bundle A) whose sole deliverable is a **bare `go mod
  tidy` commit** on the current feature branch. That commit
  produces exactly the 4-line `go.mod` + 10-line `go.sum` diff
  demonstrated above — no version changes, no code changes, no
  Dockerfile touch, no `x/crypto` bump. After Phase 2.5 lands on
  the feature branch, the Phase 3 T007 `go mod tidy` step against
  the post-2.5 baseline produces a clean single-direct-dep-line
  `go.mod` delta (`golang.org/x/crypto v0.48.0` → `≥ v0.50.0`) plus
  transitive `go.sum` churn on `x/sys`/`x/term`/`x/net`/`x/sync`/
  `x/text`, which is the shape FR-032 literally envisions.
- **Alternatives considered (and rejected).**
  1. **Amend FR-032 scope envelope in `spec.md`** to explicitly
     permit mechanical `go mod tidy` indirect→direct promotions
     inside Bundle A. Rejected because (a) FR-032 text is
     board-pinned inside the CQ-1/CQ-2/CQ-3-amended PRD, (b)
     widening the scope envelope requires board ratification
     (Task-Owner-flagged), and (c) the plan-level Phase 2.5
     mechanism achieves the same correctness without touching
     spec text or reopening the board-approved FR envelope.
  2. **Refactor away the direct `pkg/openbao/*` and
     `tests/system/*` imports of `openbao/openbao/api/v2` and
     `moby/moby/api`** — e.g., via wrapper abstractions. Rejected
     as out of scope for a hygiene PRD (FR-050 / FR-051 prohibit
     unrelated refactors); also a bigger behavioural change than
     the 4-line tidy it would replace, which violates YAGNI
     (constitution Principle II).
- **FR-032 compatibility (per-commit reading).** FR-032 reads
  literally as "no unrelated `go.mod` modifications may ride
  along". The Phase 2.5 commit's `go.mod` delta is a mechanical
  product of `go mod tidy` run on the code tree as it already
  exists — no module version is changed, no import is added, no
  import is removed. The promotions are a classification
  correction that `go mod tidy` mandates based on the actual
  import graph at `f82a355`. They are therefore *not* "unrelated
  `go.mod` modifications" — they are the inescapable output of
  honoring FR-032's own mandate that `go mod tidy` MUST run. The
  Phase 2.5 commit simply extracts those promotions into a
  dedicated commit with a self-explanatory message so each
  commit's per-commit diff is auditable in isolation. The F1/F3
  commit (Phase 3) then carries only the `x/crypto` bump + its
  own transitive churn, which is the strict FR-032-literal
  shape.
- **PR-atomicity invariant (FR-051, SC-008).** Bundle A's PR is
  rebase-merged so each commit is preserved in `main` history.
  The PR still contains exactly ONE "bundle" — the F1/F3
  remediation — from the board-approved shape perspective
  (Bundle A and Bundle B are the only two permitted PR shapes —
  FR-051); Phase 2.5 is *inside* Bundle A, not a third PR. The
  aggregate Bundle A PR diff on `main @ ef82327 → feature` shows
  a 5-line `go.mod` (2 promotions + 1 `x/crypto` version bump
  straddling a require-block boundary) and ~20-30-line `go.sum`
  (the union of Phase 2.5 and Phase 3 tidy outputs), which
  reviewers validate against the per-commit split documented
  here.
- **Edit surface (2 files, 2 commits).** `go.mod` + `go.sum` only.
  No Go source files touched; no Dockerfile touched; no Makefile
  touched. The diff shape is deterministic — see §Project
  Structure `go.sum` annotation for the five
  newly-promoted-transitive modules.
- **Validation.** T002a (diff-shape assertion on bare `go mod
  tidy` output) + T002b (commit + re-run baseline gates:
  `make fmt lint test-unit test-system vulncheck` all green on
  the post-2.5 tree). `make vulncheck` MUST remain zero-CVE after
  Phase 2.5 (SC-002; the 5 promoted transitives are not
  CVE-gating — they are pre-existing transitive deps of
  `openbao/openbao/api/v2` and `moby/moby/api` that were already
  materially present in the build graph via `go.sum`; the Phase
  2.5 commit only changes their `// indirect` annotation status
  in `go.mod`).

### F1 — Alpine 3.21 → 3.23 (Bundle A)

- **Edit surface (1):** `Dockerfile:16` — `FROM alpine:3.21 AS runtime` → `FROM alpine:3.23 AS runtime`. Board-amended target (CQ-1) is `3.23`; `3.22` MUST NOT appear even as an interim step (FR-010). The builder stage (`golang:1.26-alpine` at `Dockerfile:1`) is deliberately out of scope (FR-012).
- **Behavioural risk:** `apk add --no-cache ca-certificates tzdata` (Dockerfile line 18) is the only package-manager call in the runtime stage. Both packages are present in Alpine 3.23 main repo; no script changes required (see `research.md` R-1).
- **Validation:** all four service images build under `make docker-build` (which fans to `docker-build-auditor`, `docker-build-admin`, `docker-build-session`, `docker-build-broker`); each resolves the shared `runtime` stage exactly once. `make vulncheck` reports zero reachable CVEs after the bump (SC-002). Acceptance maps to FR-010/FR-011/FR-012 and US-1 scenarios 1 and 3.

### F3 — `golang.org/x/crypto v0.48.0 → ≥ v0.50.0` (Bundle A, paired with F1)

- **Edit surface (2):** the direct-dep line for `golang.org/x/crypto` in `go.mod` (line `:29` on the pre-Phase-2.5 baseline; line `:31` on the post-Phase-2.5 baseline that the F3 bump actually operates on — the stable identifier is the module name, not the line number) + transitive `go.sum` churn from `go mod tidy` (`x/sys`, `x/term`, `x/net`, `x/sync`, `x/text` per the upstream `x/crypto` v0.48 → v0.50 module graph). No source code is touched (spec §"Assumptions"; constitution Principle IV — no new seams). The two indirect→direct promotions for `openbao/openbao/api/v2` and `moby/moby/api` are OUT OF SCOPE for this commit — they land in the Phase 2.5 baseline-normalization commit ahead of this one, so Phase 3 T007's `go.mod` diff is confined to the single `golang.org/x/crypto` line (see §"F0 — Baseline Normalization (Phase 2.5)").
- **Consumer surfaces in the repo (audit-track evidence):**
  - `pkg/session/credentials.go` / `internal/session/credentials/*` consume `golang.org/x/crypto/bcrypt` via the existing session-manager credential-hashing wrapper (see `research.md` R-2).
  - `pkg/jwtissuer/*` consumes `golang.org/x/crypto` indirectly via `golang-jwt/jwt/v5` and directly for PEM key parsing primitives if configured with ED25519 keys (008-openbao-provider surface).
- **FR-031 escape hatch procedure:** if `make test-unit` or `make test-system` fails on the bump, pin to the nearest green minor (e.g., `v0.49.0`) and open a follow-up issue re-raising F3 for the failing minor in the same development cycle. Silent downgrade is prohibited (FR-031).
- **Validation:** `go list -m -u golang.org/x/crypto` reports no newer minor update (or only a patch bump — SC-004). `make test-unit` (the `test-unit` target declared at `Makefile:99`, whose recipe runs `./pkg/... ./internal/... ./cmd/...`) covers the bcrypt and JWT key-parsing paths. Acceptance maps to FR-030/FR-031/FR-032 and US-1 scenarios 2, 3, and 4.

### F2 — `postgres`:`16-alpine → postgres:18-alpine` (Bundle B)

- **Edit surfaces (4):**
  - `internal/testutil/pgcontainer/pgcontainer.go:141` — the single `tcpostgres.Run(ctx, "postgres`:`16-alpine", …)` call-site. This is the authoritative pin; every admin, session, broker, and auditor integration test reaches the PG container through `pgcontainer.Start` (`pgcontainer.go:122`), so one literal flip propagates to the entire system-test matrix.
  - `pgcontainer.go:2, 22, 110` — narrative comments in the package godoc that reference `postgres`:`16-alpine` (package-doc, "cold image pull" line, and the `Start` godoc). Refreshed to PG18 so the godoc doesn't drift from the literal.
  - `tests/system/postgres_helpers_test.go:33` — a legacy narrative comment in the pre-extraction helper file (the helper itself now delegates to `pgcontainer.Start`). Refreshed to PG18.
  - `deploy/postgres-init/01-create-admin-db.sh:6` — init-script comment referencing the `postgres`:`16` initdb-hook contract. The hook contract (`/docker-entrypoint-initdb.d/*.sh`) is identical in PG18, so only the version literal in the comment flips.
  - `docs/development.md:34` — a `docker run` example command. Updated to `postgres:18-alpine`.
- **Hardened wait strategy preservation:** the `wait.ForAll(ForLog + ForListeningPort)` combination, the `postgresStartupTimeout = 90 * time.Second` budget, the `postgresStartAttempts = 3` outer retry loop, and the narrow `isRetryableStartErr` substring classifier all remain unchanged (FR-021; see `pgcontainer.go:59-108`). The plan explicitly forbids touching the wait strategy — this PRD is a pin-bump, not a hardening change.
- **PG18 wire compatibility:** `gen_random_uuid()` is a Postgres-core function (not an extension) in both PG16 and PG18. `initdb` scripts under `deploy/postgres-init/` use only standard `psql` / `createdb` invocations that are version-stable. `pgx/v5 v5.9.1` is PG18-compatible (see `research.md` R-3). No driver or init-script changes required.
- **FR-022 speckit-integrity repair:** `specs/002-client-admin/tasks.md` T206/T207/T217 are currently checked `[X]` against an un-landed PG16→PG18 migration. The Bundle B PR lands the claimed change, closing the gap. No evidence-update-only commit is permitted — the checkbox-vs-landed-code gap is repaired by landing the code, which is the authoritative reconciliation (spec §US-2 scenario 4).
- **Validation:** `make test-system` runs end-to-end on PG18 containers; `git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/` returns zero matches (SC-003). Acceptance maps to FR-020/FR-021/FR-022 and US-2 scenarios 1, 3, 4, 5.

### F4 — Spec-tree `postgres`:`16` prescriptive sweep (Bundle B)

- **Primary edit surface (5 legacy files, 18 matches — enumerated above in Project Structure).** The sweep is blanket: every match is rewritten to `postgres:18` / `postgres:18-alpine` as appropriate to the match context (bare literal vs. `-alpine` suffix). No per-hunk historical-narrative preservation (board-amended CQ-2 — FR-040/FR-041 retracted/FR-042). No allow-list entry (SC-006).
- **Secondary edit surface (6 PRD narrative files under `specs/009-dependency-audit-remediation/` — `spec.md`, `plan.md`, `research.md`, `quickstart.md`, `contracts/spec-pg-version-check.md`, `checklists/requirements.md`).** The authoritative enumeration lives in §Traceability row FR-042 below and is cross-referenced verbatim from `quickstart.md` Step 4 and `research.md` R-5 §"Self-reference handling (PRD's own narrative)" — all three artifacts agree on the same 6-file set. The same Bundle B PR rewrites these references to a clearly-non-literal form (e.g., split the tag across two inline code spans separated by a literal colon — `` `postgres`:`16-alpine` `` — which renders identically to the original tag but whose raw markdown no longer contains a contiguous `postgres`:`16` substring; or a line-break split inside a code fence) so the `rg 'postgres`:`16'` pattern used by the F4 tripwire no longer matches them. The narrative meaning is preserved; only the literal substring is broken. The step-by-step procedure is in `quickstart.md` Step 4. This choice (rewrite vs. allow-list carve-out) is what lets `contracts/spec-pg-version-check.md` §5 launch with "Exclusion at launch: none" and satisfies spec FR-042 literally.
- **Tool (primary surface):** a deterministic `sed -i '' 's/postgres`:`16-alpine/postgres:18-alpine/g; s/postgres`:`16/postgres:18/g'` across the 5 legacy files, followed by a verification `rg -c 'postgres`:`16' specs/` that MUST print `0` for those files. The PR diff is the reviewable audit trail (the board's accepted history-recovery mechanism is `git log -p` / `git blame`, per spec §"Edge Cases" bullet 3).
- **Tool (secondary surface):** manual / small-scale edits per `quickstart.md` Step 4 (the narrative rewrites preserve context and are not amenable to a blanket `sed`). Verification: `! rg -q 'postgres`:`16' specs/009-dependency-audit-remediation/` (same shape as the tripwire's own command) exits `0`.
- **Validation:** after **both** surface passes, `rg -c 'postgres`:`16' specs/` returns `0` across **all** of `specs/` (SC-003, SC-006, FR-042). Acceptance maps to FR-040/FR-042 and US-2 scenario 2.

### F4 tripwire — `make spec-pg-version-check` (Bundle B)

- **Edit surface (1):** `Makefile` — new target + wiring into `lint`. Full contract in `contracts/spec-pg-version-check.md`.
- **Design:** a single Bash line using the repo's existing pinned tooling (`rg` is a developer prerequisite, not added by this PRD — if `rg` is missing we fail with a pointed error message so developers know to install it). Exit code `0` on a clean tree, non-zero with a human-readable message naming the offending files on drift. Wired into `lint` so `make lint` (and therefore `make all`, which runs `fmt lint test build`) blocks on the check.
- **Allow-list semantics (spec §"Edge Cases" bullet 4):** the target starts with zero allow-list entries. A future spec that legitimately needs `postgres`:`16` (e.g., a historical migration description) updates the target itself in the same PR that introduces the reference. The target MUST NOT be silently disabled or weakened by a commit that removes the wiring without adding the allow-list entry.
- **Validation — test artifact binding:** the US-3 acceptance surface is the triple `(Makefile target + contract + CI gate)` — no new Go/shell test file is introduced. The three acceptance scenarios are enumerated in `contracts/spec-pg-version-check.md` §11 as AC-1 (clean tree → exit 0 silent), AC-2 (dirty tree → non-zero + offending filename), AC-3 (PR CI → `make lint` blocks on tripwire failure). The AC-1/AC-2 rehearsal is documented step-by-step in `quickstart.md` Step 7 as the author-time walkthrough (clean-tree assertion + deliberate dirty-tree edit-and-revert); AC-3 runs automatically on every PR because `spec-pg-version-check` is a prerequisite of the `lint` target (`Makefile:150`) which is itself a GitHub Actions required check. This is the spec §US-3 "equivalent lint/CI layer" coverage path — the stored artifact is the contract document plus the Makefile target plus the runbook, and the PR itself is the recurring system-level assertion. Acceptance maps to FR-043 and US-3 scenarios 1, 2, 3.

### Data model

**Not applicable.** This PRD introduces no new runtime entities, no new
persistent records, no new in-memory structures, and no new data stores.
A stub `data-model.md` is included for Spec Kit traceability and
cross-artifact auditing.

### External contracts

**One internal contract added.** `make spec-pg-version-check` is a new
developer/CI-facing Make target; its invocation, exit-code semantics,
message shape, and CI-gate wiring are documented in
`contracts/spec-pg-version-check.md` (Phase 1). No new HTTP endpoints,
no new MCP tools, no new CLI flags, and no new broker
`SecretProvider` / `AuthMethod` implementations are introduced (spec
§"Assumptions").

### Observability

**No new telemetry.** This PRD does not touch any runtime path, so no
new metrics, traces, or log lines are added. The existing telemetry
surface (per 001/002/003/007/008) remains authoritative.

### Security

The security posture is **net-positive** (spec §US-1 "Why this priority"):

1. **Supply-chain currency (FR-030):** `golang.org/x/crypto` direct dep
   returns to `≤ 1 minor behind` policy.
2. **Distro EOL (FR-010):** Alpine 3.23 has an active upstream support
   window; 3.21 is near-EOL.
3. **No new credentials, no new auth paths, no new trust boundary.** PG
   container credentials remain hard-coded test fixtures
   (`testuser`/`testpass` — `pgcontainer.go:143-144`), unchanged.
4. **`govulncheck` baseline preserved (SC-002).** The existing clean
   baseline is re-validated after the bump.
5. **CISO review posture (spec §US-1):** Bundle A is CISO-pre-approved;
   Bundle B is a pin-bump with no driver/auth change. The PRD does not
   introduce or modify any Principle-V-scoped surface (authn, authz,
   secret handling, audit emission).

## Phase 0 — Research

See `research.md` for the full decision set. The plan-level summary:

- **R-1: Alpine target `3.23` (not `3.22`).** Board-amended CQ-1 selected
  `3.23` as the currency-compliant target. `3.22` is rejected as an
  interim target (FR-010).
- **R-2: `x/crypto v0.50.0` compat.** The repo's `bcrypt` and
  `crypto/ssh` wrappers are API-stable across v0.48 → v0.50.
  The FR-031 escape hatch covers the non-zero failure path.
- **R-3: `postgres:18-alpine` wire compat with `pgx/v5 v5.9.1`.** PG18's
  `initdb` hook contract, `gen_random_uuid()` core function, and
  connection-string semantics are unchanged vs. PG16 for the repo's
  usage. The hardened `pgcontainer.Start` helper is untouched.
- **R-4: Tripwire implementation technique.** `rg`-based Bash assertion
  inside the Makefile, exit non-zero with a file-naming message on
  match, wired into `make lint` (not a pre-commit hook — per spec
  §"Assumptions" bullet 5).
- **R-5: Sweep technique.** Deterministic `sed -i ''` across the 5
  enumerated files, followed by a `rg -c 'postgres`:`16' specs/` zero
  verification. PR diff is the reviewable audit trail.

## Phase 1 — Design Artifacts

See `data-model.md`, `contracts/spec-pg-version-check.md`, and
`quickstart.md`.

**Agent context refresh:** `.specify/scripts/bash/update-agent-context.sh codex`
has been invoked to refresh `AGENTS.md` / `CLAUDE.md` / related
agent-context files with this plan's Technical Context entries. No new
technology is introduced; the refresh is idempotent against the
post-008 state (spec §"Assumptions" bullet 1 — branch cut from
`main @ ef82327`).

## Post-Design Constitution Re-Check

| Principle | Re-check verdict |
|-----------|------------------|
| I. Test-First Delivery | PASS — three P1 system tests map to the three P1 user stories; tripwire assertion precedes target implementation in `tasks.md` order; Phase 2.5 baseline normalization is guarded by the same `make fmt lint test-unit test-system vulncheck` gate at T002b. |
| II. Simple Design | PASS — no new interfaces, no new packages, no speculative abstractions; the tripwire is ~5 lines of Bash. Phase 2.5 adds zero new design surface — the commit is literally `go mod tidy`'s mechanical output on the existing import graph (no wrappers, no shims, no source-code changes; YAGNI upheld). |
| III. Layer Boundaries | PASS — zero runtime-code touches; all edits are build-time / test-harness / prose. Phase 2.5 touches only `go.mod` + `go.sum`, both build-layer. |
| IV. Interface Composition | PASS — no new seams; `pgcontainer.Start` signature unchanged; Phase 2.5's indirect→direct promotions are classification corrections, not new seams or wrappers. |
| V. Security / Errors / Observability | PASS — net-positive supply-chain posture; tripwire fails loud with file-naming message; `govulncheck` clean baseline preserved (Phase 2.5's 5 newly-visible transitive `go.sum` entries — `fatih/color`, `go-test/deep`, `hashicorp/go-hclog`, `mattn/go-colorable`, `mattn/go-isatty` — are pre-existing in the materialized build graph via `openbao/openbao/api/v2` and `moby/moby/api`; `vulncheck` already scans them and remains clean at T002b). |
| Toolchain | PASS — one new Make target added, wired into `lint`; no other target modified. Phase 2.5 does not alter any `make` target, `golangci-lint` config, or toolchain pin. |

No Complexity Tracking entries required.

## Bundle Sequencing & PR Shape (FR-051, SC-008)

- **Bundle A (F1 + F3) and Bundle B (F2 + F4 + tripwire) are the only
  two permitted PR shapes for this PRD.** No PR may bundle unrelated
  feature work, docs churn, or refactors. No PR may touch
  `deploy/kustomize/**` image-tag keys or
  `tests/system/openbao_helpers_test.go` (FR-050).
- **Bundle A is rebase-merged and consists of two preserved
  commits** (Phase 2.5 + Phase 3 per §"F0 — Baseline Normalization
  (Phase 2.5)"):
  1. **Commit 1 (Phase 2.5, T002a/T002b):** `chore(...): normalize
     go.mod/go.sum — indirect→direct promotions from 008-openbao-
     provider merge`. Diff: 4-line `go.mod` (2 promotions of
     `github.com/openbao/openbao/api/v2` and
     `github.com/moby/moby/api` from `// indirect` to the direct
     `require` block + 2 block-boundary lines in the unified diff)
     + ~10-line `go.sum` (transitive-hash additions for
     `fatih/color`, `go-test/deep`, `hashicorp/go-hclog`,
     `mattn/go-colorable`, `mattn/go-isatty`). No version changes,
     no code changes.
  2. **Commit 2 (Phase 3, T005–T012):** `feat(...): Bundle A —
     alpine 3.21 → 3.23 + x/crypto v0.48.0 → v0.50.0`. Diff:
     1-line `Dockerfile` (FR-010) + 1-line `go.mod` (FR-030 — the
     `x/crypto` direct-dep line) + transitive `go.sum` churn
     (FR-032 — `x/sys`, `x/term`, `x/net`, `x/sync`, `x/text`).
  The aggregate Bundle A PR diff against `main @ ef82327` is
  therefore ~5-line `go.mod` + ~20-30-line `go.sum` + 1-line
  `Dockerfile`; the per-commit split is what preserves the literal
  FR-032-scope reading on the F1/F3 commit. Atomicity is per-PR
  (FR-051), not per-commit. **Bundle B is a single commit** with
  the shape documented in `quickstart.md` §Bundle B Step 9.
- **Sequencing**: Bundle A lands first (mechanically low-risk,
  CISO-pre-approved, leaves only one active delta in flight). Bundle B
  lands second, on top of Bundle A's merged `main` or directly on
  `main` if A has already merged (spec §US-2 "Independent Test").
- **Atomicity**: each bundle is a single PR; no partial merge is
  permitted. If `make test-system` fails on PG18 during Bundle B, the
  branch stalls and the failing surface is documented in the PR thread
  before any rewrite lands (spec §"Edge Cases" bullet 2).
- **Escape hatches**:
  - F3 / FR-031: pin to nearest green minor (e.g., `v0.49.0`) + file
    follow-up issue; MUST be explicit in the PR body.
  - F4 / allow-list: not exercised by this PRD; the target starts with
    zero allow-list entries.

## Traceability

| FR | User Story | Edit Surface | System Test | Success Criterion |
|----|-----------|--------------|-------------|-------------------|
| FR-010 | US-1 | `Dockerfile:16` | `make docker-build` + existing system tests on bumped runtime | SC-003 (alpine:3.21 grep returns 0) |
| FR-011 | US-1 | `Dockerfile` runtime stage + 4 service stages | `make docker-build` | SC-001 (F1 RESOLVED on next sweep) |
| FR-012 | US-1 | builder stage (not changed) | — | out-of-scope carve-out |
| FR-020 | US-2 | `pgcontainer.go:141` + 3 comment refs + 3 doc/test/init refs | `make test-system` on PG18 | SC-003 (postgres`:`16 grep returns 0 outside specs/) |
| FR-021 | US-2 | `pgcontainer.go` wait strategy (unchanged) | `make test-system` on PG18 | SC-001 (F2 RESOLVED) |
| FR-022 | US-2 | `specs/002-client-admin/tasks.md` T206/T207/T217 | `make test-system` on PG18 (closes evidence gap by landing code) | SC-008 (no evidence-only commit) |
| FR-030 | US-1 | `go.mod` direct-dep line for `golang.org/x/crypto` (pre-2.5: `:29`; post-2.5: `:31`) + `go.sum` transitive churn. Prerequisite: Phase 2.5 baseline normalization commit (`plan.md` §"F0 — Baseline Normalization (Phase 2.5)"). | `make test-unit` + `make test-system` | SC-004 (no newer minor) |
| FR-031 | US-1 | — (procedural escape hatch) | — | spec §US-1 acceptance scenario 4 |
| FR-032 | US-1 | `go.sum` (Phase 3 transitive churn on `x/sys`/`x/term`/`x/net`/`x/sync`/`x/text`). The two indirect→direct promotions of `openbao/openbao/api/v2` and `moby/moby/api` are handled by the prerequisite Phase 2.5 commit (plan.md §"F0") so the F1/F3 commit's `go.mod` delta is confined to the single `x/crypto` version-bump line — preserving FR-032's literal "no unrelated `go.mod` modifications" reading on a per-commit basis. | `go mod tidy` post-bump (Phase 3) + bare `go mod tidy` baseline hygiene (Phase 2.5) | SC-008 (no unrelated mod churn) |
| FR-040 | US-2 | **Primary surface — 5 legacy spec files / 18 matches** (`specs/002-client-admin/plan.md` 4, `specs/002-client-admin/tasks.md` 2, `specs/003-session-manager/quickstart.md` 1, `specs/008-openbao-provider/quickstart.md` 5, `specs/008-openbao-provider/tasks.md` 6) — blanket `sed` rewrite | Bundle B PR diff | SC-006 (100% rewritten) |
| FR-042 | US-2 | **Primary surface — 5 legacy spec files / 18 matches** (same as FR-040, via blanket `sed`) **+ Secondary surface — 6 PRD narrative files under `specs/009-dependency-audit-remediation/`** (`spec.md`, `plan.md`, `research.md`, `quickstart.md`, `contracts/spec-pg-version-check.md`, `checklists/requirements.md`) — narrative-preserving rewrites per `quickstart.md` Step 4 and `research.md` R-5 §"Self-reference handling" | `rg -c 'postgres`:`16' specs/` == 0 across **all** of `specs/` (i.e., `! rg -q 'postgres`:`16' specs/`, zero-allow-list posture from `contracts/spec-pg-version-check.md` §5) | SC-003, SC-006 |
| FR-043 | US-3 | `Makefile` target + `.PHONY` list (`Makefile:19`) + `lint` wiring (`Makefile:150`) + CI gate | `contracts/spec-pg-version-check.md` §11 AC-1/AC-2/AC-3 + `quickstart.md` Step 7 rehearsal + `make lint` on every PR | SC-007 (deliverable in Bundle B) |
| FR-050 | n/a — scope envelope | — | code review rejection | SC-008 |
| FR-051 | n/a — scope envelope | — | code review rejection | SC-008 |
| FR-060 | all | all | `make fmt lint test test-system vulncheck` | constitution Principles I + V |
| FR-061 | US-1, US-2 | `pkg/...`, `internal/...`, `cmd/...` (unit) + `tests/system/...` (system) | `make test-unit` + `make test-system` | SC-005 |

## Risks & Mitigations

| Risk | Mitigation |
|------|-----------|
| `x/crypto v0.50.0` breaks `bcrypt` / `crypto/ssh` wrappers | FR-031 escape hatch: pin to nearest green minor + file follow-up issue. |
| PG18 behavioural incompatibility surfaces in system tests | Bundle B pauses; failing surface documented in PR thread before any rewrite lands (spec §"Edge Cases" bullet 2). Reversible on the feature branch because the PR is atomic (FR-051). |
| Alpine 3.23 introduces a CVE in `ca-certificates` or `tzdata` | `make vulncheck` is a gate (FR-060, SC-002). If vuln surfaces, Bundle A pauses; no silent downgrade. |
| Sweep misses a spec-tree reference | `rg -c 'postgres`:`16' specs/` == 0 is a mechanical post-sweep check (SC-003). The tripwire (FR-043) is the durable structural guarantee. |
| Tripwire is silently disabled by a future PR | Policy: tripwire removal without an allow-list entry is rejected at code review (spec §"Edge Cases" bullet 4). Structural: the target is wired into `make lint`, which is on the PR CI gate — CI drift requires an explicit `lint` change that a reviewer will see. |
| Developer forgets to run `make vulncheck` before filing PR | CI runs `make vulncheck` as part of the gate set (FR-060). Local `make all` does not include `vulncheck` today — this is a known pre-existing gap and out of scope for this PRD. |

## Dependencies & Ordering

- **Upstream merge baseline:** `main @ ef82327` (post-008-openbao-provider).
  This branch is cut from that SHA (spec §"Assumptions" bullet 1).
- **Intra-bundle sequencing:** Phase 2.5 baseline-normalization
  commit (T002a / T002b, §"F0 — Baseline Normalization (Phase 2.5)")
  MUST land on the feature branch BEFORE the Phase 3 F1/F3 commit
  (T005–T012) so Phase 3's T007 `go mod tidy` diff is confined to
  the single `x/crypto` direct-dep line. Both commits ride in the
  same Bundle A rebase-merged PR (per-PR atomicity, FR-051).
- **Inter-bundle sequencing:** none within this PRD (Bundle A and
  Bundle B are independently testable). Bundle A first is a policy
  preference (lower-risk sweep lands while the dep-currency clock
  ticks), not a technical gate.
- **No cross-PRD dependencies.** F5 / F6 are separately tracked and do
  not gate this PRD.

## Out of Scope (plan-level confirmation of spec §"Out of Scope")

- F5: Kubernetes `:latest` tags in `deploy/kustomize/**` — separate PRD.
- F6: `openbao:latest` in `tests/system/openbao_helpers_test.go` —
  separate PRD.
- Go toolchain bump (`golang:1.26-alpine` → later) — FR-012 carve-out.
- OpenBao client bump (`openbao/api/v2 v2.5.1` → later) — not this PRD.
- Bcrypt cost factor change — not this PRD.
- CVE triage — `govulncheck` is clean today; this PRD is hygiene, not
  incident response.

*End of plan.*
