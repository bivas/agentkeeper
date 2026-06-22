//go:build system

package system

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/auditor/query"
	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func startTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	cfg := audit.Config{
		OutputDir:         dir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err)

	querier, err := audit.NewFileScanQuerier(dir, 168*time.Hour, logger)
	require.NoError(t, err)

	handler := transporthttp.NewHandler(auditor, querier, 168*time.Hour, logger)
	fileReader := query.NewFileReader(dir, logger)
	exportHandler := transporthttp.NewExportHandler(fileReader, 168*time.Hour, logger)
	router := transporthttp.NewRouter(handler, exportHandler, logger)
	srv := httptest.NewServer(router)

	t.Cleanup(func() {
		srv.Close()
		auditor.Close(context.Background())
	})

	return srv, dir
}

func validEventJSON_system() map[string]any {
	return map[string]any{
		"schemaVersion": "1.0",
		"action":        "secret.read",
		"actor":         map[string]any{"id": "agent-001", "type": "agent", "name": "SecretBot"},
		"target":        map[string]any{"id": "secret-42", "type": "secret", "name": "db-password"},
		"result":        map[string]any{"status": "success"},
		"source":        map[string]any{"service": "secret-broker", "instance": "pod-abc123"},
		"correlationId": "req-789",
		"metadata":      map[string]any{"environment": "production"},
	}
}

// TestUS2_HTTP_EndToEnd verifies the full HTTP ingestion pipeline:
// POST single event → verify 202 + ID, POST batch → verify 202 + results, verify files, check health.
func TestUS2_HTTP_EndToEnd(t *testing.T) {
	srv, dir := startTestServer(t)

	// Step 1: POST single event → 202 Accepted
	body, _ := json.Marshal(validEventJSON_system())
	resp, err := http.Post(srv.URL+"/v1/events", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusAccepted, resp.StatusCode)

	var singleResp map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&singleResp))
	singleID, ok := singleResp["id"].(string)
	require.True(t, ok, "response must contain string id")
	_, err = uuid.Parse(singleID)
	assert.NoError(t, err, "id must be a valid UUID")
	assert.NotNil(t, singleResp["timestamp"], "response must contain timestamp")

	// Step 2: POST invalid event → 400 Bad Request
	invalidBody, _ := json.Marshal(map[string]any{"action": "no-schema"})
	resp2, err := http.Post(srv.URL+"/v1/events", "application/json", bytes.NewReader(invalidBody))
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp2.StatusCode)

	var errResp map[string]any
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&errResp))
	assert.Equal(t, "validation_failed", errResp["error"])

	// Step 3: POST batch of 3 valid events → 202 Accepted
	batchBody, _ := json.Marshal(map[string]any{
		"events": []any{validEventJSON_system(), validEventJSON_system(), validEventJSON_system()},
	})
	resp3, err := http.Post(srv.URL+"/v1/events/batch", "application/json", bytes.NewReader(batchBody))
	require.NoError(t, err)
	defer resp3.Body.Close()
	assert.Equal(t, http.StatusAccepted, resp3.StatusCode)

	var batchResp map[string]any
	require.NoError(t, json.NewDecoder(resp3.Body).Decode(&batchResp))
	assert.Equal(t, float64(3), batchResp["accepted"])
	assert.Equal(t, float64(0), batchResp["rejected"])
	results, ok := batchResp["results"].([]any)
	require.True(t, ok)
	assert.Len(t, results, 3)

	for _, r := range results {
		entry := r.(map[string]any)
		assert.Equal(t, "accepted", entry["status"])
		entryID, _ := entry["id"].(string)
		_, err := uuid.Parse(entryID)
		assert.NoError(t, err, "batch result id must be a valid UUID")
	}

	// Step 4: POST batch with mixed valid/invalid → 207 Multi-Status
	ev1 := validEventJSON_system()
	ev2 := map[string]any{"action": "missing-fields"}
	mixedBody, _ := json.Marshal(map[string]any{"events": []any{ev1, ev2}})
	resp4, err := http.Post(srv.URL+"/v1/events/batch", "application/json", bytes.NewReader(mixedBody))
	require.NoError(t, err)
	defer resp4.Body.Close()
	assert.Equal(t, 207, resp4.StatusCode)

	var mixedResp map[string]any
	require.NoError(t, json.NewDecoder(resp4.Body).Decode(&mixedResp))
	assert.Equal(t, float64(1), mixedResp["accepted"])
	assert.Equal(t, float64(1), mixedResp["rejected"])

	// Step 5: GET /healthz → 200 OK
	resp5, err := http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	defer resp5.Body.Close()
	assert.Equal(t, http.StatusOK, resp5.StatusCode)

	var healthResp map[string]any
	require.NoError(t, json.NewDecoder(resp5.Body).Decode(&healthResp))
	assert.Equal(t, "healthy", healthResp["status"])
	assert.Equal(t, true, healthResp["writerReady"])

	// Step 6: Verify file contents — 1 single + 3 batch + 1 from mixed = 5 events on disk
	lines := readAllLines(t, dir)
	require.Len(t, lines, 5, "expected 5 accepted events on disk")

	seenIDs := make(map[string]bool)
	for i, line := range lines {
		var event audit.Event
		err := json.Unmarshal([]byte(line), &event)
		require.NoError(t, err, "line %d must be valid JSON", i)
		assert.NotEmpty(t, event.ID)
		assert.False(t, event.Timestamp.IsZero())
		assert.False(t, seenIDs[event.ID], "duplicate ID: %s", event.ID)
		seenIDs[event.ID] = true
	}

	assert.True(t, seenIDs[singleID], "single event ID must appear in file output")
}
