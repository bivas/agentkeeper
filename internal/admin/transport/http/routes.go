package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"
)

// NewRouter builds a chi.Router with all client-admin routes and middleware.
func NewRouter(handler *Handler, health *HealthHandler, logger *zap.Logger) chi.Router {
	SetResponseLogger(logger)

	r := chi.NewRouter()

	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "client-admin")
	})
	r.Use(RequestID)
	r.Use(PanicRecovery(logger))
	r.Use(RequestLogging(logger))

	r.Get("/healthz", health.ServeHTTP)

	r.Route("/v1", func(r chi.Router) {
		r.Post("/clients", handler.CreateClient)
		r.Get("/clients/{clientId}", handler.GetClient)
		r.Delete("/clients/{clientId}", handler.DeleteClient)

		r.Post("/clients/{clientId}/roles", handler.AssignRole)
		r.Delete("/clients/{clientId}/roles/{roleId}", handler.RevokeRole)

		r.Post("/clients/{clientId}/path-rules", handler.GrantPathRule)
		r.Delete("/clients/{clientId}/path-rules/{ruleId}", handler.RevokePathRule)

		r.Post("/authorize", handler.CheckAuthorization)

		r.Post("/roles", handler.CreateRole)
		r.Get("/roles", handler.ListRoles)
		r.Delete("/roles/{roleId}", handler.DeleteRole)
	})

	return r
}
