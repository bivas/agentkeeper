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

func newTestAPIKeyHandler(apiKeys domain.APIKeyService) *Handler {
	return &Handler{
		sessions: &mockSessionService{},
		creds:    &mockCredentialService{},
		apiKeys:  apiKeys,
		logger:   zap.NewNop(),
	}
}

// --- POST /v1/api-keys ---

func TestCreateAPIKey_Success(t *testing.T) {
	clientID := uuid.New()
	keyID := uuid.New()
	now := time.Now().UTC()

	svc := &mockAPIKeyService{
		createFn: func(_ context.Context, cID uuid.UUID, _ *time.Time) (*domain.APIKey, string, error) {
			assert.Equal(t, clientID, cID)
			return &domain.APIKey{
				ID:        keyID,
				ClientID:  cID,
				KeyPrefix: "7f3a8b9c",
				Status:    domain.APIKeyStatusActive,
				CreatedAt: now,
			}, "agk_7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c", nil
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"client_id":"` + clientID.String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateAPIKey(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, keyID.String(), resp["id"])
	assert.Equal(t, clientID.String(), resp["client_id"])
	assert.NotEmpty(t, resp["key"])
	assert.Equal(t, "7f3a8b9c", resp["key_prefix"])
	assert.Equal(t, "active", resp["status"])
}

func TestCreateAPIKey_WithExpiry(t *testing.T) {
	clientID := uuid.New()
	exp := time.Now().UTC().Add(24 * time.Hour)

	var capturedExpiry *time.Time
	svc := &mockAPIKeyService{
		createFn: func(_ context.Context, _ uuid.UUID, e *time.Time) (*domain.APIKey, string, error) {
			capturedExpiry = e
			return &domain.APIKey{
				ID:        uuid.New(),
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusActive,
				CreatedAt: time.Now().UTC(),
				ExpiresAt: e,
			}, "agk_test", nil
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"client_id":"` + clientID.String() + `","expires_at":"` + exp.Format(time.RFC3339) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateAPIKey(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	require.NotNil(t, capturedExpiry)
}

func TestCreateAPIKey_MissingClientID(t *testing.T) {
	h := newTestAPIKeyHandler(&mockAPIKeyService{})
	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateAPIKey(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateAPIKey_ClientNotFound(t *testing.T) {
	svc := &mockAPIKeyService{
		createFn: func(_ context.Context, _ uuid.UUID, _ *time.Time) (*domain.APIKey, string, error) {
			return nil, "", domain.ErrNotFound
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"client_id":"` + uuid.New().String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateAPIKey(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestCreateAPIKey_ClientInactive(t *testing.T) {
	svc := &mockAPIKeyService{
		createFn: func(_ context.Context, _ uuid.UUID, _ *time.Time) (*domain.APIKey, string, error) {
			return nil, "", domain.ErrClientNotActive
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"client_id":"` + uuid.New().String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateAPIKey(w, req)

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestCreateAPIKey_LimitReached(t *testing.T) {
	svc := &mockAPIKeyService{
		createFn: func(_ context.Context, _ uuid.UUID, _ *time.Time) (*domain.APIKey, string, error) {
			return nil, "", domain.ErrKeyLimitReached
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"client_id":"` + uuid.New().String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.CreateAPIKey(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)
}

// --- GET /v1/api-keys ---

func TestListAPIKeys_Success(t *testing.T) {
	clientID := uuid.New()
	keyID := uuid.New()
	now := time.Now().UTC()

	svc := &mockAPIKeyService{
		listFn: func(_ context.Context, cID uuid.UUID) ([]domain.APIKey, error) {
			return []domain.APIKey{
				{
					ID:        keyID,
					ClientID:  cID,
					KeyPrefix: "7f3a8b9c",
					Status:    domain.APIKeyStatusActive,
					CreatedAt: now,
				},
			}, nil
		},
	}

	h := newTestAPIKeyHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/v1/api-keys?client_id="+clientID.String(), nil)
	w := httptest.NewRecorder()

	h.ListAPIKeys(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	keys, ok := resp["keys"].([]interface{})
	require.True(t, ok)
	assert.Len(t, keys, 1)

	k := keys[0].(map[string]interface{})
	assert.Equal(t, keyID.String(), k["id"])
	assert.Nil(t, k["key"], "list must never return key material")
}

func TestListAPIKeys_MissingClientID(t *testing.T) {
	h := newTestAPIKeyHandler(&mockAPIKeyService{})
	req := httptest.NewRequest(http.MethodGet, "/v1/api-keys", nil)
	w := httptest.NewRecorder()

	h.ListAPIKeys(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// --- DELETE /v1/api-keys/{keyId} ---

func TestRevokeAPIKey_Success(t *testing.T) {
	keyID := uuid.New()

	svc := &mockAPIKeyService{
		revokeFn: func(_ context.Context, id uuid.UUID) error {
			assert.Equal(t, keyID, id)
			return nil
		},
	}

	h := newTestAPIKeyHandler(svc)

	r := chi.NewRouter()
	r.Delete("/v1/api-keys/{keyId}", h.RevokeAPIKey)

	req := httptest.NewRequest(http.MethodDelete, "/v1/api-keys/"+keyID.String(), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNoContent, w.Code)
}

func TestRevokeAPIKey_NotFound(t *testing.T) {
	svc := &mockAPIKeyService{
		revokeFn: func(_ context.Context, _ uuid.UUID) error {
			return domain.ErrKeyNotFound
		},
	}

	h := newTestAPIKeyHandler(svc)

	r := chi.NewRouter()
	r.Delete("/v1/api-keys/{keyId}", h.RevokeAPIKey)

	req := httptest.NewRequest(http.MethodDelete, "/v1/api-keys/"+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestRevokeAPIKey_AlreadyRevoked(t *testing.T) {
	svc := &mockAPIKeyService{
		revokeFn: func(_ context.Context, _ uuid.UUID) error {
			return domain.ErrKeyRevoked
		},
	}

	h := newTestAPIKeyHandler(svc)

	r := chi.NewRouter()
	r.Delete("/v1/api-keys/{keyId}", h.RevokeAPIKey)

	req := httptest.NewRequest(http.MethodDelete, "/v1/api-keys/"+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusConflict, w.Code)
}

// --- POST /v1/api-keys/resolve ---

func TestResolveAPIKey_Success(t *testing.T) {
	clientID := uuid.New()
	keyID := uuid.New()

	svc := &mockAPIKeyService{
		resolveFn: func(_ context.Context, _ string) (*domain.ResolvedIdentity, error) {
			return &domain.ResolvedIdentity{
				ClientID:     clientID,
				ClientStatus: "active",
				KeyID:        keyID,
				KeyPrefix:    "7f3a8b9c",
			}, nil
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"key":"agk_7f3a8b9c1d2e4f5a"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys/resolve", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.ResolveAPIKey(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, clientID.String(), resp["client_id"])
	assert.Equal(t, "active", resp["client_status"])
	assert.Equal(t, keyID.String(), resp["key_id"])
	assert.Equal(t, "7f3a8b9c", resp["key_prefix"])
}

func TestResolveAPIKey_MissingKey(t *testing.T) {
	h := newTestAPIKeyHandler(&mockAPIKeyService{})
	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys/resolve", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.ResolveAPIKey(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestResolveAPIKey_NotFound_Revoked_Expired_Identical(t *testing.T) {
	svc := &mockAPIKeyService{
		resolveFn: func(_ context.Context, _ string) (*domain.ResolvedIdentity, error) {
			return nil, domain.ErrKeyNotFound
		},
	}

	h := newTestAPIKeyHandler(svc)
	body := `{"key":"agk_deadbeef"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys/resolve", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	h.ResolveAPIKey(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "key_not_found", resp["error"])
	assert.Equal(t, "API key not found or inactive", resp["message"])
}

func TestListAPIKeys_NoKeyMaterial(t *testing.T) {
	clientID := uuid.New()
	now := time.Now().UTC()

	svc := &mockAPIKeyService{
		listFn: func(_ context.Context, _ uuid.UUID) ([]domain.APIKey, error) {
			return []domain.APIKey{
				{
					ID:        uuid.New(),
					ClientID:  clientID,
					KeyHash:   "somehash",
					KeyPrefix: "7f3a8b9c",
					Status:    domain.APIKeyStatusActive,
					CreatedAt: now,
				},
			}, nil
		},
	}

	h := newTestAPIKeyHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/v1/api-keys?client_id="+clientID.String(), nil)
	w := httptest.NewRecorder()

	h.ListAPIKeys(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	bodyStr := w.Body.String()
	assert.NotContains(t, bodyStr, "somehash", "key_hash must never appear in response")
	assert.NotContains(t, bodyStr, "key_hash", "key_hash field must not exist in response")
}
