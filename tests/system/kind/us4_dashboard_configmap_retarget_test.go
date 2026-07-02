//go:build kind

// T022: US4 dashboard ConfigMap retarget — change without image rebuild (SC-005).
package kind

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const dashboardUS4ClusterName = "agentkeeper-test-dashboard-us4"

const (
	dashboardUS4APIHostPort = 29084
)

const (
	us4RetargetNameHeader  = "X-Test-US4-Retarget-Name"
	us4RetargetEmailHeader = "X-Test-US4-Retarget-Email"
)

// setupDashboardUS4Fixture brings up an isolated Kind cluster with the three
// backend services and the dashboard base applied (US1 fixture).
func setupDashboardUS4Fixture(t *testing.T) (ctxName, ns string) {
	t.Helper()
	if testing.Short() {
		t.Skip("kind dashboard configmap retarget test is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME": dashboardUS4ClusterName,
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
		"dashboard-web:latest", "--name", dashboardUS4ClusterName)
	loadOut, err := loadWeb.CombinedOutput()
	require.NoErrorf(t, err, "kind load dashboard-web failed: %s", loadOut)

	_, err = runMake(t, upCtx, root, env, "kind-deploy-stack")
	require.NoError(t, err, "kind-deploy-stack must succeed")

	_, err = runMake(t, upCtx, root, env, "kind-wait")
	require.NoError(t, err, "kind-wait must succeed")

	ctxName = "kind-" + dashboardUS4ClusterName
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

func startAPIPortForwardUS4(t *testing.T, ctxName, ns string) {
	t.Helper()
	pfCtx, pfCancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(pfCtx, "kubectl",
		"--context", ctxName,
		"-n", ns,
		"port-forward", "svc/dashboard-api",
		fmt.Sprintf("%d:%d", dashboardUS4APIHostPort, 8084),
	)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	require.NoError(t, cmd.Start(), "starting port-forward to svc/dashboard-api")
	go io.Copy(io.Discard, stdout)
	go io.Copy(io.Discard, stderr)
	t.Cleanup(func() {
		pfCancel()
		_ = cmd.Wait()
	})
}

func getMEWithHeaders(t *testing.T, url, nameHeader, emailHeader, name, email string) (map[string]string, int) {
	t.Helper()
	var body map[string]string
	var status int
	ok := false
	for start := time.Now(); time.Since(start) < 30*time.Second; time.Sleep(250 * time.Millisecond) {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set(nameHeader, name)
		req.Header.Set(emailHeader, email)

		resp, err := http.DefaultClient.Do(req)
		cancel()
		if err != nil {
			continue
		}
		status = resp.StatusCode
		if resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&body); err == nil {
				ok = true
			}
		}
		resp.Body.Close()
		if ok {
			break
		}
	}
	require.True(t, ok, "GET %s with %s/%s never returned 200", url, nameHeader, emailHeader)
	return body, status
}

func TestDashboardUS4_RetargetWithoutRebuild(t *testing.T) {
	ctxName, ns := setupDashboardUS4Fixture(t)

	testCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	imageBefore, err := runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"get", "deploy", "dashboard-api",
		"-o", "jsonpath={.spec.template.spec.containers[0].image}",
	)
	require.NoError(t, err)
	imageBefore = strings.TrimSpace(imageBefore)
	require.NotEmpty(t, imageBefore)

	cmYAML, err := runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"get", "configmap", "dashboard-api-config",
		"-o", "jsonpath={.data.config\\.yaml}",
	)
	require.NoError(t, err)

	const oldNameHeader = "name_header: X-Agentkeeper-Operator-Name"
	patched := strings.Replace(cmYAML, oldNameHeader, "name_header: "+us4RetargetNameHeader, 1)
	const oldEmailHeader = "email_header: X-Agentkeeper-Operator-Email"
	patched = strings.Replace(patched, oldEmailHeader, "email_header: "+us4RetargetEmailHeader, 1)
	require.NotEqual(t, cmYAML, patched, "patch must modify operator identity header names")

	patchPayload := fmt.Sprintf(`{"data":{"config.yaml":%s}}`, strconv.Quote(patched))
	out, err := runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"patch", "configmap", "dashboard-api-config",
		"--type", "merge",
		"-p", patchPayload,
	)
	require.NoErrorf(t, err, "kubectl patch configmap failed: %s", out)

	out, err = runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"rollout", "restart", "deploy/dashboard-api",
	)
	require.NoErrorf(t, err, "rollout restart failed: %s", out)

	out, err = runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"rollout", "status", "deploy/dashboard-api",
		"--timeout=180s",
	)
	require.NoErrorf(t, err, "rollout status failed: %s", out)

	imageAfter, err := runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"get", "deploy", "dashboard-api",
		"-o", "jsonpath={.spec.template.spec.containers[0].image}",
	)
	require.NoError(t, err)
	require.Equal(t, imageBefore, strings.TrimSpace(imageAfter),
		"ConfigMap retarget must not change the container image (SC-005)")

	mounted, err := runKubectl(t, testCtx,
		"--context", ctxName, "-n", ns,
		"exec", "deploy/dashboard-api", "--",
		"cat", "/etc/agentkeeper/config.yaml",
	)
	require.NoErrorf(t, err, "reading mounted config failed: %s", mounted)
	require.Contains(t, mounted, us4RetargetNameHeader,
		"mounted config must reflect patched operator.name_header")
	require.Contains(t, mounted, us4RetargetEmailHeader,
		"mounted config must reflect patched operator.email_header")

	startAPIPortForwardUS4(t, ctxName, ns)
	apiBase := fmt.Sprintf("http://localhost:%d", dashboardUS4APIHostPort)
	meURL := apiBase + "/api/me"

	const (
		operatorName  = "retarget-user"
		operatorEmail = "retarget@example.com"
	)
	body, _ := getMEWithHeaders(t, meURL, us4RetargetNameHeader, us4RetargetEmailHeader,
		operatorName, operatorEmail)
	require.Equal(t, operatorName, body["name"],
		"BFF must resolve identity using retargeted name_header (FR-009)")
	require.Equal(t, operatorEmail, body["email"],
		"BFF must resolve identity using retargeted email_header (FR-009)")
}
