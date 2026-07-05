//go:build system

package system

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	sessioncache "github.com/bivas/agentkeeper/internal/session/cache"
	"github.com/bivas/agentkeeper/internal/session/domain"
	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
	"github.com/bivas/agentkeeper/internal/session/registry"
	"github.com/bivas/agentkeeper/internal/session/service"
	transporthttp "github.com/bivas/agentkeeper/internal/session/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type sessionTestEnv struct {
	baseURL      string
	auditDir     string
	pool         *pgxpool.Pool
	mockAdminSrv *httptest.Server
	adminHandler http.HandlerFunc
	sessionSvc   domain.SessionService
}

func setupSessionTestEnv(t *testing.T) *sessionTestEnv {
	t.Helper()
	ctx := context.Background()

	pgContainer, connStr := startPostgresContainer(t, ctx, "agentkeeper_session_test")
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	require.NoError(t, sessionpg.RunMigrations(connStr))

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	auditDir := t.TempDir()
	logger := zap.NewNop()

	fileAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     auditDir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileAuditor.Close(ctx) })

	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	env := &sessionTestEnv{
		auditDir: auditDir,
		pool:     pool,
	}

	env.adminHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}
	env.mockAdminSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.adminHandler(w, r)
	}))
	t.Cleanup(env.mockAdminSrv.Close)

	sessionRepo, err := sessionpg.NewSessionRepository(pool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(pool, meter, tracer)
	require.NoError(t, err)

	auditEmitter, err := service.NewAuditEmitter(fileAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	authenticator := service.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(env.mockAdminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := service.NewSessionService(
		sessionRepo, credRepo, authenticator, registryClient,
		nil,
		auditEmitter,
		logger,
		meter,
		tracer,
		time.Hour,
	)
	require.NoError(t, err)

	credSvc := service.NewCredentialService(credRepo)
	handler := transporthttp.NewHandler(sessionSvc, credSvc, nil, logger)
	healthHandler := transporthttp.NewHealthHandler(pool, false)
	router := transporthttp.NewRouter(handler, healthHandler, logger, "", "")

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	env.baseURL = srv.URL
	env.sessionSvc = sessionSvc
	return env
}

func setupSessionTestEnvWithShortTTL(t *testing.T, ttl time.Duration) *sessionTestEnv {
	t.Helper()
	ctx := context.Background()

	pgContainer, connStr := startPostgresContainer(t, ctx, "agentkeeper_session_test")
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	require.NoError(t, sessionpg.RunMigrations(connStr))

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	auditDir := t.TempDir()
	logger := zap.NewNop()

	fileAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     auditDir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileAuditor.Close(ctx) })

	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	env := &sessionTestEnv{
		auditDir: auditDir,
		pool:     pool,
	}

	env.adminHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}
	env.mockAdminSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.adminHandler(w, r)
	}))
	t.Cleanup(env.mockAdminSrv.Close)

	sessionRepo, err := sessionpg.NewSessionRepository(pool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(pool, meter, tracer)
	require.NoError(t, err)

	auditEmitter, err := service.NewAuditEmitter(fileAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	authenticator := service.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(env.mockAdminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := service.NewSessionService(
		sessionRepo, credRepo, authenticator, registryClient,
		nil,
		auditEmitter,
		logger,
		meter,
		tracer,
		ttl,
	)
	require.NoError(t, err)

	credSvc := service.NewCredentialService(credRepo)
	handler := transporthttp.NewHandler(sessionSvc, credSvc, nil, logger)
	healthHandler := transporthttp.NewHealthHandler(pool, false)
	router := transporthttp.NewRouter(handler, healthHandler, logger, "", "")

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	env.baseURL = srv.URL
	env.sessionSvc = sessionSvc
	return env
}

func setupSessionTestEnvWithCache(t *testing.T) *sessionTestEnv {
	t.Helper()
	ctx := context.Background()

	pgContainer, connStr := startPostgresContainer(t, ctx, "agentkeeper_session_test")
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	require.NoError(t, sessionpg.RunMigrations(connStr))

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	auditDir := t.TempDir()
	logger := zap.NewNop()

	fileAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     auditDir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileAuditor.Close(ctx) })

	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	env := &sessionTestEnv{
		auditDir: auditDir,
		pool:     pool,
	}

	env.adminHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}
	env.mockAdminSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.adminHandler(w, r)
	}))
	t.Cleanup(env.mockAdminSrv.Close)

	sessionRepo, err := sessionpg.NewSessionRepository(pool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(pool, meter, tracer)
	require.NoError(t, err)

	auditEmitter, err := service.NewAuditEmitter(fileAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	authenticator := service.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(env.mockAdminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionCache := sessioncache.New(5*time.Minute, false, meter)

	sessionSvc, err := service.NewSessionService(
		sessionRepo, credRepo, authenticator, registryClient,
		sessionCache,
		auditEmitter,
		logger,
		meter,
		tracer,
		time.Hour,
	)
	require.NoError(t, err)

	credSvc := service.NewCredentialService(credRepo)
	handler := transporthttp.NewHandler(sessionSvc, credSvc, nil, logger)
	healthHandler := transporthttp.NewHealthHandler(pool, true)
	router := transporthttp.NewRouter(handler, healthHandler, logger, "", "")

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	env.baseURL = srv.URL
	env.sessionSvc = sessionSvc
	return env
}

// setupSessionTestEnvWithTypedNilCache reproduces the exact main.go code path
// where cache.enabled=false produces a typed-nil *SessionCache (not an untyped
// nil interface). This exercises the nil-receiver guards on SessionCache methods.
func setupSessionTestEnvWithTypedNilCache(t *testing.T) *sessionTestEnv {
	t.Helper()
	ctx := context.Background()

	pgContainer, connStr := startPostgresContainer(t, ctx, "agentkeeper_session_test")
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	require.NoError(t, sessionpg.RunMigrations(connStr))

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	auditDir := t.TempDir()
	logger := zap.NewNop()

	fileAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     auditDir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileAuditor.Close(ctx) })

	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	env := &sessionTestEnv{
		auditDir: auditDir,
		pool:     pool,
	}

	env.adminHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}
	env.mockAdminSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.adminHandler(w, r)
	}))
	t.Cleanup(env.mockAdminSrv.Close)

	sessionRepo, err := sessionpg.NewSessionRepository(pool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(pool, meter, tracer)
	require.NoError(t, err)

	auditEmitter, err := service.NewAuditEmitter(fileAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	authenticator := service.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(env.mockAdminSrv.URL, 5*time.Second, logger, tracer, meter)

	var cache *sessioncache.SessionCache // typed nil — matches main.go when cache.enabled=false

	sessionSvc, err := service.NewSessionService(
		sessionRepo, credRepo, authenticator, registryClient,
		cache,
		auditEmitter,
		logger,
		meter,
		tracer,
		time.Hour,
	)
	require.NoError(t, err)

	credSvc := service.NewCredentialService(credRepo)
	handler := transporthttp.NewHandler(sessionSvc, credSvc, nil, logger)
	healthHandler := transporthttp.NewHealthHandler(pool, false)
	router := transporthttp.NewRouter(handler, healthHandler, logger, "", "")

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	env.baseURL = srv.URL
	env.sessionSvc = sessionSvc
	return env
}

func (e *sessionTestEnv) postJSON(t *testing.T, path string, body interface{}) *http.Response {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	resp, err := http.Post(e.baseURL+path, "application/json", bytes.NewReader(data))
	require.NoError(t, err)
	return resp
}

func decodeSessionBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var v T
	require.NoError(t, json.Unmarshal(raw, &v), "unmarshal response: %s", string(raw))
	return v
}

func (e *sessionTestEnv) setMockAdminActiveClient(roles []string) {
	e.adminHandler = func(w http.ResponseWriter, r *http.Request) {
		roleList := make([]map[string]string, len(roles))
		for i, rn := range roles {
			roleList[i] = map[string]string{"id": "role-" + rn, "name": rn}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id":     r.URL.Path[len("/v1/clients/"):],
			"status": "active",
			"roles":  roleList,
		})
	}
}

func (e *sessionTestEnv) setMockAdminSuspendedClient() {
	e.adminHandler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id":     r.URL.Path[len("/v1/clients/"):],
			"status": "suspended",
		})
	}
}

type sessionCredResp struct {
	CredentialID string `json:"credentialId"`
	ClientID     string `json:"clientId"`
	Secret       string `json:"secret"`
	CreatedAt    string `json:"createdAt"`
}

type sessionCreateResp struct {
	SessionID string `json:"sessionId"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
	ClientID  string `json:"clientId"`
}

type sessionErrorResp struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func (e *sessionTestEnv) provisionCredential(t *testing.T, clientID string) string {
	t.Helper()
	resp := e.postJSON(t, "/v1/credentials", map[string]string{"clientId": clientID})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	cred := decodeSessionBody[sessionCredResp](t, resp)
	return cred.Secret
}

func (e *sessionTestEnv) sessionAuditEvents(t *testing.T) []audit.Event {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(e.auditDir, "audit-*.jsonl"))
	require.NoError(t, err)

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

func findSessionAuditEvent(events []audit.Event, action string) *audit.Event {
	for i := range events {
		if events[i].Action == action {
			return &events[i]
		}
	}
	return nil
}

func findAllSessionAuditEvents(events []audit.Event, action string) []audit.Event {
	var result []audit.Event
	for _, e := range events {
		if e.Action == action {
			result = append(result, e)
		}
	}
	return result
}

// waitForSessionAuditEventCount polls the audit sink until at least count
// events with the given action are present, bounding the wait instead of
// relying on a fixed sleep. This is more robust than a fixed delay against
// scheduling jitter (e.g. under load) and self-documents the actual
// condition callers are waiting on.
func (e *sessionTestEnv) waitForSessionAuditEventCount(t *testing.T, action string, count int) []audit.Event {
	t.Helper()
	var events []audit.Event
	require.Eventually(t, func() bool {
		events = findAllSessionAuditEvents(e.sessionAuditEvents(t), action)
		return len(events) >= count
	}, 2*time.Second, 20*time.Millisecond, "timed out waiting for %d %q audit event(s)", count, action)
	return events
}

// waitForSessionAuditEvent polls the audit sink for a single event with the
// given action; see waitForSessionAuditEventCount for the wait semantics.
func (e *sessionTestEnv) waitForSessionAuditEvent(t *testing.T, action string) *audit.Event {
	t.Helper()
	events := e.waitForSessionAuditEventCount(t, action, 1)
	return &events[0]
}

type sessionValidateResp struct {
	Valid               bool     `json:"valid"`
	SessionID           string   `json:"sessionId,omitempty"`
	ClientID            string   `json:"clientId,omitempty"`
	Roles               []string `json:"roles,omitempty"`
	Status              string   `json:"status,omitempty"`
	ExpiresAt           string   `json:"expiresAt,omitempty"`
	RemainingTTLSeconds *int64   `json:"remainingTTLSeconds,omitempty"`
	Reason              string   `json:"reason,omitempty"`
}

func (e *sessionTestEnv) createSession(t *testing.T, clientID, secret string) sessionCreateResp {
	t.Helper()
	resp := e.postJSON(t, "/v1/sessions", map[string]string{
		"clientId": clientID,
		"secret":   secret,
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	return decodeSessionBody[sessionCreateResp](t, resp)
}

func (e *sessionTestEnv) deleteHTTP(t *testing.T, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.baseURL+path, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func (e *sessionTestEnv) deleteHTTPWithHeaders(t *testing.T, path string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.baseURL+path, nil)
	require.NoError(t, err)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

type sessionRevokeResp struct {
	ClientID     string `json:"clientId"`
	RevokedCount int    `json:"revokedCount"`
}

func (e *sessionTestEnv) validateToken(t *testing.T, token string) (*http.Response, sessionValidateResp) {
	t.Helper()
	resp := e.postJSON(t, "/v1/sessions/validate", map[string]string{"token": token})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return resp, decodeSessionBody[sessionValidateResp](t, resp)
}

func setupSessionTestEnvWithValidationAudit(t *testing.T) *sessionTestEnv {
	t.Helper()
	ctx := context.Background()

	pgContainer, connStr := startPostgresContainer(t, ctx, "agentkeeper_session_test")
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	require.NoError(t, sessionpg.RunMigrations(connStr))

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	auditDir := t.TempDir()
	logger := zap.NewNop()

	fileAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     auditDir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fileAuditor.Close(ctx) })

	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	env := &sessionTestEnv{
		auditDir: auditDir,
		pool:     pool,
	}

	env.adminHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}
	env.mockAdminSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.adminHandler(w, r)
	}))
	t.Cleanup(env.mockAdminSrv.Close)

	sessionRepo, err := sessionpg.NewSessionRepository(pool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(pool, meter, tracer)
	require.NoError(t, err)

	auditEmitter, err := service.NewAuditEmitter(fileAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	authenticator := service.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(env.mockAdminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := service.NewSessionService(
		sessionRepo, credRepo, authenticator, registryClient,
		nil,
		auditEmitter,
		logger,
		meter,
		tracer,
		time.Hour,
		service.WithLogSuccessfulValidations(true),
	)
	require.NoError(t, err)

	credSvc := service.NewCredentialService(credRepo)
	handler := transporthttp.NewHandler(sessionSvc, credSvc, nil, logger)
	healthHandler := transporthttp.NewHealthHandler(pool, false)
	router := transporthttp.NewRouter(handler, healthHandler, logger, "", "")

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	env.baseURL = srv.URL
	env.sessionSvc = sessionSvc
	return env
}

func (e *sessionTestEnv) triggerSweep(t *testing.T) int {
	t.Helper()
	count, err := e.sessionSvc.SweepExpired(context.Background())
	require.NoError(t, err)
	return count
}

func (e *sessionTestEnv) querySessionStatus(t *testing.T, sessionID string) string {
	t.Helper()
	var status string
	err := e.pool.QueryRow(context.Background(),
		"SELECT status FROM sessions WHERE id = $1", sessionID).Scan(&status)
	require.NoError(t, err, "query session status")
	return status
}

func (e *sessionTestEnv) seedSession(t *testing.T, clientID uuid.UUID, status domain.SessionStatus, createdAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	tokenHash := strings.ReplaceAll(id.String()+uuid.New().String(), "-", "")
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO sessions (id, client_id, token_hash, status, created_at, expires_at, last_activity_at, revoked_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, clientID, tokenHash, string(status),
		createdAt, createdAt.Add(time.Hour), createdAt, nil,
	)
	require.NoError(t, err)
	return id
}

type sessionListItem struct {
	SessionID string `json:"sessionId"`
	ClientID  string `json:"clientId"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

type sessionListResp struct {
	Sessions   []sessionListItem `json:"sessions"`
	NextCursor string            `json:"nextCursor"`
}

func (e *sessionTestEnv) listSessionsRaw(t *testing.T, query string) *http.Response {
	t.Helper()
	resp, err := http.Get(e.baseURL + "/v1/sessions" + query)
	require.NoError(t, err)
	return resp
}

func (e *sessionTestEnv) listSessions(t *testing.T, query string) sessionListResp {
	t.Helper()
	resp := e.listSessionsRaw(t, query)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decodeSessionBody[sessionListResp](t, resp)
}
