package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// --- T080: DB error detection in writeServiceError ---

func TestWriteServiceError_PgxConnectionError_Returns503(t *testing.T) {
	connErr := &net.OpError{
		Op:  "dial",
		Net: "tcp",
		Addr: &net.TCPAddr{
			IP:   net.IPv4(127, 0, 0, 1),
			Port: 5432,
		},
		Err: fmt.Errorf("connection refused"),
	}
	wrappedErr := fmt.Errorf("persist client: %w", connErr)

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "service_unavailable", resp.Error)
	assert.Equal(t, "Service temporarily unavailable", resp.Message)
}

func TestWriteServiceError_ContextDeadlineExceeded_Returns503(t *testing.T) {
	wrappedErr := fmt.Errorf("query client: %w", context.DeadlineExceeded)

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "service_unavailable", resp.Error)
}

func TestWriteServiceError_NestedNetError_Returns503(t *testing.T) {
	netErr := &net.OpError{
		Op:  "read",
		Net: "tcp",
		Addr: &net.TCPAddr{
			IP:   net.IPv4(10, 0, 0, 1),
			Port: 5432,
		},
		Err: fmt.Errorf("i/o timeout"),
	}
	wrappedErr := fmt.Errorf("check display name uniqueness: %w", fmt.Errorf("pool query: %w", netErr))

	rr := httptest.NewRecorder()
	writeServiceError(rr, wrappedErr)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

// --- T084: writeJSON encoding error logging ---

func TestWriteJSON_EncodingError_Logged(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	prev := responseLogger
	responseLogger = zap.New(core)
	defer func() { responseLogger = prev }()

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
	prev := responseLogger
	responseLogger = zap.New(core)
	defer func() { responseLogger = prev }()

	dbErr := &net.OpError{
		Op:  "dial",
		Net: "tcp",
		Err: fmt.Errorf("connection refused"),
	}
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
	prev := responseLogger
	responseLogger = zap.New(core)
	defer func() { responseLogger = prev }()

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
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	rr := httptest.NewRecorder()

	var v map[string]string
	err := decodeJSON(rr, req, &v)
	require.Error(t, err, "body >1MB should return an error")

	var maxBytesErr *http.MaxBytesError
	assert.True(t, errors.As(err, &maxBytesErr), "error should be *http.MaxBytesError")
}

func TestDecodeJSON_BodyUnderLimit_Succeeds(t *testing.T) {
	body := `{"name":"ok"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	rr := httptest.NewRecorder()

	var v map[string]string
	err := decodeJSON(rr, req, &v)
	require.NoError(t, err)
	assert.Equal(t, "ok", v["name"])
}

// --- T156: context.Canceled → 499, not 503 ---

func TestWriteServiceError_ContextCanceled_Returns499(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	prev := responseLogger
	responseLogger = zap.New(core)
	defer func() { responseLogger = prev }()

	rr := httptest.NewRecorder()
	writeServiceError(rr, fmt.Errorf("query: %w", context.Canceled))

	assert.Equal(t, 499, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "client_closed_request", resp.Error)

	require.Equal(t, 1, logs.Len(), "should log at Warn level")
	assert.Equal(t, zapcore.WarnLevel, logs.All()[0].Level)
}

func TestWriteServiceError_ContextDeadlineExceeded_Still503(t *testing.T) {
	rr := httptest.NewRecorder()
	writeServiceError(rr, fmt.Errorf("query: %w", context.DeadlineExceeded))

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

// --- T091: isDBError pgconn recognition ---

// T111: Class 23 (integrity constraint) errors are domain errors, not DB infra errors.
func TestIsDBError_PgError_UniqueViolation_NotDBError(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "23505",
		Message:  "unique_violation",
	}
	assert.False(t, isDBError(pgErr), "SQLSTATE 23505 is a constraint violation, not a DB error")
}

func TestIsDBError_PgError_ForeignKeyViolation_NotDBError(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "23503",
		Message:  "foreign_key_violation",
	}
	assert.False(t, isDBError(pgErr), "SQLSTATE 23503 is a constraint violation, not a DB error")
}

func TestIsDBError_PgError_ForeignKeyViolation_Wrapped_NotDBError(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "23503",
		Message:  "foreign_key_violation",
	}
	wrapped := fmt.Errorf("assign role: %w", pgErr)
	assert.False(t, isDBError(wrapped), "wrapped SQLSTATE 23503 is a constraint violation, not a DB error")
}

func TestIsDBError_PgError_NonClass23_IsDBError(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "42P01",
		Message:  "undefined_table",
	}
	assert.True(t, isDBError(pgErr), "SQLSTATE 42P01 is an infrastructure error")
}

func TestIsDBError_PgError_Wrapped(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "40001",
		Message:  "serialization_failure",
	}
	wrapped := fmt.Errorf("persist client: %w", pgErr)
	assert.True(t, isDBError(wrapped))
}

func TestIsDBError_ConnectError(t *testing.T) {
	connErr := &pgconn.ConnectError{
		Config: &pgconn.Config{Host: "localhost", User: "test", Database: "testdb"},
	}
	assert.True(t, isDBError(connErr))
}

func TestIsDBError_ConnectError_Wrapped(t *testing.T) {
	connErr := &pgconn.ConnectError{
		Config: &pgconn.Config{Host: "localhost", User: "test", Database: "testdb"},
	}
	wrapped := fmt.Errorf("create pool: %w", connErr)
	assert.True(t, isDBError(wrapped))
}

func TestIsDBError_ContextCanceled_NotDBError(t *testing.T) {
	assert.False(t, isDBError(context.Canceled), "context.Canceled should not be classified as a DB error")
}

func TestIsDBError_ContextCanceled_Wrapped_NotDBError(t *testing.T) {
	wrapped := fmt.Errorf("query rows: %w", context.Canceled)
	assert.False(t, isDBError(wrapped), "wrapped context.Canceled should not be classified as a DB error")
}

func TestIsDBError_ContextDeadlineExceeded(t *testing.T) {
	assert.True(t, isDBError(context.DeadlineExceeded))
}

func TestIsDBError_NetOpError(t *testing.T) {
	opErr := &net.OpError{
		Op:  "dial",
		Net: "tcp",
		Err: fmt.Errorf("connection refused"),
	}
	assert.True(t, isDBError(opErr))
}

func TestIsDBError_NonDBError(t *testing.T) {
	assert.False(t, isDBError(fmt.Errorf("some application error")))
}

func TestIsDBError_DoubleWrappedPgError(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "08006",
		Message:  "connection_failure",
	}
	wrapped := fmt.Errorf("repo: %w", fmt.Errorf("query: %w", pgErr))
	assert.True(t, isDBError(wrapped))
}
