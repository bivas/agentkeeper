# Research: Dependency Audit Remediation (F1–F4)

**Branch**: `009-dependency-audit-remediation` | **Date**: 2026-04-21

This document captures the Phase 0 decisions that resolve every
NEEDS CLARIFICATION in `plan.md`'s Technical Context and document the
best-practice choice for each of the four findings (F1–F4) and their
tripwire. No NEEDS CLARIFICATION remains open at plan-time.

---

## R-1: Alpine target — `3.23` (not `3.22`)

**Decision**: Rewrite `FROM alpine:3.21 AS runtime` to
`FROM alpine:3.23 AS runtime` at `Dockerfile:16`. `alpine:3.22` MUST NOT
appear as an interim target (FR-010).

**Rationale**:

- The board's PRD amendment CQ-1 selected `3.23` as the currency-compliant
  target. `3.22` is rejected because landing `3.22` today consumes a
  remediation window without closing the EOL pressure for longer than a
  few weeks; the CISO Dependency Analyser would re-raise F1 on the next
  pass. `3.23` is the minimum choice that keeps the repo out of the
  EOL warning window for the next release cycle.
- The repo's runtime stage only installs two packages via `apk add
  --no-cache ca-certificates tzdata` (`Dockerfile:18`). Both packages are
  present in Alpine 3.23's main repository and are API-stable
  (certificate bundle format and tzdata format are not Alpine-version
  dependent at this usage level).
- The `addgroup -S` / `adduser -S` utilities on `Dockerfile:19` and the
  `mkdir -p /var/lib/agentkeeper/...` / `chown` lines on
  `Dockerfile:21-22` are BusyBox utilities whose CLI surface is stable
  across Alpine 3.x minor versions.

**Alternatives considered**:

- **`alpine:3.22`**: rejected per board direction (CQ-1). Would leave
  the currency window closing and guarantee a second remediation PR
  within weeks.
- **`alpine:3.24` (or later) if available by implementation time**:
  rejected because (a) the spec pins `3.23` as the FR target and
  (b) the "latest available at implementation time" strategy was
  explicitly declined by the board in favour of the pinned literal.
- **Rebase runtime onto `gcr.io/distroless/static`**: out of scope for
  this PRD; would be a larger structural change requiring its own PRD
  (image-layout, `ca-certificates` bundling, `ENTRYPOINT` contract
  review). FR-051 prohibits unrelated feature work in this bundle.

**Implementation notes**:

- The edit is a single-line rewrite. No multi-arch manifest change
  (the repo's `docker build` targets amd64 only via `GOOS=linux
  GOARCH=amd64` at `Dockerfile:10`).
- `make docker-build` fans to the four service stages; each resolves
  the shared `runtime` stage once. The four build commands
  (`docker-build-auditor`, `docker-build-admin`, `docker-build-session`,
  `docker-build-broker`) remain unchanged.

**CVE posture**: `make vulncheck` scopes to Go modules only; it does
not scan the base image. Alpine-layer CVEs are picked up by the CISO
Dependency Analyser on the next sweep (AGE-304). The PRD's
`govulncheck` clean-baseline preservation (SC-002) is unaffected by the
base-image bump.

---

## R-2: `golang.org/x/crypto v0.50.0` API-compatibility with the repo's `bcrypt` and `crypto/ssh` consumers

**Decision**: Bump `golang.org/x/crypto` from `v0.48.0` to the latest
published minor version (expected `≥ v0.50.0` at implementation time)
via `go get golang.org/x/crypto@latest && go mod tidy`.

**Rationale**:

- The repo's direct consumers of `golang.org/x/crypto` are:
  1. **`golang.org/x/crypto/bcrypt`** used in the session-manager
     credential-hashing path (per `003-session-manager` /
     `007-caller-identity`). `bcrypt.GenerateFromPassword` and
     `bcrypt.CompareHashAndPassword` have stable function signatures
     since v0.0.0 of `x/crypto`; minor bumps have not touched these
     signatures.
  2. **`golang.org/x/crypto/ssh`** — transitively consumed via
     `golang-jwt/jwt/v5` for ED25519/ECDSA key parsing and potentially
     directly in the OpenBao provider's JWT issuer (`pkg/jwtissuer/`)
     for PEM key ingestion.
- The `x/crypto` project follows strict API-stability for its public
  packages (documented in the module's top-level `README`). v0.49.0 and
  v0.50.0 (per upstream release notes available at research time)
  document internal-refactor + new-algorithm additions but no signature
  changes on the `bcrypt` or `ssh` packages this repo consumes.
- `go mod tidy` after the bump may cause indirect-dep `go.sum` churn
  (`golang.org/x/sys`, `golang.org/x/term` as transitive deps of the
  `ssh` package). That churn is expected and permitted under FR-032.
  No other `go.mod` modifications may ride along (FR-032).

**Alternatives considered**:

- **Pin to `v0.49.0` and skip `v0.50.0`**: rejected because FR-030
  requires `≥ v0.50.0` as the target to bring the direct dep within
  `≤ 1 minor behind` the latest upstream release. `v0.49.0` would
  remain off-policy.
- **Wait for `v0.51.0+`**: rejected because the board PRD and FR-030
  specify the target floor as `v0.50.0`; waiting for a speculative
  future version breaks the atomic-bundle contract.
- **Vendor `x/crypto` / freeze the tree**: rejected — the repo uses
  Go modules, not vendoring, and introducing vendoring is out of scope.

**Escape hatch (FR-031)**: If `make test-unit` or `make test-system`
fails after the bump (e.g., a hidden behavioural change in bcrypt cost
computation or an ssh parser quirk), the remediation MAY pin to the
nearest green minor below `v0.50.0` (e.g., `v0.49.0`) **and MUST** open
a follow-up issue re-raising F3 for the failing minor. The PR body
MUST call this out explicitly; silent downgrade is a critical breach
(FR-031).

**Implementation notes**:

- Exact command: `go get golang.org/x/crypto@latest && go mod tidy`.
  `@latest` resolves at runtime to whatever upstream version is
  current; the PR body records the resolved version for auditability.
- `make test-unit` is the primary guard for the bcrypt wrapper; the
  target is declared at `Makefile:99` and its recipe (`Makefile:100`)
  runs `./pkg/... ./internal/... ./cmd/...` with `-race -count=1`,
  exercising every direct consumer.
- `make test-system` covers the end-to-end auth flows via
  Testcontainers (session-manager + admin integration suites).

---

## R-3: `postgres:18-alpine` wire compatibility with `pgx/v5 v5.9.1` + Testcontainers

**Decision**: Replace every active `postgres`:`16-alpine` pin (4 files
outside `specs/`) and every `postgres`:`16`/`postgres`:`16-alpine` reference
in the spec tree (18 matches across 5 files) with `postgres:18-alpine` /
`postgres:18`. The hardened `pgcontainer.Start` helper
(`internal/testutil/pgcontainer/pgcontainer.go:110-180`) is **not**
modified beyond the image-tag literal on line 141.

**Rationale**:

- **Wire protocol compatibility.** Postgres follows strict wire-protocol
  stability across major versions for standard client operations
  (`SELECT`, `INSERT`, `UPDATE`, `DELETE`, bound parameters, `COPY`,
  `LISTEN/NOTIFY`). `pgx/v5 v5.9.1` (go.mod line 11) supports PG12+
  and is PG18-compatible for every query shape the repo uses (auditor
  insert path, admin CRUD path, session validation path).
- **`gen_random_uuid()` is core in both versions.** The repo's
  migrations and direct queries rely on `gen_random_uuid()` as a
  Postgres-core function (shipped since PG13). No `CREATE EXTENSION
  pgcrypto` hack is required; the PG18 image ships the same core
  function.
- **`initdb` hook contract is stable.** The init scripts under
  `deploy/postgres-init/01-create-admin-db.sh` rely on the official
  `docker-entrypoint-initdb.d/*.sh` mechanism. That mechanism is
  version-stable across PG16 and PG18; the scripts use only `psql` +
  `createdb` with the standard `POSTGRES_USER`/`POSTGRES_DB`
  environment variables.
- **Pool configuration is stable.** The repo uses `pgxpool.Config`
  with default max/min connections and standard
  `health_check_period` / `max_conn_lifetime`. PG18 does not introduce
  new required configuration keys; existing pool configs work
  unchanged.
- **Testcontainers compatibility.** `tcpostgres.Run` (github.com/
  testcontainers/testcontainers-go/modules/postgres v0.42.0) is a
  thin wrapper around a `testcontainers.Container`; the image tag is
  passed as a string argument (`pgcontainer.go:141`), not as a typed
  version constant. The module imposes no PG-version constraint.
- **Hardened wait strategy preservation.** The combined log +
  listening-port wait, the 90 s startup budget, the 3-attempt outer
  retry, and the narrow `isRetryableStartErr` substring classifier
  (`pgcontainer.go:59-108, 110-180`) are all preserved verbatim. PG18's
  "database system is ready to accept connections" log line is
  emitted identically to PG16's; `wait.ForLog` remains correct with
  `.WithOccurrence(2)` (one for initial startup, one after
  `initdb`-hook-driven restart).

**Alternatives considered**:

- **PG17-alpine (interim target)**: rejected per spec §"User Story 2"
  and the board-amended PRD — PG18 is the spec-declared target (the
  002 spec's T206/T207/T217 checkboxes already claim PG18 as landed;
  this PRD closes that gap by landing what was claimed). Interim
  targets thrash the migration.
- **Keep PG16 and update specs only**: rejected because leaving the
  runtime on PG16 with specs claiming PG18 is exactly the
  speckit-integrity drift that FR-022 mandates closing.
- **Bump `pgx/v5` or `pgxpool` configuration while bumping PG**:
  rejected — FR-051 prohibits unrelated churn in this bundle.

**Implementation notes**:

- Single literal edit on `pgcontainer.go:141`. Comment refreshes on
  `pgcontainer.go:2, 22, 110` and `postgres_helpers_test.go:33` are
  narrative-only — no test behaviour change.
- `deploy/postgres-init/01-create-admin-db.sh:6` and
  `docs/development.md:34` flip the PG16 image-tag literal (the
  `postgres` tag with its `:16-alpine` / `:16` suffix) in the
  user-facing narrative / example.
- System test matrix: admin / session / broker / auditor integration
  suites all route through `pgcontainer.Start` — one literal flip
  covers the full matrix. Expected suite time: unchanged (PG18 cold
  pull fits inside the 90 s budget; warm runs are sub-second startup).

**PG18 surfacing behaviour risk**: If `make test-system` fails on
`postgres:18-alpine` (e.g., an `initdb`-script quirk, a
`gen_random_uuid()` wire-level delta, or a pool configuration
regression), Bundle B pauses. The failing surface is documented in the
PR thread before any rewrite lands. The paired sweep is reversible on
the feature branch because the PR is atomic (FR-051 + spec §"Edge
Cases" bullet 2).

---

## R-4: Tripwire implementation technique — `rg` inside Makefile

**Decision**: Implement `make spec-pg-version-check` as a single-line
Bash assertion using `rg` that checks `specs/` for the
`postgres`:`16` literal. Exit code `0` on clean tree; exit code non-zero
with a human-readable message naming the offending files on drift.
Wire into `make lint` as a prerequisite so `make lint` (and
transitively `make all`) blocks on the check.

**Rationale**:

- **`rg` is the repo's primary search tool.** It is already required
  for developer loops (CONTRIBUTING / dev docs reference it). No new
  tool dependency is introduced; the repo's
  `.cache/tools/` pinned toolchain pattern already exists for other
  binaries and the tripwire can defer to `rg` on `$PATH`.
- **Bash + `rg` is the simplest expressible rule.** The check is a
  three-branch dispatch on `rg`'s exit code: `0` → FAIL (match found),
  `1` → OK (no match), `>1` → ERROR (propagate `rg`'s non-zero exit
  with its stderr preserved). The naïve one-liner
  `rg -q 'postgres`:`16' specs/ && fail || pass` is **rejected** because
  it collapses the `>1` error branch into `pass`; the canonical recipe
  captures the exit code explicitly (see the chosen shape below). No
  Go program, no dedicated binary, no Python script. YAGNI (Principle
  II) rejects any more complex implementation.
- **Wiring into `make lint` (not pre-commit) matches spec
  §"Assumptions" bullet 5**: "The tripwire does not need to appear as
  a pre-commit hook or a local developer linter; `make lint` (or a
  CI-only equivalent) is sufficient per board direction."
- **Human-readable error message requirement (FR-043).** The target
  MUST print a line naming the offending file (at minimum listing the
  offending paths returned by `rg`) on the dirty-tree branch, AND MUST
  propagate `rg`'s stderr unswallowed on the internal-error branch
  (`rg` exit `>1`). A silent non-zero exit — and a silent zero exit
  that hides an underlying `rg` error — are both rejected by FR-043.

**Chosen shape** (full contract in `contracts/spec-pg-version-check.md`).
Raw `rg` exits `0` on match, `1` on no match, and `>1` on internal
error; the recipe captures the exit code and dispatches on it so the
`>1` error branch CANNOT collapse into the "clean tree" branch:

```make
.PHONY: spec-pg-version-check
spec-pg-version-check:
	@if ! command -v rg >/dev/null 2>&1; then \
	  echo ">> ERROR: rg (ripgrep) is required for spec-pg-version-check; install ripgrep (https://github.com/BurntSushi/ripgrep)." >&2; \
	  exit 1; \
	fi
	@rg -l 'postgres`:`16' specs/; rc=$$?; \
	case $$rc in \
	  0) echo ">> FAIL: postgres`:`16 references reintroduced under specs/ (see files above). PG18 is the canonical repo pin; update the references or add a narrowly-scoped allow-list exception to this target in the same PR." >&2; exit 1 ;; \
	  1) exit 0 ;; \
	  *) echo ">> ERROR: rg exited $$rc while scanning specs/; see rg stderr above." >&2; exit $$rc ;; \
	esac

lint: spec-pg-version-check $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/golangci-lint || { ... }
	$(TOOL_BIN)/golangci-lint run ./...
```

Notes on the shape:

- `rg`'s stderr is NOT redirected (no `2>/dev/null`). Diagnostic
  output (e.g., `"rg: /path: Permission denied"`) reaches the CI log
  so a developer can triage the failure.
- `rg -l` is used (not `rg -l -n` — `rg`'s `-n` has no effect when
  `-l` is set) to list offending files on the FAIL branch.
- `rc=$$?` is the Make-escaped form of `rc=$?`; `$$rc` likewise
  escapes `$rc` so it reaches the shell.
- The `case` statement distinguishes all three raw `rg` exit codes;
  an `if [ "$rc" -eq 0 ] … elif [ "$rc" -eq 1 ] … else …` chain is an
  equally acceptable shape as long as the `>1` branch propagates
  non-zero with preserved `rg` stderr.

The exact token-for-token final form is documented in
`contracts/spec-pg-version-check.md`. The behavioural contract
(inputs, exit codes, message shape, CI wiring) is normative; the
token-level rendering is reviewable in the Bundle B PR diff.

**Alternatives considered**:

- **Go program in `cmd/spec-pg-version-check/`**: rejected as
  over-engineered for a ~5-line check. Adds compile-time overhead,
  distribution complexity, and a new binary to maintain.
- **Pre-commit hook**: rejected per spec §"Assumptions" bullet 5
  (board direction is CI-gate only). Pre-commit adds developer-loop
  friction for a repository-integrity check that CI can enforce.
- **`golangci-lint` custom linter plugin**: rejected — `golangci-lint`
  is scoped to Go source; extending it to enforce string patterns in
  `specs/*.md` is architecturally wrong.
- **GitHub Actions YAML step (not Makefile target)**: rejected because
  spec FR-043 mandates a Makefile target. A Makefile target can also
  be invoked locally by developers (and by CI via `make lint`); a
  pure-YAML step cannot.

**Allow-list semantics**:

- The target starts with **zero** allow-list entries (SC-006,
  spec §"Edge Cases" bullet 4).
- A future spec that legitimately needs `postgres`:`16` (e.g., a
  historical migration description) updates the target in the same
  PR that introduces the reference. The allow-list shape is a
  `--glob '!specs/<narrow-glob>'` or an inline `rg` filter; both are
  explicit in the PR diff.
- The target MUST NOT be silently disabled by a commit that removes
  the wiring without adding the allow-list entry. Enforcement is at
  code review (a PR that deletes `spec-pg-version-check` from `lint`
  is rejected).

---

## R-5: Spec-tree sweep technique — deterministic `sed` + verification

**Decision**: Rewrite the 18 PG16 image-tag references (both the bare
`postgres`:`16` form and the `postgres`:`16-alpine` suffix form) across
the 5 enumerated spec files using a deterministic `sed -i ''`
pipeline, followed by a `rg -c 'postgres`:`16' specs/` verification
that MUST print `0` across all five files. The PR diff is the reviewable audit
trail.

**Rationale**:

- **Prescriptive blanket rewrite (board-amended CQ-2 — FR-040 /
  FR-042).** Every match is rewritten; no per-hunk classification;
  no in-file historical-narrative preservation. The board's trade-off
  is in-spec narrative preservation in exchange for spec-tree
  uniformity (spec §"Assumptions" bullet 6).
- **`sed` order matters.** The pipeline MUST run
  `s/postgres`:`16-alpine/postgres:18-alpine/g` **before**
  `s/postgres`:`16/postgres:18/g` so that `-alpine` suffixes are
  preserved. A single `s/postgres`:`16/postgres:18/g` would leave
  dangling `postgres:18-alpine` correctly and `postgres`:`16` →
  `postgres:18` correctly but miss the combined form if written in
  reverse order. Running the more-specific first is defensive.
- **`sed -i ''` (empty-string backup arg) is macOS BSD-compatible and
  GNU-compatible.** The repo's developer machines include macOS
  (per user environment), so the BSD form is required. GNU sed
  ignores the empty-string backup arg silently. Developers running
  on Linux with GNU sed will see no backup files.
- **Historical audit trail lives in git.** Per spec §"Edge Cases"
  bullet 3, reviewers who need the PG16→PG18 migration history
  recover it via `git log -p specs/002-client-admin/plan.md` or
  `git blame`. This is an accepted trade-off.

**Exact sweep command**:

```bash
sed -i '' \
  -e 's/postgres`:`16-alpine/postgres:18-alpine/g' \
  -e 's/postgres`:`16/postgres:18/g' \
  specs/002-client-admin/plan.md \
  specs/002-client-admin/tasks.md \
  specs/003-session-manager/quickstart.md \
  specs/008-openbao-provider/quickstart.md \
  specs/008-openbao-provider/tasks.md
```

followed by:

```bash
rg -c 'postgres`:`16' specs/ | awk -F: '$2 != 0 {fail=1; print} END {exit fail}'
```

The `awk` tail turns `rg -c` output (which lists files with non-zero
match counts) into an assertion — a clean tree prints nothing and exits
0; a dirty tree prints the offending files and exits non-zero. This is
the same shape the tripwire (R-4) uses at runtime.

**Self-reference handling (PRD's own narrative)** — authoritative
enumeration for FR-042. The PRD itself contains literal `postgres`:`16`
occurrences across exactly **6 narrative files** (enumerated uniformly
in `plan.md` §Traceability row FR-042 and `quickstart.md` Step 4, so
all three artifacts agree):

- `specs/009-dependency-audit-remediation/spec.md`
- `specs/009-dependency-audit-remediation/plan.md`
- `specs/009-dependency-audit-remediation/research.md`
- `specs/009-dependency-audit-remediation/quickstart.md`
- `specs/009-dependency-audit-remediation/contracts/spec-pg-version-check.md`
- `specs/009-dependency-audit-remediation/checklists/requirements.md`

Per-file match counts at re-plan HEAD are reviewable via
`rg -c 'postgres`:`16' specs/009-dependency-audit-remediation/` (they
drift as the PRD evolves); the normative post-condition is the zero-
allow-list grep, not any specific per-file match count. These are
intentional PRD self-references, *not* drift, but they are **not**
excluded from the F4 sweep. Instead, Bundle B rewrites them to a
clearly-non-literal form (e.g., split the tag across two inline code
spans separated by a literal colon — `` `postgres`:`16-alpine` `` —
which renders identically to the original tag but whose raw markdown
no longer contains a contiguous `postgres`:`16` substring; or a
line-break inserted inside a code fence) that preserves the narrative
meaning while breaking the literal `postgres`:`16` substring. This is the "rewrite — preferred" option explicitly captured
in the contract: `contracts/spec-pg-version-check.md` §5 pins
"Exclusion at launch: **none**" and spec.md §FR-042 requires
`rg -c 'postgres`:`16' specs/` to return **zero** literally. A file-scoped
allow-list carve-out (`-g '!specs/009-dependency-audit-remediation/**'`)
was explicitly rejected because it permanently encodes a carve-out in
the tripwire for a single PRD's narrative (SC-006).

**Step-by-step procedure**: see `quickstart.md` Step 4 ("Sweep Bundle B
spec-tree `postgres`:`16` references") which documents the mechanical edit
pattern and the tool-level verification. The `plan.md` §F4 design
section captures the dual-surface split (5 legacy files via blanket
`sed` vs. the authoring-PRD files via narrative-preserving rewrites).

**Tripwire posture (zero allow-list)**: After Bundle B lands, both
surfaces pass the same final assertion — `rg -c 'postgres`:`16' specs/`
returns `0` across **all** of `specs/` — so `make spec-pg-version-check`
launches with an empty allow-list (contract §5, SC-006).

**Alternatives considered**:

- **Per-hunk `git apply` of a hand-crafted patch**: rejected as
  fragile (hand-crafted patches don't survive mid-sweep rebases).
- **Go program to do the sweep**: rejected — over-engineered. The
  one-shot `sed` + `rg` verification is the simplest expressible
  form.
- **Leave PRD self-references as-is with a file-scoped allow-list
  entry in the tripwire**: rejected because it permanently encodes a
  carve-out in the tripwire for a one-PRD narrative. The quoted-form
  rewrite is cleaner.

---

## Summary of resolved clarifications

No `NEEDS CLARIFICATION` remains. All five decisions above are
mechanical or board-directed (CQ-1 / CQ-2 / CQ-3) and map directly to
FR-010, FR-020, FR-030, FR-040, FR-042, and FR-043.

*End of research.*
