package httpmw

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/operator"
)

func TestCorrelationID_GeneratesWhenAbsent(t *testing.T) {
	var ctxID string
	handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxID = operator.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/clients", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.NotEmpty(t, ctxID, "middleware should generate a correlation ID when none is supplied")
	assert.Equal(t, ctxID, rr.Header().Get(DefaultCorrelationIDHeader), "response should echo the correlation ID")
}

func TestCorrelationID_PropagatesExisting(t *testing.T) {
	const existing = "caller-supplied-correlation-id"
	var ctxID string
	handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxID = operator.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/clients", nil)
	req.Header.Set(DefaultCorrelationIDHeader, existing)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, existing, ctxID, "middleware should propagate the caller-supplied correlation ID")
	assert.Equal(t, existing, rr.Header().Get(DefaultCorrelationIDHeader))
}

func TestCorrelationID_FallsBackToRequestIDHeader(t *testing.T) {
	const requestID = "bff-revoke-req-001"
	var ctxID string
	handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxID = operator.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/abc", nil)
	req.Header.Set("X-Request-Id", requestID)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, requestID, ctxID, "when no X-Correlation-Id is supplied, fall back to the caller's X-Request-Id so callers using that older convention still correlate")
	assert.Equal(t, requestID, rr.Header().Get(DefaultCorrelationIDHeader))
}

func TestCorrelationID_PrefersCorrelationIDHeaderOverRequestID(t *testing.T) {
	const correlationID = "explicit-correlation-id"
	var ctxID string
	handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxID = operator.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/abc", nil)
	req.Header.Set(DefaultCorrelationIDHeader, correlationID)
	req.Header.Set("X-Request-Id", "unrelated-request-id")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, correlationID, ctxID)
}

func TestCorrelationID_RegeneratesWhenInvalid(t *testing.T) {
	invalid := strings.Repeat("x", maxOperatorValueLen+1)
	var ctxID string
	handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxID = operator.CorrelationIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1/clients", nil)
	req.Header.Set(DefaultCorrelationIDHeader, invalid)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.NotEqual(t, invalid, ctxID, "an over-long header value must not be trusted verbatim")
	assert.NotEmpty(t, ctxID)
}

func TestCorrelationID_BlankValueFallsBack(t *testing.T) {
	t.Run("X-Correlation-Id whitespace only", func(t *testing.T) {
		const blank = "   "
		var ctxID string
		handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctxID = operator.CorrelationIDFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/v1/clients", nil)
		req.Header.Set(DefaultCorrelationIDHeader, blank)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		assert.NotEqual(t, blank, ctxID, "whitespace-only X-Correlation-Id must not be trusted verbatim")
		assert.NotEmpty(t, ctxID)
		_, err := uuid.Parse(ctxID)
		require.NoError(t, err, "whitespace-only X-Correlation-Id must fall back to a freshly generated UUID")
	})

	t.Run("X-Request-Id whitespace only", func(t *testing.T) {
		const blank = "   "
		var ctxID string
		handler := CorrelationID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctxID = operator.CorrelationIDFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/v1/sessions/abc", nil)
		req.Header.Set("X-Request-Id", blank)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		assert.NotEqual(t, blank, ctxID, "whitespace-only X-Request-Id must not be trusted verbatim")
		assert.NotEmpty(t, ctxID)
		_, err := uuid.Parse(ctxID)
		require.NoError(t, err, "whitespace-only X-Request-Id must fall back to a freshly generated UUID")
	})
}
