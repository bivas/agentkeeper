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

func doHealthz(handler http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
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

type healthDetailResp struct {
	Healthy bool   `json:"healthy"`
	Reason  string `json:"reason,omitempty"`
}

func TestHealthHandler_AllHealthy_200(t *testing.T) {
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
	w := doHealthz(r)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.True(t, resp.Healthy)
	assert.True(t, resp.SessionManager.Healthy)
	assert.True(t, resp.ClientAdmin.Healthy)
	assert.True(t, resp.Provider.Healthy)
	assert.True(t, resp.Audit.Healthy)
}

func TestHealthHandler_SessionManagerUnhealthy_503(t *testing.T) {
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
	w := doHealthz(r)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.SessionManager.Healthy)
	assert.Equal(t, "connection refused", resp.SessionManager.Reason)
	assert.True(t, resp.ClientAdmin.Healthy)
}

func TestHealthHandler_ClientAdminUnhealthy_503(t *testing.T) {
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
	w := doHealthz(r)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.ClientAdmin.Healthy)
	assert.Equal(t, "timeout", resp.ClientAdmin.Reason)
}

func TestHealthHandler_ProviderUnhealthy_503(t *testing.T) {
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
	w := doHealthz(r)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	var resp healthResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.False(t, resp.Healthy)
	assert.False(t, resp.Provider.Healthy)
}

func TestHealthHandler_AuditUnhealthy_503(t *testing.T) {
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
	w := doHealthz(r)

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
