package http

import (
	"bytes"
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

	"github.com/bivas/agentkeeper/pkg/operator"
)

func TestRequestIDMiddleware_GeneratesID(t *testing.T) {
	var captured string
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Header.Get("X-Request-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.NotEmpty(t, captured, "middleware should generate a request ID")
	assert.Equal(t, captured, rr.Header().Get("X-Request-Id"), "response should echo the request ID")
}

func TestRequestIDMiddleware_PropagatesExisting(t *testing.T) {
	existing := "test-req-id-123"
	var captured string
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Header.Get("X-Request-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("X-Request-Id", existing)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, existing, captured, "middleware should propagate existing request ID")
	assert.Equal(t, existing, rr.Header().Get("X-Request-Id"))
}

func TestRequestLogging_LogsRequestAndResponse(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	handler := RequestLogging(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions/abc", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.GreaterOrEqual(t, logs.Len(), 1)
	entry := logs.All()[0]
	assert.Equal(t, "http.request", entry.Message)

	fieldMap := make(map[string]any)
	for _, f := range entry.Context {
		fieldMap[f.Key] = f.Interface
	}
	assert.Contains(t, fieldMap, "method")
	assert.Contains(t, fieldMap, "path")
	assert.Contains(t, fieldMap, "status")
	assert.Contains(t, fieldMap, "duration_ms")
}

func TestPanicRecovery_CatchesPanic(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	logger := zap.New(core)

	handler := PanicRecovery(logger)(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("something went wrong")
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	assert.NotPanics(t, func() {
		handler.ServeHTTP(rr, req)
	})

	assert.Equal(t, http.StatusInternalServerError, rr.Code)

	require.GreaterOrEqual(t, logs.Len(), 1)
	assert.Equal(t, "http.panic_recovered", logs.All()[0].Message)
}

func TestPanicRecovery_IncludesStackTrace(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	logger := zap.New(core)

	handler := PanicRecovery(logger)(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("stack trace test")
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()

	assert.NotPanics(t, func() {
		handler.ServeHTTP(rr, req)
	})

	require.GreaterOrEqual(t, logs.Len(), 1)
	entry := logs.All()[0]

	fieldMap := make(map[string]any)
	for _, f := range entry.Context {
		fieldMap[f.Key] = f.Interface
	}
	assert.Contains(t, fieldMap, "stacktrace", "panic log must include a stacktrace field")
	_ = rr
}

func TestPanicRecovery_NoEffect_WhenNoPanic(t *testing.T) {
	core, _ := observer.New(zap.ErrorLevel)
	logger := zap.New(core)

	handler := PanicRecovery(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "ok", rr.Body.String())
}

func TestStatusRecorder_CapturesStatusCode(t *testing.T) {
	rr := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rr, statusCode: http.StatusOK}

	sr.WriteHeader(http.StatusNotFound)
	_, _ = sr.Write([]byte("not found"))

	assert.Equal(t, http.StatusNotFound, sr.statusCode)
	assert.Equal(t, "not found", rr.Body.String())
}

func TestStatusRecorder_DefaultsTo200(t *testing.T) {
	rr := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rr, statusCode: http.StatusOK}

	_, _ = sr.Write([]byte("ok"))

	assert.Equal(t, http.StatusOK, sr.statusCode)
}

func TestRequestIDMiddleware_RejectsControlChars(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{"newline", "req-id-with\nnewline"},
		{"carriage_return", "req-id-with\rreturn"},
		{"null_byte", "req-id-with\x00null"},
		{"tab", "req-id-with\ttab"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var captured string
			handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured = r.Header.Get("X-Request-Id")
				w.WriteHeader(http.StatusOK)
			}))

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
			require.NoError(t, err)
			req.Header.Set("X-Request-Id", tc.value)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			assert.NotEqual(t, tc.value, captured, "control-char ID should be replaced")
			assert.NotEmpty(t, captured, "a new UUID should be generated")
			assert.Len(t, captured, 36, "generated value should be a UUID")
		})
	}
}

func TestRequestIDMiddleware_RejectsOverlongID(t *testing.T) {
	longID := strings.Repeat("a", 129)

	var captured string
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Header.Get("X-Request-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("X-Request-Id", longID)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.NotEqual(t, longID, captured, "overlong ID should be replaced")
	assert.Len(t, captured, 36, "generated value should be a UUID")
	_ = rr
}

func TestRequestIDMiddleware_AcceptsValidAlphanumeric(t *testing.T) {
	validID := "abc-123-XYZ-456"
	var captured string
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Header.Get("X-Request-Id")
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("X-Request-Id", validID)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, validID, captured, "valid alphanumeric ID should be propagated")
	_ = rr
}

func TestRequestLogging_IncludesRequestID(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	inner := RequestLogging(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	handler := RequestID(inner)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/sessions", bytes.NewBufferString(`{}`))
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.GreaterOrEqual(t, logs.Len(), 1)
	fieldMap := make(map[string]any)
	for _, f := range logs.All()[0].Context {
		fieldMap[f.Key] = f.Interface
	}
	assert.Contains(t, fieldMap, "request_id")
}

func TestOperatorIdentity_StoresIdentityWhenPresent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	var got operator.Identity
	var ok bool
	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = operator.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "alice")
	req.Header.Set(emailHeader, "alice@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "alice", got.Name)
	assert.Equal(t, "alice@example.com", got.Email)
}

func TestOperatorIdentity_TreatsBlankAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "")
	req.Header.Set(emailHeader, "")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_TreatsWhitespaceAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "  ")
	req.Header.Set(emailHeader, "\t")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

// --- T032 (US2): blank/whitespace headers yield system attribution downstream ---

func TestOperatorIdentity_BlankHeaders_YieldsSystemAttribution(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := operator.FromContext(r.Context())
		assert.False(t, ok, "blank headers must not store identity")
		actorType, actorID, actorName := identity.Attribution()
		assert.Equal(t, "system", actorType)
		assert.Equal(t, "system", actorID)
		assert.Empty(t, actorName)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "")
	req.Header.Set(emailHeader, "")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_WhitespaceHeaders_YieldsSystemAttribution(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := operator.FromContext(r.Context())
		assert.False(t, ok, "whitespace headers must not store identity")
		actorType, actorID, actorName := identity.Attribution()
		assert.Equal(t, "system", actorType)
		assert.Equal(t, "system", actorID)
		assert.Empty(t, actorName)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "   ")
	req.Header.Set(emailHeader, "\t\n")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_TreatsNonPrintableAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "alice\x01bob")
	req.Header.Set(emailHeader, "bad\x00value")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_TreatsOverlongAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, strings.Repeat("a", 129))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_CaseInsensitiveHeaderName(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	var got operator.Identity
	var ok bool
	handler := OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = operator.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("x-agentkeeper-operator-name", "alice")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "alice", got.Name)
}

func TestRequestLogging_IncludesOperatorFields(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	inner := RequestLogging(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	handler := OperatorIdentity("X-Agentkeeper-Operator-Name", "X-Agentkeeper-Operator-Email")(inner)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/sessions", nil)
	require.NoError(t, err)
	req.Header.Set("X-Agentkeeper-Operator-Name", "alice")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.GreaterOrEqual(t, logs.Len(), 1)
	for _, f := range logs.All()[0].Context {
		switch f.Key {
		case "operator_present":
			assert.Equal(t, zapcore.BoolType, f.Type)
			assert.Equal(t, int64(1), f.Integer)
		case "operator_name":
			assert.Equal(t, "alice", f.String)
		}
	}
}
