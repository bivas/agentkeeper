//go:build system

package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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
	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"
)

type bffAuditNoAuditEnv struct {
	auditor        *auditorcontainer.AuditorContainer
	auditorBaseURL string
	bffBaseURL     string
}

func setupBFFAuditNoAuditEnv(t *testing.T, auditorC *auditorcontainer.AuditorContainer) *bffAuditNoAuditEnv {
	t.Helper()

	auditorBaseURL := auditorC.BaseURL()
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
		AuditExportHandler: httpaudit.NewExportHandler(auditBackend, obs),
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffAuditNoAuditEnv{
		auditor:        auditorC,
		auditorBaseURL: auditorBaseURL,
		bffBaseURL:     srv.URL,
	}
}

func (e *bffAuditNoAuditEnv) auditorEventCount(t *testing.T, ctx context.Context) int {
	t.Helper()
	lines, err := e.auditor.JSONLContents(ctx)
	requireNoError(t, err)
	return len(lines)
}

func (e *bffAuditNoAuditEnv) getAuditEvents(t *testing.T, params url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.bffBaseURL+"/api/audit/events?"+params.Encode(), nil)
	requireNoError(t, err)
	withOperatorHeaders(req, "NoAudit Operator", "noaudit@example.com")
	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

func (e *bffAuditNoAuditEnv) getAuditExport(t *testing.T, params url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.bffBaseURL+"/api/audit/events/export?"+params.Encode(), nil)
	requireNoError(t, err)
	withOperatorHeaders(req, "NoAudit Operator", "noaudit@example.com")
	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

// TestBFFAudit_NoAuditOfAudit_QueryAndExportEmitZeroEvents exercises US1 query and US3 export
// against a real client-auditor with an observable ingest path and asserts zero new audit events
// were written (FR-007, SC-005).
func TestBFFAudit_NoAuditOfAudit_QueryAndExportEmitZeroEvents(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditNoAuditEnv(t, auditorC)

	base := validEventJSON_system()
	for i := 0; i < 3; i++ {
		ev := copyMap(base)
		ev["action"] = "bff-noaudit-action"
		ev["result"] = map[string]any{"status": "success"}
		ev["source"] = map[string]any{"service": "bff-noaudit-broker", "instance": "pod-test"}
		ev["correlationId"] = fmt.Sprintf("bff-noaudit-corr-%d", i)
		postAuditorEvent(t, env.auditorBaseURL, ev)
	}

	baseline := env.auditorEventCount(t, ctx)
	require.Equal(t, 3, baseline, "seed events must be persisted before BFF calls")

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	queryParams := url.Values{
		"start":          {start},
		"end":            {end},
		"action":         {"bff-noaudit-action"},
		"result_status":  {"success"},
		"source_service": {"bff-noaudit-broker"},
		"page_size":      {"10"},
	}

	queryResp := env.getAuditEvents(t, queryParams)
	defer queryResp.Body.Close()
	require.Equal(t, http.StatusOK, queryResp.StatusCode)

	var queryPage map[string]any
	require.NoError(t, json.NewDecoder(queryResp.Body).Decode(&queryPage))
	items, ok := queryPage["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 3, "query should return seeded events")

	afterQuery := env.auditorEventCount(t, ctx)
	assert.Equal(t, baseline, afterQuery, "query must not write audit events")

	exportParams := url.Values{
		"format":         {"jsonl"},
		"start":          {start},
		"end":            {end},
		"action":         {"bff-noaudit-action"},
		"source_service": {"bff-noaudit-broker"},
	}

	exportResp := env.getAuditExport(t, exportParams)
	defer exportResp.Body.Close()
	require.Equal(t, http.StatusOK, exportResp.StatusCode)
	assert.Equal(t, "application/x-ndjson", exportResp.Header.Get("Content-Type"))

	exportBody, err := io.ReadAll(exportResp.Body)
	require.NoError(t, err)
	require.NotEmpty(t, exportBody, "export must stream matching events")

	afterExport := env.auditorEventCount(t, ctx)
	assert.Equal(t, baseline, afterExport, "export must not write audit events")
	assert.Equal(t, afterQuery, afterExport, "BFF audit paths must emit zero new ingest events")
}
