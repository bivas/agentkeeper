package sessions

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func testDownstreamCfg(baseURL string) DownstreamClientConfig {
	return NewDownstreamClientConfig(
		baseURL,
		5*time.Second,
		zap.NewNop(),
		traceNoop.Tracer{},
		metricNoop.Meter{},
		identity.DownstreamHeaders{NameHeader: "X-Operator-Name", EmailHeader: "X-Operator-Email"},
	)
}

func TestNewDownstreamClientConfig(t *testing.T) {
	cfg := NewDownstreamClientConfig("http://example", time.Second, zap.NewNop(), traceNoop.Tracer{}, metricNoop.Meter{}, identity.DownstreamHeaders{NameHeader: "a", EmailHeader: "b"})
	assert.Equal(t, "http://example", cfg.BaseURL)
	assert.Equal(t, time.Second, cfg.Timeout)
}

func TestSessionListerClient_List_Success(t *testing.T) {
	const start = "2026-06-01T00:00:00Z"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/sessions", r.URL.Path)
		assert.Equal(t, start, r.URL.Query().Get("start"))
		assert.Equal(t, "active", r.URL.Query().Get("status"))
		assert.Equal(t, "req-1", r.Header.Get("X-Request-Id"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sessions": []map[string]string{
				{"sessionId": "s1", "clientId": "c1", "status": "active", "createdAt": start, "expiresAt": start, "lastActivityAt": start},
			},
			"nextCursor": "page-2",
		})
	}))
	t.Cleanup(srv.Close)

	page, err := NewSessionListerClient(testDownstreamCfg(srv.URL)).List(context.Background(), ListParams{
		Start: start, End: start, Status: []string{"active"}, Limit: 10, RequestID: "req-1",
	})
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	assert.Equal(t, "s1", page.Sessions[0].SessionID)
	assert.Equal(t, "page-2", page.NextCursor)
}

func TestSessionListerClient_List_Downstream4xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"validation_failed","message":"bad request","details":[{"field":"start","message":"invalid"}]}`)
	}))
	t.Cleanup(srv.Close)

	_, err := NewSessionListerClient(testDownstreamCfg(srv.URL)).List(context.Background(), ListParams{Start: "x", End: "y"})
	require.Error(t, err)
	var de *DownstreamError
	require.ErrorAs(t, err, &de)
	assert.Equal(t, http.StatusBadRequest, de.StatusCode)
	assert.Equal(t, "validation_failed", de.Code)
	require.Len(t, de.Details, 1)
}

func TestSessionListerClient_List_Downstream5xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	_, err := NewSessionListerClient(testDownstreamCfg(srv.URL)).List(context.Background(), ListParams{Start: "x", End: "y"})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDownstreamTransport)
}

func TestSessionListerClient_List_Unavailable(t *testing.T) {
	client := NewSessionListerClient(testDownstreamCfg("http://127.0.0.1:1"))
	_, err := client.List(context.Background(), ListParams{Start: "x", End: "y"})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDownstreamTransport)
}

func TestClientNamerClient_Names_EmptyInput(t *testing.T) {
	names, err := NewClientNamerClient(testDownstreamCfg("http://unused")).Names(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, names)
}

func TestClientNamerClient_Names_ResolvesDisplayNames(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/clients", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clients": []map[string]string{{"id": id.String(), "displayName": "billing-service"}},
		})
	}))
	t.Cleanup(srv.Close)

	names, err := NewClientNamerClient(testDownstreamCfg(srv.URL)).Names(context.Background(), []uuid.UUID{id})
	require.NoError(t, err)
	assert.Equal(t, "billing-service", names[id])
}

func TestClientNamerClient_Names_PartialResolution(t *testing.T) {
	found := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	missing := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clients": []map[string]string{{"id": found.String(), "displayName": "known"}},
		})
	}))
	t.Cleanup(srv.Close)

	names, err := NewClientNamerClient(testDownstreamCfg(srv.URL)).Names(context.Background(), []uuid.UUID{found, missing})
	require.NoError(t, err)
	assert.Equal(t, "known", names[found])
	assert.NotContains(t, names, missing)
}

func TestClientNamerClient_Names_UpstreamFailure(t *testing.T) {
	id := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	_, err := NewClientNamerClient(testDownstreamCfg(srv.URL)).Names(context.Background(), []uuid.UUID{id})
	require.Error(t, err)
}

func TestSessionRevokerClient_Revoke_Success(t *testing.T) {
	sessionID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/v1/sessions/"+sessionID.String(), r.URL.Path)
		assert.Equal(t, "corr-1", r.Header.Get("X-Request-Id"))
		assert.Equal(t, "Ops", r.Header.Get("X-Operator-Name"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"sessionId": sessionID.String(), "status": "revoked", "idempotent": true})
	}))
	t.Cleanup(srv.Close)

	outcome, err := NewSessionRevokerClient(testDownstreamCfg(srv.URL)).Revoke(
		context.Background(),
		sessionID,
		operator.Identity{Name: "Ops", Email: "ops@example.com"},
		"corr-1",
	)
	require.NoError(t, err)
	assert.Equal(t, RevokeResultSuccess, outcome.Outcome)
	assert.True(t, outcome.Idempotent)
	assert.Equal(t, "revoked", outcome.Status)
}

func TestSessionRevokerClient_Revoke_NotFound(t *testing.T) {
	sessionID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":"not_found","message":"missing"}`)
	}))
	t.Cleanup(srv.Close)

	outcome, err := NewSessionRevokerClient(testDownstreamCfg(srv.URL)).Revoke(context.Background(), sessionID, operator.Identity{}, "")
	require.NoError(t, err)
	assert.Equal(t, RevokeResultNotFound, outcome.Outcome)
}

func TestSessionRevokerClient_Revoke_Upstream5xx(t *testing.T) {
	sessionID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":"upstream_error","message":"down"}`)
	}))
	t.Cleanup(srv.Close)

	outcome, err := NewSessionRevokerClient(testDownstreamCfg(srv.URL)).Revoke(context.Background(), sessionID, operator.Identity{}, "")
	require.NoError(t, err)
	assert.Equal(t, RevokeResultUpstreamError, outcome.Outcome)
	assert.Equal(t, http.StatusBadGateway, outcome.DownstreamStatus)
}

func TestSessionRevokerClient_Revoke_Client4xx(t *testing.T) {
	sessionID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"conflict","message":"busy"}`)
	}))
	t.Cleanup(srv.Close)

	_, err := NewSessionRevokerClient(testDownstreamCfg(srv.URL)).Revoke(context.Background(), sessionID, operator.Identity{}, "")
	require.Error(t, err)
	var de *DownstreamError
	require.ErrorAs(t, err, &de)
	assert.Equal(t, http.StatusConflict, de.StatusCode)
}

func TestSessionRevokerClient_Revoke_InvalidJSON(t *testing.T) {
	sessionID := uuid.New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{not-json`)
	}))
	t.Cleanup(srv.Close)

	_, err := NewSessionRevokerClient(testDownstreamCfg(srv.URL)).Revoke(context.Background(), sessionID, operator.Identity{}, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDownstreamTransport)
}
