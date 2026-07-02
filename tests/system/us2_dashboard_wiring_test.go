//go:build system

package system

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDashboardUS2_NginxProxyTargetWired(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)

	webDeploy := findResourceByName(resources, "Deployment", "dashboard-web")
	require.NotNil(t, webDeploy, "dashboard-web Deployment not found")

	containers := webDeploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})["containers"].([]interface{})
	require.Len(t, containers, 1)
	container := containers[0].(map[string]interface{})

	envVars := container["env"].([]interface{})
	var dashboardAPIURL string
	for _, e := range envVars {
		entry := e.(map[string]interface{})
		if entry["name"] == "DASHBOARD_API_URL" {
			dashboardAPIURL, _ = entry["value"].(string)
			break
		}
	}
	assert.Equal(t, "http://dashboard-api:8084", dashboardAPIURL,
		"nginx must proxy /api/* to the in-cluster BFF Service (D4)")
}

func TestDashboardUS2_BFFProbesWired(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)

	apiDeploy := findResourceByName(resources, "Deployment", "dashboard-api")
	require.NotNil(t, apiDeploy, "dashboard-api Deployment not found")

	containers := apiDeploy["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})["containers"].([]interface{})
	require.Len(t, containers, 1)
	container := containers[0].(map[string]interface{})

	liveness := container["livenessProbe"].(map[string]interface{})
	livenessHTTP := liveness["httpGet"].(map[string]interface{})
	assert.Equal(t, "/healthz", livenessHTTP["path"])
	assert.Equal(t, "http", livenessHTTP["port"])

	readiness := container["readinessProbe"].(map[string]interface{})
	readinessHTTP := readiness["httpGet"].(map[string]interface{})
	assert.Equal(t, "/readyz", readinessHTTP["path"], "FR-010: BFF readinessProbe must target /readyz")
	assert.Equal(t, "http", readinessHTTP["port"])
}
