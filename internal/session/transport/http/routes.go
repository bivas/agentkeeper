package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/httpmw"
)

// NewRouter builds a chi.Router with all session-manager routes and middleware.
func NewRouter(handler *Handler, health *HealthHandler, logger *zap.Logger, operatorNameHeader, operatorEmailHeader string) chi.Router {
	SetResponseLogger(logger)

	r := chi.NewRouter()

	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "session-manager")
	})
	r.Use(RequestID)
	r.Use(httpmw.CorrelationID)
	r.Use(httpmw.OperatorIdentity(operatorNameHeader, operatorEmailHeader))
	r.Use(PanicRecovery(logger))
	r.Use(RequestLogging(logger))

	r.Get("/healthz", health.ServeHTTP)

	r.Route("/v1", func(r chi.Router) {
		r.Post("/sessions", handler.CreateSession)
		r.Get("/sessions", handler.ListSessions)
		r.Post("/sessions/validate", handler.ValidateSession)
		r.Post("/sessions/{sessionId}/refresh", handler.RefreshSession)
		r.Get("/sessions/{sessionId}", handler.GetSession)
		r.Delete("/sessions/{sessionId}", handler.RevokeSession)
		r.Delete("/sessions/by-client/{clientId}", handler.RevokeByClient)
		r.Post("/credentials", handler.CreateCredential)

		if handler.apiKeys != nil {
			r.Post("/api-keys", handler.CreateAPIKey)
			r.Get("/api-keys", handler.ListAPIKeys)
			r.Delete("/api-keys/{keyId}", handler.RevokeAPIKey)
			r.Post("/api-keys/resolve", handler.ResolveAPIKey)
		}
	})

	return r
}
