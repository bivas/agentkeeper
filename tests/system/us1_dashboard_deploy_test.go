//go:build system

package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func findResourceByName(resources []map[string]interface{}, kind, name string) map[string]interface{} {
	for _, r := range resources {
		if r["kind"] != kind {
			continue
		}
		meta, ok := r["metadata"].(map[string]interface{})
		if !ok {
			continue
		}
		if meta["name"] == name {
			return r
		}
	}
	return nil
}

func countResourcesByKind(resources []map[string]interface{}, kind string) int {
	n := 0
	for _, r := range resources {
		if r["kind"] == kind {
			n++
		}
	}
	return n
}

func TestDashboardUS1_KustomizeRendersAllResources(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	_, err := os.Stat(filepath.Join(kustomizeDir, "kustomization.yaml"))
	require.NoError(t, err)

	resources := kustomizeBuild(t, kustomizeDir)
	require.Len(t, resources, 7, "expected exactly 7 rendered resources")

	assert.Equal(t, 2, countResourcesByKind(resources, "Deployment"))
	assert.Equal(t, 2, countResourcesByKind(resources, "Service"))
	assert.Equal(t, 1, countResourcesByKind(resources, "ConfigMap"))
	assert.Equal(t, 1, countResourcesByKind(resources, "NetworkPolicy"))
	assert.Equal(t, 1, countResourcesByKind(resources, "Ingress"))

	require.NotNil(t, findResourceByName(resources, "Deployment", "dashboard-web"))
	require.NotNil(t, findResourceByName(resources, "Deployment", "dashboard-api"))
	require.NotNil(t, findResourceByName(resources, "Service", "dashboard-web"))
	require.NotNil(t, findResourceByName(resources, "Service", "dashboard-api"))
	require.NotNil(t, findResourceByName(resources, "ConfigMap", "dashboard-api-config"))
	require.NotNil(t, findResourceByName(resources, "NetworkPolicy", "dashboard-api"))
	require.NotNil(t, findResourceByName(resources, "Ingress", "dashboard"))

	forbidden := []string{"client-admin", "session-manager", "client-auditor", "secret-broker", "postgres"}
	for _, r := range resources {
		meta, ok := r["metadata"].(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := meta["name"].(string)
		for _, bad := range forbidden {
			assert.NotEqual(t, bad, name, "dashboard base must not bundle backend resource %q", bad)
			assert.NotContains(t, name, "postgres", "dashboard base must not bundle postgres resources")
		}
	}
}

func TestDashboardUS1_DeploymentsAreSingleReplicaAndNamespaced(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)

	for _, deployName := range []string{"dashboard-web", "dashboard-api"} {
		deploy := findResourceByName(resources, "Deployment", deployName)
		require.NotNil(t, deploy, "Deployment %s not found", deployName)

		meta := deploy["metadata"].(map[string]interface{})
		assert.Equal(t, "agentkeeper", meta["namespace"])

		spec := deploy["spec"].(map[string]interface{})
		assert.EqualValues(t, 1, spec["replicas"])
	}
}

func TestDashboardUS1_PodLabelsMatchPolicySelectors(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)

	webDeploy := findResourceByName(resources, "Deployment", "dashboard-web")
	require.NotNil(t, webDeploy)
	webLabels := webDeploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["metadata"].(map[string]interface{})["labels"].(map[string]interface{})
	assert.Equal(t, "dashboard-web", webLabels["app"])

	apiDeploy := findResourceByName(resources, "Deployment", "dashboard-api")
	require.NotNil(t, apiDeploy)
	apiLabels := apiDeploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["metadata"].(map[string]interface{})["labels"].(map[string]interface{})
	assert.Equal(t, "dashboard-api", apiLabels["app"])
	assert.Equal(t, "dashboard-bff", apiLabels["role"])
	assert.Equal(t, "internal-service", apiLabels["agentkeeper.io/role"])
}

func TestDashboardUS1_ContainerSecurityContexts(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)

	webDeploy := findResourceByName(resources, "Deployment", "dashboard-web")
	require.NotNil(t, webDeploy)
	webPodSpec := webDeploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})
	webContainer := webPodSpec["containers"].([]interface{})[0].(map[string]interface{})
	webSec := webContainer["securityContext"].(map[string]interface{})
	assert.Equal(t, true, webSec["runAsNonRoot"])
	assert.Equal(t, false, webSec["allowPrivilegeEscalation"])
	assert.Equal(t, false, webSec["readOnlyRootFilesystem"])
	webDrop := webSec["capabilities"].(map[string]interface{})["drop"].([]interface{})
	assert.Contains(t, webDrop, "ALL")

	apiDeploy := findResourceByName(resources, "Deployment", "dashboard-api")
	require.NotNil(t, apiDeploy)
	apiPodSpec := apiDeploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})
	apiPodSec := apiPodSpec["securityContext"].(map[string]interface{})
	assert.Equal(t, true, apiPodSec["runAsNonRoot"])
	assert.EqualValues(t, 65534, apiPodSec["runAsUser"])
	assert.EqualValues(t, 65534, apiPodSec["runAsGroup"])
	assert.EqualValues(t, 65534, apiPodSec["fsGroup"])

	apiContainer := apiPodSpec["containers"].([]interface{})[0].(map[string]interface{})
	apiSec := apiContainer["securityContext"].(map[string]interface{})
	assert.Equal(t, true, apiSec["runAsNonRoot"])
	assert.Equal(t, false, apiSec["allowPrivilegeEscalation"])
	assert.Equal(t, true, apiSec["readOnlyRootFilesystem"])
	apiDrop := apiSec["capabilities"].(map[string]interface{})["drop"].([]interface{})
	assert.Contains(t, apiDrop, "ALL")
}

func TestDashboardUS1_KustomizationListsEveryOnDiskFile(t *testing.T) {
	root := repoRoot(t)
	baseDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")

	entries, err := os.ReadDir(baseDir)
	require.NoError(t, err)

	onDisk := make(map[string]bool)
	for _, e := range entries {
		if e.IsDir() || e.Name() == "kustomization.yaml" {
			continue
		}
		onDisk[e.Name()] = true
	}

	kustBytes, err := os.ReadFile(filepath.Join(baseDir, "kustomization.yaml"))
	require.NoError(t, err)

	var kust struct {
		Resources []string `yaml:"resources"`
	}
	require.NoError(t, yaml.Unmarshal(kustBytes, &kust))

	listed := make(map[string]bool)
	for _, r := range kust.Resources {
		listed[r] = true
	}

	assert.Equal(t, onDisk, listed, "kustomization resources must match on-disk files exactly")
}
