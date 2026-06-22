//nolint:revive // transport package intentionally named http
package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// NewRouter returns a chi router with all audit API routes and middleware registered.
func NewRouter(h *Handler, export *ExportHandler, logger *zap.Logger) chi.Router {
	r := chi.NewRouter()

	r.Use(middleware.RealIP)
	r.Use(middleware.RequestID)
	r.Use(PanicRecovery(logger))
	r.Use(MetricsMiddleware)
	r.Use(TracingMiddleware)
	r.Use(RequestLogger(logger))

	r.Post("/v1/events", h.HandleEvent)
	r.Post("/v1/events/batch", h.HandleBatch)
	r.Get("/v1/events", h.HandleQuery)
	if export != nil {
		r.Get("/v1/events/export", export.HandleExport)
	}
	r.Get("/healthz", h.HandleHealth)

	return r
}
