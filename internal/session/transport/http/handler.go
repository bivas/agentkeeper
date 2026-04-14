// Package http implements the HTTP transport layer for the session-manager API.
package http

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// Handler groups HTTP request handlers for the session-manager API.
type Handler struct {
	sessions domain.SessionService
	creds    domain.CredentialRepository
	logger   *zap.Logger
}

// NewHandler creates a Handler with the given service dependencies.
func NewHandler(
	sessions domain.SessionService,
	creds domain.CredentialRepository,
	logger *zap.Logger,
) *Handler {
	return &Handler{
		sessions: sessions,
		creds:    creds,
		logger:   logger,
	}
}

type createSessionRequest struct {
	ClientID string `json:"clientId"`
	Secret   string `json:"secret"`
}

type createSessionResponse struct {
	SessionID string `json:"sessionId"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
	ClientID  string `json:"clientId"`
}

// CreateSession handles POST session creation: authenticate client and return a new bearer token.
func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	var req createSessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid request body")
		return
	}

	var fields []domain.FieldError
	if req.ClientID == "" {
		fields = append(fields, domain.FieldError{Field: "clientId", Message: "must not be empty"})
	}
	if req.Secret == "" {
		fields = append(fields, domain.FieldError{Field: "secret", Message: "must not be empty"})
	}
	if len(fields) > 0 {
		writeServiceError(w, domain.NewValidationError(fields...))
		return
	}

	clientID, err := uuid.Parse(req.ClientID)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "clientId", Message: "must be a valid UUID",
		}))
		return
	}

	session, token, err := h.sessions.Create(r.Context(), clientID, req.Secret)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, createSessionResponse{
		SessionID: session.ID.String(),
		Token:     token,
		ExpiresAt: session.ExpiresAt.Format(time.RFC3339),
		ClientID:  session.ClientID.String(),
	})
}

type validateSessionRequest struct {
	Token string `json:"token"`
}

type validateSessionValidResponse struct {
	Valid               bool     `json:"valid"`
	SessionID           string   `json:"sessionId"`
	ClientID            string   `json:"clientId"`
	Roles               []string `json:"roles"`
	Status              string   `json:"status"`
	ExpiresAt           string   `json:"expiresAt"`
	RemainingTTLSeconds int64    `json:"remainingTTLSeconds"`
}

type validateSessionInvalidResponse struct {
	Valid  bool   `json:"valid"`
	Reason string `json:"reason"`
}

// ValidateSession handles token validation and returns roles and TTL when valid.
func (h *Handler) ValidateSession(w http.ResponseWriter, r *http.Request) {
	var req validateSessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid request body")
		return
	}

	if req.Token == "" {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "token", Message: "must not be empty",
		}))
		return
	}

	result, err := h.sessions.Validate(r.Context(), req.Token)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	if !result.Valid {
		writeJSON(w, http.StatusOK, validateSessionInvalidResponse{
			Valid:  false,
			Reason: result.DenialReason,
		})
		return
	}

	writeJSON(w, http.StatusOK, validateSessionValidResponse{
		Valid:               true,
		SessionID:           result.SessionID.String(),
		ClientID:            result.ClientID.String(),
		Roles:               result.Roles,
		Status:              string(result.Status),
		ExpiresAt:           result.ExpiresAt.Format(time.RFC3339),
		RemainingTTLSeconds: int64(result.RemainingTTL.Seconds()),
	})
}

type refreshSessionResponse struct {
	SessionID string `json:"sessionId"`
	ExpiresAt string `json:"expiresAt"`
	Status    string `json:"status"`
}

// RefreshSession extends session expiry for the sessionId in the URL path.
func (h *Handler) RefreshSession(w http.ResponseWriter, r *http.Request) {
	sessionIDStr := chi.URLParam(r, "sessionId")
	sessionID, err := uuid.Parse(sessionIDStr)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "sessionId", Message: "must be a valid UUID",
		}))
		return
	}

	session, err := h.sessions.Refresh(r.Context(), sessionID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, refreshSessionResponse{
		SessionID: session.ID.String(),
		ExpiresAt: session.ExpiresAt.Format(time.RFC3339),
		Status:    string(session.Status),
	})
}

type revokeByClientResponse struct {
	ClientID     string `json:"clientId"`
	RevokedCount int    `json:"revokedCount"`
}

// RevokeByClient revokes all sessions for the clientId in the URL path.
func (h *Handler) RevokeByClient(w http.ResponseWriter, r *http.Request) {
	clientIDStr := chi.URLParam(r, "clientId")
	clientID, err := uuid.Parse(clientIDStr)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "clientId", Message: "must be a valid UUID",
		}))
		return
	}

	count, err := h.sessions.RevokeByClient(r.Context(), clientID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, revokeByClientResponse{
		ClientID:     clientID.String(),
		RevokedCount: count,
	})
}

type getSessionResponse struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RevokedAt      *string `json:"revokedAt"`
}

// GetSession returns session metadata for the sessionId in the URL path.
func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) {
	sessionIDStr := chi.URLParam(r, "sessionId")
	sessionID, err := uuid.Parse(sessionIDStr)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "sessionId", Message: "must be a valid UUID",
		}))
		return
	}

	session, err := h.sessions.Get(r.Context(), sessionID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := getSessionResponse{
		SessionID:      session.ID.String(),
		ClientID:       session.ClientID.String(),
		Status:         string(session.Status),
		CreatedAt:      session.CreatedAt.Format(time.RFC3339),
		ExpiresAt:      session.ExpiresAt.Format(time.RFC3339),
		LastActivityAt: session.LastActivityAt.Format(time.RFC3339),
	}

	if session.RevokedAt != nil {
		formatted := session.RevokedAt.Format(time.RFC3339)
		resp.RevokedAt = &formatted
	}

	writeJSON(w, http.StatusOK, resp)
}

type createCredentialRequest struct {
	ClientID  string `json:"clientId"`
	CreatedBy string `json:"createdBy,omitempty"`
}

type createCredentialResponse struct {
	CredentialID string `json:"credentialId"`
	ClientID     string `json:"clientId"`
	Secret       string `json:"secret"`
	CreatedAt    string `json:"createdAt"`
}

// CreateCredential issues a new active credential for the client and returns the one-time plaintext secret.
func (h *Handler) CreateCredential(w http.ResponseWriter, r *http.Request) {
	var req createCredentialRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid request body")
		return
	}

	if req.ClientID == "" {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "clientId", Message: "must not be empty",
		}))
		return
	}

	clientID, err := uuid.Parse(req.ClientID)
	if err != nil {
		writeServiceError(w, domain.NewValidationError(domain.FieldError{
			Field: "clientId", Message: "must be a valid UUID",
		}))
		return
	}

	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		h.logger.Error("failed to generate credential secret", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}
	plainSecret := hex.EncodeToString(secretBytes)

	hash, err := bcrypt.GenerateFromPassword([]byte(plainSecret), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Error("failed to hash credential secret", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	now := time.Now().UTC()
	cred := &domain.ClientCredential{
		ID:         uuid.New(),
		ClientID:   clientID,
		SecretHash: string(hash),
		Status:     domain.CredentialStatusActive,
		CreatedAt:  now,
	}

	if err := h.creds.Create(r.Context(), cred); err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, createCredentialResponse{
		CredentialID: cred.ID.String(),
		ClientID:     cred.ClientID.String(),
		Secret:       plainSecret,
		CreatedAt:    cred.CreatedAt.Format(time.RFC3339),
	})
}
