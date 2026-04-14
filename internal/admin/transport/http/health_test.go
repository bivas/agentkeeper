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
	"go.uber.org/zap"
)

type mockDBPinger struct {
	err error
}

func (m *mockDBPinger) Ping(_ context.Context) error {
	return m.err
}

func newHealthTestHandler(pinger DBPinger) *Handler {
	return NewHandler(nil, nil, nil, pinger, zap.NewNop())
}

func TestHealthHandler_Healthy(t *testing.T) {
	h := newHealthTestHandler(&mockDBPinger{err: nil})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()

	h.HandleHealth(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "healthy", resp["status"])
	assert.Equal(t, "connected", resp["database"])
}

func TestHealthHandler_Unhealthy(t *testing.T) {
	h := newHealthTestHandler(&mockDBPinger{err: errors.New("connection refused")})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()

	h.HandleHealth(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "unhealthy", resp["status"])
	assert.Equal(t, "unreachable", resp["database"])
	assert.Equal(t, "database connectivity check failed", resp["reason"])
}

// T099: Health response must not contain IPs, ports, or driver details.
func TestHealthHandler_Unhealthy_NoInternalDetails(t *testing.T) {
	detailedErrors := []error{
		errors.New("dial tcp 10.0.0.5:5432: connect: connection refused"),
		errors.New("failed to connect to `host=db.internal.svc port=5432 user=admin database=agentkeeper`: server error"),
		errors.New("pgx v5 driver: timeout expired while waiting for connection"),
	}

	for _, dbErr := range detailedErrors {
		h := newHealthTestHandler(&mockDBPinger{err: dbErr})
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rr := httptest.NewRecorder()

		h.HandleHealth(rr, req)

		body := rr.Body.String()
		assert.NotContains(t, body, "10.0.0.5", "IP must not leak")
		assert.NotContains(t, body, "5432", "port must not leak")
		assert.NotContains(t, body, "pgx", "driver details must not leak")
		assert.NotContains(t, body, "db.internal.svc", "hostname must not leak")
		assert.Contains(t, body, "database connectivity check failed")
	}
}
