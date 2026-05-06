//go:build kind

// US-3 acceptance gate: standalone `make kind-wait` recovery loop +
// per-class diagnostic shape (specs/010-kind-up-dev §US-3 / FR-007 /
// SC-004).
//
// This file gates the make-target-contract.md §Diagnostic Format —
// `kind-wait` MUST emit a 3-line block on stderr that names the
// failing `<kind>/<name>`, the root-cause class, and a suggested next
// kubectl command. The block shape is part of the contributor-facing
// contract; deviating from the shape is a contract break.
//
// Build tag: `//go:build kind` — runs ONLY under `make test-kind`,
// NOT under `make test-system`. Spawns a real Kind cluster via
// `make kind-up`; takes 8–12 minutes wall-clock and requires a
// running Docker daemon.
//
// Cluster name is intentionally distinct from US-1 (`agentkeeper-test-us1`)
// AND from the contributor default (`agentkeeper`) so an interactive
// `make kind-up` workspace is never clobbered, and so US-1 + US-3 can
// run concurrently on a CI worker without colliding.
package kind

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// kindClusterNameUS3 is the throwaway cluster name for this test. The
// `agentkeeper-test-us3` suffix mirrors the per-US convention from US-1
// (T044) so a contributor running `make kind-up` interactively or
// `make test-kind` for a different US is never clobbered.
const kindClusterNameUS3 = "agentkeeper-test-us3"

// us3RunMakeStreams runs a make target and returns stdout + stderr
// separately (vs the package-level runMake helper which combines them).
// The diagnostic-class assertions need to match against stderr alone
// because the contract is "diagnostic on stderr" — we capture stdout
// too only for failure-time logging.
func us3RunMakeStreams(t *testing.T, ctx context.Context, root string, env map[string]string, target string) (stdout string, stderr string, err error) {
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

// us3KubectlApplyStdin pipes a manifest to `kubectl apply -f -` and
// returns combined stdout/stderr.
func us3KubectlApplyStdin(t *testing.T, ctx context.Context, namespace, manifest string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "kubectl",
		"--context", "kind-"+kindClusterNameUS3,
		"-n", namespace,
		"apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// us3CreateNamespace creates ns; AlreadyExists is treated as success
// so the test is re-runnable when an earlier failure left the
// namespace behind.
func us3CreateNamespace(t *testing.T, ctx context.Context, ns string) {
	t.Helper()
	out, err := runKubectl(t, ctx,
		"--context", "kind-"+kindClusterNameUS3,
		"create", "namespace", ns)
	if err != nil && !strings.Contains(out, "AlreadyExists") {
		t.Fatalf("create namespace %s failed: %s", ns, out)
	}
}

// us3DeleteNamespace asynchronously deletes a test namespace. We do
// NOT block on the namespace going away — finalizers can take 30+s
// in Kind and the next subtest's namespace is independent.
func us3DeleteNamespace(ns string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl",
		"--context", "kind-"+kindClusterNameUS3,
		"delete", "namespace", ns,
		"--ignore-not-found=true",
		"--wait=false")
	_ = cmd.Run()
}

// us3PollPod retries fn every 2s until it returns nil or d elapses.
// Used to wait for a deliberately-broken pod to actually enter the
// failure state we want to diagnose, so kind-wait sees a deterministic
// shape rather than a transient one (Pending-no-events vs Pending-with-FailedScheduling).
func us3PollPod(d time.Duration, fn func() error) error {
	deadline := time.Now().Add(d)
	var lastErr error
	for time.Now().Before(deadline) {
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(2 * time.Second)
	}
	if lastErr == nil {
		return fmt.Errorf("polling deadline exceeded")
	}
	return lastErr
}

// us3WaitForWaitingReason polls until the pod's first containerStatus
// waiting.reason equals want. Used for image-pull-backoff and
// crashloop preconditions where the failing state is in the pod JSON.
func us3WaitForWaitingReason(t *testing.T, ns, pod, want string, d time.Duration) error {
	t.Helper()
	return us3PollPod(d, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := runKubectl(t, ctx,
			"--context", "kind-"+kindClusterNameUS3,
			"-n", ns,
			"get", "pod", pod,
			"-o", "jsonpath={.status.containerStatuses[0].state.waiting.reason}")
		if err != nil {
			return fmt.Errorf("kubectl get pod %s failed: %w (%s)", pod, err, out)
		}
		got := strings.TrimSpace(out)
		if got == want {
			return nil
		}
		return fmt.Errorf("waiting.reason=%q (want %q)", got, want)
	})
}

// us3WaitForDescribeContains polls until `kubectl describe pod`
// output contains want. Used for pending-pvc + missing-secret
// preconditions because the FailedScheduling / FailedMount evidence
// lives in the pod's events list, not the pod JSON.
func us3WaitForDescribeContains(t *testing.T, ns, pod, want string, d time.Duration) error {
	t.Helper()
	return us3PollPod(d, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, _ := runKubectl(t, ctx,
			"--context", "kind-"+kindClusterNameUS3,
			"-n", ns,
			"describe", "pod", pod)
		if strings.Contains(out, want) {
			return nil
		}
		return fmt.Errorf("describe pod %s did not contain %q", pod, want)
	})
}

// TestKindWait_USThree is the US-3 acceptance test.
//
// It asserts the FR-007 + SC-004 contract:
//
//	(a) `kubectl delete pod -l app=secret-broker` followed by
//	    `make kind-wait` exits 0 once the broker Deployment
//	    respawns the pod, AND the canonical `kind-wait: secret-broker
//	    Ready (PT…S)` milestone line fires after the restart (no
//	    silent block, FR-007).
//	(b) For each of the four root-cause classes named in the spec
//	    `image-pull-backoff`, `pending-pvc`, `missing-secret`,
//	    `crashloop`) — patching a fixture manifest into a fresh test
//	    namespace produces a non-zero `make kind-wait` exit AND the
//	    canonical 3-line diagnostic block on stderr that names the
//	    failing `<kind>/<name>` and the expected root-cause class.
//
// The cluster is created once at top-level and reused across all
// subtests. Each diagnostic subtest applies its broken pod into an
// isolated namespace so the recovery scenario's healthy
// `agentkeeper` namespace is never disturbed.
//
// Build tag: `//go:build kind` — only runs under `make test-kind`.
func TestKindWait_USThree(t *testing.T) {
	if testing.Short() {
		t.Skip("kind US-3 test is long-running; skipped under -short")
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
	env := map[string]string{
		"KIND_CLUSTER_NAME": kindClusterNameUS3,
		"KB_NAMESPACE":      "agentkeeper",
		"PROVIDER":          "file",
	}

	// Tear down any leftover cluster from a prior failed run, then
	// schedule a final teardown.
	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "kind-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "kind-down")
	})

	// Bring the cluster up once. 12 min budget — same as US-1 (covers
	// SC-001's 10 min budget plus image-build headroom on a cold
	// docker cache).
	upCtx, upCancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "kind-up")
	require.NoErrorf(t, upErr, "make kind-up failed: %s", upOut)

	// (a) Recovery — delete the broker pod, run `make kind-wait`, and
	// require both exit 0 AND the canonical `kind-wait: secret-broker
	// Ready (PT…S)` milestone in the captured stdout (FR-007 "no silent
	// block": the recovery scenario only passes when the broker-Ready
	// milestone fires, which exercises wait_for_pod's success path).
	t.Run("recovery_after_broker_pod_delete", func(t *testing.T) {
		delCtx, delCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer delCancel()
		out, err := runKubectl(t, delCtx,
			"--context", "kind-"+kindClusterNameUS3,
			"-n", "agentkeeper",
			"delete", "pod", "-l", "app=secret-broker",
			"--wait=true",
			"--timeout=20s")
		require.NoErrorf(t, err, "delete broker pod failed: %s", out)

		// 3m timeout per kind-wait step — generous enough that a cold
		// rolling restart of the broker (image already loaded; pod
		// just needs to schedule + Ready) lands well under the budget.
		waitEnv := make(map[string]string, len(env)+1)
		for k, v := range env {
			waitEnv[k] = v
		}
		waitEnv["KIND_TIMEOUT"] = "3m"

		waitCtx, waitCancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer waitCancel()
		waitOut, waitErr := runMake(t, waitCtx, root, waitEnv, "kind-wait")
		require.NoErrorf(t, waitErr, "make kind-wait after broker delete failed: %s", waitOut)
		require.Regexpf(t, regexp.MustCompile(`kind-wait:\s+secret-broker\s+Ready\s+\(PT[0-9.]+S\)`),
			waitOut,
			"expected canonical 'secret-broker Ready (PT…S)' milestone after recovery; got:\n%s",
			waitOut)
	})

	// (b) Per-class deliberate-regression diagnostic — for each of
	// the four root-cause classes named in spec §SC-004 +
	// make-target-contract.md §Diagnostic Format, apply a fixture pod
	// labelled `app=postgres` so wait.sh fails on the very first
	// milestone (postgres) and diagnose_label inspects our broken
	// pod, emits the canonical 3-line block, and the kind-wait recipe
	// exits non-zero. The pod name is `postgres` and the namespace is
	// per-subtest so the regex assertion is fully deterministic.
	type diagCase struct {
		name     string
		ns       string
		manifest string
		// preCheck blocks until the pod has actually entered the
		// failure state we want to diagnose; without it the test is
		// racy — kubectl wait may time out before kubelet has emitted
		// the FailedMount / FailedScheduling event diagnose.sh greps
		// for, and we'd see `unknown` instead of the expected class.
		preCheck func(t *testing.T, ns string)
		// reason is the expected root-cause class string in the
		// 3-line diagnostic block (line 2: `reason: <class>`).
		reason string
	}

	cases := []diagCase{
		{
			name:   "image-pull-backoff",
			ns:     "us3-image-pull-backoff",
			reason: "image-pull-backoff",
			manifest: `apiVersion: v1
kind: Pod
metadata:
  name: postgres
  labels:
    app: postgres
spec:
  containers:
    - name: main
      image: example.invalid/agentkeeper-us3-missing:notreal
      imagePullPolicy: Always
`,
			preCheck: func(t *testing.T, ns string) {
				require.NoErrorf(t,
					us3WaitForWaitingReason(t, ns, "postgres", "ImagePullBackOff", 90*time.Second),
					"pod postgres in %s never reached ImagePullBackOff", ns)
			},
		},
		{
			name:   "pending-pvc",
			ns:     "us3-pending-pvc",
			reason: "pending-pvc",
			manifest: `apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: us3-pending-pvc
spec:
  storageClassName: us3-nonexistent-storage-class
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 16Mi
---
apiVersion: v1
kind: Pod
metadata:
  name: postgres
  labels:
    app: postgres
spec:
  containers:
    - name: main
      image: busybox:1.36
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: us3-pending-pvc
`,
			preCheck: func(t *testing.T, ns string) {
				require.NoErrorf(t,
					us3WaitForDescribeContains(t, ns, "postgres",
						"unbound immediate PersistentVolumeClaims", 90*time.Second),
					"pod postgres in %s never showed FailedScheduling for unbound PVC", ns)
			},
		},
		{
			name:   "missing-secret",
			ns:     "us3-missing-secret",
			reason: "missing-secret",
			manifest: `apiVersion: v1
kind: Pod
metadata:
  name: postgres
  labels:
    app: postgres
spec:
  containers:
    - name: main
      image: busybox:1.36
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: secrets
          mountPath: /secrets
          readOnly: true
  volumes:
    - name: secrets
      secret:
        secretName: us3-secret-does-not-exist
`,
			preCheck: func(t *testing.T, ns string) {
				require.NoErrorf(t,
					us3WaitForDescribeContains(t, ns, "postgres",
						"us3-secret-does-not-exist", 90*time.Second),
					"pod postgres in %s never showed FailedMount for missing secret", ns)
			},
		},
		{
			name:   "crashloop",
			ns:     "us3-crashloop",
			reason: "crashloop",
			// The busybox container exits 1 → kubelet restarts it → second
			// crash → CrashLoopBackOff. Without a readinessProbe, the pod's
			// Ready=true condition flips ON during the brief running window
			// between BackOff cycles, which lets wait.sh's `kubectl wait
			// --for=condition=Ready -l app=postgres` succeed and move on
			// to the next milestone (client-admin) — and diagnose_label
			// then runs against the wrong app, returning `reason:
			// unknown`. The failing readinessProbe pins Ready=false
			// regardless of container running state, so the postgres
			// milestone is the deterministic failure point and
			// diagnose.sh observes the CrashLoopBackOff
			// containerStatuses[0].state.waiting.reason.
			manifest: `apiVersion: v1
kind: Pod
metadata:
  name: postgres
  labels:
    app: postgres
spec:
  restartPolicy: Always
  containers:
    - name: main
      image: busybox:1.36
      command: ["sh", "-c", "echo us3-crashing && exit 1"]
      readinessProbe:
        exec:
          command: ["false"]
        initialDelaySeconds: 0
        periodSeconds: 1
        failureThreshold: 1
`,
			preCheck: func(t *testing.T, ns string) {
				// CrashLoopBackOff appears after ≥2 restart cycles, so
				// 120s is the realistic floor (kubelet backoff is
				// 10s → 20s → 40s, plus the container's 1s sleep).
				require.NoErrorf(t,
					us3WaitForWaitingReason(t, ns, "postgres", "CrashLoopBackOff", 120*time.Second),
					"pod postgres in %s never reached CrashLoopBackOff", ns)
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run("diagnostic_"+tc.name, func(t *testing.T) {
			setupCtx, setupCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer setupCancel()
			us3CreateNamespace(t, setupCtx, tc.ns)
			t.Cleanup(func() { us3DeleteNamespace(tc.ns) })

			applyOut, err := us3KubectlApplyStdin(t, setupCtx, tc.ns, tc.manifest)
			require.NoErrorf(t, err, "kubectl apply for %s failed: %s", tc.name, applyOut)

			tc.preCheck(t, tc.ns)

			// Per-subtest env override — KB_NAMESPACE points wait.sh
			// at the broken pod, KIND_TIMEOUT=10s keeps the failing
			// `kubectl wait` short (we've already pre-checked the
			// failure state, so 10s is enough to surface non-Ready).
			diagEnv := make(map[string]string, len(env)+2)
			for k, v := range env {
				diagEnv[k] = v
			}
			diagEnv["KB_NAMESPACE"] = tc.ns
			diagEnv["KIND_TIMEOUT"] = "10s"

			waitCtx, waitCancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer waitCancel()
			waitOut, waitErrOut, waitErr := us3RunMakeStreams(t, waitCtx, root, diagEnv, "kind-wait")
			require.Errorf(t, waitErr,
				"make kind-wait against broken %s namespace should have failed; stdout:\n%s\nstderr:\n%s",
				tc.name, waitOut, waitErrOut)

			// Regex-assert the canonical 3-line diagnostic block per
			// make-target-contract.md §Diagnostic Format. Lines:
			//   1. `kind-wait: pod/postgres failed readiness in namespace <ns>`
			//   2. `           reason: <class>`
			//   3. `           next:   <suggested kubectl command>`
			// The pod name we use is `postgres` so the regex is fully
			// deterministic; the namespace is per-subtest.
			diagPattern := regexp.MustCompile(
				`kind-wait:\s+pod/postgres\s+failed readiness in namespace\s+` +
					regexp.QuoteMeta(tc.ns) +
					`\s*\n\s+reason:\s+` + regexp.QuoteMeta(tc.reason) +
					`\s*\n\s+next:\s+\S`)
			require.Regexpf(t, diagPattern, waitErrOut,
				"expected canonical 3-line diagnostic block on stderr with reason=%q;\nstderr:\n%s\nstdout:\n%s",
				tc.reason, waitErrOut, waitOut)
		})
	}
}
