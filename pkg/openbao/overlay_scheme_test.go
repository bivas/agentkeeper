package openbao

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// overlayConfigMapPath resolves the OpenBao Kustomize overlay ConfigMap
// relative to this test package. The overlay lives at
// deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml in the
// repo root; pkg/openbao is two directories deep.
func overlayConfigMapPath(t *testing.T) string {
	t.Helper()
	const rel = "../../deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml"
	abs, err := filepath.Abs(rel)
	if err != nil {
		t.Fatalf("resolve overlay path: %v", err)
	}
	return abs
}

// TestOverlayConfigMap_OpenBaoAddress_UsesHTTPS guards CISO binding
// criterion #1 at IaC time: the OpenBao overlay ConfigMap MUST pin
// `provider.openbao.address` to an `https://` URL so the mounted
// mTLS client material is exercised (FR-105 end-to-end). Replaces
// the `scripts/tests/lint-overlay-http-scheme_test.sh` advisory
// tripwire retired in AGE-394 (commit `55dabc9`, bivas finding #4).
func TestOverlayConfigMap_OpenBaoAddress_UsesHTTPS(t *testing.T) {
	path := overlayConfigMapPath(t)
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	addressPattern := regexp.MustCompile(`^\s*address:\s*"(\S+)"\s*$`)
	var hits []string
	var sawOpenBaoBlock bool
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := scanner.Text()
		if strings.Contains(line, "openbao:") && !strings.Contains(line, "http") {
			sawOpenBaoBlock = true
		}
		m := addressPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		addr := m[1]
		if !strings.Contains(addr, "openbao") {
			continue
		}
		hits = append(hits, addr)
		if !strings.HasPrefix(strings.ToLower(addr), "https://") {
			t.Errorf("overlay configmap line %d pins openbao address to %q; expected https:// scheme (FR-105 / CISO criterion #1)", lineNum, addr)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}

	if !sawOpenBaoBlock {
		t.Fatalf("overlay configmap at %s does not declare an openbao provider block — test anchor is stale", path)
	}
	if len(hits) == 0 {
		t.Fatalf("overlay configmap at %s has no openbao address: line — test anchor is stale", path)
	}
}

// TestOverlayConfigMap_NoPlainHTTPForCredentialBackends enforces
// defense-in-depth: no overlay ConfigMap line may point a plaintext
// `http://` URL at a credential-backend hostname (openbao, vault,
// aws-kms, azure-kv, gcp-kms). Comment lines are ignored. Replaces
// the sibling-sweep assertion of the retired AGE-394 shell tripwire.
func TestOverlayConfigMap_NoPlainHTTPForCredentialBackends(t *testing.T) {
	path := overlayConfigMapPath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	backends := []string{"openbao", "vault", "aws-kms", "azure-kv", "gcp-kms"}
	for lineNum, raw := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		lower := strings.ToLower(raw)
		if !strings.Contains(lower, "http://") {
			continue
		}
		for _, backend := range backends {
			if strings.Contains(lower, "http://"+backend) {
				t.Errorf("overlay configmap line %d uses plaintext http:// for credential-backend %q: %q", lineNum+1, backend, raw)
			}
		}
	}
}
