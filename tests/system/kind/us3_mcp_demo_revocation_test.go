//go:build kind

// T027: US3 MCP demo revocation enforcement system test (033-mcp-secrets-demo).
//
// Asserts that after a successful payments/db-password read, revoking the
// payments-agent API key and retrying the identical MCP call on the SAME session
// fails with identity_invalid within MCP_DEMO_REVOKE_WAIT_S (~5s revalidation
// window); and the production dev/kind base overlay still renders
// identity.revalidation_interval: "60s" (FR-012/SC-007 non-leakage).
//
// Preconditions:
//   - The agentkeeper kind cluster exists with the e2e/mcp-demo overlay applied.
//   - MCP_DEMO_SKIP_BRINGUP=1 avoids a full rebuild; the script starts its own
//     port-forwards on non-default ports to avoid colliding with TestMain's bg
//     forwards on 8080/8081/8082/8088.
package kind

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	reRevokeKey204 = regexp.MustCompile(`mcp-demo: ✓ revoke-key \(204\)`)
	reAwaitBlocked = regexp.MustCompile(
		`mcp-demo: ✓ await-blocked \(identity_invalid — expected, ~[0-9]+s\)`,
	)
	reMcpClosePayments = regexp.MustCompile(`mcp-demo: ✓ mcp-close-payments \(session closed\)`)
)

var us3MCPDemoStepBoundaries = []string{
	"mcp-demo: ✓ preflight",
	"mcp-demo: ✓ bring-up",
	"mcp-demo: ✓ verify-seeds",
	"mcp-demo: ✓ onboard-payments",
	"mcp-demo: ✓ onboard-reporting",
	"mcp-demo: ✓ mcp-open-payments",
	"mcp-demo: ✓ read-db-password",
	"mcp-demo: ✓ read-api-token",
	"mcp-demo: ✓ denied-reporting (authorization_denied — expected)",
	"mcp-demo: ✓ revoke-key (204)",
	"mcp-demo: ✓ mcp-close-payments (session closed)",
	"mcp-demo: ✓ all steps complete",
}

func assertUS3MCPDemoOutput(t *testing.T, out string) {
	t.Helper()
	for _, want := range us3MCPDemoStepBoundaries {
		assert.Contains(t, out, want, "missing step boundary in output:\n%s", out)
	}
	assert.Regexp(t, reRevokeKey204, out,
		"revoke-key must return HTTP 204:\n%s", out)
	assert.Regexp(t, reAwaitBlocked, out,
		"await-blocked must be narrated as identity_invalid within poll budget:\n%s", out)
	assert.Regexp(t, reMcpClosePayments, out,
		"mcp-close-payments must close the session cleanly:\n%s", out)
	assert.NotContains(t, out, "mcp-demo: ✗ await-blocked",
		"await-blocked must not be reported as a demo failure:\n%s", out)
}

func assertDevKindBaseRendersProductionInterval(t *testing.T, root string) {
	t.Helper()
	kustomize := filepath.Join(root, ".cache/tools/bin/kustomize")
	if _, err := os.Stat(kustomize); err != nil {
		t.Skipf("kustomize not built at %s; run make tools first", kustomize)
	}

	overlay := filepath.Join(root, "deploy/kustomize/dev/kind")
	cmd := exec.Command(kustomize, "build", overlay)
	cmd.Dir = root
	rendered, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "kustomize build dev/kind failed:\n%s", rendered)
	assert.Contains(t, string(rendered), `revalidation_interval: "60s"`,
		"dev/kind base must render production-default 60s interval (SC-007):\n%s", rendered)
	assert.NotContains(t, string(rendered), `revalidation_interval: "5s"`,
		"dev/kind base must not leak demo 5s interval:\n%s", rendered)
}

// TestUS3MCPDemoRevocation is the US3 revocation-to-blocked acceptance test (T027).
func TestUS3MCPDemoRevocation(t *testing.T) {
	if testing.Short() {
		t.Skip("kind mcp-demo tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "bash", "jq", "curl", "base64")

	clustersOut, err := exec.Command("kind", "get", "clusters").CombinedOutput()
	if err != nil || !strings.Contains(string(clustersOut), mcpDemoClusterName) {
		t.Skipf("kind cluster %q not present; skipping live mcp-demo revocation test", mcpDemoClusterName)
	}

	root := repoRoot(t)
	assertDevKindBaseRendersProductionInterval(t, root)

	env := mcpDemoEnv()
	env["MCP_DEMO_REVOKE_WAIT_S"] = "15"

	ctx, cancel := context.WithTimeout(context.Background(), mcpDemoRunTimeout)
	defer cancel()
	out, err := runScript(t, ctx, root, env, "kind/scripts/mcp-demo.sh")
	require.NoErrorf(t, err, "mcp-demo run failed:\n%s", out)
	assertUS3MCPDemoOutput(t, out)
}
