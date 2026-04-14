package http

import (
	"net/http"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

type healthJSON struct {
	Healthy        bool             `json:"healthy"`
	SessionManager healthDetailJSON `json:"sessionManager"`
	ClientAdmin    healthDetailJSON `json:"clientAdmin"`
	Provider       healthDetailJSON `json:"provider"`
	Audit          healthDetailJSON `json:"audit"`
}

type healthDetailJSON struct {
	Healthy bool   `json:"healthy"`
	Reason  string `json:"reason,omitempty"`
}

// HealthHandler serves broker health endpoints.
type HealthHandler struct {
	service domain.BrokerService
	logger  *zap.Logger
}

// NewHealthHandler creates a handler for health/readiness probes.
func NewHealthHandler(service domain.BrokerService, logger *zap.Logger) *HealthHandler {
	return &HealthHandler{service: service, logger: logger}
}

// HealthCheck handles GET /healthz and GET /readyz.
func (h *HealthHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	report := h.service.Health(r.Context())

	status := http.StatusOK
	if !report.Healthy {
		status = http.StatusServiceUnavailable
	}

	writeJSON(w, status, healthJSON{
		Healthy:        report.Healthy,
		SessionManager: healthDetailJSON{Healthy: report.SessionManager.Healthy, Reason: report.SessionManager.Reason},
		ClientAdmin:    healthDetailJSON{Healthy: report.ClientAdmin.Healthy, Reason: report.ClientAdmin.Reason},
		Provider:       healthDetailJSON{Healthy: report.Provider.Healthy, Reason: report.Provider.Reason},
		Audit:          healthDetailJSON{Healthy: report.Audit.Healthy, Reason: report.Audit.Reason},
	})
}
