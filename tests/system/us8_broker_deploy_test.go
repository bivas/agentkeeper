//go:build system

package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func kustomizeBuild(t *testing.T, dir string) []map[string]interface{} {
	t.Helper()

	cmd := exec.Command("kubectl", "kustomize", dir)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "kubectl kustomize failed: %s", string(out))

	var resources []map[string]interface{}
	docs := strings.Split(string(out), "\n---")
	for _, doc := range docs {
		doc = strings.TrimSpace(doc)
		if doc == "" {
			continue
		}
		var obj map[string]interface{}
		require.NoError(t, yaml.Unmarshal([]byte(doc), &obj), "failed to parse YAML document")
		resources = append(resources, obj)
	}
	return resources
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(filename), "..", "..")
}

func findResource(resources []map[string]interface{}, kind string) map[string]interface{} {
	for _, r := range resources {
		if r["kind"] == kind {
			return r
		}
	}
	return nil
}

func TestUS8_KustomizeRendersAllResources(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "secret-broker", "base")
	_, err := os.Stat(filepath.Join(kustomizeDir, "kustomization.yaml"))
	require.NoError(t, err)

	resources := kustomizeBuild(t, kustomizeDir)
	kinds := make(map[string]bool)
	for _, r := range resources {
		kinds[r["kind"].(string)] = true
	}

	assert.True(t, kinds["Deployment"], "expected Deployment resource")
	assert.True(t, kinds["Service"], "expected Service resource")
	assert.True(t, kinds["ConfigMap"], "expected ConfigMap resource")
	assert.True(t, kinds["NetworkPolicy"], "expected NetworkPolicy resource")
}

func TestUS8_DeploymentSecuritySettings(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "secret-broker", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	deploy := findResource(resources, "Deployment")
	require.NotNil(t, deploy, "Deployment not found")

	spec := deploy["spec"].(map[string]interface{})
	template := spec["template"].(map[string]interface{})
	podSpec := template["spec"].(map[string]interface{})

	podSec := podSpec["securityContext"].(map[string]interface{})
	assert.Equal(t, true, podSec["runAsNonRoot"])
	assert.EqualValues(t, 65534, podSec["runAsUser"])

	containers := podSpec["containers"].([]interface{})
	require.Len(t, containers, 1)
	container := containers[0].(map[string]interface{})
	containerSec := container["securityContext"].(map[string]interface{})
	assert.Equal(t, false, containerSec["allowPrivilegeEscalation"])
	assert.Equal(t, true, containerSec["readOnlyRootFilesystem"])

	caps := containerSec["capabilities"].(map[string]interface{})
	drop := caps["drop"].([]interface{})
	assert.Contains(t, drop, "ALL")
}

func TestUS8_DeploymentHealthProbes(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "secret-broker", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	deploy := findResource(resources, "Deployment")
	require.NotNil(t, deploy)

	containers := deploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})["containers"].([]interface{})
	container := containers[0].(map[string]interface{})

	liveness := container["livenessProbe"].(map[string]interface{})
	livenessHTTP := liveness["httpGet"].(map[string]interface{})
	assert.Equal(t, "/healthz", livenessHTTP["path"])

	readiness := container["readinessProbe"].(map[string]interface{})
	readinessHTTP := readiness["httpGet"].(map[string]interface{})
	assert.Equal(t, "/readyz", readinessHTTP["path"], "FR-025: secret-broker readinessProbe must target /readyz")
}

func TestUS8_ConfigMapContainsRequiredKeys(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "secret-broker", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	cm := findResource(resources, "ConfigMap")
	require.NotNil(t, cm, "ConfigMap not found")

	data := cm["data"].(map[string]interface{})
	configYAML, ok := data["config.yaml"].(string)
	require.True(t, ok, "config.yaml key missing from ConfigMap data")

	assert.Contains(t, configYAML, "session_manager")
	assert.Contains(t, configYAML, "base_url")
	assert.Contains(t, configYAML, "client_admin")
	assert.Contains(t, configYAML, "provider")
	assert.Contains(t, configYAML, "base_dir")
	assert.Contains(t, configYAML, "encryption_key_file")
	assert.Contains(t, configYAML, "audit")
	assert.Contains(t, configYAML, "output_dir")
	assert.Contains(t, configYAML, "server")
	assert.Contains(t, configYAML, "log")
	assert.Contains(t, configYAML, "otel")
}

func TestUS8_NetworkPolicyRestrictions(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "secret-broker", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	np := findResource(resources, "NetworkPolicy")
	require.NotNil(t, np, "NetworkPolicy not found")

	spec := np["spec"].(map[string]interface{})

	podSelector := spec["podSelector"].(map[string]interface{})
	matchLabels := podSelector["matchLabels"].(map[string]interface{})
	assert.Equal(t, "secret-broker", matchLabels["app"])

	policyTypes := spec["policyTypes"].([]interface{})
	assert.Contains(t, policyTypes, "Ingress")
	assert.Contains(t, policyTypes, "Egress")

	ingress := spec["ingress"].([]interface{})
	require.NotEmpty(t, ingress)
	ingressRule := ingress[0].(map[string]interface{})
	ingressPorts := ingressRule["ports"].([]interface{})
	require.Len(t, ingressPorts, 1)
	assert.EqualValues(t, 8080, ingressPorts[0].(map[string]interface{})["port"])
	assert.Equal(t, "TCP", ingressPorts[0].(map[string]interface{})["protocol"])

	ingressFrom := ingressRule["from"].([]interface{})
	require.NotEmpty(t, ingressFrom, "ingress must have a from selector for peer-scoped access")
	fromEntry := ingressFrom[0].(map[string]interface{})
	podSel, ok := fromEntry["podSelector"].(map[string]interface{})
	require.True(t, ok, "ingress from must contain a podSelector")
	fromLabels := podSel["matchLabels"].(map[string]interface{})
	assert.Equal(t, "broker-client", fromLabels["role"])

	egress := spec["egress"].([]interface{})
	// Cycle 1 / Finding 3 / CISO-M1 — broker now egresses to the
	// client-auditor for FR-064 audit emission, in addition to the
	// session-manager + client-admin + DNS rules.
	require.Len(t, egress, 4)

	egressPorts := make(map[int]bool)
	for _, rule := range egress {
		ruleMap := rule.(map[string]interface{})
		ports := ruleMap["ports"].([]interface{})
		for _, p := range ports {
			pm := p.(map[string]interface{})
			egressPorts[pm["port"].(int)] = true
		}
	}
	assert.True(t, egressPorts[8082], "egress must allow session-manager port 8082")
	assert.True(t, egressPorts[8081], "egress must allow client-admin port 8081")
	assert.True(t, egressPorts[53], "egress must allow DNS port 53")
	assert.True(t, egressPorts[8088], "egress must allow client-auditor port 8088 (FR-064 / Cycle 1 Finding 3)")
}

func TestUS8_ServiceExposesPort8080(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "secret-broker", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	svc := findResource(resources, "Service")
	require.NotNil(t, svc, "Service not found")

	spec := svc["spec"].(map[string]interface{})
	assert.Equal(t, "ClusterIP", spec["type"])

	ports := spec["ports"].([]interface{})
	require.Len(t, ports, 1)
	port := ports[0].(map[string]interface{})
	assert.EqualValues(t, 8080, port["port"])
}
