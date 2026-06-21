//nolint:revive // transport package intentionally named http
package http

import (
	"net/http"
	"time"

	"github.com/bivas/agentkeeper/internal/auditor/query"
	"go.uber.org/zap"
)

// ExportHandler serves GET /v1/events/export (streaming export stub for Phase 2).
type ExportHandler struct {
	reader    query.Reader
	maxWindow time.Duration
	logger    *zap.Logger
}

// NewExportHandler constructs an ExportHandler backed by the given reader.
func NewExportHandler(reader query.Reader, maxWindow time.Duration, logger *zap.Logger) *ExportHandler {
	return &ExportHandler{
		reader:    reader,
		maxWindow: maxWindow,
		logger:    logger,
	}
}

// HandleExport is a Phase 2 stub; full streaming logic lands in Phase 3.
func (h *ExportHandler) HandleExport(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}
