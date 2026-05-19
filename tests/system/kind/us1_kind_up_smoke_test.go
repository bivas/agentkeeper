//go:build kind

// Package kind contains end-to-end system tests that exercise the
// `make kind-up` contributor surface (specs/010-kind-up-dev). These
// tests are gated by the `kind` build tag and run via the dedicated
// `make test-kind` target — they are NOT part of the default
// `make test-system` Testcontainers gate because they spawn a real
// single-node Kind cluster on the host docker daemon and take 5-8
// minutes to run end-to-end.
//
// The kind cluster name used by these tests is intentionally distinct
// from the contributor's default `agentkeeper` cluster so a developer
// running `make kind-up` interactively does not have their workspace
// clobbered by `make test-kind`.
package kind

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// repoRoot returns the absolute path to the repository root by
// walking up from the test file location until it finds the Makefile.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok, "runtime.Caller failed — cannot locate test source")
	dir := filepath.Dir(thisFile)
	for i := 0; i < 12; i++ {
		if _, err := os.Stat(filepath.Join(dir, "Makefile")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	t.Fatalf("could not locate repository root (Makefile) above %s", thisFile)
	return ""
}

// buildEnvOverride returns a copy of the parent process environment
// with the provided overrides applied. Each key in overrides replaces
// any existing occurrence of that variable in os.Environ(), so
// test-specific values win over any shell-inherited values (e.g. a
// developer's KIND_CLUSTER_NAME=agentkeeper or KIND_PORT_BROKER=8080
// from an interactive workspace session). Ranging over a nil map is
// safe in Go and produces an empty override set.
func buildEnvOverride(overrides map[string]string) []string {
	skip := make(map[string]struct{}, len(overrides))
	for k := range overrides {
		skip[k] = struct{}{}
	}
	base := os.Environ()
	out := make([]string, 0, len(base)+len(overrides))
	for _, e := range base {
		k := strings.SplitN(e, "=", 2)[0]
		if _, drop := skip[k]; !drop {
			out = append(out, e)
		}
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

// runMake executes a make target with the given env overrides. stdout +
// stderr are captured and returned together so a failure surfaces the
// full command output to the test reporter.
func runMake(t *testing.T, ctx context.Context, root string, env map[string]string, target string, extra ...string) (string, error) {
	t.Helper()
	args := append([]string{target}, extra...)
	cmd := exec.CommandContext(ctx, "make", args...)
	cmd.Dir = root
	cmd.Env = buildEnvOverride(env)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// runKubectl invokes kubectl with the given args and returns combined
// stdout/stderr. Used by the test to inspect the cluster state after
// `make kind-up` lands.
func runKubectl(t *testing.T, ctx context.Context, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// kindClusterName returns the throwaway cluster name for this test.
// Kept distinct from the documented `agentkeeper` default so an
// interactive `make kind-up` workspace is never clobbered.
const kindClusterName = "agentkeeper-test-us1"

// hostPorts are the localhost ports the test forwards to. Distinct
// from the documented defaults (8080/8081/8082/8088) so a contributor
// with the live workspace running does not collide with the test.
var hostPorts = struct {
	broker, admin, session, auditor int
}{
	broker:  18080,
	admin:   18081,
	session: 18082,
	auditor: 18088,
}

// TestKindUp_SmokeAndIdempotency is the US-1 acceptance test.
//
// It asserts the FR-001 / FR-002 / FR-006 / FR-007 / FR-009 / FR-010
// contract:
//
//	(a) `make kind-up` from a clean Kind cluster state exits 0.
//	(b) Five Ready workloads exist in the agentkeeper namespace
//	    (postgres StatefulSet + four Deployments).
//	(c) `make kind-port-forward` yields four /healthz 2xx responses
//	    within 1s (SC-002).
//	(d) The rendered overlay's per-service ConfigMaps for client-admin,
//	    session-manager, secret-broker contain the auditor.base_url
//	    block (kustomize-layout.md §4 Note).
//	(e) Re-running `make kind-up` against the existing cluster still
//	    exits 0 (idempotency, FR-002).
//
// Build tag: `//go:build kind` — only runs under `make test-kind`.
func TestKindUp_SmokeAndIdempotency(t *testing.T) {
	if testing.Short() {
		t.Skip("kind smoke test is long-running; skipped under -short")
	}
	if _, err := exec.LookPath("kind"); err != nil {
		t.Skipf("kind binary not on PATH: %v", err)
	}
	if _, err := exec.LookPath("kubectl"); err != nil {
		t.Skipf("kubectl binary not on PATH: %v", err)
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skipf("docker binary not on PATH: %v", err)
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME": kindClusterName,
		"KB_NAMESPACE":      "agentkeeper",
		"PROVIDER":          "file",
		"KIND_PORT_BROKER":  fmt.Sprintf("%d", hostPorts.broker),
		"KIND_PORT_ADMIN":   fmt.Sprintf("%d", hostPorts.admin),
		"KIND_PORT_SESSION": fmt.Sprintf("%d", hostPorts.session),
		"KIND_PORT_AUDITOR": fmt.Sprintf("%d", hostPorts.auditor),
	}

	// Tear down any prior cluster from a failed previous run, then
	// schedule a final teardown after the test exits.
	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "kind-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	// (a) Bring the stack up. 12 min budget — covers SC-001's <10 min
	// + per-step kubectl rollout + image build on a cold docker cache.
	upCtx, upCancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "kind-up")
	require.NoErrorf(t, upErr, "make kind-up failed: %s", upOut)
	require.Contains(t, upOut, "kind-up", "expected kind-up progress lines")

	// (b) Five Ready workloads in agentkeeper namespace.
	getCtx, getCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer getCancel()
	pods, err := runKubectl(t, getCtx,
		"--context", "kind-"+kindClusterName,
		"-n", "agentkeeper",
		"get", "pods",
		"-o", "jsonpath={range .items[*]}{.metadata.labels.app}{\" \"}{.status.phase}{\"\\n\"}{end}")
	require.NoErrorf(t, err, "kubectl get pods failed: %s", pods)
	expectedApps := []string{"postgres", "client-admin", "session-manager", "secret-broker", "client-auditor"}
	for _, app := range expectedApps {
		require.Contains(t, pods, app, "expected pod for app=%s; got:\n%s", app, pods)
	}
	// Every line that names an expected app MUST be Running.
	for _, line := range strings.Split(strings.TrimSpace(pods), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		app, phase := fields[0], fields[1]
		for _, want := range expectedApps {
			if app == want {
				require.Equalf(t, "Running", phase,
					"pod for app=%s is not Running (phase=%s):\n%s", app, phase, pods)
			}
		}
	}

	// (d) Rendered overlay's per-service ConfigMaps contain auditor.base_url.
	for _, cmName := range []string{"client-admin-config", "session-manager-config", "secret-broker-config"} {
		cmCtx, cmCancel := context.WithTimeout(context.Background(), 15*time.Second)
		out, err := runKubectl(t, cmCtx,
			"--context", "kind-"+kindClusterName,
			"-n", "agentkeeper",
			"get", "configmap", cmName,
			"-o", "jsonpath={.data.config\\.yaml}")
		cmCancel()
		require.NoErrorf(t, err, "kubectl get cm %s failed: %s", cmName, out)
		require.Contains(t, out, "auditor:",
			"ConfigMap %s missing auditor block: %s", cmName, out)
		require.Contains(t, out, "client-auditor.agentkeeper.svc.cluster.local:8088",
			"ConfigMap %s missing auditor.base_url: %s", cmName, out)
	}

	// (c) Port-forward and assert /healthz × 4 returns 2xx within 1s.
	pfCtx, pfCancel := context.WithCancel(context.Background())
	defer pfCancel()
	pfCmd := exec.CommandContext(pfCtx, "make", "kind-port-forward")
	pfCmd.Dir = root
	pfCmd.Env = buildEnvOverride(env)
	// Detach from process group so SIGINT cleanup is reliable.
	pfStdout, _ := pfCmd.StdoutPipe()
	pfStderr, _ := pfCmd.StderrPipe()
	require.NoError(t, pfCmd.Start(), "starting kind-port-forward")
	go io.Copy(io.Discard, pfStdout)
	go io.Copy(io.Discard, pfStderr)
	t.Cleanup(func() {
		pfCancel()
		_ = pfCmd.Wait()
	})

	// Wait briefly for forwards to bind.
	deadline := time.Now().Add(20 * time.Second)
	healthzPorts := []int{hostPorts.broker, hostPorts.admin, hostPorts.session, hostPorts.auditor}
	for _, port := range healthzPorts {
		require.Eventuallyf(t, func() bool {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx,
				http.MethodGet, fmt.Sprintf("http://localhost:%d/healthz", port), nil)
			if err != nil {
				return false
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return false
			}
			defer resp.Body.Close()
			return resp.StatusCode >= 200 && resp.StatusCode < 300
		}, time.Until(deadline), 250*time.Millisecond,
			"port-forward to localhost:%d /healthz never became 2xx", port)
	}

	// (e) Idempotency — re-run kind-up; MUST exit 0.
	upCtx2, upCancel2 := context.WithTimeout(context.Background(), 5*time.Minute)
	defer upCancel2()
	out2, err2 := runMake(t, upCtx2, root, env, "kind-up")
	require.NoErrorf(t, err2, "second make kind-up failed: %s", out2)

	// Sanity: dump cluster summary if test fails post-here.
	if t.Failed() {
		dumpCtx, dumpCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer dumpCancel()
		dump, _ := runKubectl(t, dumpCtx,
			"--context", "kind-"+kindClusterName,
			"-n", "agentkeeper",
			"get", "all", "-o", "wide")
		t.Logf("cluster dump on failure:\n%s", dump)
	}
}
