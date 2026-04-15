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

func TestUS7_HealthEndpoint_AllHealthy(t *testing.T) {
	env := setupBrokerTestEnv(t)

	resp, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, true, body["healthy"])
}

func TestUS7_HealthEndpoint_SessionManagerDown(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Verify initial health
	resp, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Stop session-manager
	env.sessionSrv.Close()

	require.Eventually(t, func() bool {
		r, err := http.Get(env.brokerURL + "/healthz")
		if err != nil {
			return false
		}
		r.Body.Close()
		return r.StatusCode == http.StatusServiceUnavailable
	}, 2*time.Second, 50*time.Millisecond, "health should report unhealthy after session-manager stops")

	resp2, err := http.Get(env.brokerURL + "/healthz")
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

func TestUS7_HealthEndpoint_ClientAdminDown(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Stop client-admin
	env.adminSrv.Close()

	require.Eventually(t, func() bool {
		r, err := http.Get(env.brokerURL + "/healthz")
		if err != nil {
			return false
		}
		r.Body.Close()
		return r.StatusCode == http.StatusServiceUnavailable
	}, 2*time.Second, 50*time.Millisecond, "health should report unhealthy after client-admin stops")

	resp, err := http.Get(env.brokerURL + "/healthz")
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

func TestUS7_HealthEndpoint_ProviderBaseDirInaccessible(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Make provider base dir inaccessible
	require.NoError(t, os.Chmod(env.secretsDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(env.secretsDir, 0o755) })

	resp, err := http.Get(env.brokerURL + "/healthz")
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

func TestUS7_HealthEndpoint_RecoveryAfterRestart(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Initially healthy
	resp, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Make provider dir inaccessible
	require.NoError(t, os.Chmod(env.secretsDir, 0o000))

	resp2, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	resp2.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp2.StatusCode)

	// Restore provider dir
	require.NoError(t, os.Chmod(env.secretsDir, 0o755))

	resp3, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	defer resp3.Body.Close()
	assert.Equal(t, http.StatusOK, resp3.StatusCode)
}

func TestUS7_HealthEndpoint_AuditUnhealthy(t *testing.T) {
	env := setupBrokerTestEnv(t)

	// Verify initially healthy
	resp, err := http.Get(env.brokerURL + "/healthz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Close the broker auditor to simulate audit subsystem failure.
	// After Close(), the writer is marked as closed and Health() returns unhealthy.
	require.NoError(t, env.brokerAuditor.Close(context.Background()))

	resp2, err := http.Get(env.brokerURL + "/healthz")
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
