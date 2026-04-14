package http

import (
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

// NewRouter builds a chi.Router with all secret-broker HTTP routes and middleware.
func NewRouter(service domain.BrokerService, logger *zap.Logger) chi.Router {
	return NewRouterWithHealth(service, nil, logger)
}

// NewRouterWithHealth builds a chi.Router with health endpoints added.
func NewRouterWithHealth(service domain.BrokerService, healthHandler *HealthHandler, logger *zap.Logger) chi.Router {
	SetResponseLogger(logger)

	handler := NewHandler(service, logger)

	r := chi.NewRouter()
	r.Use(CorrelationID)
	r.Use(RequestLogger(logger))
	r.Use(PanicRecovery(logger))

	r.Post("/v1/secrets/access", handler.SecretAccess)

	if healthHandler != nil {
		r.Get("/healthz", healthHandler.HealthCheck)
		r.Get("/readyz", healthHandler.HealthCheck)
	}

	return r
}
