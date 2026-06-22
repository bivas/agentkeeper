//go:build system

package system

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
)

// bffTestEnv holds an httptest-backed dashboard-api router wired against a
// real client-admin backed by PostgreSQL (for later stories that call upstream).
type bffTestEnv struct {
	admin   *adminTestEnv
	baseURL string
}

func setupBFFTestEnv(t *testing.T) *bffTestEnv {
	t.Helper()

	admin := setupAdminTestEnv(t)
	logger := zap.NewNop()

	idCfg := identity.Config{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
	}
	metrics, err := identity.NewMetrics(metricNoop.Meter{})
	requireNoError(t, err)

	router := dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: identity.Mw(idCfg, logger, metrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = fmt.Fprintf(w, `{"error":"not_implemented","message":"roles handler not wired"}`+"\n")
		}),
		Readiness: &bffAlwaysReadyChecker{},
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffTestEnv{
		admin:   admin,
		baseURL: srv.URL,
	}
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
