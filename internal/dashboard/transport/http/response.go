package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
)

// errorResponse is the wire format for API errors.
type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: code, Message: message})
}

func writeNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "Resource not found")
}

func writeMethodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
}

type upstreamErrorMapping struct {
	status   int
	code     string
	msg      string
	sentinel error
}

var upstreamErrorTable = []upstreamErrorMapping{
	{status: http.StatusNotFound, code: "not_found", msg: "Resource not found", sentinel: upstream.ErrUpstreamNotFound},
	{status: http.StatusConflict, code: "conflict", msg: "Request conflicts with current state", sentinel: upstream.ErrUpstreamConflict},
	{status: http.StatusForbidden, code: "forbidden", msg: "Request denied", sentinel: upstream.ErrUpstreamDenied},
	{status: http.StatusBadGateway, code: "upstream_error", msg: "Upstream request failed", sentinel: upstream.ErrUpstreamRejected},
	{status: http.StatusServiceUnavailable, code: "upstream_unavailable", msg: "Upstream service is temporarily unavailable", sentinel: upstream.ErrUpstreamUnavailable},
}

// UpstreamHTTPStatus maps a typed upstream error to an HTTP status code.
// Unclassified errors default to 502.
func UpstreamHTTPStatus(err error) int {
	for _, m := range upstreamErrorTable {
		if errors.Is(err, m.sentinel) {
			return m.status
		}
	}
	return http.StatusBadGateway
}

// UpstreamErrorCode returns the wire error code for a typed upstream error.
func UpstreamErrorCode(err error) string {
	for _, m := range upstreamErrorTable {
		if errors.Is(err, m.sentinel) {
			return m.code
		}
	}
	return "upstream_error"
}

// UpstreamErrorMessage returns a stable operator-facing message for a typed upstream error.
func UpstreamErrorMessage(err error) string {
	for _, m := range upstreamErrorTable {
		if errors.Is(err, m.sentinel) {
			return m.msg
		}
	}
	return "Upstream request failed"
}

// writeUpstreamError renders the BFF error envelope for a typed upstream failure.
func writeUpstreamError(w http.ResponseWriter, err error) {
	writeError(w, UpstreamHTTPStatus(err), UpstreamErrorCode(err), UpstreamErrorMessage(err))
}
