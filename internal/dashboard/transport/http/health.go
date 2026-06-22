package http

import (
	"context"
	"net/http"
)

// ReadinessChecker probes upstream dependencies for the /readyz endpoint.
type ReadinessChecker interface {
	Check(ctx context.Context) error
}

type healthzResponse struct {
	Status string `json:"status"`
}

type readyzResponse struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// HealthzHandler responds with 200 OK while the process is serving HTTP.
func HealthzHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthzResponse{Status: "healthy"})
}

// ReadyzHandler returns a handler that probes the injected readiness checker.
func ReadyzHandler(checker ReadinessChecker) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := checker.Check(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, readyzResponse{
				Status: "not_ready",
				Reason: err.Error(),
			})
			return
		}

		writeJSON(w, http.StatusOK, readyzResponse{Status: "ready"})
	})
}
