package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// errorResponse is the wire format for API errors.
type errorResponse struct {
	Error   string        `json:"error"`
	Message string        `json:"message"`
	Details []fieldDetail `json:"details,omitempty"`
}

type fieldDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: code, Message: message})
}

// writeServiceError maps domain errors to the appropriate HTTP error response.
func writeServiceError(w http.ResponseWriter, err error) {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		details := make([]fieldDetail, len(ve.Fields))
		for i, f := range ve.Fields {
			details[i] = fieldDetail{Field: f.Field, Message: f.Message}
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error:   "validation_failed",
			Message: "Request validation failed",
			Details: details,
		})
		return
	}

	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}

	if errors.Is(err, domain.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", err.Error())
		return
	}

	if errors.Is(err, domain.ErrClientNotActive) {
		writeError(w, http.StatusUnprocessableEntity, "client_not_active", err.Error())
		return
	}

	writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
}

func decodeJSON(r *http.Request, v any) error {
	defer func() { _ = r.Body.Close() }()
	return json.NewDecoder(r.Body).Decode(v)
}
