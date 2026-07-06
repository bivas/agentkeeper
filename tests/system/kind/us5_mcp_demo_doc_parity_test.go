//go:build kind

// T036: US5 MCP demo doc parity — seed doc-parity (SC-008) and cross-references
// the four US1–US4 kind system tests against docs/mcp-demo.md (mirrors
// us_e2e_doc_parity_test.go for the 033 surface).
//
// Coverage map (docs/mcp-demo.md ↔ tests/system/kind/):
//   - US1 happy-path reads:  TestUS1MCPDemoHappyPath      (us1_mcp_demo_happy_path_test.go)
//   - US2 denial:            TestUS2MCPDemoDenial          (us2_mcp_demo_denial_test.go)
//   - US3 revocation:        TestUS3MCPDemoRevocation     (us3_mcp_demo_revocation_test.go)
//   - US4 audit trail:       TestUS4MCPDemoAuditTrail     (us4_mcp_demo_audit_trail_test.go)
//
// Run via: make test-kind
package kind

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var demoSeedPathRe = regexp.MustCompile(`^\s*- path: (payments/|reporting/)`)

// extractDemoSeedBlocks returns normalized "path + value" lines for payments/*
// and reporting/* entries from a seeds.yaml file.
func extractDemoSeedBlocks(t *testing.T, seedsPath string) []string {
	t.Helper()
	content, err := os.ReadFile(seedsPath)
	require.NoErrorf(t, err, "cannot read %s", seedsPath)

	var blocks []string
	var cur []string
	inDemo := false
	for _, line := range strings.Split(string(content), "\n") {
		if demoSeedPathRe.MatchString(line) {
			if inDemo && len(cur) > 0 {
				blocks = append(blocks, strings.Join(cur, "\n"))
			}
			cur = []string{strings.TrimSpace(line)}
			inDemo = true
			continue
		}
		if !inDemo {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- path:") {
			if len(cur) > 0 {
				blocks = append(blocks, strings.Join(cur, "\n"))
			}
			cur = nil
			inDemo = false
			if demoSeedPathRe.MatchString(line) {
				cur = []string{strings.TrimSpace(line)}
				inDemo = true
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "value:") || strings.HasPrefix(trimmed, "value_base64:") {
			cur = append(cur, trimmed)
		}
	}
	if inDemo && len(cur) > 0 {
		blocks = append(blocks, strings.Join(cur, "\n"))
	}
	return blocks
}

// mcpDemoDocCrossRefs ties each 033 US1–US4 kind test to docs/mcp-demo.md prose.
var mcpDemoDocCrossRefs = []struct {
	testFile   string
	testFunc   string
	docMarkers []string
}{
	{
		testFile:   "us1_mcp_demo_happy_path_test.go",
		testFunc:   "TestUS1MCPDemoHappyPath",
		docMarkers: []string{"US1", "read-db-password", "read-api-token", "us1_mcp_demo_happy_path_test.go"},
	},
	{
		testFile:   "us2_mcp_demo_denial_test.go",
		testFunc:   "TestUS2MCPDemoDenial",
		docMarkers: []string{"US2", "denied-reporting", "authorization_denied", "us2_mcp_demo_denial_test.go"},
	},
	{
		testFile:   "us3_mcp_demo_revocation_test.go",
		testFunc:   "TestUS3MCPDemoRevocation",
		docMarkers: []string{"US3", "revoke-key", "await-blocked", "identity_invalid", "us3_mcp_demo_revocation_test.go"},
	},
	{
		testFile:   "us4_mcp_demo_audit_trail_test.go",
		testFunc:   "TestUS4MCPDemoAuditTrail",
		docMarkers: []string{"US4", "audit-access-pair", "audit-revocation-pair", "us4_mcp_demo_audit_trail_test.go"},
	},
}

// TestUS5MCPDemoDocParity_SeedEntries asserts deploy/kustomize/dev/kind/seeds.yaml
// and examples/data/seeds.yaml contain identical demo secret entries (SC-008).
func TestUS5MCPDemoDocParity_SeedEntries(t *testing.T) {
	root := repoRoot(t)
	deploySeeds := filepath.Join(root, "deploy", "kustomize", "dev", "kind", "seeds.yaml")
	referenceSeeds := filepath.Join(root, "examples", "data", "seeds.yaml")

	deployBlocks := extractDemoSeedBlocks(t, deploySeeds)
	referenceBlocks := extractDemoSeedBlocks(t, referenceSeeds)

	require.Len(t, deployBlocks, 3, "expected 3 demo seed entries in deploy/kind/seeds.yaml")
	require.Len(t, referenceBlocks, 3, "expected 3 demo seed entries in examples/data/seeds.yaml")
	assert.Equal(t, deployBlocks, referenceBlocks,
		"demo seed entries must be identical between deploy/kustomize/dev/kind/seeds.yaml and examples/data/seeds.yaml")
}

// TestUS5MCPDemoDocParity_CrossReferencesUS1ThroughUS4 asserts docs/mcp-demo.md
// documents every US1–US4 kind system test and that each test file exists on disk.
func TestUS5MCPDemoDocParity_CrossReferencesUS1ThroughUS4(t *testing.T) {
	root := repoRoot(t)
	kindDir := filepath.Join(root, "tests", "system", "kind")
	mcpDemoMD := filepath.Join(root, "docs", "mcp-demo.md")

	docBytes, err := os.ReadFile(mcpDemoMD)
	require.NoErrorf(t, err, "docs/mcp-demo.md not found at %s", mcpDemoMD)
	doc := string(docBytes)
	require.NotEmpty(t, doc, "docs/mcp-demo.md is empty")

	for _, ref := range mcpDemoDocCrossRefs {
		ref := ref
		t.Run(ref.testFile, func(t *testing.T) {
			testPath := filepath.Join(kindDir, ref.testFile)
			_, err := os.Stat(testPath)
			require.NoErrorf(t, err, "expected kind system test at %s", testPath)

			testSrc, err := os.ReadFile(testPath)
			require.NoError(t, err)
			assert.Contains(t, string(testSrc), "func "+ref.testFunc,
				"%s must define %s", ref.testFile, ref.testFunc)

			for _, marker := range ref.docMarkers {
				assert.Contains(t, doc, marker,
					"docs/mcp-demo.md must reference %q for %s (%s)", marker, ref.testFunc, ref.testFile)
			}
		})
	}

	for _, ref := range mcpDemoDocCrossRefs {
		assert.Contains(t, doc, ref.testFile,
			"docs/mcp-demo.md must cite %s for operator discoverability", ref.testFile)
	}
}
