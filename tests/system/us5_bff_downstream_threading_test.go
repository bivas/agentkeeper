//go:build system

package system

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	"github.com/stretchr/testify/require"
)

type downstreamCapture struct {
	mu      sync.Mutex
	headers http.Header
}

func (c *downstreamCapture) store(h http.Header) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.headers = h.Clone()
}

func (c *downstreamCapture) get() http.Header {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.headers.Clone()
}

func setupBFFDownstreamThreadingEnv(t *testing.T, devCfg identity.DevConfig) (*bffTestEnv, *downstreamCapture) {
	t.Helper()

	capture := &downstreamCapture{}
	adminSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/roles":
			capture.store(r.Header)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"roles":[]}`+"\n")
		case "/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"status":"healthy"}`+"\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(adminSrv.Close)

	logger := zap.NewNop()
	if devCfg.Enabled {
		identity.AnnounceDevOperator(logger, devCfg)
	}

	idCfg := identity.Config{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
		Dev:         devCfg,
	}
	metrics, err := identity.NewMetrics(metricNoop.Meter{})
	requireNoError(t, err)

	adminClient := dashboardadmin.NewClient(
		adminSrv.URL,
		5*time.Second,
		identity.DownstreamHeaders{
			NameHeader:  defaultOperatorNameHeader,
			EmailHeader: defaultOperatorEmailHeader,
		},
		logger,
		traceNoop.Tracer{},
		metricNoop.Meter{},
	)

	router := dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: identity.Mw(idCfg, logger, metrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler:       dashboardhttp.RolesHandler(adminClient),
		Readiness:          adminClient,
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffTestEnv{baseURL: srv.URL}, capture
}

// TestUS5_BFFDownstreamThreading verifies SC-002: operator identity from the BFF
// request is conveyed downstream on the client-admin roles call.
func TestUS5_BFFDownstreamThreading(t *testing.T) {
	t.Run("proxy_supplied_identity", func(t *testing.T) {
		env, capture := setupBFFDownstreamThreadingEnv(t, identity.DevConfig{Enabled: false})

		req, err := http.NewRequest(http.MethodGet, env.baseURL+"/api/roles", nil)
		require.NoError(t, err)
		withOperatorHeaders(req, "Alice Operator", "alice@example.com")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		got := capture.get()
		require.Equal(t, "Alice Operator", got.Get(defaultOperatorNameHeader))
		require.Equal(t, "alice@example.com", got.Get(defaultOperatorEmailHeader))
	})

	t.Run("synthetic_dev_operator", func(t *testing.T) {
		env, capture := setupBFFDownstreamThreadingEnv(t, identity.DevConfig{
			Enabled: true,
			Name:    devOperatorName,
			Email:   devOperatorEmail,
		})

		resp, err := http.Get(env.baseURL + "/api/roles")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		got := capture.get()
		require.Equal(t, devOperatorName, got.Get(defaultOperatorNameHeader))
		require.Equal(t, devOperatorEmail, got.Get(defaultOperatorEmailHeader))
	})
}
