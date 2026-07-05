//go:build kind

// T019: US3 dashboard NetworkPolicy — egress/ingress allow+deny matrix (SC-004).
package kind

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const dashboardUS3ClusterName = "agentkeeper-test-dashboard-us3"

const calicoVersion = "v3.32.1"

// policyKindClusterConfig returns a Kind spec with the default CNI disabled so
// Calico can enforce NetworkPolicies (kindnetd does not).
func policyKindClusterConfig(t *testing.T) string {
	t.Helper()
	config := `kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
networking:
  disableDefaultCNI: true
  podSubnet: 192.168.0.0/16
nodes:
  - role: control-plane
`
	path := filepath.Join(t.TempDir(), "kind-policy.yaml")
	require.NoError(t, os.WriteFile(path, []byte(config), 0o644))
	return path
}

func installCalicoOnKind(t *testing.T, ctx context.Context, ctxName string) {
	t.Helper()
	for _, url := range []string{
		fmt.Sprintf("https://raw.githubusercontent.com/projectcalico/calico/%s/manifests/v1_crd_projectcalico_org.yaml", calicoVersion),
		fmt.Sprintf("https://raw.githubusercontent.com/projectcalico/calico/%s/manifests/tigera-operator.yaml", calicoVersion),
	} {
		out, err := runKubectl(t, ctx, "--context", ctxName, "create", "-f", url)
		require.NoErrorf(t, err, "calico bootstrap %s failed: %s", url, out)
	}

	customResources := `apiVersion: operator.tigera.io/v1
kind: Installation
metadata:
  name: default
spec:
  calicoNetwork:
    ipPools:
    - blockSize: 26
      cidr: 192.168.0.0/16
      encapsulation: VXLANCrossSubnet
---
apiVersion: operator.tigera.io/v1
kind: APIServer
metadata:
  name: default
spec: {}
`
	crPath := filepath.Join(t.TempDir(), "calico-custom-resources.yaml")
	require.NoError(t, os.WriteFile(crPath, []byte(customResources), 0o644))
	out, err := runKubectl(t, ctx, "--context", ctxName, "create", "-f", crPath)
	require.NoErrorf(t, err, "calico custom resources failed: %s", out)

	require.Eventually(t, func() bool {
		out, err := runKubectl(t, ctx, "--context", ctxName,
			"get", "nodes", "-o", "jsonpath={.items[*].status.conditions[?(@.type=='Ready')].status}",
		)
		return err == nil && strings.Contains(out, "True") && !strings.Contains(out, "False")
	}, 5*time.Minute, 5*time.Second, "nodes must become Ready after Calico install")

	// Node-Ready only means kubelet is up; Felix (calico-node) still needs to
	// finish programming iptables/eBPF rules for policy enforcement to be
	// live. `kubectl rollout status` is itself a bounded polling wait (not a
	// fixed sleep) — waiting for the DaemonSet here, before any workload is
	// scheduled, replaces guesswork with a real readiness signal and reduces
	// probe flakiness in TestDashboardUS3_NetworkPolicyEnforcement and
	// TestE2EUS4_NetworkPolicyMatrix (COMPLETE_REVIEW.md gap b).
	rolloutOut, rolloutErr := runKubectl(t, ctx, "--context", ctxName,
		"-n", "calico-system", "rollout", "status", "daemonset/calico-node",
		"--timeout=180s",
	)
	require.NoErrorf(t, rolloutErr, "calico-node daemonset rollout failed: %s", rolloutOut)
}

// setupDashboardUS3Fixture brings up an isolated Kind cluster with the three
// backend services, secret-broker, and the dashboard base applied (US1 fixture).
func setupDashboardUS3Fixture(t *testing.T) (ctxName, ns string) {
	t.Helper()
	if testing.Short() {
		t.Skip("kind dashboard networkpolicy test is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME":   dashboardUS3ClusterName,
		"KIND_CLUSTER_CONFIG": policyKindClusterConfig(t),
		"KB_NAMESPACE":        "agentkeeper",
		"PROVIDER":            "file",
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

	ctxName = "kind-" + dashboardUS3ClusterName
	preloadProbeBusyboxImage(t, upCtx, dashboardUS3ClusterName)
	installCalicoOnKind(t, upCtx, ctxName)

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
		"dashboard-web:latest", "--name", dashboardUS3ClusterName)
	loadOut, err := loadWeb.CombinedOutput()
	require.NoErrorf(t, err, "kind load dashboard-web failed: %s", loadOut)

	_, err = runMake(t, upCtx, root, env, "kind-deploy-stack")
	require.NoError(t, err, "kind-deploy-stack must succeed")

	_, err = runMake(t, upCtx, root, env, "kind-wait")
	require.NoError(t, err, "kind-wait must succeed")

	ns = "agentkeeper"

	out, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"apply", "-k", root+"/deploy/kustomize/dashboard/base",
	)
	require.NoErrorf(t, err, "kubectl apply dashboard base failed: %s", out)

	for _, deploy := range []string{"deploy/dashboard-web", "deploy/dashboard-api"} {
		out, err := runKubectl(t, upCtx,
			"--context", ctxName,
			"-n", ns,
			"rollout", "status", deploy,
			"--timeout=180s",
		)
		require.NoErrorf(t, err, "rollout status %s failed: %s", deploy, out)
	}

	return ctxName, ns
}

// probeLabelsForApp returns the pod label set a probe pod must carry so
// backend ingress NetworkPolicies admit traffic the same way they would
// from the real workload (FR-008 label-consistency).
func probeLabelsForApp(app string) string {
	switch app {
	case "dashboard-api":
		return "app=dashboard-api,role=dashboard-bff,agentkeeper.io/role=internal-service"
	default:
		return "app=" + app
	}
}

// wgetFromLabeledPod runs a one-off busybox pod with the given app label so
// NetworkPolicy selectors apply, then executes wget against url. Returns the
// combined kubectl output and whether wget exited successfully.
func wgetFromLabeledPod(t *testing.T, ctx context.Context, ctxName, ns, appLabel, url string) (output string, ok bool) {
	t.Helper()
	return wgetFromPodWithLabels(t, ctx, ctxName, ns, appLabel, probeLabelsForApp(appLabel), url)
}

// wgetFromPodWithLabels is the label-parameterized core of wgetFromLabeledPod.
// Exposed separately so callers that need a full, explicit NetworkPolicy
// label set (e.g. us4's us4ProbeLabels, which adds `role=broker-client` /
// `agentkeeper.io/role=internal-service` beyond the bare `app=<name>` that
// probeLabelsForApp's default case produces) can reuse the same probe-pod
// lifecycle instead of duplicating it (COMPLETE_REVIEW.md gap b: probes that
// only carried `app=<name>` were silently missing the extra labels real
// workload pods carry, so NetworkPolicy correctly denied them and the test
// misreported real ingress rules as broken).
func wgetFromPodWithLabels(t *testing.T, ctx context.Context, ctxName, ns, podNameHint, labels, url string) (output string, ok bool) {
	t.Helper()
	podName := fmt.Sprintf("np-probe-%s-%d", strings.ReplaceAll(podNameHint, "-", ""), time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = runKubectl(t, ctx,
			"--context", ctxName,
			"-n", ns,
			"delete", "pod", podName,
			"--ignore-not-found",
			"--wait=false",
		)
	})

	createOut, _ := runKubectl(t, ctx,
		"--context", ctxName,
		"-n", ns,
		"run", podName,
		"--image=busybox:1.36",
		"--restart=Never",
		"--labels="+labels,
		// 10s (not 3s) in-pod timeout — a tight budget can be blown by Calico
		// iptables/eBPF programming latency for a freshly-scheduled probe pod
		// IP alone, independent of policy correctness (COMPLETE_REVIEW.md gap b).
		"--", "wget", "-qO-", "--timeout=10", url,
	)
	output = createOut

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return output, false
		default:
		}

		phaseOut, phaseErr := runKubectl(t, ctx,
			"--context", ctxName,
			"-n", ns,
			"get", "pod", podName,
			"-o", "jsonpath={.status.phase}",
		)
		if phaseErr != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		switch strings.TrimSpace(phaseOut) {
		case "Succeeded":
			logsOut, _ := runKubectl(t, ctx, "--context", ctxName, "-n", ns, "logs", podName)
			return output + "\n" + logsOut, true
		case "Failed":
			logsOut, _ := runKubectl(t, ctx, "--context", ctxName, "-n", ns, "logs", podName)
			return output + "\n" + logsOut, false
		}
		time.Sleep(500 * time.Millisecond)
	}

	return output, false
}

func TestDashboardUS3_NetworkPolicyEnforcement(t *testing.T) {
	ctxName, ns := setupDashboardUS3Fixture(t)
	testCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	t.Run("egress_allow_backends", func(t *testing.T) {
		for _, target := range []struct {
			name string
			url  string
		}{
			{"client-admin", "http://client-admin:8081/healthz"},
			{"session-manager", "http://session-manager:8082/healthz"},
			{"client-auditor", "http://client-auditor:8088/healthz"},
		} {
			t.Run(target.name, func(t *testing.T) {
				out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "dashboard-api", target.url)
				require.True(t, ok, "dashboard-api egress to %s must succeed (FR-006); output:\n%s", target.name, out)
			})
		}
	})

	t.Run("egress_deny_secret_broker", func(t *testing.T) {
		out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "dashboard-api", "http://secret-broker:8080/")
		require.False(t, ok, "dashboard-api egress to secret-broker must be denied (SC-004); output:\n%s", out)
	})

	t.Run("ingress_allow_dashboard_web", func(t *testing.T) {
		out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "dashboard-web", "http://dashboard-api:8084/readyz")
		require.True(t, ok, "dashboard-web ingress to dashboard-api must succeed (FR-007); output:\n%s", out)
	})

	t.Run("ingress_deny_client_admin", func(t *testing.T) {
		out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "client-admin", "http://dashboard-api:8084/readyz")
		require.False(t, ok, "client-admin ingress to dashboard-api must be denied (SC-004); output:\n%s", out)
	})
}
