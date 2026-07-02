//go:build system

// T024: US5 dashboard example overlay — composes base without duplication (FR-012; SC-006).
package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestDashboardUS5_OverlayRendersOnBase(t *testing.T) {
	root := repoRoot(t)
	overlayDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "overlays", "example")
	_, err := os.Stat(filepath.Join(overlayDir, "kustomization.yaml"))
	require.NoError(t, err)

	resources := kustomizeBuild(t, overlayDir)
	require.NotEmpty(t, resources, "overlay must render resources from the base")

	assert.Equal(t, 2, countResourcesByKind(resources, "Deployment"))
	assert.Equal(t, 2, countResourcesByKind(resources, "Service"))
	assert.Equal(t, 1, countResourcesByKind(resources, "ConfigMap"))
	assert.Equal(t, 1, countResourcesByKind(resources, "NetworkPolicy"))
	assert.Equal(t, 1, countResourcesByKind(resources, "Ingress"))
}

func TestDashboardUS5_OverlayReusesBase(t *testing.T) {
	root := repoRoot(t)
	kustomizationPath := filepath.Join(root, "deploy", "kustomize", "dashboard", "overlays", "example", "kustomization.yaml")
	raw, err := os.ReadFile(kustomizationPath)
	require.NoError(t, err)

	var kust map[string]interface{}
	require.NoError(t, yaml.Unmarshal(raw, &kust))

	resources, ok := kust["resources"].([]interface{})
	require.True(t, ok, "kustomization.yaml must declare resources:")
	require.Len(t, resources, 1, "overlay must reference only the base, not duplicate resource files")
	assert.Equal(t, "../../base", resources[0])
}

func TestDashboardUS5_IngressHostCustomized(t *testing.T) {
	root := repoRoot(t)
	baseDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	overlayDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "overlays", "example")

	baseResources := kustomizeBuild(t, baseDir)
	overlayResources := kustomizeBuild(t, overlayDir)

	baseIngress := findResourceByName(baseResources, "Ingress", "dashboard")
	require.NotNil(t, baseIngress, "base Ingress/dashboard not found")
	overlayIngress := findResourceByName(overlayResources, "Ingress", "dashboard")
	require.NotNil(t, overlayIngress, "overlay Ingress/dashboard not found")

	baseSpec := baseIngress["spec"].(map[string]interface{})
	overlaySpec := overlayIngress["spec"].(map[string]interface{})
	baseRules := baseSpec["rules"].([]interface{})
	overlayRules := overlaySpec["rules"].([]interface{})
	require.NotEmpty(t, baseRules)
	require.NotEmpty(t, overlayRules)

	baseHost := baseRules[0].(map[string]interface{})["host"].(string)
	overlayHost := overlayRules[0].(map[string]interface{})["host"].(string)

	assert.NotEqual(t, baseHost, overlayHost,
		"overlay must customize Ingress host relative to base placeholder (FR-012)")
	assert.Equal(t, "dashboard.example.com", overlayHost)
}
