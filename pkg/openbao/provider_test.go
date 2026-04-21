package openbao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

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
		client:     client,
		kvVersion:  kvVersion,
		mountPath:  "secret",
		pathPrefix: pathPrefix,
		logger:     zap.NewNop(),
		otel:       newOTelInstrumentation(nil, nil),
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
		case strings.HasPrefix(r.URL.Path, "/v1/sys/internal/ui/mounts/"):
			writeJSON(w, map[string]interface{}{
				"data": map[string]interface{}{"type": "kv"},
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

// TestHealth_ProxyUnavailableVia503 (H3 post-Codex 19:38): a raw HTTP
// 503 returning from the upstream (LB, istio-envoy, kube-proxy, or a
// mock that does NOT honour the SDK's ?sealedcode=200 override) maps
// to "server unreachable" — NOT "server sealed". The sole authority
// for "server sealed" is the decoded HEALTH BODY branch on HTTP 200
// (see TestMapHealthReason_Sealed and TestHealth_HealthyBodyFlags).
// The test mock mirrors an upstream proxy that returns 503 with
// no usable decoded body so the *api.ResponseError arm of
// mapHealthReason is exercised directly.
func TestHealth_ProxyUnavailableVia503(t *testing.T) {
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
	assert.Equal(t, "server unreachable", hs.Reason,
		"H3: raw HTTP 503 reaching the *api.ResponseError arm is upstream-unavailable, not sealed")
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
		case strings.HasPrefix(r.URL.Path, "/v1/sys/internal/ui/mounts/"):
			writeErrorResponse(w, http.StatusForbidden, "permission denied")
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

// --- Phase 19j / M4 (AGE-379): invalid-name errors must surface regardless of
// lifecycle state. spec.md:135-138,165-166 promises "Invalid OpenBao path
// format (…): Invalid-name error returned" unconditionally; a degraded
// provider must not mask the invalid-name contract by returning
// ErrProviderUnavailable first.
func TestGet_InvalidName_DegradedLifecycle_ReturnsInvalidName(t *testing.T) {
	serverCalled := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		serverCalled = true
		w.WriteHeader(http.StatusOK)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")
	p.lifecycle = &fakeLifecycle{degraded: true}

	_, err := p.Get(context.Background(), "")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrInvalidName,
		"Get(invalid-name) in Degraded lifecycle must return the invalid-name error "+
			"(spec.md:135-138,165-166), not ErrProviderUnavailable")
	assert.NotErrorIs(t, err, secret.ErrProviderUnavailable,
		"Degraded lifecycle must not mask invalid-name errors — invalid-name is "+
			"argument validation and is independent of lifecycle state")
	assert.False(t, serverCalled,
		"Get() must not hit the network when the name is invalid, regardless of lifecycle")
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

// --- T110: KV mount mismatch error contract (R2-H5) ---

func TestMapError_KVMountMissing_BodySignature_ReturnsUnavailable(t *testing.T) {
	p := &Provider{logger: zap.NewNop(), mountPath: "missing-mount"}

	respErr := &api.ResponseError{
		StatusCode: http.StatusNotFound,
		Errors:     []string{`no handler for route "missing-mount/data/some/key"`},
	}
	mapped := p.mapError(respErr)
	require.Error(t, mapped)

	assert.ErrorIs(t, mapped, secret.ErrProviderUnavailable,
		"mount-mismatch 404 must map to ErrProviderUnavailable, not ErrNotFound")
	assert.NotErrorIs(t, mapped, secret.ErrNotFound,
		"mount-mismatch 404 must NOT be classified as ErrNotFound")
	assert.Contains(t, mapped.Error(), "missing-mount",
		"error must name the misconfigured mount for operator visibility")
}

func TestMapError_KVMountMissing_PreflightText_ReturnsUnavailable(t *testing.T) {
	p := &Provider{logger: zap.NewNop(), mountPath: "missing-mount"}

	err := &wrappingErr{msg: "KVv2: preflight capability check returned 404"}
	mapped := p.mapError(err)
	require.Error(t, mapped)
	assert.ErrorIs(t, mapped, secret.ErrProviderUnavailable)
	assert.Contains(t, mapped.Error(), "missing-mount")
}

func TestMapError_RegularNotFound_StillMapsToErrNotFound(t *testing.T) {
	p := &Provider{logger: zap.NewNop(), mountPath: "secret"}

	respErr := &api.ResponseError{
		StatusCode: http.StatusNotFound,
		Errors:     []string{`key "missing-key" not found`},
	}
	mapped := p.mapError(respErr)
	require.Error(t, mapped)
	assert.ErrorIs(t, mapped, secret.ErrNotFound,
		"regular 404 for missing secret key must remain ErrNotFound (no regression)")
	assert.NotErrorIs(t, mapped, secret.ErrProviderUnavailable)
}

func TestHealth_KVMountMissing_ReturnsUnhealthyWithReason(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/sys/health"):
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      false,
				"standby":     false,
			})
		case strings.HasPrefix(r.URL.Path, "/v1/missing-mount/"):
			// Route-table miss: OpenBao returns 404 with the
			// "no handler for route" signature when the requested
			// mount does not exist.
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]interface{}{
				"errors": []string{
					`no handler for route "missing-mount/data/.agentkeeper-health-probe". route entry not found.`,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")
	p.mountPath = "missing-mount"

	observedCore, observedLogs := observer.New(zapcore.WarnLevel)
	p.logger = zap.New(observedCore)

	hs := p.Health()
	assert.False(t, hs.Healthy)
	assert.Equal(t, "server unreachable", hs.Reason,
		"Reason must be the canonical FR-060 \"server unreachable\" enum token — "+
			"Table A row 6 semantic applied to kv-mount-missing per Phase 20 / AGE-413")

	// Phase 20 / AGE-413 operator-detail preservation invariant: the
	// specific mount path that was missing must remain observable on the
	// structured log record even though the public HealthStatus.Reason
	// surface is re-bucketed into the closed enum. Callers that need
	// which-mount-is-missing detail (dashboards, runbooks) read the
	// "openbao.health.kv_mount_missing" warn log's "mount" field.
	mountMissingLogs := observedLogs.FilterMessage("openbao.health.kv_mount_missing").All()
	require.Len(t, mountMissingLogs, 1,
		"exactly one openbao.health.kv_mount_missing log record must be emitted")
	mountField, ok := mountMissingLogs[0].ContextMap()["mount"].(string)
	require.True(t, ok, `"mount" field must be present on the kv_mount_missing log record`)
	assert.Equal(t, "missing-mount", mountField,
		`"mount" field must preserve the specific missing mount path for operator detail`)
}

func TestHealth_KVMountPresent_FallsThroughToTokenLookup(t *testing.T) {
	var mountProbed bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/sys/health"):
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      false,
				"standby":     false,
			})
		case strings.HasPrefix(r.URL.Path, "/v1/secret/data/"):
			// Mount exists, key does not: 404 with empty errors.
			// SDK collapses this to api.ErrSecretNotFound, which
			// checkKVMount must treat as healthy.
			mountProbed = true
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]interface{}{"errors": []string{}})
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
	p.mountPath = "secret"

	hs := p.Health()
	assert.True(t, hs.Healthy)
	assert.True(t, mountProbed, "checkKVMount must probe the KV data path underneath <mount>")
}

// wrappingErr is a minimal error type used when we need the error body text
// to trigger the SDK-style "preflight capability check returned 404" path
// without synthesising a full api.ResponseError.
type wrappingErr struct{ msg string }

func (e *wrappingErr) Error() string { return e.msg }

// --- T117: Degraded-state observability (R2-M1) ---

func TestGet_DegradedLifecycle_RecordsSpanErrorAndDegradedMetric(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := trace.NewTracerProvider(trace.WithSpanProcessor(recorder))

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("degraded short-circuit must not hit the network")
		w.WriteHeader(http.StatusOK)
	}))

	p := &Provider{
		client:    client,
		kvVersion: 2,
		mountPath: "secret",
		logger:    zap.NewNop(),
		otel:      newOTelInstrumentation(mp, tp),
		lifecycle: &fakeLifecycle{degraded: true},
	}

	_, err := p.Get(context.Background(), "anything")
	require.Error(t, err)
	assert.ErrorIs(t, err, secret.ErrProviderUnavailable)

	spans := recorder.Ended()
	require.NotEmpty(t, spans, "expected one ended span from Get()")
	var found bool
	for _, s := range spans {
		if s.Name() != "openbao.get" {
			continue
		}
		found = true
		assert.Equal(t, otelcodes.Error, s.Status().Code,
			"span must have Error status when lifecycle is degraded")
		attrs := s.Attributes()
		hasDegraded := false
		hasResult := false
		for _, a := range attrs {
			if a.Key == attribute.Key("openbao.degraded") && a.Value.AsBool() {
				hasDegraded = true
			}
			if a.Key == attribute.Key("result") && a.Value.AsString() == "degraded" {
				hasResult = true
			}
		}
		assert.True(t, hasDegraded, `span must carry openbao.degraded=true`)
		assert.True(t, hasResult, `span must carry result="degraded"`)
	}
	assert.True(t, found, `expected an "openbao.get" span`)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	degradedCount := sumCounterByResult(t, rm, "openbao_get_total", "degraded")
	assert.Equal(t, int64(1), degradedCount,
		`openbao_get_total must increment with result="degraded" on the degraded path`)
}

func sumCounterByResult(t *testing.T, rm metricdata.ResourceMetrics, instrumentName, wantResult string) int64 {
	t.Helper()
	var sum int64
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != instrumentName {
				continue
			}
			data, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range data.DataPoints {
				got, exists := dp.Attributes.Value(attribute.Key("result"))
				if !exists {
					continue
				}
				if got.AsString() == wantResult {
					sum += dp.Value
				}
			}
		}
	}
	return sum
}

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

// --- T136: HealthWithContext tests (R4-H2) ---

// TestHealthWithContext_AlreadyCancelled verifies that a cancelled incoming
// context short-circuits to unhealthy without issuing any outbound call,
// preserving the broker's aggregate health budget.
//
// Phase 20 / AGE-413 (FR-060 Full-method enum addendum, Table A row 4
// extended): the Reason literal is the canonical FR-060 closed-enum token
// "server unreachable" — a caller whose context is already cancelled
// observes the same operational outcome as a network / DNS / context-
// deadline failure against sys/health. The underlying ctx cancellation
// cause is preserved on the zap warn log record
// (openbao.health.ctx_cancelled + zap.Error(err)); only the public
// HealthStatus.Reason surface is re-bucketed into the closed enum.
func TestHealthWithContext_AlreadyCancelled(t *testing.T) {
	var called bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	hs := p.HealthWithContext(ctx)
	assert.False(t, hs.Healthy)
	assert.Equal(t, "server unreachable", hs.Reason,
		"Reason must be the canonical FR-060 \"server unreachable\" enum token — "+
			"Table A row 4 semantic extended to pre-call ctx-cancellation per Phase 20 / AGE-413")
	assert.False(t, called, "no outbound call must be issued when ctx is already cancelled")
}

// TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy is the R5-v3 / F6
// unit test that pins the split-brain contract between Provider.Get()
// and Provider.HealthWithContext() under a degraded TokenLifecycleManager.
//
// Context: TestGet_DegradedLifecycle_ReturnsUnavailableWithoutCallingServer
// (~line 549 above) already proves that when p.lifecycle.IsDegraded() is
// true, Get() short-circuits to secret.ErrProviderUnavailable without
// hitting the network. Post-T202, HealthWithContext() mirrors that
// short-circuit: a degraded lifecycle surfaces as Healthy=false with no
// outbound call, closing the F6 split-brain where operators and
// autoscalers observing /healthz could otherwise miss that every
// /secrets/* call is already short-circuiting to ErrProviderUnavailable.
//
// Phase 20 / AGE-413 (FR-060 Full-method enum addendum, Table B row 8
// extended): the Reason literal is the canonical FR-060 closed-enum
// token "auth token invalid" — a degraded TokenLifecycleManager is a
// stronger form of the lookup-self-failed signal (the token the
// lifecycle would hand to lookup-self is known-bad, so the downstream
// probe would surface the same reason). The pre-Phase-20 free-form
// "lifecycle degraded" string is preserved for log-based audit trails
// via the zap warn call (openbao.health.lifecycle_degraded +
// zap.String("lifecycle_state", reason)); only the public
// HealthStatus.Reason surface is re-bucketed into the closed enum.
//
// This test pins the post-Phase-20a contract:
//   - When p.lifecycle.IsDegraded() is true, HealthWithContext() MUST NOT
//     issue any outbound call to the OpenBao server (mirrors the Get()
//     short-circuit; preserves the broker's aggregate health-check budget
//     under H2/H3/M1 when the lifecycle is already known-bad).
//   - HealthStatus.Healthy MUST be false.
//   - HealthStatus.Reason MUST be exactly "auth token invalid" — the
//     canonical FR-060 closed-enum token (Phase 20 / AGE-413 Full-method
//     enum addendum, Table B row 8 extended).
//
// (Story: Post-Merge Quality / F6; Plan: Theme 49.1; R5-v3 / T199,
// Phase 20 / AGE-413)
func TestHealthWithContext_DegradedLifecycle_ReportsUnhealthy(t *testing.T) {
	serverCalled := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		serverCalled = true
		w.WriteHeader(http.StatusOK)
	})

	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")
	p.lifecycle = &fakeLifecycle{degraded: true}

	hs := p.HealthWithContext(context.Background())

	assert.False(t, hs.Healthy,
		"HealthWithContext must report unhealthy when the token "+
			"lifecycle is degraded (F6 split-brain with Get())")
	assert.Equal(t, "auth token invalid", hs.Reason,
		"Reason must be the canonical FR-060 \"auth token invalid\" enum token — "+
			"Table B row 8 semantic extended to pre-probe lifecycle state per Phase 20 / AGE-413")
	assert.False(t, serverCalled,
		"HealthWithContext must not hit the network while the "+
			"lifecycle is already degraded (mirrors Get()'s short-circuit)")
}

// TestHealthWithContext_CallerDeadlineOverridesHealthTimeout verifies that
// when the caller's remaining deadline is tighter than the package-private
// defaultHealthTimeout, the sub-context times out before the health budget
// would fire. FR-090 removed the public `health_timeout` key, so the
// configured budget is the unexported constant (2s); a 100ms caller
// deadline is still strictly tighter.
func TestHealthWithContext_CallerDeadlineOverridesHealthTimeout(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	})
	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	hs := p.HealthWithContext(ctx)
	elapsed := time.Since(start)

	assert.False(t, hs.Healthy)
	assert.Less(
		t,
		elapsed,
		1*time.Second,
		"caller's 100ms deadline must bound the probe, not defaultHealthTimeout (2s)",
	)
}

// TestHealthWithContext_NoCallerDeadlineUsesConfiguredTimeout verifies that
// when the caller passes context.Background(), the package-private
// defaultHealthTimeout (2s, FR-090) governs the probe budget. The handler
// sleeps 5s so the probe must return well before that bound; elapsed is
// asserted against a 3s ceiling to leave margin for CI scheduler jitter
// while still proving the 2s default actually bounded the outbound call.
func TestHealthWithContext_NoCallerDeadlineUsesConfiguredTimeout(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	})
	client := newTestClient(t, handler)
	p := newTestProvider(t, client, 2, "")

	start := time.Now()
	hs := p.HealthWithContext(context.Background())
	elapsed := time.Since(start)

	assert.False(t, hs.Healthy)
	assert.Less(
		t,
		elapsed,
		3*time.Second,
		"defaultHealthTimeout (2s) must bound the probe when caller has no deadline",
	)
}

// TestHealth_DelegatesToHealthWithContext is a narrow regression guard
// ensuring the thin Health() wrapper still produces the same successful
// outcome as HealthWithContext(context.Background()).
func TestHealth_DelegatesToHealthWithContext(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/sys/health"):
			writeJSON(w, map[string]interface{}{
				"initialized": true,
				"sealed":      false,
				"standby":     false,
			})
		case strings.HasPrefix(r.URL.Path, "/v1/sys/internal/ui/mounts/"):
			writeJSON(w, map[string]interface{}{
				"data": map[string]interface{}{"type": "kv"},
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

	hs = p.HealthWithContext(context.Background())
	assert.True(t, hs.Healthy)
	assert.Empty(t, hs.Reason)
}

// TestNewProvider_RejectsEmptyClientToken is the T188 regression guard for
// R1-new (plan.md Theme 43 point 3). If the configured auth method returns
// a protocol-valid login response whose SecretAuth.ClientToken is the empty
// string, NewProvider must fail the startup path rather than quietly handing
// the empty token to api.Client.SetToken (which would downgrade every
// subsequent request to unauthenticated). The returned error must wrap the
// typed errEmptyClientToken sentinel so callers can assert on it via
// errors.Is, and no downstream OpenBao call (lookup-self, KV read, renew)
// may fire — we verify that by counting requests on the mock server, which
// also acts as the in-package proxy for "auditor Close happens exactly once"
// (the end-to-end auditor/broker cleanup contract is separately pinned by
// cmd/secret-broker's TestRun_OpenBaoProviderError_ClosesAuditorExactlyOnce).
func TestNewProvider_RejectsEmptyClientToken(t *testing.T) {
	var loginCalls, otherCalls int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/v1/auth/jwt/login"):
			atomic.AddInt32(&loginCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"request_id": "r",
				"auth": {"client_token":"","lease_duration":60,"renewable":true}
			}`))
		default:
			atomic.AddInt32(&otherCalls, 1)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ts := httptest.NewServer(handler)
	defer ts.Close()

	cfg := Config{
		Address: ts.URL,
		KV: KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: AuthConfig{
			Method: "jwt",
			JWT: JWTAuthConfig{
				KeyFile:   rsaKeyFileForAuth(t),
				Algorithm: "RS256",
				Issuer:    "agentkeeper-broker",
				Audience:  "openbao",
				TTL:       5 * time.Minute,
				Role:      "broker",
			},
		},
	}

	p, err := NewProvider(cfg)
	require.Error(t, err, "NewProvider must refuse an empty client_token")
	assert.Nil(t, p, "no *Provider must be returned when startup fails")
	assert.True(t, errors.Is(err, errEmptyClientToken),
		"error must wrap errEmptyClientToken (got %q)", err)

	assert.Equal(t, int32(1), atomic.LoadInt32(&loginCalls),
		"exactly one login attempt must have fired")
	assert.Equal(t, int32(0), atomic.LoadInt32(&otherCalls),
		"no downstream OpenBao call may fire after the empty-token guard trips")
}

// --- T250–T256 / FR-060: mapHealthReason canonical reason taxonomy ---
//
// These unit tests pin the 6-row Table A contract from
// specs/008-openbao-provider/plan.md §FR-060 and
// contracts/provider-interface.md §Health Table A: an OpenBao sys/health
// probe outcome maps to exactly one of the canonical reason strings —
// "server uninitialized" (HTTP 501), "server standby" (HTTP 429 / 473),
// "server unreachable" (network / DNS / context / any raw
// *api.ResponseError that is not 501/429/473, including HTTP 503 from
// an upstream proxy / LB / sidecar), "server sealed" (reserved for the
// decoded *api.HealthResponse body path with resp.Sealed=true — OpenBao
// normalizes a sealed server into an HTTP 200 body with Sealed=true,
// per FR-060 Table A row 3 and the H3 fix in mapHealthReason), or ""
// (HTTP 200 with Sealed=false + Initialized=true + Standby=false).
// Edge-case rows (nil/nil and non-ResponseError wrapped) collapse to
// "server unreachable" so the outer HealthWithContext never surfaces
// an operator-unreadable error string. (Phase 16e / AGE-350 / T250–
// T256; H3 comment refresh CC-R8-L1 / AGE-422)

func TestMapHealthReason_Uninitialized(t *testing.T) {
	respErr := &api.ResponseError{StatusCode: http.StatusNotImplemented, Errors: []string{"uninitialized"}}
	assert.Equal(t, "server uninitialized", mapHealthReason(respErr, nil),
		"HTTP 501 must map to the canonical \"server uninitialized\" reason")
}

func TestMapHealthReason_Standby(t *testing.T) {
	t.Run("HTTP_429", func(t *testing.T) {
		respErr := &api.ResponseError{StatusCode: http.StatusTooManyRequests, Errors: []string{"standby"}}
		assert.Equal(t, "server standby", mapHealthReason(respErr, nil),
			"HTTP 429 must map to \"server standby\" (unsealed standby)")
	})
	t.Run("HTTP_473", func(t *testing.T) {
		respErr := &api.ResponseError{StatusCode: 473, Errors: []string{"performance standby"}}
		assert.Equal(t, "server standby", mapHealthReason(respErr, nil),
			"HTTP 473 must map to \"server standby\" (performance standby)")
	})
}

// TestMapHealthReason_Sealed (T295b / H3 rewrite): happy-path-only
// assertion. Post-H3, a raw *api.ResponseError with StatusCode 503 is
// classified as "server unreachable" (see
// TestMapHealthReason_ProxyUnavailable503). The sole authoritative path
// for "server sealed" is the happy-path body-flag branch where
// OpenBao returns HTTP 200 with Sealed=true in the decoded
// api.HealthResponse (e.g. via the SDK's ?uninitcode=200 rewrite).
func TestMapHealthReason_Sealed(t *testing.T) {
	resp := &api.HealthResponse{Initialized: true, Sealed: true}
	assert.Equal(t, "server sealed", mapHealthReason(nil, resp),
		"err=nil + resp.Sealed=true must map to the canonical \"server sealed\" reason via the body-flag branch")
}

// TestMapHealthReason_ProxyUnavailable503 (T295c / H3 regression guard):
// a raw *api.ResponseError carrying HTTP 503 with no decoded health
// body represents an upstream/proxy-unavailable case (LB, istio-envoy,
// kube-proxy) and MUST map to "server unreachable" — NOT
// "server sealed". Body-flag-based sealed detection remains the sole
// authority for "server sealed" (covered by TestMapHealthReason_Sealed).
// Table-driven over 503 + 502 to prove the fall-through semantics.
func TestMapHealthReason_ProxyUnavailable503(t *testing.T) {
	cases := []struct {
		name       string
		statusCode int
	}{
		{"HTTP_503_ProxyUnavailable", http.StatusServiceUnavailable},
		{"HTTP_502_BadGateway", http.StatusBadGateway},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			respErr := &api.ResponseError{StatusCode: tc.statusCode}
			assert.Equal(t, "server unreachable", mapHealthReason(respErr, nil),
				"HTTP %d via *api.ResponseError (no decoded body) must fall through to \"server unreachable\"", tc.statusCode)
		})
	}
}

func TestMapHealthReason_Unreachable(t *testing.T) {
	t.Run("NetworkError", func(t *testing.T) {
		netErr := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
		assert.Equal(t, "server unreachable", mapHealthReason(netErr, nil),
			"raw network errors must map to \"server unreachable\"")
	})
	t.Run("ContextDeadline", func(t *testing.T) {
		assert.Equal(t, "server unreachable", mapHealthReason(context.DeadlineExceeded, nil),
			"context deadline must map to \"server unreachable\"")
	})
	t.Run("ContextCanceled", func(t *testing.T) {
		assert.Equal(t, "server unreachable", mapHealthReason(context.Canceled, nil),
			"context cancellation must map to \"server unreachable\"")
	})
}

func TestMapHealthReason_Healthy(t *testing.T) {
	resp := &api.HealthResponse{Initialized: true, Sealed: false, Standby: false}
	assert.Equal(t, "", mapHealthReason(nil, resp),
		"HTTP 200 with Sealed=false + Initialized=true + Standby=false must map to the empty reason")
}

func TestMapHealthReason_OtherNon200(t *testing.T) {
	statuses := []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout, 521, http.StatusUnauthorized, http.StatusForbidden, http.StatusBadRequest}
	for _, s := range statuses {
		s := s
		t.Run(http.StatusText(s), func(t *testing.T) {
			respErr := &api.ResponseError{StatusCode: s, Errors: []string{"unmapped"}}
			assert.Equal(t, "server unreachable", mapHealthReason(respErr, nil),
				"unmapped non-200 status %d must fall through to \"server unreachable\"", s)
		})
	}
}

func TestMapHealthReason_NilErrorNilSealStatus(t *testing.T) {
	assert.Equal(t, "server unreachable", mapHealthReason(nil, nil),
		"a nil error with nil response body must fall through to \"server unreachable\" "+
			"so operators never see a misleading empty Reason on an indeterminate probe")
}

func TestMapHealthReason_NonResponseErrorWrapped(t *testing.T) {
	wrapped := fmt.Errorf("openbao: sys/health probe: %w", errors.New("tls handshake timeout"))
	assert.Equal(t, "server unreachable", mapHealthReason(wrapped, nil),
		"a non-*api.ResponseError (even when wrapped in fmt.Errorf) must map to \"server unreachable\"")
}

func TestMapHealthReason_HealthyBodyFlags(t *testing.T) {
	t.Run("SealedBody", func(t *testing.T) {
		resp := &api.HealthResponse{Initialized: true, Sealed: true, Standby: false}
		assert.Equal(t, "server sealed", mapHealthReason(nil, resp),
			"a successful probe whose body reports Sealed=true must map to \"server sealed\" "+
				"(covers the SDK's override path where 503 is rewritten to 299 and no error surfaces)")
	})
	t.Run("UninitializedBody", func(t *testing.T) {
		resp := &api.HealthResponse{Initialized: false, Sealed: false, Standby: false}
		assert.Equal(t, "server uninitialized", mapHealthReason(nil, resp),
			"a successful probe whose body reports Initialized=false must map to \"server uninitialized\"")
	})
	t.Run("UninitializedAndSealedBody", func(t *testing.T) {
		// OpenBao in server mode that has never been initialized answers
		// /sys/health with Initialized=false AND Sealed=true (because
		// sealedness is a consequence of never having unsealed). The SDK
		// default override ?uninitcode=200 rewrites the status code to 200
		// so mapHealthReason sees (err=nil, resp.Initialized=false,
		// resp.Sealed=true) — the more specific uninitialized reason MUST
		// win over the downstream sealed symptom (FR-060 Table A rows 1 & 3
		// precedence — T257 system-test contract).
		resp := &api.HealthResponse{Initialized: false, Sealed: true, Standby: false}
		assert.Equal(t, "server uninitialized", mapHealthReason(nil, resp),
			"body-flag precedence: !Initialized must win over Sealed so an uninitialized "+
				"server surfaces \"server uninitialized\", not \"server sealed\"")
	})
	t.Run("StandbyBody", func(t *testing.T) {
		resp := &api.HealthResponse{Initialized: true, Sealed: false, Standby: true}
		assert.Equal(t, "server standby", mapHealthReason(nil, resp),
			"a successful probe whose body reports Standby=true must map to \"server standby\"")
	})
}

// TestNewProvider_HTTP_With_TLSMaterial_Rejected is the Phase 18a T323
// belt-and-suspenders integration test for the scheme predicate
// (AGE-275 Option A / AGE-370). It asserts that NewProvider refuses
// to construct a provider whose Config has an http:// address paired
// with any TLS material, and that the returned error carries the
// scheme-predicate signature (both "https://" and "TLS material"
// substrings). The error-text assertion is REQUIRED: without it, the
// pre-Phase-18 ConfigureTLS file-read failure ("openbao: configuring
// TLS: open /etc/ca.pem: no such file or directory") would satisfy a
// bare non-nil-error assertion vacuously and the test would PASS on
// pre-Phase-18 HEAD, failing to detect the drift Phase 18 exists to
// close.
//
// NewProvider signature is NewProvider(cfg Config, opts ...Option)
// (*Provider, error) — no context.Context argument (see
// pkg/openbao/provider.go:58). The TLS.CA.File path need not exist;
// the scheme predicate MUST fire inside Config.Validate() (called at
// provider.go:59) before any filesystem read reaches ConfigureTLS.
//
// Mirror-isolation caveat (binding): this test covers the end-to-end
// NewProvider → scheme-rejection path but cannot isolate T326's
// defensive mirror in provider.go from T325's primary predicate in
// Config.Validate() — Validate() is called unconditionally before
// ConfigureTLS. T326's independent coverage comes from Phase 17g
// Gate 11 static scan, not this test.
func TestNewProvider_HTTP_With_TLSMaterial_Rejected(t *testing.T) {
	cfg := Config{
		Address: "http://openbao:8200",
		KV: KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: AuthConfig{
			Method: "token",
			Token: TokenAuthConfig{
				TokenFile: "/tmp/token",
			},
		},
		TLS: TLSConfig{
			CA: TLSCA{File: "/etc/ca.pem"},
		},
	}

	provider, err := NewProvider(cfg)
	assert.Nil(t, provider,
		"NewProvider must return a nil provider when the scheme predicate fires")
	require.Error(t, err,
		"NewProvider must reject http:// + TLS material before any TLS filesystem read")

	t.Log(err)

	msg := err.Error()
	assert.Contains(t, msg, "https://",
		"scheme-predicate error text must mention the required https:// scheme")
	assert.Contains(t, msg, "TLS material",
		"scheme-predicate error text must mention the TLS material trigger")
}

// TestNewProvider_HTTPUpperCase_With_TLSMaterial_Rejected is the Phase
// 19c (QM3 AGE-379) belt-and-suspenders regression anchor for the
// case-insensitive scheme predicate. A byte-case-sensitive predicate
// previously allowed `HTTP://` to bypass the https-required check and
// reach ConfigureTLS with TLS material still attached. After the
// strings.ToLower wrap in Config.Validate() + the provider.go
// defensive mirror, both predicate sites reject any upper-case HTTP
// scheme paired with TLS material before any TLS filesystem read.
//
// Same mirror-isolation caveat as TestNewProvider_HTTP_With_TLSMaterial
// _Rejected — Validate() is called unconditionally before the mirror
// site, so this test cannot isolate the mirror from the primary. The
// mirror's independent coverage remains the Gate 11 two-hit rg
// assertion against the literal `"http://"` predicate.
func TestNewProvider_HTTPUpperCase_With_TLSMaterial_Rejected(t *testing.T) {
	cfg := Config{
		Address: "HTTP://openbao:8200",
		KV: KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: AuthConfig{
			Method: "token",
			Token: TokenAuthConfig{
				TokenFile: "/tmp/token",
			},
		},
		TLS: TLSConfig{
			CA: TLSCA{File: "/etc/ca.pem"},
		},
	}

	provider, err := NewProvider(cfg)
	assert.Nil(t, provider,
		"NewProvider must return a nil provider when the scheme predicate fires on an upper-case scheme")
	require.Error(t, err,
		"NewProvider must reject HTTP:// + TLS material before any TLS filesystem read")

	t.Log(err)

	msg := err.Error()
	assert.Contains(t, msg, "https://",
		"scheme-predicate error text must mention the required https:// scheme")
	assert.Contains(t, msg, "TLS material",
		"scheme-predicate error text must mention the TLS material trigger")
}
