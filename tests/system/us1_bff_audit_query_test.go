//go:build system

package system

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dashboardaudit "github.com/bivas/agentkeeper/internal/dashboard/audit"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	httpaudit "github.com/bivas/agentkeeper/internal/dashboard/transport/http/audit"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"
)

type bffAuditTestEnv struct {
	auditorBaseURL string
	bffBaseURL     string
}

func setupBFFAuditQueryEnv(t *testing.T, auditorBaseURL string) *bffAuditTestEnv {
	t.Helper()

	logger := zap.NewNop()
	auditBackend := dashboardaudit.NewHTTPAuditBackend(
		auditorBaseURL,
		10*time.Second,
		identity.DownstreamHeaders{
			NameHeader:  defaultOperatorNameHeader,
			EmailHeader: defaultOperatorEmailHeader,
		},
	)
	obs, err := httpaudit.NewObservability(metricNoop.Meter{}, logger)
	requireNoError(t, err)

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
		RolesHandler:       dashboardhttp.RolesHandler(stubRoleCatalog{}),
		Readiness:          bffAlwaysReadyChecker{},
		AuditQueryHandler:  httpaudit.NewQueryHandler(auditBackend, obs),
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffAuditTestEnv{
		auditorBaseURL: auditorBaseURL,
		bffBaseURL:     srv.URL,
	}
}

type stubRoleCatalog struct{}

func (stubRoleCatalog) ListRoles(_ context.Context) ([]dashboardadmin.Role, error) {
	return nil, nil
}

func (e *bffAuditTestEnv) getAuditEvents(t *testing.T, params url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.bffBaseURL+"/api/audit/events?"+params.Encode(), nil)
	requireNoError(t, err)
	withOperatorHeaders(req, "Test Operator", "test@example.com")
	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

func postAuditorEvent(t *testing.T, auditorBaseURL string, body map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(body)
	requireNoError(t, err)
	resp, err := http.Post(auditorBaseURL+"/v1/events", "application/json", bytes.NewReader(raw))
	requireNoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusAccepted, resp.StatusCode)

	var out map[string]any
	requireNoError(t, json.NewDecoder(resp.Body).Decode(&out))
	id, ok := out["id"].(string)
	require.True(t, ok)
	return id
}

func TestUS1_BFFAuditQuery_FilteredQueryWithPagination(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditQueryEnv(t, auditorC.BaseURL())

	base := validEventJSON_system()
	var wantIDs []string
	for i := 0; i < 5; i++ {
		ev := copyMap(base)
		ev["action"] = "bff-query-action"
		ev["result"] = map[string]any{"status": "success"}
		ev["source"] = map[string]any{"service": "secret-broker", "instance": "pod-test"}
		ev["correlationId"] = fmt.Sprintf("bff-query-corr-%d", i)
		wantIDs = append(wantIDs, postAuditorEvent(t, env.auditorBaseURL, ev))
	}

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	params := url.Values{
		"start":          {start},
		"end":            {end},
		"action":         {"bff-query-action"},
		"result_status":  {"success"},
		"source_service": {"secret-broker"},
		"page_size":      {"2"},
	}

	resp := env.getAuditEvents(t, params)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var page map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))

	items, ok := page["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)

	gotIDs := make([]string, len(items))
	for i, raw := range items {
		item := raw.(map[string]any)
		gotIDs[i] = item["id"].(string)
		assert.Equal(t, "bff-query-action", item["action"])
	}
	assert.Subset(t, wantIDs, gotIDs)

	nextCursor, _ := page["next_cursor"].(string)
	assert.NotEmpty(t, nextCursor, "next_cursor should be non-empty when more results exist")

	_, hasElapsed := page["elapsed_ms"]
	assert.True(t, hasElapsed, "elapsed_ms must be present in the response")
}

func TestUS1_BFFAuditQuery_WindowTooLarge_Relayed400(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditQueryEnv(t, auditorC.BaseURL())

	params := url.Values{
		"start": {"2026-01-01T00:00:00Z"},
		"end":   {"2026-02-01T00:00:00Z"},
	}

	resp := env.getAuditEvents(t, params)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	var errResp map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&errResp))
	assert.Equal(t, "window_too_large", errResp["error"])
}
