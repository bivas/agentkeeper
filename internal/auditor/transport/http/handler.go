package http

import (
	"net/http"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.uber.org/zap"
)

// Handler provides HTTP endpoints for audit event ingestion.
type Handler struct {
	auditor audit.Auditor
	logger  *zap.Logger
}

// NewHandler creates a Handler backed by the given Auditor.
func NewHandler(a audit.Auditor, logger *zap.Logger) *Handler {
	return &Handler{auditor: a, logger: logger}
}

// HandleEvent handles POST /v1/events for single event ingestion.
func (h *Handler) HandleEvent(w http.ResponseWriter, r *http.Request) {
	// Stub: not implemented yet — tests must fail.
	w.WriteHeader(http.StatusNotImplemented)
}

// HandleBatch handles POST /v1/events/batch for batch event ingestion.
func (h *Handler) HandleBatch(w http.ResponseWriter, r *http.Request) {
	// Stub: not implemented yet — tests must fail.
	w.WriteHeader(http.StatusNotImplemented)
}
