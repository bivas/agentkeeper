package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

var loggerMu sync.Mutex

// swapResponseLogger safely replaces the package-level responseLogger for the
// duration of the test. It acquires loggerMu, sets the logger, and registers a
// Cleanup that restores the previous logger and releases the mutex.
func swapResponseLogger(t *testing.T, l *zap.Logger) {
	t.Helper()
	loggerMu.Lock()
	prev := responseLogger
	responseLogger = l
	t.Cleanup(func() {
		responseLogger = prev
		loggerMu.Unlock()
	})
}

// --- T080 / T169: DB error detection via ErrInfrastructure sentinel ---

func TestWriteServiceError_InfrastructureError_Returns503(t *testing.T) {
	infraErr := fmt.Errorf("persist client: %w: connection refused", domain.ErrInfrastructure)

	rr := httptest.NewRecorder()
	writeServiceError(rr, infraErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "service_unavailable", resp.Error)
	assert.Equal(t, "Service temporarily unavailable", resp.Message)
}

func TestWriteServiceError_WrappedInfrastructureError_Returns503(t *testing.T) {
	underlying := fmt.Errorf("%w: context deadline exceeded", domain.ErrInfrastructure)
	wrappedErr := fmt.Errorf("query client: %w", underlying)

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "service_unavailable", resp.Error)
}

func TestWriteServiceError_NestedInfrastructureError_Returns503(t *testing.T) {
	infraErr := fmt.Errorf("%w: i/o timeout", domain.ErrInfrastructure)
	wrappedErr := fmt.Errorf("check display name uniqueness: %w", fmt.Errorf("pool query: %w", infraErr))

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

// --- T084: writeJSON encoding error logging ---

func TestWriteJSON_EncodingError_Logged(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	swapResponseLogger(t, zap.New(core))

	rr := httptest.NewRecorder()
	writeJSON(rr, http.StatusOK, make(chan int))

	assert.Equal(t, http.StatusOK, rr.Code)

	require.Equal(t, 1, logs.Len(), "encoding error should be logged")
	entry := logs.All()[0]
	assert.Equal(t, zapcore.ErrorLevel, entry.Level)
	assert.Contains(t, entry.Message, "json encode")
}

// --- T103: Stable error messages for Conflict and ClientNotActive ---

func TestWriteServiceError_Conflict_StableMessage(t *testing.T) {
	wrappedErr := fmt.Errorf("%w: display name %q already exists", domain.ErrConflict, "test-client")

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusConflict, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "conflict", resp.Error)
	assert.Equal(t, "resource already exists", resp.Message)
	assert.NotContains(t, resp.Message, "display name")
	assert.NotContains(t, resp.Message, "test-client")
}

func TestWriteServiceError_ClientNotActive_StableMessage(t *testing.T) {
	wrappedErr := fmt.Errorf("grant path rule: %w", domain.ErrClientNotActive)

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "client_not_active", resp.Error)
	assert.Equal(t, "client is not active", resp.Message)
	assert.NotContains(t, resp.Message, "grant")
}

// --- T105: decodeJSON body size limit ---

// --- T147: writeServiceError logs errors on 503 and 500 paths ---

func TestWriteServiceError_DBError_LogsAtError(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	swapResponseLogger(t, zap.New(core))

	dbErr := fmt.Errorf("%w: connection refused", domain.ErrInfrastructure)
	rr := httptest.NewRecorder()
	writeServiceError(rr, dbErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Equal(t, 1, logs.Len(), "503 path should log at Error level")
	entry := logs.All()[0]
	assert.Equal(t, zapcore.ErrorLevel, entry.Level)
	assert.Equal(t, "infrastructure error", entry.Message)
}

func TestWriteServiceError_Fallback500_LogsAtError(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	swapResponseLogger(t, zap.New(core))

	rr := httptest.NewRecorder()
	writeServiceError(rr, fmt.Errorf("unexpected failure"))

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	require.Equal(t, 1, logs.Len(), "500 path should log at Error level")
	entry := logs.All()[0]
	assert.Equal(t, zapcore.ErrorLevel, entry.Level)
	assert.Equal(t, "unhandled service error", entry.Message)
}

func TestDecodeJSON_BodyOverLimit_ReturnsError(t *testing.T) {
	oversizedBody := strings.Repeat("x", 1<<20+1)
	body := `{"name":"` + oversizedBody + `"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	var v map[string]string
	err = decodeJSON(rr, req, &v)
	require.Error(t, err, "body >1MB should return an error")

	var maxBytesErr *http.MaxBytesError
	assert.True(t, errors.As(err, &maxBytesErr), "error should be *http.MaxBytesError")
}

func TestDecodeJSON_BodyUnderLimit_Succeeds(t *testing.T) {
	body := `{"name":"ok"}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(body))
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	var v map[string]string
	err = decodeJSON(rr, req, &v)
	require.NoError(t, err)
	assert.Equal(t, "ok", v["name"])
}

// --- T156: context.Canceled → 499, not 503 ---

func TestWriteServiceError_ContextCanceled_Returns499(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	swapResponseLogger(t, zap.New(core))

	rr := httptest.NewRecorder()
	writeServiceError(rr, fmt.Errorf("query: %w", context.Canceled))

	assert.Equal(t, 499, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "client_closed_request", resp.Error)

	require.Equal(t, 1, logs.Len(), "should log at Warn level")
	assert.Equal(t, zapcore.WarnLevel, logs.All()[0].Level)
}

func TestWriteServiceError_ContextDeadlineExceeded_WithSentinel_Still503(t *testing.T) {
	infraErr := fmt.Errorf("%w: %w", domain.ErrInfrastructure, context.DeadlineExceeded)
	rr := httptest.NewRecorder()
	writeServiceError(rr, fmt.Errorf("query: %w", infraErr))

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

// --- T091/T169: isDBError sentinel recognition ---

func TestIsDBError_InfrastructureSentinel(t *testing.T) {
	err := fmt.Errorf("%w: underlying", domain.ErrInfrastructure)
	assert.True(t, isDBError(err), "ErrInfrastructure sentinel should be classified as DB error")
}

func TestIsDBError_WrappedInfrastructureSentinel(t *testing.T) {
	inner := fmt.Errorf("%w: connection_failure", domain.ErrInfrastructure)
	wrapped := fmt.Errorf("repo: %w", fmt.Errorf("query: %w", inner))
	assert.True(t, isDBError(wrapped), "deeply wrapped ErrInfrastructure should still be detected")
}

func TestIsDBError_NonInfrastructure_NotDBError(t *testing.T) {
	assert.False(t, isDBError(fmt.Errorf("some application error")))
}

func TestIsDBError_ContextCanceled_NotDBError(t *testing.T) {
	assert.False(t, isDBError(context.Canceled), "context.Canceled should not be classified as a DB error")
}

func TestIsDBError_ContextCanceled_Wrapped_NotDBError(t *testing.T) {
	wrapped := fmt.Errorf("query rows: %w", context.Canceled)
	assert.False(t, isDBError(wrapped), "wrapped context.Canceled should not be classified as a DB error")
}

func TestIsDBError_ContextDeadlineExceeded_Without_Sentinel_NotDBError(t *testing.T) {
	assert.False(t, isDBError(context.DeadlineExceeded),
		"bare context.DeadlineExceeded without ErrInfrastructure sentinel is not a DB error at transport layer")
}

func TestIsDBError_DomainErrors_NotDBError(t *testing.T) {
	assert.False(t, isDBError(domain.ErrNotFound))
	assert.False(t, isDBError(domain.ErrConflict))
	assert.False(t, isDBError(domain.ErrClientNotActive))
}
