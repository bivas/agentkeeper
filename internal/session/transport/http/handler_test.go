package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func newTestHandler() *Handler {
	return &Handler{
		sessions: &mockSessionService{},
		creds:    &mockCredentialService{},
		logger:   zap.NewNop(),
	}
}

func TestHandler_CreateSession_Success(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(time.Hour)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		createFn: func(_ context.Context, cID uuid.UUID, secret string, _ time.Duration, rotatesFrom uuid.UUID) (*domain.Session, string, error) {
			assert.Equal(t, clientID, cID)
			assert.Equal(t, "my-secret", secret)
			assert.Equal(t, uuid.Nil, rotatesFrom)
			return &domain.Session{
				ID:        sessionID,
				ClientID:  cID,
				Status:    domain.SessionStatusActive,
				CreatedAt: now,
				ExpiresAt: expiresAt,
			}, "abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234", nil
		},
	}

	body := `{"clientId":"` + clientID.String() + `","secret":"my-secret"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, sessionID.String(), resp["sessionId"])
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.NotEmpty(t, resp["token"])
	assert.NotEmpty(t, resp["expiresAt"])
}

func TestHandler_CreateSession_InvalidJSON(t *testing.T) {
	h := newTestHandler()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString("{invalid"))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_CreateSession_MissingClientID(t *testing.T) {
	h := newTestHandler()
	body := `{"secret":"my-secret"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_CreateSession_MissingSecret(t *testing.T) {
	h := newTestHandler()
	body := `{"clientId":"` + uuid.New().String() + `"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_CreateSession_Unauthorized(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		createFn: func(_ context.Context, _ uuid.UUID, _ string, _ time.Duration, _ uuid.UUID) (*domain.Session, string, error) {
			return nil, "", domain.ErrUnauthorized
		},
	}

	body := `{"clientId":"` + uuid.New().String() + `","secret":"bad"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "unauthorized", resp.Error)
}

func TestHandler_CreateSession_ClientNotActive(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		createFn: func(_ context.Context, _ uuid.UUID, _ string, _ time.Duration, _ uuid.UUID) (*domain.Session, string, error) {
			return nil, "", domain.ErrClientNotActive
		},
	}

	body := `{"clientId":"` + uuid.New().String() + `","secret":"secret"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "client_not_active", resp.Error)
}

func TestHandler_CreateSession_InvalidClientIDFormat(t *testing.T) {
	h := newTestHandler()
	body := `{"clientId":"not-a-uuid","secret":"secret"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_CreateSession_RotatesFromSessionID_ValidUUID(t *testing.T) {
	clientID := uuid.New()
	priorSessionID := uuid.New()

	h := newTestHandler()
	h.sessions = &mockSessionService{
		createFn: func(_ context.Context, cID uuid.UUID, _ string, _ time.Duration, rotatesFrom uuid.UUID) (*domain.Session, string, error) {
			assert.Equal(t, clientID, cID)
			assert.Equal(t, priorSessionID, rotatesFrom)
			return &domain.Session{ID: uuid.New(), ClientID: cID, Status: domain.SessionStatusActive}, "token", nil
		},
	}

	body := `{"clientId":"` + clientID.String() + `","secret":"my-secret","rotatesFromSessionId":"` + priorSessionID.String() + `"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
}

func TestHandler_CreateSession_RotatesFromSessionID_MalformedUUID(t *testing.T) {
	h := newTestHandler()
	clientID := uuid.New()

	body := `{"clientId":"` + clientID.String() + `","secret":"my-secret","rotatesFromSessionId":"not-a-uuid"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ValidateSession_ValidToken(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	expiresAt := time.Now().UTC().Add(time.Hour).Truncate(time.Second)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		validateFn: func(_ context.Context, token string) (*domain.ValidationResult, error) {
			assert.Equal(t, "abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234", token)
			return &domain.ValidationResult{
				Valid:        true,
				SessionID:    sessionID,
				ClientID:     clientID,
				Roles:        []string{"reader", "writer"},
				Status:       domain.SessionStatusActive,
				ExpiresAt:    expiresAt,
				RemainingTTL: time.Hour,
			}, nil
		},
	}

	body := `{"token":"abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, true, resp["valid"])
	assert.Equal(t, sessionID.String(), resp["sessionId"])
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.NotNil(t, resp["roles"])
	assert.Equal(t, "active", resp["status"])
	assert.NotNil(t, resp["expiresAt"])
	assert.NotNil(t, resp["remainingTTLSeconds"])
}

func TestHandler_ValidateSession_ExpiredToken(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		validateFn: func(_ context.Context, _ string) (*domain.ValidationResult, error) {
			return &domain.ValidationResult{
				Valid:        false,
				DenialReason: "session expired",
			}, nil
		},
	}

	body := `{"token":"abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, false, resp["valid"])
	assert.Equal(t, "session expired", resp["reason"])
}

func TestHandler_ValidateSession_RevokedToken(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		validateFn: func(_ context.Context, _ string) (*domain.ValidationResult, error) {
			return &domain.ValidationResult{
				Valid:        false,
				DenialReason: "session revoked",
			}, nil
		},
	}

	body := `{"token":"abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, false, resp["valid"])
	assert.Equal(t, "session revoked", resp["reason"])
}

func TestHandler_ValidateSession_UnknownToken(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		validateFn: func(_ context.Context, _ string) (*domain.ValidationResult, error) {
			return &domain.ValidationResult{
				Valid:        false,
				DenialReason: "session not found",
			}, nil
		},
	}

	body := `{"token":"abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, false, resp["valid"])
	assert.Equal(t, "session not found", resp["reason"])
}

func TestHandler_ValidateSession_InvalidJSON(t *testing.T) {
	h := newTestHandler()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString("{broken"))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_ValidateSession_MissingToken(t *testing.T) {
	h := newTestHandler()
	body := `{}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ValidateSession_InfrastructureError(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		validateFn: func(_ context.Context, _ string) (*domain.ValidationResult, error) {
			return nil, domain.ErrInfrastructure
		},
	}

	body := `{"token":"abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234abcd1234"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/validate", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ValidateSession(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

func TestHandler_RefreshSession_Success(t *testing.T) {
	sessionID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	newExpiry := now.Add(time.Hour)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		refreshFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:        sessionID,
				ClientID:  uuid.New(),
				Status:    domain.SessionStatusActive,
				ExpiresAt: newExpiry,
			}, nil
		},
	}

	router := chi.NewRouter()
	router.Post("/v1/sessions/{sessionId}/refresh", h.RefreshSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/"+sessionID.String()+"/refresh", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, sessionID.String(), resp["sessionId"])
	assert.Equal(t, "active", resp["status"])
	assert.NotEmpty(t, resp["expiresAt"])
}

func TestHandler_RefreshSession_Gone_Expired(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		refreshFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrSessionExpired
		},
	}

	router := chi.NewRouter()
	router.Post("/v1/sessions/{sessionId}/refresh", h.RefreshSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/"+uuid.New().String()+"/refresh", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusGone, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "session_gone", resp.Error)
}

func TestHandler_RefreshSession_Gone_Revoked(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		refreshFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrSessionRevoked
		},
	}

	router := chi.NewRouter()
	router.Post("/v1/sessions/{sessionId}/refresh", h.RefreshSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/"+uuid.New().String()+"/refresh", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusGone, rr.Code)
}

func TestHandler_RefreshSession_NotFound(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		refreshFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrNotFound
		},
	}

	router := chi.NewRouter()
	router.Post("/v1/sessions/{sessionId}/refresh", h.RefreshSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/"+uuid.New().String()+"/refresh", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "not_found", resp.Error)
}

func TestHandler_RefreshSession_InvalidSessionID(t *testing.T) {
	h := newTestHandler()

	router := chi.NewRouter()
	router.Post("/v1/sessions/{sessionId}/refresh", h.RefreshSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions/not-a-uuid/refresh", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_RevokeByClient_Success(t *testing.T) {
	clientID := uuid.New()

	h := newTestHandler()
	h.sessions = &mockSessionService{
		revokeByClientFn: func(_ context.Context, id uuid.UUID) (int, error) {
			assert.Equal(t, clientID, id)
			return 3, nil
		},
	}

	router := chi.NewRouter()
	router.Delete("/v1/sessions/by-client/{clientId}", h.RevokeByClient)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/by-client/"+clientID.String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.Equal(t, float64(3), resp["revokedCount"])
}

func TestHandler_RevokeByClient_ZeroRevoked(t *testing.T) {
	clientID := uuid.New()

	h := newTestHandler()
	h.sessions = &mockSessionService{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) {
			return 0, nil
		},
	}

	router := chi.NewRouter()
	router.Delete("/v1/sessions/by-client/{clientId}", h.RevokeByClient)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/by-client/"+clientID.String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.Equal(t, float64(0), resp["revokedCount"])
}

func TestHandler_RevokeByClient_InvalidClientID(t *testing.T) {
	h := newTestHandler()

	router := chi.NewRouter()
	router.Delete("/v1/sessions/by-client/{clientId}", h.RevokeByClient)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/by-client/not-a-uuid", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_RevokeByClient_ServiceError(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) {
			return 0, domain.ErrInfrastructure
		},
	}

	router := chi.NewRouter()
	router.Delete("/v1/sessions/by-client/{clientId}", h.RevokeByClient)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/by-client/"+uuid.New().String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

func TestHandler_CreateCredential_Success(t *testing.T) {
	clientID := uuid.New()
	credID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.creds = &mockCredentialService{
		createFn: func(_ context.Context, cID uuid.UUID) (*domain.ClientCredential, string, error) {
			assert.Equal(t, clientID, cID)
			return &domain.ClientCredential{
				ID:        credID,
				ClientID:  cID,
				Status:    domain.CredentialStatusActive,
				CreatedAt: now,
			}, "plaintext-secret", nil
		},
	}

	body := `{"clientId":"` + clientID.String() + `"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/credentials", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateCredential(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.NotEmpty(t, resp["secret"])
	assert.NotEmpty(t, resp["credentialId"])
	assert.NotEmpty(t, resp["createdAt"])
}

func TestHandler_CreateCredential_InvalidJSON(t *testing.T) {
	h := newTestHandler()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/credentials", bytes.NewBufferString("not-json"))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateCredential(rr, req)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_CreateCredential_MissingClientID(t *testing.T) {
	h := newTestHandler()
	body := `{}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/credentials", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateCredential(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_CreateCredential_InvalidClientIDFormat(t *testing.T) {
	h := newTestHandler()
	body := `{"clientId":"not-uuid"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/credentials", bytes.NewBufferString(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.CreateCredential(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_GetSession_Active(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(time.Hour)
	lastActivity := now.Add(-10 * time.Minute)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		getFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusActive,
				CreatedAt:      now,
				ExpiresAt:      expiresAt,
				LastActivityAt: lastActivity,
			}, nil
		},
	}

	router := chi.NewRouter()
	router.Get("/v1/sessions/{sessionId}", h.GetSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions/"+sessionID.String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, sessionID.String(), resp["sessionId"])
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.Equal(t, "active", resp["status"])
	assert.NotEmpty(t, resp["createdAt"])
	assert.NotEmpty(t, resp["expiresAt"])
	assert.NotEmpty(t, resp["lastActivityAt"])
	assert.Nil(t, resp["revokedAt"])
	assert.Nil(t, resp["rotatedAt"])
}

func TestHandler_GetSession_RotatedAtSet(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	rotatedAt := now

	h := newTestHandler()
	h.sessions = &mockSessionService{
		getFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusActive,
				CreatedAt:      now,
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now.Add(-10 * time.Minute),
				RotatedAt:      &rotatedAt,
			}, nil
		},
	}

	router := chi.NewRouter()
	router.Get("/v1/sessions/{sessionId}", h.GetSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions/"+sessionID.String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	require.NotNil(t, resp["rotatedAt"])
	_, parseErr := time.Parse(time.RFC3339, resp["rotatedAt"].(string))
	assert.NoError(t, parseErr, "rotatedAt must be a valid RFC 3339 timestamp")
}

func TestHandler_GetSession_Revoked(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	revokedAt := now.Add(-15 * time.Minute)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		getFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now.Add(-time.Hour),
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now.Add(-30 * time.Minute),
				RevokedAt:      &revokedAt,
			}, nil
		},
	}

	router := chi.NewRouter()
	router.Get("/v1/sessions/{sessionId}", h.GetSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions/"+sessionID.String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, sessionID.String(), resp["sessionId"])
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.Equal(t, "revoked", resp["status"])
	assert.NotNil(t, resp["revokedAt"])
}

func TestHandler_GetSession_NotFound(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		getFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrNotFound
		},
	}

	router := chi.NewRouter()
	router.Get("/v1/sessions/{sessionId}", h.GetSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions/"+uuid.New().String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "not_found", resp.Error)
}

func TestHandler_GetSession_InvalidSessionID(t *testing.T) {
	h := newTestHandler()

	router := chi.NewRouter()
	router.Get("/v1/sessions/{sessionId}", h.GetSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions/not-a-uuid", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_RevokeSession_Success(t *testing.T) {
	sessionID := uuid.New()

	h := newTestHandler()
	h.sessions = &mockSessionService{
		revokeFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:     sessionID,
				Status: domain.SessionStatusRevoked,
			}, nil
		},
	}

	router := chi.NewRouter()
	router.Delete("/v1/sessions/{sessionId}", h.RevokeSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/"+sessionID.String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, sessionID.String(), resp["sessionId"])
	assert.Equal(t, "revoked", resp["status"])
}

func TestHandler_RevokeSession_InvalidSessionID(t *testing.T) {
	h := newTestHandler()

	router := chi.NewRouter()
	router.Delete("/v1/sessions/{sessionId}", h.RevokeSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/not-a-uuid", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "sessionId", resp.Details[0].Field)
	assert.Equal(t, "must be a valid UUID", resp.Details[0].Message)
}

func TestHandler_RevokeSession_NotFound(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		revokeFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrNotFound
		},
	}

	router := chi.NewRouter()
	router.Delete("/v1/sessions/{sessionId}", h.RevokeSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/"+uuid.New().String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "not_found", resp.Error)
}

func TestHandler_RevokeSession_ServiceError(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		revokeFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrInfrastructure
		},
	}

	router := chi.NewRouter()
	router.Delete("/v1/sessions/{sessionId}", h.RevokeSession)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, "/v1/sessions/"+uuid.New().String(), nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}
