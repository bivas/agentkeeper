package http

import (
	"encoding/json"
	"net/http"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

var responseLogger = zap.NewNop()

// SetResponseLogger configures the package-level logger used by response helpers.
func SetResponseLogger(l *zap.Logger) {
	responseLogger = l
}

type errorResponse struct {
	Error         string        `json:"error"`
	Message       string        `json:"message"`
	CorrelationID string        `json:"correlationId,omitempty"`
	Details       []fieldDetail `json:"details,omitempty"`
}

type fieldDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type successResponse struct {
	Value         string `json:"value"`
	CorrelationID string `json:"correlationId"`
	AccessedAt    string `json:"accessedAt"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		responseLogger.Error("json encode failed", zap.Error(err))
	}
}

func writeError(w http.ResponseWriter, status int, code, message, correlationID string) {
	writeJSON(w, status, errorResponse{
		Error:         code,
		Message:       message,
		CorrelationID: correlationID,
	})
}

func writeBrokerError(w http.ResponseWriter, brokerErr *domain.BrokerError, correlationID string) {
	status := domain.CategoryToHTTPStatus(brokerErr.Category)
	writeJSON(w, status, errorResponse{
		Error:         string(brokerErr.Category),
		Message:       brokerErr.Message,
		CorrelationID: correlationID,
	})
}
