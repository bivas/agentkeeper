//go:build kind

// T014: US1 dashboard readiness — both dashboard containers reach Ready
// when the three backend bases are present in the namespace.
package kind

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const dashboardUS1ClusterName = "agentkeeper-test-dashboard-us1"

// TestDashboardUS1_BothContainersReachReady brings up an isolated Kind
// cluster with the three backend services (via the dev/kind aggregation
// that composes client-admin, session-manager, and client-auditor bases
// plus their postgres/db-secret prerequisites), applies the dashboard
// base, and asserts both dashboard Deployments report readyReplicas=1.
func TestDashboardUS1_BothContainersReachReady(t *testing.T) {
	if testing.Short() {
		t.Skip("kind dashboard readiness test is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME": dashboardUS1ClusterName,
		"KB_NAMESPACE":      "agentkeeper",
		"PROVIDER":          "file",
	}

	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "kind-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	upCtx, upCancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer upCancel()

	_, err := runMake(t, upCtx, root, env, "kind-create")
	require.NoError(t, err, "kind-create must succeed")

	_, err = runMake(t, upCtx, root, env, "kind-build")
	require.NoError(t, err, "kind-build must succeed")

	webBuild := exec.CommandContext(upCtx, "docker", "build",
		"-t", "dashboard-web:latest",
		"-f", "web/dashboard/Dockerfile",
		"web/dashboard",
	)
	webBuild.Dir = root
	webOut, err := webBuild.CombinedOutput()
	require.NoErrorf(t, err, "docker build dashboard-web failed: %s", webOut)

	_, err = runMake(t, upCtx, root, env, "kind-load")
	require.NoError(t, err, "kind-load must succeed")

	loadWeb := exec.CommandContext(upCtx, "kind", "load", "docker-image",
		"dashboard-web:latest", "--name", dashboardUS1ClusterName)
	loadOut, err := loadWeb.CombinedOutput()
	require.NoErrorf(t, err, "kind load dashboard-web failed: %s", loadOut)

	// Apply the three backend bases (client-admin, session-manager,
	// client-auditor) with their integration prerequisites via the
	// established dev/kind aggregation overlay.
	_, err = runMake(t, upCtx, root, env, "kind-deploy-stack")
	require.NoError(t, err, "kind-deploy-stack must succeed")

	_, err = runMake(t, upCtx, root, env, "kind-wait")
	require.NoError(t, err, "kind-wait must succeed")

	ctx := "kind-" + dashboardUS1ClusterName
	ns := "agentkeeper"

	out, err := runKubectl(t, upCtx,
		"--context", ctx,
		"apply", "-k", root+"/deploy/kustomize/dashboard/base",
	)
	require.NoErrorf(t, err, "kubectl apply dashboard base failed: %s", out)

	waitRollout := func(resource string) {
		t.Helper()
		out, err := runKubectl(t, upCtx,
			"--context", ctx,
			"-n", ns,
			"rollout", "status", resource,
			"--timeout=180s",
		)
		require.NoErrorf(t, err, "rollout status %s failed: %s", resource, out)
	}

	waitRollout("deploy/dashboard-web")
	waitRollout("deploy/dashboard-api")

	for _, deploy := range []string{"dashboard-web", "dashboard-api"} {
		out, err := runKubectl(t, upCtx,
			"--context", ctx,
			"-n", ns,
			"get", "deploy", deploy,
			"-o", "jsonpath={.status.readyReplicas}",
		)
		require.NoErrorf(t, err, "kubectl get deploy %s failed: %s", deploy, out)
		require.Equal(t, "1", strings.TrimSpace(out),
			"deploy/%s readyReplicas want 1 got %q", deploy, out)
	}

	if t.Failed() {
		dump, _ := runKubectl(t, upCtx,
			"--context", ctx,
			"-n", ns,
			"get", "pods", "-o", "wide")
		t.Logf("pods on failure:\n%s", dump)
	}
}
