package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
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
