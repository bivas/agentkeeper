//go:build kind

// T037/T040: US5 operator identity — dev-operator config resolution and
// operator-identity / X-Forwarded-* header preservation through the
// dashboard-web nginx entrypoint to the BFF on the full e2e stack.
package kind

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const e2eUS5ClusterName = "agentkeeper-test-e2e-us5"

const (
	e2eUS5DashboardPort = 39090

	// Values wired by deploy/kustomize/e2e/file/configs/dashboard-api-config.yaml
	// (operator.dev.* merge, T017/T038).
	e2eUS5DevOperatorName  = "Dev Operator"
	e2eUS5DevOperatorEmail = "dev@agentkeeper.local"
)

// TestE2EUS5_OperatorIdentity asserts SC-007 on the running file-default stack:
// the BFF resolves the configured dev-operator fallback when no identity
// headers are present; upstream operator-identity and X-Forwarded-* headers
// set at the dashboard-web entrypoint survive the nginx proxy hop and reach
// the BFF unchanged (FR-010/FR-011).
func TestE2EUS5_OperatorIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e US5 operator identity is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make", "curl"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME":  e2eUS5ClusterName,
		"KB_NAMESPACE":       "agentkeeper",
		"PROVIDER":           "file",
		"E2E_PORT_DASHBOARD": fmt.Sprintf("%d", e2eUS5DashboardPort),
		"KIND_PORT_BROKER":   "39080",
		"KIND_PORT_ADMIN":    "39081",
		"KIND_PORT_SESSION":  "39082",
		"KIND_PORT_AUDITOR":  "39088",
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

	ctxName := "kind-" + e2eUS5ClusterName
	ns := "agentkeeper"

	startServicePortForward(t, ctxName, ns, "dashboard-web", e2eUS5DashboardPort, 8080)
	startServicePortForward(t, ctxName, ns, "dashboard-api", e2eUS5DashboardPort+4, 8084)

	webBase := fmt.Sprintf("http://localhost:%d", e2eUS5DashboardPort)
	apiBase := fmt.Sprintf("http://localhost:%d", e2eUS5DashboardPort+4)
	meViaWeb := webBase + "/api/me"
	meDirect := apiBase + "/api/me"

	t.Run("dev_operator_fallback", func(t *testing.T) {
		body := getMEIdentityLess(t, meViaWeb)
		require.Equal(t, e2eUS5DevOperatorName, body["name"],
			"BFF must resolve dev-operator name from operator.dev.* config (FR-010)")
		require.Equal(t, e2eUS5DevOperatorEmail, body["email"],
			"BFF must resolve dev-operator email from operator.dev.* config (FR-010)")

		// Identity-less direct BFF call must match — confirms config merge, not nginx.
		direct := getMEIdentityLess(t, meDirect)
		require.Equal(t, body, direct,
			"dev-operator identity must match direct dashboard-api /api/me")
	})

	t.Run("operator_headers_preserved_through_nginx", func(t *testing.T) {
		const (
			upstreamName  = "us5-upstream-operator"
			upstreamEmail = "us5-upstream@agentkeeper.local"
			forwardedFor  = "203.0.113.42"
		)

		proxied := getMEWithForwardedAndOperatorHeaders(t, meViaWeb,
			forwardedFor, upstreamName, upstreamEmail)
		require.Equal(t, upstreamName, proxied["name"],
			"operator name header must survive dashboard-web nginx proxy (FR-011)")
		require.Equal(t, upstreamEmail, proxied["email"],
			"operator email header must survive dashboard-web nginx proxy (FR-011)")

		direct := getMEWithForwardedAndOperatorHeaders(t, meDirect,
			forwardedFor, upstreamName, upstreamEmail)
		require.Equal(t, proxied, direct,
			"/api/me through dashboard-web must match direct dashboard-api /api/me when upstream headers are set")
	})
}

func getMEIdentityLess(t *testing.T, url string) map[string]string {
	t.Helper()
	var body map[string]string
	require.Eventually(t, func() bool {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			return false
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			io.Copy(io.Discard, resp.Body)
			return false
		}
		return json.NewDecoder(resp.Body).Decode(&body) == nil
	}, 30*time.Second, 250*time.Millisecond,
		"GET %s without identity headers never returned 200", url)
	return body
}

func getMEWithForwardedAndOperatorHeaders(t *testing.T, url, forwardedFor, name, email string) map[string]string {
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
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", "dashboard.example.com")
		req.Header.Set("X-Forwarded-Uri", "/api/me")
		req.Header.Set("X-Agentkeeper-Operator-Name", name)
		req.Header.Set("X-Agentkeeper-Operator-Email", email)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			io.Copy(io.Discard, resp.Body)
			return false
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return false
		}
		return body["name"] == name && body["email"] == email
	}, 30*time.Second, 250*time.Millisecond,
		"GET %s with upstream operator + X-Forwarded-* headers never returned expected identity", url)
	return body
}
