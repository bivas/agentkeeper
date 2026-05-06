package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

type healthMockService struct {
	report domain.HealthReport
}

func (m *healthMockService) Access(_ context.Context, _ domain.AccessRequest) (*domain.AccessResponse, error) {
	return nil, nil
}

func (m *healthMockService) Health(_ context.Context) domain.HealthReport {
	return m.report
}

func doRequest(handler http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

type healthResponse struct {
	Healthy        bool             `json:"healthy"`
	SessionManager healthDetailResp `json:"sessionManager"`
	ClientAdmin    healthDetailResp `json:"clientAdmin"`
	Provider       healthDetailResp `json:"provider"`
	Audit          healthDetailResp `json:"audit"`
}

type livenessResp struct {
	Status string `json:"status"`
}

type healthDetailResp struct {
	Healthy bool   `json:"healthy"`
	Reason  string `json:"reason,omitempty"`
}

// TestHealthHandler_Liveness_AlwaysHealthy_200 verifies that /healthz is
// a lightweight liveness probe — it returns 200 OK regardless of
// upstream-dependency state because the kubelet uses /healthz to decide
// whether to RESTART the pod (not whether to route traffic).
// (010-kind-up-dev Phase 8 T113 carry-forward fix #1.)
func TestHealthHandler_Liveness_AlwaysHealthy_200(t *testing.T) {
	cases := []struct {
		name   string
		report domain.HealthReport
	}{
		{
			name: "all_healthy",
			report: domain.HealthReport{
				Healthy:        true,
				SessionManager: domain.HealthDetail{Healthy: true},
				ClientAdmin:    domain.HealthDetail{Healthy: true},
				Provider:       domain.HealthDetail{Healthy: true},
				Audit:          domain.HealthDetail{Healthy: true},
			},
		},
		{
			name: "session_unhealthy",
			report: domain.HealthReport{
				Healthy:        false,
				SessionManager: domain.HealthDetail{Healthy: false, Reason: "connection refused"},
				ClientAdmin:    domain.HealthDetail{Healthy: true},
				Provider:       domain.HealthDetail{Healthy: true},
				Audit:          domain.HealthDetail{Healthy: true},
			},
		},
		{
			name: "audit_unhealthy",
			report: domain.HealthReport{
				Healthy:        false,
				SessionManager: domain.HealthDetail{Healthy: true},
				ClientAdmin:    domain.HealthDetail{Healthy: true},
				Provider:       domain.HealthDetail{Healthy: true},
				Audit:          domain.HealthDetail{Healthy: false, Reason: "audit writer unhealthy"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &healthMockService{report: tc.report}
			h := NewHealthHandler(svc, zap.NewNop())
			r := newTestHealthRouter(svc, h)

			w := doRequest(r, "/healthz")

			assert.Equal(t, http.StatusOK, w.Code,
				"/healthz MUST be 200 even when dependencies are unhealthy (liveness ≠ readiness)")
			var resp livenessResp
			require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
			assert.Equal(t, "alive", resp.Status)
		})
	}
}

func TestReadinessHandler_AllHealthy_200(t *testing.T) {
	svc := &healthMockService{
		report: domain.HealthReport{
			Healthy:        true,
			SessionManager: domain.HealthDetail{Healthy: true},
			ClientAdmin:    domain.HealthDetail{Healthy: true},
			Provider:       domain.HealthDetail{Healthy: true},
			Audit:          domain.HealthDetail{Healthy: true},
		},
	}
	h := NewHealthHandler(svc, zap.NewNop())
	r := newTestHealthRouter(svc, h)
	w := doRequest(r, "/readyz")

	assert.Equal(t, http.StatusOK, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.True(t, resp.Healthy)
	assert.True(t, resp.SessionManager.Healthy)
	assert.True(t, resp.ClientAdmin.Healthy)
	assert.True(t, resp.Provider.Healthy)
	assert.True(t, resp.Audit.Healthy)
}

func TestReadinessHandler_SessionManagerUnhealthy_503(t *testing.T) {
	svc := &healthMockService{
		report: domain.HealthReport{
			Healthy:        false,
			SessionManager: domain.HealthDetail{Healthy: false, Reason: "connection refused"},
			ClientAdmin:    domain.HealthDetail{Healthy: true},
			Provider:       domain.HealthDetail{Healthy: true},
			Audit:          domain.HealthDetail{Healthy: true},
		},
	}
	h := NewHealthHandler(svc, zap.NewNop())
	r := newTestHealthRouter(svc, h)
	w := doRequest(r, "/readyz")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.SessionManager.Healthy)
	assert.Equal(t, "connection refused", resp.SessionManager.Reason)
	assert.True(t, resp.ClientAdmin.Healthy)
}

func TestReadinessHandler_ClientAdminUnhealthy_503(t *testing.T) {
	svc := &healthMockService{
		report: domain.HealthReport{
			Healthy:        false,
			SessionManager: domain.HealthDetail{Healthy: true},
			ClientAdmin:    domain.HealthDetail{Healthy: false, Reason: "timeout"},
			Provider:       domain.HealthDetail{Healthy: true},
			Audit:          domain.HealthDetail{Healthy: true},
		},
	}
	h := NewHealthHandler(svc, zap.NewNop())
	r := newTestHealthRouter(svc, h)
	w := doRequest(r, "/readyz")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.ClientAdmin.Healthy)
	assert.Equal(t, "timeout", resp.ClientAdmin.Reason)
}

func TestReadinessHandler_ProviderUnhealthy_503(t *testing.T) {
	svc := &healthMockService{
		report: domain.HealthReport{
			Healthy:        false,
			SessionManager: domain.HealthDetail{Healthy: true},
			ClientAdmin:    domain.HealthDetail{Healthy: true},
			Provider:       domain.HealthDetail{Healthy: false, Reason: "base dir inaccessible"},
			Audit:          domain.HealthDetail{Healthy: true},
		},
	}
	h := NewHealthHandler(svc, zap.NewNop())
	r := newTestHealthRouter(svc, h)
	w := doRequest(r, "/readyz")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.Provider.Healthy)
}

func TestReadinessHandler_AuditUnhealthy_503(t *testing.T) {
	svc := &healthMockService{
		report: domain.HealthReport{
			Healthy:        false,
			SessionManager: domain.HealthDetail{Healthy: true},
			ClientAdmin:    domain.HealthDetail{Healthy: true},
			Provider:       domain.HealthDetail{Healthy: true},
			Audit:          domain.HealthDetail{Healthy: false, Reason: "disk full"},
		},
	}
	h := NewHealthHandler(svc, zap.NewNop())
	r := newTestHealthRouter(svc, h)
	w := doRequest(r, "/readyz")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.Audit.Healthy)
	assert.Equal(t, "disk full", resp.Audit.Reason)
}

func newTestHealthRouter(svc domain.BrokerService, healthH *HealthHandler) http.Handler {
	return NewRouterWithHealth(svc, healthH, zap.NewNop())
}
