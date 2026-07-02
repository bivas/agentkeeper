//go:build kind

// T016: US2 dashboard entrypoint — SPA served, /api/* proxied, headers preserved.
package kind

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const dashboardUS2ClusterName = "agentkeeper-test-dashboard-us2"

const (
	dashboardUS2WebHostPort = 28080
	dashboardUS2APIHostPort = 28084
)

// setupDashboardUS2Fixture brings up an isolated Kind cluster with the three
// backend services and the dashboard base applied (US1 fixture). Returns the
// kubectl context name and namespace for follow-on HTTP assertions.
func setupDashboardUS2Fixture(t *testing.T) (ctxName, ns string) {
	t.Helper()
	if testing.Short() {
		t.Skip("kind dashboard entrypoint test is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make", "curl"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME": dashboardUS2ClusterName,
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
		"dashboard-web:latest", "--name", dashboardUS2ClusterName)
	loadOut, err := loadWeb.CombinedOutput()
	require.NoErrorf(t, err, "kind load dashboard-web failed: %s", loadOut)

	_, err = runMake(t, upCtx, root, env, "kind-deploy-stack")
	require.NoError(t, err, "kind-deploy-stack must succeed")

	_, err = runMake(t, upCtx, root, env, "kind-wait")
	require.NoError(t, err, "kind-wait must succeed")

	ctxName = "kind-" + dashboardUS2ClusterName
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

func startServicePortForward(t *testing.T, ctxName, ns, service string, localPort, remotePort int) {
	t.Helper()
	pfCtx, pfCancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(pfCtx, "kubectl",
		"--context", ctxName,
		"-n", ns,
		"port-forward", "svc/"+service,
		fmt.Sprintf("%d:%d", localPort, remotePort),
	)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	require.NoError(t, cmd.Start(), "starting port-forward to svc/%s", service)
	go io.Copy(io.Discard, stdout)
	go io.Copy(io.Discard, stderr)
	t.Cleanup(func() {
		pfCancel()
		_ = cmd.Wait()
	})
}

func getMEWithOperator(t *testing.T, url, name, email string) map[string]string {
	t.Helper()
	var body map[string]string
	require.Eventually(t, func() bool {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		req.Header.Set("X-Agentkeeper-Operator-Name", name)
		req.Header.Set("X-Agentkeeper-Operator-Email", email)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return false
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return false
		}
		return body["name"] == name && body["email"] == email
	}, 30*time.Second, 250*time.Millisecond, "GET %s never returned expected /api/me identity", url)
	return body
}

func waitForHTTP2xx(t *testing.T, url string, timeout time.Duration) *http.Response {
	t.Helper()
	var resp *http.Response
	require.Eventually(t, func() bool {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		if r.StatusCode < 200 || r.StatusCode >= 300 {
			r.Body.Close()
			return false
		}
		resp = r
		return true
	}, timeout, 250*time.Millisecond, "GET %s never returned 2xx", url)
	return resp
}

func TestDashboardUS2_SPAServedAndProxied(t *testing.T) {
	ctxName, ns := setupDashboardUS2Fixture(t)

	startServicePortForward(t, ctxName, ns, "dashboard-web", dashboardUS2WebHostPort, 8080)
	startServicePortForward(t, ctxName, ns, "dashboard-api", dashboardUS2APIHostPort, 8084)

	webBase := fmt.Sprintf("http://localhost:%d", dashboardUS2WebHostPort)
	apiBase := fmt.Sprintf("http://localhost:%d", dashboardUS2APIHostPort)

	rootResp := waitForHTTP2xx(t, webBase+"/", 30*time.Second)
	defer rootResp.Body.Close()
	rootBody, err := io.ReadAll(rootResp.Body)
	require.NoError(t, err)
	rootHTML := strings.ToLower(string(rootBody))
	require.True(t,
		strings.Contains(rootHTML, "<html") || strings.Contains(rootHTML, "<!doctype html"),
		"SPA root must return HTML; got: %.200s", rootBody)

	// nginx preserves the /api/ prefix (022-bff-meta-identity); verify an
	// /api/* route is reverse-proxied by comparing proxied vs direct BFF calls.
	const (
		proxyCheckName  = "proxy-check"
		proxyCheckEmail = "proxy-check@example.com"
	)
	meURL := apiBase + "/api/me"
	directMe := getMEWithOperator(t, meURL, proxyCheckName, proxyCheckEmail)

	proxiedMeURL := webBase + "/api/me"
	proxiedMe := getMEWithOperator(t, proxiedMeURL, proxyCheckName, proxyCheckEmail)

	require.Equal(t, directMe, proxiedMe,
		"/api/me through dashboard-web must match direct dashboard-api /api/me (FR-004)")
}

func TestDashboardUS2_ForwardedHeadersPreserved(t *testing.T) {
	ctxName, ns := setupDashboardUS2Fixture(t)

	startServicePortForward(t, ctxName, ns, "dashboard-web", dashboardUS2WebHostPort, 8080)

	webBase := fmt.Sprintf("http://localhost:%d", dashboardUS2WebHostPort)
	meURL := webBase + "/api/me"

	const (
		operatorName  = "alice"
		operatorEmail = "alice@example.com"
		forwardedFor  = "203.0.113.9"
	)

	body := getMEWithOperatorHeaders(t, meURL, forwardedFor, operatorName, operatorEmail)
	require.Equal(t, operatorName, body["name"],
		"BFF must resolve operator name from forwarded header (FR-005)")
	require.Equal(t, operatorEmail, body["email"],
		"BFF must resolve operator email from forwarded header (FR-005)")
}

func getMEWithOperatorHeaders(t *testing.T, url, forwardedFor, name, email string) map[string]string {
	t.Helper()
	var body map[string]string
	require.Eventually(t, func() bool {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		req.Header.Set("X-Forwarded-For", forwardedFor)
		req.Header.Set("X-Agentkeeper-Operator-Name", name)
		req.Header.Set("X-Agentkeeper-Operator-Email", email)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return false
		}
		return json.NewDecoder(resp.Body).Decode(&body) == nil
	}, 30*time.Second, 250*time.Millisecond, "GET %s through nginx never returned 200", url)
	return body
}
