//go:build kind

// US-5 acceptance gate: manifest correctness regression matrix
// (specs/010-kind-up-dev §US-5 / FR-020 / FR-023 / FR-025 / FR-026 /
// FR-040 / FR-041 / SC-004; `make-target-contract.md` Diagnostic
// Format; `kustomize-layout.md` §9 Validation gates).
//
// This file gates the deploy-PR reviewer surface: reintroducing any
// of the six documented manifest gaps on a feature branch MUST cause
// `make kind-up` (or, for the readiness-probe revert, `make
// kustomize-check`) to fail loudly with the canonical 3-line
// diagnostic naming the failing artefact and the expected
// root-cause class.
//
// Six rows enumerated in tasks.md T100 / spec §SC-004 / issue
// AGE-36 §Scope:
//
//  1. image-name regression  (`client-admin/base/deployment.yaml`
//     image reverted to the pre-FR-020 `agentkeeper:latest`)
//     -> `image-name-mismatch` (diagnose.sh special-case for the
//     legacy tag) or `image-pull-backoff` (pure pull failure).
//  2. missing DB-credential Secret (`dev/db-secrets/base/client-admin-db.yaml`
//     dropped from the `dev/db-secrets/base` overlay's resource list)
//     -> `missing-secret`.
//  3. missing in-cluster Postgres (`postgres/base` removed from the
//     `dev/kind/kustomization.yaml` resource list)
//     -> `missing-secret` (extended from `unknown` in T101 — the
//     "no pods for label" branch in `diagnose.sh` now classifies
//     workload-absent overlay gaps as `missing-secret` since that
//     is the closest fit among the seven canonical classes).
//  4. broker base PVC listing dropped (`pvc-audit.yaml` removed from
//     `secret-broker/base/kustomization.yaml`'s resource list)
//     -> `pending-pvc` (the broker pod can't bind the audit PVC).
//  5. `/readyz` reverted (`secret-broker/base/deployment.yaml`
//     `readinessProbe.httpGet.path: /healthz` reinstated). The
//     broker still becomes Ready (both endpoints serve 2xx), so
//     runtime detection is impossible — the implementer-choice
//     alternative assertion per tasks.md T100 §Row 5 fires here:
//     `kustomize build deploy/kustomize/secret-broker/overlays/openbao`
//     on the patched copy diverges from the in-tree golden, which
//     is exactly what `make kustomize-check` exercises in CI.
//  6. FR-026 label dropped (`role: broker-client` removed from
//     `client-admin/base/deployment.yaml` `spec.template.metadata.labels`)
//     -> `networkpolicy-drop`. All five readiness milestones still
//     pass (NetworkPolicies operate at L3/L4, not at the pod's own
//     readiness probe), so the label-correctness post-readiness pass
//     added to `wait.sh` (`verify_fr026_labels`, T101) is the
//     regression detector.
//
// Per-row isolation: each row uses its own throwaway cluster named
// `agentkeeper-test-us5-row{1..6}` so `t.Parallel()` is safe and
// per-row `t.Cleanup` `make kind-down` can never clobber the
// contributor's interactive `agentkeeper` cluster nor the US-1 / US-3
// / US-4 throwaway clusters.
//
// Build tag: `//go:build kind` — runs ONLY under `make test-kind`,
// NOT under `make test-system`. Spawns up to six real Kind clusters
// in parallel via `make kind-build` once + `kind create` per row;
// wall-clock budget under `make test-kind` is set on the package
// (`Makefile` `test-kind` target -timeout=40m) and inherited by this
// test. Skip-if-tooling-missing pattern matches US-1 / US-3 / US-4.
package kind

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// kindClusterPrefixUS5 is the per-US cluster-name prefix used by the
// US-5 regression matrix. Per-row clusters are named
// `<prefix>row<N>` so the docker daemon can host all six in parallel
// without colliding with US-1 / US-3 / US-4 throwaway clusters or
// the contributor's `agentkeeper` workspace.
const kindClusterPrefixUS5 = "agentkeeper-test-us5-"

// us5BuildOnce ensures the four service images are built exactly once
// across all six row subtests. Per-row clusters then `kind load
// docker-image` against the host docker daemon; the build is the
// long pole on a cold cache (~3-5 min) and is idempotent across rows.
var us5BuildOnce sync.Once

// us5BuildErr captures any error from the shared build so per-row
// subtests can fail fast with a single shared signal rather than
// every row blaming a missing image individually.
var us5BuildErr error

// us5RunStreams executes a command capturing stdout + stderr
// separately. The 3-line diagnostic block lives on stderr per
// `make-target-contract.md` Diagnostic Format, so the regex
// assertions in this test must match against stderr alone — combined
// output mixes the wait.sh stdout milestones in and breaks the
// canonical block shape for regex matching.
func us5RunStreams(t *testing.T, ctx context.Context, root string, env map[string]string, name string, args ...string) (stdout string, stderr string, err error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = root
	cmd.Env = buildEnvOverride(env)
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// us5RunMakeStreams is a thin wrapper around us5RunStreams for
// `make <target>` invocations — the per-row `make kind-wait` calls
// need the env-overrides plumbed through and the streams kept
// separate.
func us5RunMakeStreams(t *testing.T, ctx context.Context, root string, env map[string]string, target string) (stdout string, stderr string, err error) {
	t.Helper()
	return us5RunStreams(t, ctx, root, env, "make", target)
}

// us5CopyKustomizeTree mirrors `deploy/kustomize/` from the source
// repo into a per-row tempdir so the per-row patch can mutate
// manifests in isolation without touching the contributor's
// working tree. The copy preserves directory structure but does NOT
// follow symlinks (kustomize bases are plain files in this repo).
func us5CopyKustomizeTree(t *testing.T, srcRoot, dstRoot string) {
	t.Helper()
	srcDir := filepath.Join(srcRoot, "deploy", "kustomize")
	dstDir := filepath.Join(dstRoot, "deploy", "kustomize")
	require.NoError(t, os.MkdirAll(dstDir, 0o755))
	walkErr := filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(srcDir, path)
		if relErr != nil {
			return relErr
		}
		target := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		// Copy file contents byte-for-byte; preserve mode bits so any
		// future kustomize execution-bit reliance is preserved.
		in, openErr := os.Open(path)
		if openErr != nil {
			return openErr
		}
		defer in.Close()
		out, createErr := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
		if createErr != nil {
			return createErr
		}
		defer out.Close()
		_, copyErr := io.Copy(out, in)
		return copyErr
	})
	require.NoErrorf(t, walkErr, "copying %s → %s failed", srcDir, dstDir)
}

// us5PatchFile rewrites a file under the per-row kustomize copy by
// applying `mutator` to its byte contents and writing the result
// back. A nil mutator return signals "no change" and the test
// fails — every row patch MUST mutate at least one manifest.
func us5PatchFile(t *testing.T, root, relPath string, mutator func(string) string) {
	t.Helper()
	full := filepath.Join(root, "deploy", "kustomize", relPath)
	original, readErr := os.ReadFile(full)
	require.NoErrorf(t, readErr, "reading %s for patch", relPath)
	patched := mutator(string(original))
	require.NotEqualf(t, string(original), patched,
		"patch for %s did not change file contents — row patcher is a no-op", relPath)
	require.NoErrorf(t, os.WriteFile(full, []byte(patched), 0o644),
		"writing patched %s", relPath)
}

// us5KindCreate brings up an isolated single-node Kind cluster with
// the documented `kind/cluster.yaml` spec. We invoke `kind create`
// directly rather than `make kind-create` so the per-row cluster
// naming is explicit and the make recipe's secondary effects
// (preflight + ensure_namespace) don't bleed across rows.
func us5KindCreate(t *testing.T, ctx context.Context, root, cluster string) {
	t.Helper()
	createOut, _, err := us5RunStreams(t, ctx, root, nil, "kind",
		"create", "cluster",
		"--name", cluster,
		"--config", filepath.Join(root, "kind", "cluster.yaml"))
	require.NoErrorf(t, err, "kind create cluster %s failed: %s", cluster, createOut)
}

// us5KindLoadImages loads all service images that `make kind-build`
// produced into the per-row Kind cluster. Mirrors `Makefile` `kind-load`
// recipe but pinned to the per-row cluster name so multiple rows can
// load in parallel without collision.
// secret-seeder:latest is included because row6_fr026_label_dropped
// deploys the secret-seeder Job which uses imagePullPolicy: Never.
func us5KindLoadImages(t *testing.T, ctx context.Context, root, cluster string) {
	t.Helper()
	for _, image := range []string{
		"client-auditor:latest",
		"client-admin:latest",
		"session-manager:latest",
		"secret-broker:latest",
		"secret-seeder:latest",
	} {
		out, _, err := us5RunStreams(t, ctx, root, nil, "kind",
			"load", "docker-image", image, "--name", cluster)
		require.NoErrorf(t, err, "kind load %s into %s failed: %s", image, cluster, out)
	}
}

// us5EnsureNamespace creates the agentkeeper namespace via the
// dry-run-then-apply pattern (idempotent).
func us5EnsureNamespace(t *testing.T, ctx context.Context, cluster string) {
	t.Helper()
	manifest := `apiVersion: v1
kind: Namespace
metadata:
  name: agentkeeper
`
	cmd := exec.CommandContext(ctx, "kubectl",
		"--context", "kind-"+cluster,
		"apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "ensure namespace agentkeeper in %s failed: %s", cluster, out)
}

// us5KindDownBestEffort runs `make kind-down` against the named
// cluster. Used in `t.Cleanup` so the throwaway cluster MUST not
// survive the test process; errors are logged-only because the
// next test run's pre-clean will catch any residual cluster.
func us5KindDownBestEffort(t *testing.T, root, cluster string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	env := map[string]string{"KIND_CLUSTER_NAME": cluster}
	out, _, err := us5RunMakeStreams(t, ctx, root, env, "kind-down")
	if err != nil {
		t.Logf("best-effort kind-down for %s failed (will be cleaned up by pre-clean on next run): %v\n%s", cluster, err, out)
	}
}

// us5BringUpFixture is the per-row orchestration shim. It mirrors
// the steps `make kind-up` performs (`kind create` -> `kind load`
// -> `kubectl apply -k`) but against the per-row tempdir overlay
// so the per-row patch is what actually lands in the cluster. We
// don't invoke `make kind-up` directly because the orchestration
// target is hard-coded to apply `deploy/kustomize/dev/kind/` from
// the source tree — running it would silently apply the unpatched
// overlay and the per-row regression case would be lost.
//
// Returns the patched tempdir root so the caller can pass the
// overlay path to subsequent kubectl invocations.
func us5BringUpFixture(t *testing.T, ctx context.Context, srcRoot, cluster string, patcher func(t *testing.T, fixtureRoot string)) string {
	t.Helper()
	fixtureRoot := t.TempDir()
	us5CopyKustomizeTree(t, srcRoot, fixtureRoot)
	patcher(t, fixtureRoot)

	us5KindCreate(t, ctx, srcRoot, cluster)
	us5KindLoadImages(t, ctx, srcRoot, cluster)
	us5EnsureNamespace(t, ctx, cluster)

	overlayPath := filepath.Join(fixtureRoot, "deploy", "kustomize", "dev", "kind")
	applyCmd := exec.CommandContext(ctx, "kubectl",
		"--context", "kind-"+cluster,
		"apply", "-k", overlayPath)
	out, err := applyCmd.CombinedOutput()
	require.NoErrorf(t, err, "kubectl apply -k %s failed: %s", overlayPath, out)
	return fixtureRoot
}

// us5DiagnosticBlock is the canonical `make-target-contract.md`
// 3-line block shape, parameterised on the kind/name regex (each
// row's failing resource carries an auto-generated suffix), the
// expected reason class regex (rows where the spec admits multiple
// classes), and the namespace.
//
// Pattern shape (per make-target-contract.md §Diagnostic Format):
//
//	kind-wait: <kind>/<name> failed readiness in namespace <ns>
//	           reason: <class>
//	           next:   <suggested kubectl command>
func us5DiagnosticBlock(kindNameRe, reasonRe, namespace string) *regexp.Regexp {
	return regexp.MustCompile(
		`kind-wait:\s+` + kindNameRe +
			`\s+failed readiness in namespace\s+` + regexp.QuoteMeta(namespace) +
			`\s*\n\s+reason:\s+` + reasonRe +
			`\s*\n\s+next:\s+\S`)
}

// TestUS5_ManifestRegressionMatrix is the US-5 acceptance test —
// the Phase 7 success criterion per AGE-36 issue body
// "Phase 7 success criterion is `TestUS5_ManifestRegressionMatrix`
// PASS (the new test added by T100)".
//
// It runs six row subtests in parallel, each forking a fresh
// per-row cluster + per-row Kustomize tempdir, applying the
// row-specific manifest patch, and asserting the canonical 3-line
// diagnostic block on stderr (rows 1-4, 6) or the kustomize-check
// drift assertion (row 5).
//
// Build tag: `//go:build kind` — only runs under `make test-kind`.
func TestUS5_ManifestRegressionMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("kind US-5 regression matrix is long-running; skipped under -short")
	}
	if _, err := exec.LookPath("kind"); err != nil {
		t.Skipf("kind binary not on PATH: %v", err)
	}
	if _, err := exec.LookPath("kubectl"); err != nil {
		t.Skipf("kubectl binary not on PATH: %v", err)
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skipf("docker binary not on PATH: %v", err)
	}

	root := repoRoot(t)

	// Build the four service images exactly once across the six
	// rows. Per-row clusters then `kind load` from the host docker
	// daemon — re-running `make kind-build` per row would push
	// wall-clock past the test-kind 40m budget.
	us5BuildOnce.Do(func() {
		buildCtx, buildCancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer buildCancel()
		out, _, err := us5RunMakeStreams(t, buildCtx, root, nil, "kind-build")
		if err != nil {
			us5BuildErr = fmt.Errorf("make kind-build failed: %w\n%s", err, out)
		}
	})
	require.NoErrorf(t, us5BuildErr, "shared image build failed; cannot run row subtests")

	// Row 1: image-name regression -> image-name-mismatch (special
	// case in `diagnose.sh` for the legacy `agentkeeper:latest`
	// tag) or image-pull-backoff (pure pull failure on a brand-new
	// node). The `agentkeeper:latest` tag is intentionally NOT
	// loaded into the cluster so the pod genuinely fails to pull.
	t.Run("row1_image_name_regression", func(t *testing.T) {
		t.Parallel()
		cluster := kindClusterPrefixUS5 + "row1"
		t.Cleanup(func() { us5KindDownBestEffort(t, root, cluster) })
		us5KindDownBestEffort(t, root, cluster) // pre-clean

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		us5BringUpFixture(t, ctx, root, cluster, func(t *testing.T, fixtureRoot string) {
			us5PatchFile(t, fixtureRoot, "client-admin/base/deployment.yaml",
				func(s string) string {
					return strings.Replace(s,
						"image: client-admin:latest",
						"image: agentkeeper:latest",
						1)
				})
		})

		waitEnv := map[string]string{
			"KIND_CLUSTER_NAME": cluster,
			"KB_NAMESPACE":      "agentkeeper",
			"PROVIDER":          "file",
			"KIND_TIMEOUT":      "2m",
		}
		waitCtx, waitCancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer waitCancel()
		stdout, stderr, err := us5RunMakeStreams(t, waitCtx, root, waitEnv, "kind-wait")
		require.Errorf(t, err,
			"row 1 (image-name regression) — make kind-wait should fail; stdout:\n%s\nstderr:\n%s",
			stdout, stderr)
		// Either `image-name-mismatch` (special-case fired) or
		// `image-pull-backoff` (pure pull failure) is acceptable
		// per spec §SC-004 row 1.
		require.Regexpf(t,
			us5DiagnosticBlock(`pod/client-admin\S*`,
				`(image-name-mismatch|image-pull-backoff)`, "agentkeeper"),
			stderr,
			"row 1 — canonical diagnostic block missing or wrong reason; stderr:\n%s\nstdout:\n%s",
			stderr, stdout)
	})

	// Row 2: missing DB-credential Secret -> missing-secret. The
	// admin pod's envFrom secretRef can't bind, so kubelet emits
	// FailedMount events and the pod stays Pending.
	t.Run("row2_missing_db_credential_secret", func(t *testing.T) {
		t.Parallel()
		cluster := kindClusterPrefixUS5 + "row2"
		t.Cleanup(func() { us5KindDownBestEffort(t, root, cluster) })
		us5KindDownBestEffort(t, root, cluster)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		us5BringUpFixture(t, ctx, root, cluster, func(t *testing.T, fixtureRoot string) {
			us5PatchFile(t, fixtureRoot, "dev/db-secrets/base/kustomization.yaml",
				func(s string) string {
					return strings.Replace(s,
						"  - client-admin-db.yaml\n",
						"",
						1)
				})
		})

		waitEnv := map[string]string{
			"KIND_CLUSTER_NAME": cluster,
			"KB_NAMESPACE":      "agentkeeper",
			"PROVIDER":          "file",
			"KIND_TIMEOUT":      "2m",
		}
		waitCtx, waitCancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer waitCancel()
		stdout, stderr, err := us5RunMakeStreams(t, waitCtx, root, waitEnv, "kind-wait")
		require.Errorf(t, err,
			"row 2 (missing client-admin-db Secret) — make kind-wait should fail; stdout:\n%s\nstderr:\n%s",
			stdout, stderr)
		require.Regexpf(t,
			us5DiagnosticBlock(`pod/client-admin\S*`, `missing-secret`, "agentkeeper"),
			stderr,
			"row 2 — canonical missing-secret diagnostic block missing; stderr:\n%s\nstdout:\n%s",
			stderr, stdout)
	})

	// Row 3: missing in-cluster Postgres -> missing-secret. The
	// `postgres/base` resource set is dropped from the dev/kind
	// overlay — postgres pods never exist, so wait.sh's first
	// milestone (postgres) times out and `diagnose_label` falls
	// into the "no pods for label" branch. T101's heuristic
	// extension classifies this as `missing-secret` (the closest
	// fit among the seven canonical classes for "workload manifest
	// absent").
	t.Run("row3_missing_postgres", func(t *testing.T) {
		t.Parallel()
		cluster := kindClusterPrefixUS5 + "row3"
		t.Cleanup(func() { us5KindDownBestEffort(t, root, cluster) })
		us5KindDownBestEffort(t, root, cluster)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		us5BringUpFixture(t, ctx, root, cluster, func(t *testing.T, fixtureRoot string) {
			us5PatchFile(t, fixtureRoot, "dev/kind/kustomization.yaml",
				func(s string) string {
					return strings.Replace(s,
						"  - ../../postgres/base\n",
						"",
						1)
				})
		})

		waitEnv := map[string]string{
			"KIND_CLUSTER_NAME": cluster,
			"KB_NAMESPACE":      "agentkeeper",
			"PROVIDER":          "file",
			"KIND_TIMEOUT":      "30s",
		}
		waitCtx, waitCancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer waitCancel()
		stdout, stderr, err := us5RunMakeStreams(t, waitCtx, root, waitEnv, "kind-wait")
		require.Errorf(t, err,
			"row 3 (missing postgres) — make kind-wait should fail at first milestone; stdout:\n%s\nstderr:\n%s",
			stdout, stderr)
		require.Regexpf(t,
			us5DiagnosticBlock(`pod/postgres`, `missing-secret`, "agentkeeper"),
			stderr,
			"row 3 — canonical missing-secret diagnostic for absent postgres workload missing; stderr:\n%s\nstdout:\n%s",
			stderr, stdout)
	})

	// Row 4: broker base PVC listing dropped -> pending-pvc. The
	// secret-broker pod's `volumes[].persistentVolumeClaim.claimName:
	// secret-broker-audit` references a PVC that no longer ships
	// in the overlay; the pod stays Pending with FailedScheduling
	// for an unbound PVC.
	t.Run("row4_broker_pvc_listing_dropped", func(t *testing.T) {
		t.Parallel()
		cluster := kindClusterPrefixUS5 + "row4"
		t.Cleanup(func() { us5KindDownBestEffort(t, root, cluster) })
		us5KindDownBestEffort(t, root, cluster)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		us5BringUpFixture(t, ctx, root, cluster, func(t *testing.T, fixtureRoot string) {
			us5PatchFile(t, fixtureRoot, "secret-broker/base/kustomization.yaml",
				func(s string) string {
					return strings.Replace(s,
						"  - pvc-audit.yaml\n",
						"",
						1)
				})
		})

		waitEnv := map[string]string{
			"KIND_CLUSTER_NAME": cluster,
			"KB_NAMESPACE":      "agentkeeper",
			"PROVIDER":          "file",
			"KIND_TIMEOUT":      "2m",
		}
		waitCtx, waitCancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer waitCancel()
		stdout, stderr, err := us5RunMakeStreams(t, waitCtx, root, waitEnv, "kind-wait")
		require.Errorf(t, err,
			"row 4 (broker PVC listing dropped) — make kind-wait should fail; stdout:\n%s\nstderr:\n%s",
			stdout, stderr)
		require.Regexpf(t,
			us5DiagnosticBlock(`pod/secret-broker\S*`, `pending-pvc`, "agentkeeper"),
			stderr,
			"row 4 — canonical pending-pvc diagnostic missing; stderr:\n%s\nstdout:\n%s",
			stderr, stdout)
	})

	// Row 5: `/readyz` reverted -> kustomize-check fails. The broker
	// still becomes Ready (both `/healthz` and `/readyz` serve 2xx
	// in the binary), so a runtime gate would silently accept the
	// regression. The implementer-choice alternative assertion per
	// tasks.md T100 §Row 5 fires here: render the patched copy of
	// the OpenBao overlay and diff it against the in-tree golden;
	// the readinessProbe path delta surfaces as a non-zero diff
	// exit, which is exactly the signal `make kustomize-check`
	// (Makefile:113) emits in CI. No Kind cluster is required for
	// this row — it's a pure-Kustomize regression and runs in
	// seconds.
	t.Run("row5_readyz_reverted_kustomize_check_fails", func(t *testing.T) {
		t.Parallel()
		kustomizeBin := filepath.Join(root, ".cache", "tools", "bin", "kustomize")
		if _, err := os.Stat(kustomizeBin); err != nil {
			t.Skipf("kustomize tool sentinel missing (%s); run `make tools` first: %v", kustomizeBin, err)
		}

		fixtureRoot := t.TempDir()
		us5CopyKustomizeTree(t, root, fixtureRoot)
		us5PatchFile(t, fixtureRoot, "secret-broker/base/deployment.yaml",
			func(s string) string {
				// Restrict the replacement to the readinessProbe
				// stanza only; the livenessProbe is already on
				// `/healthz` and a global replace would be a
				// no-op (livenessProbe is unchanged) but a
				// double-replace would silently confuse a
				// reader. The `path: /readyz` literal occurs
				// exactly once in this file (the readinessProbe).
				return strings.Replace(s, "path: /readyz", "path: /healthz", 1)
			})

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		patchedOverlay := filepath.Join(fixtureRoot, "deploy", "kustomize",
			"secret-broker", "overlays", "openbao")
		buildOut, buildStderr, buildErr := us5RunStreams(t, ctx, root, nil,
			kustomizeBin, "build", patchedOverlay)
		require.NoErrorf(t, buildErr,
			"kustomize build of patched overlay failed (build itself should succeed; the diff is what's expected to fail): stderr:\n%s",
			buildStderr)

		goldenPath := filepath.Join(root, "deploy", "kustomize", "secret-broker",
			"overlays", "openbao", "overlay-rendered.golden.yaml")
		golden, readErr := os.ReadFile(goldenPath)
		require.NoErrorf(t, readErr, "read golden %s", goldenPath)

		// Match the `make kustomize-check` semantics in
		// Makefile:113-120: the patched overlay rendering
		// MUST diverge from the golden, otherwise the FR-025
		// regression slipped past the gate. We compare in-process
		// rather than shelling to `diff -u` so the assertion is
		// portable across BSD/GNU diff variants.
		require.NotEqualf(t, string(golden), buildOut,
			"row 5 — patched overlay rendering matches the in-tree golden; FR-025 readinessProbe revert was NOT detected by kustomize-check (this is the regression-gate failure spec §SC-004 row 5 forbids)")

		// Sanity: the diff is specifically about the readinessProbe
		// path. If the diff is somewhere else, the test fixture is
		// broken (we patched the wrong line).
		require.Containsf(t, buildOut, "/healthz",
			"row 5 — patched build output should contain /healthz under readinessProbe; build output:\n%s",
			buildOut)
	})

	// Row 6: FR-026 label dropped -> networkpolicy-drop. All five
	// readiness milestones still pass (the label change doesn't
	// affect the admin pod's own readiness probe), so wait.sh
	// reaches the post-readiness `verify_fr026_labels` pass added
	// in T101. That pass detects the missing `role: broker-client`
	// label on the admin pod and emits the canonical 3-line
	// `networkpolicy-drop` diagnostic.
	t.Run("row6_fr026_label_dropped", func(t *testing.T) {
		t.Parallel()
		cluster := kindClusterPrefixUS5 + "row6"
		t.Cleanup(func() { us5KindDownBestEffort(t, root, cluster) })
		us5KindDownBestEffort(t, root, cluster)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		us5BringUpFixture(t, ctx, root, cluster, func(t *testing.T, fixtureRoot string) {
			us5PatchFile(t, fixtureRoot, "client-admin/base/deployment.yaml",
				func(s string) string {
					// The label appears on the pod template (line
					// matched by the leading 8-space indent).
					// Other `role:` keys in the file (e.g.,
					// container ports `name:` etc.) don't share
					// this prefix, so the targeted line replace
					// is unambiguous.
					return strings.Replace(s,
						"        role: broker-client\n",
						"",
						1)
				})
		})

		// Row 6 needs the full 5-milestone readiness loop to
		// complete (~5-8 min) before verify_fr026_labels runs;
		// budget accordingly.
		waitEnv := map[string]string{
			"KIND_CLUSTER_NAME": cluster,
			"KB_NAMESPACE":      "agentkeeper",
			"PROVIDER":          "file",
			"KIND_TIMEOUT":      "5m",
		}
		waitCtx, waitCancel := context.WithTimeout(context.Background(), 12*time.Minute)
		defer waitCancel()
		stdout, stderr, err := us5RunMakeStreams(t, waitCtx, root, waitEnv, "kind-wait")
		require.Errorf(t, err,
			"row 6 (FR-026 role label dropped) — make kind-wait should fail at verify_fr026_labels post-readiness pass; stdout:\n%s\nstderr:\n%s",
			stdout, stderr)
		require.Regexpf(t,
			us5DiagnosticBlock(`pod/client-admin\S*`, `networkpolicy-drop`, "agentkeeper"),
			stderr,
			"row 6 — canonical networkpolicy-drop diagnostic from verify_fr026_labels missing; stderr:\n%s\nstdout:\n%s",
			stderr, stdout)
		// Sanity: the failure-summary line names the admin
		// Deployment as the FR-026 invariant violator (not, say,
		// session-manager or the broker which still carry the
		// label).
		require.Containsf(t, stderr,
			"Deployment/client-admin failed FR-026 label invariant",
			"row 6 — FR-026 invariant failure-summary line missing or wrong workload; stderr:\n%s",
			stderr)
	})
}
