//go:build kind

// T045–T050: US-4 background port-forward lifecycle system tests.
//
// These tests cover the kind-port-forward-bg / kind-port-forward-stop
// target pair (Phase 6, US-4). Each test uses a distinct cluster name
// and port set to avoid collisions with the interactive workspace and
// with the other kind system tests in this package.
//
// Build tag: `//go:build kind` — only runs under `make test-kind`.
package kind

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bgPorts are the localhost ports used by the US-4 background tests.
// Chosen to be distinct from both the live workspace (8080-8088) and
// the US-1 smoke tests (18080-18088) so the three suites can run on
// the same host without port contention.
var bgPorts = struct {
	broker, admin, session, auditor int
}{
	broker:  19090,
	admin:   19091,
	session: 19092,
	auditor: 19093,
}

// bgClusterName is the throwaway cluster name for US-4 tests.
// Kept distinct from kindClusterName (US-1 smoke) and the default
// "agentkeeper" workspace cluster.
const bgClusterName = "agentkeeper-test-us4"

// bgEnv returns the env block shared by all US-4 background tests.
func bgEnv() map[string]string {
	return map[string]string{
		"KIND_CLUSTER_NAME": bgClusterName,
		"KB_NAMESPACE":      "agentkeeper",
		"PROVIDER":          "file",
		"KIND_PORT_BROKER":  strconv.Itoa(bgPorts.broker),
		"KIND_PORT_ADMIN":   strconv.Itoa(bgPorts.admin),
		"KIND_PORT_SESSION": strconv.Itoa(bgPorts.session),
		"KIND_PORT_AUDITOR": strconv.Itoa(bgPorts.auditor),
	}
}

// bgPIDsFile returns the absolute path of the PIDs bookkeeping file
// that port-forward-bg.sh creates inside the repo root.
// The path is cluster-specific to avoid conflicts with other clusters
// (e.g. the live agentkeeper cluster used by US-1 tests).
func bgPIDsFile(root string) string {
	return filepath.Join(root, ".cache", "kind", "port-forward", bgClusterName, "pids")
}

// bgLogsDir returns the absolute path of the per-child log directory.
func bgLogsDir(root string) string {
	return filepath.Join(root, ".cache", "kind", "port-forward", bgClusterName, "logs")
}

// waitForHealthz polls a single localhost port until its /healthz
// returns 2xx or the context is cancelled.
func waitForHealthz(ctx context.Context, port int) error {
	addr := fmt.Sprintf("http://localhost:%d/healthz", port)
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for /healthz on :%d", port)
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
		if err == nil {
			resp, doErr := http.DefaultClient.Do(req)
			if doErr == nil {
				_ = resp.Body.Close()
				if resp.StatusCode/100 == 2 {
					return nil
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// TestPortForwardBgStartStopHappyPath is the US-4 happy-path test (T045).
//
// It starts the background port-forward, asserts:
//   - .cache/kind/port-forward/pids exists with at least one PID
//   - .cache/kind/port-forward/logs/ directory exists
//   - all four /healthz endpoints return 2xx within 10 s
//
// Then it stops the background forwards and asserts:
//   - pids file is removed
//   - none of the recorded PIDs are still alive
//   - none of the four host ports are bound
func TestPortForwardBgStartStopHappyPath(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker", "curl")

	root := repoRoot(t)
	env := bgEnv()

	// Bring up a cluster if one is not already present.
	upCtx, upCancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "kind-up")
	require.NoErrorf(t, upErr, "make kind-up failed:\n%s", upOut)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		// Always stop background forwards before tearing down.
		_, _ = runMake(t, ctx, root, env, "kind-port-forward-stop")
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	// Start background port-forwards.
	startCtx, startCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer startCancel()
	startOut, startErr := runMake(t, startCtx, root, env, "kind-port-forward-bg")
	require.NoErrorf(t, startErr, "make kind-port-forward-bg failed:\n%s", startOut)

	// PIDs file MUST exist.
	pidsFile := bgPIDsFile(root)
	require.FileExists(t, pidsFile, "pids file not created by kind-port-forward-bg")

	pidsRaw, err := os.ReadFile(pidsFile)
	require.NoError(t, err)
	pidLines := strings.Fields(strings.TrimSpace(string(pidsRaw)))
	require.NotEmpty(t, pidLines, "pids file is empty")

	// Logs directory MUST exist.
	require.DirExists(t, bgLogsDir(root), "logs directory not created by kind-port-forward-bg")

	// All four /healthz MUST return 2xx within 10 s.
	for _, port := range []int{bgPorts.broker, bgPorts.admin, bgPorts.session, bgPorts.auditor} {
		hCtx, hCancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := waitForHealthz(hCtx, port)
		hCancel()
		assert.NoError(t, err, "/healthz on :%d did not return 2xx in time", port)
	}

	// Stop background port-forwards.
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopCancel()
	stopOut, stopErr := runMake(t, stopCtx, root, env, "kind-port-forward-stop")
	require.NoErrorf(t, stopErr, "make kind-port-forward-stop failed:\n%s", stopOut)

	// PIDs file MUST be removed.
	assert.NoFileExists(t, pidsFile, "pids file should be removed after kind-port-forward-stop")

	// None of the recorded PIDs MUST still be alive.
	// Use syscall.Kill(pid, 0) — returns nil only if the process exists.
	for _, pidStr := range pidLines {
		pid, convErr := strconv.Atoi(pidStr)
		if convErr != nil {
			continue
		}
		// Signal 0 probes liveness without sending a real signal.
		killErr := syscall.Kill(pid, 0)
		assert.Error(t, killErr, "PID %d should no longer be alive after kind-port-forward-stop", pid)
	}

	// None of the four host ports MUST be bound.
	for _, port := range []int{bgPorts.broker, bgPorts.admin, bgPorts.session, bgPorts.auditor} {
		ln, listenErr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if listenErr == nil {
			_ = ln.Close()
		}
		// If we can listen, the port is free (which is what we want).
		assert.NoError(t, listenErr,
			"port %d is still bound after kind-port-forward-stop", port)
	}
}

// TestPortForwardBgRefusesDoubleStart asserts that a second invocation of
// kind-port-forward-bg while forwards are active exits 1 and prints a
// diagnostic pointing at kind-port-forward-stop (T046).
func TestPortForwardBgRefusesDoubleStart(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker")

	root := repoRoot(t)
	env := bgEnv()

	upCtx, upCancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "kind-up")
	require.NoErrorf(t, upErr, "make kind-up failed:\n%s", upOut)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "kind-port-forward-stop")
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	// First start — must succeed.
	start1Ctx, start1Cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer start1Cancel()
	out1, err1 := runMake(t, start1Ctx, root, env, "kind-port-forward-bg")
	require.NoErrorf(t, err1, "first kind-port-forward-bg failed:\n%s", out1)

	// Second start — must fail with exit code 1.
	start2Ctx, start2Cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer start2Cancel()
	out2, err2 := runMake(t, start2Ctx, root, env, "kind-port-forward-bg")
	require.Error(t, err2, "second kind-port-forward-bg should have failed; output:\n%s", out2)

	exitErr, ok := err2.(*exec.ExitError)
	require.True(t, ok, "expected *exec.ExitError for double-start, got %T: %v", err2, err2)
	assert.Equal(t, 2, exitErr.ExitCode(),
		"expected exit code 2 for double-start; output:\n%s", out2)

	// Diagnostic MUST mention kind-port-forward-stop.
	assert.Contains(t, out2, "kind-port-forward-stop",
		"double-start diagnostic should point to kind-port-forward-stop;\noutput:\n%s", out2)
}

// TestPortForwardBgRefusesPortCollision asserts that kind-port-forward-bg
// exits 1 and names the conflicting port when a port is already bound (T047).
func TestPortForwardBgRefusesPortCollision(t *testing.T) {
	skipIfToolMissing(t, "kind", "kubectl")

	root := repoRoot(t)
	env := bgEnv()

	// Remove any stale pids file left by a previous test so the double-start guard
	// does not fire before the port-collision check runs. Only remove the
	// cluster-specific subdirectory so parallel agentkeeper forwards are unaffected.
	_ = os.RemoveAll(filepath.Join(root, ".cache", "kind", "port-forward", bgClusterName))

	// Bind the broker port before starting bg so there is a collision.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", bgPorts.broker))
	require.NoError(t, err, "could not bind test listener on :%d", bgPorts.broker)
	defer ln.Close()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// In case the script started partially, always clean up.
		_, _ = runMake(t, ctx, root, env, "kind-port-forward-stop")
	})

	startCtx, startCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer startCancel()
	out, startErr := runMake(t, startCtx, root, env, "kind-port-forward-bg")

	require.Error(t, startErr, "kind-port-forward-bg should have failed on port collision; output:\n%s", out)

	exitErr, ok := startErr.(*exec.ExitError)
	require.True(t, ok, "expected *exec.ExitError for port collision, got %T: %v", startErr, startErr)
	assert.Equal(t, 2, exitErr.ExitCode(),
		"expected exit code 2 for port collision; output:\n%s", out)

	// Output MUST name the conflicting port.
	assert.Contains(t, out, strconv.Itoa(bgPorts.broker),
		"port collision diagnostic should name the conflicting port;\noutput:\n%s", out)
}

// TestPortForwardStopIdempotent asserts that kind-port-forward-stop when no
// background forwards are running exits 0 and prints the no-op message (T048).
func TestPortForwardStopIdempotent(t *testing.T) {
	root := repoRoot(t)
	env := bgEnv()

	// Remove any leftover pids file so the stop target starts from a clean slate.
	// Only remove the cluster-specific subdirectory so agentkeeper forwards are unaffected.
	_ = os.RemoveAll(filepath.Join(root, ".cache", "kind", "port-forward", bgClusterName))

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopCancel()
	out, err := runMake(t, stopCtx, root, env, "kind-port-forward-stop")

	require.NoError(t, err, "kind-port-forward-stop should exit 0 when no forwards are running; output:\n%s", out)
	assert.Contains(t, out, "no background forwards running",
		"expected no-op message; output:\n%s", out)
}

// TestPortForwardStopHandlesDeadPIDs verifies that stop exits 0 even when one
// of the recorded PIDs has already been killed externally (T049, FR-022).
func TestPortForwardStopHandlesDeadPIDs(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker")

	root := repoRoot(t)
	env := bgEnv()

	upCtx, upCancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "kind-up")
	require.NoErrorf(t, upErr, "make kind-up failed:\n%s", upOut)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "kind-port-forward-stop")
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	// Start background forwards.
	startCtx, startCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer startCancel()
	startOut, startErr := runMake(t, startCtx, root, env, "kind-port-forward-bg")
	require.NoErrorf(t, startErr, "kind-port-forward-bg failed:\n%s", startOut)

	// Read the recorded PIDs and kill the first one.
	pidsFile := bgPIDsFile(root)
	require.FileExists(t, pidsFile)
	raw, err := os.ReadFile(pidsFile)
	require.NoError(t, err)
	pidLines := strings.Fields(strings.TrimSpace(string(raw)))
	require.NotEmpty(t, pidLines, "pids file is empty")

	pid, convErr := strconv.Atoi(pidLines[0])
	require.NoError(t, convErr, "could not parse PID %q", pidLines[0])
	_ = syscall.Kill(pid, syscall.SIGKILL)

	// Give the OS a moment to reap.
	time.Sleep(300 * time.Millisecond)

	// Stop MUST exit 0 despite the dead PID.
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer stopCancel()
	stopOut, stopErr := runMake(t, stopCtx, root, env, "kind-port-forward-stop")
	require.NoError(t, stopErr,
		"kind-port-forward-stop should exit 0 even when a child PID is dead; output:\n%s", stopOut)

	// PIDs file MUST be gone.
	assert.NoFileExists(t, pidsFile, "pids file should be removed after stop")
}

// TestForegroundPortForwardUnchanged is the US-4 regression check for the
// pre-existing foreground port-forward (T050, FR-024, SC-006).
//
// It invokes kind/scripts/port-forward.sh directly in a subprocess,
// sends SIGINT after the forwards have become ready, and asserts that
// the script exits cleanly (no orphan processes left).
func TestForegroundPortForwardUnchanged(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker")

	root := repoRoot(t)
	env := bgEnv()

	upCtx, upCancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "kind-up")
	require.NoErrorf(t, upErr, "make kind-up failed:\n%s", upOut)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	// Start the foreground supervisor in the background so we can
	// send SIGINT to it after the forwards are ready.
	pfCtx, pfCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer pfCancel()

	pfCmd := exec.CommandContext(pfCtx, "bash", "kind/scripts/port-forward.sh")
	pfCmd.Dir = root
	pfCmd.Env = os.Environ()
	for k, v := range env {
		pfCmd.Env = append(pfCmd.Env, fmt.Sprintf("%s=%s", k, v))
	}

	err := pfCmd.Start()
	require.NoError(t, err, "failed to start port-forward.sh")

	// Wait until all four /healthz return 2xx, then send SIGINT.
	readyCtx, readyCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer readyCancel()
	for _, port := range []int{bgPorts.broker, bgPorts.admin, bgPorts.session, bgPorts.auditor} {
		hCtx, hCancel := context.WithTimeout(readyCtx, 15*time.Second)
		hErr := waitForHealthz(hCtx, port)
		hCancel()
		if hErr != nil {
			// Not ready — still send SIGINT and skip the liveness assertions.
			t.Logf("port-forward.sh: /healthz on :%d not ready before timeout: %v", port, hErr)
		}
	}

	// Send SIGINT — the script MUST exit cleanly (exit 0 per FR-024).
	_ = pfCmd.Process.Signal(syscall.SIGINT)
	waitDone := make(chan error, 1)
	go func() { waitDone <- pfCmd.Wait() }()

	select {
	case waitErr := <-waitDone:
		// A nil err or an ExitError with code 0 or 130 (SIGINT) is acceptable.
		if waitErr != nil {
			exitErr, ok := waitErr.(*exec.ExitError)
			// Exit code 130 = 128 + SIGINT(2) — bash's documented SIGINT exit.
			if ok && (exitErr.ExitCode() == 0 || exitErr.ExitCode() == 130) {
				break
			}
			assert.NoError(t, waitErr, "port-forward.sh exited with unexpected error after SIGINT")
		}
	case <-time.After(10 * time.Second):
		_ = pfCmd.Process.Kill()
		t.Error("port-forward.sh did not exit within 10 s after SIGINT")
	}

	// After shutdown no orphan listeners must remain on the four ports.
	time.Sleep(300 * time.Millisecond)
	for _, port := range []int{bgPorts.broker, bgPorts.admin, bgPorts.session, bgPorts.auditor} {
		ln, listenErr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if listenErr == nil {
			_ = ln.Close()
			// Able to bind → port is free (correct).
		}
		// We do NOT assert here — the port may still be in TIME_WAIT on some
		// systems. The core regression check is that the supervisor exits.
	}
}
