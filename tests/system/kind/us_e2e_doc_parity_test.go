//go:build kind

// T043: US1–US5 e2e doc parity — cross-references the five 030 e2e kind system
// tests against docs/e2e.md (mirrors us3_doc_parity_test.go for the 012 surface).
//
// Coverage map (docs/e2e.md ↔ tests/system/kind/):
//   - US1 file bring-up:     TestE2EUS1_FileDefaultBringUp      (us1_e2e_file_up_test.go)      → §2 Scenario A
//   - US2 file smoke:        TestE2EUS2_SmokeFileDefaultAuditPair (us2_e2e_smoke_file_test.go) → §3 Scenario A4
//   - US3 OpenBao bring-up:  TestE2EUS3_OpenBaoBringUpAndSmoke  (us3_e2e_openbao_up_test.go)  → §2 Scenario B
//   - US4 NetworkPolicy:     TestE2EUS4_NetworkPolicyMatrix     (us4_e2e_netpol_matrix_test.go) → §5 Scenario C
//   - US5 operator identity: TestE2EUS5_OperatorIdentity        (us5_e2e_operator_identity_test.go) → §6 Scenario D
//
// Run via: make test-kind
package kind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// e2eDocCrossRefs ties each 030 user-story kind test to the docs/e2e.md section
// prose that describes the same acceptance scenario.
var e2eDocCrossRefs = []struct {
	testFile    string
	testFunc    string
	docMarkers  []string // every marker must appear in docs/e2e.md
}{
	{
		testFile:   "us1_e2e_file_up_test.go",
		testFunc:   "TestE2EUS1_FileDefaultBringUp",
		docMarkers: []string{"Scenario A", "make e2e-up", "US1"},
	},
	{
		testFile:   "us2_e2e_smoke_file_test.go",
		testFunc:   "TestE2EUS2_SmokeFileDefaultAuditPair",
		docMarkers: []string{"Scenario A4", "make e2e-smoke", "US2", "correlation_id"},
	},
	{
		testFile:   "us3_e2e_openbao_up_test.go",
		testFunc:   "TestE2EUS3_OpenBaoBringUpAndSmoke",
		docMarkers: []string{"Scenario B", "PROVIDER=openbao", "US3", "openbao-init"},
	},
	{
		testFile:   "us4_e2e_netpol_matrix_test.go",
		testFunc:   "TestE2EUS4_NetworkPolicyMatrix",
		docMarkers: []string{"Scenario C", "US4", "us4_e2e_netpol_matrix_test.go"},
	},
	{
		testFile:   "us5_e2e_operator_identity_test.go",
		testFunc:   "TestE2EUS5_OperatorIdentity",
		docMarkers: []string{"Scenario D", "US5", "us5_e2e_operator_identity_test.go", "dev-operator"},
	},
}

// TestE2EDocParity_CrossReferencesUS1ThroughUS5 asserts docs/e2e.md documents
// every 030 e2e kind system test and that each test file exists on disk.
func TestE2EDocParity_CrossReferencesUS1ThroughUS5(t *testing.T) {
	root := repoRoot(t)
	kindDir := filepath.Join(root, "tests", "system", "kind")
	e2eMD := filepath.Join(root, "docs", "e2e.md")

	docBytes, err := os.ReadFile(e2eMD)
	require.NoErrorf(t, err, "docs/e2e.md not found at %s", e2eMD)
	doc := string(docBytes)
	require.NotEmpty(t, doc, "docs/e2e.md is empty")

	for _, ref := range e2eDocCrossRefs {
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
					"docs/e2e.md must reference %q for %s (%s)", marker, ref.testFunc, ref.testFile)
			}
		})
	}

	// Every e2e test file must be named in docs/e2e.md (one-line discoverability).
	for _, ref := range e2eDocCrossRefs {
		if strings.Contains(doc, ref.testFile) {
			continue
		}
		// US1/US2/US3 are covered by scenario prose; US4/US5 cite their filenames explicitly.
		if ref.testFile == "us4_e2e_netpol_matrix_test.go" || ref.testFile == "us5_e2e_operator_identity_test.go" {
			assert.Contains(t, doc, ref.testFile,
				"docs/e2e.md must cite %s for operator discoverability", ref.testFile)
		}
	}
}
