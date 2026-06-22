package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/audit"

	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
)

// --- T040: Health handler tests ---

func TestHandleHealth_Healthy_Returns200(t *testing.T) {
	mock := &mockAuditor{
		healthFunc: func() audit.HealthStatus {
			return audit.HealthStatus{
				Healthy:       true,
				WriterReady:   true,
				CurrentFile:   "audit-20260412-0001.jsonl",
				FileSizeBytes: 524288,
			}
		},
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	require.NoError(t, err)
	rec := httptest.NewRecorder()

	handler.HandleHealth(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "healthy", resp["status"])
	assert.Equal(t, true, resp["writerReady"])
	assert.Equal(t, "audit-20260412-0001.jsonl", resp["currentFile"])
	assert.Equal(t, float64(524288), resp["fileSizeBytes"])
}

func TestHandleHealth_Unhealthy_Returns503(t *testing.T) {
	mock := &mockAuditor{
		healthFunc: func() audit.HealthStatus {
			return audit.HealthStatus{
				Healthy:       false,
				WriterReady:   false,
				CurrentFile:   "audit-20260412-0003.jsonl",
				FileSizeBytes: 1073741824,
			}
		},
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	require.NoError(t, err)
	rec := httptest.NewRecorder()

	handler.HandleHealth(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "unhealthy", resp["status"])
	assert.Equal(t, false, resp["writerReady"])
}
