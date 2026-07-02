//go:build system

package system

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func portNumber(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return -1
	}
}

func TestDashboardUS3_NetworkPolicyShape(t *testing.T) {
	root := repoRoot(t)
	kustomizeDir := filepath.Join(root, "deploy", "kustomize", "dashboard", "base")
	resources := kustomizeBuild(t, kustomizeDir)
	np := findResourceByName(resources, "NetworkPolicy", "dashboard-api")
	require.NotNil(t, np, "dashboard-api NetworkPolicy not found")

	spec := np["spec"].(map[string]interface{})

	podSelector := spec["podSelector"].(map[string]interface{})
	matchLabels := podSelector["matchLabels"].(map[string]interface{})
	assert.Equal(t, "dashboard-api", matchLabels["app"])

	policyTypes := spec["policyTypes"].([]interface{})
	assert.Contains(t, policyTypes, "Ingress")
	assert.Contains(t, policyTypes, "Egress")

	ingress := spec["ingress"].([]interface{})
	require.Len(t, ingress, 1, "expected exactly one ingress rule (FR-007)")
	ingressRule := ingress[0].(map[string]interface{})
	ingressPorts := ingressRule["ports"].([]interface{})
	require.Len(t, ingressPorts, 1)
	assert.EqualValues(t, 8084, portNumber(ingressPorts[0].(map[string]interface{})["port"]))
	assert.Equal(t, "TCP", ingressPorts[0].(map[string]interface{})["protocol"])

	ingressFrom := ingressRule["from"].([]interface{})
	require.Len(t, ingressFrom, 1)
	fromEntry := ingressFrom[0].(map[string]interface{})
	podSel, ok := fromEntry["podSelector"].(map[string]interface{})
	require.True(t, ok, "ingress from must contain a podSelector")
	fromLabels := podSel["matchLabels"].(map[string]interface{})
	assert.Equal(t, "dashboard-web", fromLabels["app"])

	egress := spec["egress"].([]interface{})
	require.Len(t, egress, 4, "expected 4 egress rules (3 backends + DNS)")

	egressPorts := make(map[int]bool)
	var dnsRule map[string]interface{}
	for _, rule := range egress {
		ruleMap := rule.(map[string]interface{})
		ports := ruleMap["ports"].([]interface{})
		for _, p := range ports {
			pm := p.(map[string]interface{})
			egressPorts[portNumber(pm["port"])] = true
		}
		if egressPorts[53] {
			dnsRule = ruleMap
		}
	}
	assert.True(t, egressPorts[8081], "egress must allow client-admin port 8081")
	assert.True(t, egressPorts[8082], "egress must allow session-manager port 8082")
	assert.True(t, egressPorts[8088], "egress must allow client-auditor port 8088")
	assert.True(t, egressPorts[53], "egress must allow DNS port 53")

	require.NotNil(t, dnsRule, "DNS egress rule must exist")
	toEntries := dnsRule["to"].([]interface{})
	require.NotEmpty(t, toEntries)
	toEntry := toEntries[0].(map[string]interface{})
	nsSel, ok := toEntry["namespaceSelector"].(map[string]interface{})
	require.True(t, ok, "DNS egress must target kube-system via namespaceSelector")
	nsLabels := nsSel["matchLabels"].(map[string]interface{})
	assert.Equal(t, "kube-system", nsLabels["kubernetes.io/metadata.name"])
	podDNS, ok := toEntry["podSelector"].(map[string]interface{})
	require.True(t, ok, "DNS egress must target kube-dns via podSelector")
	dnsLabels := podDNS["matchLabels"].(map[string]interface{})
	assert.Equal(t, "kube-dns", dnsLabels["k8s-app"])
}
