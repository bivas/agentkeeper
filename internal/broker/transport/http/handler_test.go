package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

// --- Mock BrokerService ---

type mockBrokerService struct {
	accessResp *domain.AccessResponse
	accessErr  error
	lastReq    domain.AccessRequest
}

func (m *mockBrokerService) Access(_ context.Context, req domain.AccessRequest) (*domain.AccessResponse, error) {
	m.lastReq = req
	return m.accessResp, m.accessErr
}

func (m *mockBrokerService) Health(_ context.Context) domain.HealthReport {
	return domain.HealthReport{Healthy: true}
}

func newTestRouter(svc domain.BrokerService) http.Handler {
	return NewRouter(svc, zap.NewNop())
}

func doAccess(handler http.Handler, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/secrets/access", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func doAccessRaw(handler http.Handler, authHeader, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/secrets/access", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestHandler_ValidRequest_200(t *testing.T) {
	svc := &mockBrokerService{
		accessResp: &domain.AccessResponse{
			Value:         []byte("s3cret"),
			CorrelationID: "corr-001",
			AccessedAt:    mustParseTime("2026-04-14T12:00:00Z"),
		},
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"payments/db-password"}`)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp successResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, "czNjcmV0", resp.Value) // base64("s3cret")
	assert.Equal(t, "corr-001", resp.CorrelationID)
	assert.NotEmpty(t, resp.AccessedAt)
	assert.NotEmpty(t, w.Header().Get("X-Correlation-Id"))
}

func TestHandler_MissingAuthHeader_401(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthentication, errors.New("session token must not be empty")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "", `{"path":"payments/db-password"}`)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var resp errorResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, "authentication_failed", resp.Error)
}

func TestHandler_MalformedAuthHeader_401(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthentication, errors.New("session token must not be empty")),
	}
	handler := newTestRouter(svc)
	w := doAccessRaw(handler, "Basic abc123", `{"path":"payments/db-password"}`)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestHandler_MissingBody_400(t *testing.T) {
	svc := &mockBrokerService{}
	handler := newTestRouter(svc)

	req := httptest.NewRequest(http.MethodPost, "/v1/secrets/access", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestHandler_EmptyPath_400(t *testing.T) {
	svc := &mockBrokerService{}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":""}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp errorResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "path", resp.Details[0].Field)
}

func TestHandler_AuthenticationError_401(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthentication, errors.New("invalid")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "bad-token", `{"path":"payments/db-password"}`)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var resp errorResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, "authentication_failed", resp.Error)
}

func TestHandler_AuthorizationError_403(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthorization, errors.New("denied")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"admin/master-key"}`)

	assert.Equal(t, http.StatusForbidden, w.Code)

	var resp errorResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, "authorization_denied", resp.Error)
}

func TestHandler_NotFoundError_404(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryNotFound, errors.New("not found")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"missing/secret"}`)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestHandler_SizeExceededError_413(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategorySizeExceeded, errors.New("too big")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"huge/secret"}`)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
}

func TestHandler_InternalError_500(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryInternal, errors.New("provider broke")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"broken/secret"}`)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestHandler_DependencyError_503(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryDependencyUnavail, errors.New("down")),
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"payments/db-password"}`)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

func TestHandler_CorrelationIDInResponseHeader(t *testing.T) {
	svc := &mockBrokerService{
		accessResp: &domain.AccessResponse{
			Value:         []byte("s3cret"),
			CorrelationID: "corr-001",
			AccessedAt:    mustParseTime("2026-04-14T12:00:00Z"),
		},
	}
	handler := newTestRouter(svc)
	w := doAccess(handler, "valid-token", `{"path":"payments/db-password"}`)

	corrID := w.Header().Get("X-Correlation-Id")
	assert.NotEmpty(t, corrID, "X-Correlation-Id header must be present")

	var resp successResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.NotEmpty(t, resp.CorrelationID)
}

func TestHandler_ClientProvidedRequestID_Propagated(t *testing.T) {
	svc := &mockBrokerService{
		accessResp: &domain.AccessResponse{
			Value:         []byte("s3cret"),
			CorrelationID: "corr-001",
			AccessedAt:    mustParseTime("2026-04-14T12:00:00Z"),
		},
	}
	handler := newTestRouter(svc)

	req := httptest.NewRequest(http.MethodPost, "/v1/secrets/access", bytes.NewBufferString(`{"path":"payments/db-password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	req.Header.Set("X-Request-Id", "client-provided-id")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.Equal(t, "client-provided-id", w.Header().Get("X-Correlation-Id"))
}

// --- Helpers ---

func mustParseTime(s string) time.Time {
	t0, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t0
}
