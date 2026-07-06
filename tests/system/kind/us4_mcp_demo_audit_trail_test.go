//go:build kind

// T032: US4 MCP demo audit-trail system test (033-mcp-secrets-demo).
//
// Asserts GET /api/audit/events through the dashboard BFF finds A1/A2/A3 after
// access/denial steps (each with a non-empty correlationId) and B1/B2 after
// revocation (FR-007/FR-010/FR-021).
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
	reAuditAccessPair = regexp.MustCompile(
		`mcp-demo: ✓ audit-access-pair \(A1=[^ ]+ A2=[^ ]+ A3=[^ ]+\)`,
	)
	reAuditRevocationPair = regexp.MustCompile(
		`mcp-demo: ✓ audit-revocation-pair \(B1=[^ ]+ B2=[^ ]+\)`,
	)
	reAuditAccessCallout = regexp.MustCompile(
		`presenter: open the Dashboard Audit view and look for secret\.access`,
	)
	reAuditRevocationCallout = regexp.MustCompile(
		`presenter: open the Dashboard Audit view and look for apikey\.revoked`,
	)
)

var us4MCPDemoStepBoundaries = []string{
	"mcp-demo: ✓ preflight",
	"mcp-demo: ✓ bring-up",
	"mcp-demo: ✓ verify-seeds",
	"mcp-demo: ✓ onboard-payments",
	"mcp-demo: ✓ onboard-reporting",
	"mcp-demo: ✓ mcp-open-payments",
	"mcp-demo: ✓ read-db-password",
	"mcp-demo: ✓ read-api-token",
	"mcp-demo: ✓ denied-reporting (authorization_denied — expected)",
	"mcp-demo: ✓ audit-access-pair",
	"mcp-demo: ✓ revoke-key (204)",
	"mcp-demo: ✓ mcp-close-payments (session closed)",
	"mcp-demo: ✓ audit-revocation-pair",
	"mcp-demo: ✓ all steps complete",
}

func assertUS4MCPDemoOutput(t *testing.T, out string) {
	t.Helper()
	for _, want := range us4MCPDemoStepBoundaries {
		assert.Contains(t, out, want, "missing step boundary in output:\n%s", out)
	}
	assert.Regexp(t, reAuditAccessPair, out,
		"audit-access-pair must report A1/A2/A3 with correlation identifiers:\n%s", out)
	assert.Regexp(t, reAuditRevocationPair, out,
		"audit-revocation-pair must report B1/B2 with correlation identifiers:\n%s", out)
	assert.Regexp(t, reAuditAccessCallout, out,
		"audit-access-pair must print Dashboard Audit view callout:\n%s", out)
	assert.Regexp(t, reAuditRevocationCallout, out,
		"audit-revocation-pair must print Dashboard Audit view callout:\n%s", out)
	assert.NotContains(t, out, "mcp-demo: ✗ audit-access-pair",
		"audit-access-pair must not be reported as a demo failure:\n%s", out)
	assert.NotContains(t, out, "mcp-demo: ✗ audit-revocation-pair",
		"audit-revocation-pair must not be reported as a demo failure:\n%s", out)
}

// TestUS4MCPDemoAuditTrail is the US4 audit-trail acceptance test (T032).
func TestUS4MCPDemoAuditTrail(t *testing.T) {
	if testing.Short() {
		t.Skip("kind mcp-demo tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "bash", "jq", "curl", "base64")

	clustersOut, err := exec.Command("kind", "get", "clusters").CombinedOutput()
	if err != nil || !strings.Contains(string(clustersOut), mcpDemoClusterName) {
		t.Skipf("kind cluster %q not present; skipping live mcp-demo audit-trail test", mcpDemoClusterName)
	}

	root := repoRoot(t)
	env := mcpDemoEnv()
	env["MCP_DEMO_REVOKE_WAIT_S"] = "30"

	ctx, cancel := context.WithTimeout(context.Background(), mcpDemoRunTimeout)
	defer cancel()
	out, err := runScript(t, ctx, root, env, "kind/scripts/mcp-demo.sh")
	require.NoErrorf(t, err, "mcp-demo run failed:\n%s", out)
	assertUS4MCPDemoOutput(t, out)
}
