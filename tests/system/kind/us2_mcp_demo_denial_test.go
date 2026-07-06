//go:build kind

// T022: US2 MCP demo path-scoped authorization denial system test (033-mcp-secrets-demo).
//
// Asserts that on the payments-agent MCP session, agentkeeper_secret_get for
// reporting/quarterly-report-key is denied (isError=true, authorization_denied,
// no secret value) and the demo script narrates the denial as a passing step
// (FR-006/FR-015/SC-005).
//
// Preconditions:
//   - The agentkeeper kind cluster exists with the e2e/mcp-demo overlay applied.
//   - MCP_DEMO_SKIP_BRINGUP=1 avoids a full rebuild; the script starts its own
//     port-forwards on non-default ports to avoid colliding with TestMain's bg
//     forwards on 8080/8081/8082/8088.
package kind

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	reDeniedReportingPass = regexp.MustCompile(
		`mcp-demo: ✓ denied-reporting \(authorization_denied — expected\)`,
	)
)

var us2MCPDemoStepBoundaries = []string{
	"mcp-demo: ✓ preflight",
	"mcp-demo: ✓ bring-up",
	"mcp-demo: ✓ verify-seeds",
	"mcp-demo: ✓ onboard-payments",
	"mcp-demo: ✓ onboard-reporting",
	"mcp-demo: ✓ mcp-open-payments",
	"mcp-demo: ✓ read-db-password",
	"mcp-demo: ✓ read-api-token",
	"mcp-demo: ✓ denied-reporting (authorization_denied — expected)",
	"mcp-demo: ✓ all steps complete",
}

func assertUS2MCPDemoOutput(t *testing.T, out string) {
	t.Helper()
	for _, want := range us2MCPDemoStepBoundaries {
		assert.Contains(t, out, want, "missing step boundary in output:\n%s", out)
	}
	assert.Regexp(t, reDeniedReportingPass, out,
		"denied-reporting must be narrated as a passing expected-negative step:\n%s", out)
	assert.NotContains(t, out, "mcp-demo: ✗ denied-reporting",
		"denied-reporting must not be reported as a demo failure:\n%s", out)
}

// TestUS2MCPDemoDenial is the US2 authorization-boundary acceptance test (T022).
func TestUS2MCPDemoDenial(t *testing.T) {
	if testing.Short() {
		t.Skip("kind mcp-demo tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "bash", "jq", "curl", "base64")

	clustersOut, err := exec.Command("kind", "get", "clusters").CombinedOutput()
	if err != nil || !strings.Contains(string(clustersOut), mcpDemoClusterName) {
		t.Skipf("kind cluster %q not present; skipping live mcp-demo denial test", mcpDemoClusterName)
	}

	root := repoRoot(t)
	env := mcpDemoEnv()

	ctx, cancel := context.WithTimeout(context.Background(), mcpDemoRunTimeout)
	defer cancel()
	out, err := runScript(t, ctx, root, env, "kind/scripts/mcp-demo.sh")
	require.NoErrorf(t, err, "mcp-demo run failed:\n%s", out)
	assertUS2MCPDemoOutput(t, out)
}
