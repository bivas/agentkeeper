package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

var responseLogger = zap.NewNop()

// SetResponseLogger configures the package-level logger used by response helpers.
func SetResponseLogger(l *zap.Logger) {
	responseLogger = l
}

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
	if err := json.NewEncoder(w).Encode(v); err != nil {
		responseLogger.Error("json encode failed", zap.Error(err))
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: code, Message: message})
}

// writeServiceError maps domain errors to the appropriate HTTP error response
// per the session-manager API contract.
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

	if errors.Is(err, domain.ErrUnauthorized) {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Invalid credentials")
		return
	}

	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Resource not found")
		return
	}

	if errors.Is(err, domain.ErrSessionExpired) || errors.Is(err, domain.ErrSessionRevoked) {
		writeError(w, http.StatusGone, "session_gone", "Session is expired or revoked and cannot be refreshed")
		return
	}

	if errors.Is(err, domain.ErrClientNotActive) {
		responseLogger.Warn("client not active", zap.Error(err))
		writeError(w, http.StatusUnprocessableEntity, "client_not_active", "Client is not active")
		return
	}

	if errors.Is(err, domain.ErrKeyLimitReached) {
		writeError(w, http.StatusConflict, "conflict", "Maximum active API keys reached for client")
		return
	}

	if errors.Is(err, domain.ErrKeyNotFound) {
		writeError(w, http.StatusNotFound, "key_not_found", "API key not found or inactive")
		return
	}

	if errors.Is(err, domain.ErrKeyRevoked) {
		writeError(w, http.StatusConflict, "conflict", "API key already revoked")
		return
	}

	if errors.Is(err, domain.ErrConflict) {
		responseLogger.Warn("conflict error", zap.Error(err))
		writeError(w, http.StatusConflict, "conflict", "Resource already exists")
		return
	}

	if errors.Is(err, context.DeadlineExceeded) {
		responseLogger.Warn("request deadline exceeded", zap.Error(err))
		writeError(w, http.StatusGatewayTimeout, "gateway_timeout", "Request deadline exceeded")
		return
	}

	if errors.Is(err, context.Canceled) {
		responseLogger.Warn("client closed request", zap.Error(err))
		writeError(w, 499, "client_closed_request", "Client closed request")
		return
	}

	if errors.Is(err, domain.ErrInfrastructure) {
		responseLogger.Error("infrastructure error", zap.Error(err))
		writeError(w, http.StatusServiceUnavailable, "service_unavailable", "Service temporarily unavailable")
		return
	}

	responseLogger.Error("unhandled service error", zap.Error(err))
	writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
}

const maxRequestBodyBytes = 1 << 20 // 1 MB

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer func() { _ = r.Body.Close() }()
	return json.NewDecoder(r.Body).Decode(v)
}
