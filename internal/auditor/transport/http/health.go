package http

import "net/http"

// HandleHealth handles GET /healthz, reporting writer status.
func (h *Handler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	// Stub: not implemented yet — tests must fail.
	w.WriteHeader(http.StatusNotImplemented)
}
