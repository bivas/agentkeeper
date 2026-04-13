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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	adminpg "github.com/bivas/agentkeeper/internal/admin/postgres"
	"github.com/bivas/agentkeeper/internal/admin/service"
	transporthttp "github.com/bivas/agentkeeper/internal/admin/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

// adminTestEnv holds a fully-wired client-admin server backed by a real
// PostgreSQL container and a file-based audit log in a temp directory.
type adminTestEnv struct {
	baseURL  string
	auditDir string
	pool     *pgxpool.Pool
}

// setupAdminTestEnv spins up a PostgreSQL Testcontainer, runs migrations,
// wires all layers (repos → services → HTTP handler), and starts an
// httptest server. Cleanup is automatic via t.Cleanup.
func setupAdminTestEnv(t *testing.T) *adminTestEnv {
	t.Helper()
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("agentkeeper_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	require.NoError(t, err, "start postgres container")
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	migrateURL := "pgx5" + connStr[len("postgres"):]
	require.NoError(t, adminpg.RunMigrations(migrateURL))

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

	clientRepo, err := adminpg.NewClientRepository(pool, meter, tracer)
	require.NoError(t, err)
	roleRepo, err := adminpg.NewRoleRepository(pool, meter, tracer)
	require.NoError(t, err)
	clientRoleRepo, err := adminpg.NewClientRoleRepository(pool, meter, tracer)
	require.NoError(t, err)
	pathRuleRepo, err := adminpg.NewPathRuleRepository(pool, meter, tracer)
	require.NoError(t, err)

	auditEmitter, err := service.NewAuditEmitter(fileAuditor, "client-admin", logger, meter, tracer)
	require.NoError(t, err)
	authzCache, err := cache.New(30*time.Second, 0, meter)
	require.NoError(t, err)

	clientSvc, err := service.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, auditEmitter, authzCache, logger, meter)
	require.NoError(t, err)
	roleSvc := service.NewRoleService(roleRepo, logger)
	authzSvc, err := service.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	require.NoError(t, err)

	handler := transporthttp.NewHandler(clientSvc, roleSvc, authzSvc, logger)
	healthHandler := transporthttp.NewHealthHandler(pool)
	router := transporthttp.NewRouter(handler, healthHandler, logger)

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &adminTestEnv{
		baseURL:  srv.URL,
		auditDir: auditDir,
		pool:     pool,
	}
}

// --- HTTP client helpers ---

func (e *adminTestEnv) postJSON(t *testing.T, path string, body interface{}) *http.Response {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	resp, err := http.Post(e.baseURL+path, "application/json", bytes.NewReader(data))
	require.NoError(t, err)
	return resp
}

func (e *adminTestEnv) get(t *testing.T, path string) *http.Response {
	t.Helper()
	resp, err := http.Get(e.baseURL + path)
	require.NoError(t, err)
	return resp
}

func (e *adminTestEnv) del(t *testing.T, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, e.baseURL+path, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func decodeBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var v T
	require.NoError(t, json.Unmarshal(raw, &v), "unmarshal response: %s", string(raw))
	return v
}

// --- Audit verification helpers ---

func (e *adminTestEnv) auditEvents(t *testing.T) []audit.Event {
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

func findAuditEvent(events []audit.Event, action, targetID string) *audit.Event {
	for i := range events {
		if events[i].Action == action && events[i].Target.ID == targetID {
			return &events[i]
		}
	}
	return nil
}

func countAuditEvents(events []audit.Event, action string) int {
	n := 0
	for _, e := range events {
		if e.Action == action {
			n++
		}
	}
	return n
}

// --- Wire-format response types ---

type adminClientResp struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	DeletedAt   *string           `json:"deletedAt"`
}

type adminProfileResp struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata"`
	Roles       []adminRoleRef    `json:"roles"`
	PathRules   []adminPathRule   `json:"pathRules"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	DeletedAt   *string           `json:"deletedAt"`
}

type adminRoleRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type adminRoleResp struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type adminListRolesResp struct {
	Roles []adminRoleResp `json:"roles"`
}

type adminPathRule struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
	CreatedAt   string `json:"createdAt"`
}

type adminAuthzResp struct {
	Allowed     bool              `json:"allowed"`
	ClientID    string            `json:"clientId"`
	Path        string            `json:"path"`
	MatchedRule *adminMatchedRule `json:"matchedRule"`
	Reason      string            `json:"reason"`
}

type adminMatchedRule struct {
	ID          string `json:"id"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
}

type adminAssignRoleResp struct {
	ClientID string `json:"clientId"`
	RoleID   string `json:"roleId"`
}

type adminErrorResp struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// createTestClient is a convenience that registers a client and returns the response.
func createTestClient(t *testing.T, env *adminTestEnv, displayName string) adminClientResp {
	t.Helper()
	resp := env.postJSON(t, "/v1/clients", map[string]interface{}{
		"displayName": displayName,
		"metadata":    map[string]string{"env": "test"},
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	return decodeBody[adminClientResp](t, resp)
}
