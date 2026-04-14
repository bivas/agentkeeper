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
	Reason   string `json:"reason,omitempty"`
}

// HandleHealth responds with 200/healthy or 503/unhealthy based on a DB ping.
func (h *Handler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	if err := h.pinger.Ping(r.Context()); err != nil {
		responseLogger.Warn("health check failed", zap.Error(err))
		writeJSON(w, http.StatusServiceUnavailable, healthResponse{
			Status:   "unhealthy",
			Database: "unreachable",
			Reason:   "database connectivity check failed",
		})
		return
	}

	writeJSON(w, http.StatusOK, healthResponse{
		Status:   "healthy",
		Database: "connected",
	})
}
