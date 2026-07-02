//go:build system

// T021: US4 dashboard ConfigMap — upstream URLs, identity headers, OTel (FR-009).
package system

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDashboardUS4_ConfigMapKeys(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	cm := findResourceByName(resources, "ConfigMap", "dashboard-api-config")
	require.NotNil(t, cm, "dashboard-api-config ConfigMap not found")

	data := cm["data"].(map[string]interface{})
	configYAML, ok := data["config.yaml"].(string)
	require.True(t, ok, "config.yaml key missing from ConfigMap data")

	assert.Contains(t, configYAML, "http://client-admin:8081",
		"upstream client-admin URL must be in ConfigMap (FR-009)")
	assert.Contains(t, configYAML, "http://session-manager:8082",
		"upstream session-manager URL must use corrected :8082 port (FR-009/D2)")
	assert.NotContains(t, configYAML, ":8083",
		"stale session-manager :8083 port must be absent from ConfigMap")
	assert.Contains(t, configYAML, "http://client-auditor:8088",
		"downstreams auditor URL must be in ConfigMap (FR-009)")
	assert.Contains(t, configYAML, "X-Agentkeeper-Operator-Name",
		"operator name header must be in ConfigMap (FR-009)")
	assert.Contains(t, configYAML, "X-Agentkeeper-Operator-Email",
		"operator email header must be in ConfigMap (FR-009)")

	// Normalize whitespace-insensitive check for otel.enabled: true
	normalized := strings.ReplaceAll(configYAML, " ", "")
	assert.Contains(t, normalized, "otel:\nenabled:true",
		"otel.enabled must be true in ConfigMap (FR-010)")
}
