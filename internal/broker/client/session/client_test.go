package session

import (
	"context"
	"encoding/json"
	"io"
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
	"github.com/bivas/agentkeeper/internal/broker/identity"
)

var _ identity.SessionClient = (*Client)(nil)

// --- T025: CreateSession tests ---

func TestCreateSession_HappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/sessions", r.URL.Path)

		var req map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", req["clientId"])
		assert.Equal(t, "test-secret", req["secret"])

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sessionId": "a1b2c3d4-0000-0000-0000-000000000001",
			"token":     "session-token-abc123",
			"expiresAt": "2026-04-15T13:00:00Z",
			"clientId":  "550e8400-e29b-41d4-a716-446655440000",
		})
	}))
	defer srv.Close()

	resp, err := newTestClient(srv.URL).CreateSession(
		context.Background(),
		"550e8400-e29b-41d4-a716-446655440000",
		"test-secret",
		0,
		"",
	)
	require.NoError(t, err)
	assert.Equal(t, "a1b2c3d4-0000-0000-0000-000000000001", resp.SessionID)
	assert.Equal(t, "session-token-abc123", resp.Token)
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", resp.ClientID)
	assert.False(t, resp.ExpiresAt.IsZero())
}

func TestCreateSession_WithRotatesFromSessionID(t *testing.T) {
	const rotatesFrom = "a1b2c3d4-e5f6-7890-abcd-ef1234567890"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, rotatesFrom, req["rotatesFromSessionId"])

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sessionId": "b2c3d4e5-0000-0000-0000-000000000002",
			"token":     "session-token-rotated",
			"expiresAt": "2026-04-15T13:00:00Z",
			"clientId":  "550e8400-e29b-41d4-a716-446655440000",
		})
	}))
	defer srv.Close()

	resp, err := newTestClient(srv.URL).CreateSession(
		context.Background(),
		"550e8400-e29b-41d4-a716-446655440000",
		"test-secret",
		0,
		rotatesFrom,
	)
	require.NoError(t, err)
	assert.Equal(t, "b2c3d4e5-0000-0000-0000-000000000002", resp.SessionID)
}

func TestCreateSession_WithoutRotatesFromSessionID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.NotContains(t, string(body), "rotatesFromSessionId")

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sessionId": "a1b2c3d4-0000-0000-0000-000000000001",
			"token":     "session-token-abc123",
			"expiresAt": "2026-04-15T13:00:00Z",
			"clientId":  "550e8400-e29b-41d4-a716-446655440000",
		})
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).CreateSession(
		context.Background(),
		"550e8400-e29b-41d4-a716-446655440000",
		"test-secret",
		0,
		"",
	)
	require.NoError(t, err)
}

func TestCreateSession_ServerUnavailable(t *testing.T) {
	_, err := newTestClient("http://127.0.0.1:1").CreateSession(
		context.Background(), "any-id", "any-secret", 0, "",
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestCreateSession_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).CreateSession(
		context.Background(), "any-id", "any-secret", 0, "",
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestCreateSession_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, 100*time.Millisecond, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := c.CreateSession(context.Background(), "any-id", "any-secret", 0, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

// --- T025: ResolveKey tests ---

func TestResolveKey_HappyPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/api-keys/resolve", r.URL.Path)

		var req map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "agk_7f3a8b9c1d2e4f5a", req["key"])

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_id":     "550e8400-e29b-41d4-a716-446655440000",
			"client_status": "active",
			"key_id":        "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
			"key_prefix":    "7f3a8b9c",
		})
	}))
	defer srv.Close()

	identity, err := newTestClient(srv.URL).ResolveKey(context.Background(), "agk_7f3a8b9c1d2e4f5a")
	require.NoError(t, err)
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", identity.ClientID)
	assert.Equal(t, "active", identity.ClientStatus)
	assert.Equal(t, "a1b2c3d4-e5f6-7890-abcd-ef1234567890", identity.KeyID)
	assert.Equal(t, "7f3a8b9c", identity.KeyPrefix)
}

func TestResolveKey_InvalidKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":   "key_not_found",
			"message": "API key not found or inactive",
		})
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).ResolveKey(context.Background(), "agk_invalid")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyRejected)
}

func TestResolveKey_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).ResolveKey(context.Background(), "agk_anything")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestResolveKey_ClientNotActive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).ResolveKey(context.Background(), "agk_inactive")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyRejected)
}

func TestResolveKey_ServerUnavailable(t *testing.T) {
	_, err := newTestClient("http://127.0.0.1:1").ResolveKey(context.Background(), "agk_anything")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

func TestResolveKey_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, 100*time.Millisecond, zap.NewNop(), noop.Tracer{}, metricNoop.Meter{})
	_, err := c.ResolveKey(context.Background(), "agk_anything")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionManagerUnavailable)
}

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
