package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

// Handler serves the broker's HTTP endpoints.
type Handler struct {
	service domain.BrokerService
	logger  *zap.Logger
}

// NewHandler creates an HTTP handler backed by the given BrokerService.
func NewHandler(service domain.BrokerService, logger *zap.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

type accessRequestBody struct {
	Path string `json:"path"`
}

const maxRequestBodyBytes = 1 << 20

// SecretAccess handles POST /v1/secrets/access — the primary secret retrieval endpoint.
func (h *Handler) SecretAccess(w http.ResponseWriter, r *http.Request) {
	correlationID := CorrelationIDFromContext(r.Context())

	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		writeError(w, http.StatusUnauthorized, "authentication_failed", "Authentication failed", correlationID)
		return
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		writeError(w, http.StatusUnauthorized, "authentication_failed", "Authentication failed", correlationID)
		return
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")

	var body accessRequestBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Request validation failed", correlationID)
		return
	}

	if body.Path == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error:         "validation_failed",
			Message:       "Request validation failed",
			CorrelationID: correlationID,
			Details:       []fieldDetail{{Field: "path", Message: "must not be empty"}},
		})
		return
	}

	req := domain.AccessRequest{
		SessionToken:  token,
		SecretPath:    body.Path,
		CorrelationID: correlationID,
	}

	ctx := context.WithValue(r.Context(), domain.TransportKey, "http")
	resp, err := h.service.Access(ctx, req)
	if err != nil {
		var brokerErr *domain.BrokerError
		if errors.As(err, &brokerErr) {
			writeBrokerError(w, brokerErr, correlationID)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error", correlationID)
		return
	}

	writeJSON(w, http.StatusOK, successResponse{
		Value:         base64.StdEncoding.EncodeToString(resp.Value),
		CorrelationID: resp.CorrelationID,
		AccessedAt:    resp.AccessedAt.Format(time.RFC3339),
	})
}
