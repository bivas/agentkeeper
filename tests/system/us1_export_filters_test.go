//go:build system

// Package system — US1 export filter system test (017-events-export-endpoint / T016).
// Exercises GET /v1/events/export against a live client-auditor:latest container:
// ingest known events, export with a time window + filter, assert attachment headers
// and exact matching JSONL body; empty-result and over-cap window rejection.
//
// PREREQUISITES: `make docker-build-auditor` must be run so client-auditor:latest
// includes the export route. Skips when Docker or the image is unavailable.
package system

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"
)

func TestUS1_ExportFilters_JSONLAttachment(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	baseURL := auditorC.BaseURL()

	readEvent := validExportEvent("secret.read", "broker-a")
	writeEvent := validExportEvent("secret.write", "broker-b")

	postExportEvent(t, baseURL, readEvent)
	postExportEvent(t, baseURL, writeEvent)

	from := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	to := time.Now().UTC().Add(1 * time.Hour).Format(time.RFC3339)

	exportURL := exportURL(baseURL, url.Values{
		"format":         {"jsonl"},
		"start":          {from},
		"end":            {to},
		"action":         {"secret.read"},
		"source_service": {"broker-a"},
	})

	resp, err := http.Get(exportURL)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/x-ndjson", resp.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.jsonl"`, resp.Header.Get("Content-Disposition"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	lines := nonEmptyLines(string(body))
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], `"action":"secret.read"`)
	assert.Contains(t, lines[0], `"service":"broker-a"`)
}

func TestUS1_ExportFilters_EmptyResult_Returns200EmptyBody(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	baseURL := auditorC.BaseURL()
	postExportEvent(t, baseURL, validExportEvent("secret.read", "broker-a"))

	from := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	to := time.Now().UTC().Add(1 * time.Hour).Format(time.RFC3339)

	exportURL := exportURL(baseURL, url.Values{
		"format": {"jsonl"},
		"start":  {from},
		"end":    {to},
		"action": {"nonexistent.action"},
	})

	resp, err := http.Get(exportURL)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/x-ndjson", resp.Header.Get("Content-Type"))

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Empty(t, string(body))
}

func TestUS1_ExportFilters_WindowTooLarge_Returns400(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	exportURL := exportURL(auditorC.BaseURL(), url.Values{
		"format": {"jsonl"},
		"start":  {"2026-01-01T00:00:00Z"},
		"end":    {"2026-02-01T00:00:00Z"},
	})

	resp, err := http.Get(exportURL)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
	assert.Empty(t, resp.Header.Get("Content-Disposition"))

	var errResp map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&errResp))
	assert.Equal(t, "window_too_large", errResp["error"])
}

func validExportEvent(action, service string) map[string]any {
	return map[string]any{
		"schemaVersion": "1.0",
		"action":        action,
		"actor":         map[string]any{"id": "agent-001", "type": "agent", "name": "ExportBot"},
		"target":        map[string]any{"id": "secret-42", "type": "secret", "name": "db-password"},
		"result":        map[string]any{"status": "success"},
		"source":        map[string]any{"service": service, "instance": "pod-test"},
		"correlationId": fmt.Sprintf("corr-%s-%s", action, service),
	}
}

func postExportEvent(t *testing.T, baseURL string, event map[string]any) {
	t.Helper()
	body, err := json.Marshal(event)
	require.NoError(t, err)
	resp, err := http.Post(baseURL+"/v1/events", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusAccepted, resp.StatusCode)
}

func exportURL(baseURL string, params url.Values) string {
	u, _ := url.Parse(baseURL + "/v1/events/export")
	u.RawQuery = params.Encode()
	return u.String()
}

func nonEmptyLines(body string) []string {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}
