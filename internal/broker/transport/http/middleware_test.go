package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestCorrelationID_Generated_WhenNoHeader(t *testing.T) {
	var ctxCorrelationID string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxCorrelationID = CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	handler := CorrelationID(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.NotEmpty(t, ctxCorrelationID, "should generate a correlation ID")
	assert.NotEmpty(t, w.Header().Get("X-Correlation-Id"))
	assert.Equal(t, ctxCorrelationID, w.Header().Get("X-Correlation-Id"))
}

func TestCorrelationID_ClientProvided_Propagated(t *testing.T) {
	var ctxCorrelationID string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxCorrelationID = CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	handler := CorrelationID(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-Id", "client-123")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.Equal(t, "client-123", ctxCorrelationID)
	assert.Equal(t, "client-123", w.Header().Get("X-Correlation-Id"))
}

func TestCorrelationID_InvalidRequestID_Replaced(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := CorrelationID(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-Id", "has\x00null")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	corrID := w.Header().Get("X-Correlation-Id")
	assert.NotEmpty(t, corrID)
	assert.NotEqual(t, "has\x00null", corrID, "invalid request ID should be replaced")
}

func TestRequestLogger_LogsRequest(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := RequestLogger(logger)(inner)

	req := httptest.NewRequest(http.MethodPost, "/v1/secrets/access", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestPanicRecovery_Returns500(t *testing.T) {
	logger := zap.NewNop()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("something went wrong")
	})

	handler := PanicRecovery(logger)(inner)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(ContextWithCorrelationID(req.Context(), "panic-corr"))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
