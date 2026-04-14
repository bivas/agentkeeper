package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

func newTestClient(url string) *Client {
	return NewClient(url, 5*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
}

func TestCheckAuthorization_Allowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/authorize", r.URL.Path)

		var req map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "client-123", req["clientId"])
		assert.Equal(t, "payments/db-password", req["path"])

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"allowed":  true,
			"clientId": "client-123",
			"path":     "payments/db-password",
		})
	}))
	defer srv.Close()

	result, err := newTestClient(srv.URL).CheckAuthorization(context.Background(), "client-123", "payments/db-password")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
}

func TestCheckAuthorization_Denied_NoRule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"allowed":  false,
			"clientId": "client-123",
			"path":     "admin/master-key",
			"reason":   "no matching path rule",
		})
	}))
	defer srv.Close()

	result, err := newTestClient(srv.URL).CheckAuthorization(context.Background(), "client-123", "admin/master-key")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, "no matching path rule", result.Reason)
}

func TestCheckAuthorization_Denied_InactiveClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"allowed":  false,
			"clientId": "client-123",
			"path":     "payments/db-password",
			"reason":   "client is not active",
		})
	}))
	defer srv.Close()

	result, err := newTestClient(srv.URL).CheckAuthorization(context.Background(), "client-123", "payments/db-password")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Contains(t, result.Reason, "not active")
}

func TestCheckAuthorization_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).CheckAuthorization(context.Background(), "client-123", "payments/db-password")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientAdminUnavailable)
}

func TestCheckAuthorization_ConnectionRefused(t *testing.T) {
	_, err := newTestClient("http://127.0.0.1:1").CheckAuthorization(context.Background(), "client-123", "payments/db-password")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientAdminUnavailable)
}

func TestCheckAuthorization_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, 100*time.Millisecond, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := c.CheckAuthorization(context.Background(), "client-123", "payments/db-password")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientAdminUnavailable)
}

func TestCheckAuthorization_MalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{not valid json`))
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).CheckAuthorization(context.Background(), "client-123", "payments/db-password")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientAdminUnavailable)
}
