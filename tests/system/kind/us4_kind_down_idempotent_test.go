//go:build kind

// US-4 acceptance gate: idempotent `make kind-down`
// (specs/010-kind-up-dev §US-4 / FR-008 / `make-target-contract.md`
// §kind-down).
//
// This file gates the contributor-facing teardown contract:
//
//	(a) After `make kind-down` against a cluster that exists, that
//	    cluster MUST no longer appear in `kind get clusters`, AND
//	    no `<cluster>-control-plane` Docker container MUST remain.
//	(b) Re-running `make kind-down` against the now-absent cluster
//	    MUST exit 0 AND emit the canonical
//	    `kind-down: cluster '<name>' absent, no-op` line on stdout.
//
// The cluster name is intentionally distinct from the contributor
// default (`agentkeeper`) AND from the US-1 / US-3 throwaway names so
// `make test-kind` can run on a developer workstation alongside a
// live workspace cluster without clobbering it. The bring-up step
// uses `make kind-create` rather than the full `make kind-up`
// because the teardown contract is provider/workload-agnostic — we
// only need a Kind cluster that exists.
//
// Build tag: `//go:build kind` — only runs under `make test-kind`.
package kind

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// kindClusterNameUS4 is the throwaway cluster name for this test.
// The `agentkeeper-test-us4` suffix mirrors the per-US convention
// from US-1 (T044) and US-3 (T080) so a contributor running
// `make kind-up` interactively, or `make test-kind` for a different
// US in parallel on a CI worker, is never clobbered.
const kindClusterNameUS4 = "agentkeeper-test-us4"

// us4RunMakeStreams runs a make target and returns stdout + stderr
// separately. The contract under test asserts the canonical no-op
// line lands on stdout (per `make-target-contract.md` §kind-down
// "Required progress lines"), so this test must distinguish the two
// streams rather than rely on the package-level combined-output
// helper.
func us4RunMakeStreams(t *testing.T, ctx context.Context, root string, env map[string]string, target string) (stdout string, stderr string, err error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "make", target)
	cmd.Dir = root
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// kindGetClusters returns the trimmed, newline-joined output of
// `kind get clusters`. Empty stdout (no clusters) is normalised to
// the empty string. Surfacing the raw command err as nil for "no
// clusters" matches the `kind` CLI behaviour: it exits 0 with empty
// stdout in that case.
func kindGetClusters(t *testing.T, ctx context.Context) string {
	t.Helper()
	cmd := exec.CommandContext(ctx, "kind", "get", "clusters")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "kind get clusters failed: %s", out)
	return strings.TrimSpace(string(out))
}

// dockerPsControlPlane returns the trimmed `docker ps -a` output
// filtered to the `<cluster>-control-plane` container name. Empty
// output means no such container exists (deleted or never created).
func dockerPsControlPlane(t *testing.T, ctx context.Context, cluster string) string {
	t.Helper()
	cmd := exec.CommandContext(ctx,
		"docker", "ps", "-a",
		"--filter", "name="+cluster+"-control-plane",
		"--format", "{{.Names}}")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "docker ps failed: %s", out)
	return strings.TrimSpace(string(out))
}

// TestKindDown_Idempotent is the US-4 acceptance test.
//
// It asserts the FR-008 contract:
//
//	(a) `make kind-down` against an existing test cluster removes
//	    that cluster from `kind get clusters` AND removes the
//	    `<cluster>-control-plane` Docker container.
//	(b) A second `make kind-down` exits 0 with the canonical
//	    `kind-down: cluster '<name>' absent, no-op` stdout line.
//
// Bring-up uses `make kind-create` (not `make kind-up`) — the
// teardown contract is workload-agnostic, so we save ~10 min of
// image-build + apply + readiness wall-clock per US-4 fast-phase
// guidance.
//
// Build tag: `//go:build kind` — only runs under `make test-kind`.
func TestKindDown_Idempotent(t *testing.T) {
	if testing.Short() {
		t.Skip("kind US-4 test is long-running; skipped under -short")
	}
	if _, err := exec.LookPath("kind"); err != nil {
		t.Skipf("kind binary not on PATH: %v", err)
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skipf("docker binary not on PATH: %v", err)
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME": kindClusterNameUS4,
		"KB_NAMESPACE":      "agentkeeper",
		"PROVIDER":          "file",
	}

	// Best-effort pre-clean: if a prior failed run left the cluster
	// behind, drop it so the first assertion ("cluster present after
	// kind-create") is deterministic. The error is intentionally
	// discarded — if the cluster is absent this is a no-op; if Kind
	// itself is broken the kind-create step below will surface that
	// failure with a clearer signal.
	preCleanCtx, preCleanCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer preCleanCancel()
	_, _, _ = us4RunMakeStreams(t, preCleanCtx, root, env, "kind-down")

	// Final-teardown safety net: even if an assertion below fails,
	// the throwaway cluster MUST not survive the test process.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _, _ = us4RunMakeStreams(t, ctx, root, env, "kind-down")
	})

	// Bring up the test-isolated cluster. Budget = 4 min covers the
	// `kind create cluster` cold-cache image pull (~90s) + node
	// readiness wait (~30s) with headroom on a slow workstation.
	createCtx, createCancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer createCancel()
	createOut, createErr := runMake(t, createCtx, root, env, "kind-create")
	require.NoErrorf(t, createErr, "make kind-create failed: %s", createOut)

	// Sanity: cluster MUST be visible to `kind get clusters` before
	// we exercise the teardown contract — otherwise the "delete then
	// confirm absent" assertion would pass vacuously.
	visCtx, visCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer visCancel()
	clusters := kindGetClusters(t, visCtx)
	require.Contains(t, strings.Split(clusters, "\n"), kindClusterNameUS4,
		"kind-create did not register cluster %q in `kind get clusters`:\n%s",
		kindClusterNameUS4, clusters)

	// (a) First kind-down: cluster exists → MUST delete it and emit
	// the documented "deleting cluster" stdout line.
	down1Ctx, down1Cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer down1Cancel()
	down1Stdout, down1Stderr, down1Err := us4RunMakeStreams(t, down1Ctx, root, env, "kind-down")
	require.NoErrorf(t, down1Err,
		"first make kind-down failed.\nstdout:\n%s\nstderr:\n%s",
		down1Stdout, down1Stderr)
	require.Containsf(t, down1Stdout,
		fmt.Sprintf("kind-down: deleting cluster '%s'", kindClusterNameUS4),
		"first kind-down stdout missing canonical 'deleting' line:\n%s", down1Stdout)

	// (a-i) `kind get clusters` MUST no longer list the test cluster.
	postCtx, postCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer postCancel()
	postClusters := kindGetClusters(t, postCtx)
	postLines := strings.Split(postClusters, "\n")
	require.NotContainsf(t, postLines, kindClusterNameUS4,
		"after kind-down, cluster %q still listed by `kind get clusters`:\n%s",
		kindClusterNameUS4, postClusters)

	// (a-ii) No `<cluster>-control-plane` Docker container MUST
	// remain. Some Kind / Docker pairings take a moment to remove
	// the container after `kind delete cluster` returns; allow up
	// to 30 s for full removal before declaring failure (the
	// contract is "no container remains", not "removal is
	// instantaneous").
	require.Eventuallyf(t, func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return dockerPsControlPlane(t, ctx, kindClusterNameUS4) == ""
	}, 30*time.Second, 1*time.Second,
		"after kind-down, %s-control-plane Docker container still present",
		kindClusterNameUS4)

	// (b) Second kind-down: cluster absent → MUST exit 0 and emit
	// the canonical no-op stdout line. This is the FR-008
	// idempotency contract.
	down2Ctx, down2Cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer down2Cancel()
	down2Stdout, down2Stderr, down2Err := us4RunMakeStreams(t, down2Ctx, root, env, "kind-down")
	require.NoErrorf(t, down2Err,
		"second make kind-down (idempotency check) failed.\nstdout:\n%s\nstderr:\n%s",
		down2Stdout, down2Stderr)
	wantNoOp := fmt.Sprintf("kind-down: cluster '%s' absent, no-op", kindClusterNameUS4)
	require.Containsf(t, down2Stdout, wantNoOp,
		"second kind-down stdout missing canonical no-op line %q:\nstdout:\n%s\nstderr:\n%s",
		wantNoOp, down2Stdout, down2Stderr)
}
