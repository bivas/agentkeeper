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

// livenessJSON is the lightweight payload served on /healthz. It carries
// only "process is alive" information — no dependency aggregation. The
// kubelet's liveness probe uses this to decide whether to restart the
// pod, so it MUST stay 2xx as long as the broker process can serve HTTP
// (010-kind-up-dev / Phase 8 / T113 carry-forward fix #1).
type livenessJSON struct {
	Status string `json:"status"`
}

// HealthHandler serves broker health/readiness endpoints. /healthz is the
// kubelet liveness probe target — a lightweight "process alive" check
// that returns 200 unless the broker process is fundamentally broken.
// /readyz is the readiness probe target — the deep dependency aggregation
// (session-manager, client-admin, provider, audit). Wiring them to the
// same handler caused 503 flapping on /healthz when transient dependency
// timing flipped the aggregate report (Phase 3 carry-forward).
type HealthHandler struct {
	service domain.BrokerService
	logger  *zap.Logger
}

// NewHealthHandler creates a handler for health/readiness probes.
func NewHealthHandler(service domain.BrokerService, logger *zap.Logger) *HealthHandler {
	return &HealthHandler{service: service, logger: logger}
}

// Liveness handles GET /healthz. Returns 200 OK as long as the HTTP
// server can route the request — no dependency aggregation. This is the
// kubelet liveness probe target; flapping it on transient dependency
// timing would cause unwarranted pod restarts.
func (h *HealthHandler) Liveness(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, livenessJSON{Status: "alive"})
}

// Readiness handles GET /readyz. Returns 200 only when every dependency
// reports healthy in the bounded broker.Service.Health aggregation; a
// transient dependency outage flips this to 503 so the kubelet stops
// routing traffic, but does NOT restart the pod (that is the liveness
// probe's job, see Liveness above).
func (h *HealthHandler) Readiness(w http.ResponseWriter, r *http.Request) {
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
