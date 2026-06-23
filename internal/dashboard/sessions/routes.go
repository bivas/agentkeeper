package sessions

import (
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes mounts sessions API routes on r under the foundation middleware stack.
func RegisterRoutes(r chi.Router, svc *Service) {
	if svc == nil {
		return
	}
	h := &groupedSessionsHandler{svc: svc}
	revoke := &revokeSessionHandler{svc: svc}
	r.Get("/api/sessions", h.serveHTTP)
	r.Delete("/api/sessions/{sessionId}", revoke.serveHTTP)
}
