package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type createAPIKeyRequest struct {
	ClientID  string  `json:"client_id"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

type createAPIKeyResponse struct {
	ID        string  `json:"id"`
	ClientID  string  `json:"client_id"`
	Key       string  `json:"key"`
	KeyPrefix string  `json:"key_prefix"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

// CreateAPIKey handles POST /v1/api-keys: create an API key for a client.
func (h *Handler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req createAPIKeyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid request body")
		return
	}

	if req.ClientID == "" {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "client_id", Message: "must not be empty",
		}))
		return
	}

	clientID, err := uuid.Parse(req.ClientID)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "client_id", Message: "must be a valid UUID",
		}))
		return
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			writeServiceError(w, domain.NewValidationError(domain.FieldError{
				Field: "expires_at", Message: "must be a valid RFC 3339 timestamp",
			}))
			return
		}
		expiresAt = &t
	}

	key, plaintext, err := h.apiKeys.Create(r.Context(), clientID, expiresAt)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := createAPIKeyResponse{
		ID:        key.ID.String(),
		ClientID:  key.ClientID.String(),
		Key:       plaintext,
		KeyPrefix: key.KeyPrefix,
		Status:    string(key.Status),
		CreatedAt: key.CreatedAt.Format(time.RFC3339),
	}
	if key.ExpiresAt != nil {
		formatted := key.ExpiresAt.Format(time.RFC3339)
		resp.ExpiresAt = &formatted
	}

	writeJSON(w, http.StatusCreated, resp)
}

type apiKeyListItem struct {
	ID              string  `json:"id"`
	ClientID        string  `json:"client_id"`
	KeyPrefix       string  `json:"key_prefix"`
	Status          string  `json:"status"`
	CreatedAt       string  `json:"created_at"`
	ExpiresAt       *string `json:"expires_at,omitempty"`
	LastValidatedAt *string `json:"last_validated_at,omitempty"`
}

type listAPIKeysResponse struct {
	Keys []apiKeyListItem `json:"keys"`
}

// ListAPIKeys handles GET /v1/api-keys: list API keys for a client.
func (h *Handler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	clientIDStr := r.URL.Query().Get("client_id")
	if clientIDStr == "" {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "client_id", Message: "is required",
		}))
		return
	}

	clientID, err := uuid.Parse(clientIDStr)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "client_id", Message: "must be a valid UUID",
		}))
		return
	}

	keys, err := h.apiKeys.List(r.Context(), clientID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	items := make([]apiKeyListItem, len(keys))
	for i, k := range keys {
		item := apiKeyListItem{
			ID:        k.ID.String(),
			ClientID:  k.ClientID.String(),
			KeyPrefix: k.KeyPrefix,
			Status:    string(k.Status),
			CreatedAt: k.CreatedAt.Format(time.RFC3339),
		}
		if k.ExpiresAt != nil {
			formatted := k.ExpiresAt.Format(time.RFC3339)
			item.ExpiresAt = &formatted
		}
		if k.LastValidatedAt != nil {
			formatted := k.LastValidatedAt.Format(time.RFC3339)
			item.LastValidatedAt = &formatted
		}
		items[i] = item
	}

	writeJSON(w, http.StatusOK, listAPIKeysResponse{Keys: items})
}

// RevokeAPIKey handles DELETE /v1/api-keys/{keyId}: revoke an API key.
func (h *Handler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	keyIDStr := chi.URLParam(r, "keyId")
	keyID, err := uuid.Parse(keyIDStr)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "keyId", Message: "must be a valid UUID",
		}))
		return
	}

	if err := h.apiKeys.Revoke(r.Context(), keyID); err != nil {
		writeServiceError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type resolveAPIKeyRequest struct {
	Key string `json:"key"`
}

type resolveAPIKeyResponse struct {
	ClientID     string `json:"client_id"`
	ClientStatus string `json:"client_status"`
	KeyID        string `json:"key_id"`
	KeyPrefix    string `json:"key_prefix"`
}

// ResolveAPIKey handles POST /v1/api-keys/resolve: resolve a raw API key to a client identity.
func (h *Handler) ResolveAPIKey(w http.ResponseWriter, r *http.Request) {
	var req resolveAPIKeyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid request body")
		return
	}

	if req.Key == "" {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "key", Message: "is required",
		}))
		return
	}

	identity, err := h.apiKeys.Resolve(r.Context(), req.Key)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, resolveAPIKeyResponse{
		ClientID:     identity.ClientID.String(),
		ClientStatus: identity.ClientStatus,
		KeyID:        identity.KeyID.String(),
		KeyPrefix:    identity.KeyPrefix,
	})
}
