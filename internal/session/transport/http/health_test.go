package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockDBPinger struct {
	err error
}

func (m *mockDBPinger) Ping(_ context.Context) error {
	return m.err
}

func TestHealthHandler_Healthy(t *testing.T) {
	h := NewHealthHandler(&mockDBPinger{err: nil}, false)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "healthy", resp["status"])
	assert.Equal(t, "connected", resp["database"])
}

func TestHealthHandler_Healthy_WithCache(t *testing.T) {
	h := NewHealthHandler(&mockDBPinger{err: nil}, true)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "healthy", resp["status"])
	assert.Equal(t, "connected", resp["database"])
	assert.Equal(t, "enabled", resp["cache"])
}

func TestHealthHandler_Unhealthy(t *testing.T) {
	h := NewHealthHandler(&mockDBPinger{err: errors.New("connection refused")}, false)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	h.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "unhealthy", resp["status"])
	assert.Equal(t, "unreachable", resp["database"])
	assert.Equal(t, "database connectivity check failed", resp["reason"])
}

func TestHealthHandler_Unhealthy_NoInternalDetails(t *testing.T) {
	detailedErrors := []error{
		errors.New("dial tcp 10.0.0.5:5432: connect: connection refused"),
		errors.New("failed to connect to `host=db.internal.svc port=5432 user=admin database=agentkeeper`: server error"),
		errors.New("pgx v5 driver: timeout expired while waiting for connection"),
	}

	for _, dbErr := range detailedErrors {
		h := NewHealthHandler(&mockDBPinger{err: dbErr}, false)
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
		require.NoError(t, err)
		rr := httptest.NewRecorder()

		h.ServeHTTP(rr, req)

		body := rr.Body.String()
		assert.NotContains(t, body, "10.0.0.5", "IP must not leak")
		assert.NotContains(t, body, "5432", "port must not leak")
		assert.NotContains(t, body, "pgx", "driver details must not leak")
		assert.NotContains(t, body, "db.internal.svc", "hostname must not leak")
		assert.Contains(t, body, "database connectivity check failed")
	}
}
