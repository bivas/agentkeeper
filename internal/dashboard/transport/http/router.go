package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/httpmw"
)

// RouterDeps holds injected dependencies for the dashboard HTTP router.
type RouterDeps struct {
	Logger             *zap.Logger
	IdentityMiddleware func(http.Handler) http.Handler
	MeHandler          http.Handler
	RolesHandler       http.Handler
	UsersHandler       *UsersHandler
	Readiness          ReadinessChecker
	// APIRouteRegistrar mounts additional /api routes under the identity middleware stack.
	APIRouteRegistrar  func(chi.Router)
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
	// CorrelationID resolves ONE ID for the whole request and stores it in
	// context, so every downstream call (identity.InjectDownstream) and every
	// dashboard-api-emitted operator-intent audit event
	// (identity.ResolveCorrelationID) agree on the same value. Without this,
	// each independently falls back to trace-ID-or-fresh-UUID and can mint two
	// different IDs for what should be one correlated operator action.
	r.Use(httpmw.CorrelationID)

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
		if deps.UsersHandler != nil {
			r.Get("/api/users", deps.UsersHandler.ListClients)
			r.Post("/api/users", deps.UsersHandler.CreateClient)
			r.Get("/api/users/{clientId}", deps.UsersHandler.GetClientDetail)
			r.Delete("/api/users/{clientId}", deps.UsersHandler.DeleteClient)
			r.Post("/api/users/{clientId}/roles", deps.UsersHandler.AssignRole)
			r.Delete("/api/users/{clientId}/roles/{roleId}", deps.UsersHandler.RevokeRole)
			r.Post("/api/users/{clientId}/path-rules", deps.UsersHandler.GrantPathRule)
			r.Delete("/api/users/{clientId}/path-rules/{ruleId}", deps.UsersHandler.RevokePathRule)
			r.With(WithSuppressBodyLogging).Post("/api/users/{clientId}/api-keys", deps.UsersHandler.CreateAPIKey)
			r.With(WithSuppressBodyLogging).Delete("/api/users/{clientId}/api-keys/{keyId}", deps.UsersHandler.RevokeAPIKey)
			r.With(WithSuppressBodyLogging).Post("/api/users/{clientId}/credentials", deps.UsersHandler.CreateCredential)
			r.Post("/api/users/{clientId}/sessions/revoke-all", deps.UsersHandler.RevokeAllSessions)
		}
		if deps.APIRouteRegistrar != nil {
			deps.APIRouteRegistrar(r)
		}
		if deps.AuditQueryHandler != nil {
			r.Get("/api/audit/events", deps.AuditQueryHandler.ServeHTTP)
		}
		if deps.AuditExportHandler != nil {
			r.Get("/api/audit/events/export", deps.AuditExportHandler.ServeHTTP)
		}
	})

	return r
}
