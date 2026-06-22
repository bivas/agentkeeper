package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/httpmw"
)

func TestNewRouter_MiddlewareChainAndRoutes(t *testing.T) {
	identityCalled := false
	identityMw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identityCalled = true
			require.NotEmpty(t, r.Header.Get(headerRequestID), "RequestID middleware must run before identity")
			next.ServeHTTP(w, r)
		})
	}

	meCalled := false
	rolesCalled := false

	router := NewRouter(RouterDeps{
		Logger:             zap.NewNop(),
		IdentityMiddleware: identityMw,
		MeHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			meCalled = true
			writeJSON(w, http.StatusOK, map[string]string{"route": "me"})
		}),
		RolesHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			rolesCalled = true
			writeJSON(w, http.StatusOK, map[string]string{"route": "roles"})
		}),
		Readiness: &fakeReadinessChecker{err: nil},
	})

	t.Run("me", func(t *testing.T) {
		identityCalled = false
		meCalled = false
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.True(t, identityCalled)
		assert.True(t, meCalled)
		assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))
		assert.NotEmpty(t, rr.Header().Get(headerRequestID))
	})

	t.Run("roles", func(t *testing.T) {
		identityCalled = false
		rolesCalled = false
		req := httptest.NewRequest(http.MethodGet, "/api/roles", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.True(t, identityCalled)
		assert.True(t, rolesCalled)
		assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))
	})

	t.Run("healthz", func(t *testing.T) {
		identityCalled = false
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.False(t, identityCalled, "health probes must bypass identity middleware")
		assert.Contains(t, rr.Body.String(), `"status":"healthy"`)
	})

	t.Run("readyz", func(t *testing.T) {
		identityCalled = false
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.False(t, identityCalled, "readiness probes must bypass identity middleware")
		assert.Contains(t, rr.Body.String(), `"status":"ready"`)
	})
}

func TestNewRouter_UnknownRoute404(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))
	assert.Contains(t, rr.Body.String(), `"error":"not_found"`)
}

func TestNewRouter_WrongMethod405(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodPost, "/api/me", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rr.Code)
	assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))
	assert.Contains(t, rr.Body.String(), `"error":"method_not_allowed"`)
}

func TestNewRouter_HealthProbesBypassProductionIdentity(t *testing.T) {
	metrics, err := identity.NewMetrics(noop.Meter{})
	require.NoError(t, err)

	prodCfg := identity.Config{
		NameHeader:  httpmw.DefaultOperatorNameHeader,
		EmailHeader: httpmw.DefaultOperatorEmailHeader,
		Dev:         identity.DevConfig{Enabled: false},
	}

	router := NewRouter(RouterDeps{
		Logger:             zap.NewNop(),
		IdentityMiddleware: identity.Mw(prodCfg, zap.NewNop(), metrics),
		MeHandler:          http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		RolesHandler:       http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		Readiness:          &fakeReadinessChecker{err: nil},
	})

	t.Run("healthz without headers returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), `"status":"healthy"`)
	})

	t.Run("readyz without headers returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), `"status":"ready"`)
	})

	t.Run("api without headers returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), `"error":"unauthorized"`)
	})
}

func newTestRouter() http.Handler {
	return NewRouter(RouterDeps{
		Logger:             zap.NewNop(),
		IdentityMiddleware: func(next http.Handler) http.Handler { return next },
		MeHandler:          http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		RolesHandler:       http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		Readiness:          &fakeReadinessChecker{err: nil},
	})
}
