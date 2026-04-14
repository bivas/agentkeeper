package session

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

func TestValidate_ValidSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/sessions/validate", r.URL.Path)

		var req map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "valid-token", req["token"])

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"valid":    true,
			"clientId": "client-123",
		})
	}))
	defer srv.Close()

	info, err := newTestClient(srv.URL).Validate(context.Background(), "valid-token")
	require.NoError(t, err)
	assert.True(t, info.Valid)
	assert.Equal(t, "client-123", info.ClientID)
}

func TestValidate_InvalidSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"valid":  false,
			"reason": "session not found",
		})
	}))
	defer srv.Close()

	info, err := newTestClient(srv.URL).Validate(context.Background(), "bad-token")
	require.NoError(t, err)
	assert.False(t, info.Valid)
	assert.Equal(t, "session not found", info.Reason)
}

func TestValidate_ExpiredSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"valid":  false,
			"reason": "session expired",
		})
	}))
	defer srv.Close()

	info, err := newTestClient(srv.URL).Validate(context.Background(), "expired-token")
	require.NoError(t, err)
	assert.False(t, info.Valid)
	assert.Equal(t, "session expired", info.Reason)
}

func TestValidate_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).Validate(context.Background(), "any-token")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestValidate_ConnectionRefused(t *testing.T) {
	_, err := newTestClient("http://127.0.0.1:1").Validate(context.Background(), "any-token")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestValidate_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, 100*time.Millisecond, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := c.Validate(context.Background(), "any-token")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestValidate_MalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{invalid json`))
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).Validate(context.Background(), "any-token")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}
