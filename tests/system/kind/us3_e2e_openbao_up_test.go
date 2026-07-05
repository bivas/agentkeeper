//go:build kind

// T021: US3 OpenBao opt-in e2e bring-up — make e2e-up PROVIDER=openbao exits 0,
// job/openbao-init reaches Complete, the secret-broker uses its OpenBao overlay
// config, and make e2e-smoke (reused unchanged from US2) passes against the
// OpenBao-backed stack (FR-006/FR-007/FR-015/SC-004).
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

const e2eUS3ClusterName = "agentkeeper-test-e2e-us3"

const (
	e2eUS3DashboardPort = 39090
	e2eUS3BrokerPort    = 39080
	e2eUS3AdminPort     = 39081
	e2eUS3SessionPort   = 39082
	e2eUS3AuditorPort   = 39088

	e2eUS3OperatorName  = "US3 OpenBao Smoke Operator"
	e2eUS3OperatorEmail = "us3-openbao-smoke@agentkeeper.local"
)

// TestE2EUS3_OpenBaoBringUpAndSmoke brings up the OpenBao variant via
// make e2e-up PROVIDER=openbao, asserts openbao-init completion and broker
// OpenBao configuration, then runs the unchanged make e2e-smoke round trip.
func TestE2EUS3_OpenBaoBringUpAndSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e US3 openbao bring-up is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make", "curl", "jq"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME":      e2eUS3ClusterName,
		"KB_NAMESPACE":           "agentkeeper",
		"PROVIDER":               "openbao",
		"E2E_PORT_DASHBOARD":     fmt.Sprintf("%d", e2eUS3DashboardPort),
		"KIND_PORT_BROKER":       fmt.Sprintf("%d", e2eUS3BrokerPort),
		"KIND_PORT_ADMIN":        fmt.Sprintf("%d", e2eUS3AdminPort),
		"KIND_PORT_SESSION":      fmt.Sprintf("%d", e2eUS3SessionPort),
		"KIND_PORT_AUDITOR":      fmt.Sprintf("%d", e2eUS3AuditorPort),
		"E2E_DEV_OPERATOR_NAME":  e2eUS3OperatorName,
		"E2E_DEV_OPERATOR_EMAIL": e2eUS3OperatorEmail,
	}

	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "e2e-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "e2e-down")
	})

	upCtx, upCancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "e2e-up")
	require.NoErrorf(t, upErr, "make e2e-up PROVIDER=openbao failed: %s", upOut)
	require.Contains(t, upOut, "e2e-up", "expected e2e-up progress lines")

	ctxName := "kind-" + e2eUS3ClusterName
	ns := "agentkeeper"

	initOut, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"-n", ns,
		"get", "job", "openbao-init",
		"-o", "jsonpath={.status.succeeded}",
	)
	require.NoErrorf(t, err, "kubectl get job openbao-init failed: %s", initOut)
	require.Equal(t, "1", strings.TrimSpace(initOut),
		"job/openbao-init succeeded want 1 got %q", initOut)

	brokerCfg, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"-n", ns,
		"get", "configmap", "secret-broker-config",
		"-o", "jsonpath={.data.config\\.yaml}",
	)
	require.NoErrorf(t, err, "kubectl get secret-broker-config failed: %s", brokerCfg)
	require.Contains(t, brokerCfg, `type: "openbao"`,
		"broker must use OpenBao provider on the openbao variant")
	require.Contains(t, brokerCfg, `address: "https://openbao:8200"`,
		"broker OpenBao address must target the in-cluster server")
	require.NotContains(t, brokerCfg, `type: "file"`,
		"file provider config must not leak into the openbao variant")

	openbaoOut, err := runKubectl(t, upCtx,
		"--context", ctxName,
		"-n", ns,
		"get", "statefulset", "openbao",
		"-o", "jsonpath={.status.readyReplicas}",
	)
	require.NoErrorf(t, err, "kubectl get statefulset openbao failed: %s", openbaoOut)
	require.Equal(t, "1", strings.TrimSpace(openbaoOut),
		"statefulset/openbao readyReplicas want 1 got %q", openbaoOut)

	for _, cert := range []string{
		"broker-jwt-signing-key", "broker-openbao-client", "openbao-server",
	} {
		certOut, certErr := runKubectl(t, upCtx,
			"--context", ctxName,
			"-n", ns,
			"get", "certificate", cert,
			"-o", "jsonpath={.status.conditions[?(@.type=='Ready')].status}",
		)
		require.NoErrorf(t, certErr, "kubectl get certificate %s failed: %s", cert, certOut)
		require.Equal(t, "True", strings.TrimSpace(certOut),
			"certificate/%s Ready want True got %q", cert, certOut)
	}

	smokeCtx, smokeCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer smokeCancel()
	smokeOut, smokeErr := runMake(t, smokeCtx, root, env, "e2e-smoke")
	require.NoErrorf(t, smokeErr, "make e2e-smoke against openbao stack failed: %s", smokeOut)
	require.Contains(t, smokeOut, "e2e-smoke", "expected e2e-smoke progress lines")

	pfCtx, pfCancel := context.WithCancel(context.Background())
	pfCmd := exec.CommandContext(pfCtx, "kubectl",
		"--context", ctxName,
		"-n", ns,
		"port-forward", "svc/dashboard-web",
		fmt.Sprintf("%d:8080", e2eUS3DashboardPort),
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

	dashboardURL := fmt.Sprintf("http://localhost:%d/", e2eUS3DashboardPort)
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
