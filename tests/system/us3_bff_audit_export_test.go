//go:build system

package system

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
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

type bffAuditExportEnv struct {
	auditorBaseURL string
	bffBaseURL     string
}

func setupBFFAuditExportEnv(t *testing.T, auditorBaseURL string) *bffAuditExportEnv {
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
		Logger:              logger,
		IdentityMiddleware:  identity.Mw(idCfg, logger, metrics),
		MeHandler:           dashboardhttp.MeHandler(),
		RolesHandler:        dashboardhttp.RolesHandler(stubRoleCatalog{}),
		Readiness:           bffAlwaysReadyChecker{},
		AuditQueryHandler:   httpaudit.NewQueryHandler(auditBackend, obs),
		AuditExportHandler:  httpaudit.NewExportHandler(auditBackend, obs),
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffAuditExportEnv{
		auditorBaseURL: auditorBaseURL,
		bffBaseURL:     srv.URL,
	}
}

func (e *bffAuditExportEnv) getAuditExport(t *testing.T, params url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.bffBaseURL+"/api/audit/events/export?"+params.Encode(), nil)
	requireNoError(t, err)
	withOperatorHeaders(req, "Test Operator", "test@example.com")
	resp, err := http.DefaultClient.Do(req)
	requireNoError(t, err)
	return resp
}

func TestUS3_BFFAuditExport_JSONLStreamedWithHeaders(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditExportEnv(t, auditorC.BaseURL())

	readEvent := validExportEvent("bff-export-read", "broker-export-a")
	writeEvent := validExportEvent("bff-export-write", "broker-export-b")
	postExportEvent(t, env.auditorBaseURL, readEvent)
	postExportEvent(t, env.auditorBaseURL, writeEvent)

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	params := url.Values{
		"format":         {"jsonl"},
		"start":          {start},
		"end":            {end},
		"action":         {"bff-export-read"},
		"source_service": {"broker-export-a"},
	}

	resp := env.getAuditExport(t, params)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/x-ndjson", resp.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.jsonl"`, resp.Header.Get("Content-Disposition"))
	assert.Empty(t, resp.Header.Get("Content-Length"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	lines := nonEmptyLines(string(body))
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], `"action":"bff-export-read"`)
	assert.Contains(t, lines[0], `"service":"broker-export-a"`)
}

func TestUS3_BFFAuditExport_CSVStreamedWithHeaders(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditExportEnv(t, auditorC.BaseURL())

	readEvent := validExportEvent("bff-export-csv", "broker-csv-a")
	writeEvent := validExportEvent("bff-export-other", "broker-csv-b")
	postExportEvent(t, env.auditorBaseURL, readEvent)
	postExportEvent(t, env.auditorBaseURL, writeEvent)

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	params := url.Values{
		"format":         {"csv"},
		"start":          {start},
		"end":            {end},
		"action":         {"bff-export-csv"},
		"source_service": {"broker-csv-a"},
	}

	resp := env.getAuditExport(t, params)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "text/csv; charset=utf-8", resp.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.csv"`, resp.Header.Get("Content-Disposition"))
	assert.Empty(t, resp.Header.Get("Content-Length"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	reader := csv.NewReader(strings.NewReader(string(body)))
	records, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2, "CSV export should contain header row plus one matching event")

	header := records[0]
	actionIdx := -1
	for i, col := range header {
		if col == "action" {
			actionIdx = i
			break
		}
	}
	require.NotEqual(t, -1, actionIdx, "CSV header must include action column")
	assert.Equal(t, "bff-export-csv", records[1][actionIdx])
}

func TestUS3_BFFAuditExport_MatchingEventsOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditExportEnv(t, auditorC.BaseURL())

	var wantActions []string
	for i := 0; i < 3; i++ {
		ev := validExportEvent(fmt.Sprintf("bff-export-match-%d", i), "broker-match")
		ev["correlationId"] = fmt.Sprintf("bff-export-corr-%d", i)
		postExportEvent(t, env.auditorBaseURL, ev)
		wantActions = append(wantActions, ev["action"].(string))
	}
	postExportEvent(t, env.auditorBaseURL, validExportEvent("bff-export-noise", "other-broker"))

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	params := url.Values{
		"format":         {"jsonl"},
		"start":          {start},
		"end":            {end},
		"source_service": {"broker-match"},
	}

	resp := env.getAuditExport(t, params)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	lines := nonEmptyLines(string(body))
	require.Len(t, lines, len(wantActions))

	gotActions := make([]string, len(lines))
	for i, line := range lines {
		var ev map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &ev))
		gotActions[i] = ev["action"].(string)
	}
	assert.ElementsMatch(t, wantActions, gotActions)
}
