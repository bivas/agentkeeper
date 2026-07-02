//go:build kind

// T009: US1 file-default e2e bring-up — full stack via make e2e-up.
package kind

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const e2eUS1ClusterName = "agentkeeper-test-e2e-us1"

const e2eUS1DashboardPort = 19090

// TestE2EUS1_FileDefaultBringUp asserts the 030 file-default aggregation
// contract: make e2e-up exits 0, every workload reaches Ready at a single
// replica, the dashboard responds through its entrypoint, and no OpenBao
// workload or cert-manager CRD is present.
func TestE2EUS1_FileDefaultBringUp(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e US1 bring-up is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make", "curl"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME":  e2eUS1ClusterName,
		"KB_NAMESPACE":       "agentkeeper",
		"PROVIDER":           "file",
		"E2E_PORT_DASHBOARD": fmt.Sprintf("%d", e2eUS1DashboardPort),
		"KIND_PORT_BROKER":   "19080",
		"KIND_PORT_ADMIN":    "19081",
		"KIND_PORT_SESSION":  "19082",
		"KIND_PORT_AUDITOR":  "19088",
	}

	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "e2e-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "e2e-down")
	})

	upCtx, upCancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "e2e-up")
	require.NoErrorf(t, upErr, "make e2e-up failed: %s", upOut)
	require.Contains(t, upOut, "e2e-up", "expected e2e-up progress lines")

	ctxName := "kind-" + e2eUS1ClusterName
	ns := "agentkeeper"

	for _, deploy := range []string{
		"client-admin", "session-manager", "secret-broker", "client-auditor",
		"dashboard-api", "dashboard-web",
	} {
		out, err := runKubectl(t, upCtx,
			"--context", ctxName,
			"-n", ns,
			"get", "deploy", deploy,
			"-o", "jsonpath={.status.readyReplicas}",
		)
		require.NoErrorf(t, err, "kubectl get deploy %s failed: %s", deploy, out)
		require.Equal(t, "1", strings.TrimSpace(out),
			"deploy/%s readyReplicas want 1 got %q", deploy, out)
	}

	stsOut, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"-n", ns,
		"get", "statefulset", "postgres",
		"-o", "jsonpath={.status.readyReplicas}",
	)
	require.NoErrorf(t, err, "kubectl get statefulset postgres failed: %s", stsOut)
	require.Equal(t, "1", strings.TrimSpace(stsOut),
		"statefulset/postgres readyReplicas want 1 got %q", stsOut)

	jobOut, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"-n", ns,
		"get", "job", "secret-seeder",
		"-o", "jsonpath={.status.succeeded}",
	)
	require.NoErrorf(t, err, "kubectl get job secret-seeder failed: %s", jobOut)
	require.Equal(t, "1", strings.TrimSpace(jobOut),
		"job/secret-seeder succeeded want 1 got %q", jobOut)

	openbaoOut, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"-n", ns,
		"get", "pods", "-l", "app=openbao", "--no-headers",
	)
	require.NoError(t, err)
	require.True(t,
		strings.TrimSpace(openbaoOut) == "" || strings.Contains(openbaoOut, "No resources found"),
		"expected no app=openbao pods; got: %s", openbaoOut)

	crdOut, err := runKubectl(t, upCtx, "get", "crd")
	require.NoError(t, err)
	require.NotContains(t, crdOut, "cert-manager.io",
		"cert-manager CRDs must not exist on the file-default path")

	pfCtx, pfCancel := context.WithCancel(context.Background())
	pfCmd := exec.CommandContext(pfCtx, "kubectl",
		"--context", ctxName,
		"-n", ns,
		"port-forward", "svc/dashboard-web",
		fmt.Sprintf("%d:8080", e2eUS1DashboardPort),
	)
	pfStdout, _ := pfCmd.StdoutPipe()
	pfStderr, _ := pfCmd.StderrPipe()
	require.NoError(t, pfCmd.Start(), "starting port-forward to svc/dashboard-web")
	go io.Copy(io.Discard, pfStdout)
	go io.Copy(io.Discard, pfStderr)
	t.Cleanup(func() {
		pfCancel()
		_ = pfCmd.Wait()
	})

	dashboardURL := fmt.Sprintf("http://localhost:%d/", e2eUS1DashboardPort)
	require.Eventually(t, func() bool {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, dashboardURL, nil)
		if err != nil {
			return false
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode >= 200 && resp.StatusCode < 400
	}, 30*time.Second, 250*time.Millisecond,
		"dashboard entrypoint %s never returned 2xx/3xx", dashboardURL)

	if t.Failed() {
		dump, _ := runKubectl(t, upCtx,
			"--context", ctxName,
			"-n", ns,
			"get", "all", "-o", "wide")
		t.Logf("cluster dump on failure:\n%s", dump)
	}
}
