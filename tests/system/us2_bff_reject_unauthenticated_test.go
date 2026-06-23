//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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

type bffRejectTestEnv struct {
	baseURL    string
	adminCalls *atomic.Int32
}

func setupBFFRejectTestEnv(t *testing.T) *bffRejectTestEnv {
	t.Helper()

	var adminCalls atomic.Int32
	adminStandIn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		adminCalls.Add(1)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"roles":[]}` + "\n"))
	}))
	t.Cleanup(adminStandIn.Close)

	logger := zap.NewNop()
	idCfg := identity.Config{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
		Dev:         identity.DevConfig{Enabled: false},
	}
	metrics, err := identity.NewMetrics(metricNoop.Meter{})
	requireNoError(t, err)

	adminClient := dashboardadmin.NewClient(
		adminStandIn.URL,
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
		Readiness:          &bffAlwaysReadyChecker{},
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffRejectTestEnv{
		baseURL:    srv.URL,
		adminCalls: &adminCalls,
	}
}

func assertUnauthorizedEnvelope(t *testing.T, resp *http.Response) {
	t.Helper()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	require.Equal(t, "application/json; charset=utf-8", resp.Header.Get("Content-Type"))

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Equal(t, "unauthorized", body["error"])
	require.Equal(t, "operator identity required", body["message"])
}

// TestUS2_BFFRejectUnauthenticated verifies SC-001: in production mode, identity-less
// /api/me and /api/roles requests are rejected with 401 and client-admin receives no call.
func TestUS2_BFFRejectUnauthenticated(t *testing.T) {
	env := setupBFFRejectTestEnv(t)

	t.Run("identity_less_api_me", func(t *testing.T) {
		resp, err := http.Get(env.baseURL + "/api/me")
		require.NoError(t, err)
		defer resp.Body.Close()
		assertUnauthorizedEnvelope(t, resp)
	})

	t.Run("identity_less_api_roles", func(t *testing.T) {
		resp, err := http.Get(env.baseURL + "/api/roles")
		require.NoError(t, err)
		defer resp.Body.Close()
		assertUnauthorizedEnvelope(t, resp)
	})

	t.Run("whitespace_only_identity_api_roles", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, env.baseURL+"/api/roles", nil)
		require.NoError(t, err)
		withOperatorHeaders(req, "   ", "")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		assertUnauthorizedEnvelope(t, resp)
	})

	require.Equal(t, int32(0), env.adminCalls.Load(), "client-admin stand-in must receive zero calls")
}
