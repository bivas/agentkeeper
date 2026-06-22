//go:build system

package system

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
)

// bffUsersTestEnv holds a full Users-slice system-test stack:
// Postgres-backed client-admin + session-manager (with API keys) + dashboard-api.
type bffUsersTestEnv struct {
	adminURL   string
	sessionURL string
	bffURL     string
	auditDir   string
}

// setupBFFUsersTestEnv boots Postgres, client-admin, session-manager, and dashboard-api
// via Testcontainers-backed dependencies and an httptest BFF router.
func setupBFFUsersTestEnv(t *testing.T) *bffUsersTestEnv {
	t.Helper()

	akEnv := setupSessionAPIKeyTestEnv(t)
	router := setupBFFUsersRouter(t, akEnv.adminURL, akEnv.sessionURL, identity.DevConfig{Enabled: false})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffUsersTestEnv{
		adminURL:   akEnv.adminURL,
		sessionURL: akEnv.sessionURL,
		bffURL:     srv.URL,
		auditDir:   akEnv.auditDir,
	}
}

func setupBFFUsersRouter(t *testing.T, adminBaseURL, _ string, devCfg identity.DevConfig) http.Handler {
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

func (e *bffUsersTestEnv) auditEventCount(t *testing.T) int {
	t.Helper()
	return len(readAuditEventsFromDir(t, e.auditDir))
}

func (e *bffUsersTestEnv) getWithOperator(t *testing.T, path, name, email string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.bffURL+path, nil)
	requireNoError(t, err)
	withOperatorHeaders(req, name, email)

	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

func (e *bffUsersTestEnv) postJSONWithOperator(t *testing.T, path string, body any, name, email string) *http.Response {
	t.Helper()
	data, err := json.Marshal(body)
	requireNoError(t, err)

	req, err := http.NewRequest(http.MethodPost, e.bffURL+path, bytes.NewReader(data))
	requireNoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	withOperatorHeaders(req, name, email)

	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

func (e *bffUsersTestEnv) deleteWithOperator(t *testing.T, path, name, email string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.bffURL+path, nil)
	requireNoError(t, err)
	withOperatorHeaders(req, name, email)

	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

func drainResponseBody(t *testing.T, resp *http.Response) {
	t.Helper()
	_, err := io.Copy(io.Discard, resp.Body)
	requireNoError(t, err)
	resp.Body.Close()
}
