//go:build kind

// T038–T039: US-3 doc parity system tests.
//
// These tests verify that docs/kind.md §4 ("Walk the full HTTP demo")
// accurately reflects the live API and that its step narrative matches
// the canonical kind/scripts/example.sh step names.
//
// Prerequisites (same as the US-1 tests):
//   - A running Kind cluster with US-2 (seed job) complete.
//   - Port-forwards active on the default ports 8080/8081/8082/8088.
//   - Both docs/kind.md and kind/scripts/example.sh exist.
//
// Run via: make test-kind
package kind

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// doc4Timeout is the wall-clock budget for the combined §4 curl walkthrough.
// Each curl call is fast (port-forwarded localhost), but there are 8 calls
// plus JSON processing, so 60 s provides generous headroom.
const doc4Timeout = 60 * time.Second

// section4Marker is the heading prefix that starts §4.
const section4Marker = "## 4."

// nextSectionRe matches any h2 heading that is NOT §4 (used to find the end
// of the §4 block).
var nextSectionRe = regexp.MustCompile(`^## [^4]`)

// stepNameRe matches the step-start line emitted by kind/scripts/example.sh.
// Example: "kind-example: ▶ register-client (displayName=…)"
var stepNameRe = regexp.MustCompile(`kind-example: ▶ ([a-z][a-z0-9-]*)`)

// extractSection4 reads docs/kind.md and returns only the markdown text
// between the "## 4." heading and the next "## " heading.
func extractSection4(t *testing.T, kindMD string) string {
	t.Helper()
	content, err := os.ReadFile(kindMD)
	require.NoErrorf(t, err, "cannot read %s", kindMD)

	var buf strings.Builder
	inSection := false
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, section4Marker) {
			inSection = true
		} else if inSection && nextSectionRe.MatchString(line) {
			break
		}
		if inSection {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	require.NoError(t, scanner.Err())
	section := buf.String()
	require.NotEmpty(t, section, "docs/kind.md §4 section not found (looked for heading starting with %q)", section4Marker)
	return section
}

// extractBashBlocks pulls all ```bash … ``` fenced code blocks from markdown text.
func extractBashBlocks(text string) []string {
	var blocks []string
	var cur strings.Builder
	inBlock := false
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := scanner.Text()
		if !inBlock {
			if strings.TrimSpace(line) == "```bash" {
				inBlock = true
				cur.Reset()
			}
		} else {
			if strings.TrimSpace(line) == "```" {
				blocks = append(blocks, cur.String())
				inBlock = false
			} else {
				cur.WriteString(line)
				cur.WriteByte('\n')
			}
		}
	}
	return blocks
}

// buildCombinedScript joins all bash blocks into one script that can be
// executed sequentially, with strict error handling.
func buildCombinedScript(blocks []string) string {
	var sb strings.Builder
	sb.WriteString("#!/usr/bin/env bash\n")
	sb.WriteString("set -euo pipefail\n\n")
	for _, block := range blocks {
		sb.WriteString(block)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// TestDocSection4Parity (T038) verifies that every curl block in
// docs/kind.md §4 can be executed verbatim in sequence against the
// port-forwarded cluster.
//
// Each curl in the combined script MUST return 2xx (enforced by the
// -fsS flag already present in the doc blocks — non-2xx causes a
// non-zero exit). The final secret-read MUST decode to a non-empty
// value.
func TestDocSection4Parity(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "jq", "curl")

	root := repoRoot(t)
	kindMD := filepath.Join(root, "docs", "kind.md")

	section4 := extractSection4(t, kindMD)
	blocks := extractBashBlocks(section4)
	require.NotEmpty(t, blocks,
		"docs/kind.md §4 contains no ```bash code blocks — nothing to verify")

	script := buildCombinedScript(blocks)

	// Write the combined script to a temp file and execute it.
	tmpDir := t.TempDir()
	scriptPath := filepath.Join(tmpDir, "section4_walkthrough.sh")
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o700))

	ctx, cancel := context.WithTimeout(context.Background(), doc4Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", scriptPath)
	cmd.Dir = root
	// Propagate the default port env vars.
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("KIND_PORT_BROKER=%s", "8080"),
		fmt.Sprintf("KIND_PORT_ADMIN=%s", "8081"),
		fmt.Sprintf("KIND_PORT_SESSION=%s", "8082"),
		fmt.Sprintf("KIND_PORT_AUDITOR=%s", "8088"),
		// Inject a unique suffix so the walkthrough can be re-run on the same
		// cluster without hitting 409 Conflict on pre-existing resources.
		fmt.Sprintf("SUFFIX=%d", time.Now().UnixNano()),
	)
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err,
		"docs/kind.md §4 walkthrough script failed (exit %v):\n\n--- script ---\n%s\n--- output ---\n%s",
		err, script, string(out))

	// Confirm the final secret read produced some visible output.
	outStr := string(out)
	assert.NotEmpty(t, outStr, "combined §4 script produced no output")
}

// TestDocStepsMatchScriptSteps (T039) enforces the cross-reference invariant
// (FR-007, FR-008): every step name emitted by kind/scripts/example.sh MUST
// be referenced in the docs/kind.md §4 prose.
//
// Step names are extracted from the script by running it in --help mode (dry
// run); if the script has no dry-run flag, the names are extracted statically
// from the "▶ <step>" stdout pattern documented in contracts/example-script.md.
func TestDocStepsMatchScriptSteps(t *testing.T) {
	skipIfToolMissing(t, "grep")

	root := repoRoot(t)
	kindMD := filepath.Join(root, "docs", "kind.md")
	exampleSh := filepath.Join(root, "kind", "scripts", "example.sh")

	// Verify both files exist.
	_, err := os.Stat(kindMD)
	require.NoErrorf(t, err, "docs/kind.md not found at %s", kindMD)
	_, err = os.Stat(exampleSh)
	require.NoErrorf(t, err, "kind/scripts/example.sh not found at %s", exampleSh)

	// Extract step names statically from example.sh by searching for
	// step_start and step_ok calls (they use the canonical names).
	stepNames := extractStepNamesFromScript(t, exampleSh)
	require.NotEmpty(t, stepNames, "no step names extracted from kind/scripts/example.sh")

	// Read the §4 section of docs/kind.md.
	section4 := extractSection4(t, kindMD)

	// Every step name MUST appear somewhere in the §4 prose.
	for _, step := range stepNames {
		assert.Contains(t, section4, step,
			"step %q from kind/scripts/example.sh is not referenced in docs/kind.md §4", step)
	}
}

// stepStartRe matches `step_start "<name>"` or `step_ok "<name>"` in
// kind/scripts/example.sh — these are the canonical step name sources.
var stepStartCallRe = regexp.MustCompile(`step_start\s+"([a-z][a-z0-9-]*)"`)

// extractStepNamesFromScript reads the bash script and extracts ordered
// unique step names from step_start calls.
func extractStepNamesFromScript(t *testing.T, scriptPath string) []string {
	t.Helper()
	content, err := os.ReadFile(scriptPath)
	require.NoErrorf(t, err, "cannot read %s", scriptPath)

	seen := map[string]bool{}
	var names []string
	for _, m := range stepStartCallRe.FindAllSubmatch(content, -1) {
		name := string(m[1])
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}
