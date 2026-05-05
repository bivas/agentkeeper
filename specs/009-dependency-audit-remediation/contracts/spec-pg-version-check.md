# Contract: `make spec-pg-version-check` (F4 tripwire)

**Branch**: `009-dependency-audit-remediation` | **Date**: 2026-04-21  
**Normative source**: spec FR-043, US-3 acceptance scenarios 1-3,
SC-007.

This document specifies the behavioural contract for the
`spec-pg-version-check` Makefile target introduced by Bundle B. The
token-level Make rendering is reviewable in the Bundle B PR diff;
anything below is normative and blocks merge if violated.

## 1. Target identity and phony-ness

- **Target name**: `spec-pg-version-check`.
- **Phony**: yes. The target MUST be listed in the `.PHONY` set. No
  file of the same name is generated; repeat invocations MUST always
  re-run the check.
- **Location**: `Makefile` at the repository root.

## 2. Invocation

- `make spec-pg-version-check` — standalone invocation.
- `make lint` — MUST depend on `spec-pg-version-check` as a
  prerequisite so that `make lint` (and transitively `make all`) fails
  when `spec-pg-version-check` fails.

The target MUST NOT require any developer-machine setup beyond what
the repo already requires for `make lint` (pinned `.cache/tools/`
binaries + `rg` on `$PATH`).

## 3. Inputs

- **Scan root**: `specs/` (relative to repository root).
- **Pattern**: the **11-byte contiguous string `postgres`:`16`** (no
  regex metacharacters; the byte-count and "contiguous" qualifier
  are inline so a reviewer cannot interpret the surrounding markdown
  backticks as part of the pattern). The markdown backticks rendering
  this token throughout the contract document are NOT part of the
  literal — the tripwire scans for the 11-byte byte-sequence `p`,
  `o`, `s`, `t`, `g`, `r`, `e`, `s`, `:`, `1`, `6` only. The pattern
  matches both the bare `postgres`:`16` tag and the
  `postgres`:`16-alpine` tag via the shared 11-byte prefix.
- **Exclusion at launch**: none. The target starts with zero
  allow-list entries per SC-006.
- **Future allow-list entries**: MAY be added narrowly as
  `rg --glob '!specs/<narrow-path-or-glob>'` inline arguments in the
  target recipe. Each allow-list entry MUST be added in the same PR
  that introduces the legitimate `postgres`:`16` reference; drive-by
  allow-list additions with no accompanying spec reference MUST be
  rejected at code review (spec §"Edge Cases" bullet 4).

## 4. Exit-code contract

The target wraps raw `rg`, whose native exit codes are `0` = one or
more matches, `1` = no match, `>1` (typically `2`) = internal `rg`
error (permission denied, invalid glob, I/O failure, etc.). The
target translates those semantics into its own contract below. On the
error path (`rg` exits `>1`), the target MUST surface the failure
rather than silently collapsing it into the "clean" branch.

| Scenario | Underlying `rg` exit | Target exit code | stdout / stderr requirement |
|----------|----------------------|-------------------|-----------------------------|
| `rg` not on `$PATH` | — (not invoked) | **non-zero** (`1`) | MUST print an actionable stderr message naming `ripgrep` and a pointer for installation (e.g., `"ripgrep (rg) is required for spec-pg-version-check; install ripgrep"`). |
| Clean tree (no `postgres`:`16` under `specs/`) | `1` (no match) | **0** | MAY be silent. MUST NOT print `FAIL`/`ERROR`/`WARN` tokens on a clean tree. |
| Dirty tree (one or more `postgres`:`16` matches under `specs/`) | `0` (match) | **non-zero** (`1`) | MUST list the offending file path(s) (via `rg -l`, via `rg -c`, or equivalent that names the files). MUST print an actionable message that (a) names `PG18` / `postgres:18` as the canonical pin and (b) tells the author to either rewrite the reference or add a narrowly-scoped allow-list entry in the same PR. |
| `rg` internal error (permission denied, invalid glob, I/O error) | `>1` (typically `2`) | **non-zero** (propagate `rg`'s exit code, i.e., `>1`) | MUST NOT suppress `rg`'s stderr (no `2>/dev/null`). MUST print a prefixed error line naming the target and the `rg` exit code so the failure is distinguishable in CI logs from a dirty-tree FAIL. The `rg` error detail itself MUST reach stderr verbatim. |

Silent non-zero exit (exit 1 with no stdout/stderr) is **prohibited**.
A human reading the CI log MUST be able to identify which file(s)
tripped the gate without additional digging, and — on the `rg`
internal-error path — MUST be able to see the underlying `rg`
diagnostic.

## 5. Message shape

The tripwire message MUST contain:

1. A prefix that makes it searchable in CI logs. The PRD-reference
   convention in the repo is `>> FAIL:` (matches the existing
   `Makefile` convention at `lint:` / `fmt:` / `vulncheck:`). Other
   equally-discoverable prefixes (`ERROR:`, `spec-pg-version-check:`)
   are acceptable as long as they fail-loud.
2. A list of offending file paths (at minimum — line numbers are
   nice-to-have but not required).
3. The remediation instruction: either rewrite the reference to
   `postgres:18` / `postgres:18-alpine` OR add a narrowly-scoped
   allow-list entry in the same PR.
4. No leading/trailing blank lines beyond one separator line
   (keeps CI logs scannable).

## 6. CI-gate wiring

- `make lint` MUST depend on `spec-pg-version-check` as a prerequisite.
- `make all` (the default target) MUST transitively invoke
  `spec-pg-version-check` via its `lint` dependency (the existing
  `all: fmt lint test build` line at `Makefile:47`). The Bundle B PR
  MUST NOT rewrite `all:` to bypass `lint`.
- The repository's PR CI pipeline MUST invoke `make lint` on every
  PR. If the CI config (outside this repo's `Makefile` — e.g., the
  external CI declaration the board references) does not already run
  `make lint`, this PRD is not responsible for adding the external
  declaration; the `make lint` wiring inside the Makefile is the
  normative deliverable, and external CI pickup is tracked as a
  separate operational concern.

## 7. Determinism

- The target MUST be deterministic: a given tree state produces the
  same exit code and (modulo file-listing order — `rg`'s default
  output order is stable) the same output.
- The target MUST NOT depend on environment variables, a network
  connection, or any external service.
- The target MUST run in under 1 second on a warm developer machine
  (the `rg` scan of `specs/` is a few hundred markdown files at most).

## 8. Idempotency

Repeated invocations on the same tree MUST produce identical results.
The target MUST NOT write, rename, or delete any file on any code
path (including the failure path). No side effects are permitted.

## 9. Error handling

- **Raw `rg` exit-code semantics** (the target MUST treat these
  literally, NOT the reverse). All three branches dispatch on the
  raw exit code returned by `rg` when it scans `specs/` for the
  **11-byte contiguous string `postgres`:`16`** defined in §3:
  - `0` — one or more matches found in the scanned tree.
  - `1` — no match in the scanned tree (clean tree).
  - `>1` (typically `2`) — `rg` internal error (permission denied on
    a specific file, invalid glob/regex, I/O failure, unreadable
    symlink target, etc.).
- The target MUST distinguish all three cases and MUST NOT collapse
  the `>1` error branch into the "clean tree" branch. The naïve
  `if rg -l <pattern> specs/; then FAIL; fi` pattern is
  **prohibited** for this target: it treats `rg` exits `1` AND `>1`
  uniformly as the shell-false branch, so an `rg` internal error
  falls through as if the tree were clean. The canonical recipe MUST
  instead capture `rg`'s exit code and dispatch on it. The
  illustrative recipe block below shows the dispatch shape — note
  that within the markdown source the pattern is rendered with the
  backtick-split form (`` `postgres`:`16` ``) so the contract
  document itself does not contain the contiguous 11-byte literal
  (FR-042 / SC-006); the actual `Makefile` recipe at `Makefile:168`
  uses the **11-byte contiguous string `postgres`:`16`** defined in §3,
  not the backtick-split rendering shown here:

  <!-- NOTE: backticks in the example below are markdown rendering,
  not part of the literal pattern. The actual Makefile recipe scans
  for the 11-byte byte-sequence p, o, s, t, g, r, e, s, :, 1, 6 per
  §3; this example uses backtick-split form so the contract file
  itself stays FR-042-clean. -->

  ```bash
  rg -l 'postgres`:`16' specs/; rc=$?
  case $rc in
    0) echo ">> FAIL: postgres`:`16 re-introduced (see files above)" >&2; exit 1 ;;
    1) exit 0 ;;
    *) echo ">> ERROR: rg exited $rc scanning specs/; see stderr above" >&2; exit "$rc" ;;
  esac
  ```

  The target MAY use an equivalent shape (explicit `if [ "$rc" -eq 0 ]`
  / `elif [ "$rc" -eq 1 ]` / `else` chain, or a guard that emits the
  match list from a separate `rg` invocation after capturing the
  exit) as long as the three branches remain distinguishable and
  `rg`'s `>1` exit propagates non-zero to the caller.
- `rg`'s stderr MUST NOT be suppressed by the target recipe. The
  recipe MUST NOT contain `2>/dev/null` or equivalent redirection on
  the primary `rg` invocation; developers diagnosing a CI failure
  need the `rg` diagnostic (e.g., `"rg: /path/to/file: Permission
  denied"`) in the log.
- The target MUST check for `rg` on `$PATH` before invoking it
  (item 4 above).

## 10. Observability

- No structured telemetry required (this is a build-time check, not
  a runtime path).
- No new log line, metric, or trace is introduced by this contract.

## 11. Acceptance tests (maps to US-3 scenarios)

1. **Clean-tree scenario** (US-3 scenario 1): run the target on the
   repo immediately after the Bundle B sweep lands — exit 0, silent
   or `OK`-shaped stdout.
2. **Dirty-tree scenario** (US-3 scenario 2): introduce a deliberate
   `postgres`:`16` reference in any `specs/*.md` file, re-run the
   target — exit non-zero, stdout/stderr names the offending file.
3. **CI-gate scenario** (US-3 scenario 3): run `make lint` on the
   repo with a deliberately-dirty `specs/` tree — `make lint`
   exits non-zero and the CI build fails. Run `make lint` on a
   clean `specs/` tree — `make lint` exits 0.

These three scenarios are the normative acceptance set. The
`/speckit.tasks` output after board LLD approval will translate each
into explicit tasks (US-3 test tasks + target-implementation task +
CI-wiring task).

## 12. Non-requirements

The target explicitly does **not**:

- Scan anywhere outside `specs/`.
- Validate Postgres version pins in `Dockerfile`, `go.mod`,
  `deploy/`, `internal/`, `tests/`, or `docs/` (those are covered by
  FR-010 / FR-020 / `govulncheck` / reviewer eyeballs, not the
  tripwire).
- Auto-fix the drift. The target is a gate, not a codemod.
- Emit JSON, structured logs, or machine-readable output. A future
  PRD may add a `--format=json` flag if needed; this PRD does not.
- Run under `make test` or `make test-unit`. The target is invoked
  only via `make lint` / `make all` / direct invocation; unit-test
  wiring is out of scope.

*End of contract.*
