package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"
)

// RouterDeps holds injected dependencies for the dashboard HTTP router.
type RouterDeps struct {
	Logger             *zap.Logger
	IdentityMiddleware func(http.Handler) http.Handler
	MeHandler          http.Handler
	RolesHandler       http.Handler
	Readiness          ReadinessChecker
}

// NewRouter builds a chi.Router with the BFF middleware chain and route table.
func NewRouter(deps RouterDeps) chi.Router {
	SetResponseLogger(deps.Logger)

	r := chi.NewRouter()

	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "dashboard-api")
	})
	r.Use(middleware.RealIP)
	r.Use(RequestID)
	r.Use(deps.IdentityMiddleware)
	r.Use(RequestLogging(deps.Logger))
	r.Use(PanicRecovery(deps.Logger))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeNotFound(w)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeMethodNotAllowed(w)
	})

	r.Get("/healthz", HealthzHandler)
	r.Get("/readyz", ReadyzHandler(deps.Readiness).ServeHTTP)

	r.Get("/api/me", deps.MeHandler.ServeHTTP)
	r.Get("/api/roles", deps.RolesHandler.ServeHTTP)

	return r
}
