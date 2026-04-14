package registry

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestClientRegistryClient_ActiveClient(t *testing.T) {
	clientID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/clients/"+clientID.String(), r.URL.Path)
		assert.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id":          clientID.String(),
			"status":      "active",
			"displayName": "test-client",
			"roles": []map[string]any{
				{"id": uuid.New().String(), "name": "reader"},
				{"id": uuid.New().String(), "name": "writer"},
			},
		}); err != nil {
			t.Errorf("failed to encode response: %v", err)
			return
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	rc, err := client.GetClient(context.Background(), clientID)

	require.NoError(t, err)
	assert.Equal(t, clientID, rc.ID)
	assert.Equal(t, "active", rc.Status)
	assert.ElementsMatch(t, []string{"reader", "writer"}, rc.Roles)
}

func TestClientRegistryClient_SuspendedClient(t *testing.T) {
	clientID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id":     clientID.String(),
			"status": "suspended",
		}); err != nil {
			t.Errorf("failed to encode response: %v", err)
			return
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := client.GetClient(context.Background(), clientID)

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)
}

func TestClientRegistryClient_DeletedClient(t *testing.T) {
	clientID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id":     clientID.String(),
			"status": "deleted",
		}); err != nil {
			t.Errorf("failed to encode response: %v", err)
			return
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := client.GetClient(context.Background(), clientID)

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)
}

func TestClientRegistryClient_NetworkFailure(t *testing.T) {
	client := NewClient("http://127.0.0.1:1", 1*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := client.GetClient(context.Background(), uuid.New())

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
}

func TestClientRegistryClient_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := client.GetClient(context.Background(), uuid.New())

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
}

func TestClientRegistryClient_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		if err := json.NewEncoder(w).Encode(map[string]any{
			"error":   "not_found",
			"message": "Client not found",
		}); err != nil {
			t.Errorf("failed to encode response: %v", err)
			return
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := client.GetClient(context.Background(), uuid.New())

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}
