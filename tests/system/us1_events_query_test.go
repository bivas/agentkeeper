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
	"github.com/testcontainers/testcontainers-go"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/auditor/query"
	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func dockerAvailable(t *testing.T) bool {
	t.Helper()
	if _, err := testcontainers.NewDockerClient(); err != nil {
		t.Skipf("Docker not available: %v", err)
		return false
	}
	return true
}

func startQueryTestServer(t *testing.T) *httptest.Server {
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
		_ = auditor.Close(context.Background())
	})

	return srv
}

func postEvent(t *testing.T, srv *httptest.Server, body map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	resp, err := http.Post(srv.URL+"/v1/events", "application/json", bytes.NewReader(raw))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusAccepted, resp.StatusCode)

	var out map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	id, ok := out["id"].(string)
	require.True(t, ok)
	return id
}

// T015: ingest via POST /v1/events, query via GET /v1/events, cursor walk exactly-once.
func TestUS1_EventsQuery_BackwardPaging(t *testing.T) {
	_ = dockerAvailable(t)

	srv := startQueryTestServer(t)
	base := validEventJSON_system()

	var wantIDs []string
	for i := 0; i < 5; i++ {
		ev := copyMap(base)
		ev["action"] = fmt.Sprintf("action-%d", i)
		ev["result"] = map[string]any{"status": "success"}
		wantIDs = append(wantIDs, postEvent(t, srv, ev))
	}

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	var cursor string
	var collected []string
	var timestamps []time.Time
	for {
		params := url.Values{
			"start":         {start},
			"end":           {end},
			"result_status": {"success"},
			"page_size":     {"2"},
		}
		if cursor != "" {
			params.Set("cursor", cursor)
		}

		resp, err := http.Get(srv.URL + "/v1/events?" + params.Encode())
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var page map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
		_ = resp.Body.Close()

		items, ok := page["items"].([]any)
		require.True(t, ok)
		for _, raw := range items {
			item := raw.(map[string]any)
			id, ok := item["id"].(string)
			require.True(t, ok)
			collected = append(collected, id)
			tsStr, ok := item["timestamp"].(string)
			require.True(t, ok)
			ts, err := time.Parse(time.RFC3339Nano, tsStr)
			if err != nil {
				ts, err = time.Parse(time.RFC3339, tsStr)
			}
			require.NoError(t, err)
			timestamps = append(timestamps, ts)
		}

		next, _ := page["next_cursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}

	assert.Equal(t, len(wantIDs), len(collected))
	assert.ElementsMatch(t, wantIDs, collected)
	assert.Equal(t, len(collected), len(unique(collected)), "cursor walk must not duplicate events")

	for i := 1; i < len(collected); i++ {
		prevTS, prevID := timestamps[i-1], collected[i-1]
		curTS, curID := timestamps[i], collected[i]
		if curTS.Equal(prevTS) {
			assert.True(t, curID < prevID, "equal timestamps must tiebreak by id DESC")
			continue
		}
		assert.True(t, curTS.Before(prevTS), "results must be newest-first by timestamp")
	}
}

func copyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func unique(in []string) map[string]struct{} {
	out := make(map[string]struct{}, len(in))
	for _, s := range in {
		out[s] = struct{}{}
	}
	return out
}
