//go:build system

package system

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUS7_HealthEndpoint_AllHealthy asserts /healthz is the lightweight
// liveness probe — it returns 200 OK whenever the broker process is
// serving HTTP, regardless of dependency state. The dependency-aware
// aggregation lives on /readyz (010-kind-up-dev / Phase 8 / T113 fix #1).
func TestUS7_HealthEndpoint_AllHealthy(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "alive", body["status"],
		"/healthz must return the liveness payload {status: alive}")
}

// TestUS7_HealthEndpoint_LivenessNeverFlapsOnDependency asserts that
// /healthz stays 200 even when an upstream dependency goes away. This
// is the kubelet liveness contract — flapping /healthz here would cause
// pod restarts on transient dependency timing (Phase 3 carry-forward).
func TestUS7_HealthEndpoint_LivenessNeverFlapsOnDependency(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Knock out session-manager + client-admin so /readyz would 503.
	env.sessionSrv.Close()
	env.adminSrv.Close()

	resp, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode,
		"/healthz must stay 200 even when dependencies are down (liveness ≠ readiness)")
}

// TestUS7_ReadyzEndpoint_SessionManagerDown asserts the dependency-aware
// readiness probe flips to 503 when session-manager goes away. /readyz
// is the kubelet readiness probe target — the broker stops receiving
// traffic but is NOT restarted (FR-025).
func TestUS7_ReadyzEndpoint_SessionManagerDown(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	env.sessionSrv.Close()

	require.Eventually(t, func() bool {
		r, err := http.Get(env.brokerURL + "/readyz")
		if err != nil {
			return false
		}
		r.Body.Close()
		return r.StatusCode == http.StatusServiceUnavailable
	}, 2*time.Second, 50*time.Millisecond, "/readyz should report unhealthy after session-manager stops")

	resp2, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp2.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&body))
	assert.Equal(t, false, body["healthy"])

	sm, ok := body["sessionManager"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, false, sm["healthy"])
	assert.NotEmpty(t, sm["reason"])
}

func TestUS7_ReadyzEndpoint_ClientAdminDown(t *testing.T) {
	env := setupBrokerTestEnv(t)

	env.adminSrv.Close()

	require.Eventually(t, func() bool {
		r, err := http.Get(env.brokerURL + "/readyz")
		if err != nil {
			return false
		}
		r.Body.Close()
		return r.StatusCode == http.StatusServiceUnavailable
	}, 2*time.Second, 50*time.Millisecond, "/readyz should report unhealthy after client-admin stops")

	resp, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, false, body["healthy"])

	ca, ok := body["clientAdmin"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, false, ca["healthy"])
}

func TestUS7_ReadyzEndpoint_ProviderBaseDirInaccessible(t *testing.T) {
	env := setupBrokerTestEnv(t)

	require.NoError(t, os.Chmod(env.secretsDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(env.secretsDir, 0o755) })

	resp, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, false, body["healthy"])

	prov, ok := body["provider"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, false, prov["healthy"])
}

func TestUS7_ReadyzEndpoint_RecoveryAfterRestart(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	require.NoError(t, os.Chmod(env.secretsDir, 0o000))

	resp2, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	resp2.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp2.StatusCode)

	require.NoError(t, os.Chmod(env.secretsDir, 0o755))

	resp3, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp3.Body.Close()
	assert.Equal(t, http.StatusOK, resp3.StatusCode)
}

func TestUS7_ReadyzEndpoint_AuditUnhealthy(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	require.NoError(t, env.brokerAuditor.Close(context.Background()))

	resp2, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp2.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&body))
	assert.Equal(t, false, body["healthy"])

	auditStatus, ok := body["audit"].(map[string]interface{})
	require.True(t, ok, "response must contain audit status")
	assert.Equal(t, false, auditStatus["healthy"])
}

func TestUS7_ReadyzEndpoint(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp, err := http.Get(env.brokerURL + "/readyz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
