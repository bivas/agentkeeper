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
	AuditQueryHandler  http.Handler
	AuditExportHandler http.Handler
}

// NewRouter builds a chi.Router with the BFF middleware chain and route table.
func NewRouter(deps RouterDeps) chi.Router {
	r := chi.NewRouter()

	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "dashboard-api")
	})
	r.Use(middleware.RealIP)
	r.Use(RequestID)

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeNotFound(w)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeMethodNotAllowed(w)
	})

	// Health routes — no identity enforcement, callable by kubelet.
	r.Get("/healthz", HealthzHandler)
	r.Get("/readyz", ReadyzHandler(deps.Readiness).ServeHTTP)

	// API routes — identity enforced.
	r.Group(func(r chi.Router) {
		r.Use(deps.IdentityMiddleware)
		r.Use(RequestLogging(deps.Logger))
		r.Use(PanicRecovery(deps.Logger))
		r.Get("/api/me", deps.MeHandler.ServeHTTP)
		r.Get("/api/roles", deps.RolesHandler.ServeHTTP)
		if deps.AuditQueryHandler != nil {
			r.Get("/api/audit/events", deps.AuditQueryHandler.ServeHTTP)
		}
		if deps.AuditExportHandler != nil {
			r.Get("/api/audit/events/export", deps.AuditExportHandler.ServeHTTP)
		}
	})

	return r
}
