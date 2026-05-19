//go:build kind

// T030–T033: US-1 example script end-to-end system tests.
//
// These tests require a running Kind cluster with US-2 (seed job)
// complete and port-forwards active on the default ports.
// They are gated by the `kind` build tag and run via `make test-kind`.
//
// All four tests assume:
//   - The cluster named in KIND_CLUSTER_NAME (default: agentkeeper) exists.
//   - make kind-up has already completed (seed Job is Complete=True).
//   - kind/scripts/example.sh exists (T035).
//   - make kind-example exists (T036).
package kind

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	exampleClusterName = "agentkeeper"
	exampleNamespace   = "agentkeeper"
	exampleTimeout     = 60 * time.Second
)

// exampleEnv builds the env block passed to make kind-example with default ports.
func exampleEnv() map[string]string {
	return map[string]string{
		"KIND_CLUSTER_NAME": exampleClusterName,
		"KB_NAMESPACE":      exampleNamespace,
		"PROVIDER":          "file",
		"KIND_PORT_BROKER":  "8080",
		"KIND_PORT_ADMIN":   "8081",
		"KIND_PORT_SESSION": "8082",
		"KIND_PORT_AUDITOR": "8088",
	}
}

// runScript runs a bash script directly, capturing combined output.
func runScript(t *testing.T, ctx context.Context, root string, env map[string]string, script string, extraEnv ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "bash", script)
	cmd.Dir = root
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = append(cmd.Env, extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// skipIfToolMissing skips the test when a required host tool is absent.
func skipIfToolMissing(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("required tool %q not on PATH: %v", tool, err)
		}
	}
}

// TestExampleScriptHappyPath is the US-1 full happy-path acceptance test (T030).
//
// It drives the full flow: preflight → register-client → create-role →
// assign-role → grant-path-rule → mint-credentials → open-session →
// read-secret → ping-audit.
//
// Preconditions:
//   - A running cluster with a seeded demo/example secret (US-2 complete).
//   - Port-forwards active on the default ports 8080/8081/8082/8088.
func TestExampleScriptHappyPath(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker", "jq", "curl")

	root := repoRoot(t)
	ctx, cancel := context.WithTimeout(context.Background(), exampleTimeout)
	defer cancel()

	env := exampleEnv()
	// Use nanosecond precision to guarantee uniqueness even when tests execute
	// within the same second (date +%s would collide causing 409 on re-runs).
	ts := time.Now().UnixNano()
	env["EXAMPLE_CLIENT_DISPLAY_NAME"] = fmt.Sprintf("kind-demo-%d", ts)
	env["EXAMPLE_ROLE_NAME"] = fmt.Sprintf("demo-reader-%d", ts)

	out, err := runMake(t, ctx, root, env, "kind-example")

	// The test is expected to FAIL before kind/scripts/example.sh exists.
	// Once T035+T036 are complete, the assertions below MUST pass.
	require.NoErrorf(t, err, "make kind-example failed:\n%s", out)

	// Every step boundary MUST appear in stdout.
	stepBoundaries := []string{
		"kind-example: ✓ preflight",
		"kind-example: ✓ register-client",
		"kind-example: ✓ create-role",
		"kind-example: ✓ assign-role",
		"kind-example: ✓ grant-path-rule",
		"kind-example: ✓ mint-credentials",
		"kind-example: ✓ open-session",
		"kind-example: ✓ read-secret",
		"kind-example: ✓ ping-audit",
		"kind-example: ✓ all steps complete",
	}
	for _, want := range stepBoundaries {
		assert.Contains(t, out, want, "missing step boundary in output:\n%s", out)
	}
}

// TestExampleScriptPreflightFailsWithoutPortForward is the US-1 acceptance test
// for the preflight-failed diagnostic (T031, FR-003).
//
// With no port-forwards on the bound ports the script MUST exit 2 in
// ≤5 s and print the documented `next: make kind-port-forward` hint.
func TestExampleScriptPreflightFailsWithoutPortForward(t *testing.T) {
	skipIfToolMissing(t, "curl", "jq")

	root := repoRoot(t)

	// Use deliberately unbound ports so the healthz curl must fail.
	env := map[string]string{
		"KIND_PORT_BROKER":  "19080",
		"KIND_PORT_ADMIN":   "19081",
		"KIND_PORT_SESSION": "19082",
		"KIND_PORT_AUDITOR": "19088",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	out, err := runScript(t, ctx, root, env, "kind/scripts/example.sh")

	// Must exit non-zero (exit code 2).
	require.Error(t, err, "script should have exited non-zero; output:\n%s", out)
	exitErr, ok := err.(*exec.ExitError)
	require.True(t, ok, "expected *exec.ExitError, got %T: %v", err, err)
	assert.Equal(t, 2, exitErr.ExitCode(),
		"expected exit code 2 for preflight failure; output:\n%s", out)

	// Must mention the next-step hint.
	assert.Contains(t, out, "make kind-port-forward",
		"missing port-forward hint in preflight failure output:\n%s", out)
}

// TestExampleScriptDistinguishesSecretMissing is the US-1 acceptance test for
// the secret_not_found vs authorization_denied diagnostic distinction (T032,
// US-1 acceptance scenario 3).
//
// It runs the script with a secret path that was never seeded (demo/nonexistent)
// so the broker returns 404/secret_not_found without needing to mutate the
// read-only secrets volume mounted in the broker pod.
func TestExampleScriptDistinguishesSecretMissing(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker", "jq", "curl")

	root := repoRoot(t)

	// Use a path that was never seeded so the broker returns 404 (secret_not_found).
	// The grant-path-rule step uses pathPattern="demo/*" which authorises this path,
	// so the failure is purely a missing-file 404, not an authorisation_denied 403.
	env := exampleEnv()
	env["EXAMPLE_SECRET_PATH"] = "demo/nonexistent"
	// Nanosecond precision avoids 409 when multiple tests execute within the same second.
	tsM := time.Now().UnixNano()
	env["EXAMPLE_CLIENT_DISPLAY_NAME"] = fmt.Sprintf("kind-demo-missing-%d", tsM)
	env["EXAMPLE_ROLE_NAME"] = fmt.Sprintf("demo-reader-missing-%d", tsM)

	ctx, cancel := context.WithTimeout(context.Background(), exampleTimeout)
	defer cancel()

	out, err := runScript(t, ctx, root, env, "kind/scripts/example.sh")

	// Must exit non-zero (exit code 1 — step failed, not preflight).
	require.Error(t, err, "script should exit non-zero when secret is missing; output:\n%s", out)
	exitErr, ok := err.(*exec.ExitError)
	require.True(t, ok, "expected *exec.ExitError, got %T: %v", err, err)
	assert.Equal(t, 1, exitErr.ExitCode(),
		"expected exit code 1 for missing secret; output:\n%s", out)

	// Must emit secret_not_found, NOT authorization_denied.
	assert.Contains(t, out, "secret_not_found",
		"expected secret_not_found diagnostic; output:\n%s", out)
	assert.NotContains(t, out, "authorization_denied",
		"got authorization_denied instead of secret_not_found; output:\n%s", out)
}

// TestExampleScriptIdempotent asserts that running make kind-example twice in
// succession produces two distinct fresh CLIENT_IDs each time (FR-005, T033).
//
// Both runs MUST exit 0 and each MUST contain a different `register-client (id=…)` UUID.
func TestExampleScriptIdempotent(t *testing.T) {
	if testing.Short() {
		t.Skip("kind e2e tests are long-running; skipped under -short")
	}
	skipIfToolMissing(t, "kind", "kubectl", "docker", "jq", "curl")

	root := repoRoot(t)

	// Each run uses its own unique display name and role name so they never collide on re-runs.
	env1 := exampleEnv()
	env1["EXAMPLE_CLIENT_DISPLAY_NAME"] = fmt.Sprintf("kind-demo-idem1-%d", time.Now().UnixNano())
	env1["EXAMPLE_ROLE_NAME"] = fmt.Sprintf("demo-reader-idem1-%d", time.Now().UnixNano())

	// First run.
	ctx1, cancel1 := context.WithTimeout(context.Background(), exampleTimeout)
	defer cancel1()
	out1, err1 := runMake(t, ctx1, root, env1, "kind-example")
	require.NoErrorf(t, err1, "first make kind-example failed:\n%s", out1)

	env2 := exampleEnv()
	env2["EXAMPLE_CLIENT_DISPLAY_NAME"] = fmt.Sprintf("kind-demo-idem2-%d", time.Now().UnixNano())
	env2["EXAMPLE_ROLE_NAME"] = fmt.Sprintf("demo-reader-idem2-%d", time.Now().UnixNano())

	// Second run.
	ctx2, cancel2 := context.WithTimeout(context.Background(), exampleTimeout)
	defer cancel2()
	out2, err2 := runMake(t, ctx2, root, env2, "kind-example")
	require.NoErrorf(t, err2, "second make kind-example failed:\n%s", out2)

	// Extract client IDs from both runs and assert they differ.
	extractClientID := func(output string) string {
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(line, "register-client (id=") {
				start := strings.Index(line, "id=") + 3
				end := strings.Index(line[start:], ")")
				if end > 0 {
					return line[start : start+end]
				}
			}
		}
		return ""
	}

	id1 := extractClientID(out1)
	id2 := extractClientID(out2)
	require.NotEmpty(t, id1, "could not extract client ID from first run:\n%s", out1)
	require.NotEmpty(t, id2, "could not extract client ID from second run:\n%s", out2)
	assert.NotEqual(t, id1, id2,
		"both runs produced the same client ID %q — script is not idempotent", id1)

	// Check no port collision from the two runs (net.Listen to a bound port would fail).
	// This is a passive assertion — if the ports are still bound after run 2
	// it indicates port-forward state leaked, but that is a US-4 concern.
	for _, port := range []string{"8080", "8081", "8082", "8088"} {
		ln, err := net.Listen("tcp", "localhost:"+port)
		if err == nil {
			_ = ln.Close()
		}
		// We intentionally do NOT fail here — port-forwards may legitimately
		// still be active from the pre-test setup.
	}
}
