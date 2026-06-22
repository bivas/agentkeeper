//go:build system

package system

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
)

// bffTestEnv holds an httptest-backed dashboard-api router wired against a
// real client-admin backed by PostgreSQL (for later stories that call upstream).
type bffTestEnv struct {
	admin   *adminTestEnv
	baseURL string
}

func setupBFFRouter(t *testing.T, adminBaseURL string, devCfg identity.DevConfig) http.Handler {
	t.Helper()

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
		adminBaseURL,
		5*time.Second,
		identity.DownstreamHeaders{
			NameHeader:  defaultOperatorNameHeader,
			EmailHeader: defaultOperatorEmailHeader,
		},
		logger,
		traceNoop.Tracer{},
		metricNoop.Meter{},
	)

	return dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: identity.Mw(idCfg, logger, metrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler:       dashboardhttp.RolesHandler(adminClient),
		Readiness:          adminClient,
	})
}

func setupBFFTestEnv(t *testing.T) *bffTestEnv {
	t.Helper()

	admin := setupAdminTestEnv(t)
	router := setupBFFRouter(t, admin.baseURL, identity.DevConfig{Enabled: false})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffTestEnv{
		admin:   admin,
		baseURL: srv.URL,
	}
}

func setupBFFWithAdminURL(t *testing.T, adminBaseURL string) *bffTestEnv {
	t.Helper()

	router := setupBFFRouter(t, adminBaseURL, identity.DevConfig{Enabled: false})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffTestEnv{baseURL: srv.URL}
}

func (e *bffTestEnv) getWithOperator(t *testing.T, path, name, email string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.baseURL+path, nil)
	requireNoError(t, err)
	withOperatorHeaders(req, name, email)

	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

type bffAlwaysReadyChecker struct{}

func (bffAlwaysReadyChecker) Check(_ context.Context) error {
	return nil
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
