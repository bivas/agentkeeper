//go:build system

package system

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardservice "github.com/bivas/agentkeeper/internal/dashboard/service"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	dashboardsession "github.com/bivas/agentkeeper/internal/dashboard/upstream/session"
	"github.com/bivas/agentkeeper/pkg/audit"
)

// bffUsersTestEnv holds a full Users-slice system-test stack:
// Postgres-backed client-admin + session-manager (with API keys) + dashboard-api.
type bffUsersTestEnv struct {
	adminURL    string
	sessionURL  string
	bffURL      string
	auditDir    string
	adminPool   *pgxpool.Pool
	sessionPool *pgxpool.Pool
}

// setupBFFUsersTestEnv boots Postgres, client-admin, session-manager, and dashboard-api
// via Testcontainers-backed dependencies and an httptest BFF router.
func setupBFFUsersTestEnv(t *testing.T) *bffUsersTestEnv {
	t.Helper()

	akEnv := setupSessionAPIKeyTestEnv(t)
	router := setupBFFUsersRouter(t, akEnv.adminURL, akEnv.sessionURL, akEnv.auditDir, identity.DevConfig{Enabled: false}, zap.NewNop())

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffUsersTestEnv{
		adminURL:    akEnv.adminURL,
		sessionURL:  akEnv.sessionURL,
		bffURL:      srv.URL,
		auditDir:    akEnv.auditDir,
		adminPool:   akEnv.adminPool,
		sessionPool: akEnv.sessionPool,
	}
}

func setupBFFUsersRouter(t *testing.T, adminBaseURL, sessionURL, auditDir string, devCfg identity.DevConfig, logger *zap.Logger) http.Handler {
	t.Helper()

	if logger == nil {
		logger = zap.NewNop()
	}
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

	sessionClient := dashboardsession.NewClient(
		sessionURL,
		5*time.Second,
		dashboardsession.CountConfig{
			Lookback: 720 * time.Hour,
			Window:   168 * time.Hour,
			MaxPages: 20,
		},
		identity.DownstreamHeaders{
			NameHeader:  defaultOperatorNameHeader,
			EmailHeader: defaultOperatorEmailHeader,
		},
		logger,
		traceNoop.Tracer{},
		metricNoop.Meter{},
	)

	bffAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: true,
	}, logger)
	requireNoError(t, err)
	t.Cleanup(func() { _ = bffAuditor.Close(context.Background()) })

	usersSvc := dashboardservice.NewUsersService(
		adminClient,
		sessionClient,
		fileAuditEmitter{auditor: bffAuditor},
		dashboardservice.UsersServiceConfig{
			ActiveSessionCountLookback: 720 * time.Hour,
			ActiveSessionCountWindow:   168 * time.Hour,
			ActiveSessionCountMaxPages: 20,
		},
		metricNoop.Meter{},
	)

	return dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: identity.Mw(idCfg, logger, metrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler:       dashboardhttp.RolesHandler(adminClient),
		UsersHandler:       dashboardhttp.NewUsersHandler(usersSvc),
		Readiness:          adminClient,
	})
}

type fileAuditEmitter struct {
	auditor audit.Auditor
}

func (e fileAuditEmitter) Emit(ctx context.Context, event audit.Event) {
	_, _ = e.auditor.Write(ctx, event)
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

func (e *bffUsersTestEnv) postJSONAdmin(t *testing.T, path string, body any) *http.Response {
	t.Helper()
	data, err := json.Marshal(body)
	requireNoError(t, err)
	resp, err := http.Post(e.adminURL+path, "application/json", bytes.NewReader(data))
	requireNoError(t, err)
	return resp
}

func (e *bffUsersTestEnv) getAdmin(t *testing.T, path string) *http.Response {
	t.Helper()
	resp, err := http.Get(e.adminURL + path)
	requireNoError(t, err)
	return resp
}

func (e *bffUsersTestEnv) deleteAdmin(t *testing.T, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.adminURL+path, nil)
	requireNoError(t, err)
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
