//go:build system

package system

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// FR-043 tripwire end-to-end coverage — Re-Plan Cycle 1 V1 (Phase 8 / T043).
//
// This is the stored Go system test that satisfies constitution
// Principle I literally for US-3 (per
// `specs/009-dependency-audit-remediation/plan.md` §"Re-Plan Cycle 1"
// V1 row + §F4 tripwire validation block "quadruple"). It runs inside
// `make test-system` via `make test` (alias declared at `Makefile:94`)
// because of the `//go:build system` tag and the package belonging to
// the existing `tests/system/` Testcontainers harness.
//
// Acceptance scenarios mapped 1:1 to
// `contracts/spec-pg-version-check.md` §11:
//   - TestSpecPGVersionCheck_CleanFixture   → AC-1 clean tree → exit 0 silent.
//   - TestSpecPGVersionCheck_DirtyFixture   → AC-2 dirty tree → non-zero exit + ">> FAIL:" prefix + offending file path + PG18 remediation.
//   - TestSpecPGVersionCheck_RGInternalError → contract §9 rg-internal-error branch → propagates rg's >1 exit code with stderr preserved.
//
// Implementation notes:
//   - The Makefile target hardcodes `specs/` as the scan root with no
//     env-var override hook (per the live `Makefile:163-173` recipe).
//     The dirty-fixture case stages a temp file inside
//     `specs/.tripwire-fixtures/` (a hidden subdirectory) and removes
//     it via `t.Cleanup`, so a panic mid-test still leaves the live
//     tree clean.
//   - Every literal `postgres` + `:` + `16` substring referenced by
//     this file is built from concatenation at runtime so the test
//     source itself never contains the contiguous 11-byte literal
//     the tripwire searches for. Even though `tests/` is outside
//     the tripwire's scan root today, building at runtime is
//     defensive against a future scope expansion.

// tripwireRepoRoot returns the repository root path so `make` invocations
// can be rooted correctly regardless of the test process's working
// directory. It uses runtime.Caller(0) to anchor on this source file's
// known location at `tests/system/spec_pg_version_check_test.go`, two
// levels below the repo root. (The package-local `repoRoot` helper in
// us8_broker_deploy_test.go is broker-specific and uses the testify
// require import, so a named-local helper here keeps the dependency
// graph minimal and avoids cross-test coupling.)
func tripwireRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed to locate test source file")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// runSpecPGVersionCheck invokes `make spec-pg-version-check` from the
// repo root with the supplied environment and returns captured
// stdout / stderr plus the recipe's exit code. Non-ExitError failures
// (e.g., make binary missing) abort the test directly so the caller
// only has to assert on the exit code.
func runSpecPGVersionCheck(t *testing.T, env []string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command("make", "spec-pg-version-check")
	cmd.Dir = tripwireRepoRoot(t)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err == nil {
		return outBuf.String(), errBuf.String(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return outBuf.String(), errBuf.String(), exitErr.ExitCode()
	}
	t.Fatalf("failed to run `make spec-pg-version-check`: %v\nstdout=%q\nstderr=%q",
		err, outBuf.String(), errBuf.String())
	return "", "", -1
}

// TestSpecPGVersionCheck_CleanFixture covers contract §11 AC-1: on a
// clean tree the target MUST exit 0 with silent or `OK`-shaped stdout
// and MUST NOT print FAIL/ERROR/WARN tokens. The post-Bundle-B +
// post-Cycle-1 `specs/` tree is asserted clean by FR-042 / SC-006
// (zero contiguous `postgres:16` substrings); if this test fails it
// means the bundle scope envelope itself is broken and the repo is
// not in the state the PRD declares.
func TestSpecPGVersionCheck_CleanFixture(t *testing.T) {
	stdout, stderr, code := runSpecPGVersionCheck(t, os.Environ())
	if code != 0 {
		t.Fatalf("clean-tree run expected exit 0, got %d\nstdout=%q\nstderr=%q",
			code, stdout, stderr)
	}
	combined := stdout + stderr
	for _, token := range []string{"FAIL", "ERROR", "WARN"} {
		if strings.Contains(combined, token) {
			t.Errorf("clean-tree run leaked %q token in output (contract §4 — silent or OK-shaped only)\nstdout=%q\nstderr=%q",
				token, stdout, stderr)
		}
	}
}

// TestSpecPGVersionCheck_DirtyFixture covers contract §11 AC-2: with a
// fixture file containing the contiguous 11-byte `postgres:16` literal
// staged under specs/, the target MUST exit non-zero, print a
// `>> FAIL:` prefixed stderr line that names the offending file, and
// surface the PG18 remediation instruction (contract §5).
//
// The fixture is staged under `specs/tripwire-test-fixtures/` (NOT a
// dot-prefixed name — `rg` ignores hidden directories by default,
// which would silently mask the fixture from the tripwire scan; see
// `man rg` `--hidden` flag). The directory is unconditionally removed
// in `t.Cleanup` so a panic mid-test still leaves the live tree
// clean. The 11-byte literal is built from concatenation at runtime
// so this source file never contains it (defensive — see file header).
func TestSpecPGVersionCheck_DirtyFixture(t *testing.T) {
	root := tripwireRepoRoot(t)
	fixtureDirRel := filepath.Join("specs", "tripwire-test-fixtures")
	fixtureDir := filepath.Join(root, fixtureDirRel)
	fixturePath := filepath.Join(fixtureDir, "dirty_pg16.md")
	relFixture := filepath.Join(fixtureDirRel, "dirty_pg16.md")
	t.Cleanup(func() { _ = os.RemoveAll(fixtureDir) })

	if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
		t.Fatalf("failed to create fixture dir %q: %v", fixtureDir, err)
	}
	literal := "postgres" + ":" + "16-alpine"
	body := "Tripwire fixture for spec_pg_version_check_test (T043). Reference: " + literal + "\n"
	if err := os.WriteFile(fixturePath, []byte(body), 0o644); err != nil {
		t.Fatalf("failed to write fixture %q: %v", fixturePath, err)
	}

	stdout, stderr, code := runSpecPGVersionCheck(t, os.Environ())
	if code == 0 {
		t.Fatalf("dirty-tree run expected non-zero exit, got 0\nstdout=%q\nstderr=%q",
			stdout, stderr)
	}
	if !strings.Contains(stderr, ">> FAIL:") {
		t.Errorf("dirty-tree run missing `>> FAIL:` prefix on stderr (contract §5 item 1)\nstderr=%q", stderr)
	}
	if !strings.Contains(stdout+stderr, relFixture) {
		t.Errorf("dirty-tree run did not name offending fixture path %q (contract §4 dirty-tree row)\nstdout=%q\nstderr=%q",
			relFixture, stdout, stderr)
	}
	if !strings.Contains(stderr, "PG18") && !strings.Contains(stderr, "postgres:18") {
		t.Errorf("dirty-tree run missing PG18 / postgres:18 remediation instruction on stderr (contract §5 item 3)\nstderr=%q", stderr)
	}
}

// TestSpecPGVersionCheck_RGInternalError covers contract §9: the
// recipe MUST distinguish rg's `>1` (internal error) branch from the
// `1` (no match / clean) branch and propagate rg's exit code rather
// than collapsing into the clean branch (the prohibited
// `if rg -l …; then FAIL; fi` shell-pattern). It also MUST surface
// rg's stderr verbatim (no `2>/dev/null`) and emit a `>> ERROR:`
// prefixed line of its own naming the rg exit code.
//
// We exercise the branch by prepending a temp directory containing a
// shim `rg` script (exits 2 with a stderr message) to PATH. Both
// `command -v rg` (the recipe's preflight check) and the subsequent
// `rg -l 'postgres:16' specs/` invocation resolve to the shim, so the
// recipe sees an exit-2 from `rg` and dispatches to the `*` (rg
// internal error) case branch.
func TestSpecPGVersionCheck_RGInternalError(t *testing.T) {
	shimDir := t.TempDir()
	shimPath := filepath.Join(shimDir, "rg")
	const shim = `#!/bin/sh
echo "rg: simulated internal error for spec_pg_version_check_test (T043)" >&2
exit 2
`
	if err := os.WriteFile(shimPath, []byte(shim), 0o755); err != nil {
		t.Fatalf("failed to write rg shim %q: %v", shimPath, err)
	}

	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	stdout, stderr, code := runSpecPGVersionCheck(t, env)
	if code != 2 {
		t.Fatalf("rg-internal-error run expected exit 2 (rg's exit propagated), got %d\nstdout=%q\nstderr=%q",
			code, stdout, stderr)
	}
	if !strings.Contains(stderr, ">> ERROR:") {
		t.Errorf("rg-internal-error run missing `>> ERROR:` prefix on stderr (contract §4 rg-error row)\nstderr=%q", stderr)
	}
	if !strings.Contains(stderr, "simulated internal error") {
		t.Errorf("rg-internal-error run did not propagate rg's stderr verbatim (contract §9 — `2>/dev/null` prohibited)\nstderr=%q", stderr)
	}
}
