package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestWriteServiceError_DeadlineExceeded(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, context.DeadlineExceeded)

	assert.Equal(t, http.StatusGatewayTimeout, rr.Code)

	body := rr.Body.String()
	assert.Contains(t, body, "gateway_timeout")
}

func TestWriteServiceError_WrappedDeadlineExceeded(t *testing.T) {
	wrapped := fmt.Errorf("db query: %w", context.DeadlineExceeded)
	rr := httptest.NewRecorder()
	writeServiceError(rr, wrapped)

	assert.Equal(t, http.StatusGatewayTimeout, rr.Code)

	body := rr.Body.String()
	assert.Contains(t, body, "gateway_timeout")
}

func TestWriteServiceError_ValidationError(t *testing.T) {
	err := domain.NewValidationError(domain.FieldError{Field: "name", Message: "required"})
	rr := httptest.NewRecorder()
	writeServiceError(rr, err)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	body := rr.Body.String()
	assert.Contains(t, body, "validation_failed")
}

func TestWriteServiceError_Unauthorized(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrUnauthorized)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWriteServiceError_NotFound(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrNotFound)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestWriteServiceError_SessionExpired(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrSessionExpired)

	assert.Equal(t, http.StatusGone, rr.Code)
}

func TestWriteServiceError_SessionRevoked(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrSessionRevoked)

	assert.Equal(t, http.StatusGone, rr.Code)
}

func TestWriteServiceError_ClientNotActive(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrClientNotActive)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestWriteServiceError_Conflict(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrConflict)

	assert.Equal(t, http.StatusConflict, rr.Code)
}

func TestWriteServiceError_ContextCanceled(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, context.Canceled)

	assert.Equal(t, 499, rr.Code)
}

func TestWriteServiceError_Infrastructure(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, domain.ErrInfrastructure)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

func TestWriteServiceError_Unknown(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, errors.New("unexpected"))

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestWriteJSON(t *testing.T) {
	rr := httptest.NewRecorder()
	writeJSON(rr, http.StatusOK, map[string]string{"key": "value"})

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))

	body := rr.Body.String()
	assert.Contains(t, body, `"key":"value"`)
}

func TestDecodeJSON_InvalidBody(t *testing.T) {
	body := strings.NewReader("{invalid")
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/", body)
	require.NoError(t, err)
	var v map[string]string
	err = decodeJSON(httptest.NewRecorder(), req, &v)
	assert.Error(t, err)
}
