//nolint:revive // transport package intentionally named http
package http

import "net/http"

// HandleHealth handles GET /healthz, reporting writer status.
func (h *Handler) HandleHealth(w http.ResponseWriter, _ *http.Request) {
	hs := h.auditor.Health()

	status := http.StatusOK
	statusStr := "healthy"
	if !hs.Healthy {
		status = http.StatusServiceUnavailable
		statusStr = "unhealthy"
	}

	writeJSON(w, h.logger, status, healthResponse{
		Status:        statusStr,
		WriterReady:   hs.WriterReady,
		CurrentFile:   hs.CurrentFile,
		FileSizeBytes: hs.FileSizeBytes,
	})
}
