package http

import (
	"context"
	"net/http"

	"go.uber.org/zap"
)

// DBPinger abstracts database connectivity checks.
type DBPinger interface {
	Ping(ctx context.Context) error
}

type healthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
	Cache    string `json:"cache,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// HealthHandler serves the /healthz endpoint with a DB ping check and
// optional cache status reporting.
type HealthHandler struct {
	db           DBPinger
	cacheEnabled bool
}

// NewHealthHandler creates a HealthHandler with the given DB pinger.
func NewHealthHandler(db DBPinger, cacheEnabled bool) *HealthHandler {
	return &HealthHandler{db: db, cacheEnabled: cacheEnabled}
}

// ServeHTTP responds with 200/healthy or 503/unhealthy based on a DB ping.
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h.db.Ping(r.Context()); err != nil {
		responseLogger.Warn("health check failed", zap.Error(err))
		writeJSON(w, http.StatusServiceUnavailable, healthResponse{
			Status:   "unhealthy",
			Database: "unreachable",
			Reason:   "database connectivity check failed",
		})
		return
	}

	resp := healthResponse{
		Status:   "healthy",
		Database: "connected",
	}

	if h.cacheEnabled {
		resp.Cache = "enabled"
	}

	writeJSON(w, http.StatusOK, resp)
}
