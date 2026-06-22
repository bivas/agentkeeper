//go:build system

// Package system — US2 export format system test (017-events-export-endpoint / T024).
// Exercises CSV + JSONL export shape correctness, RFC 4180 escaping, JSONL lossless
// passthrough, and empty-result behavior (FR-009).
//
// PREREQUISITES: `make docker-build-auditor` must be run so client-auditor:latest
// includes the export route. Skips when Docker or the image is unavailable.
package system

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func TestUS2_ExportFormats_CSVAndJSONLShape(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	baseURL := auditorC.BaseURL()

	eventPayload := map[string]any{
		"schemaVersion": "1.0",
		"action":        "client.create",
		"actor": map[string]any{
			"id":    "op-7",
			"type":  "operator",
			"name":  "Dana",
			"roles": []string{"admin", "auditor"},
		},
		"target": map[string]any{
			"id":   "client-9",
			"type": "client",
			"name": "billing",
		},
		"result": map[string]any{
			"status": "denied",
			"reason": "insufficient, permissions",
		},
		"source": map[string]any{
			"service":  "client-admin",
			"instance": "pod-1",
		},
		"correlationId": "req-42",
		"metadata":      map[string]any{"ip": "10.0.0.1", "note": "line1\nline2"},
	}

	postBody, err := json.Marshal(eventPayload)
	require.NoError(t, err)

	postResp, err := http.Post(baseURL+"/v1/events", "application/json", bytes.NewReader(postBody))
	require.NoError(t, err)
	defer postResp.Body.Close()
	require.Equal(t, http.StatusAccepted, postResp.StatusCode)

	var writeResult struct {
		ID        string    `json:"id"`
		Timestamp time.Time `json:"timestamp"`
	}
	require.NoError(t, json.NewDecoder(postResp.Body).Decode(&writeResult))
	require.NotEmpty(t, writeResult.ID)

	from := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	to := time.Now().UTC().Add(1 * time.Hour).Format(time.RFC3339)
	baseParams := url.Values{
		"start":  {from},
		"end":    {to},
		"action": {"client.create"},
	}

	// JSONL export — lossless byte passthrough + round-trip decode (SC-003).
	jsonlURL := exportURL(baseURL, cloneParams(baseParams, "jsonl"))
	jsonlResp, err := http.Get(jsonlURL)
	require.NoError(t, err)
	defer jsonlResp.Body.Close()

	assert.Equal(t, http.StatusOK, jsonlResp.StatusCode)
	assert.Equal(t, "application/x-ndjson", jsonlResp.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.jsonl"`, jsonlResp.Header.Get("Content-Disposition"))

	jsonlBody, err := io.ReadAll(jsonlResp.Body)
	require.NoError(t, err)
	jsonlLines := nonEmptyLines(string(jsonlBody))
	require.Len(t, jsonlLines, 1)

	var decoded audit.Event
	require.NoError(t, json.Unmarshal([]byte(jsonlLines[0]), &decoded))
	assert.Equal(t, writeResult.ID, decoded.ID)
	assert.Equal(t, "client.create", decoded.Action)
	assert.Equal(t, []string{"admin", "auditor"}, decoded.Actor.Roles)
	assert.Equal(t, "insufficient, permissions", decoded.Result.Reason)
	assert.Equal(t, map[string]string{"ip": "10.0.0.1", "note": "line1\nline2"}, decoded.Metadata)

	// CSV export — column order, escaping, metadata JSON cell.
	csvURL := exportURL(baseURL, cloneParams(baseParams, "csv"))
	csvResp, err := http.Get(csvURL)
	require.NoError(t, err)
	defer csvResp.Body.Close()

	assert.Equal(t, http.StatusOK, csvResp.StatusCode)
	assert.Equal(t, "text/csv; charset=utf-8", csvResp.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.csv"`, csvResp.Header.Get("Content-Disposition"))

	csvBody, err := io.ReadAll(csvResp.Body)
	require.NoError(t, err)
	records, err := csv.NewReader(bytes.NewReader(csvBody)).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2, "expected header + one data row")

	assert.Equal(t, []string{
		"id", "timestamp", "schemaVersion", "action",
		"actor.id", "actor.type", "actor.name", "actor.roles",
		"target.id", "target.type", "target.name",
		"result.status", "result.reason",
		"source.service", "source.instance",
		"correlationId", "metadata",
	}, records[0])

	row := records[1]
	assert.Equal(t, writeResult.ID, row[0])
	assert.Equal(t, "client.create", row[3])
	assert.Equal(t, "admin;auditor", row[7])
	assert.Equal(t, "insufficient, permissions", row[12])
	assert.Equal(t, "req-42", row[15])

	var meta map[string]string
	require.NoError(t, json.Unmarshal([]byte(row[16]), &meta))
	assert.Equal(t, map[string]string{"ip": "10.0.0.1", "note": "line1\nline2"}, meta)
}

func TestUS2_ExportFormats_EmptyWindow_HeaderOnlyCSV_EmptyJSONL(t *testing.T) {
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
	params := url.Values{
		"start":  {from},
		"end":    {to},
		"action": {"nonexistent.action"},
	}

	csvResp, err := http.Get(exportURL(baseURL, cloneParams(params, "csv")))
	require.NoError(t, err)
	defer csvResp.Body.Close()
	assert.Equal(t, http.StatusOK, csvResp.StatusCode)
	assert.Equal(t, "text/csv; charset=utf-8", csvResp.Header.Get("Content-Type"))
	csvBody, err := io.ReadAll(csvResp.Body)
	require.NoError(t, err)
	csvRecords, err := csv.NewReader(bytes.NewReader(csvBody)).ReadAll()
	require.NoError(t, err)
	require.Len(t, csvRecords, 1, "empty CSV export must be header-only")

	jsonlResp, err := http.Get(exportURL(baseURL, cloneParams(params, "jsonl")))
	require.NoError(t, err)
	defer jsonlResp.Body.Close()
	assert.Equal(t, http.StatusOK, jsonlResp.StatusCode)
	assert.Equal(t, "application/x-ndjson", jsonlResp.Header.Get("Content-Type"))
	jsonlBody, err := io.ReadAll(jsonlResp.Body)
	require.NoError(t, err)
	assert.Empty(t, string(jsonlBody))
}

func cloneParams(base url.Values, format string) url.Values {
	out := url.Values{}
	for k, v := range base {
		out[k] = append([]string(nil), v...)
	}
	out.Set("format", format)
	return out
}
