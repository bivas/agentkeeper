//go:build system

package system

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/mcptest"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	admincache "github.com/bivas/agentkeeper/internal/admin/cache"
	adminpg "github.com/bivas/agentkeeper/internal/admin/postgres"
	adminsvc "github.com/bivas/agentkeeper/internal/admin/service"
	admintransport "github.com/bivas/agentkeeper/internal/admin/transport/http"

	adminclient "github.com/bivas/agentkeeper/internal/broker/client/admin"
	sessionclient "github.com/bivas/agentkeeper/internal/broker/client/session"
	brokerdom "github.com/bivas/agentkeeper/internal/broker/domain"
	brokeridentity "github.com/bivas/agentkeeper/internal/broker/identity"
	brokersvc "github.com/bivas/agentkeeper/internal/broker/service"
	brokertransport "github.com/bivas/agentkeeper/internal/broker/transport/http"
	brokermcp "github.com/bivas/agentkeeper/internal/broker/transport/mcp"

	sessionpg "github.com/bivas/agentkeeper/internal/session/postgres"
	"github.com/bivas/agentkeeper/internal/session/registry"
	sessionsvc "github.com/bivas/agentkeeper/internal/session/service"
	sessiontransport "github.com/bivas/agentkeeper/internal/session/transport/http"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/secret"
)

type brokerTestEnv struct {
	brokerURL  string
	sessionURL string
	adminURL   string
	auditDir   string
	secretsDir string

	brokerSrv     *httptest.Server
	sessionSrv    *httptest.Server
	adminSrv      *httptest.Server
	brokerAuditor audit.Auditor
}

// brokerEnvOption configures optional overrides for the broker test
// environment. Existing callers continue to work because zero options yields
// the default (file-provider-backed) setup.
type brokerEnvOption func(*brokerEnvOptions)

type brokerEnvOptions struct {
	provider secret.SecretProvider
}

// withSecretProvider injects a caller-supplied secret.SecretProvider (e.g.
// an OpenBao provider) into the broker environment. When unset the helper
// falls back to the file provider.
func withSecretProvider(p secret.SecretProvider) brokerEnvOption {
	return func(o *brokerEnvOptions) { o.provider = p }
}

func setupBrokerTestEnv(t *testing.T) *brokerTestEnv {
	t.Helper()
	return setupBrokerTestEnvWithTTL(t, time.Hour)
}

func setupBrokerTestEnvWithTTL(t *testing.T, sessionTTL time.Duration, opts ...brokerEnvOption) *brokerTestEnv {
	t.Helper()
	ctx := context.Background()
	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	// --- Client-admin PostgreSQL ---
	adminPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_admin_broker_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminPG.Terminate(ctx) })

	adminConnStr, err := adminPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	adminMigrateURL := "pgx5" + adminConnStr[len("postgres"):]
	require.NoError(t, adminpg.RunMigrations(adminMigrateURL))

	adminPool, err := pgxpool.New(ctx, adminConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { adminPool.Close() })

	// --- Session-manager PostgreSQL ---
	sessionPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_session_broker_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionPG.Terminate(ctx) })

	sessionConnStr, err := sessionPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, sessionpg.RunMigrations(sessionConnStr))

	sessionPool, err := pgxpool.New(ctx, sessionConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { sessionPool.Close() })

	// --- Shared directories ---
	auditDir := t.TempDir()
	secretsDir := t.TempDir()

	// --- Client-admin service ---
	clientRepo, err := adminpg.NewClientRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	roleRepo, err := adminpg.NewRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	clientRoleRepo, err := adminpg.NewClientRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	pathRuleRepo, err := adminpg.NewPathRuleRepository(adminPool, meter, tracer)
	require.NoError(t, err)

	adminAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminAuditor.Close(ctx) })

	adminAuditEmitter, err := adminsvc.NewAuditEmitter(adminAuditor, "client-admin", logger, meter, tracer)
	require.NoError(t, err)
	authzCache, err := admincache.New(30*time.Second, 0, meter)
	require.NoError(t, err)

	clientSvc, err := adminsvc.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, adminAuditEmitter, authzCache, logger, meter)
	require.NoError(t, err)
	roleSvc := adminsvc.NewRoleService(roleRepo, logger)
	authzSvc, err := adminsvc.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	require.NoError(t, err)

	adminHandler := admintransport.NewHandler(clientSvc, roleSvc, authzSvc, adminPool, logger)
	adminRouter := admintransport.NewRouter(adminHandler, logger)
	adminSrv := httptest.NewServer(adminRouter)
	t.Cleanup(adminSrv.Close)

	// --- Session-manager service ---
	sessionRepo, err := sessionpg.NewSessionRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(sessionPool, meter, tracer)
	require.NoError(t, err)

	sessionAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionAuditor.Close(ctx) })

	sessionAuditEmitter, err := sessionsvc.NewAuditEmitter(sessionAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	auth := sessionsvc.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := sessionsvc.NewSessionService(
		sessionRepo, credRepo, auth, registryClient, nil,
		sessionAuditEmitter, logger, meter, tracer, sessionTTL,
	)
	require.NoError(t, err)

	credSvc := sessionsvc.NewCredentialService(credRepo)
	sessionHandler := sessiontransport.NewHandler(sessionSvc, credSvc, nil, logger)
	sessionHealthHandler := sessiontransport.NewHealthHandler(sessionPool, false)
	sessionRouter := sessiontransport.NewRouter(sessionHandler, sessionHealthHandler, logger)
	sessionSrv := httptest.NewServer(sessionRouter)
	t.Cleanup(sessionSrv.Close)

	// --- Broker service ---
	brokerAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = brokerAuditor.Close(ctx) })

	brokerAuditEmitter := brokersvc.NewAuditEmitter(brokerAuditor, logger, meter)
	sessionValidator := sessionclient.NewClient(sessionSrv.URL, 5*time.Second, logger, tracer, meter)
	authzChecker := adminclient.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	options := brokerEnvOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	var provider secret.SecretProvider
	if options.provider != nil {
		provider = options.provider
	} else {
		fileProvider, providerErr := secret.NewFileProvider(secretsDir, secret.WithLogger(logger))
		require.NoError(t, providerErr)
		provider = fileProvider
	}

	brokerService := brokersvc.NewBrokerService(
		sessionValidator, authzChecker, provider, brokerAuditEmitter,
		logger, tracer, meter,
		brokersvc.WithSessionHealth(sessionValidator),
		brokersvc.WithAdminHealth(authzChecker),
		brokersvc.WithAuditHealth(brokerAuditEmitter),
	)

	healthHandler := brokertransport.NewHealthHandler(brokerService, logger)
	brokerRouter := brokertransport.NewRouterWithHealth(brokerService, healthHandler, logger)
	brokerSrv := httptest.NewServer(brokerRouter)
	t.Cleanup(brokerSrv.Close)

	return &brokerTestEnv{
		brokerURL:     brokerSrv.URL,
		sessionURL:    sessionSrv.URL,
		adminURL:      adminSrv.URL,
		auditDir:      auditDir,
		secretsDir:    secretsDir,
		brokerSrv:     brokerSrv,
		sessionSrv:    sessionSrv,
		adminSrv:      adminSrv,
		brokerAuditor: brokerAuditor,
	}
}

// --- HTTP helper functions ---

func brokerAccessSecret(t *testing.T, brokerURL, token, path string) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"path": path})
	req, err := http.NewRequest(http.MethodPost, brokerURL+"/v1/secrets/access", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func adminCreateClient(t *testing.T, adminURL, clientName string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"displayName": clientName})
	resp, err := http.Post(adminURL+"/v1/clients", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode, "POST /v1/clients failed: %d", resp.StatusCode)

	var result map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	return result["id"].(string)
}

func adminGrantPathRule(t *testing.T, adminURL, clientID, pathPattern string) {
	t.Helper()
	adminGrantPathRuleReturnID(t, adminURL, clientID, pathPattern)
}

func adminGrantPathRuleReturnID(t *testing.T, adminURL, clientID, pathPattern string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"pattern": pathPattern, "createdBy": "system-test"})
	resp, err := http.Post(
		fmt.Sprintf("%s/v1/clients/%s/path-rules", adminURL, clientID),
		"application/json",
		bytes.NewReader(body),
	)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode, "POST path-rules failed: %d", resp.StatusCode)

	var result map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	return result["id"].(string)
}

func adminRevokePathRule(t *testing.T, adminURL, clientID, ruleID string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete,
		fmt.Sprintf("%s/v1/clients/%s/path-rules/%s", adminURL, clientID, ruleID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "DELETE path-rule failed: %d", resp.StatusCode)
}

func sessionRevokeByClient(t *testing.T, sessionURL, clientID string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete,
		fmt.Sprintf("%s/v1/sessions/by-client/%s", sessionURL, clientID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, "DELETE sessions/by-client failed: %d", resp.StatusCode)
}

func sessionProvisionCredentials(t *testing.T, sessionURL, clientID string) (string, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"clientId": clientID})
	resp, err := http.Post(sessionURL+"/v1/credentials", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode, "POST /v1/credentials failed: %d", resp.StatusCode)

	var result map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	return result["clientId"].(string), result["secret"].(string)
}

func sessionCreateSession(t *testing.T, sessionURL, clientID, clientSecret string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"clientId": clientID, "secret": clientSecret})
	resp, err := http.Post(sessionURL+"/v1/sessions", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode, "POST /v1/sessions failed: %d", resp.StatusCode)

	var result map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	return result["token"].(string)
}

func writeSecretFile(t *testing.T, secretsDir, name string, data []byte) {
	t.Helper()
	dir := filepath.Dir(filepath.Join(secretsDir, name))
	require.NoError(t, os.MkdirAll(dir, 0o755))
	encoded := base64.StdEncoding.EncodeToString(data)
	content := make([]byte, 0, 1+len(encoded))
	content = append(content, 0x02) // FormatVersionBase64
	content = append(content, []byte(encoded)...)
	require.NoError(t, os.WriteFile(filepath.Join(secretsDir, name), content, 0o644))
}

func readResponseBody(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &result))
	return result
}

func readAuditEvents(t *testing.T, auditDir string) []map[string]interface{} {
	t.Helper()
	var events []map[string]interface{}
	entries, err := os.ReadDir(auditDir)
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(auditDir, entry.Name()))
		require.NoError(t, err)
		for _, line := range bytes.Split(data, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			var event map[string]interface{}
			if err := json.Unmarshal(line, &event); err == nil {
				events = append(events, event)
			}
		}
	}
	return events
}

// --- MCP test environment ---

type brokerMCPTestEnv struct {
	mcpClient  *mcptest.Server
	sessionURL string
	adminURL   string
	auditDir   string
	secretsDir string
	clientID   string

	sessionSrv *httptest.Server
	adminSrv   *httptest.Server
}

func setupBrokerMCPTestEnv(t *testing.T) *brokerMCPTestEnv {
	t.Helper()
	return setupBrokerMCPTestEnvWithTTL(t, time.Hour)
}

func setupBrokerMCPTestEnvWithTTL(t *testing.T, sessionTTL time.Duration) *brokerMCPTestEnv {
	t.Helper()
	ctx := context.Background()
	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	// --- Client-admin PostgreSQL ---
	adminPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_admin_mcp_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminPG.Terminate(ctx) })

	adminConnStr, err := adminPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	adminMigrateURL := "pgx5" + adminConnStr[len("postgres"):]
	require.NoError(t, adminpg.RunMigrations(adminMigrateURL))

	adminPool, err := pgxpool.New(ctx, adminConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { adminPool.Close() })

	// --- Session-manager PostgreSQL ---
	sessionPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_session_mcp_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionPG.Terminate(ctx) })

	sessionConnStr, err := sessionPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, sessionpg.RunMigrations(sessionConnStr))

	sessionPool, err := pgxpool.New(ctx, sessionConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { sessionPool.Close() })

	// --- Shared directories ---
	auditDir := t.TempDir()
	secretsDir := t.TempDir()

	// --- Client-admin service ---
	clientRepo, err := adminpg.NewClientRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	roleRepo, err := adminpg.NewRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	clientRoleRepo, err := adminpg.NewClientRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	pathRuleRepo, err := adminpg.NewPathRuleRepository(adminPool, meter, tracer)
	require.NoError(t, err)

	adminAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminAuditor.Close(ctx) })

	adminAuditEmitter, err := adminsvc.NewAuditEmitter(adminAuditor, "client-admin", logger, meter, tracer)
	require.NoError(t, err)
	authzCache, err := admincache.New(30*time.Second, 0, meter)
	require.NoError(t, err)

	clientSvc, err := adminsvc.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, adminAuditEmitter, authzCache, logger, meter)
	require.NoError(t, err)
	roleSvc := adminsvc.NewRoleService(roleRepo, logger)
	authzSvc, err := adminsvc.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	require.NoError(t, err)

	adminHandler := admintransport.NewHandler(clientSvc, roleSvc, authzSvc, adminPool, logger)
	adminRouter := admintransport.NewRouter(adminHandler, logger)
	adminSrv := httptest.NewServer(adminRouter)
	t.Cleanup(adminSrv.Close)

	// --- Session-manager service ---
	sessionRepo, err := sessionpg.NewSessionRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(sessionPool, meter, tracer)
	require.NoError(t, err)

	sessionAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionAuditor.Close(ctx) })

	sessionAuditEmitter, err := sessionsvc.NewAuditEmitter(sessionAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	auth := sessionsvc.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := sessionsvc.NewSessionService(
		sessionRepo, credRepo, auth, registryClient, nil,
		sessionAuditEmitter, logger, meter, tracer, sessionTTL,
	)
	require.NoError(t, err)

	credSvc := sessionsvc.NewCredentialService(credRepo)
	sessionHandler := sessiontransport.NewHandler(sessionSvc, credSvc, nil, logger)
	sessionHealthHandler := sessiontransport.NewHealthHandler(sessionPool, false)
	sessionRouter := sessiontransport.NewRouter(sessionHandler, sessionHealthHandler, logger)
	sessionSrv := httptest.NewServer(sessionRouter)
	t.Cleanup(sessionSrv.Close)

	// --- Broker service ---
	brokerAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = brokerAuditor.Close(ctx) })

	brokerAuditEmitter := brokersvc.NewAuditEmitter(brokerAuditor, logger, meter)
	sessionValidator := sessionclient.NewClient(sessionSrv.URL, 5*time.Second, logger, tracer, meter)
	authzChecker := adminclient.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	provider, err := secret.NewFileProvider(secretsDir, secret.WithLogger(logger))
	require.NoError(t, err)

	brokerService := brokersvc.NewBrokerService(
		sessionValidator, authzChecker, provider, brokerAuditEmitter,
		logger, tracer, meter,
	)

	// --- Create a default client for the identity source ---
	defaultClientID := adminCreateClient(t, adminSrv.URL, "mcp-identity-client")

	// --- MCP server via mcptest ---
	testIDS := &systemTestIdentitySource{
		session: secret.SessionContext{
			ClientID:      defaultClientID,
			SessionID:     "system-test-session",
			CorrelationID: "system-test-corr",
		},
		identity: brokerdom.CallerIdentity{
			ClientID:  defaultClientID,
			KeyID:     "system-test-key",
			KeyPrefix: "abcd1234",
		},
	}
	tool, handler := brokermcp.SecretGetTool(brokerService, testIDS, logger)
	mcpSrv, err := mcptest.NewServer(t, mcpserver.ServerTool{Tool: tool, Handler: handler})
	require.NoError(t, err)
	t.Cleanup(mcpSrv.Close)

	return &brokerMCPTestEnv{
		mcpClient:  mcpSrv,
		sessionURL: sessionSrv.URL,
		adminURL:   adminSrv.URL,
		auditDir:   auditDir,
		secretsDir: secretsDir,
		clientID:   defaultClientID,
		sessionSrv: sessionSrv,
		adminSrv:   adminSrv,
	}
}

func mcpCallSecretGet(t *testing.T, env *brokerMCPTestEnv, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = "agentkeeper_secret_get"
	req.Params.Arguments = args
	return env.mcpClient.Client().CallTool(context.Background(), req)
}

type systemTestIdentitySource struct {
	session  secret.SessionContext
	sessErr  error
	identity brokerdom.CallerIdentity
}

func (s *systemTestIdentitySource) CurrentSession() (secret.SessionContext, error) {
	return s.session, s.sessErr
}
func (s *systemTestIdentitySource) CallerIdentity() brokerdom.CallerIdentity {
	return s.identity
}
func (s *systemTestIdentitySource) Close() error { return nil }

// --- Identity-aware broker MCP test environment ---

type brokerIdentityMCPTestEnv struct {
	mcpClient   *mcptest.Server
	sessionURL  string
	adminURL    string
	auditDir    string
	secretsDir  string
	clientID    string
	rawKey      string
	identitySrc *brokeridentity.CallerIdentitySource
	sessionPool *pgxpool.Pool
	brokerSvc   brokerdom.BrokerService

	sessionSrv *httptest.Server
	adminSrv   *httptest.Server
}

func setupBrokerIdentityMCPTestEnv(t *testing.T) *brokerIdentityMCPTestEnv {
	t.Helper()
	return setupBrokerIdentityMCPTestEnvWithTTL(t, time.Hour, 60*time.Second)
}

func setupBrokerIdentityMCPTestEnvWithTTL(t *testing.T, sessionTTL, revalidationInterval time.Duration) *brokerIdentityMCPTestEnv {
	t.Helper()
	ctx := context.Background()
	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	// --- Client-admin PostgreSQL ---
	adminPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_admin_id_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminPG.Terminate(ctx) })

	adminConnStr, err := adminPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	adminMigrateURL := "pgx5" + adminConnStr[len("postgres"):]
	require.NoError(t, adminpg.RunMigrations(adminMigrateURL))

	adminPool, err := pgxpool.New(ctx, adminConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { adminPool.Close() })

	// --- Session-manager PostgreSQL ---
	sessionPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_session_id_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionPG.Terminate(ctx) })

	sessionConnStr, err := sessionPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, sessionpg.RunMigrations(sessionConnStr))

	sessionPool, err := pgxpool.New(ctx, sessionConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { sessionPool.Close() })

	// --- Shared directories ---
	auditDir := t.TempDir()
	secretsDir := t.TempDir()

	// --- Client-admin service ---
	clientRepo, err := adminpg.NewClientRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	roleRepo, err := adminpg.NewRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	clientRoleRepo, err := adminpg.NewClientRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	pathRuleRepo, err := adminpg.NewPathRuleRepository(adminPool, meter, tracer)
	require.NoError(t, err)

	adminAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminAuditor.Close(ctx) })

	adminAuditEmitter, err := adminsvc.NewAuditEmitter(adminAuditor, "client-admin", logger, meter, tracer)
	require.NoError(t, err)
	authzCache, err := admincache.New(30*time.Second, 0, meter)
	require.NoError(t, err)

	clientSvc, err := adminsvc.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, adminAuditEmitter, authzCache, logger, meter)
	require.NoError(t, err)
	roleSvc := adminsvc.NewRoleService(roleRepo, logger)
	authzSvc, err := adminsvc.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	require.NoError(t, err)

	adminHandler := admintransport.NewHandler(clientSvc, roleSvc, authzSvc, adminPool, logger)
	adminRouter := admintransport.NewRouter(adminHandler, logger)
	adminSrv := httptest.NewServer(adminRouter)
	t.Cleanup(adminSrv.Close)

	// --- Session-manager service (with API key support) ---
	sessionRepo, err := sessionpg.NewSessionRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	apiKeyRepo, err := sessionpg.NewAPIKeyRepository(sessionPool, meter, tracer)
	require.NoError(t, err)

	sessionAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionAuditor.Close(ctx) })

	sessionAuditEmitter, err := sessionsvc.NewAuditEmitter(sessionAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	auth := sessionsvc.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := sessionsvc.NewSessionService(
		sessionRepo, credRepo, auth, registryClient, nil,
		sessionAuditEmitter, logger, meter, tracer, sessionTTL,
	)
	require.NoError(t, err)

	apiKeySvc, err := sessionsvc.NewAPIKeyService(apiKeyRepo, registryClient, sessionAuditEmitter, 5, logger, meter, tracer)
	require.NoError(t, err)

	credSvc := sessionsvc.NewCredentialService(credRepo)
	sessionHandler := sessiontransport.NewHandler(sessionSvc, credSvc, apiKeySvc, logger)
	sessionHealthHandler := sessiontransport.NewHealthHandler(sessionPool, false)
	sessionRouter := sessiontransport.NewRouter(sessionHandler, sessionHealthHandler, logger)
	sessionSrv := httptest.NewServer(sessionRouter)
	t.Cleanup(sessionSrv.Close)

	// --- Create client, credentials, and API key ---
	clientID := adminCreateClient(t, adminSrv.URL, "identity-test-client")

	_, credSecret := sessionProvisionCredentials(t, sessionSrv.URL, clientID)
	keyResp := sessionCreateAPIKey(t, sessionSrv.URL, clientID)

	// --- Broker service ---
	brokerAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = brokerAuditor.Close(ctx) })

	brokerAuditEmitter := brokersvc.NewAuditEmitter(brokerAuditor, logger, meter)
	sessionValidator := sessionclient.NewClient(sessionSrv.URL, 5*time.Second, logger, tracer, meter)
	authzChecker := adminclient.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	provider, err := secret.NewFileProvider(secretsDir, secret.WithLogger(logger))
	require.NoError(t, err)

	brokerService := brokersvc.NewBrokerService(
		sessionValidator, authzChecker, provider, brokerAuditEmitter,
		logger, tracer, meter,
	)

	// --- Create identity source using real CallerIdentitySource ---
	idsCfg := brokeridentity.Config{
		RevalidationInterval: revalidationInterval,
		SessionTTL:           sessionTTL,
		RotationThreshold:    0.8,
	}

	identitySrc, err := brokeridentity.NewCallerIdentitySource(
		keyResp.Key, sessionValidator, credSecret, idsCfg,
		logger, tracer, meter, brokerAuditEmitter,
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = identitySrc.Close() })

	// --- MCP server ---
	tool, handler := brokermcp.SecretGetTool(brokerService, identitySrc, logger)
	mcpSrv, err := mcptest.NewServer(t, mcpserver.ServerTool{Tool: tool, Handler: handler})
	require.NoError(t, err)
	t.Cleanup(mcpSrv.Close)

	return &brokerIdentityMCPTestEnv{
		mcpClient:   mcpSrv,
		sessionURL:  sessionSrv.URL,
		adminURL:    adminSrv.URL,
		auditDir:    auditDir,
		secretsDir:  secretsDir,
		clientID:    clientID,
		rawKey:      keyResp.Key,
		identitySrc: identitySrc,
		sessionPool: sessionPool,
		brokerSvc:   brokerService,
		sessionSrv:  sessionSrv,
		adminSrv:    adminSrv,
	}
}

func identityMCPCallSecretGet(t *testing.T, env *brokerIdentityMCPTestEnv, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = "agentkeeper_secret_get"
	req.Params.Arguments = args
	return env.mcpClient.Client().CallTool(context.Background(), req)
}

// setupSessionTestEnvWithAPIKeys creates a full session-manager environment
// that includes the API key service wired in.
type sessionAPIKeyTestEnv struct {
	sessionURL  string
	adminURL    string
	auditDir    string
	sessionPool *pgxpool.Pool

	sessionSrv *httptest.Server
	adminSrv   *httptest.Server
}

func setupSessionAPIKeyTestEnv(t *testing.T) *sessionAPIKeyTestEnv {
	t.Helper()
	ctx := context.Background()
	logger := zap.NewNop()
	meter := metricNoop.Meter{}
	tracer := traceNoop.Tracer{}

	// --- Client-admin PostgreSQL ---
	adminPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_admin_ak_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminPG.Terminate(ctx) })

	adminConnStr, err := adminPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	adminMigrateURL := "pgx5" + adminConnStr[len("postgres"):]
	require.NoError(t, adminpg.RunMigrations(adminMigrateURL))

	adminPool, err := pgxpool.New(ctx, adminConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { adminPool.Close() })

	// --- Session-manager PostgreSQL ---
	sessionPG, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_session_ak_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionPG.Terminate(ctx) })

	sessionConnStr, err := sessionPG.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, sessionpg.RunMigrations(sessionConnStr))

	sessionPool, err := pgxpool.New(ctx, sessionConnStr)
	require.NoError(t, err)
	t.Cleanup(func() { sessionPool.Close() })

	auditDir := t.TempDir()

	// --- Client-admin service ---
	clientRepo, err := adminpg.NewClientRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	roleRepo, err := adminpg.NewRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	clientRoleRepo, err := adminpg.NewClientRoleRepository(adminPool, meter, tracer)
	require.NoError(t, err)
	pathRuleRepo, err := adminpg.NewPathRuleRepository(adminPool, meter, tracer)
	require.NoError(t, err)

	adminAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adminAuditor.Close(ctx) })

	adminAuditEmitter, err := adminsvc.NewAuditEmitter(adminAuditor, "client-admin", logger, meter, tracer)
	require.NoError(t, err)
	authzCache, err := admincache.New(30*time.Second, 0, meter)
	require.NoError(t, err)

	clientSvc, err := adminsvc.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, adminAuditEmitter, authzCache, logger, meter)
	require.NoError(t, err)
	roleSvc := adminsvc.NewRoleService(roleRepo, logger)
	authzSvc, err := adminsvc.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	require.NoError(t, err)

	adminHandler := admintransport.NewHandler(clientSvc, roleSvc, authzSvc, adminPool, logger)
	adminRouter := admintransport.NewRouter(adminHandler, logger)
	adminSrv := httptest.NewServer(adminRouter)
	t.Cleanup(adminSrv.Close)

	// --- Session-manager service with API key support ---
	sessionRepo, err := sessionpg.NewSessionRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	credRepo, err := sessionpg.NewCredentialRepository(sessionPool, meter, tracer)
	require.NoError(t, err)
	apiKeyRepo, err := sessionpg.NewAPIKeyRepository(sessionPool, meter, tracer)
	require.NoError(t, err)

	sessionAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: false,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sessionAuditor.Close(ctx) })

	sessionAuditEmitter, err := sessionsvc.NewAuditEmitter(sessionAuditor, "session-manager", logger, meter, tracer)
	require.NoError(t, err)

	auth := sessionsvc.NewAuthenticator(credRepo, logger)
	registryClient := registry.NewClient(adminSrv.URL, 5*time.Second, logger, tracer, meter)

	sessionSvc, err := sessionsvc.NewSessionService(
		sessionRepo, credRepo, auth, registryClient, nil,
		sessionAuditEmitter, logger, meter, tracer, time.Hour,
	)
	require.NoError(t, err)

	apiKeySvc, err := sessionsvc.NewAPIKeyService(apiKeyRepo, registryClient, sessionAuditEmitter, 5, logger, meter, tracer)
	require.NoError(t, err)

	credSvc := sessionsvc.NewCredentialService(credRepo)
	sessionHandler := sessiontransport.NewHandler(sessionSvc, credSvc, apiKeySvc, logger)
	sessionHealthHandler := sessiontransport.NewHealthHandler(sessionPool, false)
	sessionRouter := sessiontransport.NewRouter(sessionHandler, sessionHealthHandler, logger)
	sessionSrv := httptest.NewServer(sessionRouter)
	t.Cleanup(sessionSrv.Close)

	return &sessionAPIKeyTestEnv{
		sessionURL:  sessionSrv.URL,
		adminURL:    adminSrv.URL,
		auditDir:    auditDir,
		sessionPool: sessionPool,
		sessionSrv:  sessionSrv,
		adminSrv:    adminSrv,
	}
}
