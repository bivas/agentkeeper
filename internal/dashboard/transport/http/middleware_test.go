package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// TestBodyCaptureRecorder_CapturesWhenNotSuppressed verifies that the recorder
// buffers response body bytes when suppression is not active.
func TestBodyCaptureRecorder_CapturesWhenNotSuppressed(t *testing.T) {
	policy := &bodyLoggingPolicy{suppressed: false}
	rr := httptest.NewRecorder()
	rec := &bodyCaptureRecorder{
		statusRecorder: statusRecorder{ResponseWriter: rr, statusCode: http.StatusOK},
		policy:         policy,
	}

	n, err := rec.Write([]byte("hello world"))
	require.NoError(t, err)
	assert.Equal(t, 11, n)
	assert.Equal(t, "hello world", string(rec.body))
	assert.Equal(t, "hello world", rr.Body.String())
}

// TestBodyCaptureRecorder_SkipsCaptureWhenSuppressed verifies that the recorder
// passes bytes through to the underlying writer but does NOT buffer them when
// suppressed — defence-in-depth for secret-bearing routes (S1 / FR-013).
func TestBodyCaptureRecorder_SkipsCaptureWhenSuppressed(t *testing.T) {
	policy := &bodyLoggingPolicy{suppressed: true}
	rr := httptest.NewRecorder()
	rec := &bodyCaptureRecorder{
		statusRecorder: statusRecorder{ResponseWriter: rr, statusCode: http.StatusOK},
		policy:         policy,
	}

	secret := "raw-api-key-supersecret"
	n, err := rec.Write([]byte(secret))
	require.NoError(t, err)
	assert.Equal(t, len(secret), n)
	assert.Empty(t, rec.body, "recorder must not buffer secret body bytes")
	assert.Equal(t, secret, rr.Body.String(), "bytes must still reach the underlying ResponseWriter")
}

// TestBodyCaptureRecorder_SkipsCaptureOnLateSuppressionSet verifies that suppression
// set *after* recorder creation (as happens when WithSuppressBodyLogging runs inside
// RequestLogging's next.ServeHTTP) is honoured on each Write call.
func TestBodyCaptureRecorder_SkipsCaptureOnLateSuppressionSet(t *testing.T) {
	policy := &bodyLoggingPolicy{suppressed: false}
	rr := httptest.NewRecorder()
	rec := &bodyCaptureRecorder{
		statusRecorder: statusRecorder{ResponseWriter: rr, statusCode: http.StatusOK},
		policy:         policy,
	}

	// Simulate WithSuppressBodyLogging firing before the handler writes.
	policy.suppressed = true

	secret := "raw-credential-secret"
	n, err := rec.Write([]byte(secret))
	require.NoError(t, err)
	assert.Equal(t, len(secret), n)
	assert.Empty(t, rec.body, "late suppression must prevent capture")
}

// TestWithSuppressBodyLogging_SetsPolicy verifies that the middleware correctly
// sets the body logging policy to suppressed in the request context.
func TestWithSuppressBodyLogging_SetsPolicy(t *testing.T) {
	var capturedPolicy *bodyLoggingPolicy

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPolicy, _ = r.Context().Value(bodyLoggingPolicyKey{}).(*bodyLoggingPolicy)
		w.WriteHeader(http.StatusOK)
	})

	policy := &bodyLoggingPolicy{}
	req := httptest.NewRequest(http.MethodPost, "/api/users/c1/api-keys", nil)
	req = req.WithContext(context.WithValue(req.Context(), bodyLoggingPolicyKey{}, policy))

	WithSuppressBodyLogging(inner).ServeHTTP(httptest.NewRecorder(), req)

	require.NotNil(t, capturedPolicy)
	assert.True(t, capturedPolicy.suppressed)
}

// TestRequestLogging_SuppressedRouteBodyNotLogged verifies the full pipeline:
// RequestLogging wraps WithSuppressBodyLogging → handler. The log entry must
// not contain request_body or response_body fields for suppressed routes.
func TestRequestLogging_SuppressedRouteBodyNotLogged(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	secret := `{"key":"supersecret-value"}`
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(secret))
	})

	// Build the same chain as the router: RequestLogging → WithSuppressBodyLogging → handler.
	chain := RequestLogging(logger)(WithSuppressBodyLogging(handler))

	req := httptest.NewRequest(http.MethodPost, "/api/users/c1/api-keys", strings.NewReader(`{"ttl":3600}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	chain.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	assert.Equal(t, secret, rr.Body.String(), "secret must still reach the client")

	require.Equal(t, 1, logs.Len(), "exactly one log entry expected")
	entry := logs.All()[0]

	for _, f := range entry.Context {
		assert.NotEqual(t, "request_body", f.Key, "request_body must not appear in log for suppressed route")
		assert.NotEqual(t, "response_body", f.Key, "response_body must not appear in log for suppressed route")
	}
}

// TestRequestLogging_UnsuppressedRouteBodyLogged verifies that non-secret
// routes DO include request_body and response_body in the log entry.
func TestRequestLogging_UnsuppressedRouteBodyLogged(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	chain := RequestLogging(logger)(handler)

	req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"name":"alice"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	chain.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]

	keys := make(map[string]bool)
	for _, f := range entry.Context {
		keys[f.Key] = true
	}
	assert.True(t, keys["request_body"], "request_body should appear for non-suppressed route")
	assert.True(t, keys["response_body"], "response_body should appear for non-suppressed route")
}
