package openbao

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	api "github.com/openbao/openbao/api/v2"

	"github.com/bivas/agentkeeper/pkg/secret"
)

func newTestClient(t *testing.T, handler http.Handler) *api.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	cfg := api.DefaultConfig()
	cfg.Address = ts.URL
	cfg.MaxRetries = 0
	client, err := api.NewClient(cfg)
	require.NoError(t, err)
	client.SetToken("test-token")
	return client
}

func newTestProvider(t *testing.T, client *api.Client, kvVersion int, pathPrefix string) *Provider {
	t.Helper()
	return &Provider{
		client:        client,
		kvVersion:     kvVersion,
		mountPath:     "secret",
		pathPrefix:    pathPrefix,
		logger:        zap.NewNop(),
		otel:          newOTelInstrumentation(nil, nil),
		healthTimeout: defaultHealthCheckTimeout,
	}
}

func kvv2ResponseJSON(data map[string]interface{}) []byte {
	resp := map[string]interface{}{
		"request_id": "test-req-id",
		"data": map[string]interface{}{
			"data": data,
			"metadata": map[string]interface{}{
				"created_time":  "2026-01-01T00:00:00Z",
				"version":       1,
				"destroyed":     false,
				"deletion_time": "",
			},
		},
	}
	b, _ := json.Marshal(resp) //nolint:errcheck // test helper
	return b
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	_ = json.NewEncoder(w).Encode(v)
}

func writeErrorResponse(w http.ResponseWriter, code int, errs ...string) {
	w.WriteHeader(code)
	writeJSON(w, map[string]interface{}{"errors": errs})
}

// --- T017: Provider.Get Tests ---

func TestGet_KVv2_HappyPath(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/data/db/password" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(kvv2ResponseJSON(map[string]interface{}{
				"password": "super-secret-value",
				"username": "admin",
			}))
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	sv, err := p.Get(context.Background(), "db/password")
	require.NoError(t, err)

	var data map[string]interface{}
	require.NoError(t, json.Unmarshal(sv.Data, &data))
	assert.Equal(t, "super-secret-value", data["password"])
	assert.Equal(t, "admin", data["username"])
	assert.Equal(t, "openbao", sv.Metadata["provider"])
}

func TestGet_KVv2_WithPrefix(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/data/myapp/db/password" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(kvv2ResponseJSON(map[string]interface{}{
				"password": "prefixed-secret",
			}))
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "myapp")

	sv, err := p.Get(context.Background(), "db/password")
	require.NoError(t, err)

	var data map[string]interface{}
	require.NoError(t, json.Unmarshal(sv.Data, &data))
	assert.Equal(t, "prefixed-secret", data["password"])
}

func TestGet_KVv2_NotFound(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "nonexistent")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrNotFound)
}

func TestGet_KVv2_PermissionDenied(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeErrorResponse(w, http.StatusForbidden, "permission denied")
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "forbidden-secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrProviderAccessDenied)
}

func TestGet_KVv2_ServiceUnavailable(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeErrorResponse(w, http.StatusServiceUnavailable, "sealed")
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "sealed-secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrProviderUnavailable)
}

func TestGet_KVv2_InternalError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeErrorResponse(w, http.StatusInternalServerError, "internal error")
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "broken-secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrProviderUnavailable)
}

func TestGet_KVv1_HappyPath(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/db/password" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			writeJSON(w, map[string]interface{}{
				"request_id": "test-req-id",
				"data": map[string]interface{}{
					"password": "v1-secret",
				},
			})
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 1, "")

	sv, err := p.Get(context.Background(), "db/password")
	require.NoError(t, err)

	var data map[string]interface{}
	require.NoError(t, json.Unmarshal(sv.Data, &data))
	assert.Equal(t, "v1-secret", data["password"])
}

func TestGet_InvalidName(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrInvalidName)
}

func TestGet_ConnectionRefused(t *testing.T) {
	cfg := api.DefaultConfig()
	cfg.Address = "http://127.0.0.1:1"
	client, err := api.NewClient(cfg)
	require.NoError(t, err)
	client.SetToken("test-token")

	p := newTestProvider(t, client, 2, "")

	_, err = p.Get(context.Background(), "any-secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrProviderUnavailable)
}

// --- T018: Provider.Name Tests ---

func TestName_ReturnsOpenBao(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	p := newTestProvider(t, client, 2, "")
	assert.Equal(t, "openbao", p.Name())
}

// --- T034: Per-Request Client Cloning with SessionContext Headers ---

func TestGet_WithSessionContext_SetsHeaders(t *testing.T) {
	var capturedHeaders http.Header
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/data/db/password" && r.Method == http.MethodGet {
			capturedHeaders = r.Header.Clone()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(kvv2ResponseJSON(map[string]interface{}{
				"password": "secret-val",
			}))
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	ctx := secret.WithSessionContext(context.Background(), secret.SessionContext{
		ClientID:      "client-abc",
		SessionID:     "session-xyz",
		CorrelationID: "corr-123",
	})

	_, err := p.Get(ctx, "db/password")
	require.NoError(t, err)

	assert.Equal(t, "client-abc", capturedHeaders.Get("X-Agentkeeper-Client-ID"))
	assert.Equal(t, "session-xyz", capturedHeaders.Get("X-Agentkeeper-Session-ID"))
	assert.Equal(t, "corr-123", capturedHeaders.Get("X-Agentkeeper-Correlation-ID"))
}

func TestGet_WithoutSessionContext_NoHeaders(t *testing.T) {
	var capturedHeaders http.Header
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/data/db/password" && r.Method == http.MethodGet {
			capturedHeaders = r.Header.Clone()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(kvv2ResponseJSON(map[string]interface{}{
				"password": "secret-val",
			}))
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "db/password")
	require.NoError(t, err)

	assert.Empty(t, capturedHeaders.Get("X-Agentkeeper-Client-ID"))
	assert.Empty(t, capturedHeaders.Get("X-Agentkeeper-Session-ID"))
	assert.Empty(t, capturedHeaders.Get("X-Agentkeeper-Correlation-ID"))
}

func TestGet_WithPartialSessionContext_SetsOnlyNonEmpty(t *testing.T) {
	var capturedHeaders http.Header
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/data/db/password" && r.Method == http.MethodGet {
			capturedHeaders = r.Header.Clone()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(kvv2ResponseJSON(map[string]interface{}{
				"password": "secret-val",
			}))
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	ctx := secret.WithSessionContext(context.Background(), secret.SessionContext{
		ClientID: "client-only",
	})

	_, err := p.Get(ctx, "db/password")
	require.NoError(t, err)

	assert.Equal(t, "client-only", capturedHeaders.Get("X-Agentkeeper-Client-ID"))
	assert.Empty(t, capturedHeaders.Get("X-Agentkeeper-Session-ID"))
	assert.Empty(t, capturedHeaders.Get("X-Agentkeeper-Correlation-ID"))
}

func TestGet_WithSessionContext_DoesNotMutateBaseClient(t *testing.T) {
	callCount := 0
	var firstCallHeaders, secondCallHeaders http.Header
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/secret/data/db/password" && r.Method == http.MethodGet {
			callCount++
			if callCount == 1 {
				firstCallHeaders = r.Header.Clone()
			} else {
				secondCallHeaders = r.Header.Clone()
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(kvv2ResponseJSON(map[string]interface{}{
				"password": "secret-val",
			}))
			return
		}
		writeErrorResponse(w, http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	ctxWithSC := secret.WithSessionContext(context.Background(), secret.SessionContext{
		ClientID:      "client-abc",
		SessionID:     "session-xyz",
		CorrelationID: "corr-123",
	})
	_, err := p.Get(ctxWithSC, "db/password")
	require.NoError(t, err)

	_, err = p.Get(context.Background(), "db/password")
	require.NoError(t, err)

	assert.Equal(t, "client-abc", firstCallHeaders.Get("X-Agentkeeper-Client-ID"))
	assert.Empty(t, secondCallHeaders.Get("X-Agentkeeper-Client-ID"),
		"base client must not retain headers from previous session-scoped request")
}

// --- T038: Provider.Health Tests ---

func TestHealth_HealthyServerAndValidToken(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/sys/health"):
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      false,
				"standby":     false,
			})
		case r.URL.Path == "/v1/auth/token/lookup-self":
			writeJSON(w, map[string]interface{}{
				"data": map[string]interface{}{
					"accessor":  "test-accessor",
					"policies":  []string{"default"},
					"ttl":       3600,
					"renewable": true,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	hs := p.Health()
	assert.True(t, hs.Healthy)
	assert.Empty(t, hs.Reason)
}

func TestHealth_SealedServerViaResponseBody(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/v1/sys/health") {
			w.WriteHeader(http.StatusOK)
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      true,
				"standby":     false,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	hs := p.Health()
	assert.False(t, hs.Healthy)
	assert.Equal(t, "server sealed", hs.Reason)
}

func TestHealth_SealedServerVia503(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/v1/sys/health") {
			w.WriteHeader(http.StatusServiceUnavailable)
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      true,
				"standby":     false,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	hs := p.Health()
	assert.False(t, hs.Healthy)
	assert.Equal(t, "server sealed", hs.Reason)
}

func TestHealth_UnreachableServer(t *testing.T) {
	cfg := api.DefaultConfig()
	cfg.Address = "http://127.0.0.1:1"
	cfg.Timeout = 500 * time.Millisecond
	client, err := api.NewClient(cfg)
	require.NoError(t, err)
	client.SetToken("test-token")

	p := newTestProvider(t, client, 2, "")

	hs := p.Health()
	assert.False(t, hs.Healthy)
	assert.Contains(t, hs.Reason, "server unreachable")
}

func TestHealth_InvalidToken(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/sys/health"):
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      false,
				"standby":     false,
			})
		case r.URL.Path == "/v1/auth/token/lookup-self":
			writeErrorResponse(w, http.StatusForbidden, "permission denied")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	hs := p.Health()
	assert.False(t, hs.Healthy)
	assert.Equal(t, "auth token invalid", hs.Reason)
}

// --- T061: mapError covers every 5xx + timeout + sealed pathway ---

func TestMapError_Matrix(t *testing.T) {
	p := &Provider{logger: zap.NewNop()}

	statuses := []int{500, 501, 502, 503, 504, 521}
	for _, s := range statuses {
		s := s
		t.Run(http.StatusText(s), func(t *testing.T) {
			respErr := &api.ResponseError{StatusCode: s, Errors: []string{"upstream"}}
			mapped := p.mapError(respErr)
			require.Error(t, mapped)
			assert.ErrorIs(t, mapped, secret.ErrProviderUnavailable,
				"status %d must map to ErrProviderUnavailable", s)
			assert.ErrorIs(t, mapped, respErr, "original upstream error must remain inspectable via errors.Is")
		})
	}

	t.Run("Forbidden", func(t *testing.T) {
		respErr := &api.ResponseError{StatusCode: http.StatusForbidden, Errors: []string{"denied"}}
		assert.ErrorIs(t, p.mapError(respErr), secret.ErrProviderAccessDenied)
	})
	t.Run("Unauthorized", func(t *testing.T) {
		respErr := &api.ResponseError{StatusCode: http.StatusUnauthorized, Errors: []string{"noauth"}}
		assert.ErrorIs(t, p.mapError(respErr), secret.ErrProviderAccessDenied)
	})
	t.Run("BadRequest", func(t *testing.T) {
		respErr := &api.ResponseError{StatusCode: http.StatusBadRequest, Errors: []string{"bad"}}
		assert.ErrorIs(t, p.mapError(respErr), secret.ErrProviderInternal)
	})
	t.Run("ContextDeadline", func(t *testing.T) {
		assert.ErrorIs(t, p.mapError(context.DeadlineExceeded), secret.ErrProviderUnavailable)
	})
	t.Run("ContextCanceled", func(t *testing.T) {
		assert.ErrorIs(t, p.mapError(context.Canceled), secret.ErrProviderUnavailable)
	})
	t.Run("NotFound", func(t *testing.T) {
		assert.ErrorIs(t, p.mapError(api.ErrSecretNotFound), secret.ErrNotFound)
	})
}

// --- T058: Degraded lifecycle short-circuits Get() before any network I/O ---

type fakeLifecycle struct {
	degraded  bool
	closeErr  error
	closeCall int
}

func (f *fakeLifecycle) IsDegraded() bool { return f.degraded }
func (f *fakeLifecycle) Close() error {
	f.closeCall++
	return f.closeErr
}

func TestGet_DegradedLifecycle_ReturnsUnavailableWithoutCallingServer(t *testing.T) {
	serverCalled := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		serverCalled = true
		w.WriteHeader(http.StatusOK)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")
	p.lifecycle = &fakeLifecycle{degraded: true}

	_, err := p.Get(context.Background(), "some/name")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrProviderUnavailable)
	assert.False(t, serverCalled, "Get() must not hit the network while lifecycle is degraded")
}

// --- T073: Provider.Close ---

func TestProviderClose_NilLifecycleNoError(t *testing.T) {
	p := &Provider{logger: zap.NewNop()}
	assert.NoError(t, p.Close())
}

func TestProviderClose_DelegatesToLifecycleAndAuth(t *testing.T) {
	lc := &fakeLifecycle{}
	p := &Provider{logger: zap.NewNop(), lifecycle: lc}
	require.NoError(t, p.Close())
	assert.Equal(t, 1, lc.closeCall)
}

// --- T090: Get with a non-nil secret but nil Data map → ErrNotFound ---

func TestGet_KVv2_NilDataMap_ReturnsNotFound(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/data/") {
			w.Header().Set("Content-Type", "application/json")
			writeJSON(w, map[string]interface{}{
				"request_id": "rid",
				"data":       nil,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	_, err := p.Get(context.Background(), "ghost")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrNotFound)
}
