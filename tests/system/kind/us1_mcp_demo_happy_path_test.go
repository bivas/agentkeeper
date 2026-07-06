//go:build kind

// T019: US1 MCP demo happy-path system test (033-mcp-secrets-demo).
//
// Asserts the scripted preflight→bring-up→seed→onboard→open→read sequence exits 0
// through read-api-token; both payments secrets are non-empty and decodable; a
// second consecutive run is also idempotent (FR-016/SC-003).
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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	mcpDemoClusterName   = "agentkeeper"
	mcpDemoNamespace     = "agentkeeper"
	mcpDemoDashboardPort = "8090"
	mcpDemoSessionPort   = "8092"
	mcpDemoAuditorPort   = "8098"
	mcpDemoRunTimeout    = 5 * time.Minute
)

var (
	reReadDBPasswordSize = regexp.MustCompile(`mcp-demo: ✓ read-db-password \(size=[1-9][0-9]*\)`)
	reReadAPITokenSize   = regexp.MustCompile(`mcp-demo: ✓ read-api-token \(size=[1-9][0-9]*\)`)
)

func mcpDemoEnv() map[string]string {
	return map[string]string{
		"KIND_CLUSTER_NAME":     mcpDemoClusterName,
		"KB_NAMESPACE":          mcpDemoNamespace,
		"PROVIDER":              "file",
		"MCP_DEMO_SKIP_BRINGUP": "1",
		"E2E_PORT_DASHBOARD":    mcpDemoDashboardPort,
		"KIND_PORT_SESSION":     mcpDemoSessionPort,
		"KIND_PORT_AUDITOR":     mcpDemoAuditorPort,
	}
}

var us1MCPDemoStepBoundaries = []string{
	"mcp-demo: ✓ preflight",
	"mcp-demo: ✓ bring-up",
	"mcp-demo: ✓ verify-seeds",
	"mcp-demo: ✓ onboard-payments",
	"mcp-demo: ✓ onboard-reporting",
	"mcp-demo: ✓ mcp-open-payments",
	"mcp-demo: ✓ read-db-password",
	"mcp-demo: ✓ read-api-token",
	"mcp-demo: ✓ all steps complete",
}

func assertUS1MCPDemoOutput(t *testing.T, out string) {
	t.Helper()
	for _, want := range us1MCPDemoStepBoundaries {
		assert.Contains(t, out, want, "missing step boundary in output:\n%s", out)
	}
	assert.Regexp(t, reReadDBPasswordSize, out,
		"read-db-password must report a non-zero decoded size:\n%s", out)
	assert.Regexp(t, reReadAPITokenSize, out,
		"read-api-token must report a non-zero decoded size:\n%s", out)
}

// TestUS1MCPDemoHappyPath is the US1 MVP acceptance test (T019).
func TestUS1MCPDemoHappyPath(t *testing.T) {
	if testing.Short() {
		t.Skip("kind mcp-demo tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "bash", "jq", "curl", "base64")

	clustersOut, err := exec.Command("kind", "get", "clusters").CombinedOutput()
	if err != nil || !strings.Contains(string(clustersOut), mcpDemoClusterName) {
		t.Skipf("kind cluster %q not present; skipping live mcp-demo test", mcpDemoClusterName)
	}

	root := repoRoot(t)
	env := mcpDemoEnv()

	ctx1, cancel1 := context.WithTimeout(context.Background(), mcpDemoRunTimeout)
	defer cancel1()
	out1, err1 := runScript(t, ctx1, root, env, "kind/scripts/mcp-demo.sh")
	require.NoErrorf(t, err1, "first mcp-demo run failed:\n%s", out1)
	assertUS1MCPDemoOutput(t, out1)

	ctx2, cancel2 := context.WithTimeout(context.Background(), mcpDemoRunTimeout)
	defer cancel2()
	out2, err2 := runScript(t, ctx2, root, env, "kind/scripts/mcp-demo.sh")
	require.NoErrorf(t, err2, "second mcp-demo run failed (idempotency):\n%s", out2)
	assertUS1MCPDemoOutput(t, out2)
}
