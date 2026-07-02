//go:build system

package system

import (
	"context"
	"encoding/json"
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

type bffRevokeEnv struct {
	bffURL      string
	sessionURL  string
	auditDirs   []string
	sessionPool *pgxpool.Pool
}

type bffRevokeResponse struct {
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
}

type bffRevokeErrorResp struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func setupBFFRevokeEnv(t *testing.T, sessionManagerURL string) (*bffRevokeEnv, audit.Auditor) {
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

	adminPG, adminConnStr := startPostgresContainer(t, ctx, "agentkeeper_bff_revoke_admin")
	t.Cleanup(func() { _ = adminPG.Terminate(ctx) })
	require.NoError(t, adminpg.RunMigrations("pgx5"+adminConnStr[len("postgres"):]))
	adminPool, err := pgxpool.New(ctx, adminConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { adminPool.Close() })

	sessionPG, sessionConnStr := startPostgresContainer(t, ctx, "agentkeeper_bff_revoke_sm")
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

	if sessionManagerURL == "" {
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
		sessionManagerURL = sessionSrv.URL
	}

	downstreamHeaders := identity.DownstreamHeaders{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
	}
	sessionsSvc := dashboardsessions.NewService(dashboardsessions.ServiceDeps{
		Lister: dashboardsessions.NewSessionListerClient(dashboardsessions.NewDownstreamClientConfig(
			sessionManagerURL, 5*time.Second, logger, tracer, meter, downstreamHeaders,
		)),
		Revoker: dashboardsessions.NewSessionRevokerClient(dashboardsessions.NewDownstreamClientConfig(
			sessionManagerURL, 5*time.Second, logger, tracer, meter, downstreamHeaders,
		)),
		Namer: dashboardsessions.NewClientNamerClient(dashboardsessions.NewDownstreamClientConfig(
			adminSrv.URL, 2*time.Second, logger, tracer, meter, downstreamHeaders,
		)),
		Auditor: fileAuditor,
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

	return &bffRevokeEnv{
		bffURL:      bffSrv.URL,
		sessionURL:  sessionManagerURL,
		auditDirs:   auditDirs,
		sessionPool: sessionPool,
	}, fileAuditor
}

func (e *bffRevokeEnv) seedActiveSession(t *testing.T, clientID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	createdAt := time.Now().UTC().Truncate(time.Second)
	tokenHash := strings.ReplaceAll(id.String()+uuid.New().String(), "-", "")
	_, err := e.sessionPool.Exec(context.Background(),
		`INSERT INTO sessions (id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, clientID, tokenHash, string(domain.SessionStatusActive),
		createdAt, createdAt.Add(2*time.Hour), createdAt.Add(30*time.Minute), nil,
	)
	require.NoError(t, err)
	return id
}

func (e *bffRevokeEnv) revokeSession(t *testing.T, sessionID uuid.UUID, requestID, operatorName, operatorEmail string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.bffURL+"/api/sessions/"+sessionID.String(), nil)
	require.NoError(t, err)
	withOperatorHeaders(req, operatorName, operatorEmail)
	if requestID != "" {
		req.Header.Set("X-Request-Id", requestID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func (e *bffRevokeEnv) sessionStatus(t *testing.T, sessionID uuid.UUID) string {
	t.Helper()
	var status string
	err := e.sessionPool.QueryRow(context.Background(),
		`SELECT status FROM sessions WHERE id = $1`, sessionID).Scan(&status)
	require.NoError(t, err)
	return status
}

func readBFFAuditEventsFromDirs(t *testing.T, dirs []string) []audit.Event {
	t.Helper()
	var files []string
	for _, dir := range dirs {
		matches, err := filepath.Glob(filepath.Join(dir, "audit-*.jsonl"))
		require.NoError(t, err)
		files = append(files, matches...)
	}
	sort.Strings(files)

	var events []audit.Event
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var evt audit.Event
			require.NoError(t, json.Unmarshal([]byte(line), &evt))
			events = append(events, evt)
		}
	}
	return events
}

func TestUS2_BFFSessionRevoke(t *testing.T) {
	env, _ := setupBFFRevokeEnv(t, "")
	clientID := uuid.New()
	sessionID := env.seedActiveSession(t, clientID)

	const requestID = "bff-revoke-req-001"
	const operatorName = "Incident Responder"
	const operatorEmail = "responder@example.com"

	resp := env.revokeSession(t, sessionID, requestID, operatorName, operatorEmail)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body := decodeBody[bffRevokeResponse](t, resp)
	assert.Equal(t, sessionID.String(), body.SessionID)
	assert.Equal(t, "revoked", body.Status)

	assert.Equal(t, string(domain.SessionStatusRevoked), env.sessionStatus(t, sessionID))

	time.Sleep(200 * time.Millisecond)
	events := readBFFAuditEventsFromDirs(t, env.auditDirs)

	var eventA *audit.Event
	var eventB *audit.Event
	for i := range events {
		if events[i].Action != "session.revoke" || events[i].Target.ID != sessionID.String() {
			continue
		}
		switch events[i].Source.Service {
		case "dashboard-api":
			eventA = &events[i]
		case "session-manager":
			eventB = &events[i]
		}
	}

	require.NotNil(t, eventA, "SC-002: expected dashboard-api operator-intent event")
	require.NotNil(t, eventB, "SC-002/SC-004: expected session-manager session.revoke event")

	assert.Equal(t, audit.TargetTypeSession, eventA.Target.Type)
	assert.Equal(t, requestID, eventA.CorrelationID)
	assert.Equal(t, audit.ResultStatusSuccess, eventA.Result.Status)
	assert.Equal(t, audit.ActorTypeOperator, eventA.Actor.Type)
	assert.Equal(t, operatorName, eventA.Actor.ID)

	assert.Equal(t, audit.ActorTypeOperator, eventB.Actor.Type)
	assert.Equal(t, operatorName, eventB.Actor.ID, "SC-004: operator identity threaded downstream")
	assert.Equal(t, requestID, eventB.CorrelationID, "SC-001: Event B must adopt the propagated correlation id")
	assert.Equal(t, eventA.CorrelationID, eventB.CorrelationID, "SC-003: Event A and Event B must share one join key")

	assert.Equal(t, "session.revoke", eventB.Action)
	assert.Equal(t, operatorName, eventB.Actor.Name)
	assert.Equal(t, audit.TargetTypeSession, eventB.Target.Type)
	assert.Equal(t, sessionID.String(), eventB.Target.ID)
	assert.Equal(t, audit.ResultStatusSuccess, eventB.Result.Status)
	assert.Equal(t, "session-manager", eventB.Source.Service)
	assert.Equal(t, map[string]string{"client_id": clientID.String()}, eventB.Metadata)
}

func TestUS2_BFFSessionRevoke_DownstreamFailure(t *testing.T) {
	failingSessionSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/sessions/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"service_unavailable","message":"Service temporarily unavailable"}`)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(failingSessionSrv.Close)

	env, _ := setupBFFRevokeEnv(t, failingSessionSrv.URL)
	sessionID := uuid.New()
	const requestID = "bff-revoke-fail-001"

	resp := env.revokeSession(t, sessionID, requestID, "Ops Lead", "ops@example.com")
	require.Equal(t, http.StatusBadGateway, resp.StatusCode)
	errBody := decodeBody[bffRevokeErrorResp](t, resp)
	assert.Equal(t, "upstream_error", errBody.Error)

	time.Sleep(200 * time.Millisecond)
	events := readBFFAuditEventsFromDirs(t, env.auditDirs)

	var eventA *audit.Event
	for i := range events {
		if events[i].Source.Service == "dashboard-api" && events[i].Action == "session.revoke" {
			eventA = &events[i]
			break
		}
	}
	require.NotNil(t, eventA, "SC-003: operator-intent event on downstream failure")
	assert.Equal(t, audit.ResultStatusError, eventA.Result.Status)
	assert.NotEmpty(t, eventA.Result.Reason)
	assert.Equal(t, "503", eventA.Metadata["downstream_status"])
	assert.Equal(t, requestID, eventA.CorrelationID)
	assert.Equal(t, sessionID.String(), eventA.Target.ID)
}
