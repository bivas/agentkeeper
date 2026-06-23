//go:build system

package system

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	admincache "github.com/bivas/agentkeeper/internal/admin/cache"
	adminpg "github.com/bivas/agentkeeper/internal/admin/postgres"
	adminsvc "github.com/bivas/agentkeeper/internal/admin/service"
	admintransport "github.com/bivas/agentkeeper/internal/admin/transport/http"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardsessions "github.com/bivas/agentkeeper/internal/dashboard/sessions"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	"github.com/bivas/agentkeeper/internal/session/domain"
	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
	"github.com/bivas/agentkeeper/internal/session/registry"
	sessionsvc "github.com/bivas/agentkeeper/internal/session/service"
	sessiontransport "github.com/bivas/agentkeeper/internal/session/transport/http"
	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type bffGroupedSessionsEnv struct {
	bffURL      string
	adminURL    string
	sessionURL  string
	auditDirs   []string
	auditor     *auditorcontainer.AuditorContainer
	sessionPool *pgxpool.Pool
	clients     map[string]adminClientResp
}

type bffGroupedSessionsPage struct {
	Groups     []bffClientSessionGroup `json:"groups"`
	NextCursor string                  `json:"nextCursor"`
}

type bffClientSessionGroup struct {
	ClientID          string `json:"clientId"`
	ClientName        string `json:"clientName"`
	SessionCount      int    `json:"sessionCount"`
	EarliestCreatedAt string `json:"earliestCreatedAt"`
	LatestExpiresAt   string `json:"latestExpiresAt"`
	LatestActivityAt  string `json:"latestActivityAt"`
	LatestRotationAt  string `json:"latestRotationAt"`
}

func setupBFFGroupedSessionsEnv(t *testing.T) *bffGroupedSessionsEnv {
	t.Helper()
	ctx := context.Background()
	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	adminPG, adminConnStr := startPostgresContainer(t, ctx, "agentkeeper_bff_sess_admin")
	t.Cleanup(func() { _ = adminPG.Terminate(ctx) })
	require.NoError(t, adminpg.RunMigrations("pgx5"+adminConnStr[len("postgres"):]))
	adminPool, err := pgxpool.New(ctx, adminConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { adminPool.Close() })

	sessionPG, sessionConnStr := startPostgresContainer(t, ctx, "agentkeeper_bff_sess_sm")
	t.Cleanup(func() { _ = sessionPG.Terminate(ctx) })
	require.NoError(t, sessionpg.RunMigrations(sessionConnStr))
	sessionPool, err := pgxpool.New(ctx, sessionConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { sessionPool.Close() })

	auditDir := t.TempDir()
	auditDirs := []string{auditDir}

	fileAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     auditDir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileAuditor.Close(ctx) })

	clientRepo, err := adminpg.NewClientRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	roleRepo, err := adminpg.NewRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	clientRoleRepo, err := adminpg.NewClientRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	pathRuleRepo, err := adminpg.NewPathRuleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	adminAuditEmitter, err := adminsvc.NewAuditEmitter(fileAuditor, "client-admin", logger, meter, tracer)
	require.NoError(t, err)
	authzCache, err := admincache.New(30*time.Second, 0, meter)
	require.NoError(t, err)
	clientSvc, err := adminsvc.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, adminAuditEmitter, authzCache, logger, meter)
	require.NoError(t, err)
	roleSvc := adminsvc.NewRoleService(roleRepo, logger)
	authzSvc, err := adminsvc.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	require.NoError(t, err)
	adminHandler := admintransport.NewHandler(clientSvc, roleSvc, authzSvc, adminPool, logger)
	adminRouter := admintransport.NewRouter(adminHandler, logger, "", "")
	adminSrv := httptest.NewServer(adminRouter)
	t.Cleanup(adminSrv.Close)

	sessionRepo, err := sessionpg.NewSessionRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	sessionAuditEmitter, err := sessionsvc.NewAuditEmitter(fileAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)
	authenticator := sessionsvc.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)
	sessionSvc, err := sessionsvc.NewSessionService(
		sessionRepo, credRepo, authenticator, registryClient, nil,
		sessionAuditEmitter, logger, meter, tracer, time.Hour,
	)
	require.NoError(t, err)
	credSvc := sessionsvc.NewCredentialService(credRepo)
	sessionHandler := sessiontransport.NewHandler(sessionSvc, credSvc, nil, logger)
	sessionHealth := sessiontransport.NewHealthHandler(sessionPool, false)
	sessionRouter := sessiontransport.NewRouter(sessionHandler, sessionHealth, logger, "", "")
	sessionSrv := httptest.NewServer(sessionRouter)
	t.Cleanup(sessionSrv.Close)

	downstreamHeaders := identity.DownstreamHeaders{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
	}
	sessionsSvc := dashboardsessions.NewService(dashboardsessions.ServiceDeps{
		Lister: dashboardsessions.NewSessionListerClient(dashboardsessions.NewDownstreamClientConfig(
			sessionSrv.URL, 5*time.Second, logger, tracer, meter, downstreamHeaders,
		)),
		Namer: dashboardsessions.NewClientNamerClient(dashboardsessions.NewDownstreamClientConfig(
			adminSrv.URL, 2*time.Second, logger, tracer, meter, downstreamHeaders,
		)),
		Config: dashboardsessions.ServiceConfig{
			DefaultWindow:       7 * 24 * time.Hour,
			DefaultGroupLimit:   50,
			MaxGroupLimit:       200,
			DownstreamPageLimit: 50,
		},
	})

	idCfg := identity.Config{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
	}
	metrics, err := identity.NewMetrics(meter)
	require.NoError(t, err)

	adminClient := dashboardadmin.NewClient(
		adminSrv.URL,
		5*time.Second,
		downstreamHeaders,
		logger,
		tracer,
		meter,
	)

	router := dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: identity.Mw(idCfg, logger, metrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler:       dashboardhttp.RolesHandler(adminClient),
		Readiness:          bffAlwaysReadyChecker{},
		APIRouteRegistrar: func(r chi.Router) {
			dashboardsessions.RegisterRoutes(r, sessionsSvc)
		},
	})
	bffSrv := httptest.NewServer(router)
	t.Cleanup(bffSrv.Close)

	env := &bffGroupedSessionsEnv{
		bffURL:      bffSrv.URL,
		adminURL:    adminSrv.URL,
		sessionURL:  sessionSrv.URL,
		auditDirs:   auditDirs,
		auditor:     auditorC,
		sessionPool: sessionPool,
		clients:     make(map[string]adminClientResp),
	}

	adminEnv := &adminTestEnv{baseURL: adminSrv.URL, auditDir: auditDir, pool: adminPool}
	for _, name := range []string{"alpha-svc", "beta-svc", "gamma-svc"} {
		env.clients[name] = createTestClient(t, adminEnv, name)
	}

	return env
}

func (e *bffGroupedSessionsEnv) seedActiveSession(t *testing.T, clientID uuid.UUID, createdAt time.Time) {
	t.Helper()
	id := uuid.New()
	tokenHash := strings.ReplaceAll(id.String()+uuid.New().String(), "-", "")
	_, err := e.sessionPool.Exec(context.Background(),
		`INSERT INTO sessions (id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, clientID, tokenHash, string(domain.SessionStatusActive),
		createdAt, createdAt.Add(2*time.Hour), createdAt.Add(30*time.Minute), nil,
	)
	require.NoError(t, err)
}

func (e *bffGroupedSessionsEnv) getGroupedSessions(t *testing.T, query string) bffGroupedSessionsPage {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.bffURL+"/api/sessions"+query, nil)
	require.NoError(t, err)
	withOperatorHeaders(req, "Session Viewer", "viewer@example.com")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	if resp.StatusCode != http.StatusOK {
		body := readBody(t, resp.Body)
		resp.Body.Close()
		t.Fatalf("unexpected status %d: %s", resp.StatusCode, body)
	}
	return decodeBody[bffGroupedSessionsPage](t, resp)
}

func readBody(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	require.NoError(t, err)
	return string(b)
}

func snapshotAuditJSONL(t *testing.T, dirs []string) []byte {
	t.Helper()
	var files []string
	for _, dir := range dirs {
		matches, err := filepath.Glob(filepath.Join(dir, "audit-*.jsonl"))
		require.NoError(t, err)
		files = append(files, matches...)
	}
	sort.Strings(files)

	var buf strings.Builder
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		buf.Write(raw)
	}
	return []byte(buf.String())
}

func TestUS1_BFFGroupedSessions(t *testing.T) {
	env := setupBFFGroupedSessionsEnv(t)

	now := time.Now().UTC().Truncate(time.Second)
	windowStart := now.Add(-48 * time.Hour)
	windowEnd := now.Add(time.Hour)
	windowQuery := fmt.Sprintf("?start=%s&end=%s", windowStart.Format(time.RFC3339), windowEnd.Format(time.RFC3339))

	alphaID := uuid.MustParse(env.clients["alpha-svc"].ID)
	betaID := uuid.MustParse(env.clients["beta-svc"].ID)
	gammaID := uuid.MustParse(env.clients["gamma-svc"].ID)

	t1 := windowStart.Add(2 * time.Hour)
	t2 := windowStart.Add(3 * time.Hour)
	t3 := windowStart.Add(4 * time.Hour)
	t4 := windowStart.Add(5 * time.Hour)
	t5 := windowStart.Add(6 * time.Hour)
	t6 := windowStart.Add(7 * time.Hour)

	env.seedActiveSession(t, alphaID, t2)
	env.seedActiveSession(t, alphaID, t1)
	env.seedActiveSession(t, betaID, t4)
	env.seedActiveSession(t, betaID, t3)
	env.seedActiveSession(t, betaID, t5)
	env.seedActiveSession(t, gammaID, t6)

	auditBefore := snapshotAuditJSONL(t, env.auditDirs)

	t.Run("one_summary_row_per_client", func(t *testing.T) {
		page := env.getGroupedSessions(t, windowQuery+"&limit=10")
		require.Len(t, page.Groups, 3)

		byID := map[string]bffClientSessionGroup{}
		for _, g := range page.Groups {
			byID[g.ClientID] = g
		}

		alpha := byID[alphaID.String()]
		require.Equal(t, "alpha-svc", alpha.ClientName)
		require.Equal(t, 2, alpha.SessionCount)
		require.Equal(t, t1.Format(time.RFC3339), alpha.EarliestCreatedAt)
		require.Equal(t, t2.Add(2*time.Hour).Format(time.RFC3339), alpha.LatestExpiresAt)
		require.Equal(t, t2.Add(30*time.Minute).Format(time.RFC3339), alpha.LatestActivityAt)
		require.Equal(t, alpha.LatestActivityAt, alpha.LatestRotationAt)

		beta := byID[betaID.String()]
		require.Equal(t, "beta-svc", beta.ClientName)
		require.Equal(t, 3, beta.SessionCount)

		gamma := byID[gammaID.String()]
		require.Equal(t, "gamma-svc", gamma.ClientName)
		require.Equal(t, 1, gamma.SessionCount)
		require.Equal(t, t6.Format(time.RFC3339), gamma.EarliestCreatedAt)
	})

	t.Run("group_paging_no_gaps_or_dupes", func(t *testing.T) {
		var all []bffClientSessionGroup
		cursor := ""
		for pageNum := 0; pageNum < 10; pageNum++ {
			q := windowQuery + "&limit=2"
			if cursor != "" {
				q += "&cursor=" + cursor
			}
			page := env.getGroupedSessions(t, q)
			require.LessOrEqual(t, len(page.Groups), 2)
			all = append(all, page.Groups...)
			if page.NextCursor == "" {
				break
			}
			cursor = page.NextCursor
		}
		require.Len(t, all, 3)
		seen := map[string]bool{}
		for _, g := range all {
			assert.False(t, seen[g.ClientID], "duplicate client group")
			seen[g.ClientID] = true
		}
	})

	t.Run("single_session_group", func(t *testing.T) {
		page := env.getGroupedSessions(t, windowQuery+fmt.Sprintf("&client_id=%s", gammaID))
		require.Len(t, page.Groups, 1)
		g := page.Groups[0]
		assert.Equal(t, 1, g.SessionCount)
		assert.Equal(t, t6.Format(time.RFC3339), g.EarliestCreatedAt)
		assert.Equal(t, t6.Add(2*time.Hour).Format(time.RFC3339), g.LatestExpiresAt)
		assert.Equal(t, t6.Add(30*time.Minute).Format(time.RFC3339), g.LatestActivityAt)
		assert.Equal(t, g.LatestActivityAt, g.LatestRotationAt)
	})

	t.Run("empty_window", func(t *testing.T) {
		emptyStart := now.Add(-72 * time.Hour)
		emptyEnd := now.Add(-71 * time.Hour)
		q := fmt.Sprintf("?start=%s&end=%s", emptyStart.Format(time.RFC3339), emptyEnd.Format(time.RFC3339))
		page := env.getGroupedSessions(t, q)
		assert.Empty(t, page.Groups)
		assert.Empty(t, page.NextCursor)
	})

	_ = env.getGroupedSessions(t, windowQuery)
	auditAfter := snapshotAuditJSONL(t, env.auditDirs)
	assert.Equal(t, auditBefore, auditAfter, "SC-005: grouped read must not emit audit events")
}

func TestUS1_BFFGroupedSessions_AuditUnchangedAfterMultiplePages(t *testing.T) {
	env := setupBFFGroupedSessionsEnv(t)
	now := time.Now().UTC().Truncate(time.Second)
	windowStart := now.Add(-24 * time.Hour)
	windowEnd := now.Add(time.Hour)
	windowQuery := fmt.Sprintf("?start=%s&end=%s", windowStart.Format(time.RFC3339), windowEnd.Format(time.RFC3339))

	for name, count := range map[string]int{"alpha-svc": 2, "beta-svc": 2, "gamma-svc": 2, "delta-svc": 2} {
		if name == "delta-svc" {
			adminEnv := &adminTestEnv{baseURL: env.adminURL}
			env.clients[name] = createTestClient(t, adminEnv, name)
		}
		clientID := uuid.MustParse(env.clients[name].ID)
		for i := 0; i < count; i++ {
			env.seedActiveSession(t, clientID, windowStart.Add(time.Duration(i+1)*time.Hour))
		}
	}

	auditBefore := snapshotAuditJSONL(t, env.auditDirs)
	cursor := ""
	for i := 0; i < 10; i++ {
		q := windowQuery + "&limit=1"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		page := env.getGroupedSessions(t, q)
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	auditAfter := snapshotAuditJSONL(t, env.auditDirs)
	assert.Equal(t, auditBefore, auditAfter)
}
