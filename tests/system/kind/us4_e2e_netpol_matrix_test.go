//go:build kind

// T033: US4 composed NetworkPolicy matrix — required paths REACHABLE and a
// representative disallowed path BLOCKED on both e2e variants (data-model E6).
package kind

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const e2eUS4ClusterName = "agentkeeper-test-e2e-us4"

type e2eNetpolVariant struct {
	name     string
	provider string
}

var e2eUS4Variants = []e2eNetpolVariant{
	{name: "file", provider: "file"},
	{name: "openbao", provider: "openbao"},
}

// us4ProbeLabels returns pod labels a probe must carry so composed
// NetworkPolicy selectors admit traffic the same way the real workload would.
func us4ProbeLabels(app string) string {
	switch app {
	case "dashboard-api":
		return probeLabelsForApp(app)
	case "client-admin", "session-manager":
		return fmt.Sprintf("app=%s,role=broker-client,agentkeeper.io/role=internal-service", app)
	case "secret-broker":
		return "app=secret-broker,role=broker-client,agentkeeper.io/role=internal-service"
	case "client-auditor":
		return "app=client-auditor,agentkeeper.io/role=internal-service"
	default:
		return "app=" + app
	}
}

// ncFromLabeledPod runs a one-off busybox pod with the given labels and
// attempts a TCP connect with nc. Returns combined output and whether the
// connect succeeded.
func ncFromLabeledPod(t *testing.T, ctx context.Context, ctxName, ns, appLabel, host string, port int) (output string, ok bool) {
	t.Helper()
	podName := fmt.Sprintf("np-nc-%s-%d", strings.ReplaceAll(appLabel, "-", ""), time.Now().UnixNano())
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
		"--labels="+us4ProbeLabels(appLabel),
		"--", "nc", "-zvw3", host, fmt.Sprintf("%d", port),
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

func setupE2EUS4PolicyCluster(t *testing.T, provider string) (ctxName, ns string) {
	t.Helper()
	if testing.Short() {
		t.Skip("e2e US4 netpol matrix is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	policyConfig := policyKindClusterConfig(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME":   e2eUS4ClusterName,
		"KIND_CLUSTER_CONFIG": policyConfig,
		"KB_NAMESPACE":        "agentkeeper",
		"PROVIDER":            provider,
	}

	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "e2e-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "e2e-down")
	})

	upCtx, upCancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer upCancel()

	_, err := runMake(t, upCtx, root, env, "kind-create")
	require.NoError(t, err, "kind-create must succeed")

	ctxName = "kind-" + e2eUS4ClusterName
	installCalicoOnKind(t, upCtx, ctxName)

	upOut, upErr := runMake(t, upCtx, root, env, "e2e-up")
	require.NoErrorf(t, upErr, "make e2e-up PROVIDER=%s failed: %s", provider, upOut)

	return ctxName, "agentkeeper"
}

func assertUS4RequiredPaths(t *testing.T, testCtx context.Context, ctxName, ns, variant string) {
	t.Helper()

	t.Run("dashboard_api_egress", func(t *testing.T) {
		for _, target := range []struct {
			name string
			url  string
		}{
			{"client-admin", "http://client-admin:8081/healthz"},
			{"client-auditor", "http://client-auditor:8088/healthz"},
			{"session-manager", "http://session-manager:8082/healthz"},
		} {
			t.Run(target.name, func(t *testing.T) {
				out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "dashboard-api", target.url)
				require.True(t, ok,
					"[%s] dashboard-api → %s must be REACHABLE (E6); output:\n%s",
					variant, target.name, out)
			})
		}
	})

	t.Run("broker_clients_to_secret_broker", func(t *testing.T) {
		for _, client := range []string{"client-admin", "session-manager"} {
			t.Run(client, func(t *testing.T) {
				out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, client,
					"http://secret-broker:8080/healthz")
				require.True(t, ok,
					"[%s] %s → secret-broker:8080 must be REACHABLE (E6); output:\n%s",
					variant, client, out)
			})
		}
	})

	t.Run("internal_service_to_client_auditor", func(t *testing.T) {
		out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "client-admin",
			"http://client-auditor:8088/healthz")
		require.True(t, ok,
			"[%s] internal-service → client-auditor:8088 must be REACHABLE (E6); output:\n%s",
			variant, out)
	})

	if variant == "openbao" {
		t.Run("broker_to_openbao", func(t *testing.T) {
			out, ok := ncFromLabeledPod(t, testCtx, ctxName, ns, "secret-broker", "openbao", 8200)
			require.True(t, ok,
				"[%s] secret-broker → openbao:8200 must be REACHABLE (E6); output:\n%s",
				variant, out)
		})
	}
}

func assertUS4DeniedPath(t *testing.T, testCtx context.Context, ctxName, ns, variant string) {
	t.Helper()
	out, ok := wgetFromLabeledPod(t, testCtx, ctxName, ns, "client-auditor",
		"http://secret-broker:8080/healthz")
	require.False(t, ok,
		"[%s] client-auditor → secret-broker:8080 must be BLOCKED (E6); output:\n%s",
		variant, out)
}

// TestE2EUS4_NetworkPolicyMatrix exercises data-model E6 on a policy-enforcing
// CNI (Calico) for both e2e aggregation variants.
func TestE2EUS4_NetworkPolicyMatrix(t *testing.T) {
	for _, variant := range e2eUS4Variants {
		t.Run(variant.name, func(t *testing.T) {
			ctxName, ns := setupE2EUS4PolicyCluster(t, variant.provider)
			testCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()

			assertUS4RequiredPaths(t, testCtx, ctxName, ns, variant.name)
			assertUS4DeniedPath(t, testCtx, ctxName, ns, variant.name)
		})
	}
}
