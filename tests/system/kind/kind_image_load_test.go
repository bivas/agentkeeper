//go:build kind

package kind

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const kindProbeBusyboxImage = "busybox:1.36"

// loadKindImage pulls (if needed) and kind-loads imageRef into clusterName via
// kind/scripts/e2e/load-image.sh — the shared single-platform workaround for
// multi-arch manifest-list images (kubernetes-sigs/kind#3795, #4066).
func loadKindImage(t *testing.T, ctx context.Context, root, imageRef, clusterName string) {
	t.Helper()
	script := filepath.Join(root, "kind/scripts/e2e/load-image.sh")
	cmd := exec.CommandContext(ctx, "bash", script, imageRef, clusterName)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "load-image.sh %s into %s failed: %s", imageRef, clusterName, out)
}

// preloadProbeBusyboxImage preloads busybox:1.36 ahead of NetworkPolicy probe
// pods so they do not pay a fresh-registry-pull penalty on top of Calico's
// iptables/eBPF programming latency (COMPLETE_REVIEW.md gap b).
func preloadProbeBusyboxImage(t *testing.T, ctx context.Context, clusterName string) {
	t.Helper()
	loadKindImage(t, ctx, repoRoot(t), kindProbeBusyboxImage, clusterName)
}
