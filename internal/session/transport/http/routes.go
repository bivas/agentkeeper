package http

import (
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

// NewRouter builds a chi.Router with all session-manager routes.
func NewRouter(handler *Handler, logger *zap.Logger) chi.Router {
	SetResponseLogger(logger)

	r := chi.NewRouter()

	r.Route("/v1", func(r chi.Router) {
		r.Post("/sessions", handler.CreateSession)
		r.Post("/sessions/validate", handler.ValidateSession)
		r.Post("/sessions/{sessionId}/refresh", handler.RefreshSession)
		r.Get("/sessions/{sessionId}", handler.GetSession)
		r.Delete("/sessions/by-client/{clientId}", handler.RevokeByClient)
		r.Post("/credentials", handler.CreateCredential)
	})

	return r
}
