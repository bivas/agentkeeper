//go:build kind

// TestMain starts background port-forwards for the live agentkeeper cluster
// before any test in the package runs and stops them afterward.  This ensures
// US-1 example tests (which call into localhost:808x) do not require the
// operator to run `make kind-port-forward-bg` manually before `make test-kind`.
//
// After the cluster-specific CACHE_DIR change in port-forward-bg.sh, the
// agentkeeper forwards use .cache/kind/port-forward/agentkeeper/pids, which
// is independent of the agentkeeper-test-us4 path used by US-4 tests, so
// there is no shared-state conflict.
package kind

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(testMain(m))
}

func testMain(m *testing.M) int {
	root, err := findRepoRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "kind/TestMain: cannot find repo root: %v\n", err)
		return m.Run()
	}

	// Skip port-forward setup if the agentkeeper cluster does not exist.
	clustersOut, err := exec.Command("kind", "get", "clusters").CombinedOutput()
	if err != nil || !strings.Contains(string(clustersOut), "agentkeeper") {
		return m.Run()
	}

	// Stop any stale port-forwards first (idempotent) so that a stale
	// PIDS file from a previous crashed run does not cause the bg start
	// to exit 2 (already-running guard) while the actual processes are
	// dead and the ports are unbound.
	stopFirst := exec.Command("make", "kind-port-forward-stop")
	stopFirst.Dir = root
	_, _ = stopFirst.CombinedOutput()

	// Start background port-forwards for the live agentkeeper cluster.
	pfCmd := exec.Command("make", "kind-port-forward-bg")
	pfCmd.Dir = root
	pfOut, pfErr := pfCmd.CombinedOutput()
	startedByUs := pfErr == nil

	if pfErr != nil {
		fmt.Fprintf(os.Stderr,
			"kind/TestMain: WARNING: kind-port-forward-bg failed (%v); US-1 tests may be skipped:\n%s\n",
			pfErr, pfOut)
	}

	code := m.Run()

	if startedByUs {
		stopCmd := exec.Command("make", "kind-port-forward-stop")
		stopCmd.Dir = root
		_, _ = stopCmd.CombinedOutput()
	}
	return code
}

// findRepoRoot walks up from this file's directory to locate the Makefile.
func findRepoRoot() (string, error) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("runtime.Caller failed")
	}
	dir := filepath.Dir(thisFile)
	for i := 0; i < 12; i++ {
		if _, err := os.Stat(filepath.Join(dir, "Makefile")); err == nil {
			return dir, nil
		}
		dir = filepath.Dir(dir)
	}
	return "", fmt.Errorf("Makefile not found above %s", thisFile)
}
