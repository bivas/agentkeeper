package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestNewRouter_OTelHTTPMiddleware(t *testing.T) {
	h := newTestHandler()
	hh := NewHealthHandler(&mockDBPinger{})
	router := NewRouter(h, hh, zap.NewNop())

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	// otelhttp middleware sets the Traceparent header when trace context propagation
	// is active. With noop providers, we verify the middleware doesn't break
	// request handling and routes still respond correctly.
}
