# Quickstart: Dependency Audit Remediation (F1–F4)

> **Cycle 2 amendment — 2026-05-05 (post-PR-20 review).** The
> `make spec-pg-version-check` tripwire and US-3 are **WITHDRAWN** per
> direct human direction. Skip every step below that references
> `spec-pg-version-check`, `tripwire`, or `tests/system/spec_pg_version_check_test.go`
> — those deliverables are removed from the branch. The remaining
> Bundle A (F1 + F3) and Bundle B (F2 + F4 spec sweep + FR-022 evidence
> closure) steps are unchanged. Final verification is the FR-060
> canonical literal `make fmt && make lint && make test && make vulncheck`,
> all exit 0. See `spec.md` / `plan.md` / `tasks.md` top-of-file Cycle
> 2 amendment blocks for the canonical scope envelope.

**Branch**: `009-dependency-audit-remediation` | **Date**: 2026-04-21

Two atomic PR bundles, each landed as a single PR against
`main @ ef82327` (post-008-openbao-provider merge).

- **Bundle A — F1 + F3**: `alpine:3.21 → 3.23`, `golang.org/x/crypto
  v0.48.0 → ≥ v0.50.0`.
- **Bundle B — F2 + F4 + F4 tripwire**: `postgres`:`16-alpine → 18-alpine`
  (4 runtime/test pins), prescriptive spec-tree sweep (5 files / 18
  matches), `make spec-pg-version-check` Makefile target + `lint` wiring,
  `specs/002-client-admin/tasks.md` T206/T207/T217 evidence alignment.

---

## Prerequisites

- Clean working tree on branch `009-dependency-audit-remediation`
  (cut from `main @ ef82327`).
- Pinned toolchain installed: `make tools` (installs `goimports`,
  `golangci-lint`, `govulncheck`, `kustomize` into `$(CURDIR)/.cache/tools/bin`).
- Docker daemon reachable for `docker build` and Testcontainers.
- `rg` (ripgrep) on `$PATH` (developer prerequisite; required by the
  Bundle B tripwire target and by the sweep verification step).

---

## Bundle A — F1 + F3 runbook

### Step 1: Alpine 3.21 → 3.23 (FR-010, FR-011)

```bash
sed -i '' 's/^FROM alpine:3\.21 AS runtime/FROM alpine:3.23 AS runtime/' Dockerfile
git diff Dockerfile
```

Expected diff: a single line at `Dockerfile:16`.

Verify no stale `alpine:3.21` or `alpine:3.22` reference remains in
the Dockerfile (FR-010 prohibits `3.22` as an interim target):

```bash
! git grep -n 'alpine:3\.21\b' Dockerfile
! git grep -n 'alpine:3\.22\b' Dockerfile
```

Build the four service images from the bumped base:

```bash
make docker-build
```

Expected: all four images (`client-auditor`, `client-admin`,
`session-manager`, `secret-broker`) build successfully.

### Step 2: `golang.org/x/crypto` bump (FR-030, FR-032)

> **Prerequisite — Phase 2.5 baseline normalization**: Before Step 2
> runs, the feature branch MUST already contain the Phase 2.5 bare
> `go mod tidy` commit (tasks.md T002b) that resolves the latent
> `go.mod` classification drift inherited from the 008-openbao-
> provider merge at `ef82327`. On that post-2.5 baseline, the direct
> `require (` block in `go.mod` lists `github.com/moby/moby/api`,
> `github.com/openbao/openbao/api/v2`, and `golang.org/x/crypto`
> together (among others); the `x/crypto` line is at position `:31`
> instead of the pre-2.5 `:29`. If your tree is missing the Phase
> 2.5 commit, Step 2 will produce a multi-line `go.mod` delta (the
> two promotions + the `x/crypto` bump) and T007's one-line
> assertion will fail — STOP and run Phase 2.5 per tasks.md T002a /
> T002b before retrying Step 2. Rationale and commit-boundary
> invariant are in `plan.md` §"F0 — Baseline Normalization (Phase
> 2.5)" and §"Bundle Sequencing & PR Shape".

```bash
go get golang.org/x/crypto@latest
go mod tidy
git diff go.mod go.sum
```

Expected `go.mod` change: exactly one line — the
`golang.org/x/crypto v0.48.0` direct-dep line is replaced with the
resolved version (`≥ v0.50.0`). The Phase 2.5 promotions
(`openbao/openbao/api/v2`, `moby/moby/api`) MUST remain unchanged
in this diff (they were already in the direct block from T002b's
commit). `go.sum` churn on transitive deps driven by the `x/crypto`
version bump — `golang.org/x/sys`, `golang.org/x/term`,
`golang.org/x/net`, `golang.org/x/sync`, `golang.org/x/text` — is
expected and in-scope. No other `go.mod` line may change in this
commit.

Verify the bump is policy-compliant:

```bash
go list -m -u golang.org/x/crypto
```

Expected: the printed version is `≥ v0.50.0` and the `(newer: ...)`
annotation is absent (SC-004). If a `patch` update is still
outstanding, that is acceptable per FR-031.

### Step 3: Validate (FR-060, FR-061)

Run all gates locally:

```bash
make fmt
make lint
make test-unit
make test-system
make vulncheck
```

Expected: all five commands exit 0. `make vulncheck` MUST report zero
reachable vulnerabilities (SC-002).

### FR-031 escape hatch (only if Step 3 fails on the `x/crypto` bump)

If `make test-unit` or `make test-system` fails after the `x/crypto`
bump (e.g., a hidden behavioural change in bcrypt or an ssh parser
quirk):

1. Identify the nearest green minor below `@latest` (e.g., `v0.49.0`).
2. Pin to it:
   ```bash
   go get golang.org/x/crypto@v0.49.0
   go mod tidy
   ```
3. Open a follow-up issue re-raising F3 for the failing minor
   (reference the CISO audit tracker AGE-304 and PRD AGE-407).
4. Call out the escape-hatch exercise explicitly in the Bundle A PR
   body. Silent downgrade is prohibited (FR-031).

### Step 4: Commit and open Bundle A PR

Bundle A PR diff set (expected — aggregate of the Phase 2.5 commit
and the Phase 3 commit, both preserved by rebase-merge):

- `Dockerfile`: 1 line (Phase 3 commit only).
- `go.mod`: ~5 lines aggregate across the 2 commits (2 promotions
  in Phase 2.5 commit T002b + 2 block-boundary lines + 1
  `x/crypto` version line in Phase 3 commit T012).
- `go.sum`: ~20-30 lines aggregate across the 2 commits — Phase
  2.5 adds hash lines for `fatih/color`, `go-test/deep`,
  `hashicorp/go-hclog`, `mattn/go-colorable`, `mattn/go-isatty`;
  Phase 3 adds/updates hash lines for `x/sys`, `x/term`, `x/net`,
  `x/sync`, `x/text` (all mechanical `go mod tidy` output — no
  unrelated module edits).

Commit message shape (Phase 3 commit — T012 — reviewable, not
normative; the Phase 2.5 commit T002b has its own message per
tasks.md T002b):

```
feat(009-dependency-audit-remediation): Bundle A — alpine 3.21 → 3.23 + x/crypto v0.48.0 → v0.50.0

- FR-010: Dockerfile runtime base → alpine:3.23 (board CQ-1).
- FR-030: golang.org/x/crypto direct dep → v0.50.0+.
- FR-032: go mod tidy churn on transitive deps (x/sys, x/term, x/net, x/sync, x/text).
- Phase 2.5 indirect→direct promotions landed separately in the prior commit (chore: normalize go.mod/go.sum — indirect→direct promotions from 008 merge).
- All gates green: fmt, lint, test-unit, test-system, vulncheck.
- Closes F1 (CISO Dependency Audit).
- Closes F3 (CISO Dependency Audit).
```

Open the PR with rebase-merge configured (so both commits are
preserved in `main` history per `plan.md` §"Bundle Sequencing & PR
Shape"). The PR description MUST explicitly reference the
Phase 2.5 commit and explain the latent 008 drift so reviewers can
reason about the per-commit `go.mod` split.

---

## Bundle B — F2 + F4 + F4 tripwire runbook

**Prerequisite**: Bundle A has merged (or Bundle B is applied directly
on `main`, if A has not yet landed — both sequences are acceptable per
spec §US-2 "Independent Test").

### Step 1: PG16 → PG18 runtime/test pin (FR-020, FR-021)

```bash
sed -i '' \
  -e 's|"postgres`:`16-alpine"|"postgres:18-alpine"|g' \
  internal/testutil/pgcontainer/pgcontainer.go
```

Refresh the narrative comments in `pgcontainer.go` (lines 2, 22, 110):

```bash
sed -i '' \
  -e 's|postgres`:`16-alpine|postgres:18-alpine|g' \
  -e 's|postgres`:`16 image|postgres:18 image|g' \
  internal/testutil/pgcontainer/pgcontainer.go
```

Apply the same refresh to the three co-located files:

```bash
sed -i '' \
  -e 's|postgres`:`16-alpine|postgres:18-alpine|g' \
  -e 's|postgres`:`16 image|postgres:18 image|g' \
  tests/system/postgres_helpers_test.go \
  deploy/postgres-init/01-create-admin-db.sh \
  docs/development.md
```

Verify no PG16 literal remains outside `specs/`:

```bash
! git grep -n 'postgres`:`16' internal/ tests/ deploy/ docs/
```

The `!` inverts the exit code — this assertion passes when `git grep`
finds nothing.

### Step 2: Run the system test matrix on PG18 (FR-021)

```bash
make test-system
```

Expected: every system test in the suite passes end-to-end against
`postgres:18-alpine` containers. The hardened `pgcontainer.Start`
helper is unchanged — the wait strategy, the 90 s startup budget, and
the 3-attempt outer retry all remain in force.

### PG18 surfacing behaviour risk (only if Step 2 fails)

If `make test-system` fails on PG18:

1. Do NOT apply the spec sweep (Step 3). The paired bundle is
   reversible only while the sweep has not landed.
2. Document the failing surface in the PR thread (which service test,
   which query, which `initdb` hook). No partial merge is permitted
   (FR-051 + spec §"Edge Cases" bullet 2).
3. The branch stalls until the PG18 surface is resolved. Options
   include a `pgx` / init-script fix or (if the incompatibility is
   genuinely unfixable) escalating the PRD back to the board for a
   scope amendment.

### Step 3: Spec-tree prescriptive sweep (FR-040, FR-042)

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

Order matters: the more-specific `postgres`:`16-alpine` substitution runs
first so `-alpine` suffixes are preserved.

Verify the sweep is complete:

```bash
rg -c 'postgres`:`16' specs/ | awk -F: '$2 != 0 && $1 !~ /009-dependency-audit-remediation/ {fail=1; print} END {exit fail}'
```

Expected: exit 0 with no output (SC-003, SC-006). The exclusion for
`009-dependency-audit-remediation` is there because the PRD itself
intentionally mentions `postgres`:`16` in the drift narrative; those
references are rewritten separately in Step 4 below to keep the
tripwire allow-list-free at launch.

### Step 4: Rewrite this PRD's own PG16 references (F4 tripwire compatibility)

To keep `make spec-pg-version-check` with zero allow-list entries at
launch (SC-006), rewrite the PRD's own `postgres`:`16` literals to a
non-matching form — one whose raw markdown source no longer contains
the contiguous 11-character substring `postgres`:`16`. The canonical
technique is to split the tag across two inline code spans separated
by a literal colon — `` `postgres`:`16-alpine` `` — which renders
identically to the original `postgres`:`16-alpine` tag but whose raw
markdown no longer contains the contiguous `postgres`:`16` substring
(the backtick between `postgres` and the colon breaks the literal).
An equivalent shape is a line-break split inside a fenced code block
so the `16`-digit continuation falls on the next line. Use judgement:
the narrative meaning MUST be preserved, but the literal `postgres`:`16`
substring MUST NOT appear in any file under
`specs/009-dependency-audit-remediation/` after the PR lands. A
trailing-glob rewrite (appending `*` or any other suffix after the
bare tag, without breaking the prefix itself) is **not** an
acceptable rewrite — the tripwire matches the literal 11-character
prefix `` `postgres` `` + `:` + `` `16` ``, so any suffix added
after that prefix still trips the gate.

**Self-reference edit surface — all 6 PRD narrative files.** The
normative enumeration lives in `plan.md` §Traceability row FR-042
and `research.md` R-5 §"Self-reference handling (PRD's own narrative)";
the complete set is:

- `specs/009-dependency-audit-remediation/spec.md`
- `specs/009-dependency-audit-remediation/plan.md`
- `specs/009-dependency-audit-remediation/research.md`
- `specs/009-dependency-audit-remediation/quickstart.md`
- `specs/009-dependency-audit-remediation/contracts/spec-pg-version-check.md`
- `specs/009-dependency-audit-remediation/checklists/requirements.md`

All six files MUST be rewritten in the same Bundle B PR as the
primary-surface `sed` pass (Step 3). Per-file match counts at the
re-plan HEAD are reviewable via `rg -c 'postgres`:`16' specs/009-dependency-audit-remediation/`
but are not normative — the normative post-condition is the
zero-allow-list grep below.

Verify:

```bash
! rg -q 'postgres`:`16' specs/009-dependency-audit-remediation/
```

### Step 5: Close the speckit-integrity gap (FR-022)

Review `specs/002-client-admin/tasks.md` T206/T207/T217 (around lines
555–556 and the T217 block). These three task items are checked `[X]`
but reference the un-landed PG16→PG18 migration.

After Step 1 has landed the code change (the runtime pin flip inside
`pgcontainer.go`) and Step 3 has aligned the spec prose, T206/T207/T217
are now accurate. No evidence-update-only commit is permitted (spec
§US-2 scenario 4) — the checkbox repair is satisfied by the code
landing in the same PR.

### Step 6: Add the tripwire target (FR-043)

Edit `Makefile` to add the `spec-pg-version-check` target and wire it
into `lint`. Reference contract: `contracts/spec-pg-version-check.md`.

The canonical rendering captures `rg`'s exit code and dispatches on
it so the three raw `rg` branches (`0` match / `1` no match / `>1`
internal error) stay distinguishable — see
`contracts/spec-pg-version-check.md` §9 for the full error-handling
contract. `rg`'s stderr is NOT redirected: the internal-error path
(`rg` exit `>1`, e.g., permission denied) propagates `rg`'s
diagnostic straight to the CI log so a developer can triage the
failure.

```make
.PHONY: spec-pg-version-check
spec-pg-version-check:
	@if ! command -v rg >/dev/null 2>&1; then \
	  echo ">> ERROR: rg (ripgrep) is required for spec-pg-version-check; install ripgrep (https://github.com/BurntSushi/ripgrep)." >&2; \
	  exit 1; \
	fi
	@rg -l 'postgres`:`16' specs/; rc=$$?; \
	case $$rc in \
	  0) echo ">> FAIL: postgres`:`16 references reintroduced under specs/ (see files above). PG18 is the canonical repo pin; update the references or add a narrowly-scoped allow-list entry to spec-pg-version-check in the same PR." >&2; exit 1 ;; \
	  1) exit 0 ;; \
	  *) echo ">> ERROR: rg exited $$rc while scanning specs/; see rg stderr above." >&2; exit $$rc ;; \
	esac
```

Update the `.PHONY` list on `Makefile:19` to include
`spec-pg-version-check`.

Update the `lint` target on `Makefile:150` to depend on
`spec-pg-version-check`:

```make
lint: spec-pg-version-check $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/golangci-lint || { echo ">> ERROR: $(TOOL_BIN)/golangci-lint missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	$(TOOL_BIN)/golangci-lint run ./...
```

### Step 7: Validate the tripwire (US-3 acceptance)

Clean-tree assertion:

```bash
make spec-pg-version-check
echo "exit=$?"    # expect: exit=0
```

Dirty-tree assertion (temporarily add a bogus reference and revert).
The `printf` builds the contiguous 11-byte `postgres`:`16` literal at
runtime — splitting the format string across the format and the
argument keeps this `quickstart.md` source FR-042-clean while still
appending the byte sequence the tripwire searches for, so the
rehearsal observably trips the gate (Q-002 fix; Re-Plan Cycle 1):

```bash
printf 'postgres%s\n' ':16-alpine' >> specs/002-client-admin/plan.md
make spec-pg-version-check    # expect: non-zero, names specs/002-client-admin/plan.md
git checkout -- specs/002-client-admin/plan.md
```

CI-gate assertion:

```bash
make lint    # expect: exit 0 on clean tree; exit non-zero if spec-pg-version-check fails
```

### Step 8: Validate Bundle B end-to-end (FR-060, FR-061)

```bash
make fmt
make lint
make test-unit
make test-system
make vulncheck
```

Expected: all five exit 0.

Verify the success criteria:

```bash
# SC-003 — negative greps. Q-003 (Re-Plan Cycle 1) replaces the prior
# backtick-split shell-quoted forms ('postgres`:`16') with a regex
# form whose runtime-evaluated pattern equals the 11-byte literal
# `postgres`:`16` (the character-class `[6]` matches just the byte
# `6`, so the pattern matches `postgres`:`16` exactly and catches
# `postgres`:`16-alpine` via prefix). The markdown source bytes here
# (`postgres:1[6]`) do NOT contain the contiguous 11-byte literal,
# so this verification block does not itself trip the tripwire on
# `quickstart.md`. See `plan.md` §"Cycle 1 SE deviation note" for
# the full rationale (the originally-proposed literal form
# `'postgres`:`16'` was rejected because it would re-introduce the
# contiguous literal under `specs/`, violating FR-042 / SC-006).
! git grep -nE 'postgres:1[6]' internal/ tests/ deploy/ docs/
! rg -nq 'postgres:1[6]' specs/

# SC-004 — x/crypto currency
go list -m -u golang.org/x/crypto
```

### Step 9: Commit and open Bundle B PR

Bundle B diff set (expected):

- `internal/testutil/pgcontainer/pgcontainer.go`: ~4 lines (1 literal
  + 3 comment refreshes).
- `tests/system/postgres_helpers_test.go`: 1 comment line.
- `deploy/postgres-init/01-create-admin-db.sh`: 1 comment line.
- `docs/development.md`: 1 example line.
- `Makefile`: new target + `.PHONY` update + `lint:` dependency
  addition (~12 lines).
- `specs/002-client-admin/plan.md`: 4 lines.
- `specs/002-client-admin/tasks.md`: 2 lines + T206/T207/T217
  evidence alignment (if any prose needs updating beyond the
  mechanical sweep — typically zero additional edits).
- `specs/003-session-manager/quickstart.md`: 1 line.
- `specs/008-openbao-provider/quickstart.md`: 5 lines.
- `specs/008-openbao-provider/tasks.md`: 6 lines.
- PRD self-reference rewrites (Step 4 — narrative-preserving, per
  `research.md` R-5 §"Self-reference handling") across **all 6 PRD
  narrative files** — same enumeration as `plan.md` §Traceability row
  FR-042 and `research.md` R-5:
  - `specs/009-dependency-audit-remediation/spec.md`
  - `specs/009-dependency-audit-remediation/plan.md`
  - `specs/009-dependency-audit-remediation/research.md`
  - `specs/009-dependency-audit-remediation/quickstart.md`
  - `specs/009-dependency-audit-remediation/contracts/spec-pg-version-check.md`
  - `specs/009-dependency-audit-remediation/checklists/requirements.md`
  Line counts are per-file and visible in the Bundle B PR diff; the
  normative post-condition is `! rg -q 'postgres`:`16' specs/` (Step 8,
  SC-003, SC-006), not any specific per-file line count.

Commit message shape (reviewable — not normative):

```
feat(009-dependency-audit-remediation): Bundle B — postgres`:`16 → 18 + spec-tree sweep + tripwire

- FR-020: pgcontainer + co-located files → postgres:18-alpine.
- FR-022: specs/002-client-admin/tasks.md T206/T207/T217 closed by landing the code.
- FR-040/FR-042: prescriptive sweep, 18/18 specs/ refs rewritten (board CQ-2).
- FR-043: make spec-pg-version-check target + lint wiring (board CQ-3 Option B).
- All gates green: fmt, lint, test-unit, test-system, vulncheck.
- Closes F2 (CISO Dependency Audit).
- Closes F4 (CISO Dependency Audit).
```

---

## Out-of-scope checks (enforced at code review)

The Bundle A and Bundle B PR diffs MUST NOT include:

- Any edit under `deploy/kustomize/**` (F5 out-of-scope).
- Any edit to `tests/system/openbao_helpers_test.go` (F6
  out-of-scope).
- Any edit to `go.mod` beyond (a) the single `golang.org/x/crypto`
  version-bump line in the Phase 3 commit (FR-032 literal reading)
  and (b) the two mechanical indirect→direct promotions in the
  Phase 2.5 commit (`github.com/openbao/openbao/api/v2` and
  `github.com/moby/moby/api`, captured as the standalone
  baseline-normalization commit T002b per `plan.md` §"F0 —
  Baseline Normalization (Phase 2.5)"). Any *other* `go.mod` edit
  — including but not limited to new direct deps, version changes
  on any module other than `x/crypto`, or manual
  `// indirect` ↔ direct flips that diverge from bare `go mod
  tidy` output — is out-of-scope and must be rejected at code
  review.
- Any toolchain bump (e.g., `golang:1.26-alpine` → later; FR-012
  carve-out).
- Any docs churn, refactor, or feature work unrelated to F1–F4
  (FR-051, SC-008).
- Any change to the hardened `pgcontainer.Start` wait-strategy
  implementation (only the image-tag literal flips; spec §US-2).

A reviewer seeing any of the above in a Bundle A or Bundle B PR
rejects the PR regardless of reviewer consensus on the change's
merit.

*End of quickstart.*
